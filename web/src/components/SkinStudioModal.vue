<script setup>
import { computed, reactive, ref, watch } from "vue";
import {
  Download,
  Eye,
  Globe,
  LoaderCircle,
  PanelLeft,
  PanelRight,
  SlidersHorizontal,
  Sparkles,
  Trash2,
  Upload,
  X,
} from "@lucide/vue";
import { api } from "../lib/api.js";
import {
  applyTheme,
  CONTROL_SHAPE_OPTIONS,
  DENSITY_OPTIONS,
  downloadSkinTemplate,
  FONT_OPTIONS,
  GALLERY_LAYOUT_OPTIONS,
  getActiveThemeBlueprint,
  LAYOUT_OPTIONS,
  NAV_STYLE_OPTIONS,
  prefs,
  renderCustomSkin,
  setPref,
  SKIN_PRESETS,
  SURFACE_OPTIONS,
} from "../lib/prefs.js";

const props = defineProps({
  open: { type: Boolean, default: false },
  editing: { type: Object, default: null },
  initialTab: { type: String, default: "studio" },
});
const emit = defineEmits(["close", "saved", "open-docs", "notify"]);

const tab = ref("studio");
const saving = ref(false);
const dockSide = ref("right");
const collapsed = ref(false);
const importText = ref("");
const remoteUrl = ref("");
const draggingZip = ref(false);
const galleryChoices = ref([]);
const loadingGallery = ref(false);
const fileInput = ref(null);

const RADIUS_PRESETS = [
  { label: "直角", sm: "0px", md: "0px", lg: "0px" },
  { label: "紧凑", sm: "4px", md: "6px", lg: "10px" },
  { label: "柔和", sm: "8px", md: "12px", lg: "16px" },
  { label: "圆润", sm: "12px", md: "16px", lg: "22px" },
];

const COLOR_FIELDS = [
  { key: "--bg", label: "页面底色" },
  { key: "--surface", label: "卡片背景" },
  { key: "--ink", label: "正文文字" },
  { key: "--accent", label: "主强调色" },
  { key: "--sidebar-bg", label: "导航背景" },
  { key: "--sidebar-ink", label: "导航文字" },
  { key: "--sidebar-active", label: "导航选中" },
  { key: "--border", label: "边框色" },
];

const form = reactive({
  id: "",
  name: "",
  description: "",
  author: "",
  version: "1.0.0",
  preview: "",
  mode: "light",
  layout: "sidebar",
  density: "normal",
  font: "sans",
  surface_style: "border",
  gallery_layout: "grid",
  nav_style: "default",
  control_shape: "default",
  variables: { ...SKIN_PRESETS[0].variables },
  wallpaper: "",
  wallpaper_blur: 4,
  wallpaper_opacity: 45,
  custom_css: "",
  config_schema: [],
  config_values: {},
});

const hasSchema = computed(
  () => Array.isArray(form.config_schema) && form.config_schema.length > 0,
);

function buildInitialConfigValues(schema, existing) {
  const out = {};
  for (const field of schema || []) {
    if (!field || !field.key) continue;
    if (existing && existing[field.key] !== undefined) {
      out[field.key] = existing[field.key];
    } else if (field.default !== undefined) {
      out[field.key] = field.default;
    } else if (field.type === "boolean") {
      out[field.key] = false;
    } else if (field.type === "range") {
      out[field.key] = field.min ?? 0;
    } else if (field.type === "select" && field.options?.length) {
      out[field.key] = field.options[0].value;
    } else {
      out[field.key] = "";
    }
  }
  return out;
}

const sourceLabel = ref("");

