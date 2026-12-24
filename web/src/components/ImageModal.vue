<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import {
  ChevronLeft,
  ChevronRight,
  ClipboardCopy,
  Copy,
  Download,
  ExternalLink,
  Grid2x2,
  ImageOff,
  LoaderCircle,
  Maximize2,
  Minimize2,
  Moon,
  PanelRightClose,
  PanelRightOpen,
  RefreshCw,
  RotateCcw,
  RotateCw,
  Save,
  Scan,
  Sun,
  Trash2,
  X,
  ZoomIn,
  ZoomOut,
} from "@lucide/vue";
import { api, buildCopyText, formatBytes, formatDate, tryCopy } from "../lib/api.js";

const MIN_SCALE = 0.05;
const MAX_SCALE = 8;
const MIN_FIT_SCALE = 0.01;

const props = defineProps({
  image: { type: Object, default: null },
  albums: { type: Array, default: () => [] },
  customTemplate: { type: String, default: "![{alt}]({url})" },
  hasPrev: { type: Boolean, default: false },
  hasNext: { type: Boolean, default: false },
  trashed: { type: Boolean, default: false },
});
const emit = defineEmits([
  "close",
  "prev",
  "next",
  "updated",
  "delete",
  "restore",
  "purge",
  "notify",
]);

const form = reactive({
  filename: "",
  alt: "",
  tags: "",
  album_id: "",
});
const saving = ref(false);
const imgError = ref(false);
const imgLoaded = ref(false);
const retryNonce = ref(0);
const downloading = ref(false);
const copyingImage = ref(false);

const livePlaying = ref(false);
const liveVideoRef = ref(null);
const modalRef = ref(null);
const stageRef = ref(null);
const imgRef = ref(null);

// Lightbox transform & view state. `scale` is pixel scale: 1 = 1 CSS px per image px.
const scale = ref(1);
const fitMode = ref(true);
const panX = ref(0);
const panY = ref(0);
const rotation = ref(0);
const stageBg = ref("dark"); // "dark" | "light" | "checker"
const panelHidden = ref(false);
const isFullscreen = ref(false);
const dragging = ref(false);
const wheeling = ref(false);
const naturalW = ref(0);
const naturalH = ref(0);
const stageInnerW = ref(0);
const stageInnerH = ref(0);

let longPressTimer = null;
let wheelTimer = null;
let dragPointerId = null;
let dragStartX = 0;
let dragStartY = 0;
let dragBasePanX = 0;
let dragBasePanY = 0;

// Touch gesture state (swipe & pinch)
let touchMode = ""; // "swipe" | "pan" | "pinch"
let touchStartX = 0;
let touchStartY = 0;
let touchStartPanX = 0;
let touchStartPanY = 0;
let pinchStartDist = 0;
let pinchStartScale = 1;
let pinchStartMidX = 0;
let pinchStartMidY = 0;
let lastTapTime = 0;
let panelHiddenBeforeFs = false;
let resizeObserver = null;

function clearLongPress() {
  if (longPressTimer) {
    clearTimeout(longPressTimer);
    longPressTimer = null;
  }
}

function clearWheelTimer() {
  if (wheelTimer) {
    clearTimeout(wheelTimer);
    wheelTimer = null;
  }
}

function resetView() {
  clearWheelTimer();
  wheeling.value = false;
  rotation.value = 0;
  dragging.value = false;
  dragPointerId = null;
  applyFit();
}

watch(
  () => props.image,
  (img) => {
    clearLongPress();
    imgError.value = false;
    imgLoaded.value = false;
    retryNonce.value = 0;
    livePlaying.value = false;
    naturalW.value = img?.width || 0;
    naturalH.value = img?.height || 0;
    fitMode.value = true;
    resetView();
    if (img) {
      form.filename = img.filename || "";
      form.alt = img.alt || "";
      form.tags = (img.tags || []).join(", ");
      form.album_id = img.album_id || "";
    }
    nextTick(() => {
      measureStage();
      if (fitMode.value) applyFit();
    });
  },
  { immediate: true },
);

const previewSrc = computed(() => {
  if (!props.image) return "";
  const base = props.trashed
    ? `${props.image.thumbnail_url}?full=1`
    : props.image.url;
  if (!retryNonce.value) return base;
  const sep = base.includes("?") ? "&" : "?";
  return `${base}${sep}retry=${retryNonce.value}`;
});

