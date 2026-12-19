<script setup>
import { reactive, ref } from "vue";
import { ArrowUpRight, LoaderCircle } from "@lucide/vue";
import BrandIcon from "./BrandIcon.vue";
import { prefs, setPref, THEME_OPTIONS } from "../lib/prefs.js";
import { api } from "../lib/api.js";

const emit = defineEmits(["authenticated", "notify"]);
const form = reactive({ username: "admin", password: "" });
const busy = ref(false);

async function submit() {
  busy.value = true;
  try {
    await api("login", form);
    form.password = "";
    emit("authenticated");
  } catch (error) {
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
