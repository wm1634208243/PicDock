import { reactive, ref } from "vue";

const THEME_KEY = "picdock-theme";
const LEGACY_THEME_KEY = "picdock-admin-theme";
const CUSTOM_CACHE_KEY = "picdock-active-custom-skin";
const STYLE_ELEMENT_ID = "picdock-custom-skin-style";

const KEYS = {
  theme: THEME_KEY,
  layout: "picdock-layout",
  layoutOverride: "picdock-layout-override",
  galleryLayout: "picdock-gallery-layout",
  navStyle: "picdock-nav-style",
  controlShape: "picdock-control-shape",
  viewMode: "picdock-view-mode",
  gridSize: "picdock-grid-size",
  gridFit: "picdock-grid-fit",
  autoCopyMode: "picdock-auto-copy",
  autoCopyFormat: "picdock-auto-copy-format",
  autoWebP: "picdock-auto-webp",
  webpQuality: "picdock-webp-quality",
  pageSize: "picdock-page-size",
};

export const GALLERY_PAGE_SIZE_OPTIONS = [12, 24, 48, 96];
export const DEFAULT_GALLERY_PAGE_SIZE = 24;
export const MIN_GALLERY_PAGE_SIZE = 1;
export const MAX_GALLERY_PAGE_SIZE = 100;

export function normalizeGalleryPageSize(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return DEFAULT_GALLERY_PAGE_SIZE;
  const rounded = Math.round(n);
  if (GALLERY_PAGE_SIZE_OPTIONS.includes(rounded)) return rounded;
  if (rounded < MIN_GALLERY_PAGE_SIZE || rounded > MAX_GALLERY_PAGE_SIZE) {
    return DEFAULT_GALLERY_PAGE_SIZE;
  }
  return rounded;
}

export const SKIN_IDS = ["magazine", "soft", "dark", "dense", "photo"];

export const SKIN_DEFAULT_LAYOUT = {
  magazine: "topbar",
  soft: "sidebar",
  dark: "sidebar",
  dense: "sidebar",
  photo: "topbar",
};

export const LAYOUT_OPTIONS = [
  { id: "sidebar", label: "左侧边栏" },
  { id: "topbar", label: "顶部横栏" },
];

export const DENSITY_OPTIONS = [
  { id: "compact", label: "紧凑" },
  { id: "normal", label: "标准" },
  { id: "spacious", label: "宽松" },
];

export const FONT_OPTIONS = [
  { id: "sans", label: "无衬线" },
  { id: "serif", label: "衬线体" },
  { id: "mono", label: "等宽体" },
];

export const SURFACE_OPTIONS = [
  { id: "border", label: "描边" },
  { id: "flat", label: "扁平" },
  { id: "shadow", label: "阴影" },
  { id: "glass", label: "毛玻璃" },
];

export const GALLERY_LAYOUT_OPTIONS = [
  { id: "grid", label: "网格" },
  { id: "editorial", label: "杂志无框" },
  { id: "hero", label: "大图墙" },
  { id: "mosaic", label: "拼图墙" },
  { id: "rows", label: "行表" },
];

export const NAV_STYLE_OPTIONS = [
  { id: "default", label: "常规" },
  { id: "floating", label: "悬浮" },
  { id: "slim", label: "极窄" },
  { id: "editorial", label: "报刊细线" },
];

export const CONTROL_SHAPE_OPTIONS = [
  { id: "default", label: "跟随圆角" },
  { id: "sharp", label: "直角" },
  { id: "compact", label: "紧凑" },
  { id: "rounded", label: "圆润" },
  { id: "pill", label: "胶囊" },
];