const placeholderThumbSrc = computed(() => {
  if (!props.image || props.trashed || !props.image.thumbnail_url) return "";
  if (props.image.thumbnail_url === props.image.url) return "";
  return props.image.thumbnail_url;
});

const zoomReadout = computed(() =>
  fitMode.value ? "适应" : `${Math.round(scale.value * 100)}%`,
);

const mediaBoxStyle = computed(() => {
  const w = naturalW.value || props.image?.width || 0;
  const h = naturalH.value || props.image?.height || 0;
  if (!w || !h) return {};
  return {
    width: `${w * scale.value}px`,
    height: `${h * scale.value}px`,
  };
});

const mediaTransformStyle = computed(() => {
  const parts = [];
  if (panX.value !== 0 || panY.value !== 0) {
    parts.push(`translate3d(${panX.value}px, ${panY.value}px, 0)`);
  }
  if (rotation.value !== 0) {
    parts.push(`rotate(${rotation.value}deg)`);
  }
  return {
    ...mediaBoxStyle.value,
    transform: parts.length ? parts.join(" ") : "none",
  };
});

const canPan = computed(() => {
  const vis = visualSize();
  return vis.w > stageInnerW.value + 1 || vis.h > stageInnerH.value + 1;
});

const stageBgLabel = computed(() => {
  if (stageBg.value === "light") return "浅色背景";
  if (stageBg.value === "checker") return "棋盘格背景";
  return "深色背景";
});

function clampScale(next) {
  return Math.min(MAX_SCALE, Math.max(MIN_SCALE, Number(next.toFixed(4))));
}

function clampFitScale(next) {
  return Math.min(MAX_SCALE, Math.max(MIN_FIT_SCALE, Number(Number(next).toFixed(4))));
}

function measureStage() {
  const el = stageRef.value;
  if (!el) return;
  const cs = typeof getComputedStyle === "function" ? getComputedStyle(el) : null;
  const padX = cs ? (parseFloat(cs.paddingLeft) || 0) + (parseFloat(cs.paddingRight) || 0) : 24;
  const padY = cs ? (parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0) : 24;
  stageInnerW.value = Math.max(0, el.clientWidth - padX);
  stageInnerH.value = Math.max(0, el.clientHeight - padY);
}

function orientedNatural() {
  const rotated = Math.abs(rotation.value) % 180 === 90;
  const w = naturalW.value || props.image?.width || 0;
  const h = naturalH.value || props.image?.height || 0;
  return rotated ? { w: h, h: w } : { w, h };
}

function visualSize() {
  const { w, h } = orientedNatural();
  return { w: w * scale.value, h: h * scale.value };
}

function computeFitScale() {
  const { w, h } = orientedNatural();
  if (!w || !h || stageInnerW.value < 8 || stageInnerH.value < 8) return 1;
  return Math.min(1, stageInnerW.value / w, stageInnerH.value / h);
}

function clampPan() {
  const vis = visualSize();
  const maxX = Math.max(0, (vis.w - stageInnerW.value) / 2);
  const maxY = Math.max(0, (vis.h - stageInnerH.value) / 2);
  panX.value = Math.min(maxX, Math.max(-maxX, panX.value));
  panY.value = Math.min(maxY, Math.max(-maxY, panY.value));
}

function applyFit() {
  measureStage();
  fitMode.value = true;
  scale.value = clampFitScale(computeFitScale());
  panX.value = 0;
  panY.value = 0;
}

function applyActualSize() {
  measureStage();
  fitMode.value = false;
  scale.value = 1;
  panX.value = 0;
  panY.value = 0;
  clampPan();
}

function zoomBy(factor, clientX, clientY) {
  const prev = scale.value;
  const next = clampScale(prev * factor);
  if (next === prev) return;
  fitMode.value = false;
  if (
    typeof clientX === "number" &&
    typeof clientY === "number" &&
    stageRef.value
  ) {
    const rect = stageRef.value.getBoundingClientRect();
    const cx = clientX - (rect.left + rect.width / 2);
    const cy = clientY - (rect.top + rect.height / 2);
    const ratio = next / prev;
    panX.value = cx - (cx - panX.value) * ratio;
    panY.value = cy - (cy - panY.value) * ratio;
  }
  scale.value = next;
  clampPan();
}

function zoomIn() {
  zoomBy(1.25);
}

