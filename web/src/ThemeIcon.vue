<script setup>
import { computed } from "vue";

const props = defineProps({
  name: { type: String, required: true },
  theme: { type: String, default: "magazine" },
  size: { type: Number, default: 20 },
});

const SETS = {
  magazine: "line",
  soft: "filled",
  dark: "bright",
  dense: "dense",
  photo: "bright",
};

const family = computed(() => SETS[props.theme] || "line");

const STROKE = {
  line: {
    width: 1.15,
    cap: "round",
    join: "round",
  },
  bright: {
    width: 1.85,
    cap: "round",
    join: "round",
  },
  dense: {
    width: 1.7,
    cap: "square",
    join: "miter",
  },
};

const LINE = {
  logo: [
    { t: "circle", cx: 12, cy: 4.2, r: 1.35 },
    { t: "path", d: "M12 5.6v14.2" },
    { t: "path", d: "M8.1 8.6h7.8" },
    { t: "path", d: "M7.2 16.6c1.25 1.7 2.85 2.55 4.8 2.55s3.55-.85 4.8-2.55" },
    { t: "path", d: "M5.6 16.6h3.1M15.3 16.6h3.1" },
  ],
  gallery: [
    { t: "rect", x: 3.4, y: 5.2, w: 17.2, h: 13.6, rx: 1.1 },
    { t: "circle", cx: 8.5, cy: 9.3, r: 1.25 },
    { t: "path", d: "M3.7 16.4 8.7 11.7 12.3 14.7 15.5 11.3 20.3 16.4" },
  ],
  storage: [
    { t: "rect", x: 4, y: 4.1, w: 16, h: 4.1, rx: 0.7 },
    { t: "rect", x: 4, y: 9.95, w: 16, h: 4.1, rx: 0.7 },
    { t: "rect", x: 4, y: 15.8, w: 16, h: 4.1, rx: 0.7 },
    { t: "path", d: "M7 6.15h.01M7 12h.01M7 17.85h.01" },
  ],
  token: [
    { t: "circle", cx: 8.1, cy: 12, r: 3.35 },
    { t: "path", d: "M11.4 12h8.3" },
    { t: "path", d: "M16.7 12v3.1" },
    { t: "path", d: "M19.3 12v2.1" },
  ],
  guide: [
    { t: "path", d: "M12 6.4c-1.7-1.25-3.75-1.9-6.6-1.9v13.1c2.85 0 4.9.65 6.6 1.9" },
    { t: "path", d: "M12 6.4c1.7-1.25 3.75-1.9 6.6-1.9v13.1c-2.85 0-4.9.65-6.6 1.9" },
    { t: "path", d: "M12 6.4v13.1" },
  ],
  password: [
    { t: "rect", x: 6.1, y: 10.8, w: 11.8, h: 8.6, rx: 1.3 },
    { t: "path", d: "M8.5 10.8V8.55a3.5 3.5 0 0 1 7 0V10.8" },
    { t: "circle", cx: 12, cy: 15.1, r: 0.85 },
  ],
  upload: [
    { t: "path", d: "M12 16.6V6.3" },
    { t: "path", d: "M8.1 10.1 12 6.2 15.9 10.1" },
    { t: "path", d: "M5.4 19h13.2" },
  ],
  search: [
    { t: "circle", cx: 10.8, cy: 10.8, r: 5.35 },
    { t: "path", d: "M14.9 14.9 19.7 19.7" },
  ],
  style: [
    { t: "rect", x: 4.1, y: 4.1, w: 6.5, h: 6.5, rx: 0.6 },
    { t: "rect", x: 13.4, y: 4.1, w: 6.5, h: 6.5, rx: 0.6 },
    { t: "rect", x: 4.1, y: 13.4, w: 6.5, h: 6.5, rx: 0.6 },
    { t: "rect", x: 13.4, y: 13.4, w: 6.5, h: 6.5, rx: 0.6, fill: true },
  ],
};

