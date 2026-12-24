<script setup>
import { computed, reactive, ref } from "vue";
import { LoaderCircle, Plus, Shield, UserRound, X } from "@lucide/vue";
import { api } from "../lib/api.js";

const PERMISSIONS = [
  { id: "images", label: "管理图片" },
  { id: "upload", label: "上传" },
  { id: "storage", label: "管理存储" },
  { id: "tokens", label: "管理上传凭证" },
  { id: "users", label: "管理用户" },
  { id: "settings", label: "管理站点设置" },
];

const props = defineProps({
  users: { type: Array, required: true },
  currentUsername: { type: String, default: "" },
});
const emit = defineEmits(["refresh", "ask", "notify"]);

const showCreate = ref(false);
const editing = ref(null);
const resetting = ref(null);
const busy = ref(false);
const createForm = reactive({
  username: "",
  password: "",
  role: "user",
  permissions: ["images", "upload"],
});
const editForm = reactive({
  role: "user",
  permissions: [],
});
const resetPassword = ref("");

const enabledAdmins = computed(
  () => props.users.filter((u) => u.role === "admin" && u.enabled).length,
);

function permissionLabel(id) {
  return PERMISSIONS.find((p) => p.id === id)?.label || id;
}

function isLastAdmin(user) {
  return user.role === "admin" && user.enabled && enabledAdmins.value <= 1;
}

function openCreate() {
  createForm.username = "";
  createForm.password = "";
  createForm.role = "user";
  createForm.permissions = ["images", "upload"];
  showCreate.value = true;
}

function togglePerm(list, id) {
  const idx = list.indexOf(id);
  if (idx >= 0) list.splice(idx, 1);
  else list.push(id);
}

