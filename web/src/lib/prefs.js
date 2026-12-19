import { reactive, ref } from "vue";

const THEME_KEY = "picdock-theme";
const LEGACY_THEME_KEY = "picdock-admin-theme";
const CUSTOM_CACHE_KEY = "picdock-active-custom-skin";
const STYLE_ELEMENT_ID = "picdock-custom-skin-style";

const KEYS = {
  theme: THEME_KEY,
  viewMode: "picdock-view-mode",
  gridSize: "picdock-grid-size",
  gridFit: "picdock-grid-fit",
  autoCopyMode: "picdock-auto-copy",
  autoCopyFormat: "picdock-auto-copy-format",
  autoWebP: "picdock-auto-webp",
  webpQuality: "picdock-webp-quality",
};

export const SKIN_IDS = ["magazine", "soft", "dark", "dense", "photo"];

export const THEME_OPTIONS = [
  {
    id: "magazine",
    label: "杂志风",
    desc: "暖纸底色 · 衬线标题 · 锐利细线",
    swatches: ["#f3efe6", "#f7f4ed", "#141414", "#c26f58"],
  },
  {
    id: "soft",
    label: "浅色产品",
    desc: "柔紫雾面 · 柔和圆角 · 轻盈阴影",
    swatches: ["#efeaf8", "#ffffff", "#7b6cf6", "#2a2740"],
  },
  {
    id: "dark",
    label: "深色工作台",
    desc: "极黑画布 · 高对比反色 · 极简克制",
    swatches: ["#0c0c0c", "#161616", "#f2f2f2", "#2a2a2a"],
  },
  {
    id: "dense",
    label: "紧凑后台",
    desc: "深蓝侧栏 · 工程蓝 · 信息紧凑",
    swatches: ["#f4f6f8", "#1b2430", "#1d4ed8", "#ffffff"],
  },
  {
    id: "photo",
    label: "照片优先",
    desc: "暗房氛围光 · 半透浮层 · 沉浸看图",
    swatches: ["#101010", "#3a2a22", "#1c1c1c", "#f5f5f5"],
  },
  {
    id: "system",
    label: "跟随系统",
    desc: "自动在浅色产品与深色工作台间切换",
    swatches: ["#efeaf8", "#7b6cf6", "#0c0c0c", "#f2f2f2"],
  },
];

