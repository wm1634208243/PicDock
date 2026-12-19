<script setup>
import { computed, ref, watch } from "vue";
import {
  ArrowUpRight,
  BookOpen,
  Code2,
  Copy,
  Download,
  LoaderCircle,
  Plug,
} from "@lucide/vue";
import { tryCopy } from "../lib/api.js";
import { downloadSkinTemplate } from "../lib/prefs.js";

const props = defineProps({
  publicUrl: { type: String, required: true },
  storages: { type: Array, required: true },
  initialTab: { type: String, default: "connect" },
});
const emit = defineEmits(["navigate", "notify", "clear-initial-tab"]);

const tab = ref(props.initialTab || "connect");
const pickedStorageId = ref("");
const snippetLang = ref("curl");

const docLang = ref("zh");
const docLoading = ref(false);
const docError = ref("");
const docCache = ref({ zh: "", en: "" });

watch(
  () => props.initialTab,
  (val) => {
    if (val && ["connect", "api", "theme-docs"].includes(val)) {
      tab.value = val;
      emit("clear-initial-tab");
    }
  },
);

watch(
  [tab, docLang],
  async ([currentTab, lang]) => {
    if (currentTab !== "theme-docs") return;
    if (docCache.value[lang]) return;
    docLoading.value = true;
    docError.value = "";
    try {
      const res = await fetch(`/api/docs/theme-development?lang=${lang}`, {
        credentials: "same-origin",
      });
      const json = await res.json();
      if (!res.ok || !json.success) {
        throw new Error(json.error?.message || "加载文档失败");
      }
      docCache.value = { ...docCache.value, [lang]: json.data.content };
    } catch (error) {
      docError.value = error.message;
    } finally {
      docLoading.value = false;
    }
  },
  { immediate: true },
);

const uploadSnippet = computed(() => {
  const url = `${props.publicUrl}/api/upload`;
  const sid = pickedStorageId.value;
  if (snippetLang.value === "js") {
    return `const form = new FormData();
form.append("file", fileInput.files[0]);${sid ? `\nform.append("storage_id", "${sid}");` : ""}

const res = await fetch("${url}", {
  method: "POST",
  headers: { Authorization: "Bearer YOUR_TOKEN" },
  body: form,
});
const result = await res.json();
console.log(result.data.url);`;
  }
  if (snippetLang.value === "python") {
    return `import requests

resp = requests.post(
    "${url}",
    headers={"Authorization": "Bearer YOUR_TOKEN"},
    files={"file": open("photo.png", "rb")},${sid ? `\n    data={"storage_id": "${sid}"},` : ""}
)
print(resp.json()["data"]["url"])`;
  }
  const extra = sid ? ` \\\n  -F 'storage_id=${sid}'` : "";
  return `curl -X POST '${url}' \\\n  -H 'Authorization: Bearer YOUR_TOKEN' \\\n  -F 'file=@photo.png'${extra}`;
});

async function copyText(label, value) {
  if (await tryCopy(value)) {
    emit("notify", `已复制 ${label}`);
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

// Lightweight safe Markdown block parser (zero v-html / zero XSS risk).
function parseInline(text) {
  const parts = [];
  const regex = /(`[^`]+`|\*\*[^*]+\*\*)/g;
  let last = 0;
  let match;
  while ((match = regex.exec(text)) !== null) {
    if (match.index > last) {
      parts.push({ type: "text", text: text.slice(last, match.index) });
    }
    const token = match[0];
    if (token.startsWith("`")) {
      parts.push({ type: "code", text: token.slice(1, -1) });
    } else {
      parts.push({ type: "strong", text: token.slice(2, -2) });
    }
    last = match.index + token.length;
  }
  if (last < text.length) {
    parts.push({ type: "text", text: text.slice(last) });
  }
  return parts;
}

function splitTableRow(line) {
  return line
    .trim()
    .replace(/^\|/, "")
    .replace(/\|$/, "")
    .split("|")
    .map((cell) => cell.trim());
}

