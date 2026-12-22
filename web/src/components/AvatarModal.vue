<script setup>
import { computed, onUnmounted, ref, watch } from "vue";
import {
  ChevronLeft,
  ChevronRight,
  Image as ImageIcon,
  Link2,
  LoaderCircle,
  RotateCcw,
  Search,
  Upload,
  X,
  ZoomIn,
  ZoomOut,
} from "@lucide/vue";
import { api } from "../lib/api.js";

const STAGE_SIZE = 240;
const OUT_SIZE = 256;

const props = defineProps({
  open: { type: Boolean, default: false },
  username: { type: String, default: "admin" },
  avatarUrl: { type: String, default: "" },
});

const emit = defineEmits(["close", "updated", "notify"]);

const tab = ref("gallery"); // "gallery" | "upload" | "url"
const busy = ref(false);
const loadingImg = ref(false);

// Gallery picker state
const galleryItems = ref([]);
const galleryTotal = ref(0);
const galleryPage = ref(1);
const gallerySearch = ref("");
const galleryLoading = ref(false);
let searchTimer = null;

// Direct URL state
const urlInput = ref("");

// Local upload state
const fileInput = ref(null);
const draggingFile = ref(false);

// Cropper state
const cropSrc = ref("");
const cropObjectUrl = ref("");
const imgEl = ref(null);
const natW = ref(0);
const natH = ref(0);
const zoom = ref(1);
const offsetX = ref(0);
const offsetY = ref(0);
const dragging = ref(false);
let dragStartX = 0;
let dragStartY = 0;
let dragOriginX = 0;
let dragOriginY = 0;

function revokeObjectUrl() {
  if (cropObjectUrl.value) {
    URL.revokeObjectURL(cropObjectUrl.value);
    cropObjectUrl.value = "";
  }
}

function clearCropper() {
  revokeObjectUrl();
  cropSrc.value = "";
  imgEl.value = null;
  natW.value = 0;
  natH.value = 0;
  zoom.value = 1;
  offsetX.value = 0;
  offsetY.value = 0;
}

onUnmounted(() => {
  clearTimeout(searchTimer);
  revokeObjectUrl();
});

watch(
  () => props.open,
  (val) => {
    if (val) {
      clearCropper();
      tab.value = "gallery";
      galleryPage.value = 1;
      gallerySearch.value = "";
      urlInput.value =
        props.avatarUrl && !props.avatarUrl.startsWith("data:")
          ? props.avatarUrl
          : "";
      loadGallery();
    } else {
      clearCropper();
    }
  },
);

async function loadGallery() {
  galleryLoading.value = true;
  try {
    const res = await api("images/list", {
      page: galleryPage.value,
      search: gallerySearch.value.trim(),
      sort: "newest",
    });
    galleryItems.value = res.items || [];
    galleryTotal.value = res.total || 0;
  } catch (error) {
    emit("notify", error.message || "加载图片库失败", true);
  } finally {
    galleryLoading.value = false;
  }
}

function onSearchInput() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    galleryPage.value = 1;
    loadGallery();
  }, 260);
}

const galleryPages = computed(() => Math.max(1, Math.ceil(galleryTotal.value / 24)));

function goGalleryPage(next) {
  if (next < 1 || next > galleryPages.value || galleryLoading.value) return;
  galleryPage.value = next;
  loadGallery();
}

function loadImageForCrop(primarySrc, fallbackSrc = "") {
  loadingImg.value = true;
  const tryLoad = (src, allowFallback) => {
    const img = new Image();
    if (!src.startsWith("blob:") && !src.startsWith("data:")) {
      img.crossOrigin = "anonymous";
    }
    img.onload = () => {
      if (!img.naturalWidth || !img.naturalHeight) {
        if (allowFallback && fallbackSrc && fallbackSrc !== src) {
          tryLoad(fallbackSrc, false);
          return;
        }
        loadingImg.value = false;
        emit("notify", "无法读取图片尺寸", true);
        return;
      }
      imgEl.value = img;
      cropSrc.value = src;
      natW.value = img.naturalWidth;
      natH.value = img.naturalHeight;
      zoom.value = 1;
      offsetX.value = 0;
      offsetY.value = 0;
      loadingImg.value = false;
    };
    img.onerror = () => {
      if (allowFallback && fallbackSrc && fallbackSrc !== src) {
        tryLoad(fallbackSrc, false);
        return;
      }
      loadingImg.value = false;
      emit("notify", "图片加载失败（可能受跨域限制），可尝试上传本地图片或直接使用直链", true);
    };
    img.src = src;
  };
  tryLoad(primarySrc, Boolean(fallbackSrc));
}

