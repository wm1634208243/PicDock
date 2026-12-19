<script setup>
import { LoaderCircle } from "@lucide/vue";

defineProps({
  confirmation: { type: Object, default: null },
  busy: { type: Boolean, default: false },
});
defineEmits(["cancel", "confirm"]);
</script>

<template>
  <div
    v-if="confirmation"
    class="modal-backdrop top-layer"
    @click.self="!busy && $emit('cancel')"
  >
    <section
      class="modal modal-sm"
      role="dialog"
      aria-modal="true"
      :aria-label="confirmation.title"
    >
      <div class="modal-head">
        <h2>{{ confirmation.title }}</h2>
      </div>
      <div class="modal-body">
        <p class="muted">{{ confirmation.message }}</p>
      </div>
      <div class="modal-foot">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="busy"
          @click="$emit('cancel')"
        >
          取消
        </button>
        <button
          type="button"
          class="btn btn-danger"
          :disabled="busy"
          @click="$emit('confirm')"
        >
          <LoaderCircle v-if="busy" :size="15" class="spin" />
          确认
        </button>
      </div>
    </section>
  </div>
</template>