function zoomOut() {
  zoomBy(1 / 1.25);
}

function toggleFitActual() {
  if (fitMode.value) applyActualSize();
  else applyFit();
}

function rotateCW() {
  rotation.value += 90;
  if (fitMode.value) applyFit();
  else clampPan();
}

function rotateCCW() {
  rotation.value -= 90;
  if (fitMode.value) applyFit();
  else clampPan();
}

function cycleStageBg() {
  const order = ["dark", "light", "checker"];
  const idx = order.indexOf(stageBg.value);
  stageBg.value = order[(idx + 1) % order.length];
}

function togglePanel() {
  panelHidden.value = !panelHidden.value;
  nextTick(() => {
    measureStage();
    if (fitMode.value) applyFit();
    else clampPan();
  });
}

function onStageResize() {
  measureStage();
  if (fitMode.value) applyFit();
  else clampPan();
}

async function toggleFullscreen() {
  if (typeof document === "undefined") return;
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen();
    } else if (modalRef.value?.requestFullscreen) {
      await modalRef.value.requestFullscreen();
    } else {
      emit("notify", "当前浏览器不支持全屏模式", true);
    }
  } catch {
    emit("notify", "无法切换全屏模式", true);
  }
}

function onFullscreenChange() {
  const now =
    typeof document !== "undefined" &&
    Boolean(document.fullscreenElement && document.fullscreenElement === modalRef.value);
  if (now && !isFullscreen.value) {
    panelHiddenBeforeFs = panelHidden.value;
    panelHidden.value = true;
  } else if (!now && isFullscreen.value) {
    panelHidden.value = panelHiddenBeforeFs;
  }
  isFullscreen.value = now;
  nextTick(() => {
    measureStage();
    if (fitMode.value) applyFit();
    else clampPan();
  });
}

function onStageWheel(event) {
  if (imgError.value || livePlaying.value) return;
  let dy = event.deltaY;
  if (event.deltaMode === 1) dy *= 32; // DOM_DELTA_LINE
  else if (event.deltaMode === 2) dy *= 120; // DOM_DELTA_PAGE
  if (!dy) return;

  // Trackpad pinch emits ctrlKey=true wheel events with small deltas.
  const sensitivity = event.ctrlKey ? 0.006 : 0.001;
  const clamped = Math.max(-120, Math.min(120, dy));
  const factor = Math.exp(-clamped * sensitivity);

  wheeling.value = true;
  clearWheelTimer();
  wheelTimer = setTimeout(() => {
    wheelTimer = null;
    wheeling.value = false;
  }, 120);

  zoomBy(factor, event.clientX, event.clientY);
}

function onStageDblClick(event) {
  if (event.target?.closest("button") || imgError.value) return;
  toggleFitActual();
}

function retryLoad() {
  imgError.value = false;
  imgLoaded.value = false;
  retryNonce.value += 1;
}

function onImgLoad() {
  imgLoaded.value = true;
  imgError.value = false;
  const el = imgRef.value;
  if (el?.naturalWidth) {
    naturalW.value = el.naturalWidth;
    naturalH.value = el.naturalHeight;
  }
  measureStage();
  if (fitMode.value) applyFit();
  else clampPan();
}

function onImgError() {
  imgLoaded.value = true;
  imgError.value = true;
}

function startLive() {
  if (!props.image?.is_live || !props.image?.live_video_url || props.trashed) return;
  const v = liveVideoRef.value;
  if (!v) return;
  livePlaying.value = true;
  try {
    v.currentTime = 0;
    const p = v.play();
    if (p && typeof p.catch === "function") {
      p.catch(() => {
        v.muted = true;
        v.play?.().catch(() => {
          livePlaying.value = false;
        });
      });
    }
  } catch {
    livePlaying.value = false;
  }
}

function stopLive() {
  livePlaying.value = false;
  const v = liveVideoRef.value;
  if (v) {
    try {
      v.pause();
      v.currentTime = 0;
    } catch {
      /* ignore */
    }
  }
}