function selectGalleryImage(item) {
  revokeObjectUrl();
  // Prefer same-origin /i/ path first for crisp resolution; fall back to /t/ thumbnail if external redirect lacks CORS.
  const sameOriginFull = `/i/${item.id}.${item.extension}`;
  const sameOriginThumb = item.thumbnail_url || `/t/${item.id}.${item.extension}`;
  loadImageForCrop(sameOriginFull, sameOriginThumb);
}

function loadLocalFile(file) {
  if (!file) return;
  if (!file.type || !file.type.startsWith("image/")) {
    emit("notify", "请选择图片文件作为头像", true);
    return;
  }
  revokeObjectUrl();
  const objUrl = URL.createObjectURL(file);
  cropObjectUrl.value = objUrl;
  loadImageForCrop(objUrl);
}

function onFileChange(event) {
  const file = event.target?.files?.[0];
  if (event.target) event.target.value = "";
  loadLocalFile(file);
}

function onDropFile(event) {
  draggingFile.value = false;
  const file = event.dataTransfer?.files?.[0];
  loadLocalFile(file);
}

function loadUrlIntoCropper() {
  const raw = urlInput.value.trim();
  if (!raw) return;
  revokeObjectUrl();
  loadImageForCrop(raw);
}

const baseScale = computed(() => {
  if (!natW.value || !natH.value) return 1;
  return Math.max(STAGE_SIZE / natW.value, STAGE_SIZE / natH.value);
});

const effectiveScale = computed(() => baseScale.value * zoom.value);
const dispW = computed(() => natW.value * effectiveScale.value);
const dispH = computed(() => natH.value * effectiveScale.value);

function clampOffsets(nx, ny) {
  const maxX = Math.max(0, (dispW.value - STAGE_SIZE) / 2);
  const maxY = Math.max(0, (dispH.value - STAGE_SIZE) / 2);
  offsetX.value = Math.min(maxX, Math.max(-maxX, nx));
  offsetY.value = Math.min(maxY, Math.max(-maxY, ny));
}

watch(zoom, () => {
  clampOffsets(offsetX.value, offsetY.value);
});

function onPointerDown(e) {
  if (!cropSrc.value) return;
  dragging.value = true;
  dragStartX = e.clientX;
  dragStartY = e.clientY;
  dragOriginX = offsetX.value;
  dragOriginY = offsetY.value;
  e.currentTarget?.setPointerCapture?.(e.pointerId);
}

function onPointerMove(e) {
  if (!dragging.value) return;
  clampOffsets(
    dragOriginX + (e.clientX - dragStartX),
    dragOriginY + (e.clientY - dragStartY),
  );
}

function onPointerUp(e) {
  dragging.value = false;
  e.currentTarget?.releasePointerCapture?.(e.pointerId);
}

function onWheelZoom(e) {
  if (!cropSrc.value) return;
  e.preventDefault();
  const delta = e.deltaY < 0 ? 0.12 : -0.12;
  zoom.value = Math.min(3, Math.max(1, Number((zoom.value + delta).toFixed(2))));
}

function resetCropView() {
  zoom.value = 1;
  offsetX.value = 0;
  offsetY.value = 0;
}

const imageStyle = computed(() => ({
  width: `${dispW.value}px`,
  height: `${dispH.value}px`,
  transform: `translate(calc(-50% + ${offsetX.value}px), calc(-50% + ${offsetY.value}px))`,
}));