const docBlocks = computed(() => {
  const md = docCache.value[docLang.value] || "";
  if (!md) return [];
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const blocks = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) {
      i++;
      continue;
    }
    if (line.trim().startsWith("```")) {
      const lang = line.trim().slice(3).trim();
      const codeLines = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      blocks.push({ type: "code", lang, text: codeLines.join("\n") });
      continue;
    }
    if (/^---+$/.test(line.trim())) {
      blocks.push({ type: "hr" });
      i++;
      continue;
    }
    const heading = line.match(/^(#{1,4})\s+(.*)$/);
    if (heading) {
      blocks.push({
        type: "heading",
        level: heading[1].length,
        inlines: parseInline(heading[2].trim()),
      });
      i++;
      continue;
    }
    if (line.trim().startsWith(">")) {
      const quoteLines = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ""));
        i++;
      }
      blocks.push({
        type: "quote",
        inlines: parseInline(quoteLines.join(" ")),
      });
      continue;
    }
    if (
      line.trim().startsWith("|") &&
      i + 1 < lines.length &&
      /^\|[\s:|-]+\|/.test(lines[i + 1].trim())
    ) {
      const headers = splitTableRow(line);
      i += 2;
      const rows = [];
      while (i < lines.length && lines[i].trim().startsWith("|")) {
        rows.push(splitTableRow(lines[i]).map((cell) => parseInline(cell)));
        i++;
      }
      blocks.push({
        type: "table",
        headers: headers.map((h) => parseInline(h)),
        rows,
      });
      continue;
    }
    if (/^\s*[-*]\s+/.test(line)) {
      const items = [];
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
        items.push(parseInline(lines[i].replace(/^\s*[-*]\s+/, "")));
        i++;
      }
      blocks.push({ type: "list", items });
      continue;
    }
    const para = [];
    while (
      i < lines.length &&
      lines[i].trim() &&
      !lines[i].trim().startsWith("```") &&
      !lines[i].trim().startsWith("#") &&
      !lines[i].trim().startsWith(">") &&
      !/^\s*[-*]\s+/.test(lines[i]) &&
      !lines[i].trim().startsWith("|") &&
      !/^---+$/.test(lines[i].trim())
    ) {
      para.push(lines[i].trim());
      i++;
    }
    blocks.push({ type: "paragraph", inlines: parseInline(para.join(" ")) });
  }
  return blocks;
});

const apiGroups = [
  {
    title: "公开画廊只读接口（无需登录，受「公开画廊」开关控制）",
    rows: [
      ["GET", "/api/public/site", "读取公开画廊开关、站点标题、副标题及当前激活主题配置"],
      ["GET", "/api/public/albums", "查询公开相册列表与封面缩略图"],
      ["GET", "/api/public/images", "分页查询公开图片（支持 page、page_size、album_id、q、format、sort）"],
    ],
  },
  {
    title: "上传与图片直链",
    rows: [
      ["POST", "/api/upload", "Bearer Token 上传（multipart/form-data：file，可选 storage_id / album_id / alt / tags / force=1）"],
      ["GET", "/i/{uuid}.{ext}", "读取原图（支持公开域名重定向、防盗链检查、回收站立即 404）"],
      ["GET", "/t/{uuid}.{ext}", "读取缩略图缓存（Web/画廊列表加速）"],
    ],
  },
  {
    title: "主题与插件接口（管理员会话）",
    rows: [
      ["GET", "/api/guide/picgo-plugin", "直接下载预填服务器地址的 picgo-plugin-picdock.zip"],
      ["GET", "/api/docs/theme-development", "读取内嵌的主题与皮肤包开发文档（?lang=zh|en）"],
      ["POST", "/api/skins/upload", "上传后台样式皮肤包（.zip / .json，上限 12 MB）"],
      ["POST", "/api/spa-themes/upload", "上传公开画廊 SPA 主题包（.zip，上限 32 MB）"],
      ["GET", "/api/spa-themes/template", "下载官方默认 SPA 主题开发模板（.zip）"],
    ],
  },
];
</script>