function onStagePointerDown(event) {
  if (event.target?.closest("button")) return;
  // Touch interactions are handled by dedicated touch handlers (swipe & pinch)
  if (event.pointerType === "touch") {
    if (
      !canPan.value &&
      props.image?.is_live &&
      props.image?.live_video_url &&
      !props.trashed
    ) {
      clearLongPress();
      longPressTimer = setTimeout(() => {
        longPressTimer = null;
        startLive();
      }, 220);
    }
    return;
  }
  if (event.button !== 0) return;

  if (canPan.value) {
    event.preventDefault();
    dragging.value = true;
    dragPointerId = event.pointerId;
    dragStartX = event.clientX;
    dragStartY = event.clientY;
    dragBasePanX = panX.value;
    dragBasePanY = panY.value;
    stageRef.value?.setPointerCapture?.(event.pointerId);
    return;
  }

  if (props.image?.is_live && props.image?.live_video_url && !props.trashed) {
    clearLongPress();
    longPressTimer = setTimeout(() => {
      longPressTimer = null;
      startLive();
    }, 220);
  }
}

function onStagePointerMove(event) {
  if (!dragging.value || event.pointerId !== dragPointerId) return;
  panX.value = dragBasePanX + (event.clientX - dragStartX);
  panY.value = dragBasePanY + (event.clientY - dragStartY);
  clampPan();
}

function onStagePointerUp(event) {
  clearLongPress();
  if (dragging.value && (!event || event.pointerId === dragPointerId)) {
    dragging.value = false;
    if (dragPointerId !== null) {
      stageRef.value?.releasePointerCapture?.(dragPointerId);
      dragPointerId = null;
    }
  }
  if (livePlaying.value) {
    stopLive();
  }
}

function getTouchDistance(t1, t2) {
  return Math.hypot(t2.clientX - t1.clientX, t2.clientY - t1.clientY);
}

function onStageTouchStart(event) {
  if (event.target?.closest("button")) return;
  const touches = event.touches;
  if (touches.length === 2) {
    clearLongPress();
    touchMode = "pinch";
    pinchStartDist = getTouchDistance(touches[0], touches[1]) || 1;
    pinchStartScale = scale.value;
    pinchStartMidX = (touches[0].clientX + touches[1].clientX) / 2;
    pinchStartMidY = (touches[0].clientY + touches[1].clientY) / 2;
    touchStartPanX = panX.value;
    touchStartPanY = panY.value;
    return;
  }
  if (touches.length === 1) {
    const now = Date.now();
    if (now - lastTapTime < 280) {
      lastTapTime = 0;
      clearLongPress();
      toggleFitActual();
      return;
    }
    lastTapTime = now;
    touchStartX = touches[0].clientX;
    touchStartY = touches[0].clientY;
    touchStartPanX = panX.value;
    touchStartPanY = panY.value;
    touchMode = canPan.value ? "pan" : "swipe";
  }
}

function onStageTouchMove(event) {
  const touches = event.touches;
  if (touchMode === "pinch" && touches.length === 2) {
    event.preventDefault();
    const dist = getTouchDistance(touches[0], touches[1]);
    const next = clampScale(pinchStartScale * (dist / pinchStartDist));
    fitMode.value = false;
    scale.value = next;
    const midX = (touches[0].clientX + touches[1].clientX) / 2;
    const midY = (touches[0].clientY + touches[1].clientY) / 2;
    panX.value = touchStartPanX + (midX - pinchStartMidX);
    panY.value = touchStartPanY + (midY - pinchStartMidY);
    clampPan();
    return;
  }
  if (touchMode === "pan" && touches.length === 1) {
    event.preventDefault();
    clearLongPress();
    panX.value = touchStartPanX + (touches[0].clientX - touchStartX);
    panY.value = touchStartPanY + (touches[0].clientY - touchStartY);
    clampPan();
    return;
  }
  if (touchMode === "swipe" && touches.length === 1) {
    const dx = Math.abs(touches[0].clientX - touchStartX);
    const dy = Math.abs(touches[0].clientY - touchStartY);
    if (dx > 12 || dy > 12) {
      clearLongPress();
    }
  }
}

function onStageTouchEnd(event) {
  clearLongPress();
  if (touchMode === "swipe" && !livePlaying.value && event.changedTouches?.length === 1) {
    const dx = event.changedTouches[0].clientX - touchStartX;
    const dy = event.changedTouches[0].clientY - touchStartY;
    if (Math.abs(dx) > 56 && Math.abs(dx) > Math.abs(dy) * 1.4) {
      if (dx < 0 && props.hasNext) {
        emit("next");
      } else if (dx > 0 && props.hasPrev) {
        emit("prev");
      }
    }
  }
  if (event.touches.length === 0) {
    touchMode = "";
  }
}