const BRIGHT = {
  logo: [
    { t: "circle", cx: 12, cy: 4, r: 1.45 },
    { t: "path", d: "M12 5.5v14.4" },
    { t: "path", d: "M8 8.4h8" },
    { t: "path", d: "M6.8 16.8c1.4 1.85 3.1 2.75 5.2 2.75s3.8-.9 5.2-2.75" },
    { t: "path", d: "M5.2 16.8h3.2M15.6 16.8h3.2" },
  ],
  gallery: [
    { t: "rect", x: 3.2, y: 5, w: 17.6, h: 14, rx: 1.4 },
    { t: "circle", cx: 8.6, cy: 9.2, r: 1.4 },
    { t: "path", d: "M3.5 16.6 8.8 11.6 12.4 14.8 15.7 11.2 20.5 16.6" },
  ],
  storage: [
    { t: "rect", x: 3.8, y: 3.9, w: 16.4, h: 4.3, rx: 0.9 },
    { t: "rect", x: 3.8, y: 9.85, w: 16.4, h: 4.3, rx: 0.9 },
    { t: "rect", x: 3.8, y: 15.8, w: 16.4, h: 4.3, rx: 0.9 },
    { t: "path", d: "M7.1 6.05h.01M7.1 12h.01M7.1 17.95h.01" },
  ],
  token: [
    { t: "circle", cx: 8, cy: 12, r: 3.5 },
    { t: "path", d: "M11.5 12h8.5" },
    { t: "path", d: "M16.8 12v3.3" },
    { t: "path", d: "M19.5 12v2.2" },
  ],
  guide: [
    { t: "path", d: "M12 6.2c-1.8-1.35-3.95-2-6.9-2v13.4c2.95 0 5.1.65 6.9 2" },
    { t: "path", d: "M12 6.2c1.8-1.35 3.95-2 6.9-2v13.4c-2.95 0-5.1.65-6.9 2" },
    { t: "path", d: "M12 6.2v13.4" },
  ],
  password: [
    { t: "rect", x: 5.8, y: 10.6, w: 12.4, h: 9, rx: 1.5 },
    { t: "path", d: "M8.3 10.6V8.35a3.7 3.7 0 0 1 7.4 0V10.6" },
    { t: "circle", cx: 12, cy: 15.15, r: 0.95 },
  ],
  upload: [
    { t: "path", d: "M12 16.8V5.9" },
    { t: "path", d: "M7.8 10 12 5.8 16.2 10" },
    { t: "path", d: "M5.1 19.2h13.8" },
  ],
  search: [
    { t: "circle", cx: 10.7, cy: 10.7, r: 5.55 },
    { t: "path", d: "M14.95 14.95 19.9 19.9" },
  ],
  style: [
    { t: "rect", x: 3.9, y: 3.9, w: 6.8, h: 6.8, rx: 0.8 },
    { t: "rect", x: 13.3, y: 3.9, w: 6.8, h: 6.8, rx: 0.8 },
    { t: "rect", x: 3.9, y: 13.3, w: 6.8, h: 6.8, rx: 0.8 },
    { t: "rect", x: 13.3, y: 13.3, w: 6.8, h: 6.8, rx: 0.8, fill: true },
  ],
};

const DENSE = {
  logo: [
    { t: "circle", cx: 12, cy: 4.4, r: 1.2 },
    { t: "path", d: "M12 5.7v13.8" },
    { t: "path", d: "M8.4 8.7h7.2" },
    { t: "path", d: "M7.5 16.4c1.15 1.5 2.6 2.25 4.5 2.25s3.35-.75 4.5-2.25" },
    { t: "path", d: "M6 16.4h2.8M15.2 16.4h2.8" },
  ],
  gallery: [
    { t: "rect", x: 3.8, y: 5.6, w: 16.4, h: 12.8, rx: 0.6 },
    { t: "circle", cx: 8.4, cy: 9.4, r: 1.1 },
    { t: "path", d: "M4.1 16.1 8.6 12 12.1 14.6 15.2 11.6 19.9 16.1" },
  ],
  storage: [
    { t: "rect", x: 4.4, y: 4.5, w: 15.2, h: 3.7, rx: 0.4 },
    { t: "rect", x: 4.4, y: 10.15, w: 15.2, h: 3.7, rx: 0.4 },
    { t: "rect", x: 4.4, y: 15.8, w: 15.2, h: 3.7, rx: 0.4 },
    { t: "path", d: "M7.1 6.35h.01M7.1 12h.01M7.1 17.65h.01" },
  ],
  token: [
    { t: "circle", cx: 8.3, cy: 12, r: 3.05 },
    { t: "path", d: "M11.3 12h7.9" },
    { t: "path", d: "M16.5 12v2.8" },
    { t: "path", d: "M18.9 12v1.9" },
  ],
  guide: [
    { t: "path", d: "M12 6.7c-1.5-1.1-3.4-1.65-6.1-1.65v12.3c2.7 0 4.6.55 6.1 1.65" },
    { t: "path", d: "M12 6.7c1.5-1.1 3.4-1.65 6.1-1.65v12.3c-2.7 0-4.6.55-6.1 1.65" },
    { t: "path", d: "M12 6.7v12.3" },
  ],
  password: [
    { t: "rect", x: 6.4, y: 11, w: 11.2, h: 8, rx: 0.8 },
    { t: "path", d: "M8.7 11V8.8a3.3 3.3 0 0 1 6.6 0V11" },
    { t: "circle", cx: 12, cy: 15, r: 0.75 },
  ],
  upload: [
    { t: "path", d: "M12 16.2V6.8" },
    { t: "path", d: "M8.4 10.3 12 6.7 15.6 10.3" },
    { t: "path", d: "M5.8 18.6h12.4" },
  ],
  search: [
    { t: "circle", cx: 10.9, cy: 10.9, r: 5 },
    { t: "path", d: "M14.7 14.7 19.2 19.2" },
  ],
  style: [
    { t: "rect", x: 4.5, y: 4.5, w: 6, h: 6, rx: 0.35 },
    { t: "rect", x: 13.5, y: 4.5, w: 6, h: 6, rx: 0.35 },
    { t: "rect", x: 4.5, y: 13.5, w: 6, h: 6, rx: 0.35 },
    { t: "rect", x: 13.5, y: 13.5, w: 6, h: 6, rx: 0.35, fill: true },
  ],
};

