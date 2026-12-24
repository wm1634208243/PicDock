<script setup>
import { computed, reactive, ref } from "vue";
import {
  ArrowRightLeft,
  Copy,
  GitBranch,
  HardDrive,
  History,
  LoaderCircle,
  Minus,
  Pencil,
  Plus,
  Server,
  Trash2,
  X,
} from "@lucide/vue";
import { api, formatBytes, tryCopy } from "../lib/api.js";

const props = defineProps({
  storages: { type: Array, required: true },
  settings: { type: Object, default: () => ({}) },
});
const emit = defineEmits(["refresh", "settings-updated", "ask", "notify"]);

const KIND_LABELS = {
  local: "本地磁盘",
  minio: "MinIO",
  s3: "S3 兼容",
  oss: "阿里云 OSS",
  github: "GitHub 仓库",
  gitee: "Gitee 仓库",
};

const showForm = ref(false);
const editing = ref(null);
const busy = ref(false);
const testingConfig = ref(false);
const testingId = ref("");
const savingFailover = ref(false);
const updatingPriorityId = ref("");
const compactingId = ref("");

const form = reactive({
  name: "",
  kind: "minio",
  priority: 1,
  config: {
    endpoint: "",
    region: "",
    bucket: "",
    access_key: "",
    secret_key: "",
    prefix: "",
    public_url: "",
    path_style: false,
    quota_enabled: false,
    max_storage_bytes: 0,
    max_monthly_upload_objects: 0,
  },
});
const quotaStorageGB = ref(9);
const quotaMonthlyUploadObjects = ref(900000);

const migrateSource = ref(null);
const migrateTargetId = ref("");
const migrating = ref(false);
const migrateDone = ref(0);
const migrateTotal = ref(0);

const isGitKind = computed(() => form.kind === "github" || form.kind === "gitee");

const kindHints = computed(() => {
  switch (form.kind) {
    case "github":
      return {
        endpointPlaceholder: "https://api.github.com（官方可留空）",
        endpointHelp: "默认使用 GitHub 官方 API；仅 GitHub Enterprise 自建实例需要填写。",
        regionPlaceholder: "main",
        repoPlaceholder: "owner/repo",
        tokenLabel: "Personal Access Token（PAT）",
        tokenHelp: "需要仓库 Contents 读写权限（Fine-grained token 或 classic repo 权限）。",
        publicPlaceholder: "https://cdn.jsdelivr.net/gh/owner/repo@main",
        publicHelp: "留空则由服务端代理读取（支持私有库，消耗服务器带宽）；填写后 /i/{file} 重定向到 CDN / raw 地址。注意：Git 删除仅移除最新提交里的文件，历史提交仍占仓库空间；可在存储卡片上点击「压缩历史」将分支压缩为单提交。",
      };
    case "gitee":
      return {
        endpointPlaceholder: "https://gitee.com（官方可留空）",
        endpointHelp: "默认使用 Gitee 官方 OpenAPI v5；仅自建实例需要填写。",
        regionPlaceholder: "main（或 master）",
        repoPlaceholder: "owner/repo",
        tokenLabel: "私人令牌（Access Token）",
        tokenHelp: "需在「设置 → 私人令牌」勾选 projects 权限。",
        publicPlaceholder: "https://gitee.com/owner/repo/raw/main",
        publicHelp: "留空则由服务端代理读取（推荐：可避免 Gitee 防盗链 403 并支持私有库）；填写后 /i/{file} 会重定向至该地址。注意：Git 删除不会缩小历史体积。",
      };
    case "minio":
      return {
        endpointPlaceholder: "http://minio:9000",
        endpointHelp: "填写 MinIO API 地址（不要带路径），默认自动启用 Path-style。",
        regionPlaceholder: "us-east-1",
        akLabel: "Access Key",
        skLabel: "Secret Key",
      };
    case "oss":
      return {
        endpointPlaceholder: "https://oss-cn-hangzhou.aliyuncs.com",
        endpointHelp: "填写阿里云 OSS 的外网或内网 Endpoint（不要包含 Bucket 名）。",
        regionPlaceholder: "可留空",
        akLabel: "AccessKey ID",
        skLabel: "AccessKey Secret",
      };
    case "s3":
    default:
      return {
        endpointPlaceholder: "https://s3.ap-southeast-1.amazonaws.com（AWS 官方可留空）",
        endpointHelp: "Cloudflare R2 / Backblaze B2 等 S3 兼容服务请填写自定义 Endpoint。",
        regionPlaceholder: "ap-southeast-1（R2 可填 auto）",
        akLabel: "Access Key ID",
        skLabel: "Secret Access Key",
      };
  }
});

