<script setup>
import { computed, reactive, ref, watch } from "vue";
import {
  Check,
  Download,
  ExternalLink,
  Globe,
  LoaderCircle,
  Save,
  ShieldAlert,
  SlidersHorizontal,
  Trash2,
  Upload,
  X,
} from "@lucide/vue";
import { api } from "../lib/api.js";

const props = defineProps({
  serverSettings: { type: Object, required: true },
  albums: { type: Array, default: () => [] },
});
const emit = defineEmits(["settings-updated", "ask", "notify"]);

const themes = ref([]);
const loading = ref(false);
const savingSettings = ref(false);
const uploading = ref(false);
const draggingZip = ref(false);
const remoteUrl = ref("");
const fileInput = ref(null);

const configModalTheme = ref(null);
const configDraft = reactive({});
const savingConfig = ref(false);

const form = reactive({
  public_gallery_enabled: false,
  public_gallery_scope: "albums",
  public_gallery_title: "PicDock 画廊",
  public_gallery_subtitle: "精选公开图片与相册",
  public_custom_head: "",
  public_custom_body: "",
});

watch(
  () => props.serverSettings,
  (val) => {
    if (!val) return;
    form.public_gallery_enabled = Boolean(val.public_gallery_enabled);
    form.public_gallery_scope = val.public_gallery_scope || "albums";
    form.public_gallery_title = val.public_gallery_title || "PicDock 画廊";
    form.public_gallery_subtitle = val.public_gallery_subtitle || "";
    form.public_custom_head = val.public_custom_head || "";
    form.public_custom_body = val.public_custom_body || "";
  },
  { immediate: true, deep: true },
);

const publicAlbumCount = computed(
  () => props.albums.filter((a) => a.is_public).length,
);

const managedFields = computed(() => {
  const cfg = configModalTheme.value?.configuration;
  if (!cfg || cfg.type !== "managed" || !Array.isArray(cfg.data)) return [];
  return cfg.data;
});

