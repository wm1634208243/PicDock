<script setup>
import { computed } from "vue";

const props = defineProps({
  name: { type: String, required: true },
  theme: { type: String, default: "magazine" },
  size: { type: Number, default: 20 },
});

const MARKS = {
  logo: "photo",
  gallery: "photo",
  storage: "storage",
  token: "token",
  guide: "guide",
  password: "password",
  upload: "upload",
  search: "search",
  style: "style",
};

const mark = computed(() => MARKS[props.name] || "photo");
</script>

<template>
  <svg
    class="theme-icon theme-icon-stack"
    :data-icon="name"
    data-icon-set="stack"
    :data-theme-icon="theme"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    aria-hidden="true"
    focusable="false"
    fill="none"
  >
    <rect
      class="stack-back"
      x="3.55"
      y="5.85"
      width="12.5"
      height="12.5"
      rx="2.35"
      transform="rotate(-16 9.8 12.1)"
    />
    <rect
      class="stack-front"
      x="8.15"
      y="6.45"
      width="12.55"
      height="12.55"
      rx="2.5"
    />
    <g v-if="mark === 'photo'" class="stack-mark">
      <circle cx="11.55" cy="10.15" r="1.15" />
      <path d="M10.05 16.55 12.55 13.7 14.35 15.35 16.15 13.35 18.85 16.55" />
    </g>
    <g v-else-if="mark === 'storage'" class="stack-mark">
      <path d="M10.7 10.35h7.45" />
      <path d="M10.7 12.75h7.45" />
      <path d="M10.7 15.15h7.45" />
    </g>
    <g v-else-if="mark === 'token'" class="stack-mark">
      <circle cx="12.05" cy="12.75" r="1.7" />
      <path d="M13.7 12.75h5.15" />
      <path d="M17.15 12.75v2.05" />
    </g>
    <g v-else-if="mark === 'guide'" class="stack-mark">
      <path d="M14.42 10.45c-1.05-.62-2.2-.9-3.7-.88v5.35c1.5-.02 2.65.28 3.7.92" />
      <path d="M14.42 10.45c1.05-.62 2.2-.9 3.7-.88v5.35c-1.5-.02-2.65.28-3.7.92" />
      <path d="M14.42 10.45v5.4" />
    </g>
    <g v-else-if="mark === 'password'" class="stack-mark">
      <rect x="11.35" y="12.15" width="6.15" height="4.55" rx="0.85" />
      <path d="M12.55 12.15v-1.15a1.9 1.9 0 0 1 3.8 0v1.15" />
      <circle class="solid" cx="14.42" cy="14.4" r="0.55" />
    </g>
    <g v-else-if="mark === 'upload'" class="stack-mark">
      <path d="M14.42 16.35V9.55" />
      <path d="M11.85 12.05 14.42 9.45 17 12.05" />
    </g>
    <g v-else-if="mark === 'search'" class="stack-mark">
      <circle cx="13.55" cy="12.15" r="2.45" />
      <path d="M15.4 14.05 17.55 16.25" />
    </g>
    <g v-else-if="mark === 'style'" class="stack-mark">
      <rect x="10.55" y="9.45" width="3.15" height="3.15" rx="0.55" />
      <rect x="14.85" y="9.45" width="3.15" height="3.15" rx="0.55" />
      <rect x="10.55" y="13.75" width="3.15" height="3.15" rx="0.55" />
      <rect class="solid" x="14.85" y="13.75" width="3.15" height="3.15" rx="0.55" />
    </g>
  </svg>
</template>
