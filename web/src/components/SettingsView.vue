<script setup>
import { computed, reactive, ref, watch } from "vue";
import {
  Download,
  KeyRound,
  LoaderCircle,
  Package,
  Pencil,
  Plus,
  Save,
  SlidersHorizontal,
  Trash2,
  Upload,
} from "@lucide/vue";
import { api, formatBytes, formatDate, tryCopy } from "../lib/api.js";
import {
  CONTROL_SHAPE_OPTIONS,
  customSkins,
  downloadSkinTemplate,
  exportSkinJson,
  exportSkinZipUrl,
  GALLERY_LAYOUT_OPTIONS,
  LAYOUT_OPTIONS,
  NAV_STYLE_OPTIONS,
  prefs,
  setPref,
  skinSwatches,
  THEME_OPTIONS,
} from "../lib/prefs.js";

const GALLERY_LAYOUT_LABELS = Object.fromEntries(GALLERY_LAYOUT_OPTIONS.map((o) => [o.id, o.label]));
const NAV_STYLE_LABELS = Object.fromEntries(NAV_STYLE_OPTIONS.map((o) => [o.id, o.label]));
const CONTROL_SHAPE_LABELS = Object.fromEntries(CONTROL_SHAPE_OPTIONS.map((o) => [o.id, o.label]));

const props = defineProps({
  username: { type: String, default: "admin" },
  avatarUrl: { type: String, default: "" },
  serverSettings: { type: Object, required: true },
});
const emit = defineEmits([
  "settings-updated",
  "avatar-updated",
  "open-password",
  "open-studio",
  "open-docs",
  "delete-skin",
  "notify",
]);

const sysInfo = ref(null);
const saving = ref(false);
const importingBackup = ref(false);
const backupFileInput = ref(null);

const totpEnabled = ref(false);
const totpSetupData = ref(null);
const totpCode = ref("");
const totpDisablePassword = ref("");
const totpDisableCode = ref("");
const totpBusy = ref(false);

const auditLogs = ref([]);
const auditLoaded = ref(false);
const auditLoading = ref(false);

const form = reactive({
  trash_retention_days: 30,
  dedupe_mode: "off",
  hotlink_allowlist: "",
  custom_copy_template: "![{alt}]({url})",
  strip_exif: true,
  image_cache_seconds: 300,
});

watch(
  () => props.serverSettings,
  (val) => {
    if (!val) return;
    form.trash_retention_days = val.trash_retention_days ?? 30;
    form.dedupe_mode = val.dedupe_mode || "off";
    form.hotlink_allowlist = val.hotlink_allowlist || "";
    form.custom_copy_template = val.custom_copy_template || "![{alt}]({url})";
    form.strip_exif = val.strip_exif !== false;
    form.image_cache_seconds = val.image_cache_seconds ?? 300;
  },
  { immediate: true, deep: true },
);

async function loadInfo() {
  try {
    sysInfo.value = await api("system/info");
  } catch {
    /* ignore */
  }
  try {
    const res = await api("2fa/status");
    totpEnabled.value = Boolean(res?.enabled);
  } catch {
    /* ignore */
  }
}

loadInfo();

async function loadAuditLogs() {
  auditLoading.value = true;
  try {
    const res = await api("audit/list", { limit: 30 });
    auditLogs.value = res.items || [];
    auditLoaded.value = true;
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    auditLoading.value = false;
  }
}

async function onImportBackup(event) {
  const file = event.target?.files?.[0];
  if (event.target) event.target.value = "";
  if (!file) return;
  importingBackup.value = true;
  try {
    const text = await file.text();
    const parsed = JSON.parse(text);
    const res = await api("system/import", parsed);
    emit(
      "notify",
      `元数据恢复完成：设置 ${res.settings} 项，相册 ${res.albums} 个，图片 ${res.images} 条` +
        (res.skipped_images ? `（跳过 ${res.skipped_images} 条）` : ""),
    );
    await loadInfo();
  } catch (error) {
    emit("notify", error.message || "导入失败，请确认备份文件有效", true);
  } finally {
    importingBackup.value = false;
  }
}

