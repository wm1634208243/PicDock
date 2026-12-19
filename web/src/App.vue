<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import ThemeIcon from "./ThemeIcon.vue";
import {
  ArrowUpRight,
  Plus,
  Copy,
  Check,
  X,
  Trash2,
  ChevronLeft,
  ChevronRight,
  LogOut,
  Menu,
  ExternalLink,
  LoaderCircle,
  Server,
  ShieldCheck,
  ImagePlus,
  Code,
  CheckCircle2,
  RotateCcw,
} from "@lucide/vue";

const section = ref("images");
const authenticated = ref(false);
const booting = ref(true);
const mobileNav = ref(false);
const loginForm = reactive({ username: "admin", password: "" });
const busy = ref(false);
const notice = ref(null);
let noticeTimer;
let searchTimer;
const info = ref({ max_upload_mb: 20, public_url: location.origin });
const storages = ref([]);
const tokens = ref([]);
const images = ref([]);
const total = ref(0);
const page = ref(1);
const search = ref("");
const filterStorage = ref("");
const uploadStorage = ref("");
const loadingImages = ref(false);
let imageRequest = 0;
const uploader = ref(null);
const uploading = ref(false);
const dragging = ref(false);
const uploadResults = ref([]);
const selectedImage = ref(null);
const selectedIds = ref([]);
const trashItems = ref([]);
const trashTotal = ref(0);
const trashPage = ref(1);
const trashRetentionDays = ref(30);
const trashCount = ref(0);
const loadingTrash = ref(false);
const trashSelectedIds = ref([]);
const showStorageForm = ref(false);
const storageForm = reactive({
  name: "",
  kind: "minio",
  config: {
    endpoint: "",
    region: "",
    bucket: "",
    access_key: "",
    secret_key: "",
    prefix: "",
    public_url: "",
    path_style: false,
  },
});
const storageBusy = ref(false);
const testing = ref("");
const showTokenForm = ref(false);
const tokenName = ref("");
const newToken = ref("");
const tokenBusy = ref(false);
const showPasswordForm = ref(false);
const passwordBusy = ref(false);
const passwordForm = reactive({
  current_password: "",
  new_password: "",
  confirm_password: "",
});
const copied = ref("");
const AUTO_COPY_KEY = "picdock-auto-copy";
const AUTO_COPY_MODES = ["all", "single", "off"];
function readStoredAutoCopy() {
  try {
    const stored = localStorage.getItem(AUTO_COPY_KEY);
    if (AUTO_COPY_MODES.includes(stored)) return stored;
  } catch {
    /* localStorage may be unavailable */
  }
  return "all";
}
const autoCopyMode = ref(readStoredAutoCopy());
function setAutoCopyMode(mode) {
  autoCopyMode.value = mode;
  try {
    localStorage.setItem(AUTO_COPY_KEY, mode);
  } catch {
    /* localStorage may be unavailable */
  }
}
const GRID_SIZE_KEY = "picdock-grid-size";
const GRID_FIT_KEY = "picdock-grid-fit";
function readStoredGridSize() {
  try {
    const raw = Number(localStorage.getItem(GRID_SIZE_KEY));
    if (Number.isFinite(raw) && raw >= 120 && raw <= 420) return raw;
  } catch {}
  return null;
}
function readStoredGridFit() {
  try {
    const raw = localStorage.getItem(GRID_FIT_KEY);
    if (raw === "contain" || raw === "cover") return raw;
  } catch {}
  return "cover";
}
const storedGridSize = readStoredGridSize();
const gridSize = ref(storedGridSize ?? 220);
const gridSizeCustom = ref(storedGridSize !== null);
const gridFit = ref(readStoredGridFit());
function setGridSize(value) {
  const num = Math.min(420, Math.max(120, Number(value) || 220));
  gridSize.value = num;
  gridSizeCustom.value = true;
  try {
    localStorage.setItem(GRID_SIZE_KEY, String(num));
  } catch {}
}
function toggleGridFit() {
  gridFit.value = gridFit.value === "cover" ? "contain" : "cover";
  try {
    localStorage.setItem(GRID_FIT_KEY, gridFit.value);
  } catch {}
}
const confirmation = ref(null);
const confirming = ref(false);
const THEME_KEY = "picdock-admin-theme";
const THEMES = ["magazine", "soft", "dark", "dense", "photo"];
const THEME_OPTIONS = [
  { id: "magazine", label: "杂志风" },
  { id: "soft", label: "浅色产品" },
  { id: "dark", label: "深色工作台" },
  { id: "dense", label: "紧凑后台" },
  { id: "photo", label: "照片优先" },
];
const THEME_COLORS = {
  magazine: "#f3efe6",
  soft: "#efeaf8",
  dark: "#0c0c0c",
  dense: "#f4f6f8",
  photo: "#101010",
};

function readStoredTheme() {
  try {
    const stored = localStorage.getItem(THEME_KEY);
    if (THEMES.includes(stored)) return stored;
  } catch {
    /* localStorage may be unavailable */
  }
  return "magazine";
}

function applyTheme(value) {
  document.documentElement.dataset.theme = value;
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute("content", THEME_COLORS[value] || THEME_COLORS.magazine);
  }
}

const theme = ref(readStoredTheme());
applyTheme(theme.value);

function setTheme(value) {
  if (!THEMES.includes(value)) return;
  theme.value = value;
  applyTheme(value);
  try {
    localStorage.setItem(THEME_KEY, value);
  } catch {
    /* keep the in-memory choice if persistence fails */
  }
}
const defaultStorage = computed(() => storages.value.find((s) => s.is_default));
const storedImageCount = computed(() =>
  storages.value.reduce((sum, storage) => sum + (storage.image_count || 0), 0),
);
const pageBytes = computed(() =>
  images.value.reduce((sum, image) => sum + (image.size || 0), 0),
);
const sectionTitle = computed(
  () =>
    ({
      images: "图片库",
      trash: "回收站",
      storages: "存储空间",
      tokens: "上传凭证",
      guide: "接入指南",
    })[section.value],
);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / 24)));
const trashTotalPages = computed(() =>
  Math.max(1, Math.ceil(trashTotal.value / 24)),
);
const allPageSelected = computed(
  () =>
    images.value.length > 0 &&
    images.value.every((img) => selectedIds.value.includes(img.id)),
);
const allTrashSelected = computed(
  () =>
    trashItems.value.length > 0 &&
    trashItems.value.every((img) => trashSelectedIds.value.includes(img.id)),
);
const uploadEndpoint = computed(() => info.value.public_url + "/api/upload");
const curlExample = computed(
  () =>
    `curl -X POST '${uploadEndpoint.value}' \\\n  -H 'Authorization: Bearer YOUR_TOKEN' \\\n  -F 'file=@photo.png'`,
);
const fields = [
  {
    key: "endpoint",
    label: "Endpoint",
    placeholder: "https://s3.ap-southeast-1.amazonaws.com",
  },
  { key: "region", label: "Region", placeholder: "ap-southeast-1" },
  { key: "bucket", label: "Bucket", placeholder: "picdock" },
  { key: "prefix", label: "路径前缀", placeholder: "images（可选）" },
  { key: "access_key", label: "Access Key", placeholder: "Access Key ID" },
  { key: "secret_key", label: "Secret Key", placeholder: "Secret Access Key" },
  {
    key: "public_url",
    label: "公开访问域名（可选）",
    placeholder: "https://cdn.example.com",
    help: "留空则由服务端代理读取，适合私有 Bucket（会消耗服务器带宽）；填写后 /i/{file} 会直接重定向到该域名，应指向 Bucket 根路径且目标文件需允许公开读取。",
  },
];