export const SKIN_PRESETS = [
  {
    name: "海盐蓝",
    mode: "light",
    description: "清爽通透的蓝白工作空间",
    variables: {
      "--bg": "#eff6ff",
      "--bg-subtle": "#e0efff",
      "--surface": "#ffffff",
      "--surface-hover": "#f5faff",
      "--ink": "#0f2740",
      "--muted": "#5a738e",
      "--border": "#cde0f5",
      "--border-strong": "#a9c8ea",
      "--accent": "#0284c7",
      "--accent-hover": "#0369a1",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#e0f2fe",
      "--sidebar-bg": "#f8fbff",
      "--sidebar-ink": "#0f2740",
      "--sidebar-muted": "#5a738e",
      "--sidebar-hover": "#e0f2fe",
      "--sidebar-border": "#cde0f5",
      "--sidebar-active": "#0284c7",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "8px",
      "--radius": "12px",
      "--radius-lg": "16px",
    },
  },
  {
    name: "森林绿",
    mode: "light",
    description: "护眼苔藓绿与米白纸面",
    variables: {
      "--bg": "#f2f6f2",
      "--bg-subtle": "#e4ede4",
      "--surface": "#fbfdfb",
      "--surface-hover": "#eef4ee",
      "--ink": "#1a2e22",
      "--muted": "#5d7366",
      "--border": "#d0dfd2",
      "--border-strong": "#adc4b1",
      "--accent": "#2d6a4f",
      "--accent-hover": "#1b4332",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#d8f3dc",
      "--sidebar-bg": "#1b4332",
      "--sidebar-ink": "#edf6f0",
      "--sidebar-muted": "#9ec5ab",
      "--sidebar-hover": "rgba(255,255,255,0.1)",
      "--sidebar-border": "#26533f",
      "--sidebar-active": "#40916c",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "6px",
      "--radius": "10px",
      "--radius-lg": "14px",
    },
  },
  {
    name: "樱花粉",
    mode: "light",
    description: "温暖粉调与干净卡片层次",
    variables: {
      "--bg": "#fdf2f6",
      "--bg-subtle": "#fae4ec",
      "--surface": "#ffffff",
      "--surface-hover": "#fff7fa",
      "--ink": "#3b1d2c",
      "--muted": "#8a5a70",
      "--border": "#f2d0de",
      "--border-strong": "#e5b0c6",
      "--accent": "#db2777",
      "--accent-hover": "#be185d",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#fce7f3",
      "--sidebar-bg": "#fff9fb",
      "--sidebar-ink": "#3b1d2c",
      "--sidebar-muted": "#8a5a70",
      "--sidebar-hover": "#fce7f3",
      "--sidebar-border": "#f2d0de",
      "--sidebar-active": "#db2777",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "10px",
      "--radius": "14px",
      "--radius-lg": "20px",
    },
  },
  {
    name: "赛博青",
    mode: "dark",
    description: "深蓝夜幕与青色霓虹高光",
    variables: {
      "--bg": "#080d14",
      "--bg-subtle": "#0f1724",
      "--surface": "#121c2b",
      "--surface-hover": "#18263a",
      "--ink": "#e6f1ff",
      "--muted": "#7e95b1",
      "--border": "#1e3048",
      "--border-strong": "#2d4566",
      "--accent": "#22d3ee",
      "--accent-hover": "#67e8f9",
      "--accent-ink": "#04141c",
      "--accent-soft": "rgba(34,211,238,0.16)",
      "--sidebar-bg": "#0a111a",
      "--sidebar-ink": "#e6f1ff",
      "--sidebar-muted": "#7e95b1",
      "--sidebar-hover": "rgba(34,211,238,0.1)",
      "--sidebar-border": "#1a283d",
      "--sidebar-active": "rgba(34,211,238,0.18)",
      "--sidebar-active-ink": "#67e8f9",
      "--radius-sm": "4px",
      "--radius": "6px",
      "--radius-lg": "10px",
    },
  },
];

export const ALLOWED_SKIN_TOKENS = [
  "--bg", "--bg-subtle", "--surface", "--surface-hover",
  "--ink", "--ink-secondary", "--muted",
  "--border", "--border-strong",
  "--accent", "--accent-hover", "--accent-ink", "--accent-soft",
  "--danger", "--danger-soft",
  "--ok", "--ok-soft",
  "--warn", "--warn-soft",
  "--sidebar-bg", "--sidebar-ink", "--sidebar-muted",
  "--sidebar-hover", "--sidebar-border",
  "--sidebar-active", "--sidebar-active-ink",
  "--radius-sm", "--radius", "--radius-lg",
  "--font", "--font-display",
  "--shadow-sm", "--shadow-md", "--shadow-lg",
];

export const THEME_COLORS = {
  magazine: "#f3efe6",
  soft: "#efeaf8",
  dark: "#0c0c0c",
  dense: "#f4f6f8",
  photo: "#101010",
};

function read(key, fallback) {
  try {
    const val = localStorage.getItem(key);
    return val === null ? fallback : val;
  } catch {
    return fallback;
  }
}

function write(key, value) {
  try {
    localStorage.setItem(key, String(value));
  } catch {
    /* ignore storage errors */
  }
}

function removeKey(key) {
  try {
    localStorage.removeItem(key);
  } catch {
    /* ignore */
  }
}

function readCachedCustomSkin() {
  try {
    const raw = read(CUSTOM_CACHE_KEY, "");
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return parsed && parsed.id ? parsed : null;
  } catch {
    return null;
  }
}

export const customSkins = ref([]);

function readInitialTheme() {
  const stored = read(THEME_KEY, null) ?? read(LEGACY_THEME_KEY, null);
  if (stored) return stored;
  return "magazine";
}

export function resolveTheme(mode) {
  if (SKIN_IDS.includes(mode)) return mode;
  try {
    if (
      window.matchMedia &&
      window.matchMedia("(prefers-color-scheme: dark)").matches
    ) {
      return "dark";
    }
  } catch {
    /* fallback soft */
  }
  return "soft";
}