<template>
  <div class="page-header">
    <div>
      <h1>接入指南与开发文档</h1>
      <p>直接下载 PicGo 插件、复制上传示例代码，或在站内阅读完整 API 与主题/皮肤包开发文档。</p>
    </div>
  </div>

  <div class="segmented" role="tablist" aria-label="指南标签页" style="align-self: flex-start">
    <button type="button" role="tab" :class="{ active: tab === 'connect' }" @click="tab = 'connect'">
      <Plug :size="14" />PicGo 与上传接入
    </button>
    <button type="button" role="tab" :class="{ active: tab === 'api' }" @click="tab = 'api'">
      <Code2 :size="14" />API 参考
    </button>
    <button type="button" role="tab" :class="{ active: tab === 'theme-docs' }" @click="tab = 'theme-docs'">
      <BookOpen :size="14" />主题与皮肤开发文档
    </button>
  </div>

  <!-- Tab 1: PicGo & Upload -->
  <template v-if="tab === 'connect'">
    <section class="card guide-card">
      <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 12px">
        <div>
          <h2>连接 PicGo（桌面端 / Core）</h2>
          <p class="muted" style="font-size: 13px; margin-top: 4px">
            直接下载内置插件包（已自动附带当前 <code>PUBLIC_URL</code> 说明），解压后在 PicGo「插件设置 → 导入本地插件」中导入即可。
          </p>
        </div>
        <a
          class="btn btn-primary btn-sm"
          href="/api/guide/picgo-plugin"
          download="picgo-plugin-picdock.zip"
        >
          <Download :size="15" />下载 PicGo 插件 (.zip)
        </a>
      </div>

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

      <ol class="doc-steps">
        <li>点击上方按钮下载 <code>picgo-plugin-picdock.zip</code> 并解压出 <code>picgo-plugin-picdock</code> 文件夹。</li>
        <li>在 PicGo 桌面端打开「插件设置 → 导入本地插件」选择该文件夹（Core 用户可执行 <code>picgo install /path/to/picgo-plugin-picdock</code>）。</li>
        <li>进入「图床设置 → PicDock」，填入上方的 <strong>Server URL</strong> 与创建的 <strong>Token</strong> 并设为默认图床。</li>
      </ol>
    </section>

    <section class="card guide-card">
      <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
        <h2>HTTP 上传接口示例</h2>
        <div class="segmented" role="group" aria-label="示例代码语言">
          <button type="button" :class="{ active: snippetLang === 'curl' }" @click="snippetLang = 'curl'">cURL</button>
          <button type="button" :class="{ active: snippetLang === 'js' }" @click="snippetLang = 'js'">JavaScript</button>
          <button type="button" :class="{ active: snippetLang === 'python' }" @click="snippetLang = 'python'">Python</button>
        </div>
      </div>
      <p class="muted" style="font-size: 13px">
        发送 <code>multipart/form-data</code> 请求至 <code>/api/upload</code>，支持可选字段 <code>storage_id</code>、<code>album_id</code>、<code>alt</code>、<code>tags</code> 与 <code>force=1</code>（跳过重复复用）。
      </p>
      <div class="code-block">
        <button
          type="button"
          class="btn-icon"
          aria-label="复制上传示例"
          @click="copyText('上传示例代码', uploadSnippet)"
        >
          <Copy :size="15" />
        </button>
        <pre>{{ uploadSnippet }}</pre>
      </div>
    </section>
  </template>

  <!-- Tab 2: API Reference -->
  <template v-else-if="tab === 'api'">
    <section v-for="group in apiGroups" :key="group.title" class="card guide-card">
      <h2>{{ group.title }}</h2>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th style="width: 80px">方法</th>
              <th style="width: 260px">路径</th>
              <th>说明</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in group.rows" :key="row[1]">
              <td><span class="badge mono">{{ row[0] }}</span></td>
              <td class="mono" style="font-size: 12.5px">{{ row[1] }}</td>
              <td>{{ row[2] }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </template>

  <!-- Tab 3: Built-in Theme & SPA Pack Developer Docs -->
  <template v-else>
    <section class="card guide-card">
      <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
        <div class="segmented" role="group" aria-label="文档语言">
          <button type="button" :class="{ active: docLang === 'zh' }" @click="docLang = 'zh'">中文</button>
          <button type="button" :class="{ active: docLang === 'en' }" @click="docLang = 'en'">English</button>
        </div>
        <div class="toolbar-group">
          <a
            class="btn btn-secondary btn-sm"
            href="/api/spa-themes/template"
            download="my-spa-theme.picdock-spa.zip"
          >
            <Download :size="13" />SPA 主题模板 (.zip)
          </a>
          <button type="button" class="btn btn-secondary btn-sm" @click="downloadSkinTemplate">
            <Download :size="13" />后台皮肤模板 (.json)
          </button>
        </div>
      </div>

      <div v-if="docLoading" class="muted" style="padding: 20px 0; display: flex; align-items: center; gap: 8px">
        <LoaderCircle :size="16" class="spin" />正在加载内嵌文档…
      </div>
      <div v-else-if="docError" class="notice-banner" style="color: var(--danger)">
        {{ docError }}
      </div>
      <article v-else class="doc-content">
        <template v-for="(block, idx) in docBlocks" :key="idx">
          <h1 v-if="block.type === 'heading' && block.level === 1">
            <template v-for="(seg, sIdx) in block.inlines" :key="sIdx">
              <code v-if="seg.type === 'code'">{{ seg.text }}</code>
              <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
              <span v-else>{{ seg.text }}</span>
            </template>
          </h1>
          <h2 v-else-if="block.type === 'heading' && block.level === 2">
            <template v-for="(seg, sIdx) in block.inlines" :key="sIdx">
              <code v-if="seg.type === 'code'">{{ seg.text }}</code>
              <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
              <span v-else>{{ seg.text }}</span>
            </template>
          </h2>
          <h3 v-else-if="block.type === 'heading' && block.level >= 3">
            <template v-for="(seg, sIdx) in block.inlines" :key="sIdx">
              <code v-if="seg.type === 'code'">{{ seg.text }}</code>
              <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
              <span v-else>{{ seg.text }}</span>
            </template>
          </h3>
          <hr v-else-if="block.type === 'hr'" />
          <blockquote v-else-if="block.type === 'quote'">
            <template v-for="(seg, sIdx) in block.inlines" :key="sIdx">
              <code v-if="seg.type === 'code'">{{ seg.text }}</code>
              <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
              <span v-else>{{ seg.text }}</span>
            </template>
          </blockquote>
          <div v-else-if="block.type === 'code'" class="code-block">
            <button
              type="button"
              class="btn-icon"
              aria-label="复制代码"
              @click="copyText('代码片段', block.text)"
            >
              <Copy :size="14" />
            </button>
            <pre>{{ block.text }}</pre>
          </div>
          <div v-else-if="block.type === 'table'" class="table-wrap">
            <table class="data-table">
              <thead>
                <tr>
                  <th v-for="(h, hIdx) in block.headers" :key="hIdx">
                    <template v-for="(seg, sIdx) in h" :key="sIdx">
                      <code v-if="seg.type === 'code'">{{ seg.text }}</code>
                      <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
                      <span v-else>{{ seg.text }}</span>
                    </template>
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, rIdx) in block.rows" :key="rIdx">
                  <td v-for="(c, cIdx) in r" :key="cIdx">
                    <template v-for="(seg, sIdx) in c" :key="sIdx">
                      <code v-if="seg.type === 'code'">{{ seg.text }}</code>
                      <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
                      <span v-else>{{ seg.text }}</span>
                    </template>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <ul v-else-if="block.type === 'list'">
            <li v-for="(item, lIdx) in block.items" :key="lIdx">
              <template v-for="(seg, sIdx) in item" :key="sIdx">
                <code v-if="seg.type === 'code'">{{ seg.text }}</code>
                <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
                <span v-else>{{ seg.text }}</span>
              </template>
            </li>
          </ul>
          <p v-else>
            <template v-for="(seg, sIdx) in block.inlines" :key="sIdx">
              <code v-if="seg.type === 'code'">{{ seg.text }}</code>
              <strong v-else-if="seg.type === 'strong'">{{ seg.text }}</strong>
              <span v-else>{{ seg.text }}</span>
            </template>
          </p>
        </template>
      </article>
    </section>
  </template>
</template>
