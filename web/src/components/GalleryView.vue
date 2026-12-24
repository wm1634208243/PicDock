<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import {
  Check,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Copy,
  ImageOff,
  ImagePlus,
  LayoutGrid,
  List,
  LoaderCircle,
  RotateCcw,
  Search,
  SlidersHorizontal,
  Trash2,
  Upload,
  X,
} from "@lucide/vue";
import {
  api,
  buildCopyText,
  convertToWebP,
  downloadBatchZip,
  formatBytes,
  formatDate,
  tryCopy,
  uploadWithProgress,
} from "../lib/api.js";
import { GALLERY_PAGE_SIZE_OPTIONS, prefs, setPref } from "../lib/prefs.js";

const props = defineProps({
  storages: { type: Array, required: true },
  albums: { type: Array, required: true },
  maxUploadMb: { type: Number, default: 20 },
  customTemplate: { type: String, default: "![{alt}]({url})" },
  trashCount: { type: Number, default: 0 },
  initialAlbumId: { type: String, default: "" },
  reloadKey: { type: Number, default: 0 },
  canUpload: { type: Boolean, default: true },
  canManage: { type: Boolean, default: true },
});
const emit = defineEmits([
  "refresh",
  "ask",
  "notify",
  "preview",
  "clear-initial-album",
]);

const images = ref([]);
const total = ref(0);
const page = ref(1);
const search = ref("");
const filterStorage = ref("");
const filterAlbum = ref("");
const filterFormat = ref("");
const sort = ref("newest");
const loading = ref(false);
const selectedIds = ref([]);
const copiedUrl = ref("");
const brokenIds = ref(new Set());

const uploader = ref(null);
const uploadStorage = ref("");
const uploadAlbum = ref("");
const uploading = ref(false);
const uploadItems = ref([]);
const draggingZone = ref(false);
const globalDrag = ref(false);
const moveAlbumId = ref("");
const mobileUploadOptsOpen = ref(false);
const mobileFiltersOpen = ref(false);
let dragDepth = 0;
let searchTimer;

const activeFilterCount = computed(
  () =>
    [
      filterStorage.value,
      filterAlbum.value,
      filterFormat.value,
      sort.value !== "newest" ? sort.value : "",
    ].filter(Boolean).length,
);

const defaultStorage = computed(
  () => props.storages.find((s) => s.is_default) || props.storages[0],
);
const totalActiveCount = computed(() =>
  props.storages.reduce((sum, s) => sum + (s.image_count || 0), 0),
);
const totalActiveBytes = computed(() =>
  props.storages.reduce((sum, s) => sum + (s.total_bytes || 0), 0),
);
const pageBytes = computed(() =>
  images.value.reduce((sum, img) => sum + (img.size || 0), 0),
);
const pageSize = computed(() => prefs.pageSize);
const pageSizeOptions = GALLERY_PAGE_SIZE_OPTIONS;
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));
const allSelected = computed(
  () =>
    images.value.length > 0 &&
    images.value.every((i) => selectedIds.value.includes(i.id)),
);
const hasFilters = computed(
  () =>
    Boolean(
      search.value ||
        filterStorage.value ||
        filterAlbum.value ||
        filterFormat.value ||
        sort.value !== "newest",
    ),
);

async function load() {
  if (!props.canManage) {
    images.value = [];
    total.value = 0;
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const data = await api("images/list", {
      page: page.value,
      page_size: pageSize.value,
      search: search.value,
      storage_id: filterStorage.value,
      album_id: filterAlbum.value,
      format: filterFormat.value,
      sort: sort.value,
    });
    images.value = data.items;
    total.value = data.total;
    const pages = Math.max(1, Math.ceil((data.total || 0) / pageSize.value));
    if (page.value > pages) {
      page.value = pages;
      await load();
      return;
    }
    selectedIds.value = selectedIds.value.filter((id) =>
      data.items.some((i) => i.id === id),
    );
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    loading.value = false;
  }
}

