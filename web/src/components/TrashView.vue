<script setup>
import { computed, ref, watch } from "vue";
import {
  ChevronLeft,
  ChevronRight,
  ImageOff,
  RotateCcw,
  Search,
  Trash2,
} from "@lucide/vue";
import { api, formatBytes, formatDate } from "../lib/api.js";

const props = defineProps({
  storages: { type: Array, required: true },
  retentionDays: { type: Number, default: 30 },
  reloadKey: { type: Number, default: 0 },
});
const emit = defineEmits([
  "refresh",
  "ask",
  "notify",
  "preview",
  "update-retention",
]);

const items = ref([]);
const total = ref(0);
const page = ref(1);
const search = ref("");
const filterStorage = ref("");
const loading = ref(false);
const selectedIds = ref([]);
const brokenIds = ref(new Set());
let searchTimer;

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / 24)));
const allSelected = computed(
  () => items.value.length > 0 && items.value.every((i) => selectedIds.value.includes(i.id)),
);

async function load() {
  loading.value = true;
  try {
    const data = await api("images/list", {
      page: page.value,
      search: search.value,
      storage_id: filterStorage.value,
      trashed: true,
    });
    items.value = data.items;
    total.value = data.total;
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
  page.value = 1;
  load();
}

function toggleSelect(id) {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((v) => v !== id)
    : [...selectedIds.value, id];
}

function toggleAll() {
  selectedIds.value = allSelected.value ? [] : items.value.map((i) => i.id);
}

function expiryText(deletedAt) {
  if (!deletedAt) return "";
  if (props.retentionDays === 0) return "永不自动清空";
  const expires = new Date(deletedAt).getTime() + props.retentionDays * 86400000;
  const days = Math.ceil((expires - Date.now()) / 86400000);
  return days <= 0 ? "即将自动彻底删除" : `${days} 天后彻底删除`;
}

async function restore(ids) {
  try {
    const data = await api("images/restore", { ids });
    selectedIds.value = [];
    if (items.value.length <= ids.length && page.value > 1) page.value--;
    await load();
    emit("refresh");
    emit("notify", `已恢复 ${data.restored} 张图片`);
  } catch (error) {
    emit("notify", error.message, true);
  }
}

function purge(ids, label = "") {
  emit(
    "ask",
    ids.length === 1 ? "彻底删除这张图片？" : `彻底删除 ${ids.length} 张图片？`,
    label
      ? `「${label}」将从存储中真正删除，不可恢复。`
      : `这 ${ids.length} 张图片将从存储（本地/MinIO/S3/OSS）中真正删除，不可恢复。`,
    async () => {
      const data = await api("images/purge", { ids });
      selectedIds.value = [];
      if (items.value.length <= ids.length && page.value > 1) page.value--;
      await load();
      emit("refresh");
      emit("notify", `已彻底删除 ${data.purged} 张图片`);
    },
  );
}

function emptyTrash() {
  emit(
    "ask",
    "清空回收站？",
    `回收站中的 ${total.value} 张图片将从存储中真正删除，不可恢复。`,
    async () => {
      const data = await api("trash/empty");
      selectedIds.value = [];
      page.value = 1;
      await load();
      emit("refresh");
      emit("notify", `已清空回收站，彻底删除 ${data.purged} 张图片`);
    },
  );
}

function markBroken(id) {
  const next = new Set(brokenIds.value);
  next.add(id);
  brokenIds.value = next;
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>回收站</h1>
      <p>删除的图片先暂存在此处（对外直链返回 404）；清空或到期后将从存储中物理删除，不可恢复。</p>
    </div>
    <div class="page-header-actions">
      <button
        type="button"
        class="btn btn-danger-outline"
        :disabled="!total"
        @click="emptyTrash"
      >
        <Trash2 :size="15" />清空回收站
      </button>
    </div>
  </div>

  <div class="toolbar">
    <div class="toolbar-group">
      <div class="search-box">
        <Search :size="15" />
        <input
          v-model="search"
          class="input"
          placeholder="搜索回收站…"
          aria-label="搜索回收站"
          @input="onSearch"
        />
      </div>
      <select
        v-model="filterStorage"
        class="select"
        aria-label="按存储筛选回收站"
        @change="page = 1; load()"
      >
        <option value="">全部存储</option>
        <option v-for="s in storages" :key="s.id" :value="s.id">
          {{ s.name }}
        </option>
      </select>
      <button
        v-if="search || filterStorage"
        type="button"
        class="btn btn-ghost btn-sm"
        @click="resetFilters"
      >
        重置筛选
      </button>
    </div>
    <div class="toolbar-group">
      <span class="muted" style="font-size: 13px">自动清空周期</span>
      <select
        class="select"
        :value="retentionDays"
        aria-label="自动清空周期"
        @change="$emit('update-retention', Number($event.target.value))"
      >
        <option :value="0">永不自动清空</option>
        <option :value="1">1 天后</option>
        <option :value="7">7 天后</option>
        <option :value="30">30 天后</option>
        <option :value="90">90 天后</option>
        <option :value="180">180 天后</option>
        <option :value="365">365 天后</option>
      </select>
    </div>
  </div>

  <div v-if="items.length" class="card batch-bar" :class="{ 'has-selection': selectedIds.length }">
    <label class="inline-check">
      <input type="checkbox" :checked="allSelected" @change="toggleAll" />
      <span>{{ selectedIds.length ? `已选 ${selectedIds.length} 张` : "全选当前页" }}</span>
    </label>
    <div v-if="selectedIds.length" class="toolbar-group">
      <button type="button" class="btn btn-ghost btn-sm" @click="selectedIds = []">取消选择</button>
      <button type="button" class="btn btn-secondary btn-sm" @click="restore([...selectedIds])">
        <RotateCcw :size="14" />恢复
      </button>
      <button type="button" class="btn btn-danger-outline btn-sm" @click="purge([...selectedIds])">
        <Trash2 :size="14" />彻底删除
      </button>
    </div>
  </div>

  <div v-if="items.length" class="image-grid" style="--grid-min: 220px">
    <article
      v-for="img in items"
      :key="img.id"
      class="card trash-card"
      :class="{ checked: selectedIds.includes(img.id) }"
    >
      <div class="card-overlay-top">
        <label class="overlay-btn" :aria-label="'选择 ' + img.filename" @click.stop>
          <input
            type="checkbox"
            :checked="selectedIds.includes(img.id)"
            @change="toggleSelect(img.id)"
          />
        </label>
      </div>
      <button
        type="button"
        class="image-thumb checkerboard"
        :aria-label="'预览 ' + img.filename"
        @click="$emit('preview', img, items)"
      >
        <div v-if="brokenIds.has(img.id)" class="img-fallback">
          <ImageOff :size="22" />
          <span>预览不可用</span>
        </div>
        <img
          v-else
          :src="img.thumbnail_url"
          :alt="img.filename"
          loading="lazy"
          @error="markBroken(img.id)"
        />
      </button>
      <div class="trash-meta">
        <div class="image-title" :title="img.filename">{{ img.filename }}</div>
        <div class="muted" style="font-size: 11.5px">
          {{ formatBytes(img.size) }} · {{ formatDate(img.deleted_at) }}
        </div>
        <div class="muted" style="font-size: 11.5px">{{ expiryText(img.deleted_at) }}</div>
        <div class="trash-actions">
          <button type="button" class="btn btn-secondary btn-sm" @click="restore([img.id])">
            <RotateCcw :size="13" />恢复
          </button>
          <button type="button" class="btn btn-danger-outline btn-sm" @click="purge([img.id], img.filename)">
            <Trash2 :size="13" />彻底删除
          </button>
        </div>
      </div>
    </article>
  </div>

  <section v-else-if="!loading" class="card empty-state">
    <div class="empty-icon"><Trash2 :size="24" /></div>
    <h3>{{ search || filterStorage ? "没有匹配的已删除图片" : "回收站是空的" }}</h3>
    <p>{{ search || filterStorage ? "尝试修改搜索词或筛选条件。" : "删除的图片会暂存在这里，方便误删后恢复。" }}</p>
    <button v-if="search || filterStorage" type="button" class="btn btn-secondary btn-sm" @click="resetFilters">
      重置筛选
    </button>
  </section>

  <div v-if="total > 0" class="pagination">
    <span>共 {{ total }} 张图片</span>
    <div class="pagination-btns">
      <button type="button" class="btn-icon" aria-label="上一页" :disabled="page <= 1 || loading" @click="page--; load()">
        <ChevronLeft :size="18" />
      </button>
      <span>{{ page }} / {{ totalPages }}</span>
      <button type="button" class="btn-icon" aria-label="下一页" :disabled="page >= totalPages || loading" @click="page++; load()">
        <ChevronRight :size="18" />
      </button>
    </div>
  </div>
</template>