const FILLED = {
  logo: [
    {
      t: "path",
      fill: true,
      d: "M12 2.8a2.05 2.05 0 1 1 0 4.1 2.05 2.05 0 0 1 0-4.1Zm-1.15 4.55h2.3v7.55c1.2-.28 2.2-.95 2.9-1.95l1.7 1.35A7.15 7.15 0 0 1 12 19.7a7.15 7.15 0 0 1-5.75-5.4l1.7-1.35c.7 1 1.7 1.67 2.9 1.95V7.35ZM8.15 8.35h7.7v2.05h-7.7V8.35Z",
    },
  ],
  gallery: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M5.2 4.6h13.6A2.6 2.6 0 0 1 21.4 7.2v9.6a2.6 2.6 0 0 1-2.6 2.6H5.2A2.6 2.6 0 0 1 2.6 16.8V7.2A2.6 2.6 0 0 1 5.2 4.6Zm3.3 3.1a1.55 1.55 0 1 0 0 3.1 1.55 1.55 0 0 0 0-3.1Zm10.7 8.7-3.7-4.1-2.5 2.7-2.3-2.2-4.5 3.6h12.999Z",
    },
  ],
  storage: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M5.1 3.8h13.8A1.7 1.7 0 0 1 20.6 5.5v2.7A1.7 1.7 0 0 1 18.9 9.9H5.1A1.7 1.7 0 0 1 3.4 8.2V5.5A1.7 1.7 0 0 1 5.1 3.8Zm1.5 2.2a.85.85 0 1 0 0 1.7.85.85 0 0 0 0-1.7ZM5.1 10.55h13.8a1.7 1.7 0 0 1 1.7 1.7v2.7a1.7 1.7 0 0 1-1.7 1.7H5.1a1.7 1.7 0 0 1-1.7-1.7v-2.7a1.7 1.7 0 0 1 1.7-1.7Zm1.5 2.2a.85.85 0 1 0 0 1.7.85.85 0 0 0 0-1.7ZM5.1 17.3h13.8a1.7 1.7 0 0 1 1.7 1.7v.1A1.7 1.7 0 0 1 18.9 20.8H5.1A1.7 1.7 0 0 1 3.4 19.1V19a1.7 1.7 0 0 1 1.7-1.7Zm1.5 1.15a.85.85 0 1 0 0 1.7.85.85 0 0 0 0-1.7Z",
    },
  ],
  token: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M7.15 5.35a5.15 5.15 0 0 0 0 10.3c2.2 0 4.08-1.38 4.82-3.35H16.4v2.55h2.35V12.3H21V8.7h-9.03A5.14 5.14 0 0 0 7.15 5.35Zm0 3.05a2.1 2.1 0 1 1 0 4.2 2.1 2.1 0 0 1 0-4.2Z",
    },
  ],
  guide: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M11.2 5.3C9.55 4.2 7.55 3.7 4.7 3.7A1.4 1.4 0 0 0 3.3 5.1v12.3c0 .77.63 1.4 1.4 1.4 2.55 0 4.4.5 5.9 1.55.4.28.95.28 1.35 0 1.5-1.05 3.35-1.55 5.9-1.55.77 0 1.4-.63 1.4-1.4V5.1a1.4 1.4 0 0 0-1.4-1.4c-2.85 0-4.85.5-6.5 1.6Zm.8 1.85c1.25-.7 2.8-1.1 4.85-1.2v10.55c-1.85.15-3.35.6-4.85 1.5V7.15Zm-1.6 0V18c-1.5-.9-3-1.35-4.85-1.5V5.95c2.05.1 3.6.5 4.85 1.2Z",
    },
  ],
  password: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M12 3.4A4.55 4.55 0 0 0 7.45 7.95V9.7H6.3A2.3 2.3 0 0 0 4 12v6.3A2.3 2.3 0 0 0 6.3 20.6h11.4A2.3 2.3 0 0 0 20 18.3V12a2.3 2.3 0 0 0-2.3-2.3h-1.15V7.95A4.55 4.55 0 0 0 12 3.4Zm0 2.15a2.4 2.4 0 0 1 2.4 2.4V9.7H9.6V7.95A2.4 2.4 0 0 1 12 5.55Zm0 8.15a1.45 1.45 0 0 1 .7 2.72V17.6a.7.7 0 0 1-1.4 0v-1.18A1.45 1.45 0 0 1 12 13.7Z",
    },
  ],
  upload: [
    {
      t: "path",
      fill: true,
      d: "M12 3.5a1.2 1.2 0 0 1 .85.35l4.3 4.3a1.2 1.2 0 1 1-1.7 1.7L13.2 7.6v7.15a1.2 1.2 0 0 1-2.4 0V7.6L8.55 9.85a1.2 1.2 0 1 1-1.7-1.7l4.3-4.3A1.2 1.2 0 0 1 12 3.5ZM5.2 17.3h13.6a1.2 1.2 0 0 1 0 2.4H5.2a1.2 1.2 0 1 1 0-2.4Z",
    },
  ],
  search: [
    {
      t: "path",
      fill: true,
      hole: true,
      d: "M10.7 3.7a7 7 0 0 1 5.5 11.32l3.64 3.64a1.25 1.25 0 0 1-1.77 1.77l-3.64-3.64A7 7 0 1 1 10.7 3.7Zm0 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9Z",
    },
  ],
  style: [
    { t: "rect", x: 3.6, y: 3.6, w: 7.2, h: 7.2, rx: 2.1, fill: true, opacity: 0.42 },
    { t: "rect", x: 13.2, y: 3.6, w: 7.2, h: 7.2, rx: 2.1, fill: true, opacity: 0.42 },
    { t: "rect", x: 3.6, y: 13.2, w: 7.2, h: 7.2, rx: 2.1, fill: true, opacity: 0.42 },
    { t: "rect", x: 13.2, y: 13.2, w: 7.2, h: 7.2, rx: 2.1, fill: true },
  ],
};