function hydrate(editing) {
  if (editing) {
    sourceLabel.value = "";
    form.id = editing.id || "";
    form.name = editing.name || "";
    form.description = editing.description || "";
    form.author = editing.author || "";
    form.version = editing.version || "1.0.0";
    form.preview = editing.preview || "";
    form.mode = editing.mode === "dark" ? "dark" : "light";
    form.layout = editing.layout || "sidebar";
    form.density = editing.density || "normal";
    form.font = editing.font || "sans";
    form.surface_style = editing.surface_style || "border";
    form.gallery_layout = editing.gallery_layout || "grid";
    form.nav_style = editing.nav_style || "default";
    form.control_shape = editing.control_shape || "default";
    const baseVars = getActiveThemeBlueprint(editing.mode === "dark" ? "dark" : "soft").variables;
    form.variables = {
      ...baseVars,
      ...(editing.variables || {}),
    };
    form.wallpaper = editing.wallpaper || "";
    form.wallpaper_blur = Number(editing.wallpaper_blur) || 0;
    form.wallpaper_opacity =
      editing.wallpaper_opacity !== undefined ? Number(editing.wallpaper_opacity) : 45;
    form.custom_css = editing.custom_css || "";
    form.config_schema = Array.isArray(editing.config_schema) ? editing.config_schema : [];
    form.config_values = buildInitialConfigValues(form.config_schema, editing.config_values);
  } else {
    const bp = getActiveThemeBlueprint(prefs.theme);
    sourceLabel.value = bp.sourceName || "";
    form.id = "";
    form.name = bp.name || "";
    form.description = bp.description || "";
    form.author = "";
    form.version = "1.0.0";
    form.preview = "";
    form.mode = bp.mode || "light";
    form.layout = bp.layout || "sidebar";
    form.density = bp.density || "normal";
    form.font = bp.font || "sans";
    form.surface_style = bp.surface_style || "border";
    form.gallery_layout = bp.gallery_layout || "grid";
    form.nav_style = bp.nav_style || "default";
    form.control_shape = bp.control_shape || "default";
    form.variables = { ...bp.variables };
    form.wallpaper = bp.wallpaper || "";
    form.wallpaper_blur = Number(bp.wallpaper_blur) || 0;
    form.wallpaper_opacity = bp.wallpaper_opacity !== undefined ? Number(bp.wallpaper_opacity) : 45;
    form.custom_css = bp.custom_css || "";
    form.config_schema = [];
    form.config_values = {};
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      collapsed.value = false;
      importText.value = "";
      remoteUrl.value = "";
      hydrate(props.editing);
      const requested = props.initialTab || "studio";
      tab.value = requested === "config" && !hasSchema.value ? "studio" : requested;
      loadGalleryChoices();
    } else {
      applyTheme(prefs.theme);
    }
  },
);

watch(
  () => ({
    mode: form.mode,
    layout: form.layout,
    density: form.density,
    font: form.font,
    surface_style: form.surface_style,
    gallery_layout: form.gallery_layout,
    nav_style: form.nav_style,
    control_shape: form.control_shape,
    variables: { ...form.variables },
    wallpaper: form.wallpaper,
    wallpaper_blur: form.wallpaper_blur,
    wallpaper_opacity: form.wallpaper_opacity,
    custom_css: form.custom_css,
    config_schema: form.config_schema,
    config_values: { ...form.config_values },
  }),
  (snap) => {
    if (!props.open || (tab.value !== "studio" && tab.value !== "config")) return;
    renderCustomSkin({
      id: "preview",
      ...snap,
    });
  },
  { deep: true },
);

async function loadGalleryChoices() {
  loadingGallery.value = true;
  try {
    const data = await api("images/list", { page: 1 });
    galleryChoices.value = (data.items || []).slice(0, 8);
  } catch {
    galleryChoices.value = [];
  } finally {
    loadingGallery.value = false;
  }
}

function applyPreset(preset) {
  if (!form.name) form.name = preset.name;
  form.description = preset.description;
  form.mode = preset.mode;
  form.layout = preset.layout || "sidebar";
  form.density = preset.density || "normal";
  form.font = preset.font || "sans";
  form.surface_style = preset.surface_style || "border";
  form.gallery_layout = preset.gallery_layout || "grid";
  form.nav_style = preset.nav_style || "default";
  form.control_shape = preset.control_shape || "default";
  form.variables = { ...preset.variables };
}

