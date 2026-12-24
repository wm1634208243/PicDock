<script setup>
import { computed, onMounted, onUnmounted, ref } from "vue";
import {
  BarChart3,
  BookOpen,
  Folder,
  Globe,
  HardDrive,
  Images,
  KeyRound,
  LoaderCircle,
  LogOut,
  Menu,
  Settings,
  Trash2,
  Users,
} from "@lucide/vue";
import BrandIcon from "./components/BrandIcon.vue";
import LoginView from "./components/LoginView.vue";
import GalleryView from "./components/GalleryView.vue";
import StatsView from "./components/StatsView.vue";
import AlbumsView from "./components/AlbumsView.vue";
import TrashView from "./components/TrashView.vue";
import StoragesView from "./components/StoragesView.vue";
import TokensView from "./components/TokensView.vue";
import GuideView from "./components/GuideView.vue";
import PublicGalleryView from "./components/PublicGalleryView.vue";
import SettingsView from "./components/SettingsView.vue";
import UsersView from "./components/UsersView.vue";
import ImageModal from "./components/ImageModal.vue";
import AvatarModal from "./components/AvatarModal.vue";
import PasswordModal from "./components/PasswordModal.vue";
import ConfirmModal from "./components/ConfirmModal.vue";
import ToastStack from "./components/ToastStack.vue";
import SkinPopover from "./components/SkinPopover.vue";
import SkinStudioModal from "./components/SkinStudioModal.vue";
import { api } from "./lib/api.js";
import { applyTheme, initTheme, prefs, setCustomSkins, setPref } from "./lib/prefs.js";

const booting = ref(true);
const authenticated = ref(false);
const section = ref("images");
const mobileNav = ref(false);
const showAvatarModal = ref(false);

const sessionInfo = ref({
  username: "admin",
  avatar_url: "",
  public_url: location.origin,
  max_upload_mb: 20,
  version: "1.9.1",
  role: "admin",
  permissions: ["images", "upload", "storage", "tokens", "users", "settings"],
});
const storages = ref([]);
const albums = ref([]);
const tokens = ref([]);
const users = ref([]);
const serverSettings = ref({
  trash_retention_days: 30,
  dedupe_mode: "off",
  hotlink_allowlist: "",
  custom_copy_template: "![{alt}]({url})",
  public_gallery_enabled: false,
  public_gallery_scope: "albums",
  public_gallery_title: "PicDock 画廊",
  public_gallery_subtitle: "精选公开图片与相册",
  active_public_theme: "default",
  public_custom_head: "",
  public_custom_body: "",
});

const galleryReloadKey = ref(0);
const trashReloadKey = ref(0);
const initialAlbumId = ref("");
const initialGuideTab = ref("connect");

const previewImage = ref(null);
const previewList = ref([]);
const previewTrashed = ref(false);

const showPasswordModal = ref(false);
const showSkinPopover = ref(false);
const showSkinStudio = ref(false);
const editingSkin = ref(null);
const skinStudioTab = ref("studio");
const confirmation = ref(null);
const confirming = ref(false);

const toasts = ref([]);
let toastSeq = 0;

function notify(message, error = false) {
  const id = ++toastSeq;
  toasts.value = [...toasts.value.slice(-3), { id, message, error }];
  setTimeout(() => dismissToast(id), error ? 6500 : 4000);
}

function dismissToast(id) {
  toasts.value = toasts.value.filter((t) => t.id !== id);
}

function ask(title, message, action) {
  confirmation.value = { title, message, action };
}

async function runConfirm() {
  if (!confirmation.value) return;
  confirming.value = true;
  try {
    await confirmation.value.action();
    confirmation.value = null;
  } catch (error) {
    notify(error.message, true);
  } finally {
    confirming.value = false;
  }
}

const sectionTitles = {
  images: "图片库",
  stats: "数据统计",
  albums: "相册管理",
  trash: "回收站",
  storages: "存储空间",
  tokens: "上传凭证",
  guide: "接入指南",
  public: "公开画廊",
  users: "用户管理",
  settings: "系统设置",
};

