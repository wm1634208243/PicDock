<script setup>
import { computed, ref } from "vue";
import { ArrowUpRight, Copy, ExternalLink } from "@lucide/vue";
import { tryCopy } from "../lib/api.js";

const props = defineProps({
  publicUrl: { type: String, required: true },
  storages: { type: Array, required: true },
});
const emit = defineEmits(["navigate", "notify"]);

const pickedStorageId = ref("");

const curlExample = computed(() => {
  const extra = pickedStorageId.value
    ? ` \\\n  -F 'storage_id=${pickedStorageId.value}'`
    : "";
  return `curl -X POST '${props.publicUrl}/api/upload' \\\n  -H 'Authorization: Bearer YOUR_TOKEN' \\\n  -F 'file=@photo.png'${extra}`;
});

async function copyText(label, value) {
  if (await tryCopy(value)) {
    emit("notify", `已复制 ${label}`);
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>接入指南</h1>
      <p>使用 PicGo 插件，或通过 HTTP 接口把 PicDock 接入你的写作与自动化工作流。</p>
    </div>
  </div>

  <section class="card guide-card">
    <h2>连接 PicGo（桌面端 / Core）</h2>
    <p class="muted" style="font-size: 13.5px">
      在仓库下载 <code>picgo-plugin-picdock</code> 文件夹，在 PicGo「插件设置 → 导入本地插件」中导入，或在图床设置里选择 PicDock。
    </p>
    <div class="config-row">
      <span><strong>Server URL</strong></span>
      <div style="display: inline-flex; align-items: center; gap: 6px">
        <code>{{ publicUrl }}</code>
        <button
          type="button"
          class="btn-icon"
          aria-label="复制服务器地址"
          @click="copyText('Server URL', publicUrl)"
        >
          <Copy :size="15" />
        </button>
      </div>
    </div>
    <div class="config-row">
      <span><strong>Token</strong></span>
      <button type="button" class="btn-link" @click="$emit('navigate', 'tokens')">
        前往上传凭证创建并复制 <ArrowUpRight :size="14" />
      </button>
    </div>
    <div class="config-row">
      <span><strong>Storage ID（可选）</strong></span>
      <div style="display: inline-flex; flex-wrap: wrap; align-items: center; gap: 8px">
        <select v-model="pickedStorageId" class="select">
          <option value="">留空（跟随默认或凭证绑定存储）</option>
          <option v-for="s in storages" :key="s.id" :value="s.id">
            {{ s.name }}
          </option>
        </select>
        <button
          v-if="pickedStorageId"
          type="button"
          class="btn btn-secondary btn-sm"
          @click="copyText('Storage ID', pickedStorageId)"
        >
          <Copy :size="13" />复制 ID
        </button>
      </div>
    </div>
    <div>
      <a
        class="btn-link"
        href="https://github.com/wm1634208243/PicDock"
        target="_blank"
        rel="noopener noreferrer"
      >
        查看项目仓库与完整文档 <ExternalLink :size="14" />
      </a>
    </div>
  </section>

  <section class="card guide-card">
    <h2>HTTP 上传接口</h2>
    <p class="muted" style="font-size: 13.5px">
      发送 <code>multipart/form-data</code> 请求至 <code>/api/upload</code>，支持可选字段 <code>storage_id</code>、<code>album_id</code>、<code>alt</code>、<code>tags</code> 与 <code>force=1</code>（跳过重复复用）。
    </p>
    <div class="code-block">
      <button
        type="button"
        class="btn-icon"
        aria-label="复制 curl 示例"
        @click="copyText('curl 示例', curlExample)"
      >
        <Copy :size="15" />
      </button>
      <pre>{{ curlExample }}</pre>
    </div>
  </section>
</template>