function renderCroppedDataUrl() {
  const img = imgEl.value;
  if (!img) throw new Error("请先选择图片");
  const s = effectiveScale.value;
  const imgLeft = (STAGE_SIZE - dispW.value) / 2 + offsetX.value;
  const imgTop = (STAGE_SIZE - dispH.value) / 2 + offsetY.value;
  const sx = Math.max(0, -imgLeft / s);
  const sy = Math.max(0, -imgTop / s);
  const sw = Math.min(natW.value - sx, STAGE_SIZE / s);
  const sh = Math.min(natH.value - sy, STAGE_SIZE / s);

  const canvas = document.createElement("canvas");
  canvas.width = OUT_SIZE;
  canvas.height = OUT_SIZE;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("浏览器不支持画布处理");
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(img, sx, sy, sw, sh, 0, 0, OUT_SIZE, OUT_SIZE);
  let dataUrl = canvas.toDataURL("image/webp", 0.88);
  if (!dataUrl.startsWith("data:image/webp")) {
    dataUrl = canvas.toDataURL("image/jpeg", 0.88);
  }
  return dataUrl;
}

async function saveCroppedAvatar() {
  if (busy.value) return;
  busy.value = true;
  try {
    const dataUrl = renderCroppedDataUrl();
    const res = await api("avatar", { avatar_url: dataUrl });
    emit("updated", res.avatar_url || "");
    emit("notify", "头像已更新");
    emit("close");
  } catch (error) {
    emit("notify", error.message || "保存头像失败", true);
  } finally {
    busy.value = false;
  }
}