function hasPerm(perm) {
  if (sessionInfo.value.role === "admin") return true;
  const perms = sessionInfo.value.permissions;
  if (!Array.isArray(perms)) return sessionInfo.value.role !== "user";
  return perms.includes(perm);
}

function firstAllowedSection() {
  if (hasPerm("images") || hasPerm("upload")) return "images";
  if (hasPerm("storage")) return "storages";
  if (hasPerm("tokens")) return "tokens";
  if (hasPerm("users")) return "users";
  return "settings";
}

const defaultStorage = computed(
  () => storages.value.find((s) => s.is_default) || storages.value[0],
);

const trashCount = computed(() =>
  storages.value.reduce((sum, s) => sum + (s.trash_count || 0), 0),
);

const previewIndex = computed(() =>
  previewImage.value
    ? previewList.value.findIndex((i) => i.id === previewImage.value.id)
    : -1,
);

function openPreview(img, list, trashed = false) {
  previewImage.value = img;
  previewList.value = list || [img];
  previewTrashed.value = trashed;
}

function movePreview(delta) {
  const idx = previewIndex.value;
  if (idx < 0) return;
  const next = previewList.value[idx + delta];
  if (next) previewImage.value = next;
}

function onImageUpdated(updated) {
  previewImage.value = updated;
  previewList.value = previewList.value.map((i) =>
    i.id === updated.id ? updated : i,
  );
  galleryReloadKey.value++;
  if (previewTrashed.value) trashReloadKey.value++;
}

function openSkinStudio(skin = null, tab = "studio") {
  editingSkin.value = skin;
  skinStudioTab.value = tab;
  showSkinStudio.value = true;
}

async function loadSkins() {
  try {
    const list = await api("skins/list");
    setCustomSkins(list);
  } catch {
    /* ignore older backend */
  }
}

function onSkinSaved() {
  loadSkins();
}

function deleteSkin(skin) {
  ask(
    "删除这个自定义皮肤？",
    `将删除「${skin.name}」，如正在使用将自动切回「晴岚」。`,
    async () => {
      await api("skins/delete", { id: skin.id });
      if (prefs.theme === skin.id) {
        setPref("theme", "soft");
      }
      await loadSkins();
      notify("自定义皮肤已删除");
    },
  );
}

async function loadMeta() {
  try {
    const jobs = [api("settings")];
    const keys = ["settings"];
    if (hasPerm("storage") || hasPerm("images") || hasPerm("upload") || hasPerm("tokens")) {
      jobs.push(api("storages/list"));
      keys.push("storages");
    } else {
      storages.value = [];
    }
    if (hasPerm("images")) {
      jobs.push(api("albums/list"));
      keys.push("albums");
    } else {
      albums.value = [];
    }
    if (hasPerm("tokens")) {
      jobs.push(api("tokens/list"));
      keys.push("tokens");
    } else {
      tokens.value = [];
    }
    if (hasPerm("users")) {
      jobs.push(api("users/list"));
      keys.push("users");
    } else {
      users.value = [];
    }
    const [results] = await Promise.all([Promise.all(jobs), loadSkins()]);
    const mapped = Object.fromEntries(keys.map((key, idx) => [key, results[idx]]));
    if (mapped.settings) serverSettings.value = mapped.settings;
    if (mapped.storages) storages.value = mapped.storages;
    if (mapped.albums) albums.value = mapped.albums;
    if (mapped.tokens) tokens.value = mapped.tokens;
    if (mapped.users) users.value = mapped.users;
  } catch (error) {
    if (error.status === 401) {
      authenticated.value = false;
      return;
    }
    notify(error.message, true);
  }
}

async function refreshAll() {
  await loadMeta();
  galleryReloadKey.value++;
  if (section.value === "trash") trashReloadKey.value++;
}

async function initialize() {
  try {
    sessionInfo.value = await api("session");
    authenticated.value = true;
    if (!sectionAllowed(section.value)) section.value = firstAllowedSection();
    await loadMeta();
  } catch {
    authenticated.value = false;
  } finally {
    booting.value = false;
  }
}

