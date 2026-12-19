<script setup>
import { reactive, ref, watch } from "vue";
import { LoaderCircle, X } from "@lucide/vue";
import { api, byteLength } from "../lib/api.js";

const props = defineProps({
  open: { type: Boolean, default: false },
});
const emit = defineEmits(["close", "notify"]);

const form = reactive({
  current_password: "",
  new_password: "",
  confirm_password: "",
});
const busy = ref(false);

watch(
  () => props.open,
  (val) => {
    if (val) {
      form.current_password = "";
      form.new_password = "";
      form.confirm_password = "";
    }
  },
);

function close() {
  if (!busy.value) emit("close");
}

async function submit() {
  if (form.new_password !== form.confirm_password) {
    emit("notify", "两次输入的新密码不一致", true);
    return;
  }
  const bytes = byteLength(form.new_password);
  if (bytes < 12 || bytes > 72) {
    emit("notify", "新密码长度需为 12–72 字节（中文字符占 3 字节）", true);
    return;
  }
  busy.value = true;
  try {
    await api("password", {
      current_password: form.current_password,
      new_password: form.new_password,
    });
    emit("notify", "密码已更新，其他设备登录会话已失效");
    emit("close");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div v-if="open" class="modal-backdrop" @click.self="close">
    <section
      class="modal modal-sm"
      role="dialog"
      aria-modal="true"
      aria-label="修改密码"
    >
      <div class="modal-head">
        <h2>修改密码</h2>
        <button
          type="button"
          class="btn-icon"
          :disabled="busy"
          aria-label="关闭修改密码"
          @click="close"
        >
          <X :size="18" />
        </button>
      </div>
      <form @submit.prevent="submit">
        <div class="modal-body">
          <label class="field">
            <span class="field-label">当前密码</span>
            <input
              v-model="form.current_password"
              class="input"
              type="password"
              autocomplete="current-password"
              required
            />
          </label>
          <label class="field">
            <span class="field-label">新密码</span>
            <input
              v-model="form.new_password"
              class="input"
              type="password"
              autocomplete="new-password"
              required
            />
          </label>
          <label class="field">
            <span class="field-label">确认新密码</span>
            <input
              v-model="form.confirm_password"
              class="input"
              type="password"
              autocomplete="new-password"
              required
            />
          </label>
          <p class="field-help">
            新密码需为 12–72 字节（中文字符占 3 字节）。修改后其他登录会话将失效。
          </p>
        </div>
        <div class="modal-foot">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="busy"
            @click="close"
          >
            取消
          </button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="15" class="spin" />
            保存新密码
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