export const THEME_OPTIONS = [
  {
    id: "magazine",
    label: "杂志",
    desc: "暖纸画刊 · 双线报头 · 朱砂印记",
    swatches: ["#f6f2e8", "#fffdf8", "#141311", "#b83a24"],
  },
  {
    id: "soft",
    label: "晴岚",
    desc: "液态玻璃 · 悬浮高光 · 透光折射",
    swatches: ["#c9dcff", "#f6d8ff", "#ffffff", "#3b6ef5"],
  },
  {
    id: "dark",
    label: "玄夜",
    desc: "黑曜石台 · 青碧微光 · 等宽精密",
    swatches: ["#08090c", "#12151c", "#eef2f7", "#2dd4bf"],
  },
  {
    id: "dense",
    label: "靛序",
    desc: "深靛侧栏 · 工程钴蓝 · 斑马行表",
    swatches: ["#edf1f5", "#0f1b2d", "#2563eb", "#ffffff"],
  },
  {
    id: "photo",
    label: "胶片",
    desc: "暗房琥珀 · 熏黑玻璃 · 沉浸拼图",
    swatches: ["#110d0b", "#3d2618", "#e5a44d", "#f6efe6"],
  },
  {
    id: "system",
    label: "跟随系统",
    desc: "自动在晴岚与玄夜间切换",
    swatches: ["#c9dcff", "#3b6ef5", "#08090c", "#2dd4bf"],
  },
];