function parseSelectOptions(raw) {
  if (Array.isArray(raw)) {
    return raw.map((o) =>
      typeof o === "string"
        ? { label: o, value: o }
        : { label: o.label || o.name || o.value, value: o.value },
    );
  }
  return String(raw || "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean)
    .map((s) => ({ label: s, value: s }));
}

async function loadThemes() {
  loading.value = true;
  try {
    themes.value = await api("spa-themes/list");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    loading.value = false;
  }
}

loadThemes();

async function saveSettings() {
  savingSettings.value = true;
  try {
    const updated = await api("settings", {
      public_gallery_enabled: form.public_gallery_enabled,
      public_gallery_scope: form.public_gallery_scope,
      public_gallery_title: form.public_gallery_title.trim(),
      public_gallery_subtitle: form.public_gallery_subtitle.trim(),
      public_custom_head: form.public_custom_head,
      public_custom_body: form.public_custom_body,
    });
    emit("settings-updated", updated);
    emit("notify", "公开画廊设置已保存");
    await loadThemes();
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    savingSettings.value = false;
  }
}

async function handleUploadFile(file) {
  if (!file) return;
  if (!file.name.toLowerCase().endsWith(".zip")) {
    emit("notify", "请上传包含 picdock-spa-theme.json 与 dist/ 的 .zip 压缩包", true);
    return;
  }
  uploading.value = true;
  try {
    const fd = new FormData();
    fd.append("file", file);
    const installed = await api("spa-themes/upload", fd);
    emit("notify", `已安装 SPA 主题「${installed.name}」，点击启用即可切换`);
    await loadThemes();
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    uploading.value = false;
  }
}

async function onFileSelected(event) {
  const file = event.target.files?.[0];
  event.target.value = "";
  await handleUploadFile(file);
}

async function onDropFile(event) {
  draggingZip.value = false;
  const file = event.dataTransfer?.files?.[0];
  await handleUploadFile(file);
}

async function installFromGitHub() {
  const url = remoteUrl.value.trim();
  if (!url) return;
  uploading.value = true;
  try {
    const installed = await api("spa-themes/install-url", { url });
    remoteUrl.value = "";
    emit("notify", `已从 GitHub 安装 SPA 主题「${installed.name}」`);
    await loadThemes();
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    uploading.value = false;
  }
}

async function activateTheme(theme) {
  try {
    await api("spa-themes/activate", { short: theme.short });
    emit("settings-updated", {
      ...props.serverSettings,
      active_public_theme: theme.short,
    });
    emit("notify", `公开画廊已切换至主题「${theme.name}」`);
    await loadThemes();
  } catch (error) {
    emit("notify", error.message, true);
  }
}

function removeTheme(theme) {
  emit(
    "ask",
    "删除这个 SPA 主题包？",
    `将删除「${theme.name}」（${theme.short}）及其 dist/ 资源文件；如果正在使用，将自动回退到内置默认画廊。`,
    async () => {
      await api("spa-themes/delete", { short: theme.short });
      emit("notify", "SPA 主题已删除");
      await loadThemes();
    },
  );
}

function openConfig(theme) {
  const cfgType = theme.configuration?.type || "managed";
  if (cfgType === "redirect" && theme.configuration?.data) {
    window.open(theme.configuration.data, "_blank", "noopener,noreferrer");
    return;
  }
  configModalTheme.value = theme;
  for (const k of Object.keys(configDraft)) delete configDraft[k];
  const saved = theme.config_values || {};
  const fields = Array.isArray(theme.configuration?.data) ? theme.configuration.data : [];
  for (const f of fields) {
    if (!f.key || f.type === "title") continue;
    configDraft[f.key] = saved[f.key] !== undefined ? saved[f.key] : f.default;
  }
}

async function saveThemeConfig() {
  if (!configModalTheme.value) return;
  savingConfig.value = true;
  try {
    await api("spa-themes/settings", {
      short: configModalTheme.value.short,
      data: { ...configDraft },
    });
    emit("notify", `已保存「${configModalTheme.value.name}」的主题配置`);
    configModalTheme.value = null;
    await loadThemes();
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    savingConfig.value = false;
  }
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>公开画廊与 SPA 主题包</h1>
      <p>管理后台固定在 <code>/admin/</code>（始终锁定内置安全前端），公开画廊运行在 <code>/</code> 并支持热插拔完整前端 SPA 主题包。</p>
    </div>
    <div class="page-header-actions">
      <a
        href="https://github.com/wm1634208243/PicDock/blob/main/docs/theme-development.md"
        target="_blank"
        rel="noopener noreferrer"
        class="btn btn-ghost btn-sm"
      >
        开发文档
      </a>
      <a
        v-if="form.public_gallery_enabled"
        href="/"
        target="_blank"
        rel="noopener noreferrer"
        class="btn btn-primary btn-sm"
      >
        <ExternalLink :size="14" />打开公开画廊
      </a>
      <a
        href="/api/spa-themes/template"
        download="my-spa-theme.picdock-spa.zip"
        class="btn btn-secondary btn-sm"
      >
        <Download :size="14" />下载 SPA 开发模板
      </a>
    </div>
  </div>

  <div class="notice-banner" role="note">
    <ShieldAlert :size="17" style="flex-shrink: 0" />
    <span>
      <strong>安全提示：</strong>第三方 SPA 主题包包含独立编译的前端 JavaScript（<code>dist/</code>），仅应安装来自可信作者的主题包。管理后台 <code>/admin/</code> 始终锁定内置代码，不会被主题包覆盖。
    </span>
  </div>

  <div class="settings-grid">
    <form class="card settings-card" @submit.prevent="saveSettings">
      <h2>画廊开关与可见范围</h2>
      <div class="setting-row">
        <div class="setting-info">
          <strong>启用公开画廊（<code>/</code>）</strong>
          <span>关闭时访问根路径 <code>/</code> 会自动跳转至 <code>/admin/</code> 后台，不会向访客暴露任何图片列表。</span>
        </div>
        <label class="inline-check">
          <input v-model="form.public_gallery_enabled" type="checkbox" />
          <span>{{ form.public_gallery_enabled ? "已开启" : "已关闭" }}</span>
        </label>
      </div>

      <div class="form-grid-2">
        <label class="field">
          <span class="field-label">公开图片范围</span>
          <select v-model="form.public_gallery_scope" class="input">
            <option value="albums">仅公开已标记的相册（当前 {{ publicAlbumCount }} 个公开相册）</option>
            <option value="all">公开全部非回收站图片</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">画廊站点标题</span>
          <input v-model="form.public_gallery_title" class="input" maxlength="120" placeholder="PicDock 画廊" />
        </label>
      </div>

      <label class="field">
        <span class="field-label">副标题 / 简介</span>
        <input v-model="form.public_gallery_subtitle" class="input" maxlength="240" placeholder="精选公开图片与相册" />
      </label>

      <div class="form-grid-2">
        <label class="field">
          <span class="field-label">自定义 Head 片段（可选，注入 <code>&lt;/head&gt;</code> 前）</span>
          <textarea v-model="form.public_custom_head" class="textarea" placeholder="例如统计代码或自定义 meta"></textarea>
        </label>
        <label class="field">
          <span class="field-label">自定义 Body 片段（可选，注入 <code>&lt;/body&gt;</code> 前）</span>
          <textarea v-model="form.public_custom_body" class="textarea" placeholder="例如页脚备案或公告脚本"></textarea>
        </label>
      </div>

      <div>
        <button type="submit" class="btn btn-primary" :disabled="savingSettings">
          <LoaderCircle v-if="savingSettings" :size="15" class="spin" />
          <Save v-else :size="15" />
          保存画廊设置
        </button>
      </div>
    </form>

    <section class="card settings-card">
      <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
        <div>
          <h2>已安装的 SPA 主题包</h2>
          <p class="field-help" style="margin-top: 2px">
            每个主题包包含 <code>picdock-spa-theme.json</code> 与独立编译的 <code>dist/</code> 目录（可用 React / Vue / Svelte / 原生 JS 开发），存放于 <code>UPLOAD_DIR/.spa-themes/</code>。
          </p>
        </div>
      </div>

      <div v-if="loading" class="muted" style="padding: 16px 0">加载主题列表中…</div>
      <div v-else class="theme-pack-grid">
        <article
          v-for="theme in themes"
          :key="theme.short"
          class="theme-pack-card"
          :class="{ active: theme.active }"
        >
          <div class="theme-pack-preview">
            <img v-if="theme.preview_url" :src="theme.preview_url" :alt="theme.name + ' 预览'" />
            <div v-else class="theme-pack-mockup is-topbar" style="background: var(--bg-subtle)">
              <div class="theme-pack-mockup-nav" style="background: var(--accent)"></div>
              <div class="theme-pack-mockup-body" style="background: var(--surface)">
                <div class="theme-pack-mockup-bar" style="background: var(--accent)"></div>
                <div class="theme-pack-mockup-chips">
                  <span style="background: var(--accent)"></span>
                  <span style="background: var(--accent)"></span>
                  <span style="background: var(--accent)"></span>
                </div>
              </div>
            </div>
          </div>
          <div class="theme-pack-body">
            <div class="theme-pack-title-row">
              <strong>{{ theme.name }}</strong>
              <span v-if="theme.version" class="badge mono">v{{ theme.version }}</span>
            </div>
            <small class="muted" style="font-size: 11.5px; line-height: 1.35">
              {{ theme.description || theme.short }}
            </small>
            <div class="theme-pack-meta">
              <span class="mono">{{ theme.short }}</span>
              <span v-if="theme.author">· {{ theme.author }}</span>
              <span v-if="theme.builtin" class="badge">内置默认</span>
              <span v-if="theme.active" class="badge badge-ok">
                <Check :size="11" />当前使用
              </span>
            </div>
            <div class="theme-pack-actions">
              <button
                type="button"
                class="btn btn-sm"
                :class="theme.active ? 'btn-secondary' : 'btn-primary'"
                :disabled="theme.active"
                @click="activateTheme(theme)"
              >
                {{ theme.active ? "使用中" : "启用" }}
              </button>
              <button
                v-if="theme.configuration && (theme.configuration.type !== 'managed' || (Array.isArray(theme.configuration.data) && theme.configuration.data.length))"
                type="button"
                class="btn btn-secondary btn-sm"
                @click="openConfig(theme)"
              >
                <SlidersHorizontal :size="13" />配置
              </button>
              <button
                v-if="!theme.builtin"
                type="button"
                class="btn-icon danger"
                style="width: 26px; height: 26px; margin-left: auto"
                :aria-label="'删除 SPA 主题 ' + theme.name"
                @click="removeTheme(theme)"
              >
                <Trash2 :size="13" />
              </button>
            </div>
          </div>
        </article>
      </div>
    </section>

    <section class="card settings-card">
      <h2>安装新的 SPA 主题包（.zip）</h2>
      <div
        class="theme-dropzone"
        :class="{ dragging: draggingZip }"
        @dragover.prevent="draggingZip = true"
        @dragleave.prevent="draggingZip = false"
        @drop.prevent="onDropFile"
      >
        <Upload :size="22" class="muted" />
        <div style="font-size: 13.5px; font-weight: 500">
          拖拽上传完整 SPA 主题包（<code>.zip</code>，上限 32 MB）
        </div>
        <p class="field-help" style="max-width: 520px">
          目录需包含 <code>picdock-spa-theme.json</code> 清单和 <code>dist/index.html</code> 入口（兼容带单层顶层文件夹的 GitHub Release 压缩包）。
        </p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="uploading" @click="fileInput.click()">
          <LoaderCircle v-if="uploading" :size="14" class="spin" />
          <Upload v-else :size="14" />选择 .zip 主题包
        </button>
        <input ref="fileInput" type="file" accept=".zip,application/zip" class="sr-only" @change="onFileSelected" />
      </div>

      <div class="field">
        <span class="field-label">从 GitHub 仓库或 Release 远程安装（自动解析最新 Release 的 .zip）</span>
        <div style="display: flex; gap: 8px">
          <input
            v-model="remoteUrl"
            class="input mono"
            placeholder="https://github.com/owner/repo 或 Release .zip 直链"
          />
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="uploading || !remoteUrl.trim()"
            @click="installFromGitHub"
          >
            <Globe :size="14" />下载安装
          </button>
        </div>
      </div>
    </section>
  </div>

  <!-- Managed / Raw theme configuration modal -->
  <div v-if="configModalTheme" class="modal-backdrop" @click.self="!savingConfig && (configModalTheme = null)">
    <section
      class="modal"
      style="max-width: 580px"
      role="dialog"
      aria-modal="true"
      aria-label="SPA 主题配置"
    >
      <div class="modal-head">
        <h2>{{ configModalTheme.name }} · {{ configModalTheme.configuration?.name || "主题配置" }}</h2>
        <button type="button" class="btn-icon" aria-label="关闭主题配置" @click="configModalTheme = null">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <template v-if="configModalTheme.configuration?.type === 'raw'">
          <div class="field-help">该主题提供了自定义配置说明（<code>raw</code> 模式）：</div>
          <pre class="code-block" style="white-space: pre-wrap">{{ configModalTheme.configuration.data }}</pre>
        </template>
        <div v-else class="schema-config-list">
          <template v-for="field in managedFields" :key="field.key || field.name">
            <h3 v-if="field.type === 'title'" style="font-size: 13.5px; margin-top: 6px">{{ field.name }}</h3>
            <div v-else class="schema-config-row">
              <div class="schema-config-inline">
                <div style="flex: 1">
                  <strong style="font-size: 13px">{{ field.name || field.key }}</strong>
                  <div v-if="field.help" class="field-help">{{ field.help }}</div>
                </div>
                <label v-if="field.type === 'switch'" class="inline-check">
                  <input v-model="configDraft[field.key]" type="checkbox" />
                  <span>{{ configDraft[field.key] ? "开启" : "关闭" }}</span>
                </label>
                <label v-else-if="field.type === 'color'" class="color-chip">
                  <input v-model="configDraft[field.key]" type="color" />
                  <span class="mono">{{ configDraft[field.key] }}</span>
                </label>
                <select v-else-if="field.type === 'select'" v-model="configDraft[field.key]" class="select">
                  <option v-for="opt in parseSelectOptions(field.options)" :key="opt.value" :value="opt.value">
                    {{ opt.label }}
                  </option>
                </select>
                <input
                  v-else-if="field.type === 'number'"
                  v-model.number="configDraft[field.key]"
                  type="number"
                  class="input"
                  style="max-width: 140px"
                />
                <input
                  v-else-if="field.type !== 'textbox'"
                  v-model="configDraft[field.key]"
                  class="input"
                  style="max-width: 240px"
                />
              </div>
              <textarea
                v-if="field.type === 'textbox'"
                v-model="configDraft[field.key]"
                class="textarea"
                style="min-height: 70px"
              ></textarea>
            </div>
          </template>
        </div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn btn-secondary" @click="configModalTheme = null">关闭</button>
        <button
          v-if="configModalTheme.configuration?.type !== 'raw'"
          type="button"
          class="btn btn-primary"
          :disabled="savingConfig"
          @click="saveThemeConfig"
        >
          <LoaderCircle v-if="savingConfig" :size="14" class="spin" />
          保存配置
        </button>
      </div>
    </section>
  </div>
</template>
