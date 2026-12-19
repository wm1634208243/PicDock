import { reactive } from "vue";

const KEYS = {
  theme: "picdock-theme",
  viewMode: "picdock-view-mode",
  gridSize: "picdock-grid-size",
  gridFit: "picdock-grid-fit",
  autoCopyMode: "picdock-auto-copy",
  autoCopyFormat: "picdock-auto-copy-format",
  autoWebP: "picdock-auto-webp",
  webpQuality: "picdock-webp-quality",
};

export const THEME_OPTIONS = [
  { id: "system", label: "跟随系统" },
  { id: "light", label: "浅色" },
  { id: "dark", label: "深色" },
  { id: "warm", label: "暖纸" },
];

export const THEME_COLORS = {
  light: "#f5f6f8",
  dark: "#0d0f12",
  warm: "#f6f1e7",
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

export function resolveTheme(mode) {
  if (mode === "light" || mode === "dark" || mode === "warm") return mode;
  try {
    if (
      window.matchMedia &&
      window.matchMedia("(prefers-color-scheme: dark)").matches
    ) {
      return "dark";
    }
  } catch {
    /* fallback light */
  }
  return "light";
}

export function applyTheme(mode) {
  const resolved = resolveTheme(mode);
  document.documentElement.setAttribute("data-theme", resolved);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute("content", THEME_COLORS[resolved] || THEME_COLORS.light);
  }
  return resolved;
}

const storedSize = Number(read(KEYS.gridSize, "220"));
const storedQuality = Number(read(KEYS.webpQuality, "82"));
const storedTheme = read(KEYS.theme, "system");
const storedView = read(KEYS.viewMode, "grid");
const storedFit = read(KEYS.gridFit, "cover");
const storedCopyMode = read(KEYS.autoCopyMode, "all");
const storedCopyFormat = read(KEYS.autoCopyFormat, "url");

export const prefs = reactive({
  theme: ["system", "light", "dark", "warm"].includes(storedTheme)
    ? storedTheme
    : "system",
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
  if (key === "theme") applyTheme(value);
}

export function initTheme() {
  applyTheme(prefs.theme);
}
