<script setup>
import { reactive, ref, watch } from "vue";
import { Download, LoaderCircle, Sparkles, Trash2, Upload, X } from "@lucide/vue";
import { api } from "../lib/api.js";
import {
  applyTheme,
  downloadSkinTemplate,
  prefs,
  renderCustomSkin,
  setPref,
  SKIN_PRESETS,
} from "../lib/prefs.js";

const props = defineProps({
  open: { type: Boolean, default: false },
  editing: { type: Object, default: null },
  initialTab: { type: String, default: "studio" },
});
const emit = defineEmits(["close", "saved", "notify"]);

const tab = ref("studio");
const saving = ref(false);
const importText = ref("");
const galleryChoices = ref([]);
const loadingGallery = ref(false);
const fileInput = ref(null);

const RADIUS_PRESETS = [
  { label: "直角", sm: "0px", md: "0px", lg: "0px" },
  { label: "紧凑", sm: "4px", md: "6px", lg: "10px" },
  { label: "柔和", sm: "8px", md: "12px", lg: "16px" },
  { label: "圆润", sm: "12px", md: "16px", lg: "22px" },
];

const form = reactive({
  id: "",
  name: "",
  description: "",
  mode: "light",
  variables: { ...SKIN_PRESETS[0].variables },
  wallpaper: "",
  wallpaper_blur: 4,
  wallpaper_opacity: 45,
  custom_css: "",
});

const COLOR_FIELDS = [
  { key: "--bg", label: "页面底色" },
  { key: "--surface", label: "卡片背景" },
  { key: "--ink", label: "正文文字" },
  { key: "--accent", label: "主强调色" },
  { key: "--sidebar-bg", label: "侧栏背景" },
  { key: "--sidebar-ink", label: "侧栏文字" },
  { key: "--sidebar-active", label: "导航选中" },
  { key: "--border", label: "边框色" },
];

function hydrate(editing) {
  if (editing) {
    form.id = editing.id || "";
    form.name = editing.name || "";
    form.description = editing.description || "";
    form.mode = editing.mode === "dark" ? "dark" : "light";
    form.variables = {
      ...SKIN_PRESETS[editing.mode === "dark" ? 3 : 0].variables,
      ...(editing.variables || {}),
    };
    form.wallpaper = editing.wallpaper || "";
    form.wallpaper_blur = Number(editing.wallpaper_blur) || 0;
    form.wallpaper_opacity =
      editing.wallpaper_opacity !== undefined ? Number(editing.wallpaper_opacity) : 45;
    form.custom_css = editing.custom_css || "";
  } else {
    form.id = "";
    form.name = "";
    form.description = "";
    form.mode = "light";
    form.variables = { ...SKIN_PRESETS[0].variables };
    form.wallpaper = "";
    form.wallpaper_blur = 4;
    form.wallpaper_opacity = 45;
    form.custom_css = "";
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      tab.value = props.initialTab || "studio";
      importText.value = "";
      hydrate(props.editing);
      loadGalleryChoices();
    } else {
      applyTheme(prefs.theme);
    }
  },
);

watch(
  () => ({
    mode: form.mode,
    variables: { ...form.variables },
    wallpaper: form.wallpaper,
    wallpaper_blur: form.wallpaper_blur,
    wallpaper_opacity: form.wallpaper_opacity,
    custom_css: form.custom_css,
  }),
  (snap) => {
    if (!props.open || tab.value !== "studio") return;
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
      mode: form.mode,
      variables: form.variables,
      wallpaper: form.wallpaper.trim(),
      wallpaper_blur: Number(form.wallpaper_blur) || 0,
      wallpaper_opacity: Number(form.wallpaper_opacity) || 0,
      custom_css: form.custom_css,
    });
    emit("saved", saved);
    setPref("theme", saved.id);
    emit("notify", `皮肤「${saved.name}」已保存并启用`);
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}