async function onAuthenticated() {
  sessionInfo.value = await api("session");
  authenticated.value = true;
  section.value = firstAllowedSection();
  await loadMeta();
  galleryReloadKey.value++;
}

async function logout() {
  try {
    await api("logout");
    authenticated.value = false;
    previewImage.value = null;
    showPasswordModal.value = false;
  } catch (error) {
    notify(error.message, true);
  }
}

function sectionAllowed(target) {
  switch (target) {
    case "images":
      return hasPerm("images") || hasPerm("upload");
    case "stats":
    case "albums":
    case "trash":
      return hasPerm("images");
    case "storages":
      return hasPerm("storage");
    case "tokens":
      return hasPerm("tokens");
    case "public":
      return hasPerm("settings");
    case "users":
      return hasPerm("users");
    case "guide":
    case "settings":
      return true;
    default:
      return false;
  }
}

function navigate(target) {
  if (!sectionAllowed(target)) {
    notify("当前账号没有访问该页面的权限", true);
    return;
  }
  section.value = target;
  mobileNav.value = false;
  if (target === "trash") trashReloadKey.value++;
}

function openAlbum(albumId) {
  initialAlbumId.value = albumId;
  section.value = "images";
  mobileNav.value = false;
}

function openDocs(tab = "theme-docs") {
  initialGuideTab.value = tab;
  section.value = "guide";
  mobileNav.value = false;
}

async function updateRetention(days) {
  try {
    serverSettings.value = await api("settings", {
      trash_retention_days: days,
    });
    notify(
      days === 0
        ? "已设为永不自动清空回收站"
        : `已设为 ${days} 天后自动清空回收站`,
    );
  } catch (error) {
    notify(error.message, true);
  }
}

function deleteFromModal(image) {
  ask(
    "移入回收站？",
    `「${image.filename}」将移入回收站，对外直链暂停访问。`,
    async () => {
      await api("images/delete", { id: image.id });
      previewImage.value = null;
      await refreshAll();
      notify("已移入回收站");
    },
  );
}

async function restoreFromModal(image) {
  try {
    await api("images/restore", { ids: [image.id] });
    previewImage.value = null;
    await refreshAll();
    trashReloadKey.value++;
    notify("图片已恢复");
  } catch (error) {
    notify(error.message, true);
  }
}

function purgeFromModal(image) {
  ask(
    "彻底删除这张图片？",
    `「${image.filename}」将从存储中真正删除，不可恢复。`,
    async () => {
      await api("images/purge", { ids: [image.id] });
      previewImage.value = null;
      await refreshAll();
      trashReloadKey.value++;
      notify("已彻底删除图片");
    },
  );
}

function onKeydown(event) {
  if (event.key === "Escape") {
    if (confirmation.value && !confirming.value) {
      confirmation.value = null;
      return;
    }
    if (previewImage.value) {
      if (typeof document !== "undefined" && document.fullscreenElement) {
        document.exitFullscreen?.().catch(() => {});
        return;
      }
      previewImage.value = null;
      return;
    }
    if (showSkinStudio.value) {
      showSkinStudio.value = false;
      return;
    }
    if (showPasswordModal.value) {
      showPasswordModal.value = false;
      return;
    }
    if (showSkinPopover.value) {
      showSkinPopover.value = false;
    }
  }
  if (previewImage.value && !confirmation.value) {
    const tag = event.target?.tagName?.toLowerCase();
    if (tag === "input" || tag === "textarea" || tag === "select") return;
    if (event.key === "ArrowLeft" && previewIndex.value > 0) {
      movePreview(-1);
    } else if (
      event.key === "ArrowRight" &&
      previewIndex.value < previewList.value.length - 1
    ) {
      movePreview(1);
    }
  }
}

let mediaQuery;
function onSystemThemeChange() {
  if (prefs.theme === "system") applyTheme("system");
}

onMounted(() => {
  initTheme();
  initialize();
  window.addEventListener("keydown", onKeydown);
  if (window.matchMedia) {
    mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
    mediaQuery.addEventListener?.("change", onSystemThemeChange);
  }
});

onUnmounted(() => {
  window.removeEventListener("keydown", onKeydown);
  mediaQuery?.removeEventListener?.("change", onSystemThemeChange);
});
</script>