watch(
  () => props.initialAlbumId,
  (id) => {
    if (id) {
      filterAlbum.value = id;
      page.value = 1;
      load();
      emit("clear-initial-album");
    }
  },
  { immediate: true },
);

watch(
  () => props.reloadKey,
  () => load(),
  { immediate: true },
);

function onSearch() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    page.value = 1;
    load();
  }, 250);
}

function resetFilters() {
  search.value = "";
  filterStorage.value = "";
  filterAlbum.value = "";
  filterFormat.value = "";
  sort.value = "newest";
  page.value = 1;
  load();
}

function onPageSizeChange(event) {
  setPref("pageSize", Number(event.target.value));
  page.value = 1;
  load();
}

function toggleSelect(id) {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((v) => v !== id)
    : [...selectedIds.value, id];
}

function toggleAll() {
  selectedIds.value = allSelected.value ? [] : images.value.map((i) => i.id);
}

async function copyImage(image, format = "url") {
  const text = buildCopyText(image, format, props.customTemplate);
  if (await tryCopy(text)) {
    copiedUrl.value = image.url;
    setTimeout(() => {
      if (copiedUrl.value === image.url) copiedUrl.value = "";
    }, 1800);
    emit("notify", format === "url" ? "已复制图片直链" : `已复制 ${format}`);
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

async function batchCopy(format) {
  const picked = images.value.filter((i) => selectedIds.value.includes(i.id));
  if (!picked.length) return;
  const text = picked
    .map((img) => buildCopyText(img, format, props.customTemplate))
    .join("\n");
  if (await tryCopy(text)) {
    emit("notify", `已复制 ${picked.length} 张图片的 ${format === "url" ? "直链" : format}`);
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

async function batchMoveAlbum() {
  const ids = [...selectedIds.value];
  if (!ids.length) return;
  try {
    await api("images/batch-album", { ids, album_id: moveAlbumId.value });
    selectedIds.value = [];
    emit("notify", `已更新 ${ids.length} 张图片的相册`);
    await load();
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  }
}

function deleteOne(image) {
  emit(
    "ask",
    "移入回收站？",
    `「${image.filename}」将移入回收站，对外直链暂停访问；清空或到期后会从存储中真正删除。`,
    async () => {
      await api("images/delete", { id: image.id });
      if (images.value.length === 1 && page.value > 1) page.value--;
      await load();
      emit("refresh");
      emit("notify", "已移入回收站");
    },
  );
}

function batchDelete() {
  const ids = [...selectedIds.value];
  if (!ids.length) return;
  emit(
    "ask",
    `将 ${ids.length} 张图片移入回收站？`,
    "移入回收站后对外直链暂停访问，可在回收站恢复，清空或到期后会彻底删除。",
    async () => {
      const res = await api("images/batch-delete", { ids });
      selectedIds.value = [];
      if (images.value.length <= ids.length && page.value > 1) page.value--;
      await load();
      emit("refresh");
      emit("notify", `已将 ${res.deleted} 张图片移入回收站`);
    },
  );
}

const downloadingZip = ref(false);
async function batchDownload() {
  const ids = [...selectedIds.value];
  if (!ids.length || downloadingZip.value) return;
  downloadingZip.value = true;
  try {
    await downloadBatchZip(ids);
    emit("notify", `已开始打包下载 ${ids.length} 张图片`);
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    downloadingZip.value = false;
  }
}

function isLiveVideoFile(file) {
  if (!file) return false;
  if (file.type === "video/quicktime" || file.type === "video/mp4") return true;
  return /\.(mov|mp4|qt|m4v)$/i.test(file.name || "");
}

function isImageFile(file) {
  if (!file) return false;
  if (file.type) return file.type.startsWith("image/");
  return /\.(jpe?g|png|gif|webp|avif)$/i.test(file.name || "");
}

function fileBaseKey(name) {
  return String(name || "")
    .replace(/\.[^.]+$/, "")
    .trim()
    .toLowerCase();
}

async function uploadSingleItem(item) {
  item.error = "";
  item.progress = 0;
  item.pending = true;
  item.duplicate = false;
  try {
    let fileToSend = item.rawFile;
    if (prefs.autoWebP && !item.liveVideo) {
      fileToSend = await convertToWebP(fileToSend, prefs.webpQuality / 100);
      item.name = fileToSend.name;
    }
    if (fileToSend.size > props.maxUploadMb * 1024 * 1024) {
      throw new Error(`文件超过 ${props.maxUploadMb} MB 上限`);
    }
    if (item.liveVideo && item.liveVideo.size > props.maxUploadMb * 1024 * 1024) {
      throw new Error(`实况伴生视频超过 ${props.maxUploadMb} MB 上限`);
    }
    const form = new FormData();
    form.append("file", fileToSend);
    if (item.liveVideo) form.append("live_video", item.liveVideo);
    if (uploadStorage.value) form.append("storage_id", uploadStorage.value);
    if (uploadAlbum.value) form.append("album_id", uploadAlbum.value);
    const result = await uploadWithProgress(form, (pct) => {
      item.progress = pct;
    });
    item.result = result;
    item.progress = 100;
    item.duplicate = Boolean(result.duplicate);
  } catch (error) {
    item.error = error.message;
  } finally {
    item.pending = false;
  }
}

async function handleFiles(fileList) {
  if (!props.canUpload) {
    emit("notify", "当前账号没有上传权限", true);
    return;
  }
  const all = Array.from(fileList || []);
  const imageFiles = all.filter((f) => isImageFile(f));
  const videoByBase = new Map();
  let videoCount = 0;
  for (const f of all) {
    if (!isImageFile(f) && isLiveVideoFile(f)) {
      videoCount++;
      const base = fileBaseKey(f.name);
      if (base && !videoByBase.has(base)) {
        videoByBase.set(base, f);
      }
    }
  }
  if (!imageFiles.length) {
    if (videoCount > 0) {
      emit(
        "notify",
        "苹果实况照片需将同名图片与视频（如 IMG_001.JPG + IMG_001.MOV）一起选择或拖入上传",
        true,
      );
    }
    return;
  }
  if (uploading.value) return;
  uploading.value = true;
  const items = imageFiles.map((file, idx) => {
    const base = fileBaseKey(file.name);
    const liveVideo = base ? videoByBase.get(base) || null : null;
    if (liveVideo) videoByBase.delete(base);
    return {
      key: `${Date.now()}-${idx}-${file.name}`,
      name: file.name,
      rawFile: file,
      liveVideo,
      pending: true,
      progress: 0,
      error: "",
      duplicate: false,
      result: null,
    };
  });
  uploadItems.value = items;
  try {
    let cursor = 0;
    const worker = async () => {
      while (cursor < items.length) {
        await uploadSingleItem(uploadItems.value[cursor++]);
      }
    };
    await Promise.all(
      Array.from({ length: Math.min(3, items.length) }, worker),
    );
    const okResults = uploadItems.value
      .filter((i) => i.result && !i.error)
      .map((i) => i.result);
    const shouldCopy =
      prefs.autoCopyMode === "all" ||
      (prefs.autoCopyMode === "single" && items.length === 1);
    if (shouldCopy && okResults.length) {
      const payload = okResults
        .map((r) => buildCopyText(r, prefs.autoCopyFormat, props.customTemplate))
        .join("\n");
      if (await tryCopy(payload)) {
        emit(
          "notify",
          okResults.length === 1
            ? "已上传并自动复制链接"
            : `已上传 ${okResults.length} 张图片并自动复制`,
        );
      }
    }
    page.value = 1;
    await load();
    emit("refresh");
  } finally {
    uploading.value = false;
    if (uploader.value) uploader.value.value = "";
  }
}

async function retryItem(item) {
  await uploadSingleItem(item);
  if (item.result) {
    page.value = 1;
    await load();
    emit("refresh");
  }
}

function onPaste(event) {
  if (!props.canUpload) return;
  const tag = event.target?.tagName?.toLowerCase();
  if (tag === "input" || tag === "textarea" || event.target?.isContentEditable) {
    return;
  }
  const files = [];
  for (const item of event.clipboardData?.items || []) {
    if (item.kind === "file" && item.type.startsWith("image/")) {
      const f = item.getAsFile();
      if (f) files.push(f);
    }
  }
  if (files.length) {
    event.preventDefault();
    handleFiles(files);
  }
}

function onWindowDragEnter(event) {
  if (!props.canUpload) return;
  if (!event.dataTransfer?.types?.includes("Files")) return;
  dragDepth++;
  globalDrag.value = true;
}

function onWindowDragLeave() {
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) globalDrag.value = false;
}

function onWindowDrop(event) {
  if (!event.dataTransfer?.types?.includes("Files")) return;
  event.preventDefault();
  dragDepth = 0;
  globalDrag.value = false;
  draggingZone.value = false;
  handleFiles(event.dataTransfer.files);
}

function markBroken(id) {
  const next = new Set(brokenIds.value);
  next.add(id);
  brokenIds.value = next;
}

onMounted(() => {
  window.addEventListener("paste", onPaste);
  window.addEventListener("dragenter", onWindowDragEnter);
  window.addEventListener("dragleave", onWindowDragLeave);
  window.addEventListener("dragover", (e) => e.preventDefault());
  window.addEventListener("drop", onWindowDrop);
});

onUnmounted(() => {
  clearTimeout(searchTimer);
  window.removeEventListener("paste", onPaste);
  window.removeEventListener("dragenter", onWindowDragEnter);
  window.removeEventListener("dragleave", onWindowDragLeave);
  window.removeEventListener("drop", onWindowDrop);
});
</script>

<template>
  <div v-if="canUpload && globalDrag" class="drop-overlay">
    <div class="drop-overlay-inner">
      <Upload :size="36" />
      <h2>松开以上传图片</h2>
      <p class="muted">支持 JPG、PNG、GIF、WebP、AVIF 及实况照片（苹果同名图+MOV / 安卓动态 JPG）</p>
    </div>
  </div>

  <div v-if="canManage" class="stats-grid">
    <div class="card stat-card">
      <span>活跃图片</span>
      <strong>{{ totalActiveCount }}</strong>
    </div>
    <div class="card stat-card">
      <span>图库总占用</span>
      <strong>{{ formatBytes(totalActiveBytes) }}</strong>
    </div>
    <div class="card stat-card">
      <span>本页占用</span>
      <strong>{{ formatBytes(pageBytes) }}</strong>
    </div>
    <div class="card stat-card">
      <span>回收站</span>
      <strong>{{ trashCount }}</strong>
    </div>
    <div class="card stat-card">
      <span>默认存储</span>
      <strong class="text-truncate">{{ defaultStorage?.name || "—" }}</strong>
    </div>
  </div>

  <section
    v-if="canUpload"
    class="upload-panel"
    :class="{ dragging: draggingZone, 'mobile-opts-open': mobileUploadOptsOpen }"
    @dragover.prevent="draggingZone = true"
    @dragleave.prevent="draggingZone = false"
    @drop.prevent.stop="draggingZone = false; globalDrag = false; dragDepth = 0; handleFiles($event.dataTransfer.files)"
  >
    <div class="upload-icon-box"><Upload :size="22" /></div>
    <div class="upload-body">
      <h2>{{ uploading ? "正在上传，请稍候…" : "拖拽到页面任意位置、粘贴（Ctrl+V），或点击上传" }}</h2>
      <p>支持 JPG、PNG、GIF、WebP、AVIF 及实况照片（苹果同名图+MOV / 安卓动态 JPG 自动识别），单文件上限 {{ maxUploadMb }} MB</p>
      <div class="upload-options">
        <label class="upload-opt">
          <span>存储</span>
          <select v-model="uploadStorage" :disabled="uploading">
            <option value="">默认 · {{ defaultStorage?.name }}</option>
            <option v-for="s in storages" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </label>
        <label class="upload-opt">
          <span>相册</span>
          <select v-model="uploadAlbum" :disabled="uploading">
            <option value="">未分类</option>
            <option v-for="a in albums" :key="a.id" :value="a.id">{{ a.name }}</option>
          </select>
        </label>
        <label class="upload-opt">
          <span>自动复制</span>
          <select :value="prefs.autoCopyMode" @change="setPref('autoCopyMode', $event.target.value)">
            <option value="all">上传后自动复制</option>
            <option value="single">仅单张时复制</option>
            <option value="off">关闭</option>
          </select>
        </label>
        <label v-if="prefs.autoCopyMode !== 'off'" class="upload-opt">
          <span>格式</span>
          <select :value="prefs.autoCopyFormat" @change="setPref('autoCopyFormat', $event.target.value)">
            <option value="url">直链</option>
            <option value="markdown">Markdown</option>
            <option value="html">HTML</option>
            <option value="bbcode">BBCode</option>
            <option value="custom">自定义</option>
          </select>
        </label>
        <label class="inline-check" style="font-size: 12.5px">
          <input
            type="checkbox"
            :checked="prefs.autoWebP"
            @change="setPref('autoWebP', $event.target.checked)"
          />
          <span>转 WebP</span>
        </label>
      </div>
    </div>
    <div class="upload-actions">
      <button type="button" class="btn btn-primary" :disabled="uploading" @click="uploader.click()">
        <LoaderCircle v-if="uploading" :size="15" class="spin" />
        <Upload v-else :size="15" />
        选择图片
      </button>
      <button
        type="button"
        class="btn btn-secondary btn-sm mobile-only-toggle"
        :class="{ active: mobileUploadOptsOpen }"
        :aria-expanded="mobileUploadOptsOpen"
        aria-label="展开或收起上传选项"
        @click="mobileUploadOptsOpen = !mobileUploadOptsOpen"
      >
        <SlidersHorizontal :size="14" />
        选项
      </button>
    </div>
    <input
      ref="uploader"
      class="sr-only"
      type="file"
      multiple
      accept="image/jpeg,image/png,image/gif,image/webp,image/avif,.avif,video/quicktime,video/mp4,.mov,.mp4"
      aria-label="选择上传图片"
      @change="handleFiles($event.target.files)"
    />
  </section>

  <section v-if="uploadItems.length" class="card upload-results" aria-live="polite">
    <div class="results-head">
      <strong>上传结果（{{ uploadItems.filter((i) => i.result).length }} / {{ uploadItems.length }}）</strong>
      <button v-if="!uploading" type="button" class="btn-icon" aria-label="收起上传结果" @click="uploadItems = []">
        <X :size="15" />
      </button>
    </div>
    <div v-for="item in uploadItems" :key="item.key" class="result-item">
      <LoaderCircle v-if="item.pending" :size="15" class="spin" />
      <CheckCircle2 v-else-if="item.result" :size="15" style="color: var(--ok)" />
      <X v-else :size="15" style="color: var(--danger)" />
      <span class="result-name">{{ item.name }}</span>
      <span v-if="item.liveVideo || item.result?.is_live" class="badge badge-accent">LIVE</span>
      <span v-if="item.duplicate" class="badge badge-warn">已秒传复用</span>
      <span v-if="item.result?.failover" class="badge badge-warn">已顺延 · {{ item.result.storage_name || "备用存储" }}</span>
      <template v-if="item.pending">
        <div class="progress-bar"><div :style="{ width: item.progress + '%' }"></div></div>
        <span class="muted" style="font-size: 12px">{{ item.progress }}%</span>
      </template>
      <template v-else-if="item.error">
        <span style="color: var(--danger); font-size: 12.5px">{{ item.error }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="retryItem(item)">
          <RotateCcw :size="12" />重试
        </button>
      </template>
      <template v-else-if="item.result">
        <button type="button" class="btn-link" @click="copyImage(item.result, 'url')">直链</button>
        <button type="button" class="btn-link" @click="copyImage(item.result, 'markdown')">Markdown</button>
        <button type="button" class="btn-link" @click="copyImage(item.result, 'html')">HTML</button>
      </template>
    </div>
  </section>

  <!-- Filter & view toolbar -->
  <div v-if="canManage" class="toolbar" :class="{ 'mobile-filters-open': mobileFiltersOpen }">
    <div class="toolbar-group">
      <div class="search-box">
        <Search :size="15" />
        <input
          v-model="search"
          class="input"
          placeholder="搜索文件名、Alt 或标签…"
          aria-label="搜索图片"
          @input="onSearch"
        />
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm mobile-only-toggle"
        :class="{ active: mobileFiltersOpen || activeFilterCount > 0 }"
        :aria-expanded="mobileFiltersOpen"
        aria-label="展开或收起筛选条件"
        @click="mobileFiltersOpen = !mobileFiltersOpen"
      >
        <SlidersHorizontal :size="14" />
        筛选<span v-if="activeFilterCount" class="mobile-filter-badge">{{ activeFilterCount }}</span>
      </button>
      <select v-model="filterStorage" class="select mobile-filter-field" aria-label="筛选存储" @change="page = 1; load()">
        <option value="">全部存储</option>
        <option v-for="s in storages" :key="s.id" :value="s.id">{{ s.name }}</option>
      </select>
      <select v-model="filterAlbum" class="select mobile-filter-field" aria-label="筛选相册" @change="page = 1; load()">
        <option value="">全部相册</option>
        <option value="__none__">未分类</option>
        <option v-for="a in albums" :key="a.id" :value="a.id">{{ a.name }}</option>
      </select>
      <select v-model="filterFormat" class="select mobile-filter-field" aria-label="筛选格式" @change="page = 1; load()">
        <option value="">全部格式</option>
        <option value="jpg">JPG</option>
        <option value="png">PNG</option>
        <option value="gif">GIF</option>
        <option value="webp">WebP</option>
        <option value="avif">AVIF</option>
      </select>
      <select v-model="sort" class="select mobile-filter-field" aria-label="排序方式" @change="page = 1; load()">
        <option value="newest">最新上传</option>
        <option value="oldest">最早上传</option>
        <option value="size_desc">文件最大</option>
        <option value="size_asc">文件最小</option>
        <option value="name_asc">文件名 A–Z</option>
      </select>
      <button v-if="hasFilters" type="button" class="btn btn-ghost btn-sm mobile-filter-field" @click="resetFilters">
        重置筛选
      </button>
    </div>

    <div class="toolbar-group">
      <template v-if="prefs.viewMode === 'grid'">
        <label class="zoom-control">
          <span>缩放</span>
          <input
            type="range"
            min="140"
            max="380"
            step="20"
            :value="prefs.gridSize"
            aria-label="缩略图大小"
            @input="setPref('gridSize', Number($event.target.value))"
          />
        </label>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          @click="setPref('gridFit', prefs.gridFit === 'cover' ? 'contain' : 'cover')"
        >
          {{ prefs.gridFit === "contain" ? "完整" : "裁剪" }}
        </button>
      </template>
      <div class="segmented" role="group" aria-label="图库视图">
        <button
          type="button"
          :class="{ active: prefs.viewMode === 'grid' }"
          aria-label="网格视图"
          @click="setPref('viewMode', 'grid')"
        >
          <LayoutGrid :size="14" />网格
        </button>
        <button
          type="button"
          :class="{ active: prefs.viewMode === 'table' }"
          aria-label="列表视图"
          @click="setPref('viewMode', 'table')"
        >
          <List :size="14" />列表
        </button>
      </div>
    </div>
  </div>

  <!-- Batch action bar -->
  <div v-if="images.length" class="card batch-bar" :class="{ 'has-selection': selectedIds.length }">
    <label class="inline-check">
      <input type="checkbox" :checked="allSelected" @change="toggleAll" />
      <span>{{ selectedIds.length ? `已选 ${selectedIds.length} 张` : "全选当前页" }}</span>
    </label>
    <div v-if="selectedIds.length" class="toolbar-group">
      <button type="button" class="btn btn-ghost btn-sm" @click="selectedIds = []">取消</button>
      <button type="button" class="btn btn-secondary btn-sm" @click="batchCopy('url')">批量复制直链</button>
      <button type="button" class="btn btn-secondary btn-sm" @click="batchCopy('markdown')">Markdown</button>
      <button type="button" class="btn btn-secondary btn-sm" @click="batchCopy('html')">HTML</button>
      <div class="batch-move-group">
        <select v-model="moveAlbumId" class="select select-sm" aria-label="目标相册">
          <option value="">未分类</option>
          <option v-for="a in albums" :key="a.id" :value="a.id">{{ a.name }}</option>
        </select>
        <button type="button" class="btn btn-secondary btn-sm" @click="batchMoveAlbum">移至相册</button>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="downloadingZip" @click="batchDownload">
        {{ downloadingZip ? "打包中…" : "打包下载 ZIP" }}
      </button>
      <button type="button" class="btn btn-danger-outline btn-sm" @click="batchDelete">
        <Trash2 :size="14" />移入回收站
      </button>
    </div>
    <span v-else class="muted" style="font-size: 12.5px">共 {{ total }} 张图片</span>
  </div>

  <!-- Grid view -->
  <div
    v-if="images.length && prefs.viewMode === 'grid'"
    class="image-grid"
    :data-fit="prefs.gridFit"
    :data-compact="prefs.gridSize <= 160 ? 'true' : null"
    :data-custom-size="prefs.gridSize !== 220 ? 'true' : null"
    :style="{ '--grid-min': prefs.gridSize + 'px' }"
  >
    <article
      v-for="img in images"
      :key="img.id"
      class="image-card"
      :class="{ checked: selectedIds.includes(img.id) }"
    >
      <div class="card-overlay-top">
        <label class="overlay-btn" :aria-label="'选择 ' + img.filename" @click.stop>
          <input type="checkbox" :checked="selectedIds.includes(img.id)" @change="toggleSelect(img.id)" />
        </label>
        <div class="card-overlay-actions">
          <button
            type="button"
            class="overlay-btn"
            :aria-label="'复制 ' + img.filename"
            title="复制直链"
            @click.stop="copyImage(img, 'url')"
          >
            <Check v-if="copiedUrl === img.url" :size="13" />
            <Copy v-else :size="13" />
          </button>
          <button
            type="button"
            class="overlay-btn danger"
            :aria-label="'删除 ' + img.filename"
            title="移入回收站"
            @click.stop="deleteOne(img)"
          >
            <Trash2 :size="13" />
          </button>
        </div>
      </div>

      <button
        type="button"
        class="image-thumb checkerboard"
        :aria-label="'查看 ' + img.filename"
        @click="$emit('preview', img, images)"
      >
        <div v-if="brokenIds.has(img.id)" class="img-fallback">
          <ImageOff :size="22" />
          <span>加载失败</span>
        </div>
        <img
          v-else
          :src="img.thumbnail_url || img.url"
          :alt="img.alt || img.filename"
          loading="lazy"
          @error="markBroken(img.id)"
        />
        <span v-if="img.is_live" class="live-badge">LIVE</span>
        <span class="ext-pill">{{ (img.extension || "").toUpperCase() }}</span>
      </button>

      <div class="image-meta-block">
        <div class="image-title" :title="img.filename">{{ img.filename }}</div>
        <div class="image-sub">
          <span class="image-dims">{{ img.width }} × {{ img.height }} · {{ formatBytes(img.size) }}</span>
          <span v-if="img.album_name" class="tag-chip text-truncate" style="max-width: 90px">{{ img.album_name }}</span>
        </div>
      </div>
    </article>
  </div>

  <!-- Table view -->
  <div v-else-if="images.length && prefs.viewMode === 'table'" class="card table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th style="width: 36px">
            <input type="checkbox" :checked="allSelected" aria-label="全选" @change="toggleAll" />
          </th>
          <th style="width: 68px">预览</th>
          <th>文件名 / 标签</th>
          <th>相册</th>
          <th>尺寸</th>
          <th>大小</th>
          <th>存储</th>
          <th>上传时间</th>
          <th style="text-align: right">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="img in images" :key="img.id" :class="{ checked: selectedIds.includes(img.id) }">
          <td>
            <input
              type="checkbox"
              :checked="selectedIds.includes(img.id)"
              :aria-label="'选择 ' + img.filename"
              @change="toggleSelect(img.id)"
            />
          </td>
          <td>
            <button type="button" class="table-thumb checkerboard" :aria-label="'查看 ' + img.filename" @click="$emit('preview', img, images)">
              <ImageOff v-if="brokenIds.has(img.id)" :size="16" class="muted" />
              <img v-else :src="img.thumbnail_url || img.url" :alt="img.filename" loading="lazy" @error="markBroken(img.id)" />
            </button>
          </td>
          <td style="max-width: 260px">
            <button type="button" class="btn-link text-truncate" style="max-width: 100%; display: inline-flex; align-items: center; gap: 6px; text-align: left; padding: 0; color: var(--ink)" @click="$emit('preview', img, images)">
              <span class="text-truncate">{{ img.filename }}</span>
              <span v-if="img.is_live" class="badge badge-accent">LIVE</span>
            </button>
            <div v-if="img.tags?.length" class="tag-list" style="margin-top: 3px">
              <span v-for="t in img.tags" :key="t" class="tag-chip">{{ t }}</span>
            </div>
          </td>
          <td class="muted">{{ img.album_name || "未分类" }}</td>
          <td class="muted">{{ img.width }} × {{ img.height }}</td>
          <td class="muted">{{ formatBytes(img.size) }}</td>
          <td class="muted">{{ img.storage_name }}</td>
          <td class="muted">{{ formatDate(img.created_at) }}</td>
          <td style="text-align: right">
            <div class="table-actions">
              <button type="button" class="btn-link" @click="copyImage(img, 'url')">复制</button>
              <button type="button" class="btn-link danger" @click="deleteOne(img)">删除</button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>

  <!-- Empty state -->
  <section v-else-if="canManage && !loading" class="card empty-state">
    <div class="empty-icon"><ImagePlus :size="26" /></div>
    <h3>{{ hasFilters ? "没有找到匹配的图片" : "还没有上传图片" }}</h3>
    <p>{{ hasFilters ? "尝试调整搜索关键词、相册、格式或存储筛选。" : "点击选择图片，或直接拖拽、Ctrl+V 粘贴上传。" }}</p>
    <button v-if="hasFilters" type="button" class="btn btn-secondary btn-sm" @click="resetFilters">重置筛选</button>
    <button v-else-if="canUpload" type="button" class="btn btn-primary btn-sm" @click="uploader.click()">上传第一张图片</button>
  </section>

  <!-- Pagination -->
  <div v-if="canManage && total > 0" class="pagination">
    <span>第 {{ page }} / {{ totalPages }} 页 · 共 {{ total }} 张图片</span>
    <div class="pagination-btns">
      <label class="pagination-size">
        <span>每页</span>
        <select
          class="select select-sm"
          :value="pageSize"
          aria-label="每页显示数量"
          :disabled="loading"
          @change="onPageSizeChange"
        >
          <option v-for="n in pageSizeOptions" :key="n" :value="n">{{ n }}</option>
        </select>
        <span>张</span>
      </label>
      <button type="button" class="btn-icon" aria-label="上一页" :disabled="page <= 1 || loading" @click="page--; load()">
        <ChevronLeft :size="18" />
      </button>
      <button type="button" class="btn-icon" aria-label="下一页" :disabled="page >= totalPages || loading" @click="page++; load()">
        <ChevronRight :size="18" />
      </button>
    </div>
  </div>
</template>
