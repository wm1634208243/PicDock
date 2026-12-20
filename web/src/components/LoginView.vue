<script setup>
import { reactive, ref } from "vue";
import { ArrowUpRight, LoaderCircle } from "@lucide/vue";
import BrandIcon from "./BrandIcon.vue";
import { prefs, setPref, THEME_OPTIONS } from "../lib/prefs.js";
import { api } from "../lib/api.js";

const emit = defineEmits(["authenticated", "notify"]);
const form = reactive({ username: "admin", password: "", totp_code: "" });
const needTotp = ref(false);
const busy = ref(false);

async function submit() {
  busy.value = true;
  try {
    const payload = { username: form.username, password: form.password };
    if (needTotp.value || form.totp_code.trim()) {
      payload.totp_code = form.totp_code.trim();
    }
    await api("login", payload);
    form.password = "";
    form.totp_code = "";
    needTotp.value = false;
    emit("authenticated");
  } catch (error) {
    if (error.code === "totp_required" || error.code === "invalid_totp") {
      needTotp.value = true;
    }
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <main class="login-page">
    <div class="login-top" style="flex-wrap: wrap">
      <div class="brand">
        <BrandIcon :size="26" />
        <span>PicDock</span>
      </div>
      <div class="segmented" role="radiogroup" aria-label="界面皮肤">
        <button
          v-for="opt in THEME_OPTIONS"
          :key="opt.id"
          type="button"
          role="radio"
          :aria-checked="prefs.theme === opt.id"
          :class="{ active: prefs.theme === opt.id }"
          @click="setPref('theme', opt.id)"
        >
          {{ opt.label }}
        </button>
      </div>
    </div>

    <section class="card login-card">
      <div>
        <h1>登录 PicDock</h1>
        <p class="login-sub">管理你的图片、相册、存储空间与上传凭证。</p>
      </div>
      <form class="login-form" @submit.prevent="submit">
        <label class="field">
          <span class="field-label">用户名</span>
          <input
            v-model="form.username"
            class="input"
            autocomplete="username"
            required
            maxlength="120"
            autofocus
          />
        </label>
        <label class="field">
          <span class="field-label">密码</span>
          <input
            v-model="form.password"
            class="input"
            type="password"
            autocomplete="current-password"
            required
            maxlength="72"
          />
        </label>
        <label v-if="needTotp" class="field">
          <span class="field-label">两步验证码（6 位动态码）</span>
          <input
            v-model="form.totp_code"
            class="input mono"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            placeholder="000000"
            maxlength="6"
            required
          />
        </label>
        <button type="submit" class="btn btn-primary btn-full" :disabled="busy">
          <LoaderCircle v-if="busy" :size="16" class="spin" />
          {{ busy ? "正在登录…" : "登录 PicDock" }}
          <ArrowUpRight v-if="!busy" :size="16" />
        </button>
      </form>
    </section>

    <footer class="login-footer">PicDock · 自托管图床</footer>
  </main>
</template>