<template>
  <div class="skin-wallpaper" aria-hidden="true"></div>
  <div v-if="booting" class="boot-screen">
    <LoaderCircle :size="22" class="spin" />
    <span>PicDock</span>
  </div>

  <LoginView
    v-else-if="!authenticated"
    @authenticated="onAuthenticated"
    @notify="notify"
  />

  <div v-else class="app-shell">
    <div v-if="mobileNav" class="nav-scrim" @click="mobileNav = false"></div>

    <aside class="sidebar" :class="{ open: mobileNav }">
      <a href="#" class="brand" @click.prevent="navigate('images')">
        <BrandIcon :size="24" />
        <span>PicDock</span>
        <span class="brand-version">v{{ sessionInfo.version || "1.9.1" }}</span>
      </a>

      <div class="nav-group">
        <div class="nav-group-label">内容管理</div>
        <button
          v-if="hasPerm('images') || hasPerm('upload')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'images' }"
          @click="navigate('images')"
        >
          <Images :size="17" /><span>图片库</span>
        </button>
        <button
          v-if="hasPerm('images')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'stats' }"
          @click="navigate('stats')"
        >
          <BarChart3 :size="17" /><span>数据统计</span>
        </button>
        <button
          v-if="hasPerm('images')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'albums' }"
          @click="navigate('albums')"
        >
          <Folder :size="17" /><span>相册管理</span>
          <span v-if="albums.length" class="nav-badge">{{ albums.length }}</span>
        </button>
        <button
          v-if="hasPerm('images')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'trash' }"
          @click="navigate('trash')"
        >
          <Trash2 :size="17" /><span>回收站</span>
          <span v-if="trashCount > 0" class="nav-badge">{{ trashCount }}</span>
        </button>
      </div>

      <div class="nav-group">
        <div class="nav-group-label">系统与接入</div>
        <button
          v-if="hasPerm('storage')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'storages' }"
          @click="navigate('storages')"
        >
          <HardDrive :size="17" /><span>存储空间</span>
          <span class="nav-badge">{{ storages.length }}</span>
        </button>
        <button
          v-if="hasPerm('tokens')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'tokens' }"
          @click="navigate('tokens')"
        >
          <KeyRound :size="17" /><span>上传凭证</span>
        </button>
        <button
          type="button"
          class="nav-item"
          :class="{ active: section === 'guide' }"
          @click="navigate('guide')"
        >
          <BookOpen :size="17" /><span>接入指南</span>
        </button>
        <button
          v-if="hasPerm('settings')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'public' }"
          @click="navigate('public')"
        >
          <Globe :size="17" /><span>公开画廊</span>
          <span v-if="serverSettings.public_gallery_enabled" class="nav-badge">已开</span>
        </button>
        <button
          v-if="hasPerm('users')"
          type="button"
          class="nav-item"
          :class="{ active: section === 'users' }"
          @click="navigate('users')"
        >
          <Users :size="17" /><span>用户管理</span>
        </button>
        <button
          type="button"
          class="nav-item"
          :class="{ active: section === 'settings' }"
          @click="navigate('settings')"
        >
          <Settings :size="17" /><span>系统设置</span>
        </button>
      </div>

      <div class="sidebar-footer">
        <div class="storage-pill">
          <span class="status-dot"></span>
          <span class="text-truncate">默认：{{ defaultStorage?.name || "—" }}</span>
        </div>
        <div class="user-row">
          <button
            type="button"
            class="user-trigger"
            title="点击更换头像"
            aria-label="更换头像"
            @click="showAvatarModal = true; mobileNav = false"
          >
            <span class="avatar">
              <img v-if="sessionInfo.avatar_url" :src="sessionInfo.avatar_url" alt="" />
              <template v-else>{{ (sessionInfo.username || "A").slice(0, 1) }}</template>
            </span>
            <div class="user-meta">
              <strong>{{ sessionInfo.username || "admin" }}</strong>
              <small>{{ sessionInfo.role === "admin" ? "管理员" : "用户" }} · 点击换头像</small>
            </div>
          </button>
          <button
            type="button"
            class="btn-icon danger"
            aria-label="退出登录"
            title="退出登录"
            @click="logout"
          >
            <LogOut :size="16" />
          </button>
        </div>
      </div>
    </aside>

    <div class="main-shell">
      <header class="topbar">
        <div class="topbar-left">
          <button
            type="button"
            class="btn-icon mobile-menu-btn"
            aria-label="打开导航"
            @click="mobileNav = true"
          >
            <Menu :size="19" />
          </button>
          <a href="#" class="topbar-brand" @click.prevent="navigate('images')">
            <BrandIcon :size="20" />
            <span>PicDock</span>
          </a>
          <span class="topbar-title">{{ sectionTitles[section] }}</span>
        </div>

        <nav class="topbar-nav" aria-label="顶部主导航">
          <button
            v-if="hasPerm('images') || hasPerm('upload')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'images' }"
            @click="navigate('images')"
          >
            <Images :size="15" /><span>图片库</span>
          </button>
          <button
            v-if="hasPerm('images')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'stats' }"
            @click="navigate('stats')"
          >
            <BarChart3 :size="15" /><span>统计</span>
          </button>
          <button
            v-if="hasPerm('images')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'albums' }"
            @click="navigate('albums')"
          >
            <Folder :size="15" /><span>相册</span>
            <span v-if="albums.length" class="nav-badge">{{ albums.length }}</span>
          </button>
          <button
            v-if="hasPerm('images')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'trash' }"
            @click="navigate('trash')"
          >
            <Trash2 :size="15" /><span>回收站</span>
            <span v-if="trashCount > 0" class="nav-badge">{{ trashCount }}</span>
          </button>
          <button
            v-if="hasPerm('storage')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'storages' }"
            @click="navigate('storages')"
          >
            <HardDrive :size="15" /><span>存储</span>
          </button>
          <button
            v-if="hasPerm('tokens')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'tokens' }"
            @click="navigate('tokens')"
          >
            <KeyRound :size="15" /><span>凭证</span>
          </button>
          <button
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'guide' }"
            @click="navigate('guide')"
          >
            <BookOpen :size="15" /><span>指南</span>
          </button>
          <button
            v-if="hasPerm('settings')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'public' }"
            @click="navigate('public')"
          >
            <Globe :size="15" /><span>画廊</span>
          </button>
          <button
            v-if="hasPerm('users')"
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'users' }"
            @click="navigate('users')"
          >
            <Users :size="15" /><span>用户</span>
          </button>
          <button
            type="button"
            class="topbar-nav-item"
            :class="{ active: section === 'settings' }"
            @click="navigate('settings')"
          >
            <Settings :size="15" /><span>设置</span>
          </button>
        </nav>

        <div class="topbar-right">
          <SkinPopover
            v-model:open="showSkinPopover"
            @open-settings="navigate('settings')"
            @open-studio="openSkinStudio"
          />
          <button
            type="button"
            class="btn-icon"
            aria-label="打开系统设置"
            @click="navigate('settings')"
          >
            <Settings :size="17" />
          </button>
          <button
            type="button"
            class="btn-icon danger topbar-logout"
            aria-label="退出登录"
            title="退出登录"
            @click="logout"
          >
            <LogOut :size="16" />
          </button>
        </div>
      </header>

      <main class="page">
        <GalleryView
          v-if="section === 'images'"
          :storages="storages"
          :albums="albums"
          :max-upload-mb="sessionInfo.max_upload_mb"
          :custom-template="serverSettings.custom_copy_template"
          :trash-count="trashCount"
          :initial-album-id="initialAlbumId"
          :reload-key="galleryReloadKey"
          :can-upload="hasPerm('upload')"
          :can-manage="hasPerm('images')"
          @refresh="loadMeta"
          @ask="ask"
          @notify="notify"
          @preview="(img, list) => openPreview(img, list, false)"
          @clear-initial-album="initialAlbumId = ''"
        />

        <StatsView
          v-else-if="section === 'stats'"
          @notify="notify"
        />

        <AlbumsView
          v-else-if="section === 'albums'"
          :albums="albums"
          @refresh="loadMeta"
          @open-album="openAlbum"
          @ask="ask"
          @notify="notify"
        />

        <TrashView
          v-else-if="section === 'trash'"
          :storages="storages"
          :retention-days="serverSettings.trash_retention_days"
          :reload-key="trashReloadKey"
          @refresh="loadMeta"
          @ask="ask"
          @notify="notify"
          @preview="(img, list) => openPreview(img, list, true)"
          @update-retention="updateRetention"
        />

        <StoragesView
          v-else-if="section === 'storages'"
          :storages="storages"
          :settings="serverSettings"
          @refresh="loadMeta"
          @settings-updated="serverSettings = $event"
          @ask="ask"
          @notify="notify"
        />

        <TokensView
          v-else-if="section === 'tokens'"
          :tokens="tokens"
          :storages="storages"
          @refresh="loadMeta"
          @ask="ask"
          @notify="notify"
        />

        <GuideView
          v-else-if="section === 'guide'"
          :public-url="sessionInfo.public_url"
          :storages="storages"
          :initial-tab="initialGuideTab"
          @navigate="navigate"
          @notify="notify"
          @clear-initial-tab="initialGuideTab = 'connect'"
        />

        <PublicGalleryView
          v-else-if="section === 'public'"
          :server-settings="serverSettings"
          :albums="albums"
          @settings-updated="(val) => (serverSettings = val)"
          @open-docs="openDocs"
          @ask="ask"
          @notify="notify"
        />

        <UsersView
          v-else-if="section === 'users'"
          :users="users"
          :current-username="sessionInfo.username"
          @refresh="loadMeta"
          @ask="ask"
          @notify="notify"
        />

        <SettingsView
          v-else-if="section === 'settings'"
          :username="sessionInfo.username"
          :avatar-url="sessionInfo.avatar_url"
          :server-settings="serverSettings"
          :can-manage-settings="hasPerm('settings')"
          @settings-updated="(val) => (serverSettings = val)"
          @avatar-updated="(url) => (sessionInfo.avatar_url = url)"
          @open-avatar="showAvatarModal = true"
          @open-password="showPasswordModal = true"
          @open-studio="openSkinStudio"
          @open-docs="openDocs"
          @delete-skin="deleteSkin"
          @notify="notify"
        />
      </main>

      <footer class="app-footer">
        <span>PicDock v{{ sessionInfo.version || "1.9.1" }} · 自托管图床</span>
        <a
          href="https://github.com/wm1634208243/PicDock"
          target="_blank"
          rel="noopener noreferrer"
        >
          GitHub
        </a>
      </footer>
    </div>
  </div>

  <ImageModal
    :image="previewImage"
    :albums="albums"
    :custom-template="serverSettings.custom_copy_template"
    :has-prev="previewIndex > 0"
    :has-next="previewIndex >= 0 && previewIndex < previewList.length - 1"
    :trashed="previewTrashed"
    @close="previewImage = null"
    @prev="movePreview(-1)"
    @next="movePreview(1)"
    @updated="onImageUpdated"
    @delete="deleteFromModal"
    @restore="restoreFromModal"
    @purge="purgeFromModal"
    @notify="notify"
  />

  <SkinStudioModal
    :open="showSkinStudio"
    :editing="editingSkin"
    :initial-tab="skinStudioTab"
    @close="showSkinStudio = false"
    @saved="onSkinSaved"
    @open-docs="openDocs"
    @notify="notify"
  />

  <AvatarModal
    :open="showAvatarModal"
    :username="sessionInfo.username"
    :avatar-url="sessionInfo.avatar_url"
    @close="showAvatarModal = false"
    @updated="(url) => (sessionInfo.avatar_url = url)"
    @notify="notify"
  />

  <PasswordModal
    :open="showPasswordModal"
    @close="showPasswordModal = false"
    @notify="notify"
  />

  <ConfirmModal
    :confirmation="confirmation"
    :busy="confirming"
    @cancel="confirmation = null"
    @confirm="runConfirm"
  />

  <ToastStack :items="toasts" @dismiss="dismissToast" />
</template>