async function startTotpSetup() {
  totpBusy.value = true;
  try {
    totpSetupData.value = await api("2fa/setup");
    totpCode.value = "";
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    totpBusy.value = false;
  }
}

async function enableTotp() {
  totpBusy.value = true;
  try {
    await api("2fa/enable", { code: totpCode.value.trim() });
    totpEnabled.value = true;
    totpSetupData.value = null;
    totpCode.value = "";
    emit("notify", "两步验证（2FA）已开启");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    totpBusy.value = false;
  }
}

async function disableTotp() {
  totpBusy.value = true;
  try {
    await api("2fa/disable", {
      password: totpDisablePassword.value,
      code: totpDisableCode.value.trim(),
    });
    totpEnabled.value = false;
    totpDisablePassword.value = "";
    totpDisableCode.value = "";
    emit("notify", "两步验证（2FA）已关闭");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    totpBusy.value = false;
  }
}

async function copyText(val, label) {
  if (await tryCopy(val)) {
    emit("notify", `已复制${label}`);
  }
}

const avatarBusy = ref(false);
const avatarFileInput = ref(null);
const avatarUrlInput = ref("");

watch(
  () => props.avatarUrl,
  (val) => {
    avatarUrlInput.value = val && !val.startsWith("data:") ? val : "";
  },
  { immediate: true },
);

async function cropAvatarDataUrl(file) {
  const bitmap = await createImageBitmap(file);
  const size = 256;
  const side = Math.min(bitmap.width, bitmap.height);
  const sx = Math.floor((bitmap.width - side) / 2);
  const sy = Math.floor((bitmap.height - side) / 2);
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("浏览器不支持画布处理");
  ctx.drawImage(bitmap, sx, sy, side, side, 0, 0, size, size);
  if (bitmap.close) bitmap.close();
  let dataUrl = canvas.toDataURL("image/webp", 0.86);
  if (!dataUrl.startsWith("data:image/webp")) {
    dataUrl = canvas.toDataURL("image/jpeg", 0.86);
  }
  return dataUrl;
}

async function onPickAvatar(event) {
  const file = event.target?.files?.[0];
  if (event.target) event.target.value = "";
  if (!file) return;
  if (!file.type || !file.type.startsWith("image/")) {
    emit("notify", "请选择图片文件作为头像", true);
    return;
  }
  avatarBusy.value = true;
  try {
    const dataUrl = await cropAvatarDataUrl(file);
    const res = await api("avatar", { avatar_url: dataUrl });
    emit("avatar-updated", res.avatar_url || "");
    emit("notify", "头像已更新");
  } catch (error) {
    emit("notify", error.message || "上传头像失败", true);
  } finally {
    avatarBusy.value = false;
  }
}

async function saveAvatarUrl() {
  const val = avatarUrlInput.value.trim();
  if (!val) return;
  avatarBusy.value = true;
  try {
    const res = await api("avatar", { avatar_url: val });
    emit("avatar-updated", res.avatar_url || "");
    emit("notify", "头像链接已保存");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    avatarBusy.value = false;
  }
}

async function resetAvatar() {
  avatarBusy.value = true;
  try {
    await api("avatar", { avatar_url: "" });
    avatarUrlInput.value = "";
    emit("avatar-updated", "");
    emit("notify", "已恢复默认首字母头像");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    avatarBusy.value = false;
  }
}

const diskPercent = computed(() => {
  if (!sysInfo.value?.disk_total_bytes) return 0;
  const used = sysInfo.value.disk_total_bytes - sysInfo.value.disk_free_bytes;
  return Math.min(100, Math.round((used / sysInfo.value.disk_total_bytes) * 100));
});

