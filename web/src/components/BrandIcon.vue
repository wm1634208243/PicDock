<script setup>
defineProps({
  size: { type: Number, default: 26 },
});
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    aria-hidden="true"
    focusable="false"
    style="flex-shrink: 0"
  >
    <rect
      x="3.55"
      y="5.85"
      width="12.5"
      height="12.5"
      rx="2.35"
      transform="rotate(-16 9.8 12.1)"
      fill="#c26f58"
    />
    <rect
      x="8.15"
      y="6.45"
      width="12.55"
      height="12.55"
      rx="2.5"
      fill="#fff8f2"
      stroke="#2c2622"
      stroke-width="1.35"
      stroke-linejoin="round"
    />
    <circle cx="11.55" cy="10.15" r="1.15" stroke="#2c2622" stroke-width="1.25" />
    <path
      d="M10.05 16.55 12.55 13.7 14.35 15.35 16.15 13.35 18.85 16.55"
      stroke="#2c2622"
      stroke-width="1.25"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
</template>
