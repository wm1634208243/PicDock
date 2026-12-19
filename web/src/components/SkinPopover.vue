<script setup>
import { computed, onMounted, onUnmounted, ref } from "vue";
import {
  Check,
  LayoutGrid,
  List,
  Palette,
  Plus,
  Settings,
  X,
} from "@lucide/vue";
import {
  customSkins,
  prefs,
  setPref,
  skinSwatches,
  THEME_OPTIONS,
} from "../lib/prefs.js";

const props = defineProps({
  open: { type: Boolean, default: false },
});
const emit = defineEmits(["update:open", "open-settings", "open-studio"]);

const root = ref(null);

const activeLabel = computed(() => {
  const builtin = THEME_OPTIONS.find((opt) => opt.id === prefs.theme);
  if (builtin) return builtin.label;
  const custom = customSkins.value.find((s) => s.id === prefs.theme);
  return custom?.name || "皮肤";
});

function toggle() {
  emit("update:open", !props.open);
}

function close() {
  emit("update:open", false);
}

function onPointerDown(event) {
  if (!props.open) return;
  if (root.value && !root.value.contains(event.target)) {
    close();
  }
}

function goSettings() {
  close();
  emit("open-settings");
}

function openStudio(tab = "studio") {
  close();
  emit("open-studio", null, tab);
}

onMounted(() => {
  document.addEventListener("pointerdown", onPointerDown);
});

onUnmounted(() => {
  document.removeEventListener("pointerdown", onPointerDown);
});
</script>

<template>
  <div ref="root" class="skin-popover-anchor">
    <button
      type="button"
      class="skin-trigger"
      :class="{ active: open }"
      aria-haspopup="dialog"
      :aria-expanded="open"
      aria-label="皮肤与外观设置"
      @click="toggle"
    >
      <Palette :size="15" />
      <span class="skin-trigger-label">{{ activeLabel }}</span>
    </button>

    <section
      v-if="open"
      class="skin-popover"
      role="dialog"
      aria-label="皮肤与外观"
    >
      <div class="skin-popover-head">
        <strong>皮肤与外观</strong>
        <button
          type="button"
          class="btn-icon"
          style="width: 26px; height: 26px"
          aria-label="关闭皮肤面板"
          @click="close"
        >
          <X :size="15" />
        </button>
      </div>

      <div class="skin-popover-section" style="max-height: 300px; overflow-y: auto">
        <span class="skin-popover-label">内置皮肤</span>
        <div class="skin-popover-grid" role="radiogroup" aria-label="快捷皮肤选择">
          <button
            v-for="opt in THEME_OPTIONS"
            :key="opt.id"
            type="button"
            role="radio"
            class="skin-mini-card"
            :aria-checked="prefs.theme === opt.id"
            :class="{ active: prefs.theme === opt.id }"
            @click="setPref('theme', opt.id)"
          >
            <div class="skin-mini-swatches" aria-hidden="true">
              <span
                v-for="(color, idx) in opt.swatches"
                :key="idx"
                :style="{ background: color }"
              ></span>
            </div>
            <div class="skin-mini-title">
              <span>{{ opt.label }}</span>
              <Check v-if="prefs.theme === opt.id" :size="12" />
            </div>
          </button>
        </div>

        <template v-if="customSkins.length">
          <span class="skin-popover-label" style="margin-top: 4px">自定义皮肤</span>
          <div class="skin-popover-grid" role="radiogroup" aria-label="自定义皮肤选择">
            <button
              v-for="skin in customSkins"
              :key="skin.id"
              type="button"
              role="radio"
              class="skin-mini-card"
              :aria-checked="prefs.theme === skin.id"
              :class="{ active: prefs.theme === skin.id }"
              @click="setPref('theme', skin.id)"
            >
              <div class="skin-mini-swatches" aria-hidden="true">
                <span
                  v-for="(color, idx) in skinSwatches(skin)"
                  :key="idx"
                  :style="{ background: color }"
                ></span>
              </div>
              <div class="skin-mini-title">
                <span class="text-truncate">{{ skin.name }}</span>
                <Check v-if="prefs.theme === skin.id" :size="12" />
              </div>
            </button>
          </div>
        </template>
      </div>

      <div class="skin-popover-section">
        <div class="skin-popover-row">
          <span class="skin-popover-label">导航布局</span>
          <div class="segmented" role="group" aria-label="快捷导航布局">
            <button
              type="button"
              :class="{ active: prefs.layout === 'sidebar' }"
              @click="setPref('layout', 'sidebar')"
            >
              侧栏
            </button>
            <button
              type="button"
              :class="{ active: prefs.layout === 'topbar' }"
              @click="setPref('layout', 'topbar')"
            >
              顶栏
            </button>
          </div>
        </div>

        <div class="skin-popover-row">
          <span class="skin-popover-label">图库视图</span>
          <div class="segmented" role="group" aria-label="快捷视图切换">
            <button
              type="button"
              :class="{ active: prefs.viewMode === 'grid' }"
              @click="setPref('viewMode', 'grid')"
            >
              <LayoutGrid :size="13" />网格
            </button>
            <button
              type="button"
              :class="{ active: prefs.viewMode === 'table' }"
              @click="setPref('viewMode', 'table')"
            >
              <List :size="13" />列表
            </button>
          </div>
        </div>

        <template v-if="prefs.viewMode === 'grid'">
          <div class="skin-popover-row">
            <span class="skin-popover-label">缩略图大小</span>
            <div class="skin-popover-slider">
              <input
                type="range"
                min="140"
                max="380"
                step="20"
                :value="prefs.gridSize"
                aria-label="快捷缩略图大小"
                @input="setPref('gridSize', Number($event.target.value))"
              />
              <span class="muted mono" style="font-size: 11.5px; min-width: 40px; text-align: right">
                {{ prefs.gridSize }}px
              </span>
            </div>
          </div>

          <div class="skin-popover-row">
            <span class="skin-popover-label">填充方式</span>
            <div class="segmented" role="group" aria-label="快捷填充方式">
              <button
                type="button"
                :class="{ active: prefs.gridFit === 'cover' }"
                @click="setPref('gridFit', 'cover')"
              >
                裁剪
              </button>
              <button
                type="button"
                :class="{ active: prefs.gridFit === 'contain' }"
                @click="setPref('gridFit', 'contain')"
              >
                完整
              </button>
            </div>
          </div>
        </template>
      </div>

      <div class="skin-popover-foot">
        <button type="button" class="btn-link" @click="openStudio('studio')">
          <Plus :size="13" />自定义 / 导入皮肤
        </button>
        <button type="button" class="btn-link" @click="goSettings">
          <Settings :size="13" />更多设置
        </button>
      </div>
    </section>
  </div>
</template>
