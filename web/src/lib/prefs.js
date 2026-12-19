import { reactive } from "vue";

const THEME_KEY = "picdock-theme";
const LEGACY_THEME_KEY = "picdock-admin-theme";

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

function readInitialTheme() {
  const stored = read(THEME_KEY, null) ?? read(LEGACY_THEME_KEY, null);
  if (stored && (SKIN_IDS.includes(stored) || stored === "system")) {
    return stored;
  }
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

export function applyTheme(mode) {
  const resolved = resolveTheme(mode);
  document.documentElement.setAttribute("data-theme", resolved);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute("content", THEME_COLORS[resolved] || THEME_COLORS.magazine);
  }
  return resolved;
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