function toggleLive() {
  clearLongPress();
  if (livePlaying.value) {
    stopLive();
  } else {
    startLive();
  }
}

function onKeydown(event) {
  if (!props.image) return;
  if (event.ctrlKey || event.metaKey || event.altKey) return;
  const tag = event.target?.tagName?.toLowerCase();
  if (tag === "input" || tag === "textarea" || tag === "select" || event.target?.isContentEditable) {
    return;
  }
  switch (event.key) {
    case "+":
    case "=":
      event.preventDefault();
      zoomIn();
      break;
    case "-":
    case "_":
      event.preventDefault();
      zoomOut();
      break;
    case "0":
      event.preventDefault();
      resetView();
      break;
    case "1":
      event.preventDefault();
      toggleFitActual();
      break;
    case "r":
      event.preventDefault();
      rotateCW();
      break;
    case "R":
      event.preventDefault();
      rotateCCW();
      break;
    case "i":
    case "I":
      event.preventDefault();
      togglePanel();
      break;
    case "f":
    case "F":
      event.preventDefault();
      toggleFullscreen();
      break;
  }
}

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  document.addEventListener("fullscreenchange", onFullscreenChange);
  nextTick(() => {
    measureStage();
    if (fitMode.value) applyFit();
    if (typeof ResizeObserver !== "undefined" && stageRef.value) {
      resizeObserver = new ResizeObserver(() => onStageResize());
      resizeObserver.observe(stageRef.value);
    }
  });
});

onUnmounted(() => {
  clearLongPress();
  clearWheelTimer();
  resizeObserver?.disconnect();
  resizeObserver = null;
  window.removeEventListener("keydown", onKeydown);
  document.removeEventListener("fullscreenchange", onFullscreenChange);
  if (typeof document !== "undefined" && document.fullscreenElement === modalRef.value) {
    document.exitFullscreen?.().catch(() => {});
  }
});