function ensureStyleElement() {
  let el = document.getElementById(STYLE_ELEMENT_ID);
  if (!el) {
    el = document.createElement("style");
    el.id = STYLE_ELEMENT_ID;
    document.head.appendChild(el);
  }
  return el;
}

function clearCustomSkinDOM() {
  document.documentElement.removeAttribute("data-skin-custom");
  document.documentElement.removeAttribute("data-has-wallpaper");
  const el = document.getElementById(STYLE_ELEMENT_ID);
  if (el) el.textContent = "";
}

function safeTokenValue(val) {
  if (typeof val !== "string") return "";
  const trimmed = val.trim();
  if (!trimmed || trimmed.length > 220) return "";
  const lower = trimmed.toLowerCase();
  if (
    /[<>;{}]/.test(trimmed) ||
    lower.includes("javascript:") ||
    lower.includes("expression(") ||
    lower.includes("url(") ||
    lower.includes("@import")
  ) {
    return "";
  }
  return trimmed;
}

function safeWallpaperURL(raw) {
  if (typeof raw !== "string") return "";
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 500) return "";
  if (/["'\\<>()]/.test(trimmed)) return "";
  if (trimmed.startsWith("/i/") || trimmed.startsWith("/t/")) return trimmed;
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  return "";
}

function sanitizeCSS(raw) {
  if (typeof raw !== "string") return "";
  const lower = raw.toLowerCase();
  for (const pat of ["@import", "expression(", "javascript:", "behavior:", "-moz-binding", "<", ">"]) {
    if (lower.includes(pat)) return "";
  }
  return raw.slice(0, 16384);
}

export function renderCustomSkin(skin) {
  if (!skin || !skin.id) {
    clearCustomSkinDOM();
    return;
  }
  const baseMode = skin.mode === "dark" ? "dark" : "soft";
  document.documentElement.setAttribute("data-theme", baseMode);
  document.documentElement.setAttribute("data-skin-custom", skin.id);

  const lines = [];
  const vars = skin.variables || {};
  for (const [key, rawVal] of Object.entries(vars)) {
    if (!ALLOWED_SKIN_TOKENS.includes(key)) continue;
    const clean = safeTokenValue(rawVal);
    if (clean) lines.push(`  ${key}: ${clean};`);
  }

  const wp = safeWallpaperURL(skin.wallpaper);
  if (wp) {
    const blur = Math.min(24, Math.max(0, Number(skin.wallpaper_blur) || 0));
    const opacity = Math.min(95, Math.max(0, Number(skin.wallpaper_opacity) ?? 35));
    const tint = skin.mode === "dark" ? `rgba(10,12,16,${(opacity / 100).toFixed(2)})` : `rgba(255,255,255,${(opacity / 100).toFixed(2)})`;
    lines.push(`  --skin-wallpaper-image: url("${wp}");`);
    lines.push(`  --skin-wallpaper-blur: ${blur}px;`);
    lines.push(`  --skin-wallpaper-tint: ${tint};`);
    document.documentElement.setAttribute("data-has-wallpaper", "true");
  } else {
    document.documentElement.removeAttribute("data-has-wallpaper");
  }

  const extra = sanitizeCSS(skin.custom_css || "");
  const css = `html[data-skin-custom="${skin.id}"] {\n${lines.join("\n")}\n}\n${extra}`;
  ensureStyleElement().textContent = css;

  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute("content", safeTokenValue(vars["--bg"]) || THEME_COLORS[baseMode]);
  }
}

export function findCustomSkin(id) {
  const fromList = customSkins.value.find((s) => s.id === id);
  if (fromList) return fromList;
  const cached = readCachedCustomSkin();
  return cached && cached.id === id ? cached : null;
}