const lockedBucketPrefix = computed(
  () =>
    Boolean(
      editing.value &&
        (editing.value.image_count +
          (editing.value.trash_count || 0) +
          (editing.value.pending_count || 0) >
          0),
    ),
);

const migrateTargets = computed(() =>
  props.storages.filter((s) => migrateSource.value && s.id !== migrateSource.value.id),
);

function resetForm() {
  form.name = "";
  form.kind = "minio";
  form.priority = 1;
  Object.assign(form.config, {
    endpoint: "",
    region: "",
    bucket: "",
    access_key: "",
    secret_key: "",
    prefix: "",
    public_url: "",
    path_style: false,
    quota_enabled: false,
    max_storage_bytes: 0,
    max_monthly_upload_objects: 0,
  });
  quotaStorageGB.value = 9;
  quotaMonthlyUploadObjects.value = 900000;
}

function openCreate() {
  editing.value = null;
  resetForm();
  showForm.value = true;
}

function openEdit(storage) {
  editing.value = storage;
  form.name = storage.name;
  form.kind = storage.kind;
  form.priority = Number.isFinite(Number(storage.priority)) ? Number(storage.priority) : 1;
  Object.assign(form.config, {
    endpoint: storage.config?.endpoint || "",
    region: storage.config?.region || "",
    bucket: storage.config?.bucket || "",
    access_key: "",
    secret_key: "",
    prefix: storage.config?.prefix || "",
    public_url: storage.config?.public_url || "",
    path_style: Boolean(storage.config?.path_style),
    quota_enabled: Boolean(storage.config?.quota_enabled),
    max_storage_bytes: Number(storage.config?.max_storage_bytes || 0),
    max_monthly_upload_objects: Number(storage.config?.max_monthly_upload_objects || 0),
  });
  quotaStorageGB.value = storage.config?.max_storage_bytes
    ? Math.round((Number(storage.config.max_storage_bytes) / 1024 ** 3) * 100) / 100
    : 9;
  quotaMonthlyUploadObjects.value = Number(storage.config?.max_monthly_upload_objects || 900000);
  showForm.value = true;
}

async function toggleQuotaFailover(enabled) {
  savingFailover.value = true;
  try {
    const updated = await api("settings", { storage_quota_failover: Boolean(enabled) });
    emit("settings-updated", updated);
    emit(
      "notify",
      enabled
        ? "已开启超额自动顺延：主存储达上限后将按优先级存入备用存储"
        : "已关闭超额自动顺延：达到额度上限将直接停止上传",
    );
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    savingFailover.value = false;
  }
}

async function updatePriority(storage, rawValue) {
  const current = Number.isFinite(Number(storage.priority)) ? Number(storage.priority) : 1;
  const parsed = Number(rawValue);
  if (!Number.isFinite(parsed)) {
    return;
  }
  const next = Math.max(0, Math.min(9999, Math.floor(parsed)));
  if (next === current) {
    return;
  }
  updatingPriorityId.value = storage.id;
  try {
    await api("storages/priority", { id: storage.id, priority: next });
    emit("notify", `已将「${storage.name}」优先级设为 ${next}`);
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    updatingPriorityId.value = "";
  }
}