async function saveServerSettings() {
  saving.value = true;
  try {
    const data = await api("settings", {
      trash_retention_days: Number(form.trash_retention_days),
      dedupe_mode: form.dedupe_mode,
      hotlink_allowlist: form.hotlink_allowlist,
      custom_copy_template: form.custom_copy_template,
      strip_exif: Boolean(form.strip_exif),
      image_cache_seconds: Number(form.image_cache_seconds),
    });
    emit("settings-updated", data);
    emit("notify", "服务端设置已保存");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>系统设置</h1>
      <p>集中管理本机界面偏好、服务端策略、空间诊断与账号安全。</p>
    </div>
  </div>

  <div class="settings-grid">
    <section class="card settings-card">
      <h2>界面与上传偏好（保存在当前浏览器）</h2>
      <div class="field">
        <div class="setting-info">
          <strong>界面皮肤</strong>
          <span>5 套内置皮肤各具独立排版、导航形态与视觉风格（杂志风顶置报刊导航、浅色产品悬浮圆角侧栏、深色工作台非对称摄影墙、紧凑后台高密度行表、照片优先毛玻璃拼图墙），支持跟随系统。</span>
        </div>
        <div class="skin-grid" role="radiogroup" aria-label="界面皮肤" style="margin-top: 8px">
          <button
            v-for="opt in THEME_OPTIONS"
            :key="opt.id"
            type="button"
            role="radio"
            class="skin-card"
            :aria-checked="prefs.theme === opt.id"
            :class="{ active: prefs.theme === opt.id }"
            @click="setPref('theme', opt.id)"
          >
            <div class="skin-swatches" aria-hidden="true">
              <span v-for="(color, idx) in opt.swatches" :key="idx" :style="{ background: color }"></span>
            </div>
            <strong>{{ opt.label }}</strong>
            <small>{{ opt.desc }}</small>
          </button>
        </div>
      </div>

      <div class="field" style="padding-top: 12px; border-top: 1px solid var(--border)">
        <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
          <div class="setting-info">
            <strong>自定义后台皮肤与主题包</strong>
            <span>支持调整布局/字体/密度/毛玻璃质感、上传 <code>.zip</code> 皮肤包（清单、CSS、预览图、壁纸与字体）或从 GitHub 安装（<button type="button" class="btn-link" style="padding: 0; font-size: 12px" @click="$emit('open-docs', 'theme-docs')">查看开发文档</button>）。</span>
          </div>
          <div class="toolbar-group">
            <button type="button" class="btn btn-primary btn-sm" @click="$emit('open-studio', null, 'studio')">
              <Plus :size="14" />新建主题
            </button>
            <button type="button" class="btn btn-secondary btn-sm" @click="$emit('open-studio', null, 'import')">
              <Upload :size="14" />安装主题包
            </button>
            <button type="button" class="btn btn-ghost btn-sm" @click="downloadSkinTemplate">
              <Download :size="14" />v2 清单模板
            </button>
          </div>
        </div>
        <div v-if="customSkins.length" class="theme-pack-grid" style="margin-top: 10px">
          <article
            v-for="skin in customSkins"
            :key="skin.id"
            class="theme-pack-card"
            :class="{ active: prefs.theme === skin.id }"
          >
            <div class="theme-pack-preview">
              <img v-if="skin.preview" :src="skin.preview" :alt="skin.name + ' 预览'" />
              <div
                v-else
                class="theme-pack-mockup"
                :class="{ 'is-topbar': skin.layout === 'topbar' }"
                :style="{ background: skinSwatches(skin)[0] }"
              >
                <div
                  class="theme-pack-mockup-nav"
                  :style="{ background: skinSwatches(skin)[3] }"
                ></div>
                <div
                  class="theme-pack-mockup-body"
                  :style="{ background: skinSwatches(skin)[1] }"
                >
                  <div
                    class="theme-pack-mockup-bar"
                    :style="{ background: skinSwatches(skin)[2] }"
                  ></div>
                  <div class="theme-pack-mockup-chips">
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                  </div>
                </div>
              </div>
            </div>
            <div class="theme-pack-body">
              <div class="theme-pack-title-row">
                <strong>{{ skin.name }}</strong>
                <span v-if="skin.version" class="badge mono">v{{ skin.version }}</span>
              </div>
              <small class="muted" style="font-size: 11.5px; line-height: 1.35">
                {{ skin.description || (skin.mode === 'dark' ? '深色自定义主题' : '浅色自定义主题') }}
              </small>
              <div class="theme-pack-meta">
                <span v-if="skin.author">{{ skin.author }}</span>
                <span class="badge">{{ skin.layout === 'topbar' ? '顶栏' : '侧栏' }}</span>
                <span v-if="skin.gallery_layout && skin.gallery_layout !== 'grid'" class="badge badge-accent">{{ GALLERY_LAYOUT_LABELS[skin.gallery_layout] || skin.gallery_layout }}</span>
                <span v-if="skin.nav_style && skin.nav_style !== 'default'" class="badge">{{ NAV_STYLE_LABELS[skin.nav_style] || skin.nav_style }}</span>
                <span v-if="skin.control_shape && skin.control_shape !== 'default'" class="badge">{{ CONTROL_SHAPE_LABELS[skin.control_shape] || skin.control_shape }}</span>
                <span v-if="skin.surface_style === 'glass'" class="badge badge-accent">毛玻璃</span>
                <span v-if="skin.font && skin.font !== 'sans'" class="badge">{{ skin.font === 'serif' ? '衬线' : '等宽' }}</span>
                <span v-if="skin.has_assets" class="badge">资源包</span>
              </div>
              <div class="theme-pack-actions">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="setPref('theme', skin.id)"
                >
                  {{ prefs.theme === skin.id ? "使用中" : "启用" }}
                </button>
                <button
                  v-if="skin.config_schema && skin.config_schema.length"
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'配置主题 ' + skin.name"
                  title="主题选项"
                  @click="$emit('open-studio', skin, 'config')"
                >
                  <SlidersHorizontal :size="13" />
                </button>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'编辑皮肤 ' + skin.name"
                  title="编辑"
                  @click="$emit('open-studio', skin, 'studio')"
                >
                  <Pencil :size="13" />
                </button>
                <a
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :href="exportSkinZipUrl(skin.id)"
                  :download="skin.id + '.picdock-theme.zip'"
                  :aria-label="'导出主题包 ' + skin.name"
                  title="导出 .zip 主题包"
                >
                  <Package :size="13" />
                </a>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'导出皮肤 ' + skin.name"
                  title="导出 JSON 清单"
                  @click="exportSkinJson(skin)"
                >
                  <Download :size="13" />
                </button>
                <button
                  type="button"
                  class="btn-icon danger"
                  style="width: 26px; height: 26px; margin-left: auto"
                  :aria-label="'删除皮肤 ' + skin.name"
                  title="删除"
                  @click="$emit('delete-skin', skin)"
                >
                  <Trash2 :size="13" />
                </button>
              </div>
            </div>
          </article>
        </div>
        <p v-else class="field-help" style="margin-top: 4px">
          尚未创建或安装自定义主题。点击上方「新建主题」可实时调整布局/字体/质感/配色，或「安装主题包」上传 <code>.zip</code> / <code>.json</code>。
        </p>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>内置皮肤导航布局</strong>
          <span>切换左侧边栏或顶部横栏导航（仅对内置皮肤生效，自定义主题使用自身布局设置）。</span>
        </div>
        <div class="segmented" role="group" aria-label="导航布局设置">
          <button
            v-for="opt in LAYOUT_OPTIONS"
            :key="opt.id"
            type="button"
            :class="{ active: prefs.layout === opt.id }"
            @click="setPref('layout', opt.id)"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>默认图库视图</strong>
          <span>与主题独立，随时可在图片库工具栏切换。</span>
        </div>
        <div class="segmented">
          <button type="button" :class="{ active: prefs.viewMode === 'grid' }" @click="setPref('viewMode', 'grid')">网格</button>
          <button type="button" :class="{ active: prefs.viewMode === 'table' }" @click="setPref('viewMode', 'table')">列表</button>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>上传后自动复制</strong>
          <span>控制上传完成后的剪贴板行为及默认格式。</span>
        </div>
        <div class="toolbar-group">
          <select class="select" :value="prefs.autoCopyMode" @change="setPref('autoCopyMode', $event.target.value)">
            <option value="all">上传后自动复制</option>
            <option value="single">仅单张时复制</option>
            <option value="off">关闭自动复制</option>
          </select>
          <select class="select" :value="prefs.autoCopyFormat" @change="setPref('autoCopyFormat', $event.target.value)">
            <option value="url">直链 URL</option>
            <option value="markdown">Markdown</option>
            <option value="html">HTML &lt;img&gt;</option>
            <option value="bbcode">BBCode</option>
            <option value="custom">自定义模板</option>
          </select>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>浏览器端自动转为 WebP</strong>
          <span>上传 JPEG/PNG 前在本地转换（GIF 动图不受影响；若转换后变大则保留原图）。</span>
        </div>
        <div class="toolbar-group">
          <label class="inline-check">
            <input type="checkbox" :checked="prefs.autoWebP" @change="setPref('autoWebP', $event.target.checked)" />
            <span>启用</span>
          </label>
          <span class="muted" style="font-size: 12px">质量 {{ prefs.webpQuality }}%</span>
          <input
            type="range"
            min="50"
            max="95"
            step="1"
            :value="prefs.webpQuality"
            @input="setPref('webpQuality', Number($event.target.value))"
          />
        </div>
      </div>
    </section>

    <form class="card settings-card" @submit.prevent="saveServerSettings">
      <h2>服务端策略（保存在 PostgreSQL）</h2>
      <div class="form-grid-2">
        <label class="field">
          <span class="field-label">回收站自动清空周期</span>
          <select v-model.number="form.trash_retention_days" class="input">
            <option :value="0">永不自动清空</option>
            <option :value="1">1 天后物理删除</option>
            <option :value="7">7 天后物理删除</option>
            <option :value="30">30 天后物理删除</option>
            <option :value="90">90 天后物理删除</option>
            <option :value="180">180 天后物理删除</option>
            <option :value="365">365 天后物理删除</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">SHA-256 重复图片策略</span>
          <select v-model="form.dedupe_mode" class="input">
            <option value="off">允许重复保存</option>
            <option value="reuse">自动复用已有图片（秒传）</option>
          </select>
        </label>
      </div>
      <label class="field">
        <span class="field-label">自定义复制模板</span>
        <input v-model="form.custom_copy_template" class="input mono" placeholder="![{alt}]({url})" maxlength="500" />
        <span class="field-help">支持变量：<code>{url}</code>、<code>{name}</code>、<code>{alt}</code>。</span>
      </label>
      <label class="field">
        <span class="field-label">防盗链 Referer 白名单（可选）</span>
        <textarea
          v-model="form.hotlink_allowlist"
          class="textarea"
          placeholder="留空表示允许所有来源。多个域名用逗号或换行分隔，支持通配符，例如：&#10;example.com&#10;*.blog.com"
        ></textarea>
        <span class="field-help">空 Referer（如浏览器直接打开直链）默认放行；本站点 <code>PUBLIC_URL</code> 域名始终放行。</span>
      </label>
      <div class="setting-row" style="padding: 8px 0">
        <div class="setting-info">
          <strong>上传时自动清除 JPEG EXIF/GPS 隐私元数据</strong>
          <span>无损剥离手机照片中的 GPS 经纬度、相机型号与拍摄信息，同时自动保留方向（Orientation）标签避免竖拍照片倒转。</span>
        </div>
        <label class="inline-check">
          <input v-model="form.strip_exif" type="checkbox" />
          <span>{{ form.strip_exif ? "已开启" : "已关闭" }}</span>
        </label>
      </div>
      <div class="setting-row" style="padding: 8px 0">
        <div class="setting-info">
          <strong>直链浏览器 / CDN 缓存时长</strong>
          <span>控制 <code>/i/</code>、<code>/t/</code>、<code>/v/</code> 响应头的 <code>Cache-Control</code>（UUID 直链内容不变，调长可显著降低回源压力）。</span>
        </div>
        <select v-model.number="form.image_cache_seconds" class="select" aria-label="直链缓存时长">
          <option :value="0">不缓存（no-cache）</option>
          <option :value="300">5 分钟（默认）</option>
          <option :value="3600">1 小时</option>
          <option :value="86400">1 天</option>
          <option :value="604800">7 天</option>
          <option :value="2592000">30 天</option>
        </select>
      </div>
      <div>
        <button type="submit" class="btn btn-primary" :disabled="saving">
          <LoaderCircle v-if="saving" :size="15" class="spin" />
          <Save v-else :size="15" />
          保存服务端策略
        </button>
      </div>
    </form>

    <section class="card settings-card">
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap">
        <h2>系统状态与诊断</h2>
        <div style="display: flex; gap: 8px; flex-wrap: wrap">
          <a class="btn btn-secondary btn-sm" href="/api/system/export" download="picdock-metadata-backup.json">
            <Download :size="14" />导出元数据备份（JSON）
          </a>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="importingBackup"
            @click="backupFileInput?.click()"
          >
            <LoaderCircle v-if="importingBackup" :size="14" class="spin" />
            <Upload v-else :size="14" />
            导入元数据恢复
          </button>
          <input
            ref="backupFileInput"
            type="file"
            accept="application/json,.json"
            style="display: none"
            @change="onImportBackup"
          />
        </div>
      </div>
      <div v-if="sysInfo" class="stats-grid">
        <div class="card stat-card"><span>活跃图片</span><strong>{{ sysInfo.active_images }}</strong></div>
        <div class="card stat-card"><span>图库占用</span><strong>{{ formatBytes(sysInfo.active_bytes) }}</strong></div>
        <div class="card stat-card"><span>回收站</span><strong>{{ sysInfo.trash_images }}（{{ formatBytes(sysInfo.trash_bytes) }}）</strong></div>
        <div class="card stat-card"><span>相册 / 存储 / 凭证</span><strong>{{ sysInfo.album_count }} / {{ sysInfo.storage_count }} / {{ sysInfo.token_count }}</strong></div>
      </div>
      <dl v-if="sysInfo" class="kv-list">
        <div><dt>版本</dt><dd>v{{ sysInfo.version }}</dd></div>
        <div><dt>对外地址（PUBLIC_URL）</dt><dd class="mono">{{ sysInfo.public_url }}</dd></div>
        <div><dt>单文件上传上限</dt><dd>{{ sysInfo.max_upload_mb }} MB</dd></div>
        <div><dt>上次后台清理时间</dt><dd>{{ formatDate(sysInfo.last_cleanup_at, "尚未执行") }}</dd></div>
        <div v-if="sysInfo.disk_total_bytes">
          <dt>本地挂载盘剩余空间</dt>
          <dd>{{ formatBytes(sysInfo.disk_free_bytes) }} / {{ formatBytes(sysInfo.disk_total_bytes) }}（已用 {{ diskPercent }}%）</dd>
        </div>
      </dl>
      <div v-if="sysInfo?.disk_total_bytes" class="progress-bar wide">
        <div :style="{ width: diskPercent + '%' }"></div>
      </div>
    </section>

    <section class="card settings-card">
      <h2>账号安全与两步验证（2FA）</h2>
      <div class="setting-row">
        <div style="display: flex; align-items: center; gap: 12px; min-width: 0">
          <span class="avatar avatar-lg">
            <img v-if="avatarUrl" :src="avatarUrl" alt="" />
            <template v-else>{{ (username || "A").slice(0, 1) }}</template>
          </span>
          <div class="setting-info">
            <strong>当前管理员：{{ username }}</strong>
            <span>支持上传本地图片（自动居中裁切为 256×256）或直接填写图床直链作为头像。</span>
          </div>
        </div>
        <div style="display: flex; gap: 8px; flex-wrap: wrap">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="avatarBusy"
            @click="avatarFileInput?.click()"
          >
            <LoaderCircle v-if="avatarBusy" :size="14" class="spin" />
            <Upload v-else :size="14" />
            上传头像
          </button>
          <button
            v-if="avatarUrl"
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="avatarBusy"
            @click="resetAvatar"
          >
            恢复默认
          </button>
          <button type="button" class="btn btn-secondary btn-sm" @click="$emit('open-password')">
            <KeyRound :size="14" />修改密码
          </button>
          <input
            ref="avatarFileInput"
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            style="display: none"
            @change="onPickAvatar"
          />
        </div>
      </div>

      <form
        style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center; padding-top: 6px"
        @submit.prevent="saveAvatarUrl"
      >
        <input
          v-model="avatarUrlInput"
          class="input mono"
          style="flex: 1; min-width: 220px"
          placeholder="或粘贴头像直链（https://... 或 /i/...）"
          maxlength="1024"
        />
        <button type="submit" class="btn btn-secondary btn-sm" :disabled="avatarBusy || !avatarUrlInput.trim()">
          使用直链头像
        </button>
      </form>

      <div class="setting-row" style="border-top: 1px solid var(--border); padding-top: 12px; margin-top: 8px">
        <div class="setting-info">
          <strong>TOTP 两步验证（2FA）</strong>
          <span>{{ totpEnabled ? "已开启：登录时需输入手机验证器（Google Authenticator / 1Password 等）生成的 6 位动态码。" : "未开启：建议绑定 TOTP 验证器以防密码泄露。" }}</span>
        </div>
        <button
          v-if="!totpEnabled && !totpSetupData"
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="totpBusy"
          @click="startTotpSetup"
        >
          开启 2FA
        </button>
      </div>

      <div v-if="totpSetupData && !totpEnabled" style="display: grid; gap: 10px; padding: 12px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border)">
        <div style="font-size: 13px">
          1. 在验证器 App 中手动输入以下密钥（或复制 <code>otpauth://</code> 链接导入）：
        </div>
        <div style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center">
          <code class="mono" style="font-size: 13px; padding: 4px 8px; background: var(--surface); border-radius: 6px; border: 1px solid var(--border)">{{ totpSetupData.secret }}</code>
          <button type="button" class="btn btn-ghost btn-sm" @click="copyText(totpSetupData.secret, '密钥')">复制密钥</button>
          <button type="button" class="btn btn-ghost btn-sm" @click="copyText(totpSetupData.otpauth_uri, 'otpauth 链接')">复制 otpauth 链接</button>
        </div>
        <form style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center" @submit.prevent="enableTotp">
          <input
            v-model="totpCode"
            class="input mono"
            style="max-width: 180px"
            placeholder="输入 6 位验证码"
            inputmode="numeric"
            maxlength="6"
            required
          />
          <button type="submit" class="btn btn-primary btn-sm" :disabled="totpBusy">验证并启用</button>
          <button type="button" class="btn btn-ghost btn-sm" @click="totpSetupData = null">取消</button>
        </form>
      </div>

      <form
        v-if="totpEnabled"
        style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center; padding-top: 8px"
        @submit.prevent="disableTotp"
      >
        <input
          v-model="totpDisablePassword"
          type="password"
          class="input"
          style="max-width: 190px"
          placeholder="当前密码"
          required
        />
        <input
          v-model="totpDisableCode"
          type="text"
          inputmode="numeric"
          class="input mono"
          style="max-width: 150px"
          placeholder="6 位动态码"
          maxlength="6"
          required
        />
        <button type="submit" class="btn btn-danger-outline btn-sm" :disabled="totpBusy">关闭 2FA</button>
      </form>
    </section>

    <section class="card settings-card">
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap">
        <div>
          <h2>安全审计日志</h2>
          <p class="muted" style="font-size: 12.5px; margin: 2px 0 0">记录登录、密码/2FA 变更、凭证、备份恢复与回收站清理等敏感操作（自动保留 180 天）。</p>
        </div>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="auditLoading" @click="loadAuditLogs">
          <LoaderCircle v-if="auditLoading" :size="14" class="spin" />
          {{ auditLoaded ? "刷新日志" : "查看最近记录" }}
        </button>
      </div>
      <div v-if="auditLoaded" style="margin-top: 10px; overflow-x: auto">
        <p v-if="!auditLogs.length" class="muted" style="font-size: 13px">暂无审计记录。</p>
        <table v-else class="table" style="font-size: 12.5px">
          <thead>
            <tr>
              <th>时间</th>
              <th>操作</th>
              <th>主体</th>
              <th>目标 / 详情</th>
              <th>IP</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in auditLogs" :key="item.id">
              <td class="mono">{{ formatDate(item.created_at) }}</td>
              <td><code>{{ item.action }}</code></td>
              <td>{{ item.actor }}</td>
              <td class="mono">{{ item.target }}{{ item.detail ? ` (${item.detail})` : "" }}</td>
              <td class="mono">{{ item.ip || "—" }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