function applyRadius(r) {
  form.variables["--radius-sm"] = r.sm;
  form.variables["--radius"] = r.md;
  form.variables["--radius-lg"] = r.lg;
}

function pickWallpaper(img) {
  form.wallpaper = `/i/${img.id}.${img.extension}`;
}

function close() {
  applyTheme(prefs.theme);
  emit("close");
}

function safeHex(val, fallback) {
  return /^#[0-9a-fA-F]{6}$/.test(val || "") ? val : fallback;
}

async function saveStudio() {
  if (!form.name.trim()) {
    emit("notify", "请输入皮肤名称", true);
    return;
  }
  saving.value = true;
  try {
    const saved = await api("skins/save", {
      id: form.id.trim(),
      name: form.name.trim(),
      description: form.description.trim(),
      author: form.author.trim(),
      version: form.version.trim(),
      preview: form.preview.trim(),
      mode: form.mode,
      layout: form.layout,
      density: form.density,
      font: form.font,
      surface_style: form.surface_style,
      gallery_layout: form.gallery_layout,
      nav_style: form.nav_style,
      control_shape: form.control_shape,
      variables: form.variables,
      wallpaper: form.wallpaper.trim(),
      wallpaper_blur: Number(form.wallpaper_blur) || 0,
      wallpaper_opacity: Number(form.wallpaper_opacity) || 0,
      custom_css: form.custom_css,
      config_schema: form.config_schema,
      config_values: form.config_values,
    });
    emit("saved", saved);
    setPref("layoutOverride", false);
    setPref("galleryLayout", "");
    setPref("navStyle", "");
    setPref("controlShape", "");
    setPref("theme", saved.id);
    emit("notify", `皮肤「${saved.name}」已保存并启用`);
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}

async function handleThemeFile(file) {
  if (!file) return;
  if (file.name.toLowerCase().endsWith(".zip") || file.type === "application/zip") {
    saving.value = true;
    try {
      const fd = new FormData();
      fd.append("file", file);
      const saved = await api("skins/upload", fd);
      emit("saved", saved);
      setPref("theme", saved.id);
      emit("notify", `已上传并启用主题包「${saved.name}」`);
      emit("close");
    } catch (error) {
      emit("notify", error.message, true);
    } finally {
      saving.value = false;
    }
    return;
  }
  try {
    importText.value = await file.text();
  } catch {
    emit("notify", "读取主题包文件失败", true);
  }
}

async function onFileSelected(event) {
  const file = event.target.files?.[0];
  event.target.value = "";
  await handleThemeFile(file);
}

async function onDropFile(event) {
  draggingZip.value = false;
  const file = event.dataTransfer?.files?.[0];
  await handleThemeFile(file);
}

async function installFromRemoteUrl() {
  const url = remoteUrl.value.trim();
  if (!url) return;
  saving.value = true;
  try {
    const saved = await api("skins/install-url", { url });
    emit("saved", saved);
    setPref("theme", saved.id);
    emit("notify", `已从远程安装并启用主题「${saved.name}」`);
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}

async function installImport() {
  let parsed;
  try {
    parsed = JSON.parse(importText.value);
  } catch {
    emit("notify", "皮肤包 JSON 格式无效", true);
    return;
  }
  if (!parsed || typeof parsed !== "object" || !parsed.name) {
    emit("notify", "皮肤包缺少必填字段 name", true);
    return;
  }
  saving.value = true;
  try {
    const saved = await api("skins/save", {
      id: parsed.id || parsed.short || "",
      name: String(parsed.name),
      description: String(parsed.description || ""),
      author: String(parsed.author || ""),
      version: String(parsed.version || "1.0.0"),
      preview: String(parsed.preview || ""),
      mode: parsed.mode === "dark" ? "dark" : "light",
      layout: parsed.layout || "sidebar",
      density: parsed.density || "normal",
      font: parsed.font || "sans",
      surface_style: parsed.surface_style || "border",
      gallery_layout: parsed.gallery_layout || "grid",
      nav_style: parsed.nav_style || "default",
      control_shape: parsed.control_shape || "default",
      variables: parsed.variables && typeof parsed.variables === "object" ? parsed.variables : {},
      wallpaper: String(parsed.wallpaper || ""),
      wallpaper_blur: Number(parsed.wallpaper_blur) || 0,
      wallpaper_opacity:
        parsed.wallpaper_opacity !== undefined ? Number(parsed.wallpaper_opacity) : 35,
      custom_css: String(parsed.custom_css || ""),
      config_schema: Array.isArray(parsed.config_schema) ? parsed.config_schema : [],
      config_values:
        parsed.config_values && typeof parsed.config_values === "object" ? parsed.config_values : {},
    });
    emit("saved", saved);
    setPref("theme", saved.id);
    emit("notify", `已安装并启用皮肤包「${saved.name}」`);
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div
    v-if="open"
    class="skin-drawer-layer"
    :class="{ 'dock-left': dockSide === 'left' }"
  >
    <button
      v-if="collapsed"
      type="button"
      class="skin-peek-pill"
      aria-label="展开皮肤工坊"
      @click="collapsed = false"
    >
      <Sparkles :size="15" />
      <span>继续编辑主题</span>
    </button>

    <section
      v-else
      class="skin-drawer"
      :class="{ 'is-wide': tab === 'import' }"
      role="dialog"
      aria-label="自定义皮肤工坊"
    >
      <div class="modal-head">
        <h2>{{ editing ? `编辑主题：${editing.name}` : (sourceLabel ? `基于「${sourceLabel}」自定义` : "自定义主题与皮肤包") }}</h2>
        <div class="skin-drawer-tools">
          <button
            type="button"
            class="btn-icon dock-toggle-btn"
            style="width: 28px; height: 28px"
            :aria-label="dockSide === 'right' ? '停靠到左侧' : '停靠到右侧'"
            :title="dockSide === 'right' ? '停靠到左侧' : '停靠到右侧'"
            @click="dockSide = dockSide === 'right' ? 'left' : 'right'"
          >
            <PanelLeft v-if="dockSide === 'right'" :size="15" />
            <PanelRight v-else :size="15" />
          </button>
          <button
            type="button"
            class="btn-icon"
            style="width: 28px; height: 28px"
            aria-label="收起预览整页"
            title="收起以查看完整页面效果"
            @click="collapsed = true"
          >
            <Eye :size="15" />
          </button>
          <button
            type="button"
            class="btn-icon"
            style="width: 28px; height: 28px"
            :disabled="saving"
            aria-label="关闭皮肤工坊"
            @click="close"
          >
            <X :size="16" />
          </button>
        </div>
      </div>

      <div class="modal-body">
        <div class="skin-drawer-tabs">
          <div class="segmented" role="tablist">
            <button type="button" role="tab" :class="{ active: tab === 'studio' }" @click="tab = 'studio'">
              <Sparkles :size="13" />设计
            </button>
            <button type="button" role="tab" :class="{ active: tab === 'import' }" @click="tab = 'import'">
              <Upload :size="13" />导入
            </button>
            <button
              v-if="hasSchema"
              type="button"
              role="tab"
              :class="{ active: tab === 'config' }"
              @click="tab = 'config'"
            >
              <SlidersHorizontal :size="13" />主题选项
            </button>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" @click="downloadSkinTemplate">
            <Download :size="13" />模板
          </button>
        </div>

        <template v-if="tab === 'studio'">
          <div class="field">
            <span class="field-label">快捷风格预设（点击套用后实时预览）</span>
            <div class="toolbar-group">
              <button
                v-for="p in SKIN_PRESETS"
                :key="p.name"
                type="button"
                class="btn btn-secondary btn-sm"
                @click="applyPreset(p)"
              >
                <span
                  style="width: 10px; height: 10px; border-radius: 50%; display: inline-block"
                  :style="{ background: p.variables['--accent'] }"
                ></span>
                {{ p.name }}
              </button>
            </div>
          </div>

          <div class="form-grid-2">
            <label class="field">
              <span class="field-label">主题名称</span>
              <input v-model="form.name" class="input" placeholder="例如：极光毛玻璃" maxlength="60" />
            </label>
            <label class="field">
              <span class="field-label">主题 ID（可选，用于导出分享）</span>
              <input
                v-model="form.id"
                class="input mono"
                placeholder="自动生成，如 aurora-glass"
                :disabled="Boolean(editing)"
                maxlength="48"
              />
            </label>
          </div>

          <div class="form-grid-2">
            <label class="field">
              <span class="field-label">作者（可选）</span>
              <input v-model="form.author" class="input" placeholder="例如：PicDock" maxlength="60" />
            </label>
            <label class="field">
              <span class="field-label">版本号 / 明暗基底</span>
              <div style="display: flex; gap: 8px">
                <input v-model="form.version" class="input mono" placeholder="1.0.0" maxlength="24" style="max-width: 120px" />
                <select v-model="form.mode" class="input">
                  <option value="light">浅色基底</option>
                  <option value="dark">深色基底</option>
                </select>
              </div>
            </label>
          </div>

          <label class="field">
            <span class="field-label">简介（可选）</span>
            <input v-model="form.description" class="input" placeholder="简短描述这套主题的视觉特点" maxlength="240" />
          </label>

          <div class="form-grid-2">
            <div class="field">
              <span class="field-label">导航布局</span>
              <div class="style-option-group">
                <button
                  v-for="opt in LAYOUT_OPTIONS"
                  :key="opt.id"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :class="{ 'is-picked': form.layout === opt.id }"
                  @click="form.layout = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>
            <div class="field">
              <span class="field-label">字体风格</span>
              <div class="style-option-group">
                <button
                  v-for="opt in FONT_OPTIONS"
                  :key="opt.id"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :class="{ 'is-picked': form.font === opt.id }"
                  @click="form.font = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>
          </div>

          <div class="form-grid-2">
            <div class="field">
              <span class="field-label">界面密度</span>
              <div class="style-option-group">
                <button
                  v-for="opt in DENSITY_OPTIONS"
                  :key="opt.id"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :class="{ 'is-picked': form.density === opt.id }"
                  @click="form.density = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>
            <div class="field">
              <span class="field-label">卡片质感</span>
              <div class="style-option-group">
                <button
                  v-for="opt in SURFACE_OPTIONS"
                  :key="opt.id"
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :class="{ 'is-picked': form.surface_style === opt.id }"
                  @click="form.surface_style = opt.id"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>
          </div>

          <div class="field">
            <span class="field-label">图库结构</span>
            <div class="style-option-group">
              <button
                v-for="opt in GALLERY_LAYOUT_OPTIONS"
                :key="opt.id"
                type="button"
                class="btn btn-secondary btn-sm"
                :class="{ 'is-picked': form.gallery_layout === opt.id }"
                @click="form.gallery_layout = opt.id"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div class="field">
            <span class="field-label">导航形态</span>
            <div class="style-option-group">
              <button
                v-for="opt in NAV_STYLE_OPTIONS"
                :key="opt.id"
                type="button"
                class="btn btn-secondary btn-sm"
                :class="{ 'is-picked': form.nav_style === opt.id }"
                @click="form.nav_style = opt.id"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div class="field">
            <span class="field-label">控件形态</span>
            <div class="style-option-group">
              <button
                v-for="opt in CONTROL_SHAPE_OPTIONS"
                :key="opt.id"
                type="button"
                class="btn btn-secondary btn-sm"
                :class="{ 'is-picked': form.control_shape === opt.id }"
                @click="form.control_shape = opt.id"
              >
                {{ opt.label }}
              </button>
            </div>
          </div>

          <div class="field">
            <span class="field-label">核心配色</span>
            <div class="color-picker-grid">
              <label v-for="c in COLOR_FIELDS" :key="c.key" class="color-chip">
                <input
                  type="color"
                  :value="safeHex(form.variables[c.key], '#2563eb')"
                  @input="form.variables[c.key] = $event.target.value"
                />
                <span>{{ c.label }}</span>
              </label>
            </div>
          </div>

          <div class="field">
            <span class="field-label">圆角风格</span>
            <div class="toolbar-group">
              <button
                v-for="r in RADIUS_PRESETS"
                :key="r.label"
                type="button"
                class="btn btn-secondary btn-sm"
                :class="{ 'is-picked': form.variables['--radius'] === r.md }"
                @click="applyRadius(r)"
              >
                {{ r.label }}（{{ r.md }}）
              </button>
            </div>
          </div>

          <div class="field">
            <div style="display: flex; align-items: center; justify-content: space-between">
              <span class="field-label">背景壁纸（可选）</span>
              <button
                v-if="form.wallpaper"
                type="button"
                class="btn-link danger"
                @click="form.wallpaper = ''"
              >
                <Trash2 :size="12" />移除壁纸
              </button>
            </div>
            <input
              v-model="form.wallpaper"
              class="input"
              placeholder="输入 http(s) 图片 URL 或站内 /i/xxx.jpg、/theme-assets/... 路径"
            />
            <div v-if="galleryChoices.length" class="wallpaper-choices">
              <button
                v-for="img in galleryChoices"
                :key="img.id"
                type="button"
                class="wallpaper-thumb"
                :title="'使用 ' + img.filename + ' 作为壁纸'"
                @click="pickWallpaper(img)"
              >
                <img :src="img.thumbnail_url || img.url" :alt="img.filename" />
              </button>
            </div>
            <div v-if="form.wallpaper" class="form-grid-2" style="margin-top: 6px">
              <label class="field">
                <span class="field-label">模糊度：{{ form.wallpaper_blur }}px</span>
                <input v-model.number="form.wallpaper_blur" type="range" min="0" max="24" />
              </label>
              <label class="field">
                <span class="field-label">遮罩浓度：{{ form.wallpaper_opacity }}%</span>
                <input v-model.number="form.wallpaper_opacity" type="range" min="0" max="95" />
              </label>
            </div>
          </div>

          <label class="field">
            <span class="field-label">高级自定义 CSS（可选，上限 64 KB）</span>
            <textarea
              v-model="form.custom_css"
              class="textarea"
              placeholder="/* 可覆盖任意 CSS 变量或细节样式，禁止 @import / javascript: / < > */"
            ></textarea>
          </label>
        </template>

        <template v-else-if="tab === 'import'">
          <div
            class="theme-dropzone"
            :class="{ dragging: draggingZip }"
            @dragover.prevent="draggingZip = true"
            @dragleave.prevent="draggingZip = false"
            @drop.prevent="onDropFile"
          >
            <Upload :size="22" class="muted" />
            <div style="font-size: 13.5px; font-weight: 500">
              拖拽上传 <code>.zip</code> 主题包或 <code>.json</code> 清单
            </div>
            <p class="field-help" style="max-width: 500px">
              PicDock 后台皮肤包（<code>.zip</code>）：内含 <code>picdock-theme.json</code>、可选 <code>theme.css</code>、<code>preview.png</code>、壁纸与 <code>.woff2</code> 字体；仅加载样式与静态资源，不执行第三方 JS。详见
              <button
                type="button"
                class="btn-link"
                style="padding: 0; font-size: 12px"
                @click="$emit('open-docs', 'theme-docs')"
              >主题开发文档</button>。
            </p>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="fileInput.click()">
              <Upload :size="14" />选择本地主题包
            </button>
            <input
              ref="fileInput"
              type="file"
              accept=".zip,.json,application/zip,application/json"
              class="sr-only"
              @change="onFileSelected"
            />
          </div>

          <div class="field">
            <span class="field-label">从 GitHub 远程安装（仅支持 HTTPS 的 github.com / raw.githubusercontent.com）</span>
            <div style="display: flex; gap: 8px">
              <input
                v-model="remoteUrl"
                class="input mono"
                placeholder="https://raw.githubusercontent.com/.../theme.json 或 Release .zip"
              />
              <button
                type="button"
                class="btn btn-secondary"
                :disabled="saving || !remoteUrl.trim()"
                @click="installFromRemoteUrl"
              >
                <Globe :size="14" />下载安装
              </button>
            </div>
          </div>

          <label class="field">
            <span class="field-label">或直接粘贴主题 JSON 清单</span>
            <textarea
              v-model="importText"
              class="textarea"
              style="min-height: 160px"
              placeholder='{"id":"my-theme","name":"我的主题","mode":"light","layout":"topbar","gallery_layout":"mosaic","nav_style":"floating","control_shape":"pill","surface_style":"glass","variables":{"--bg":"#f0f7ff","--accent":"#0284c7"}}'
            ></textarea>
          </label>
        </template>

        <template v-else-if="tab === 'config'">
          <p class="field-help">
            以下配置项由主题清单 <code>config_schema</code> 声明，修改后会立即预览并随主题保存到数据库。
          </p>
          <div class="schema-config-list">
            <div v-for="field in form.config_schema" :key="field.key" class="schema-config-row">
              <div class="schema-config-inline">
                <div>
                  <strong style="font-size: 13px">{{ field.label }}</strong>
                  <div v-if="field.help" class="field-help">{{ field.help }}</div>
                </div>
                <template v-if="field.type === 'boolean'">
                  <label class="inline-check">
                    <input v-model="form.config_values[field.key]" type="checkbox" />
                    <span>{{ form.config_values[field.key] ? "已开启" : "已关闭" }}</span>
                  </label>
                </template>
                <template v-else-if="field.type === 'color'">
                  <label class="color-chip">
                    <input
                      type="color"
                      :value="safeHex(form.config_values[field.key], '#6366f1')"
                      @input="form.config_values[field.key] = $event.target.value"
                    />
                    <span class="mono">{{ form.config_values[field.key] }}</span>
                  </label>
                </template>
                <template v-else-if="field.type === 'select'">
                  <select v-model="form.config_values[field.key]" class="select">
                    <option v-for="opt in field.options" :key="opt.value" :value="opt.value">
                      {{ opt.label }}
                    </option>
                  </select>
                </template>
                <template v-else-if="field.type === 'range'">
                  <div class="skin-popover-slider">
                    <input
                      v-model.number="form.config_values[field.key]"
                      type="range"
                      :min="field.min ?? 0"
                      :max="field.max ?? 100"
                      :step="field.step ?? 1"
                    />
                    <span class="muted mono" style="font-size: 12px; min-width: 48px; text-align: right">
                      {{ form.config_values[field.key] }}{{ field.unit || "" }}
                    </span>
                  </div>
                </template>
                <template v-else>
                  <input v-model="form.config_values[field.key]" class="input" style="max-width: 240px" />
                </template>
              </div>
            </div>
          </div>
        </template>
      </div>

      <div class="modal-foot">
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          title="取消并还原当前皮肤"
          :disabled="saving"
          @click="close"
        >
          取消
        </button>
        <button
          v-if="tab === 'studio' || tab === 'config'"
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="saving"
          @click="saveStudio"
        >
          <LoaderCircle v-if="saving" :size="14" class="spin" />
          保存并启用皮肤
        </button>
        <button
          v-else
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="saving || !importText.trim()"
          @click="installImport"
        >
          <LoaderCircle v-if="saving" :size="14" class="spin" />
          安装并启用皮肤包
        </button>
      </div>
    </section>
  </div>
</template>