async function downloadOriginal() {
  if (!props.image || downloading.value) return;
  const filename = props.image.filename || `${props.image.id}.${props.image.extension || "img"}`;
  downloading.value = true;
  try {
    const res = await fetch(previewSrc.value, { credentials: "same-origin" });
    if (!res.ok) throw new Error("fetch_failed");
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch {
    const a = document.createElement("a");
    a.href = previewSrc.value;
    a.download = filename;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    document.body.appendChild(a);
    a.click();
    a.remove();
  } finally {
    downloading.value = false;
  }
}

async function copyImageBlob() {
  if (!props.image || copyingImage.value) return;
  if (
    typeof navigator === "undefined" ||
    !navigator.clipboard?.write ||
    typeof ClipboardItem === "undefined"
  ) {
    emit("notify", "当前浏览器或非 HTTPS 环境不支持直接复制图片，请复制直链", true);
    return;
  }
  copyingImage.value = true;
  try {
    const res = await fetch(previewSrc.value, { credentials: "same-origin" });
    if (!res.ok) throw new Error("fetch_failed");
    const rawBlob = await res.blob();
    let pngBlob = rawBlob;
    if (rawBlob.type !== "image/png") {
      const bitmap = await createImageBitmap(rawBlob);
      const canvas = document.createElement("canvas");
      canvas.width = bitmap.width;
      canvas.height = bitmap.height;
      const ctx = canvas.getContext("2d");
      if (!ctx) throw new Error("canvas_failed");
      ctx.drawImage(bitmap, 0, 0);
      bitmap.close?.();
      pngBlob = await new Promise((resolve) => canvas.toBlob(resolve, "image/png"));
      if (!pngBlob) throw new Error("to_blob_failed");
    }
    await navigator.clipboard.write([new ClipboardItem({ "image/png": pngBlob })]);
    emit("notify", "已复制图片到剪贴板");
  } catch {
    emit("notify", "复制图片失败（可能受跨域或浏览器权限限制）", true);
  } finally {
    copyingImage.value = false;
  }
}

async function copyFormat(format) {
  const text = buildCopyText(props.image, format, props.customTemplate);
  if (await tryCopy(text)) {
    const names = {
      url: "直链",
      markdown: "Markdown",
      html: "HTML",
      bbcode: "BBCode",
      custom: "自定义格式",
    };
    emit("notify", `已复制 ${names[format] || "链接"}`);
  } else {
    emit("notify", "复制失败，请手动选择复制", true);
  }
}

async function copyRaw(label, text) {
  if (await tryCopy(text)) {
    emit("notify", `已复制 ${label}`);
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

async function saveMetadata() {
  if (!props.image) return;
  saving.value = true;
  try {
    const updated = await api("images/update", {
      id: props.image.id,
      filename: form.filename.trim(),
      alt: form.alt.trim(),
      tags: form.tags
        .split(/[,，;；]/)
        .map((s) => s.trim())
        .filter(Boolean),
      album_id: form.album_id,
    });
    emit("updated", updated);
    emit("notify", "图片信息已保存");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div v-if="image" class="modal-backdrop" @click.self="$emit('close')">
    <section
      ref="modalRef"
      class="modal modal-xl image-preview-modal"
      :class="{ 'is-fullscreen': isFullscreen, 'panel-hidden': panelHidden }"
      role="dialog"
      aria-modal="true"
      aria-label="图片详情"
    >
      <div class="modal-head">
        <div class="modal-head-title">
          <h2>{{ image.filename }}</h2>
          <span class="muted modal-head-meta">
            {{ image.width }} × {{ image.height }} · {{ (image.extension || "").toUpperCase() }} · {{ formatBytes(image.size) }}
          </span>
        </div>
        <div class="modal-head-actions">
          <button
            type="button"
            class="btn-icon"
            :aria-label="panelHidden ? '展开信息栏' : '收起信息栏'"
            :title="panelHidden ? '展开信息栏 (I)' : '收起信息栏 (I)'"
            @click="togglePanel"
          >
            <PanelRightOpen v-if="panelHidden" :size="17" />
            <PanelRightClose v-else :size="17" />
          </button>
          <button
            type="button"
            class="btn-icon"
            :aria-label="isFullscreen ? '退出全屏' : '全屏预览'"
            :title="isFullscreen ? '退出全屏 (F)' : '全屏预览 (F)'"
            @click="toggleFullscreen"
          >
            <Minimize2 v-if="isFullscreen" :size="17" />
            <Maximize2 v-else :size="17" />
          </button>
          <button
            type="button"
            class="btn-icon"
            aria-label="关闭图片详情"
            @click="$emit('close')"
          >
            <X :size="18" />
          </button>
        </div>
      </div>

      <div class="detail-layout" :class="{ 'panel-hidden': panelHidden }">
        <div class="detail-viewer">
        <div
          ref="stageRef"
          class="detail-stage"
          :class="[
            `stage-bg-${stageBg === 'checker' ? 'dark' : stageBg}`,
            { 'is-zoomed': canPan, 'is-dragging': dragging },
          ]"
          @wheel.prevent="onStageWheel"
          @dblclick="onStageDblClick"
          @pointerdown="onStagePointerDown"
          @pointermove="onStagePointerMove"
          @pointerup="onStagePointerUp"
          @pointercancel="onStagePointerUp"
          @touchstart="onStageTouchStart"
          @touchmove="onStageTouchMove"
          @touchend="onStageTouchEnd"
          @contextmenu="image.is_live && !trashed && $event.preventDefault()"
        >
          <button
            v-if="image.is_live && image.live_video_url && !trashed"
            type="button"
            class="live-stage-pill"
            :class="{ playing: livePlaying }"
            aria-label="播放实况照片"
            title="点击、悬停或长按图片播放实况"
            @click.stop="toggleLive"
            @mouseenter="startLive"
            @mouseleave="stopLive"
          >
            <span class="live-dot" aria-hidden="true"></span>
            <span>{{ livePlaying ? "LIVE 播放中" : "LIVE" }}</span>
          </button>

          <div v-if="!imgLoaded && !imgError" class="stage-loading-pill" aria-live="polite">
            <LoaderCircle :size="14" class="spin" />
            <span>加载原图中…</span>
          </div>

          <button
            v-if="hasPrev"
            type="button"
            class="nav-arrow prev"
            aria-label="上一张"
            @click.stop="$emit('prev')"
          >
            <ChevronLeft :size="20" />
          </button>

          <div v-if="imgError" class="img-fallback">
            <ImageOff :size="32" />
            <span>图片预览加载失败</span>
            <button type="button" class="btn btn-secondary btn-sm" @click.stop="retryLoad">
              <RefreshCw :size="14" />重试加载
            </button>
          </div>

          <div
            v-else
            class="stage-media-wrap"
            :class="{ 'is-dragging': dragging || wheeling, checkerboard: stageBg === 'checker' }"
            :style="mediaTransformStyle"
          >
            <img
              v-if="placeholderThumbSrc && !imgLoaded"
              :src="placeholderThumbSrc"
              :alt="image.alt || image.filename"
              class="stage-thumb-placeholder"
              draggable="false"
            />
            <img
              ref="imgRef"
              :src="previewSrc"
              :alt="image.alt || image.filename"
              class="stage-main-img"
              :class="{ 'is-loading': !imgLoaded && Boolean(placeholderThumbSrc) }"
              draggable="false"
              @load="onImgLoad"
              @error="onImgError"
            />
            <video
              v-if="image.is_live && image.live_video_url && !trashed"
              ref="liveVideoRef"
              class="live-video-layer"
              :class="{ active: livePlaying }"
              :src="image.live_video_url"
              playsinline
              preload="metadata"
              @ended="livePlaying = false"
            ></video>
          </div>

          <button
            v-if="hasNext"
            type="button"
            class="nav-arrow next"
            aria-label="下一张"
            @click.stop="$emit('next')"
          >
            <ChevronRight :size="20" />
          </button>
        </div>

          <div class="lightbox-toolbar" role="toolbar" aria-label="预览工具栏" @click.stop>
            <button
              type="button"
              class="lb-btn"
              aria-label="缩小"
              title="缩小 (-)"
              :disabled="scale <= MIN_SCALE"
              @click="zoomOut"
            >
              <ZoomOut :size="15" />
            </button>
            <button
              type="button"
              class="lb-btn lb-zoom-readout"
              aria-label="切换适应窗口或原始像素"
              title="切换适应窗口 / 100% 原始像素 (1 或双击)"
              @click="toggleFitActual"
            >
              {{ zoomReadout }}
            </button>
            <button
              type="button"
              class="lb-btn"
              aria-label="放大"
              title="放大 (+)"
              :disabled="scale >= MAX_SCALE"
              @click="zoomIn"
            >
              <ZoomIn :size="15" />
            </button>
            <button
              type="button"
              class="lb-btn"
              aria-label="适应窗口或 1:1"
              title="切换适应窗口 / 100% 原始像素 (1 或双击)"
              @click="toggleFitActual"
            >
              <Scan :size="15" />
            </button>
            <span class="lb-sep" aria-hidden="true"></span>
            <button
              type="button"
              class="lb-btn"
              aria-label="逆时针旋转 90 度"
              title="逆时针旋转 90° (Shift+R)"
              @click="rotateCCW"
            >
              <RotateCcw :size="15" />
            </button>
            <button
              type="button"
              class="lb-btn"
              aria-label="顺时针旋转 90 度"
              title="顺时针旋转 90° (R)"
              @click="rotateCW"
            >
              <RotateCw :size="15" />
            </button>
            <span class="lb-sep" aria-hidden="true"></span>
            <button
              type="button"
              class="lb-btn"
              :aria-label="`切换背景：当前${stageBgLabel}`"
              :title="`切换背景（当前：${stageBgLabel}）`"
              @click="cycleStageBg"
            >
              <Sun v-if="stageBg === 'light'" :size="15" />
              <Moon v-else-if="stageBg === 'dark'" :size="15" />
              <Grid2x2 v-else :size="15" />
            </button>
          </div>
        </div>

        <div v-show="!panelHidden" class="detail-panel">
          <template v-if="!trashed">
            <div class="field">
              <span class="field-label">图片直链</span>
              <div class="copy-input-group">
                <input
                  class="input"
                  readonly
                  :value="image.url"
                  @focus="$event.target.select()"
                />
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="copyFormat('url')"
                >
                  <Copy :size="14" />复制
                </button>
              </div>
            </div>
            <div class="copy-btn-row">
              <button type="button" class="btn btn-secondary btn-sm" @click="copyFormat('markdown')">
                Markdown
              </button>
              <button type="button" class="btn btn-secondary btn-sm" @click="copyFormat('html')">
                HTML
              </button>
              <button type="button" class="btn btn-secondary btn-sm" @click="copyFormat('bbcode')">
                BBCode
              </button>
              <button type="button" class="btn btn-secondary btn-sm" @click="copyFormat('custom')">
                自定义模板
              </button>
              <button
                v-if="image.is_live && image.live_video_url"
                type="button"
                class="btn btn-secondary btn-sm"
                @click="copyRaw('实况视频直链', image.live_video_url)"
              >
                实况视频
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="copyingImage"
                @click="copyImageBlob"
              >
                <LoaderCircle v-if="copyingImage" :size="14" class="spin" />
                <ClipboardCopy v-else :size="14" />
                复制图片
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="downloading"
                @click="downloadOriginal"
              >
                <LoaderCircle v-if="downloading" :size="14" class="spin" />
                <Download v-else :size="14" />
                下载原图
              </button>
              <a
                class="btn btn-ghost btn-sm"
                :href="image.url"
                target="_blank"
                rel="noopener noreferrer"
              >
                <ExternalLink :size="14" />打开原图
              </a>
            </div>
          </template>
          <div v-else class="notice-banner">
            <span>该图片当前位于回收站中，对外直链已暂停访问。</span>
          </div>

          <form style="display: flex; flex-direction: column; gap: 10px" @submit.prevent="saveMetadata">
            <label class="field">
              <span class="field-label">文件名</span>
              <input v-model="form.filename" class="input" required maxlength="255" />
            </label>
            <label class="field">
              <span class="field-label">Alt 描述文本</span>
              <input
                v-model="form.alt"
                class="input"
                placeholder="用于 Markdown / HTML 的 alt 属性（可选）"
                maxlength="255"
              />
            </label>
            <div class="form-grid-2">
              <label class="field">
                <span class="field-label">所属相册</span>
                <select v-model="form.album_id" class="input">
                  <option value="">未分类</option>
                  <option v-for="a in albums" :key="a.id" :value="a.id">
                    {{ a.name }}
                  </option>
                </select>
              </label>
              <label class="field">
                <span class="field-label">标签（逗号分隔）</span>
                <input
                  v-model="form.tags"
                  class="input"
                  placeholder="例如：壁纸, 封面"
                />
              </label>
            </div>
            <div>
              <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">
                <LoaderCircle v-if="saving" :size="14" class="spin" />
                <Save v-else :size="14" />
                保存信息
              </button>
            </div>
          </form>

          <dl class="kv-list" style="padding-top: 10px; border-top: 1px solid var(--border)">
            <div>
              <dt>尺寸 / 大小</dt>
              <dd>{{ image.width }} × {{ image.height }} · {{ formatBytes(image.size) }}</dd>
            </div>
            <div>
              <dt>格式 / 存储</dt>
              <dd>{{ (image.extension || "").toUpperCase() }} · {{ image.storage_name }}</dd>
            </div>
            <div>
              <dt>上传时间</dt>
              <dd>{{ formatDate(image.created_at) }}</dd>
            </div>
            <div v-if="trashed && image.deleted_at">
              <dt>删除时间</dt>
              <dd>{{ formatDate(image.deleted_at) }}</dd>
            </div>
            <div>
              <dt>UUID</dt>
              <dd class="mono">
                <span class="text-truncate" style="max-width: 170px">{{ image.id }}</span>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 24px; height: 24px"
                  aria-label="复制 UUID"
                  @click="copyRaw('UUID', image.id)"
                >
                  <Copy :size="13" />
                </button>
              </dd>
            </div>
            <div v-if="image.sha256">
              <dt>SHA-256</dt>
              <dd class="mono">
                <span class="text-truncate" style="max-width: 150px">{{ image.sha256 }}</span>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 24px; height: 24px"
                  aria-label="复制 SHA-256"
                  @click="copyRaw('SHA-256', image.sha256)"
                >
                  <Copy :size="13" />
                </button>
              </dd>
            </div>
          </dl>

          <div
            style="margin-top: auto; padding-top: 10px; border-top: 1px solid var(--border); display: flex; gap: 8px; justify-content: flex-end"
          >
            <template v-if="trashed">
              <button type="button" class="btn btn-secondary btn-sm" @click="$emit('restore', image)">
                <RotateCcw :size="14" />恢复图片
              </button>
              <button type="button" class="btn btn-danger-outline btn-sm" @click="$emit('purge', image)">
                <Trash2 :size="14" />彻底删除
              </button>
            </template>
            <button
              v-else
              type="button"
              class="btn btn-danger-outline btn-sm"
              @click="$emit('delete', image)"
            >
              <Trash2 :size="14" />移入回收站
            </button>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>
