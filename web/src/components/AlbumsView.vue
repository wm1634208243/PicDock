<script setup>
import { ref } from "vue";
import { Folder, FolderPlus, Pencil, Trash2, ArrowUpRight, Check, X } from "@lucide/vue";
import { api, formatDate } from "../lib/api.js";

const props = defineProps({
  albums: { type: Array, required: true },
});
const emit = defineEmits(["refresh", "open-album", "ask", "notify"]);

const newName = ref("");
const creating = ref(false);
const editingId = ref("");
const editingName = ref("");

async function createAlbum() {
  const name = newName.value.trim();
  if (!name) return;
  creating.value = true;
  try {
    await api("albums/create", { name });
    newName.value = "";
    emit("notify", "相册已创建");
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    creating.value = false;
  }
}

function startEdit(album) {
  editingId.value = album.id;
  editingName.value = album.name;
}

async function saveEdit(album) {
  const name = editingName.value.trim();
  if (!name) return;
  try {
    await api("albums/rename", { id: album.id, name });
    editingId.value = "";
    emit("notify", "相册已重命名");
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  }
}

function removeAlbum(album) {
  emit(
    "ask",
    "删除这个相册？",
    `将删除相册「${album.name}」，相册内的图片不会被删除，只会变为「未分类」。`,
    async () => {
      await api("albums/delete", { id: album.id });
      emit("notify", "相册已删除");
      emit("refresh");
    },
  );
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>相册管理</h1>
      <p>按项目、博客或场景整理图片；删除相册不会删除图片本身。</p>
    </div>
  </div>

  <form class="card" style="padding: 16px; display: flex; flex-wrap: wrap; gap: 10px; align-items: center" @submit.prevent="createAlbum">
    <input
      v-model="newName"
      class="input"
      style="flex: 1; min-width: 200px"
      placeholder="输入新相册名称，例如：博客配图、截图归档"
      maxlength="120"
      required
    />
    <button type="submit" class="btn btn-primary" :disabled="creating">
      <FolderPlus :size="16" />新建相册
    </button>
  </form>

  <div v-if="albums.length" class="card-grid">
    <article v-for="album in albums" :key="album.id" class="card album-card">
      <div class="storage-card-head">
        <div style="display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1">
          <div class="storage-icon"><Folder :size="18" /></div>
          <template v-if="editingId === album.id">
            <input
              v-model="editingName"
              class="input"
              maxlength="120"
              @keyup.enter="saveEdit(album)"
              @keyup.esc="editingId = ''"
            />
          </template>
          <div v-else style="min-width: 0">
            <h3 class="text-truncate">{{ album.name }}</h3>
            <small class="muted">{{ album.image_count }} 张图片</small>
          </div>
        </div>
        <template v-if="editingId === album.id">
          <button type="button" class="btn-icon" aria-label="保存" @click="saveEdit(album)">
            <Check :size="16" />
          </button>
          <button type="button" class="btn-icon" aria-label="取消" @click="editingId = ''">
            <X :size="16" />
          </button>
        </template>
      </div>
      <div class="muted" style="font-size: 12px">创建于 {{ formatDate(album.created_at) }}</div>
      <div class="card-footer-actions">
        <button type="button" class="btn btn-secondary btn-sm" @click="$emit('open-album', album.id)">
          查看图片 <ArrowUpRight :size="14" />
        </button>
        <button type="button" class="btn btn-ghost btn-sm" @click="startEdit(album)">
          <Pencil :size="14" />重命名
        </button>
        <button
          type="button"
          class="btn-icon danger"
          style="margin-left: auto"
          :aria-label="'删除相册 ' + album.name"
          @click="removeAlbum(album)"
        >
          <Trash2 :size="15" />
        </button>
      </div>
    </article>
  </div>
  <section v-else class="card empty-state">
    <div class="empty-icon"><Folder :size="24" /></div>
    <h3>还没有相册</h3>
    <p>创建相册后，可在上传或编辑图片详情时快速归类。</p>
  </section>
</template>