async function saveDirectUrl() {
  const val = urlInput.value.trim();
  if (!val || busy.value) return;
  busy.value = true;
  try {
    const res = await api("avatar", { avatar_url: val });
    emit("updated", res.avatar_url || "");
    emit("notify", "头像链接已保存");
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

async function resetAvatar() {
  if (busy.value) return;
  busy.value = true;
  try {
    await api("avatar", { avatar_url: "" });
    emit("updated", "");
    emit("notify", "已恢复默认首字母头像");
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

function close() {
  if (!busy.value) emit("close");
}
</script>

<template>
  <div v-if="open" class="modal-backdrop" @click.self="close">
    <section
      class="modal avatar-modal"
      role="dialog"
      aria-modal="true"
      aria-label="更换头像"
    >
      <div class="modal-head">
        <h2>更换头像</h2>
        <button
          type="button"
          class="btn-icon"
          :disabled="busy"
          aria-label="关闭更换头像"
          @click="close"
        >
          <X :size="18" />
        </button>
      </div>

      <div class="modal-body avatar-modal-body">
        <!-- Cropper mode -->
        <div v-if="cropSrc" class="avatar-cropper-wrap">
          <div class="avatar-cropper-head">
            <span class="muted" style="font-size: 12.5px">拖动调整位置，滚轮或滑块缩放裁切范围</span>
            <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="clearCropper">
              重新选择
            </button>
          </div>

          <div
            class="avatar-crop-stage"
            :class="{ dragging }"
            @pointerdown="onPointerDown"
            @pointermove="onPointerMove"
            @pointerup="onPointerUp"
            @pointercancel="onPointerUp"
            @wheel="onWheelZoom"
          >
            <img
              :src="cropSrc"
              alt=""
              class="avatar-crop-img"
              :style="imageStyle"
              draggable="false"
            />
            <div class="avatar-crop-mask" aria-hidden="true"></div>
          </div>

          <div class="avatar-zoom-bar">
            <button
              type="button"
              class="btn-icon"
              aria-label="缩小"
              @click="zoom = Math.max(1, Number((zoom - 0.15).toFixed(2)))"
            >
              <ZoomOut :size="15" />
            </button>
            <input
              v-model.number="zoom"
              type="range"
              min="1"
              max="3"
              step="0.02"
              aria-label="缩放比例"
            />
            <button
              type="button"
              class="btn-icon"
              aria-label="放大"
              @click="zoom = Math.min(3, Number((zoom + 0.15).toFixed(2)))"
            >
              <ZoomIn :size="15" />
            </button>
            <span class="mono muted" style="font-size: 12px; min-width: 38px; text-align: right">
              {{ zoom.toFixed(1) }}×
            </span>
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              title="重置位置与缩放"
              @click="resetCropView"
            >
              <RotateCcw :size="13" />重置
            </button>
          </div>
        </div>

        <!-- Source picker mode -->
        <template v-else>
          <div class="segmented" role="tablist" aria-label="选择头像来源">
            <button
              type="button"
              role="tab"
              :aria-selected="tab === 'gallery'"
              :class="{ active: tab === 'gallery' }"
              @click="tab = 'gallery'"
            >
              <ImageIcon :size="14" />从图片库选择
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="tab === 'upload'"
              :class="{ active: tab === 'upload' }"
              @click="tab = 'upload'"
            >
              <Upload :size="14" />上传本地图片
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="tab === 'url'"
              :class="{ active: tab === 'url' }"
              @click="tab = 'url'"
            >
              <Link2 :size="14" />图片直链
            </button>
          </div>

          <div v-if="loadingImg" class="avatar-picker-empty">
            <LoaderCircle :size="20" class="spin" />
            <span>正在载入图片到裁切器…</span>
          </div>

          <!-- Tab 1: Gallery picker -->
          <div v-else-if="tab === 'gallery'" class="avatar-gallery-tab">
            <div class="input-icon-wrap">
              <Search :size="15" class="input-icon" />
              <input
                v-model="gallerySearch"
                class="input"
                placeholder="搜索图片名称、Alt 或标签…"
                @input="onSearchInput"
              />
            </div>

            <div v-if="galleryLoading" class="avatar-picker-empty">
              <LoaderCircle :size="18" class="spin" />
              <span>加载图片库…</span>
            </div>
            <div v-else-if="!galleryItems.length" class="avatar-picker-empty">
              <span>图片库里暂无匹配的图片，可切换到“上传本地图片”。</span>
            </div>
            <div v-else class="avatar-gallery-grid">
              <button
                v-for="item in galleryItems"
                :key="item.id"
                type="button"
                class="avatar-gallery-cell"
                :title="item.filename"
                @click="selectGalleryImage(item)"
              >
                <img :src="item.thumbnail_url" :alt="item.alt || item.filename" loading="lazy" />
              </button>
            </div>

            <div v-if="galleryPages > 1" class="avatar-gallery-pager">
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="galleryPage <= 1 || galleryLoading"
                @click="goGalleryPage(galleryPage - 1)"
              >
                <ChevronLeft :size="14" />上一页
              </button>
              <span class="muted" style="font-size: 12px">{{ galleryPage }} / {{ galleryPages }}</span>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="galleryPage >= galleryPages || galleryLoading"
                @click="goGalleryPage(galleryPage + 1)"
              >
                下一页<ChevronRight :size="14" />
              </button>
            </div>
          </div>

          <!-- Tab 2: Local file upload -->
          <div
            v-else-if="tab === 'upload'"
            class="avatar-upload-drop"
            :class="{ active: draggingFile }"
            @click="fileInput?.click()"
            @dragover.prevent="draggingFile = true"
            @dragleave.prevent="draggingFile = false"
            @drop.prevent="onDropFile"
          >
            <Upload :size="24" />
            <strong>点击选择或拖拽图片到此处</strong>
            <span class="muted" style="font-size: 12.5px">支持 PNG、JPEG、WebP、GIF、AVIF，选好后可自由拖动缩放裁切</span>
            <input
              ref="fileInput"
              type="file"
              accept="image/png,image/jpeg,image/webp,image/gif,image/avif,.avif"
              style="display: none"
              @change="onFileChange"
            />
          </div>

          <!-- Tab 3: Direct URL -->
          <div v-else class="avatar-url-tab">
            <label class="field">
              <span class="field-label">图片直链（https://... 或 /i/...）</span>
              <input
                v-model="urlInput"
                class="input mono"
                placeholder="https://example.com/avatar.png 或 /i/xxx.jpg"
                maxlength="1024"
              />
            </label>
            <div style="display: flex; gap: 8px; flex-wrap: wrap">
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="!urlInput.trim() || busy"
                @click="loadUrlIntoCropper"
              >
                载入并裁切
              </button>
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="!urlInput.trim() || busy"
                @click="saveDirectUrl"
              >
                直接使用此直链
              </button>
            </div>
          </div>
        </template>
      </div>

      <div class="modal-foot" style="justify-content: space-between">
        <div>
          <button
            v-if="avatarUrl"
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="busy"
            @click="resetAvatar"
          >
            恢复默认头像
          </button>
        </div>
        <div style="display: flex; gap: 8px">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">
            取消
          </button>
          <button
            v-if="cropSrc"
            type="button"
            class="btn btn-primary"
            :disabled="busy"
            @click="saveCroppedAvatar"
          >
            <LoaderCircle v-if="busy" :size="15" class="spin" />
            保存头像
          </button>
        </div>
      </div>
    </section>
  </div>
</template>