async function createUser() {
  busy.value = true;
  try {
    await api("users/create", {
      username: createForm.username.trim(),
      password: createForm.password,
      role: createForm.role,
      permissions: createForm.role === "admin" ? [] : [...createForm.permissions],
    });
    showCreate.value = false;
    emit("refresh");
    emit("notify", "用户已创建");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

function openEdit(user) {
  editing.value = user;
  editForm.role = user.role;
  editForm.permissions = [...(user.permissions || [])];
}

async function savePermissions() {
  if (!editing.value) return;
  busy.value = true;
  try {
    await api("users/permissions", {
      username: editing.value.username,
      role: editForm.role,
      permissions: editForm.role === "admin" ? [] : [...editForm.permissions],
    });
    editing.value = null;
    emit("refresh");
    emit("notify", "权限已更新");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

function toggleEnabled(user) {
  const next = !user.enabled;
  if (!next && isLastAdmin(user)) {
    emit("notify", "不能停用最后一位管理员", true);
    return;
  }
  emit(
    "ask",
    next ? "启用这个账号？" : "停用这个账号？",
    next
      ? `「${user.username}」将可以重新登录。`
      : `「${user.username}」将立即退出登录且无法再次登录。`,
    async () => {
      await api("users/enabled", { username: user.username, enabled: next });
      emit("notify", next ? "账号已启用" : "账号已停用");
      emit("refresh");
    },
  );
}

function openReset(user) {
  resetting.value = user;
  resetPassword.value = "";
}

async function submitReset() {
  if (!resetting.value) return;
  busy.value = true;
  try {
    await api("users/password", {
      username: resetting.value.username,
      password: resetPassword.value,
    });
    resetting.value = null;
    emit("notify", "密码已重置，该用户需重新登录");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

function removeUser(user) {
  if (isLastAdmin(user)) {
    emit("notify", "不能删除最后一位管理员", true);
    return;
  }
  emit(
    "ask",
    "删除这个用户？",
    `将删除「${user.username}」及其登录会话。该用户的图片和上传凭证会转给引导管理员。`,
    async () => {
      await api("users/delete", { username: user.username });
      emit("notify", "用户已删除");
      emit("refresh");
    },
  );
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>用户管理</h1>
      <p>创建账号并分配权限。普通用户只能管理自己上传的图片；存储仍为站点共享。</p>
    </div>
    <button type="button" class="btn btn-primary" @click="openCreate">
      <Plus :size="16" />创建用户
    </button>
  </div>

  <div class="notice-banner">
    <Shield :size="16" />
    <span>管理员拥有全部权限。不能停用或删除最后一位仍启用的管理员。</span>
  </div>

  <div class="card table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>用户名</th>
          <th>角色</th>
          <th>状态</th>
          <th>权限</th>
          <th style="text-align: right">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="user in users" :key="user.username">
          <td>
            <div style="display: inline-flex; align-items: center; gap: 8px">
              <UserRound :size="14" class="muted" />
              <strong>{{ user.username }}</strong>
              <span v-if="user.username === currentUsername" class="badge">当前</span>
            </div>
          </td>
          <td>{{ user.role === "admin" ? "管理员" : "普通用户" }}</td>
          <td>
            <span class="badge" :class="user.enabled ? '' : 'badge-danger'">
              {{ user.enabled ? "启用" : "停用" }}
            </span>
          </td>
          <td>
            <span v-if="user.role === 'admin'" class="muted">全部权限</span>
            <span v-else-if="!user.permissions?.length" class="muted">无业务权限</span>
            <span v-else>{{ user.permissions.map(permissionLabel).join("、") }}</span>
          </td>
          <td style="text-align: right">
            <button type="button" class="btn-link" @click="openEdit(user)">权限</button>
            <button type="button" class="btn-link" @click="openReset(user)">重置密码</button>
            <button
              type="button"
              class="btn-link"
              :disabled="user.enabled && isLastAdmin(user)"
              @click="toggleEnabled(user)"
            >
              {{ user.enabled ? "停用" : "启用" }}
            </button>
            <button
              type="button"
              class="btn-link danger"
              :disabled="isLastAdmin(user)"
              @click="removeUser(user)"
            >
              删除
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>

  <div v-if="showCreate" class="modal-backdrop" @click.self="!busy && (showCreate = false)">
    <section class="modal modal-sm" role="dialog" aria-modal="true" aria-label="创建用户">
      <div class="modal-head">
        <h2>创建用户</h2>
        <button type="button" class="btn-icon" :disabled="busy" aria-label="关闭创建用户弹窗" @click="showCreate = false">
          <X :size="18" />
        </button>
      </div>
      <form @submit.prevent="createUser">
        <div class="modal-body">
          <label class="field">
            <span class="field-label">用户名</span>
            <input v-model="createForm.username" class="input" required maxlength="64" autocomplete="off" />
          </label>
          <label class="field">
            <span class="field-label">初始密码</span>
            <input v-model="createForm.password" class="input" type="password" required minlength="12" maxlength="72" autocomplete="new-password" />
            <span class="field-help">长度 12–72 字节。</span>
          </label>
          <label class="field">
            <span class="field-label">角色</span>
            <select v-model="createForm.role" class="input">
              <option value="user">普通用户</option>
              <option value="admin">管理员</option>
            </select>
          </label>
          <div v-if="createForm.role === 'user'" class="field">
            <span class="field-label">权限</span>
            <label v-for="perm in PERMISSIONS" :key="perm.id" class="inline-check" style="display: flex; margin: 6px 0">
              <input
                type="checkbox"
                :checked="createForm.permissions.includes(perm.id)"
                @change="togglePerm(createForm.permissions, perm.id)"
              />
              <span>{{ perm.label }}</span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="showCreate = false">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="15" class="spin" />创建用户
          </button>
        </div>
      </form>
    </section>
  </div>

  <div v-if="editing" class="modal-backdrop" @click.self="!busy && (editing = null)">
    <section class="modal modal-sm" role="dialog" aria-modal="true" aria-label="分配权限">
      <div class="modal-head">
        <h2>分配权限 · {{ editing.username }}</h2>
        <button type="button" class="btn-icon" :disabled="busy" aria-label="关闭权限弹窗" @click="editing = null">
          <X :size="18" />
        </button>
      </div>
      <form @submit.prevent="savePermissions">
        <div class="modal-body">
          <label class="field">
            <span class="field-label">角色</span>
            <select v-model="editForm.role" class="input" :disabled="isLastAdmin(editing)">
              <option value="user">普通用户</option>
              <option value="admin">管理员</option>
            </select>
          </label>
          <div v-if="editForm.role === 'user'" class="field">
            <span class="field-label">权限</span>
            <label v-for="perm in PERMISSIONS" :key="perm.id" class="inline-check" style="display: flex; margin: 6px 0">
              <input
                type="checkbox"
                :checked="editForm.permissions.includes(perm.id)"
                @change="togglePerm(editForm.permissions, perm.id)"
              />
              <span>{{ perm.label }}</span>
            </label>
          </div>
          <p v-else class="muted">管理员自动拥有全部权限。</p>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="editing = null">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="15" class="spin" />保存权限
          </button>
        </div>
      </form>
    </section>
  </div>

  <div v-if="resetting" class="modal-backdrop" @click.self="!busy && (resetting = null)">
    <section class="modal modal-sm" role="dialog" aria-modal="true" aria-label="重置密码">
      <div class="modal-head">
        <h2>重置密码 · {{ resetting.username }}</h2>
        <button type="button" class="btn-icon" :disabled="busy" aria-label="关闭重置密码弹窗" @click="resetting = null">
          <X :size="18" />
        </button>
      </div>
      <form @submit.prevent="submitReset">
        <div class="modal-body">
          <label class="field">
            <span class="field-label">新密码</span>
            <input v-model="resetPassword" class="input" type="password" required minlength="12" maxlength="72" autocomplete="new-password" />
          </label>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="resetting = null">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="15" class="spin" />重置密码
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