function compactHistory(storage) {
  const branch = storage.config?.region || "main";
  emit(
    "ask",
    "压缩 GitHub 提交历史？",
    `将把「${storage.name}」的分支 ${branch} 全部提交历史压缩为单个新提交（保留当前所有未删除图片，并强制更新分支指针）。此操作不可撤销；若仓库开启了禁止强推的分支保护将会失败，且实际空间释放需等待 GitHub 后台 GC。`,
    async () => {
      compactingId.value = storage.id;
      try {
        const res = await api("storages/compact-history", { id: storage.id });
        if (res.already_compact) {
          emit("notify", `「${storage.name}」分支 ${res.branch} 当前已是单提交，无需压缩`);
        } else {
          emit("notify", `已将「${storage.name}」分支 ${res.branch} 压缩为单提交（等待 GitHub 后台 GC 后释放空间）`);
        }
      } finally {
        compactingId.value = "";
      }
    },
  );
}

async function copyId(id) {
  if (await tryCopy(id)) {
    emit("notify", "已复制 Storage ID");
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

async function testUnsaved() {
  testingConfig.value = true;
  try {
    await api("storages/test-config", {
      id: editing.value?.id || "",
      kind: form.kind,
      config: form.config,
    });
    emit("notify", "连接测试通过（读写删正常）");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    testingConfig.value = false;
  }
}

async function saveStorage() {
  busy.value = true;
  try {
    const priority = Math.max(0, Math.min(9999, Math.floor(Number(form.priority) || 0)));
    form.config.max_storage_bytes = form.config.quota_enabled
      ? Math.max(1, Math.round(Number(quotaStorageGB.value) * 1024 ** 3))
      : 0;
    form.config.max_monthly_upload_objects = form.config.quota_enabled
      ? Math.max(0, Math.floor(Number(quotaMonthlyUploadObjects.value) || 0))
      : 0;
    if (editing.value) {
      await api("storages/update", {
        id: editing.value.id,
        name: form.name.trim(),
        priority,
        config: form.config,
      });
      emit("notify", "存储配置已更新");
    } else {
      await api("storages/create", {
        name: form.name.trim(),
        kind: form.kind,
        priority,
        config: form.config,
      });
      emit("notify", "存储已添加，建议先测试连接后设为默认");
    }
    showForm.value = false;
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    busy.value = false;
  }
}

async function testSaved(storage) {
  testingId.value = storage.id;
  try {
    await api("storages/test", { id: storage.id });
    emit("notify", `${storage.name} 连接测试通过`);
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    testingId.value = "";
  }
}

async function setDefault(storage) {
  try {
    await api("storages/default", { id: storage.id });
    emit("notify", `已将「${storage.name}」设为默认存储`);
    emit("refresh");
  } catch (error) {
    emit("notify", error.message, true);
  }
}

function removeStorage(storage) {
  emit(
    "ask",
    "移除这个存储？",
    `将移除「${storage.name}」的配置。若该存储下仍有图库或回收站图片，需先迁移或彻底删除。`,
    async () => {
      await api("storages/delete", { id: storage.id });
      emit("notify", "存储已移除");
      emit("refresh");
    },
  );
}

function openMigrate(storage) {
  migrateSource.value = storage;
  migrateTargetId.value =
    props.storages.find((s) => s.id !== storage.id)?.id || "";
  migrateDone.value = 0;
  migrateTotal.value =
    (storage.image_count || 0) + (storage.trash_count || 0);
}

async function runMigrate() {
  if (!migrateSource.value || !migrateTargetId.value) return;
  migrating.value = true;
  migrateDone.value = 0;
  try {
    while (true) {
      const res = await api("storages/migrate", {
        source_id: migrateSource.value.id,
        target_id: migrateTargetId.value,
        limit: 20,
      });
      migrateDone.value += res.migrated;
      if (res.failed > 0) {
        emit(
          "notify",
          `已迁移 ${migrateDone.value} 张，${res.failed} 张失败，请检查后重试`,
          true,
        );
        emit("refresh");
        break;
      }
      if (res.remaining === 0 || res.migrated === 0) {
        emit("notify", `迁移完成，共移动 ${migrateDone.value} 张图片`);
        migrateSource.value = null;
        emit("refresh");
        break;
      }
    }
  } catch (error) {
    emit("notify", error.message, true);
    emit("refresh");
  } finally {
    migrating.value = false;
  }
}

function storageLocationText(storage) {
  if (storage.kind === "local") {
    return `./data/uploads/${storage.id.slice(0, 8)}…`;
  }
  const bucket = storage.config?.bucket || "";
  const prefix = storage.config?.prefix ? `/${storage.config.prefix}` : "";
  if (storage.kind === "github" || storage.kind === "gitee") {
    return `${bucket}@${storage.config?.region || "main"}${prefix}`;
  }
  return `${bucket}${prefix}`;
}

function storageLocationTitle(storage) {
  const base =
    storage.kind === "local"
      ? `./data/uploads/${storage.id}`
      : storageLocationText(storage);
  return storage.config?.endpoint ? `${base} · ${storage.config.endpoint}` : base;
}

function storageAccessText(storage) {
  if (storage.kind === "local") return "服务端本地直出";
  if (storage.config?.public_url) return `重定向 · ${storage.config.public_url}`;
  return "服务端代理读取（私有）";
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>存储空间</h1>
      <p>管理本地磁盘与对象存储实例，支持编辑域名/凭证、保存前测试连接、额度保护与跨存储迁移。</p>
    </div>
    <button type="button" class="btn btn-primary" @click="openCreate">
      <Plus :size="16" />添加存储
    </button>
  </div>

  <section class="card" style="padding: 14px 16px; display: flex; flex-direction: column; gap: 6px">
    <label class="inline-check" style="font-weight: 600">
      <input
        type="checkbox"
        :checked="Boolean(settings?.storage_quota_failover)"
        :disabled="savingFailover"
        @change="toggleQuotaFailover($event.target.checked)"
      />
      <span>超额自动顺延至备用存储</span>
    </label>
    <p class="field-help" style="margin: 0">
      开启后，当目标存储触发额度保护上限时，上传会自动按存储优先级（数字越小越优先，同优先级按默认/创建时间）顺延写入下一个可用存储；关闭时超额将直接报错并停止上传。
    </p>
  </section>

  <div class="card-grid">
    <article v-for="s in storages" :key="s.id" class="card storage-card">
      <div class="storage-card-head">
        <div class="storage-icon">
          <HardDrive v-if="s.kind === 'local'" :size="18" />
          <GitBranch v-else-if="s.kind === 'github' || s.kind === 'gitee'" :size="18" />
          <Server v-else :size="18" />
        </div>
        <div class="storage-card-head-body">
          <div class="storage-card-title-row">
            <h3 class="text-truncate" :title="s.name">{{ s.name }}</h3>
            <span v-if="s.is_default" class="badge badge-ok">
              <span class="status-dot"></span>默认
            </span>
            <button v-else type="button" class="storage-default-btn" @click="setDefault(s)">
              设为默认
            </button>
          </div>
          <div class="storage-card-meta">
            <small class="muted text-truncate">{{ KIND_LABELS[s.kind] || s.kind }}</small>
            <span class="priority-stepper" :class="{ busy: updatingPriorityId === s.id }" title="顺延优先级（数字越小越优先，0–9999）">
              <span class="priority-stepper-label">优先级</span>
              <button
                type="button"
                class="priority-step-btn"
                :disabled="updatingPriorityId === s.id || (s.priority ?? 1) <= 0"
                :aria-label="'降低 ' + s.name + ' 优先级数值'"
                @click="updatePriority(s, (s.priority ?? 1) - 1)"
              >
                <Minus :size="11" />
              </button>
              <input
                type="number"
                class="priority-step-input"
                min="0"
                max="9999"
                step="1"
                :value="s.priority ?? 1"
                :disabled="updatingPriorityId === s.id"
                :aria-label="s.name + ' 优先级'"
                @change="updatePriority(s, $event.target.value)"
                @keydown.enter.prevent="$event.target.blur()"
              />
              <button
                type="button"
                class="priority-step-btn"
                :disabled="updatingPriorityId === s.id || (s.priority ?? 1) >= 9999"
                :aria-label="'提高 ' + s.name + ' 优先级数值'"
                @click="updatePriority(s, (s.priority ?? 1) + 1)"
              >
                <Plus :size="11" />
              </button>
            </span>
          </div>
        </div>
      </div>

      <div class="storage-stats">
        <div class="storage-stat">
          <div class="storage-stat-head">
            <span>活跃图片</span>
            <span v-if="s.trash_count" class="storage-stat-hint">回收站 {{ s.trash_count }}</span>
          </div>
          <strong class="storage-stat-value text-truncate" :title="`${s.image_count} 张（${formatBytes(s.total_bytes || 0)}）`">
            {{ s.image_count }} 张 · {{ formatBytes(s.total_bytes || 0) }}
          </strong>
        </div>
        <div class="storage-stat">
          <div class="storage-stat-head">
            <span>额度保护</span>
            <span v-if="s.config?.quota_enabled" class="storage-stat-hint">本月 {{ s.quota_monthly_objects || 0 }}</span>
          </div>
          <strong
            v-if="s.config?.quota_enabled"
            class="storage-stat-value text-truncate"
            :title="`${formatBytes(s.quota_stored_bytes || 0)} / ${formatBytes(s.config.max_storage_bytes)} · 本月 ${s.quota_monthly_objects || 0}`"
          >
            {{ formatBytes(s.quota_stored_bytes || 0) }} / {{ formatBytes(s.config.max_storage_bytes) }}
          </strong>
          <span v-else class="storage-stat-value is-muted">未开启</span>
        </div>
      </div>

      <dl class="kv-list storage-kv">
        <div>
          <dt>Storage ID</dt>
          <dd class="mono">
            <span class="kv-text" :title="s.id">{{ s.id }}</span>
            <button
              type="button"
              class="btn-icon kv-copy-btn"
              :aria-label="'复制 ' + s.name + ' 的 Storage ID'"
              @click="copyId(s.id)"
            >
              <Copy :size="13" />
            </button>
          </dd>
        </div>
        <div>
          <dt>{{ s.kind === "local" ? "目录" : (s.kind === "github" || s.kind === "gitee" ? "仓库" : "Bucket") }}</dt>
          <dd class="mono">
            <span class="kv-text" :title="storageLocationTitle(s)">{{ storageLocationText(s) }}</span>
          </dd>
        </div>
        <div>
          <dt>访问模式</dt>
          <dd>
            <span class="kv-text" :title="storageAccessText(s)">{{ storageAccessText(s) }}</span>
          </dd>
        </div>
      </dl>

      <div class="card-footer-actions storage-card-actions">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="testingId === s.id" @click="testSaved(s)">
          <LoaderCircle v-if="testingId === s.id" :size="13" class="spin" />
          {{ testingId === s.id ? "测试中…" : "测试" }}
        </button>
        <button type="button" class="btn btn-ghost btn-sm" @click="openEdit(s)">
          <Pencil :size="13" />编辑
        </button>
        <button
          v-if="s.kind === 'github'"
          type="button"
          class="btn btn-ghost btn-sm"
          :disabled="compactingId === s.id"
          title="将分支提交历史压缩为单提交，释放已删文件的历史引用"
          @click="compactHistory(s)"
        >
          <LoaderCircle v-if="compactingId === s.id" :size="13" class="spin" />
          <History v-else :size="13" />
          {{ compactingId === s.id ? "压缩中…" : "压缩历史" }}
        </button>
        <button
          v-if="storages.length > 1 && (s.image_count || 0) + (s.trash_count || 0) > 0"
          type="button"
          class="btn btn-ghost btn-sm"
          @click="openMigrate(s)"
        >
          <ArrowRightLeft :size="13" />迁移
        </button>
        <button
          v-if="!s.is_default"
          type="button"
          class="btn-icon danger"
          style="margin-left: auto"
          :aria-label="'移除存储 ' + s.name"
          @click="removeStorage(s)"
        >
          <Trash2 :size="15" />
        </button>
      </div>
    </article>
  </div>

  <!-- Create / Edit modal -->
  <div v-if="showForm" class="modal-backdrop" @click.self="!busy && (showForm = false)">
    <section class="modal" role="dialog" aria-modal="true" :aria-label="editing ? '编辑存储' : '添加存储'">
      <div class="modal-head">
        <h2>{{ editing ? `编辑存储：${editing.name}` : "添加存储空间" }}</h2>
        <button type="button" class="btn-icon" :disabled="busy" aria-label="关闭弹窗" @click="showForm = false">
          <X :size="18" />
        </button>
      </div>
      <form autocomplete="off" @submit.prevent="saveStorage">
        <div class="modal-body">
          <div class="form-grid-2">
            <label class="field">
              <span class="field-label">名称</span>
              <input v-model="form.name" class="input" placeholder="例如：博客图片" required maxlength="120" autocomplete="off" />
            </label>
            <label class="field">
              <span class="field-label">存储类型</span>
              <select v-model="form.kind" class="input" :disabled="Boolean(editing)">
                <option value="local">本地磁盘</option>
                <option value="minio">MinIO</option>
                <option value="s3">Amazon S3 / S3 兼容</option>
                <option value="oss">阿里云 OSS</option>
                <option value="github">GitHub 仓库</option>
                <option value="gitee">Gitee 仓库</option>
              </select>
            </label>
          </div>
          <label class="field">
            <span class="field-label">顺延优先级（数字越小越优先，0–9999）</span>
            <input
              v-model.number="form.priority"
              class="input"
              type="number"
              min="0"
              max="9999"
              step="1"
              placeholder="1"
            />
            <span class="field-help">开启「超额自动顺延」后，主存储满额将按优先级从小到大依次写入备用存储（如主用填 1、备用填 2）。</span>
          </label>

          <template v-if="isGitKind">
            <div class="field-help" style="padding: 8px 10px; border-radius: var(--radius-sm); background: var(--surface-2); border: 1px solid var(--border); margin-bottom: 10px">
              <template v-if="form.kind === 'github'">
                提示：GitHub Contents API 单文件硬上限约 100 MB（建议 ≤ 25 MB），且存在 API 频率与仓库容量限制，不建议用于大流量高频直链或大体积实况视频。
              </template>
              <template v-else>
                提示：Gitee OpenAPI 单文件建议 ≤ 10 MB，公开仓库对高并发外链与防盗链限制较严格，建议仅用于轻量个人图库。
              </template>
            </div>
            <div class="form-grid-2">
              <label class="field">
                <span class="field-label">仓库（owner/repo）</span>
                <input
                  v-model="form.config.bucket"
                  class="input mono"
                  :placeholder="kindHints.repoPlaceholder"
                  :disabled="lockedBucketPrefix"
                  required
                  autocomplete="off"
                />
              </label>
              <label class="field">
                <span class="field-label">分支（可选，默认 main）</span>
                <input
                  v-model="form.config.region"
                  class="input mono"
                  :placeholder="kindHints.regionPlaceholder"
                  autocomplete="off"
                />
              </label>
            </div>

            <label class="field">
              <span class="field-label">路径前缀（可选）</span>
              <input
                v-model="form.config.prefix"
                class="input mono"
                placeholder="images/blog"
                :disabled="lockedBucketPrefix"
                autocomplete="off"
              />
              <span v-if="lockedBucketPrefix" class="field-help">
                该存储下已有图片记录，仓库与路径前缀已锁定以保护历史直链。
              </span>
            </label>

            <label class="field">
              <span class="field-label">{{ kindHints.tokenLabel }}</span>
              <input
                :key="'git-token-' + form.kind"
                v-model="form.config.secret_key"
                class="input"
                type="password"
                :name="'storage_token_' + form.kind"
                :placeholder="editing ? '留空保留原令牌' : kindHints.tokenLabel"
                :required="!editing"
                autocomplete="new-password"
                data-1p-ignore="true"
                data-lpignore="true"
                data-form-type="other"
              />
              <span class="field-help">{{ kindHints.tokenHelp }}</span>
            </label>

            <label class="field">
              <span class="field-label">公开访问 / CDN 域名（可选）</span>
              <input
                v-model="form.config.public_url"
                class="input"
                :placeholder="kindHints.publicPlaceholder"
              />
              <span class="field-help">{{ kindHints.publicHelp }}</span>
            </label>

            <label class="field">
              <span class="field-label">自定义 API Endpoint（可选）</span>
              <input
                v-model="form.config.endpoint"
                class="input"
                :placeholder="kindHints.endpointPlaceholder"
              />
              <span class="field-help">{{ kindHints.endpointHelp }}</span>
            </label>
          </template>

          <template v-else-if="form.kind !== 'local'">
            <label class="field">
              <span class="field-label">Endpoint</span>
              <input
                v-model="form.config.endpoint"
                class="input"
                :placeholder="kindHints.endpointPlaceholder"
                :required="form.kind !== 's3'"
              />
              <span class="field-help">{{ kindHints.endpointHelp }}</span>
            </label>

            <div class="form-grid-2">
              <label class="field">
                <span class="field-label">Region</span>
                <input v-model="form.config.region" class="input" :placeholder="kindHints.regionPlaceholder" />
              </label>
              <label class="field">
                <span class="field-label">Bucket</span>
                <input
                  v-model="form.config.bucket"
                  class="input"
                  placeholder="picdock"
                  :disabled="lockedBucketPrefix"
                  required
                />
              </label>
            </div>

            <label class="field">
              <span class="field-label">路径前缀（可选）</span>
              <input
                v-model="form.config.prefix"
                class="input"
                placeholder="images/blog"
                :disabled="lockedBucketPrefix"
              />
              <span v-if="lockedBucketPrefix" class="field-help">
                该存储下已有图片记录，Bucket 与路径前缀已锁定以保护历史直链。
              </span>
            </label>

            <div class="form-grid-2">
              <label class="field">
                <span class="field-label">{{ kindHints.akLabel }}</span>
                <input
                  v-model="form.config.access_key"
                  class="input"
                  :placeholder="editing ? '留空保留原密钥' : kindHints.akLabel"
                  :required="!editing"
                  autocomplete="off"
                />
              </label>
              <label class="field">
                <span class="field-label">{{ kindHints.skLabel }}</span>
                <input
                  :key="'obj-secret-' + form.kind"
                  v-model="form.config.secret_key"
                  class="input"
                  type="password"
                  :name="'storage_secret_' + form.kind"
                  :placeholder="editing ? '留空保留原密钥' : kindHints.skLabel"
                  :required="!editing"
                  autocomplete="new-password"
                  data-1p-ignore="true"
                  data-lpignore="true"
                  data-form-type="other"
                />
              </label>
            </div>

            <label class="field">
              <span class="field-label">公开访问域名（可选）</span>
              <input
                v-model="form.config.public_url"
                class="input"
                placeholder="https://cdn.example.com"
              />
              <span class="field-help">
                留空则由服务端代理读取，适合私有 Bucket（消耗服务器带宽）；填写后 <code>/i/{file}</code> 会重定向至该域名（需指向 Bucket 根路径且允许公开读取）。
              </span>
            </label>

            <label v-if="form.kind === 's3'" class="inline-check">
              <input v-model="form.config.path_style" type="checkbox" />
              <span>使用 Path-style 访问</span>
            </label>
          </template>
          <p v-else class="field-help">
            本地磁盘文件保存在挂载目录 <code>./data/uploads/&lt;storage-id&gt;/</code> 下，按实例隔离。
          </p>

          <div class="field">
            <label class="inline-check">
              <input v-model="form.config.quota_enabled" type="checkbox" />
              <span>开启额度保护（推荐用于 Cloudflare R2）</span>
            </label>
            <div v-if="form.config.quota_enabled" class="form-grid-2">
              <label class="field">
                <span class="field-label">存储总量上限（GB）</span>
                <input
                  v-model.number="quotaStorageGB"
                  class="input"
                  type="number"
                  min="0.01"
                  step="any"
                  required
                />
              </label>
              <label class="field">
                <span class="field-label">本月上传对象上限</span>
                <input
                  v-model.number="quotaMonthlyUploadObjects"
                  class="input"
                  type="number"
                  min="0"
                  step="1"
                />
              </label>
            </div>
            <span class="field-help">
              达到上限后 PicDock 会停止新上传和迁移。用量按 PicDock 记录在自然月内统计；不能覆盖在对象存储控制台手动上传的文件或外部直链读取请求。建议保留 10% 免费额度作为安全余量。
            </span>
          </div>
        </div>

        <div class="modal-foot">
          <button
            v-if="form.kind !== 'local'"
            type="button"
            class="btn btn-secondary"
            style="margin-right: auto"
            :disabled="testingConfig || busy"
            @click="testUnsaved"
          >
            <LoaderCircle v-if="testingConfig" :size="14" class="spin" />
            测试连接
          </button>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="showForm = false">
            取消
          </button>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            <LoaderCircle v-if="busy" :size="14" class="spin" />
            {{ editing ? "保存修改" : "添加存储" }}
          </button>
        </div>
      </form>
    </section>
  </div>

  <!-- Migrate modal -->
  <div v-if="migrateSource" class="modal-backdrop" @click.self="!migrating && (migrateSource = null)">
    <section class="modal modal-sm" role="dialog" aria-modal="true" aria-label="迁移图片">
      <div class="modal-head">
        <h2>从「{{ migrateSource.name }}」迁移图片</h2>
        <button type="button" class="btn-icon" :disabled="migrating" aria-label="关闭迁移" @click="migrateSource = null">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <p class="muted" style="font-size: 13px">
          将把源存储中的 {{ migrateTotal }} 张图片（含回收站）逐批复制到目标存储。每批最多同时迁移 4 张，单张图片会在目标写入并切换元数据成功后再清理源文件。对外直链保持不变。
        </p>
        <label class="field">
          <span class="field-label">目标存储</span>
          <select v-model="migrateTargetId" class="input" :disabled="migrating">
            <option v-for="t in migrateTargets" :key="t.id" :value="t.id">
              {{ t.name }}（{{ KIND_LABELS[t.kind] || t.kind }}）
            </option>
          </select>
        </label>
        <div v-if="migrating || migrateDone > 0" class="field">
          <div style="display: flex; justify-content: space-between; font-size: 12px" class="muted">
            <span>迁移进度</span>
            <span>{{ migrateDone }} / {{ migrateTotal }}</span>
          </div>
          <div class="progress-bar wide">
            <div :style="{ width: migrateTotal ? Math.min(100, Math.round((migrateDone / migrateTotal) * 100)) + '%' : '0%' }"></div>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <button type="button" class="btn btn-secondary" :disabled="migrating" @click="migrateSource = null">
          取消
        </button>
        <button type="button" class="btn btn-primary" :disabled="migrating || !migrateTargetId" @click="runMigrate">
          <LoaderCircle v-if="migrating" :size="14" class="spin" />
          {{ migrating ? "迁移中…" : "开始迁移" }}
        </button>
      </div>
    </section>
  </div>
</template>
