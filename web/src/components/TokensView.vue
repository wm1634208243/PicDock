<script setup>
import { reactive, ref } from "vue";
import { Copy, KeyRound, LoaderCircle, Plus, Trash2, X } from "@lucide/vue";
import { api, formatDate, tryCopy } from "../lib/api.js";

const props = defineProps({
  tokens: { type: Array, required: true },
  storages: { type: Array, required: true },
});
const emit = defineEmits(["refresh", "ask", "notify"]);

const showForm = ref(false);
const busy = ref(false);
const newToken = ref("");
const form = reactive({
  name: "",
  storage_id: "",
  expires_days: 0,
});

function openCreate() {
  form.name = "";
  form.storage_id = "";
  form.expires_days = 0;
  newToken.value = "";
  showForm.value = true;
}

function isExpired(expiresAt) {
  return Boolean(expiresAt && new Date(expiresAt).getTime() <= Date.now());
}

async function createToken() {
  busy.value = true;
  try {
    const res = await api("tokens/create", {
      name: form.name.trim(),
      storage_id: form.storage_id,
      expires_days: Number(form.expires_days) || 0,
    });
    newToken.value = res.token;
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

async function copySecret() {
  if (await tryCopy(newToken.value)) {
    emit("notify", "上传凭证已复制");
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

function revoke(token) {
  emit(
    "ask",
    "撤销这个上传凭证？",
    `使用「${token.name}」的 PicGo 或脚本将无法继续上传。`,
    async () => {
      await api("tokens/revoke", { id: token.id });
      emit("notify", "凭证已撤销");
      emit("refresh");
    },
  );
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>上传凭证</h1>
      <p>为 PicGo、脚本和其他客户端创建独立上传凭证，可绑定指定存储和有效期。</p>
    </div>
    <button type="button" class="btn btn-primary" @click="openCreate">
      <Plus :size="16" />创建凭证
    </button>
  </div>

  <div class="notice-banner">
    <KeyRound :size="16" />
    <span>凭证仅具有上传权限，数据库只保存 SHA-256 摘要，明文仅在创建时显示一次。</span>
  </div>

  <div v-if="tokens.length" class="card table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>凭证名称</th>
          <th>绑定存储</th>
          <th>有效期</th>
          <th>创建时间</th>
          <th>最后使用</th>
          <th style="text-align: right">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="t in tokens" :key="t.id">
          <td>
            <div style="display: inline-flex; align-items: center; gap: 8px">
              <KeyRound :size="14" class="muted" />
              <strong>{{ t.name }}</strong>
              <span v-if="isExpired(t.expires_at)" class="badge badge-danger">已过期</span>
            </div>
          </td>
          <td>{{ t.storage_name || "跟随默认存储" }}</td>
          <td>{{ t.expires_at ? formatDate(t.expires_at) : "永不过期" }}</td>
          <td class="muted">{{ formatDate(t.created_at) }}</td>
          <td class="muted">{{ formatDate(t.last_used_at, "尚未使用") }}</td>
          <td style="text-align: right">
            <button type="button" class="btn-link danger" @click="revoke(t)">
              <Trash2 :size="13" />撤销
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <section v-else class="card empty-state">
    <div class="empty-icon"><KeyRound :size="24" /></div>
    <h3>还没有上传凭证</h3>
    <p>创建一个凭证，即可连接到 PicGo 或外部上传脚本。</p>
    <button type="button" class="btn btn-primary btn-sm" @click="openCreate">
      <Plus :size="14" />创建第一个凭证
    </button>
  </section>

  <div v-if="showForm" class="modal-backdrop" @click.self="!busy && ((showForm = false), (newToken = ''))">
    <section class="modal modal-sm" role="dialog" aria-modal="true" aria-label="创建上传凭证">
      <div class="modal-head">
        <h2>{{ newToken ? "请保存你的上传凭证" : "创建上传凭证" }}</h2>
        <button
          type="button"
          class="btn-icon"
          :disabled="busy"
          aria-label="关闭凭证弹窗"
          @click="showForm = false; newToken = ''"
        >
          <X :size="18" />
        </button>
      </div>
      <template v-if="newToken">
        <div class="modal-body">
          <p class="muted">关闭后将无法再次查看此凭证，请立即复制保存。</p>
          <div class="copy-input-group">
            <input
              readonly
              class="input"
              :value="newToken"
              aria-label="新上传凭证"
              @focus="$event.target.select()"
            />
            <button type="button" class="btn btn-secondary btn-sm" @click="copySecret">
              <Copy :size="14" />复制
            </button>
          </div>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn btn-primary btn-full" @click="showForm = false; newToken = ''">
            我已保存
          </button>
        </div>
      </template>
      <form v-else @submit.prevent="createToken">
        <div class="modal-body">
          <label class="field">
            <span class="field-label">凭证名称</span>
            <input
              v-model="form.name"
              class="input"
              placeholder="例如：MacBook PicGo"
              required
              maxlength="120"
            />
          </label>
          <label class="field">
            <span class="field-label">默认上传存储（可选）</span>
            <select v-model="form.storage_id" class="input">
              <option value="">跟随系统默认存储</option>
              <option v-for="s in storages" :key="s.id" :value="s.id">
                {{ s.name }}
              </option>
            </select>
            <span class="field-help">绑定后，当客户端未显式指定 storage_id 时自动写入该存储。</span>
          </label>
          <label class="field">
            <span class="field-label">有效期</span>
            <select v-model.number="form.expires_days" class="input">
              <option :value="0">永不过期</option>
              <option :value="7">7 天</option>
              <option :value="30">30 天</option>
              <option :value="90">90 天</option>
              <option :value="365">365 天</option>
            </select>
          </label>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="showForm = false">
            取消
          </button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="15" class="spin" />创建凭证
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