function notify(message, error = false) {
  notice.value = { message, error };
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    notice.value = null;
  }, 6500);
}
async function api(path, body = {}) {
  const isForm = body instanceof FormData;
  const response = await fetch("/api/" + path, {
    method: "POST",
    credentials: "same-origin",
    headers: isForm ? {} : { "Content-Type": "application/json" },
    body: isForm ? body : JSON.stringify(body),
  });
  const result = await response.json();
  if (!response.ok || !result.success) {
    if (
      response.status === 401 &&
      result.error?.code !== "invalid_credentials"
    ) {
      authenticated.value = false;
    }
    throw new Error(result.error?.message || "请求失败，请重试");
  }
  return result.data;
}
async function initialize() {
  try {
    info.value = await api("session");
    authenticated.value = true;
    await refresh();
  } catch (error) {
    if (authenticated.value) notify(error.message, true);
  } finally {
    booting.value = false;
  }
}
async function login() {
  busy.value = true;
  try {
    await api("login", loginForm);
    loginForm.password = "";
    authenticated.value = true;
    info.value = await api("session");
    await refresh();
  } catch (error) {
    notify(error.message, true);
  } finally {
    busy.value = false;
  }
}
async function logout() {
  try {
    await api("logout");
    authenticated.value = false;
    newToken.value = "";
    uploadResults.value = [];
    selectedImage.value = null;
    showPasswordForm.value = false;
    passwordForm.current_password = "";
    passwordForm.new_password = "";
    passwordForm.confirm_password = "";
  } catch (error) {
    notify(error.message, true);
  }
}
async function refresh() {
  await Promise.all([
    loadImages(),
    loadStorages(),
    loadTokens(),
    loadTrashSettings(),
  ]);
  if (section.value === "trash") await loadTrash();
}
async function loadTrashSettings() {
  try {
    const data = await api("trash/settings");
    trashRetentionDays.value = data.retention_days;
    trashCount.value = data.count;
  } catch {
    /* ignore older backend */
  }
}
async function loadTrash() {
  loadingTrash.value = true;
  try {
    const data = await api("images/list", {
      page: trashPage.value,
      trashed: true,
    });
    trashItems.value = data.items;
    trashTotal.value = data.total;
    trashCount.value = data.total;
    trashSelectedIds.value = trashSelectedIds.value.filter((id) =>
      data.items.some((item) => item.id === id),
    );
  } finally {
    loadingTrash.value = false;
  }
}
async function changeTrashPage(value) {
  trashPage.value = value;
  trashSelectedIds.value = [];
  await loadTrash().catch((e) => notify(e.message, true));
}
async function updateTrashRetention(days) {
  const num = Number(days);
  try {
    const data = await api("trash/settings", { retention_days: num });
    trashRetentionDays.value = data.retention_days;
    trashCount.value = data.count;
    notify(
      num === 0
        ? "已设为永不自动清空回收站"
        : `已设为 ${num} 天后自动清空回收站`,
    );
  } catch (error) {
    notify(error.message, true);
  }
}
async function loadStorages() {
  storages.value = await api("storages/list");
}
async function loadTokens() {
  tokens.value = await api("tokens/list");
}
async function loadImages() {
  const request = ++imageRequest;
  loadingImages.value = true;
  try {
    const data = await api("images/list", {
      page: page.value,
      search: search.value,
      storage_id: filterStorage.value,
    });
    if (request === imageRequest) {
      images.value = data.items;
      total.value = data.total;
      selectedIds.value = selectedIds.value.filter((id) =>
        data.items.some((item) => item.id === id),
      );
    }
  } finally {
    if (request === imageRequest) loadingImages.value = false;
  }
}
function changeSection(value) {
  section.value = value;
  mobileNav.value = false;
  selectedIds.value = [];
  trashSelectedIds.value = [];
  if (value === "trash") {
    trashPage.value = 1;
    Promise.all([loadTrash(), loadTrashSettings()]).catch((e) =>
      notify(e.message, true),
    );
  }
}
function searchImages() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    page.value = 1;
    loadImages().catch((e) => notify(e.message, true));
  }, 250);
}
async function changePage(value) {
  page.value = value;
  try {
    await loadImages();
  } catch (e) {
    notify(e.message, true);
  }
}
async function upload(files) {
  if (uploading.value) return;
  const list = Array.from(files || []);
  if (!list.length) return;
  uploading.value = true;
  uploadResults.value = list.map((file) => ({ name: file.name, pending: true }));
  try {
    let nextIndex = 0;
    const uploadNext = async () => {
      while (nextIndex < list.length) {
        const index = nextIndex++;
        const file = list[index];
        if (file.size > info.value.max_upload_mb * 1024 * 1024) {
          uploadResults.value[index] = {
            name: file.name,
            error: `文件超过 ${info.value.max_upload_mb} MB`,
          };
          continue;
        }
        const form = new FormData();
        form.append("file", file);
        if (uploadStorage.value) form.append("storage_id", uploadStorage.value);
        try {
          const result = await api("upload", form);
          uploadResults.value[index] = { name: file.name, ...result };
        } catch (error) {
          uploadResults.value[index] = { name: file.name, error: error.message };
        }
      }
    };
    await Promise.all(
      Array.from({ length: Math.min(3, list.length) }, uploadNext),
    );
    const shouldAutoCopy =
      autoCopyMode.value === "all" ||
      (autoCopyMode.value === "single" && list.length === 1);
    const urls = uploadResults.value
      .filter((item) => item && !item.error && item.url)
      .map((item) => item.url);
    if (shouldAutoCopy && urls.length && (await tryCopy(urls.join("\n")))) {
      notify(
        urls.length === 1
          ? "已上传并复制链接到剪贴板"
          : `已上传 ${urls.length} 张图片并复制链接到剪贴板`,
      );
    }
    page.value = 1;
    await Promise.all([loadImages(), loadStorages()]);
  } catch (error) {
    notify(error.message, true);
  } finally {
    uploading.value = false;
    if (uploader.value) uploader.value.value = "";
  }
}
function onDrop(event) {
  dragging.value = false;
  upload(event.dataTransfer.files);
}
async function tryCopy(value) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value);
      return true;
    }
  } catch {}
  return copyWithFallback(value);
}
async function copy(value) {
  if (!(await tryCopy(value))) {
    notify("复制失败，请手动选择链接复制", true);
    return;
  }
  copied.value = value;
  setTimeout(() => {
    copied.value = "";
  }, 2000);
  notify("已复制到剪贴板");
}
function copyWithFallback(value) {
  try {
    const area = document.createElement("textarea");
    area.value = value;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.top = "-9999px";
    area.style.opacity = "0";
    const host = document.activeElement?.closest("dialog") || document.body;
    host.appendChild(area);
    area.focus();
    area.select();
    area.setSelectionRange(0, value.length);
    const ok = document.execCommand("copy");
    area.remove();
    return ok;
  } catch {
    return false;
  }
}
function bytes(value) {
  return value < 1024
    ? `${value} B`
    : value < 1048576
      ? `${(value / 1024).toFixed(1)} KB`
      : `${(value / 1048576).toFixed(1)} MB`;
}
function date(value) {
  return value
    ? new Intl.DateTimeFormat("zh-CN", {
        dateStyle: "medium",
        timeStyle: "short",
      }).format(new Date(value))
    : "尚未使用";
}
function ask(title, message, action) {
  confirmation.value = { title, message, action };
}
async function confirmAction() {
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
function deleteImage(image) {
  ask(
    "移入回收站？",
    `“${image.filename}”将移入回收站，直链会暂时失效。可在回收站恢复，清空或到期后会从存储中彻底删除。`,
    async () => {
      await api("images/delete", { id: image.id });
      if (selectedImage.value?.id === image.id) selectedImage.value = null;
      if (images.value.length === 1 && page.value > 1) page.value--;
      await Promise.all([loadImages(), loadStorages(), loadTrashSettings()]);
      notify("已移入回收站");
    },
  );
}
function toggleSelect(id) {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((item) => item !== id);
  } else {
    selectedIds.value = [...selectedIds.value, id];
  }
}
function toggleSelectAll() {
  selectedIds.value = allPageSelected.value
    ? []
    : images.value.map((img) => img.id);
}
function batchDeleteSelected() {
  const ids = [...selectedIds.value];
  if (!ids.length) return;
  ask(
    `将 ${ids.length} 张图片移入回收站？`,
    "移入回收站后直链会暂时失效，可在回收站恢复，清空或到期后会从存储中彻底删除。",
    async () => {
      const data = await api("images/batch-delete", { ids });
      selectedIds.value = [];
      if (selectedImage.value && ids.includes(selectedImage.value.id)) {
        selectedImage.value = null;
      }
      if (images.value.length <= ids.length && page.value > 1) page.value--;
      await Promise.all([loadImages(), loadStorages(), loadTrashSettings()]);
      notify(`已将 ${data.deleted} 张图片移入回收站`);
    },
  );
}
function toggleTrashSelect(id) {
  if (trashSelectedIds.value.includes(id)) {
    trashSelectedIds.value = trashSelectedIds.value.filter(
      (item) => item !== id,
    );
  } else {
    trashSelectedIds.value = [...trashSelectedIds.value, id];
  }
}
function toggleTrashSelectAll() {
  trashSelectedIds.value = allTrashSelected.value
    ? []
    : trashItems.value.map((img) => img.id);
}
async function restoreIDs(ids) {
  if (!ids.length) return;
  try {
    const data = await api("images/restore", { ids });
    trashSelectedIds.value = [];
    if (trashItems.value.length <= ids.length && trashPage.value > 1) {
      trashPage.value--;
    }
    await Promise.all([loadTrash(), loadImages(), loadStorages()]);
    notify(`已恢复 ${data.restored} 张图片`);
  } catch (error) {
    notify(error.message, true);
  }
}
function purgeIDs(ids, label = "") {
  if (!ids.length) return;
  ask(
    ids.length === 1 ? "彻底删除这张图片？" : `彻底删除 ${ids.length} 张图片？`,
    label
      ? `“${label}”将从存储中真正删除，不可恢复。`
      : `这 ${ids.length} 张图片将从存储（本地/MinIO/S3/OSS）中真正删除，不可恢复。`,
    async () => {
      const data = await api("images/purge", { ids });
      trashSelectedIds.value = [];
      if (trashItems.value.length <= ids.length && trashPage.value > 1) {
        trashPage.value--;
      }
      await Promise.all([loadTrash(), loadStorages()]);
      notify(`已彻底删除 ${data.purged} 张图片`);
    },
  );
}
function emptyTrashAction() {
  ask(
    "清空回收站？",
    `回收站中的 ${trashCount.value} 张图片将从存储（本地/MinIO/S3/OSS）中真正删除，此操作不可恢复。`,
    async () => {
      const data = await api("trash/empty");
      trashSelectedIds.value = [];
      trashPage.value = 1;
      await Promise.all([loadTrash(), loadStorages()]);
      notify(`已清空回收站，彻底删除 ${data.purged} 张图片`);
    },
  );
}
function trashExpiryText(deletedAt) {
  if (!deletedAt) return "";
  if (trashRetentionDays.value === 0) return "不会自动清空";
  const expires =
    new Date(deletedAt).getTime() + trashRetentionDays.value * 86400000;
  const remaining = Math.ceil((expires - Date.now()) / 86400000);
  if (remaining <= 0) return "即将自动彻底删除";
  return `${remaining} 天后自动彻底删除`;
}
async function createStorage() {
  storageBusy.value = true;
  try {
    await api("storages/create", storageForm);
    await loadStorages();
    showStorageForm.value = false;
    storageForm.name = "";
    Object.assign(storageForm.config, {
      endpoint: "",
      region: "",
      bucket: "",
      access_key: "",
      secret_key: "",
      prefix: "",
      public_url: "",
      path_style: false,
    });
    notify("存储已添加，可以测试连接后设为默认");
  } catch (error) {
    notify(error.message, true);
  } finally {
    storageBusy.value = false;
  }
}
async function testStorage(storage) {
  testing.value = storage.id;
  try {
    await api("storages/test", { id: storage.id });
    notify(`${storage.name} 读写和删除测试通过`);
  } catch (error) {
    notify(error.message, true);
  } finally {
    testing.value = "";
  }
}
async function setDefault(storage) {
  try {
    await api("storages/default", { id: storage.id });
    await loadStorages();
    notify("默认存储已更新");
  } catch (error) {
    notify(error.message, true);
  }
}
function deleteStorage(storage) {
  ask(
    "移除这个存储？",
    `将移除“${storage.name}”的配置。含有图片的存储需要先清空图片。`,
    async () => {
      await api("storages/delete", { id: storage.id });
      await loadStorages();
      if (uploadStorage.value === storage.id) uploadStorage.value = "";
      if (filterStorage.value === storage.id) {
        filterStorage.value = "";
        await loadImages();
      }
      notify("存储已移除");
    },
  );
}
async function createToken() {
  tokenBusy.value = true;
  try {
    const result = await api("tokens/create", { name: tokenName.value });
    newToken.value = result.token;
    tokenName.value = "";
    await loadTokens();
  } catch (error) {
    notify(error.message, true);
  } finally {
    tokenBusy.value = false;
  }
}
function openPasswordForm() {
  passwordForm.current_password = "";
  passwordForm.new_password = "";
  passwordForm.confirm_password = "";
  showPasswordForm.value = true;
  mobileNav.value = false;
}
function closePasswordForm() {
  if (passwordBusy.value) return;
  showPasswordForm.value = false;
  passwordForm.current_password = "";
  passwordForm.new_password = "";
  passwordForm.confirm_password = "";
}
async function changePassword() {
  if (passwordForm.new_password !== passwordForm.confirm_password) {
    notify("两次输入的新密码不一致", true);
    return;
  }
  if (
    passwordForm.new_password.length < 12 ||
    passwordForm.new_password.length > 72
  ) {
    notify("新密码长度需为 12–72 个字符", true);
    return;
  }
  passwordBusy.value = true;
  try {
    await api("password", {
      current_password: passwordForm.current_password,
      new_password: passwordForm.new_password,
    });
    showPasswordForm.value = false;
    passwordForm.current_password = "";
    passwordForm.new_password = "";
    passwordForm.confirm_password = "";
    notify("密码已更新");
  } catch (error) {
    notify(error.message, true);
  } finally {
    passwordBusy.value = false;
  }
}
function revokeToken(token) {
  ask(
    "撤销这个凭证？",
    `使用“${token.name}”的 PicGo 或其他客户端将无法继续上传。`,
    async () => {
      await api("tokens/revoke", { id: token.id });
      await loadTokens();
      notify("凭证已撤销");
    },
  );
}
function escape(event) {
  if (event.key === "Escape" && !confirming.value) {
    confirmation.value = null;
    selectedImage.value = null;
    if (!storageBusy.value) showStorageForm.value = false;
    if (!tokenBusy.value) {
      showTokenForm.value = false;
      newToken.value = "";
    }
    closePasswordForm();
  }
}
onMounted(() => {
  initialize();
  window.addEventListener("keydown", escape);
});
onUnmounted(() => {
  clearTimeout(noticeTimer);
  clearTimeout(searchTimer);
  window.removeEventListener("keydown", escape);
});
</script>