export function applyTheme(mode) {
  if (SKIN_IDS.includes(mode) || mode === "system") {
    clearCustomSkinDOM();
    removeKey(CUSTOM_CACHE_KEY);
    const resolved = resolveTheme(mode);
    document.documentElement.setAttribute("data-theme", resolved);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute("content", THEME_COLORS[resolved] || THEME_COLORS.magazine);
    }
    return resolved;
  }
  const skin = findCustomSkin(mode);
  if (skin) {
    renderCustomSkin(skin);
    write(CUSTOM_CACHE_KEY, JSON.stringify(skin));
    return skin.id;
  }
  clearCustomSkinDOM();
  document.documentElement.setAttribute("data-theme", "magazine");
  return "magazine";
}

export function setCustomSkins(list) {
  customSkins.value = Array.isArray(list) ? list : [];
  if (!SKIN_IDS.includes(prefs.theme) && prefs.theme !== "system") {
    const active = customSkins.value.find((s) => s.id === prefs.theme);
    if (active) {
      renderCustomSkin(active);
      write(CUSTOM_CACHE_KEY, JSON.stringify(active));
    } else if (customSkins.value.length >= 0) {
      setPref("theme", "magazine");
    }
  }
}

export function skinSwatches(skin) {
  const v = skin?.variables || {};
  return [
    v["--bg"] || (skin?.mode === "dark" ? "#0c0c0c" : "#f5f6f8"),
    v["--surface"] || (skin?.mode === "dark" ? "#161616" : "#ffffff"),
    v["--accent"] || (skin?.mode === "dark" ? "#f2f2f2" : "#2563eb"),
    v["--sidebar-bg"] || v["--surface"] || "#ffffff",
  ];
}

export function exportSkinJson(skin) {
  const payload = {
    schema: "picdock-skin/v1",
    id: skin.id,
    name: skin.name,
    description: skin.description || "",
    mode: skin.mode === "dark" ? "dark" : "light",
    variables: skin.variables || {},
    wallpaper: skin.wallpaper || "",
    wallpaper_blur: Number(skin.wallpaper_blur) || 0,
    wallpaper_opacity: Number(skin.wallpaper_opacity) || 0,
    custom_css: skin.custom_css || "",
  };
  const blob = new Blob([JSON.stringify(payload, null, 2)], {
    type: "application/json;charset=utf-8",
  });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${skin.id || "custom-skin"}.picdock-skin.json`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export function downloadSkinTemplate() {
  exportSkinJson({
    id: "ocean-example",
    name: "海盐蓝（示例）",
    description: "自定义 PicDock 皮肤包开发模板，可自由修改变量、壁纸与 CSS",
    mode: "light",
    variables: { ...SKIN_PRESETS[0].variables },
    wallpaper: "",
    wallpaper_blur: 0,
    wallpaper_opacity: 35,
    custom_css: "/* 可在这里添加自定义 CSS，禁止 @import / javascript: / < > */\n",
  });
}

const storedSize = Number(read(KEYS.gridSize, "220"));
const storedQuality = Number(read(KEYS.webpQuality, "82"));
const storedView = read(KEYS.viewMode, "grid");
const storedFit = read(KEYS.gridFit, "cover");
const storedCopyMode = read(KEYS.autoCopyMode, "all");
const storedCopyFormat = read(KEYS.autoCopyFormat, "url");

export const prefs = reactive({
  theme: readInitialTheme(),
  viewMode: ["grid", "table"].includes(storedView) ? storedView : "grid",
  gridSize:
    Number.isFinite(storedSize) && storedSize >= 140 && storedSize <= 380
      ? storedSize
      : 220,
  gridFit: ["cover", "contain"].includes(storedFit) ? storedFit : "cover",
  autoCopyMode: ["all", "single", "off"].includes(storedCopyMode)
    ? storedCopyMode
    : "all",
  autoCopyFormat: ["url", "markdown", "html", "bbcode", "custom"].includes(
    storedCopyFormat,
  )
    ? storedCopyFormat
    : "url",
  autoWebP: read(KEYS.autoWebP, "false") === "true",
  webpQuality:
    Number.isFinite(storedQuality) && storedQuality >= 50 && storedQuality <= 95
      ? storedQuality
      : 82,
});

export function setPref(key, value) {
  prefs[key] = value;
  write(KEYS[key], value);
  if (key === "theme") {
    write(LEGACY_THEME_KEY, value);
    applyTheme(value);
  }
}

export function initTheme() {
  applyTheme(prefs.theme);
}