export const SKIN_PRESETS = [
  {
    name: "海盐蓝",
    mode: "light",
    layout: "sidebar",
    density: "normal",
    font: "sans",
    surface_style: "shadow",
    gallery_layout: "grid",
    nav_style: "floating",
    control_shape: "rounded",
    description: "清爽通透的蓝白悬浮侧栏工作空间",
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
    layout: "sidebar",
    density: "normal",
    font: "serif",
    surface_style: "border",
    gallery_layout: "editorial",
    nav_style: "slim",
    control_shape: "sharp",
    description: "极窄侧栏与杂志无框图文排版",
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
    name: "顶栏毛玻璃",
    mode: "light",
    layout: "topbar",
    density: "spacious",
    font: "sans",
    surface_style: "glass",
    gallery_layout: "mosaic",
    nav_style: "floating",
    control_shape: "pill",
    description: "悬浮胶囊顶栏 + 无缝拼图墙",
    variables: {
      "--bg": "#f1f5f9",
      "--bg-subtle": "#e2e8f0",
      "--surface": "#ffffff",
      "--surface-hover": "#f8fafc",
      "--ink": "#0f172a",
      "--muted": "#64748b",
      "--border": "#cbd5e1",
      "--border-strong": "#94a3b8",
      "--accent": "#6366f1",
      "--accent-hover": "#4f46e5",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#eef2ff",
      "--sidebar-bg": "#ffffff",
      "--sidebar-ink": "#0f172a",
      "--sidebar-muted": "#64748b",
      "--sidebar-hover": "#eef2ff",
      "--sidebar-border": "#cbd5e1",
      "--sidebar-active": "#6366f1",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "8px",
      "--radius": "14px",
      "--radius-lg": "20px",
    },
  },
  {
    name: "赛博青",
    mode: "dark",
    layout: "topbar",
    density: "compact",
    font: "mono",
    surface_style: "border",
    gallery_layout: "rows",
    nav_style: "default",
    control_shape: "compact",
    description: "深蓝夜幕、等宽字体与高密度行表",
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

export const BUILTIN_SKIN_BLUEPRINTS = {
  magazine: {
    name: "杂志",
    description: "基于「杂志」定制：暖纸底色、衬线标题与锐利细线",
    mode: "light",
    layout: "topbar",
    density: "normal",
    font: "serif",
    surface_style: "border",
    gallery_layout: "editorial",
    nav_style: "editorial",
    control_shape: "sharp",
    variables: {
      "--bg": "#f3efe6",
      "--bg-subtle": "#e8e1d4",
      "--surface": "#f7f4ed",
      "--surface-hover": "#efe9dc",
      "--ink": "#141414",
      "--ink-secondary": "#3b3730",
      "--muted": "#6d675e",
      "--border": "#d8d1c4",
      "--border-strong": "#1a1a1a",
      "--accent": "#141414",
      "--accent-hover": "#2d2a26",
      "--accent-ink": "#f7f4ed",
      "--accent-soft": "#e8e1d4",
      "--sidebar-bg": "#f3efe6",
      "--sidebar-ink": "#141414",
      "--sidebar-muted": "#6d675e",
      "--sidebar-hover": "#e8e1d4",
      "--sidebar-border": "#1a1a1a",
      "--sidebar-active": "#141414",
      "--sidebar-active-ink": "#f7f4ed",
      "--radius-sm": "0px",
      "--radius": "0px",
      "--radius-lg": "0px",
    },
  },
  soft: {
    name: "晴岚",
    description: "基于「晴岚」定制：柔紫雾面、悬浮圆角侧栏与胶囊控件",
    mode: "light",
    layout: "sidebar",
    density: "normal",
    font: "sans",
    surface_style: "shadow",
    gallery_layout: "grid",
    nav_style: "floating",
    control_shape: "pill",
    variables: {
      "--bg": "#efeaf8",
      "--bg-subtle": "#f4f0fb",
      "--surface": "#ffffff",
      "--surface-hover": "#f9f7fd",
      "--ink": "#2a2740",
      "--ink-secondary": "#514d6c",
      "--muted": "#8b86a3",
      "--border": "#e6e0f2",
      "--border-strong": "#d5cce9",
      "--accent": "#7b6cf6",
      "--accent-hover": "#6555eb",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#efeaff",
      "--sidebar-bg": "#ffffff",
      "--sidebar-ink": "#2a2740",
      "--sidebar-muted": "#8b86a3",
      "--sidebar-hover": "#f4f0fb",
      "--sidebar-border": "#e6e0f2",
      "--sidebar-active": "#efeaff",
      "--sidebar-active-ink": "#5b4ee0",
      "--radius-sm": "10px",
      "--radius": "14px",
      "--radius-lg": "22px",
    },
  },
  dark: {
    name: "玄夜",
    description: "基于「玄夜」定制：极黑画布、极窄侧栏与非对称大图墙",
    mode: "dark",
    layout: "sidebar",
    density: "normal",
    font: "sans",
    surface_style: "border",
    gallery_layout: "hero",
    nav_style: "slim",
    control_shape: "compact",
    variables: {
      "--bg": "#0c0c0c",
      "--bg-subtle": "#141414",
      "--surface": "#161616",
      "--surface-hover": "#1e1e1e",
      "--ink": "#f2f2f2",
      "--ink-secondary": "#c9c9c9",
      "--muted": "#9a9a9a",
      "--border": "#262626",
      "--border-strong": "#3a3a3a",
      "--accent": "#f2f2f2",
      "--accent-hover": "#ffffff",
      "--accent-ink": "#0c0c0c",
      "--accent-soft": "#222222",
      "--sidebar-bg": "#090909",
      "--sidebar-ink": "#e8e8e8",
      "--sidebar-muted": "#8a8a8a",
      "--sidebar-hover": "#181818",
      "--sidebar-border": "#1e1e1e",
      "--sidebar-active": "#1f1f1f",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "4px",
      "--radius": "6px",
      "--radius-lg": "10px",
    },
  },
  dense: {
    name: "靛序",
    description: "基于「靛序」定制：深蓝侧栏、工程蓝与高密度行表",
    mode: "light",
    layout: "sidebar",
    density: "compact",
    font: "sans",
    surface_style: "border",
    gallery_layout: "rows",
    nav_style: "default",
    control_shape: "compact",
    variables: {
      "--bg": "#f4f6f8",
      "--bg-subtle": "#ebeff4",
      "--surface": "#ffffff",
      "--surface-hover": "#f7f9fb",
      "--ink": "#1f2933",
      "--ink-secondary": "#43505e",
      "--muted": "#6b7785",
      "--border": "#d9e0e7",
      "--border-strong": "#bcc7d4",
      "--accent": "#1d4ed8",
      "--accent-hover": "#1e40af",
      "--accent-ink": "#ffffff",
      "--accent-soft": "#e8eefc",
      "--sidebar-bg": "#1b2430",
      "--sidebar-ink": "#e8eef5",
      "--sidebar-muted": "#93a0ae",
      "--sidebar-hover": "rgba(255, 255, 255, 0.08)",
      "--sidebar-border": "#283444",
      "--sidebar-active": "#1d4ed8",
      "--sidebar-active-ink": "#ffffff",
      "--radius-sm": "4px",
      "--radius": "4px",
      "--radius-lg": "6px",
    },
  },
  photo: {
    name: "胶片",
    description: "基于「胶片」定制：暗房深灰、半透毛玻璃顶栏与拼图墙",
    mode: "dark",
    layout: "topbar",
    density: "compact",
    font: "sans",
    surface_style: "glass",
    gallery_layout: "mosaic",
    nav_style: "default",
    control_shape: "default",
    variables: {
      "--bg": "#101010",
      "--bg-subtle": "#181818",
      "--surface": "#1a1a1a",
      "--surface-hover": "#262626",
      "--ink": "#f5f5f5",
      "--ink-secondary": "#d4d4d4",
      "--muted": "#b0b0b0",
      "--border": "#2c2c2c",
      "--border-strong": "#404040",
      "--accent": "#f5f5f5",
      "--accent-hover": "#ffffff",
      "--accent-ink": "#111111",
      "--accent-soft": "#262626",
      "--sidebar-bg": "#121212",
      "--sidebar-ink": "#f5f5f5",
      "--sidebar-muted": "#b5b5b5",
      "--sidebar-hover": "rgba(255, 255, 255, 0.08)",
      "--sidebar-border": "#262626",
      "--sidebar-active": "#ffffff",
      "--sidebar-active-ink": "#111111",
      "--radius-sm": "8px",
      "--radius": "10px",
      "--radius-lg": "16px",
    },
  },
};

export function getActiveThemeBlueprint(mode = prefs.theme) {
  const isBuiltin = SKIN_IDS.includes(mode) || mode === "system";
  if (isBuiltin) {
    const resolved = resolveTheme(mode);
    const bp = BUILTIN_SKIN_BLUEPRINTS[resolved] || BUILTIN_SKIN_BLUEPRINTS.magazine;
    const activeLayout = getEffectiveLayout(mode);
    const navStyle =
      prefs.navStyle ||
      (activeLayout !== bp.layout ? "default" : bp.nav_style);
    return {
      sourceName: bp.name,
      name: `${bp.name} · 自定义`,
      description: bp.description,
      mode: bp.mode,
      layout: activeLayout,
      density: bp.density,
      font: bp.font,
      surface_style: bp.surface_style,
      gallery_layout: prefs.galleryLayout || bp.gallery_layout,
      nav_style: navStyle,
      control_shape: prefs.controlShape || bp.control_shape,
      variables: { ...bp.variables },
    };
  }
  const skin = findCustomSkin(mode);
  if (skin) {
    return {
      sourceName: skin.name,
      name: `${skin.name} · 副本`,
      description: skin.description || "",
      mode: skin.mode === "dark" ? "dark" : "light",
      layout: getEffectiveLayout(mode),
      density: skin.density || "normal",
      font: skin.font || "sans",
      surface_style: skin.surface_style || "border",
      gallery_layout: prefs.galleryLayout || skin.gallery_layout || "grid",
      nav_style: prefs.navStyle || skin.nav_style || "default",
      control_shape: prefs.controlShape || skin.control_shape || "default",
      variables: {
        ...(BUILTIN_SKIN_BLUEPRINTS[skin.mode === "dark" ? "dark" : "soft"].variables),
        ...(skin.variables || {}),
      },
      wallpaper: skin.wallpaper || "",
      wallpaper_blur: Number(skin.wallpaper_blur) || 0,
      wallpaper_opacity: skin.wallpaper_opacity !== undefined ? Number(skin.wallpaper_opacity) : 45,
      custom_css: skin.custom_css || "",
    };
  }
  return getActiveThemeBlueprint("magazine");
}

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
  magazine: "#f6f2e8",
  soft: "#dde8ff",
  dark: "#08090c",
  dense: "#edf1f5",
  photo: "#110d0b",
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
  return "soft";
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

function clearCustomConfigAttrs() {
  const root = document.documentElement;
  for (const attr of Array.from(root.attributes)) {
    if (attr.name.startsWith("data-cfg-")) {
      root.removeAttribute(attr.name);
    }
  }
}

export function getSkinDefaultLayout(mode = prefs.theme) {
  if (SKIN_IDS.includes(mode) || mode === "system") {
    const resolved = resolveTheme(mode);
    return SKIN_DEFAULT_LAYOUT[resolved] || "sidebar";
  }
  const skin = findCustomSkin(mode);
  return skin && ["sidebar", "topbar"].includes(skin.layout) ? skin.layout : "sidebar";
}

export function getEffectiveLayout(mode = prefs.theme) {
  if (prefs.layoutOverride && (prefs.layout === "sidebar" || prefs.layout === "topbar")) {
    return prefs.layout;
  }
  return getSkinDefaultLayout(mode);
}

function clearStructureOverrideAttrs() {
  const root = document.documentElement;
  root.removeAttribute("data-gallery-override");
  root.removeAttribute("data-nav-override");
  root.removeAttribute("data-shape-override");
}

function applyStructureOverrides() {
  const root = document.documentElement;
  const isBuiltin = SKIN_IDS.includes(prefs.theme) || prefs.theme === "system";
  const defaultLayout = getSkinDefaultLayout(prefs.theme);
  const activeLayout = getEffectiveLayout(prefs.theme);
  root.setAttribute("data-layout", activeLayout);

  if (prefs.galleryLayout) {
    root.setAttribute("data-gallery-layout", prefs.galleryLayout);
    root.setAttribute("data-gallery-override", "true");
  } else {
    root.removeAttribute("data-gallery-override");
    if (isBuiltin) root.removeAttribute("data-gallery-layout");
  }

  const layoutDiffersFromSkin = isBuiltin && prefs.layoutOverride && activeLayout !== defaultLayout;
  if (prefs.navStyle) {
    root.setAttribute("data-nav-style", prefs.navStyle);
    root.setAttribute("data-nav-override", "true");
  } else if (layoutDiffersFromSkin) {
    root.removeAttribute("data-nav-style");
    root.setAttribute("data-nav-override", "true");
  } else {
    root.removeAttribute("data-nav-override");
    if (isBuiltin) root.removeAttribute("data-nav-style");
  }

  if (prefs.controlShape) {
    root.setAttribute("data-control-shape", prefs.controlShape);
    root.setAttribute("data-shape-override", "true");
  } else {
    root.removeAttribute("data-shape-override");
    if (isBuiltin) root.removeAttribute("data-control-shape");
  }
}

function clearCustomSkinDOM() {
  const root = document.documentElement;
  root.removeAttribute("data-skin-custom");
  root.removeAttribute("data-has-wallpaper");
  root.removeAttribute("data-density");
  root.removeAttribute("data-font");
  root.removeAttribute("data-surface");
  root.removeAttribute("data-gallery-layout");
  root.removeAttribute("data-nav-style");
  root.removeAttribute("data-control-shape");
  clearStructureOverrideAttrs();
  clearCustomConfigAttrs();
  root.setAttribute("data-layout", prefs.layout === "topbar" ? "topbar" : "sidebar");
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
  if (/["'\\<>()]/.test(trimmed) || trimmed.includes("..")) return "";
  if (
    trimmed.startsWith("/i/") ||
    trimmed.startsWith("/t/") ||
    trimmed.startsWith("/theme-assets/")
  ) {
    return trimmed;
  }
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  return "";
}

function sanitizeCSS(raw) {
  if (typeof raw !== "string") return "";
  const lower = raw.toLowerCase();
  for (const pat of ["@import", "expression(", "javascript:", "behavior:", "-moz-binding", "<", ">"]) {
    if (lower.includes(pat)) return "";
  }
  return raw.slice(0, 65536);
}

export function renderCustomSkin(skin) {
  if (!skin || !skin.id) {
    clearCustomSkinDOM();
    return;
  }
  const root = document.documentElement;
  const baseMode = skin.mode === "dark" ? "dark" : "soft";
  root.setAttribute("data-theme", baseMode);
  root.setAttribute("data-skin-custom", skin.id);

  const layout = ["sidebar", "topbar"].includes(skin.layout) ? skin.layout : "sidebar";
  const density = ["compact", "normal", "spacious"].includes(skin.density) ? skin.density : "normal";
  const font = ["sans", "serif", "mono"].includes(skin.font) ? skin.font : "sans";
  const surface = ["border", "flat", "shadow", "glass"].includes(skin.surface_style) ? skin.surface_style : "border";
  const galleryLayout = ["grid", "editorial", "hero", "mosaic", "rows"].includes(skin.gallery_layout)
    ? skin.gallery_layout
    : "grid";
  const navStyle = ["default", "floating", "slim", "editorial"].includes(skin.nav_style)
    ? skin.nav_style
    : "default";
  const controlShape = ["default", "sharp", "compact", "rounded", "pill"].includes(skin.control_shape)
    ? skin.control_shape
    : "default";

  root.setAttribute("data-layout", layout);
  root.setAttribute("data-density", density);
  root.setAttribute("data-font", font);
  root.setAttribute("data-surface", surface);
  root.setAttribute("data-gallery-layout", galleryLayout);
  root.setAttribute("data-nav-style", navStyle);
  root.setAttribute("data-control-shape", controlShape);
  if (skin.id === "preview") {
    clearStructureOverrideAttrs();
  }

  const lines = [];
  const vars = skin.variables || {};
  for (const [key, rawVal] of Object.entries(vars)) {
    if (!ALLOWED_SKIN_TOKENS.includes(key)) continue;
    const clean = safeTokenValue(rawVal);
    if (clean) lines.push(`  ${key}: ${clean};`);
  }

  // Apply declarative config_schema values as CSS vars + data-cfg-* attributes.
  clearCustomConfigAttrs();
  const schema = Array.isArray(skin.config_schema) ? skin.config_schema : [];
  const values = skin.config_values && typeof skin.config_values === "object" ? skin.config_values : {};
  for (const field of schema) {
    if (!field || !field.key) continue;
    const rawVal = values[field.key] !== undefined ? values[field.key] : field.default;
    if (rawVal === undefined || rawVal === null || rawVal === "") continue;
    const strVal = String(rawVal);
    if (!/[<>;{}]/.test(strVal)) {
      root.setAttribute(`data-cfg-${field.key}`, strVal);
    }
    const varName =
      field.css_var && /^--[a-z][a-z0-9-]{0,40}$/.test(field.css_var)
        ? field.css_var
        : `--cfg-${field.key}`;
    const cssVal = safeTokenValue(field.type === "range" && field.unit ? `${strVal}${field.unit}` : strVal);
    if (cssVal) lines.push(`  ${varName}: ${cssVal};`);
  }

  const wp = safeWallpaperURL(skin.wallpaper);
  if (wp) {
    const blur = Math.min(24, Math.max(0, Number(skin.wallpaper_blur) || 0));
    const opacity = Math.min(95, Math.max(0, Number(skin.wallpaper_opacity) ?? 35));
    const tint =
      skin.mode === "dark"
        ? `rgba(10,12,16,${(opacity / 100).toFixed(2)})`
        : `rgba(255,255,255,${(opacity / 100).toFixed(2)})`;
    lines.push(`  --skin-wallpaper-image: url("${wp}");`);
    lines.push(`  --skin-wallpaper-blur: ${blur}px;`);
    lines.push(`  --skin-wallpaper-tint: ${tint};`);
    root.setAttribute("data-has-wallpaper", "true");
  } else {
    root.removeAttribute("data-has-wallpaper");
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
    applyStructureOverrides();
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute("content", THEME_COLORS[resolved] || THEME_COLORS.soft);
    }
    return resolved;
  }
  const skin = findCustomSkin(mode);
  if (skin) {
    renderCustomSkin(skin);
    applyStructureOverrides();
    write(CUSTOM_CACHE_KEY, JSON.stringify(skin));
    return skin.id;
  }
  clearCustomSkinDOM();
  document.documentElement.setAttribute("data-theme", "soft");
  applyStructureOverrides();
  return "soft";
}

export function setCustomSkins(list) {
  customSkins.value = Array.isArray(list) ? list : [];
  if (!SKIN_IDS.includes(prefs.theme) && prefs.theme !== "system") {
    const active = customSkins.value.find((s) => s.id === prefs.theme);
    if (active) {
      renderCustomSkin(active);
      write(CUSTOM_CACHE_KEY, JSON.stringify(active));
    } else if (customSkins.value.length >= 0) {
      setPref("theme", "soft");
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
    schema: "picdock-theme/v2",
    id: skin.id,
    name: skin.name,
    description: skin.description || "",
    author: skin.author || "",
    version: skin.version || "1.0.0",
    mode: skin.mode === "dark" ? "dark" : "light",
    layout: skin.layout || "sidebar",
    density: skin.density || "normal",
    font: skin.font || "sans",
    surface_style: skin.surface_style || "border",
    gallery_layout: skin.gallery_layout || "grid",
    nav_style: skin.nav_style || "default",
    control_shape: skin.control_shape || "default",
    preview: skin.preview || "",
    variables: skin.variables || {},
    wallpaper: skin.wallpaper || "",
    wallpaper_blur: Number(skin.wallpaper_blur) || 0,
    wallpaper_opacity: Number(skin.wallpaper_opacity) || 0,
    custom_css: skin.custom_css || "",
    config_schema: Array.isArray(skin.config_schema) ? skin.config_schema : [],
    config_values: skin.config_values || {},
  };
  const blob = new Blob([JSON.stringify(payload, null, 2)], {
    type: "application/json;charset=utf-8",
  });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${skin.id || "custom-theme"}.picdock-theme.json`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export function exportSkinZipUrl(id) {
  return `/api/skins/export?id=${encodeURIComponent(id)}`;
}

export function downloadSkinTemplate() {
  exportSkinJson({
    id: "aurora-glass",
    name: "极光毛玻璃（模板）",
    description: "PicDock v2 主题清单模板，支持打包为 .zip（含 picdock-theme.json、theme.css、preview.png、wallpaper.webp）",
    author: "YourName",
    version: "1.0.0",
    mode: "light",
    layout: "topbar",
    density: "normal",
    font: "sans",
    surface_style: "glass",
    gallery_layout: "mosaic",
    nav_style: "floating",
    control_shape: "pill",
    variables: { ...SKIN_PRESETS[2].variables },
    wallpaper: "",
    wallpaper_blur: 6,
    wallpaper_opacity: 40,
    custom_css: "/* 可在这里覆盖细节样式；为保证安全请使用后代选择器（.a .b），禁止 @import / javascript: / < > */\n",
    config_schema: [
      {
        key: "accent_override",
        label: "主强调色",
        type: "color",
        css_var: "--accent",
        default: "#6366f1",
        help: "在主题配置面板中实时调整主题主色",
      },
      {
        key: "card_radius",
        label: "卡片圆角",
        type: "range",
        css_var: "--radius",
        unit: "px",
        min: 0,
        max: 24,
        step: 2,
        default: 14,
      },
    ],
    config_values: {
      accent_override: "#6366f1",
      card_radius: 14,
    },
  });
}

const storedSize = Number(read(KEYS.gridSize, "220"));
const storedQuality = Number(read(KEYS.webpQuality, "82"));
const storedLayout = read(KEYS.layout, "sidebar");
const storedLayoutOverride = read(KEYS.layoutOverride, "") === "true";
const storedGalleryLayout = read(KEYS.galleryLayout, "");
const storedNavStyle = read(KEYS.navStyle, "");
const storedControlShape = read(KEYS.controlShape, "");
const storedView = read(KEYS.viewMode, "grid");
const storedFit = read(KEYS.gridFit, "cover");
const storedCopyMode = read(KEYS.autoCopyMode, "all");
const storedCopyFormat = read(KEYS.autoCopyFormat, "url");
const storedPageSize = read(KEYS.pageSize, String(DEFAULT_GALLERY_PAGE_SIZE));

const VALID_GALLERY_LAYOUTS = ["grid", "editorial", "hero", "mosaic", "rows"];
const VALID_NAV_STYLES = ["default", "floating", "slim", "editorial"];
const VALID_CONTROL_SHAPES = ["default", "sharp", "compact", "rounded", "pill"];

export const prefs = reactive({
  theme: readInitialTheme(),
  layout: ["sidebar", "topbar"].includes(storedLayout) ? storedLayout : "sidebar",
  layoutOverride: storedLayoutOverride,
  galleryLayout: VALID_GALLERY_LAYOUTS.includes(storedGalleryLayout) ? storedGalleryLayout : "",
  navStyle: VALID_NAV_STYLES.includes(storedNavStyle) ? storedNavStyle : "",
  controlShape: VALID_CONTROL_SHAPES.includes(storedControlShape) ? storedControlShape : "",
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
  pageSize: normalizeGalleryPageSize(storedPageSize),
});

export function setPref(key, value) {
  if (key === "pageSize") {
    const next = normalizeGalleryPageSize(value);
    prefs.pageSize = next;
    write(KEYS.pageSize, next);
    return;
  }
  prefs[key] = value;
  if (key === "layoutOverride") {
    if (value) {
      write(KEYS.layoutOverride, "true");
    } else {
      removeKey(KEYS.layoutOverride);
      removeKey(KEYS.layout);
      prefs.layout = getSkinDefaultLayout(prefs.theme);
    }
    applyStructureOverrides();
    return;
  }
  if (key === "galleryLayout" || key === "navStyle" || key === "controlShape") {
    if (value) {
      write(KEYS[key], value);
    } else {
      removeKey(KEYS[key]);
    }
    if (key === "navStyle" && value === "slim") {
      prefs.layout = "sidebar";
      prefs.layoutOverride = true;
      write(KEYS.layout, "sidebar");
      write(KEYS.layoutOverride, "true");
    } else if (key === "navStyle" && value === "editorial") {
      prefs.layout = "topbar";
      prefs.layoutOverride = true;
      write(KEYS.layout, "topbar");
      write(KEYS.layoutOverride, "true");
    }
    // When reverting a custom skin's quick override back to "", restore that skin's own field.
    const isCustom = !SKIN_IDS.includes(prefs.theme) && prefs.theme !== "system";
    if (!value && isCustom) {
      const active = findCustomSkin(prefs.theme);
      if (active) {
        renderCustomSkin(active);
      }
    }
    applyStructureOverrides();
    return;
  }
  write(KEYS[key], value);
  if (key === "theme") {
    write(LEGACY_THEME_KEY, value);
    // Reset sticky structural/zoom overrides so the newly chosen skin displays its full native layout.
    prefs.layoutOverride = false;
    prefs.galleryLayout = "";
    prefs.navStyle = "";
    prefs.controlShape = "";
    prefs.gridSize = 220;
    removeKey(KEYS.layoutOverride);
    removeKey(KEYS.layout);
    removeKey(KEYS.galleryLayout);
    removeKey(KEYS.navStyle);
    removeKey(KEYS.controlShape);
    removeKey(KEYS.gridSize);
    applyTheme(value);
  }
  if (key === "layout") {
    const next = value === "topbar" ? "topbar" : "sidebar";
    prefs.layout = next;
    prefs.layoutOverride = true;
    write(KEYS.layout, next);
    write(KEYS.layoutOverride, "true");
    // Clear an incompatible navStyle so switching sidebar <-> topbar always takes effect visibly.
    if (next === "sidebar" && prefs.navStyle === "editorial") {
      prefs.navStyle = "";
      removeKey(KEYS.navStyle);
    } else if (next === "topbar" && prefs.navStyle === "slim") {
      prefs.navStyle = "";
      removeKey(KEYS.navStyle);
    }
    applyStructureOverrides();
  }
}

export function initTheme() {
  applyTheme(prefs.theme);
}