<template>
  <div v-if="booting" class="boot">
    <LoaderCircle class="spin" :size="26" /><span>PicDock</span>
  </div>
  <main v-else-if="!authenticated" class="login-page">
    <div class="login-top">
      <div class="login-brand">
        <ThemeIcon name="logo" :theme="theme" :size="28" /><span>PicDock<span class="brand-dot">.</span></span>
      </div>
      <div class="theme-switch" role="radiogroup" aria-label="界面风格">
        <ThemeIcon class="theme-switch-mark" name="style" :theme="theme" :size="14" />
        <button
          v-for="option in THEME_OPTIONS"
          :key="'login-' + option.id"
          type="button"
          role="radio"
          :aria-checked="theme === option.id"
          :class="{ active: theme === option.id }"
          @click="setTheme(option.id)"
        >
          {{ option.label }}
        </button>
      </div>
    </div>
    <section class="login-card">
      <span class="eyebrow">YOUR IMAGES, YOUR SPACE</span>
      <h1>欢迎回到你的图坞。</h1>
      <p>登录，管理你的图片与存储。</p>
      <form @submit.prevent="login">
        <label
          >用户名<input
            v-model="loginForm.username"
            autocomplete="username"
            required
            maxlength="120"
            autofocus
        /></label>
        <label
          >密码<input
            v-model="loginForm.password"
            type="password"
            autocomplete="current-password"
            required
            maxlength="72"
        /></label>
        <button class="primary full" :disabled="busy">
          <LoaderCircle v-if="busy" :size="17" class="spin" />{{
            busy ? "正在登录" : "登录 PicDock"
          }}<ArrowUpRight v-if="!busy" :size="18" />
        </button>
      </form>
    </section>
    <footer>PicDock · 自托管图片空间</footer>
  </main>
  <div v-else class="app-shell">
    <button
      v-if="mobileNav"
      class="nav-scrim"
      aria-label="关闭导航"
      @click="mobileNav = false"
    ></button>
    <aside class="sidebar" :class="{ open: mobileNav }">
      <a href="#" class="brand" @click.prevent="changeSection('images')"
        ><ThemeIcon name="logo" :theme="theme" :size="27" /><span
          >PicDock<span class="brand-dot">.</span></span
        ></a
      >
      <div class="workspace">
        <span class="workspace-icon">P</span>
        <div><strong>我的图坞</strong><small>个人工作空间</small></div>
        <ShieldCheck :size="16" />
      </div>
      <span class="nav-label">工作空间</span>
      <nav aria-label="主导航">
        <button
          :class="{ active: section === 'images' }"
          @click="changeSection('images')"
        >
          <ThemeIcon name="gallery" :theme="theme" :size="19" />图片库
        </button>
        <button
          :class="{ active: section === 'storages' }"
          @click="changeSection('storages')"
        >
          <ThemeIcon name="storage" :theme="theme" :size="19" />存储空间<span class="nav-count">{{
            storages.length
          }}</span>
        </button>
        <button
          :class="{ active: section === 'tokens' }"
          @click="changeSection('tokens')"
        >
          <ThemeIcon name="token" :theme="theme" :size="19" />上传凭证
        </button>
      </nav>
      <span class="nav-label second-label">连接与帮助</span>
      <nav>
        <button
          :class="{ active: section === 'guide' }"
          @click="changeSection('guide')"
        >
          <ThemeIcon name="guide" :theme="theme" :size="19" />接入指南<ArrowUpRight :size="14" class="nav-end" />
        </button>
        <button
          :class="{ active: section === 'trash' }"
          @click="changeSection('trash')"
        >
          <Trash2 :size="18" />回收站<span v-if="trashCount > 0" class="nav-count">{{
            trashCount
          }}</span>
        </button>
      </nav>
      <div class="sidebar-bottom">
        <div class="theme-switch sidebar-theme-switch" role="radiogroup" aria-label="界面风格">
          <ThemeIcon class="theme-switch-mark" name="style" :theme="theme" :size="14" />
          <button
            v-for="option in THEME_OPTIONS"
            :key="'sidebar-' + option.id"
            type="button"
            role="radio"
            :aria-checked="theme === option.id"
            :class="{ active: theme === option.id }"
            @click="setTheme(option.id)"
          >
            {{ option.label }}
          </button>
        </div>
        <div class="storage-indicator">
          <span class="status-dot"></span>
          <div>
            <small>当前默认存储</small
            ><strong>{{ defaultStorage?.name || "加载中" }}</strong>
          </div>
          <ThemeIcon name="storage" :theme="theme" :size="17" />
        </div>
        <button class="password-link" @click="openPasswordForm">
          <ThemeIcon name="password" :theme="theme" :size="15" />修改密码
        </button>
        <button class="account" @click="logout">
          <span class="avatar">A</span>
          <div><strong>管理员</strong><small>退出登录</small></div>
          <LogOut :size="17" />
        </button>
      </div>
    </aside>
    <div class="main-shell">
      <header class="topbar">
        <div class="breadcrumb">
          <button
            class="icon-button mobile-menu"
            aria-label="打开导航"
            @click="mobileNav = true"
          >
            <Menu :size="20" /></button
          ><span>工作空间</span><span class="breadcrumb-slash">/</span
          ><strong>{{ sectionTitle }}</strong>
        </div>
        <div class="topbar-right">
          <div class="theme-switch topbar-theme-switch" role="radiogroup" aria-label="界面风格">
            <ThemeIcon class="theme-switch-mark" name="style" :theme="theme" :size="14" />
            <button
              v-for="option in THEME_OPTIONS"
              :key="'topbar-' + option.id"
              type="button"
              role="radio"
              :aria-checked="theme === option.id"
              :class="{ active: theme === option.id }"
              @click="setTheme(option.id)"
            >
              {{ option.label }}
            </button>
          </div>
          <span class="private-label"
            ><ShieldCheck :size="14" /> 私有管理空间</span
          ><span class="small-avatar">A</span>
        </div>
      </header>
      <main class="content">
        <template v-if="section === 'images'">
          <div class="dense-stats" aria-label="图库概况">
            <span>图片 <strong>{{ storedImageCount }}</strong></span>
            <span>本页占用 <strong>{{ bytes(pageBytes) }}</strong></span>
            <span>本页 <strong>{{ images.length }}</strong></span>
            <span>默认存储 <strong>{{ defaultStorage?.name || "加载中" }}</strong></span>
            <span class="dense-stats-ok">队列 <strong>空闲</strong></span>
          </div>
          <div class="page-heading gallery-heading">
            <div>
              <div class="eyebrow">IMAGE LIBRARY</div>
              <h1>每一张图片，都有归处<span class="heading-dot">。</span></h1>
              <p>上传、整理，一键分享你的图片。</p>
            </div>
            <button
              class="primary"
              :disabled="uploading"
              @click="uploader.click()"
            >
              <ThemeIcon name="upload" :theme="theme" :size="18" />上传图片
            </button>
          </div>
          <section
            class="upload-panel"
            :class="{ dragging, uploading }"
            @dragover.prevent="dragging = true"
            @dragleave.prevent="dragging = false"
            @drop.prevent="onDrop"
          >
            <div class="upload-mark">
              <ThemeIcon name="upload" :theme="theme" :size="27" />
            </div>
            <div class="upload-copy">
              <h2>
                {{
                  uploading ? "正在上传，请稍候…" : "把图片拖到这里，或点击上传"
                }}
              </h2>
              <p>
                支持 JPG、PNG、GIF、WebP，单张最大 {{ info.max_upload_mb }} MB
              </p>
              <div class="upload-options">
                <div class="upload-storage">
                  <ThemeIcon name="storage" :theme="theme" :size="13" /><label for="upload-storage"
                    >上传至</label
                  ><select
                    id="upload-storage"
                    v-model="uploadStorage"
                    :disabled="uploading"
                  >
                    <option value="">
                      默认存储 · {{ defaultStorage?.name }}
                    </option>
                    <option v-for="s in storages" :key="s.id" :value="s.id">
                      {{ s.name }}
                    </option>
                  </select>
                </div>
                <div class="upload-storage">
                  <Copy :size="13" /><label for="upload-auto-copy"
                    >自动复制</label
                  ><select
                    id="upload-auto-copy"
                    :value="autoCopyMode"
                    @change="setAutoCopyMode($event.target.value)"
                  >
                    <option value="all">上传后自动复制</option>
                    <option value="single">仅单张时复制</option>
                    <option value="off">关闭</option>
                  </select>
                </div>
              </div>
            </div>
            <button
              class="secondary choose-file"
              :disabled="uploading"
              @click="uploader.click()"
            >
              <LoaderCircle v-if="uploading" class="spin" :size="16" /><ThemeIcon
                v-else
                name="upload"
                :theme="theme"
                :size="16"
              />选择图片
            </button>
            <input
              ref="uploader"
              class="visually-hidden"
              type="file"
              multiple
              accept="image/jpeg,image/png,image/gif,image/webp"
              aria-label="选择上传图片"
              @change="upload($event.target.files)"
            />
          </section>
          <section
            v-if="uploadResults.length"
            class="upload-results"
            aria-live="polite"
          >
            <div class="results-heading">
              <strong>上传结果</strong
              ><button
                v-if="!uploading"
                class="icon-button"
                aria-label="收起上传结果"
                @click="uploadResults = []"
              >
                <X :size="16" />
              </button>
            </div>
            <div
              v-for="(result, index) in uploadResults"
              :key="index"
              class="result-row"
            >
              <LoaderCircle
                v-if="result.pending"
                :size="17"
                class="spin"
              /><CheckCircle2
                v-else-if="!result.error"
                :size="17"
                class="success-text"
              /><X v-else :size="17" class="error-text" /><span>{{
                result.name
              }}</span
              ><small v-if="result.error" class="error-text">{{
                result.error
              }}</small
              ><template v-else
                ><button class="text-button" @click="copy(result.url)">
                  复制直链</button
                ><button class="text-button" @click="copy(result.markdown)">
                  Markdown
                </button></template
              >
            </div>
          </section>
          <div class="library-toolbar">
            <div class="library-label">
              <h2>全部图片</h2>
              <span>{{ total }}</span
              ><LoaderCircle v-if="loadingImages" :size="15" class="spin" />
            </div>
            <div class="library-filters">
              <label class="search-field"
                ><ThemeIcon name="search" :theme="theme" :size="16" /><input
                  v-model="search"
                  placeholder="搜索文件名…"
                  aria-label="搜索文件名"
                  @input="searchImages" /></label
              ><select
                v-model="filterStorage"
                aria-label="筛选存储"
                @change="changePage(1)"
              >
                <option value="">全部存储</option>
                <option v-for="s in storages" :key="s.id" :value="s.id">
                  {{ s.name }}
                </option>
              </select>
            </div>
          </div>
          <div v-if="images.length" class="batch-bar">
            <label class="batch-select-all">
              <input
                type="checkbox"
                :checked="allPageSelected"
                @change="toggleSelectAll"
              />
              <span>{{
                selectedIds.length
                  ? `已选 ${selectedIds.length} 张`
                  : "全选当前页"
              }}</span>
            </label>
            <div class="batch-bar-right">
              <div class="grid-zoom">
                <label class="grid-zoom-label">
                  <span>缩放</span>
                  <input
                    type="range"
                    min="120"
                    max="420"
                    step="20"
                    :value="gridSize"
                    aria-label="缩略图大小"
                    @input="setGridSize($event.target.value)"
                  />
                </label>
                <button
                  class="text-button grid-fit-toggle"
                  type="button"
                  :title="
                    gridFit === 'contain'
                      ? '当前：完整显示，点击切换为裁剪填充'
                      : '当前：裁剪填充，点击切换为完整显示'
                  "
                  @click="toggleGridFit"
                >
                  {{ gridFit === "contain" ? "完整" : "裁剪" }}
                </button>
              </div>
              <div v-if="selectedIds.length" class="batch-actions">
                <button class="text-button" @click="selectedIds = []">
                  取消选择
                </button>
                <button
                  class="secondary batch-danger"
                  @click="batchDeleteSelected"
                >
                  <Trash2 :size="14" />移入回收站（{{ selectedIds.length }}）
                </button>
              </div>
            </div>
          </div>
          <div class="library-stage">
            <div class="library-main">
              <div v-if="images.length" class="dense-table-head" aria-hidden="true">
                <span class="dense-head-check"></span>
                <span>预览</span>
                <span>文件名</span>
                <span>尺寸</span>
                <span>大小</span>
                <span>存储</span>
                <span>状态</span>
                <span>上传时间</span>
                <span>操作</span>
              </div>
              <div
                v-if="images.length"
                class="image-grid"
                :data-custom-size="gridSizeCustom ? 'true' : null"
                :data-compact="gridSizeCustom && gridSize <= 160 ? 'true' : null"
                :data-fit="gridFit"
                :style="{ '--grid-min': gridSize + 'px' }"
              >
                <article
                  v-for="img in images"
                  :key="img.id"
                  class="image-card"
                  :class="{
                    selected: selectedImage?.id === img.id,
                    checked: selectedIds.includes(img.id),
                  }"
                >
                  <div class="card-hover-controls">
                    <label
                      class="card-check"
                      :aria-label="'选择 ' + img.filename"
                      @click.stop
                    >
                      <input
                        type="checkbox"
                        :checked="selectedIds.includes(img.id)"
                        @change="toggleSelect(img.id)"
                      />
                    </label>
                    <button
                      class="card-delete"
                      :aria-label="'删除 ' + img.filename"
                      title="移入回收站"
                      @click.stop="deleteImage(img)"
                    >
                      <Trash2 :size="14" />
                    </button>
                  </div>
                  <button
                    class="image-preview checkerboard"
                    :aria-label="'查看 ' + img.filename"
                    @click="selectedImage = img"
                  >
                    <img :src="img.thumbnail_url || img.url" :alt="img.filename" loading="lazy" /><span
                      class="image-extension"
                      >{{ img.extension.toUpperCase() }}</span
                    ><span class="image-open"><ArrowUpRight :size="17" /></span>
                  </button>
                  <div class="image-info">
                    <h3 :title="img.filename">{{ img.filename }}</h3>
                    <div class="image-meta">
                      <span
                        >{{ img.width }} × {{ img.height
                        }}<span class="meta-dot">·</span>{{ bytes(img.size) }}</span
                      ><button
                        class="icon-button copy-image"
                        :aria-label="'复制 ' + img.filename + ' 的直链'"
                        @click="copy(img.url)"
                      >
                        <Check v-if="copied === img.url" :size="15" /><Copy
                          v-else
                          :size="15"
                        />
                      </button>
                    </div>
                    <span class="dense-col dense-dims">{{ img.width }}×{{ img.height }}</span>
                    <span class="dense-col dense-size">{{ bytes(img.size) }}</span>
                    <span class="dense-col dense-storage">{{ img.storage_name }}</span>
                    <span class="dense-col dense-status">ready</span>
                    <span class="dense-col dense-time">{{ date(img.created_at) }}</span>
                    <span class="dense-col dense-actions">
                      <button class="text-button" @click="copy(img.url)">复制</button>
                      <button class="text-button danger-text" @click="deleteImage(img)">删除</button>
                    </span>
                  </div>
                </article>
              </div>
              <section v-else-if="!loadingImages" class="empty-state">
                <div class="empty-icon">
                  <ImagePlus :size="31" :stroke-width="1.3" />
                </div>
                <h2>
                  {{
                    search || filterStorage
                      ? "没有找到匹配的图片"
                      : "你的图片库，从第一张开始"
                  }}
                </h2>
                <p>
                  {{
                    search || filterStorage
                      ? "试试其他文件名或存储空间。"
                      : "上传一张图片，即可获得可分享的直链。"
                  }}
                </p>
                <button
                  v-if="!search && !filterStorage"
                  class="text-button"
                  @click="uploader.click()"
                >
                  上传第一张图片 <ArrowUpRight :size="15" />
                </button>
              </section>
              <div v-if="total > 0" class="pagination">
                <span>共 {{ total }} 张图片</span>
                <div>
                  <button
                    class="icon-button"
                    aria-label="上一页"
                    :disabled="page <= 1 || loadingImages"
                    @click="changePage(page - 1)"
                  >
                    <ChevronLeft :size="18" /></button
                  ><span>{{ page }} / {{ totalPages }}</span
                  ><button
                    class="icon-button"
                    aria-label="下一页"
                    :disabled="page >= totalPages || loadingImages"
                    @click="changePage(page + 1)"
                  >
                    <ChevronRight :size="18" />
                  </button>
                </div>
              </div>
            </div>
            <aside class="dense-inspector" aria-label="选中对象">
              <template v-if="selectedImage">
                <h2>选中对象</h2>
                <img
                  :src="selectedImage.thumbnail_url || selectedImage.url"
                  :alt="selectedImage.filename"
                />
                <dl>
                  <div><dt>文件名</dt><dd>{{ selectedImage.filename }}</dd></div>
                  <div><dt>UUID</dt><dd>{{ selectedImage.id }}</dd></div>
                  <div><dt>直链</dt><dd>{{ selectedImage.url }}</dd></div>
                  <div><dt>存储</dt><dd>{{ selectedImage.storage_name }}</dd></div>
                  <div><dt>校验</dt><dd>尺寸通过</dd></div>
                </dl>
                <div class="dense-inspector-actions">
                  <button class="text-button" @click="copy(selectedImage.url)">复制直链</button>
                  <button class="text-button" @click="copy(selectedImage.markdown)">Markdown</button>
                  <button class="text-button danger-text" @click="deleteImage(selectedImage)">删除</button>
                </div>
              </template>
              <template v-else>
                <h2>存储实例</h2>
                <p class="subtle">选择一张图片查看详情，或在此查看存储用量。</p>
              </template>
              <table>
                <thead>
                  <tr>
                    <th>存储实例</th>
                    <th>图片</th>
                    <th>状态</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="s in storages" :key="'dense-' + s.id">
                    <td>{{ s.name }}</td>
                    <td>{{ s.image_count }}</td>
                    <td>{{ s.is_default ? "默认" : "可用" }}</td>
                  </tr>
                </tbody>
              </table>
            </aside>
          </div>
        </template>
        <template v-if="section === 'trash'">
          <div class="page-heading">
            <div>
              <span class="eyebrow">RECYCLE BIN</span>
              <h1>回收站<span class="heading-dot">.</span></h1>
              <p>
                删除的图片先移入此处（对外直链暂停访问）；清空或到期后会从存储中真正删除文件，不可恢复。
              </p>
            </div>
            <button
              class="secondary batch-danger"
              :disabled="!trashCount"
              @click="emptyTrashAction"
            >
              <Trash2 :size="16" />清空回收站
            </button>
          </div>
          <div class="trash-toolbar">
            <label class="trash-retention">
              <span>自动清空周期</span>
              <select
                :value="trashRetentionDays"
                @change="updateTrashRetention($event.target.value)"
              >
                <option :value="0">永不自动清空</option>
                <option :value="1">1 天后</option>
                <option :value="7">7 天后</option>
                <option :value="30">30 天后</option>
                <option :value="90">90 天后</option>
                <option :value="180">180 天后</option>
                <option :value="365">365 天后</option>
              </select>
            </label>
            <span class="trash-summary">共 {{ trashTotal }} 张</span>
          </div>
          <div v-if="trashItems.length" class="batch-bar">
            <label class="batch-select-all">
              <input
                type="checkbox"
                :checked="allTrashSelected"
                @change="toggleTrashSelectAll"
              />
              <span>{{
                trashSelectedIds.length
                  ? `已选 ${trashSelectedIds.length} 张`
                  : "全选当前页"
              }}</span>
            </label>
            <div v-if="trashSelectedIds.length" class="batch-actions">
              <button class="text-button" @click="trashSelectedIds = []">
                取消选择
              </button>
              <button
                class="secondary"
                @click="restoreIDs([...trashSelectedIds])"
              >
                <RotateCcw :size="14" />恢复（{{ trashSelectedIds.length }}）
              </button>
              <button
                class="secondary batch-danger"
                @click="purgeIDs([...trashSelectedIds])"
              >
                <Trash2 :size="14" />彻底删除（{{ trashSelectedIds.length }}）
              </button>
            </div>
          </div>
          <div v-if="trashItems.length" class="trash-grid">
            <article
              v-for="img in trashItems"
              :key="img.id"
              class="trash-card"
              :class="{ checked: trashSelectedIds.includes(img.id) }"
            >
              <div class="trash-preview checkerboard">
                <label
                  class="card-check"
                  :aria-label="'选择 ' + img.filename"
                >
                  <input
                    type="checkbox"
                    :checked="trashSelectedIds.includes(img.id)"
                    @change="toggleTrashSelect(img.id)"
                  />
                </label>
                <img
                  :src="img.thumbnail_url"
                  :alt="img.filename"
                  loading="lazy"
                />
              </div>
              <div class="trash-info">
                <h3 :title="img.filename">{{ img.filename }}</h3>
                <p>
                  {{ bytes(img.size) }} · 删除于 {{ date(img.deleted_at) }}
                </p>
                <small>{{ trashExpiryText(img.deleted_at) }}</small>
                <div class="trash-actions">
                  <button class="secondary" @click="restoreIDs([img.id])">
                    <RotateCcw :size="13" />恢复
                  </button>
                  <button
                    class="secondary batch-danger"
                    @click="purgeIDs([img.id], img.filename)"
                  >
                    <Trash2 :size="13" />彻底删除
                  </button>
                </div>
              </div>
            </article>
          </div>
          <section v-else-if="!loadingTrash" class="empty-state">
            <div class="empty-icon">
              <Trash2 :size="29" :stroke-width="1.3" />
            </div>
            <h2>回收站是空的</h2>
            <p>删除的图片会暂时存放在这里，方便误删后恢复。</p>
          </section>
          <div v-if="trashTotal > 24" class="pagination">
            <span
              >第 {{ trashPage }} / {{ trashTotalPages }} 页 · 共
              {{ trashTotal }} 张</span
            >
            <div>
              <button
                class="icon-button"
                aria-label="上一页"
                :disabled="trashPage <= 1"
                @click="changeTrashPage(trashPage - 1)"
              >
                <ChevronLeft :size="18" /></button
              ><button
                class="icon-button"
                aria-label="下一页"
                :disabled="trashPage >= trashTotalPages"
                @click="changeTrashPage(trashPage + 1)"
              >
                <ChevronRight :size="18" />
              </button>
            </div>
          </div>
        </template>
        <template v-if="section === 'storages'">
          <div class="page-heading">
            <div>
              <div class="eyebrow">STORAGE</div>
              <h1>图片的存储，由你决定。</h1>
              <p>连接本地磁盘与对象存储，统一管理图片。</p>
            </div>
            <button class="primary" @click="showStorageForm = true">
              <Plus :size="18" />添加存储
            </button>
          </div>
          <div class="info-strip">
            <ShieldCheck :size="18" />
            <p>存储密钥加密保存。切换默认存储后，已有图片继续使用原存储。</p>
          </div>
          <div class="storage-grid">
            <article v-for="s in storages" :key="s.id" class="storage-card">
              <div class="storage-card-top">
                <div class="storage-type-icon">
                  <ThemeIcon
                    v-if="s.kind === 'local'"
                    name="storage"
                    :theme="theme"
                    :size="25"
                  /><Server
                    v-else
                    :size="25"
                  />
                </div>
                <span v-if="s.is_default" class="default-badge"
                  ><span class="status-dot"></span>默认上传</span
                >
              </div>
              <h2>{{ s.name }}</h2>
              <span class="storage-kind">{{
                {
                  local: "本地磁盘",
                  minio: "MinIO",
                  s3: "Amazon S3 / S3 兼容",
                  oss: "阿里云 OSS",
                }[s.kind]
              }}</span>
              <dl>
                <div>
                  <dt>{{ s.kind === "local" ? "目录" : "Bucket" }}</dt>
                  <dd>
                    {{
                      s.kind === "local"
                        ? "./data/uploads/" + s.id.slice(0, 8) + "…"
                        : s.config.bucket
                    }}
                  </dd>
                </div>
                <div>
                  <dt>图片记录</dt>
                  <dd>{{ s.image_count }} 张</dd>
                </div>
                <div v-if="s.config.endpoint">
                  <dt>Endpoint</dt>
                  <dd :title="s.config.endpoint">{{ s.config.endpoint }}</dd>
                </div>
              </dl>
              <div class="storage-actions">
                <button
                  class="text-button"
                  :disabled="testing === s.id"
                  @click="testStorage(s)"
                >
                  <LoaderCircle
                    v-if="testing === s.id"
                    :size="14"
                    class="spin"
                  />{{ testing === s.id ? "测试中…" : "测试连接" }}</button
                ><button
                  v-if="!s.is_default"
                  class="text-button"
                  @click="setDefault(s)"
                >
                  设为默认</button
                ><button
                  v-if="!s.is_default"
                  class="icon-button danger-hover"
                  :aria-label="'移除存储 ' + s.name"
                  @click="deleteStorage(s)"
                >
                  <Trash2 :size="16" />
                </button>
              </div>
            </article>
          </div>
        </template>
        <template v-if="section === 'tokens'">
          <div class="page-heading">
            <div>
              <div class="eyebrow">ACCESS TOKENS</div>
              <h1>连接你的上传工具。</h1>
              <p>为 PicGo、脚本和其他客户端创建独立的上传凭证。</p>
            </div>
            <button
              class="primary"
              @click="
                showTokenForm = true;
                newToken = '';
              "
            >
              <Plus :size="18" />创建凭证
            </button>
          </div>
          <div class="info-strip">
            <ThemeIcon name="token" :theme="theme" :size="18" />
            <p>凭证仅用于上传图片。创建后显示一次，请妥善保存。</p>
          </div>
          <div v-if="tokens.length" class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>凭证名称</th>
                  <th>创建时间</th>
                  <th>最后使用</th>
                  <th><span class="visually-hidden">操作</span></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="token in tokens" :key="token.id">
                  <td>
                    <span class="token-name"
                      ><ThemeIcon name="token" :theme="theme" :size="16" />{{ token.name }}</span
                    >
                  </td>
                  <td>{{ date(token.created_at) }}</td>
                  <td>{{ date(token.last_used_at) }}</td>
                  <td>
                    <button
                      class="text-button danger-text"
                      @click="revokeToken(token)"
                    >
                      撤销
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <section v-else class="empty-state">
            <div class="empty-icon">
              <ThemeIcon name="token" :theme="theme" :size="30" />
            </div>
            <h2>创建第一个上传凭证</h2>
            <p>把图坞连接到 PicGo，让上传更顺手。</p>
            <button class="text-button" @click="showTokenForm = true">
              创建凭证 <ArrowUpRight :size="15" />
            </button>
          </section>
        </template>
        <template v-if="section === 'guide'">
          <div class="page-heading">
            <div>
              <div class="eyebrow">INTEGRATIONS</div>
              <h1>从你习惯的地方上传。</h1>
              <p>使用 PicGo 插件，或直接调用上传接口。</p>
            </div>
          </div>
          <section class="guide-card">
            <div class="guide-icon"><ThemeIcon name="upload" :theme="theme" :size="23" /></div>
            <h2>连接 PicGo</h2>
            <p>
              在项目仓库下载 <code>picgo-plugin-picdock</code> 文件夹，通过
              PicGo 的「插件设置 → 导入本地插件」导入。然后在图床设置中选择
              PicDock。
            </p>
            <div class="config-line">
              <span>Server URL</span><code>{{ info.public_url }}</code
              ><button
                class="icon-button"
                aria-label="复制服务器地址"
                @click="copy(info.public_url)"
              >
                <Copy :size="16" />
              </button>
            </div>
            <div class="config-line">
              <span>Token</span><span>在「上传凭证」中创建并复制</span
              ><button class="text-button" @click="changeSection('tokens')">
                管理凭证 <ArrowUpRight :size="14" />
              </button>
            </div>
            <div class="config-line">
              <span>Storage ID</span><span>可选，留空使用默认存储</span>
            </div>
            <a
              class="text-button inline-link"
              href="https://github.com/wm1634208243/PicDock"
              target="_blank"
              rel="noopener noreferrer"
              >查看项目与完整文档 <ExternalLink :size="14"
            /></a>
          </section>
          <section class="guide-card">
            <div class="guide-icon"><ThemeIcon name="guide" :theme="theme" :size="23" /></div>
            <h2>HTTP 上传接口</h2>
            <p>
              发送 <code>multipart/form-data</code> 请求，文件字段为
              <code>file</code>，通过 Bearer Token 鉴权。响应中的
              <code>data.url</code> 为图片直链。
            </p>
            <div class="code-block">
              <button
                class="icon-button"
                aria-label="复制 curl 示例"
                @click="copy(curlExample)"
              >
                <Copy :size="16" />
              </button>
              <pre>{{ curlExample }}</pre>
            </div>
            <p class="subtle">
              可添加 <code>storage_id</code> 表单字段指定存储。支持
              JPG、PNG、GIF 和 WebP。
            </p>
          </section>
        </template>
        <footer class="content-footer">
          <span>PicDock</span><span>你的图片，你的存储。</span
          ><a
            href="https://github.com/wm1634208243/PicDock"
            target="_blank"
            rel="noopener noreferrer"
            >GitHub <ArrowUpRight :size="12"
          /></a>
        </footer>
      </main>
    </div>
  </div>
  <div
    v-if="notice"
    role="status"
    class="toast"
    :class="{ error: notice.error }"
  >
    <CheckCircle2 v-if="!notice.error" :size="18" /><X
      v-else
      :size="18"
    /><span>{{ notice.message }}</span
    ><button class="icon-button" aria-label="关闭提示" @click="notice = null">
      <X :size="15" />
    </button>
  </div>
  <div
    v-if="selectedImage"
    class="modal-backdrop"
    @click.self="selectedImage = null"
  >
    <section
      class="modal image-modal"
      role="dialog"
      aria-modal="true"
      aria-label="图片详情"
    >
      <div class="modal-heading">
        <h2>图片详情</h2>
        <button
          class="icon-button"
          aria-label="关闭图片详情"
          @click="selectedImage = null"
        >
          <X :size="20" />
        </button>
      </div>
      <div class="detail-preview checkerboard">
        <img :src="selectedImage.url" :alt="selectedImage.filename" />
      </div>
      <div class="detail-body">
        <h3>{{ selectedImage.filename }}</h3>
        <p>
          {{ selectedImage.width }} × {{ selectedImage.height }} ·
          {{ bytes(selectedImage.size) }} · {{ selectedImage.storage_name }}
        </p>
        <p class="subtle">{{ date(selectedImage.created_at) }}</p>
        <label
          >图片直链
          <div class="copy-field">
            <input
              readonly
              :value="selectedImage.url"
              @focus="$event.target.select()"
            /><button
              class="icon-button"
              aria-label="复制图片直链"
              @click="copy(selectedImage.url)"
            >
              <Copy :size="17" />
            </button></div
        ></label>
        <div class="detail-actions">
          <button class="secondary" @click="copy(selectedImage.markdown)">
            <Code :size="16" />复制 Markdown</button
          ><a
            class="secondary"
            :href="selectedImage.url"
            target="_blank"
            rel="noopener noreferrer"
            ><ExternalLink :size="16" />打开原图</a
          ><button
            class="icon-button danger-hover"
            aria-label="删除图片"
            @click="deleteImage(selectedImage)"
          >
            <Trash2 :size="18" />
          </button>
        </div>
      </div>
    </section>
  </div>
  <div
    v-if="showStorageForm"
    class="modal-backdrop"
    @click.self="!storageBusy && (showStorageForm = false)"
  >
    <section
      class="modal"
      role="dialog"
      aria-modal="true"
      aria-label="添加存储"
    >
      <div class="modal-heading">
        <h2>添加存储空间</h2>
        <button
          class="icon-button"
          :disabled="storageBusy"
          aria-label="关闭添加存储"
          @click="showStorageForm = false"
        >
          <X :size="20" />
        </button>
      </div>
      <form class="modal-body" @submit.prevent="createStorage">
        <div class="form-row">
          <label
            >名称<input
              v-model="storageForm.name"
              placeholder="例如，博客图片"
              required
              maxlength="120" /></label
          ><label
            >存储类型<select v-model="storageForm.kind">
              <option value="local">本地磁盘</option>
              <option value="minio">MinIO</option>
              <option value="s3">Amazon S3 / S3 兼容</option>
              <option value="oss">阿里云 OSS</option>
            </select></label
          >
        </div>
        <template v-if="storageForm.kind !== 'local'"
          ><label v-for="field in fields" :key="field.key"
            >{{ field.label
            }}<input
              v-model="storageForm.config[field.key]"
              :type="field.key === 'secret_key' ? 'password' : 'text'"
              :placeholder="field.placeholder"
              :required="
                ['bucket', 'access_key', 'secret_key'].includes(field.key) ||
                (field.key === 'endpoint' && storageForm.kind !== 's3')
              "
              autocomplete="off" /><span v-if="field.help" class="form-help">{{
              field.help
            }}</span></label
          ><label v-if="storageForm.kind === 's3'" class="checkbox-label"
            ><input
              v-model="storageForm.config.path_style"
              type="checkbox"
            />使用 Path-style 访问</label
          >
          <p class="form-help">
            Bucket 需要提前创建，保存后建议先运行「测试连接」。
          </p></template
        >
        <p v-else class="form-help">
          图片保存在挂载目录中的独立子目录，按存储实例隔离。
        </p>
        <div class="modal-actions">
          <button
            type="button"
            class="secondary"
            :disabled="storageBusy"
            @click="showStorageForm = false"
          >
            取消</button
          ><button class="primary" :disabled="storageBusy">
            <LoaderCircle v-if="storageBusy" :size="16" class="spin" />添加存储
          </button>
        </div>
      </form>
    </section>
  </div>
  <div
    v-if="showTokenForm"
    class="modal-backdrop"
    @click.self="!tokenBusy && ((showTokenForm = false), (newToken = ''))"
  >
    <section
      class="modal small-modal"
      role="dialog"
      aria-modal="true"
      aria-label="创建上传凭证"
    >
      <div class="modal-heading">
        <h2>{{ newToken ? "保存你的上传凭证" : "创建上传凭证" }}</h2>
        <button
          class="icon-button"
          :disabled="tokenBusy"
          aria-label="关闭凭证弹窗"
          @click="
            showTokenForm = false;
            newToken = '';
          "
        >
          <X :size="20" />
        </button>
      </div>
      <div v-if="newToken" class="modal-body">
        <p>请复制并保存此凭证，关闭后无法再次查看。</p>
        <div class="copy-field secret-field">
          <input
            readonly
            :value="newToken"
            aria-label="新上传凭证"
            @focus="$event.target.select()"
          /><button
            class="icon-button"
            aria-label="复制上传凭证"
            @click="copy(newToken)"
          >
            <Copy :size="17" />
          </button>
        </div>
        <button
          class="primary full"
          @click="
            showTokenForm = false;
            newToken = '';
          "
        >
          我已保存
        </button>
      </div>
      <form v-else class="modal-body" @submit.prevent="createToken">
        <label
          >凭证名称<input
            v-model="tokenName"
            placeholder="例如，MacBook PicGo"
            required
            maxlength="120"
        /></label>
        <p class="form-help">为每个客户端创建独立凭证，方便单独撤销。</p>
        <button class="primary full" :disabled="tokenBusy">
          <LoaderCircle v-if="tokenBusy" :size="16" class="spin" />创建凭证
        </button>
      </form>
    </section>
  </div>
  <div
    v-if="showPasswordForm"
    class="modal-backdrop"
    @click.self="closePasswordForm"
  >
    <section
      class="modal small-modal"
      role="dialog"
      aria-modal="true"
      aria-label="修改密码"
    >
      <div class="modal-heading">
        <h2>修改密码</h2>
        <button
          class="icon-button"
          :disabled="passwordBusy"
          aria-label="关闭修改密码"
          @click="closePasswordForm"
        >
          <X :size="20" />
        </button>
      </div>
      <form class="modal-body" @submit.prevent="changePassword">
        <label
          >当前密码<input
            v-model="passwordForm.current_password"
            type="password"
            autocomplete="current-password"
            required
            maxlength="72"
        /></label>
        <label
          >新密码<input
            v-model="passwordForm.new_password"
            type="password"
            autocomplete="new-password"
            required
            minlength="12"
            maxlength="72"
        /></label>
        <label
          >确认新密码<input
            v-model="passwordForm.confirm_password"
            type="password"
            autocomplete="new-password"
            required
            minlength="12"
            maxlength="72"
        /></label>
        <p class="form-help">新密码长度为 12–72 个字符。修改后其他登录会话将失效。</p>
        <div class="modal-actions">
          <button
            type="button"
            class="secondary"
            :disabled="passwordBusy"
            @click="closePasswordForm"
          >
            取消</button
          ><button class="primary" :disabled="passwordBusy">
            <LoaderCircle v-if="passwordBusy" :size="16" class="spin" />保存新密码
          </button>
        </div>
      </form>
    </section>
  </div>
  <div v-if="confirmation" class="modal-backdrop confirmation-backdrop">
    <section
      class="modal small-modal"
      role="dialog"
      aria-modal="true"
      :aria-label="confirmation.title"
    >
      <div class="modal-heading">
        <h2>{{ confirmation.title }}</h2>
      </div>
      <div class="modal-body">
        <p>{{ confirmation.message }}</p>
        <div class="modal-actions">
          <button
            class="secondary"
            :disabled="confirming"
            @click="confirmation = null"
          >
            取消</button
          ><button
            class="danger-button"
            :disabled="confirming"
            @click="confirmAction"
          >
            <LoaderCircle v-if="confirming" :size="16" class="spin" />确认
          </button>
        </div>
      </div>
    </section>
  </div>
</template>
