<script setup>
import { CheckCircle2, AlertCircle, X } from "@lucide/vue";

defineProps({
  items: { type: Array, required: true },
});
defineEmits(["dismiss"]);
</script>

<template>
  <div v-if="items.length" class="toast-stack" aria-live="polite">
    <div
      v-for="item in items"
      :key="item.id"
      role="status"
      class="toast-item"
      :class="{ error: item.error }"
    >
      <AlertCircle v-if="item.error" :size="16" />
      <CheckCircle2 v-else :size="16" />
      <span>{{ item.message }}</span>
      <button
        type="button"
        class="btn-icon"
        aria-label="关闭提示"
        @click="$emit('dismiss', item.id)"
      >
        <X :size="14" />
      </button>
    </div>
  </div>
</template>