async function onFileSelected(event) {
  const file = event.target.files?.[0];
  if (!file) return;
  try {
    importText.value = await file.text();
  } catch {
    emit("notify", "读取皮肤包文件失败", true);
  } finally {
    event.target.value = "";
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
      id: parsed.id || "",
      name: String(parsed.name),
      description: String(parsed.description || ""),
      mode: parsed.mode === "dark" ? "dark" : "light",
      variables: parsed.variables && typeof parsed.variables === "object" ? parsed.variables : {},
      wallpaper: String(parsed.wallpaper || ""),
      wallpaper_blur: Number(parsed.wallpaper_blur) || 0,
      wallpaper_opacity:
        parsed.wallpaper_opacity !== undefined ? Number(parsed.wallpaper_opacity) : 35,
      custom_css: String(parsed.custom_css || ""),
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
  <div v-if="open" class="modal-backdrop" @click.self="!saving && close()">
    <section
      class="modal modal-xl"
      style="max-width: 720px"
      role="dialog"
      aria-modal="true"
      aria-label="自定义皮肤工坊"
    >
      <div class="modal-head">
        <h2>{{ editing ? `编辑皮肤：${editing.name}` : "自定义皮肤与皮肤包" }}</h2>
        <button type="button" class="btn-icon" :disabled="saving" aria-label="关闭皮肤工坊" @click="close">
          <X :size="18" />
        </button>
      </div>

      <div class="modal-body" style="gap: 16px">
        <div style="display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap">
          <div class="segmented" role="tablist">
            <button type="button" role="tab" :class="{ active: tab === 'studio' }" @click="tab = 'studio'">
              <Sparkles :size="13" />可视化设计
            </button>
            <button type="button" role="tab" :class="{ active: tab === 'import' }" @click="tab = 'import'">
              <Upload :size="13" />导入皮肤包（JSON）
            </button>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" @click="downloadSkinTemplate">
            <Download :size="13" />下载开发模板
          </button>
        </div>

        <template v-if="tab === 'studio'">
          <div class="field">
            <span class="field-label">快捷色系预设（点击套用后实时预览）</span>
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
              <span class="field-label">皮肤名称</span>
              <input v-model="form.name" class="input" placeholder="例如：海盐蓝" maxlength="60" />
            </label>
            <label class="field">
              <span class="field-label">皮肤 ID（可选，用于导出分享）</span>
              <input
                v-model="form.id"
                class="input mono"
                placeholder="自动生成，如 sea-salt"
                :disabled="Boolean(editing)"
                maxlength="48"
              />
            </label>
          </div>

          <div class="form-grid-2">
            <label class="field">
              <span class="field-label">简介（可选）</span>
              <input v-model="form.description" class="input" placeholder="简短描述这套皮肤的风格" maxlength="180" />
            </label>
            <label class="field">
              <span class="field-label">明暗基底</span>
              <select v-model="form.mode" class="input">
                <option value="light">浅色基底</option>
                <option value="dark">深色基底</option>
              </select>
            </label>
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
              placeholder="输入 http(s) 图片 URL 或站内 /i/xxx.jpg 路径"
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
            <span class="field-label">高级自定义 CSS（可选）</span>
            <textarea
              v-model="form.custom_css"
              class="textarea"
              placeholder="/* 可覆盖任意 CSS 变量或细节样式，禁止 @import / javascript: / < > */"
            ></textarea>
          </label>
        </template>

        <template v-else>
          <p class="field-help">
            PicDock 支持数据化<strong>皮肤包插件（<code>.json</code> / <code>.picdock-skin.json</code>）</strong>：可自定义全部 CSS 设计变量、背景壁纸与安全 CSS 规则，不会执行第三方 JS，安全且可多设备同步。
          </p>
          <div style="display: flex; gap: 8px; align-items: center">
            <button type="button" class="btn btn-secondary btn-sm" @click="fileInput.click()">
              <Upload :size="14" />选择皮肤包文件
            </button>
            <input
              ref="fileInput"
              type="file"
              accept=".json,application/json"
              class="sr-only"
              @change="onFileSelected"
            />
            <span class="muted" style="font-size: 12px">或在下方直接粘贴皮肤包 JSON</span>
          </div>
          <textarea
            v-model="importText"
            class="textarea"
            style="min-height: 220px"
            placeholder='{"id":"my-skin","name":"我的皮肤","mode":"light","variables":{"--bg":"#f0f7ff","--accent":"#0284c7"}}'
          ></textarea>
        </template>
      </div>

      <div class="modal-foot">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="close">
          取消（还原当前皮肤）
        </button>
        <button
          v-if="tab === 'studio'"
          type="button"
          class="btn btn-primary"
          :disabled="saving"
          @click="saveStudio"
        >
          <LoaderCircle v-if="saving" :size="14" class="spin" />
          保存并启用皮肤
        </button>
        <button
          v-else
          type="button"
          class="btn btn-primary"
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