const SHAPES = {
  line: LINE,
  bright: BRIGHT,
  dense: DENSE,
  filled: FILLED,
};

const shapes = computed(() => SHAPES[family.value][props.name] || []);
const stroke = computed(() => STROKE[family.value] || null);
const filled = computed(() => family.value === "filled");
</script>

<template>
  <svg
    class="theme-icon"
    :class="'theme-icon-' + family"
    :data-icon="name"
    :data-icon-set="family"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    aria-hidden="true"
    focusable="false"
    :fill="filled ? 'currentColor' : 'none'"
    :stroke="filled ? 'none' : 'currentColor'"
    :stroke-width="stroke ? stroke.width : undefined"
    :stroke-linecap="stroke ? stroke.cap : undefined"
    :stroke-linejoin="stroke ? stroke.join : undefined"
  >
    <template v-for="(shape, index) in shapes" :key="index">
      <path
        v-if="shape.t === 'path'"
        :d="shape.d"
        :fill="shape.fill ? 'currentColor' : 'none'"
        :fill-opacity="shape.opacity"
        :fill-rule="shape.rule || (filled && shape.hole ? 'evenodd' : undefined)"
        :stroke="shape.fill && !filled ? 'none' : undefined"
      />
      <circle
        v-else-if="shape.t === 'circle'"
        :cx="shape.cx"
        :cy="shape.cy"
        :r="shape.r"
        :fill="shape.fill ? 'currentColor' : 'none'"
      />
      <rect
        v-else-if="shape.t === 'rect'"
        :x="shape.x"
        :y="shape.y"
        :width="shape.w"
        :height="shape.h"
        :rx="shape.rx"
        :fill="shape.fill ? 'currentColor' : 'none'"
        :fill-opacity="shape.opacity"
        :stroke="shape.fill && !filled ? 'none' : undefined"
      />
    </template>
  </svg>
</template>
