<script setup>
import { computed, reactive, ref, watch } from "vue";
import {
  Download,
  KeyRound,
  LoaderCircle,
  Package,
  Pencil,
  Plus,
  Save,
  SlidersHorizontal,
  Trash2,
  Upload,
} from "@lucide/vue";
import { api, formatBytes, formatDate } from "../lib/api.js";
import {
  CONTROL_SHAPE_OPTIONS,
  customSkins,
  downloadSkinTemplate,
  exportSkinJson,
  exportSkinZipUrl,
  GALLERY_LAYOUT_OPTIONS,
  LAYOUT_OPTIONS,
  NAV_STYLE_OPTIONS,
  prefs,
  setPref,
  skinSwatches,
  THEME_OPTIONS,
} from "../lib/prefs.js";

const GALLERY_LAYOUT_LABELS = Object.fromEntries(GALLERY_LAYOUT_OPTIONS.map((o) => [o.id, o.label]));
const NAV_STYLE_LABELS = Object.fromEntries(NAV_STYLE_OPTIONS.map((o) => [o.id, o.label]));
const CONTROL_SHAPE_LABELS = Object.fromEntries(CONTROL_SHAPE_OPTIONS.map((o) => [o.id, o.label]));

const props = defineProps({
  username: { type: String, default: "admin" },
  serverSettings: { type: Object, required: true },
});
const emit = defineEmits([
  "settings-updated",
  "open-password",
  "open-studio",
  "open-docs",
  "delete-skin",
  "notify",
]);

const sysInfo = ref(null);
const saving = ref(false);
const form = reactive({
  trash_retention_days: 30,
  dedupe_mode: "off",
  hotlink_allowlist: "",
  custom_copy_template: "![{alt}]({url})",
  strip_exif: true,
});

watch(
  () => props.serverSettings,
  (val) => {
    if (!val) return;
    form.trash_retention_days = val.trash_retention_days ?? 30;
    form.dedupe_mode = val.dedupe_mode || "off";
    form.hotlink_allowlist = val.hotlink_allowlist || "";
    form.custom_copy_template = val.custom_copy_template || "![{alt}]({url})";
    form.strip_exif = val.strip_exif !== false;
  },
  { immediate: true, deep: true },
);

async function loadInfo() {
  try {
    sysInfo.value = await api("system/info");
  } catch {
    /* ignore */
  }
}

loadInfo();

const diskPercent = computed(() => {
  if (!sysInfo.value?.disk_total_bytes) return 0;
  const used = sysInfo.value.disk_total_bytes - sysInfo.value.disk_free_bytes;
  return Math.min(100, Math.round((used / sysInfo.value.disk_total_bytes) * 100));
});

async function saveServerSettings() {
  saving.value = true;
  try {
    const data = await api("settings", {
      trash_retention_days: Number(form.trash_retention_days),
      dedupe_mode: form.dedupe_mode,
      hotlink_allowlist: form.hotlink_allowlist,
      custom_copy_template: form.custom_copy_template,
      strip_exif: Boolean(form.strip_exif),
    });
    emit("settings-updated", data);
    emit("notify", "服务端设置已保存");
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="page-header">
    <div>
      <h1>系统设置</h1>
      <p>集中管理本机界面偏好、服务端策略、空间诊断与账号安全。</p>
    </div>
  </div>

  <div class="settings-grid">
    <section class="card settings-card">
      <h2>界面与上传偏好（保存在当前浏览器）</h2>
      <div class="field">
        <div class="setting-info">
          <strong>界面皮肤</strong>
          <span>5 套内置皮肤各具独立排版、导航形态与视觉风格（杂志风顶置报刊导航、浅色产品悬浮圆角侧栏、深色工作台非对称摄影墙、紧凑后台高密度行表、照片优先毛玻璃拼图墙），支持跟随系统。</span>
        </div>
        <div class="skin-grid" role="radiogroup" aria-label="界面皮肤" style="margin-top: 8px">
          <button
            v-for="opt in THEME_OPTIONS"
            :key="opt.id"
            type="button"
            role="radio"
            class="skin-card"
            :aria-checked="prefs.theme === opt.id"
            :class="{ active: prefs.theme === opt.id }"
            @click="setPref('theme', opt.id)"
          >
            <div class="skin-swatches" aria-hidden="true">
              <span v-for="(color, idx) in opt.swatches" :key="idx" :style="{ background: color }"></span>
            </div>
            <strong>{{ opt.label }}</strong>
            <small>{{ opt.desc }}</small>
          </button>
        </div>
      </div>

      <div class="field" style="padding-top: 12px; border-top: 1px solid var(--border)">
        <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
          <div class="setting-info">
            <strong>自定义后台皮肤与主题包</strong>
            <span>支持调整布局/字体/密度/毛玻璃质感、上传 <code>.zip</code> 皮肤包（清单、CSS、预览图、壁纸与字体）或从 GitHub 安装（<button type="button" class="btn-link" style="padding: 0; font-size: 12px" @click="$emit('open-docs', 'theme-docs')">查看开发文档</button>）。</span>
          </div>
          <div class="toolbar-group">
            <button type="button" class="btn btn-primary btn-sm" @click="$emit('open-studio', null, 'studio')">
              <Plus :size="14" />新建主题
            </button>
            <button type="button" class="btn btn-secondary btn-sm" @click="$emit('open-studio', null, 'import')">
              <Upload :size="14" />安装主题包
            </button>
            <button type="button" class="btn btn-ghost btn-sm" @click="downloadSkinTemplate">
              <Download :size="14" />v2 清单模板
            </button>
          </div>
        </div>
        <div v-if="customSkins.length" class="theme-pack-grid" style="margin-top: 10px">
          <article
            v-for="skin in customSkins"
            :key="skin.id"
            class="theme-pack-card"
            :class="{ active: prefs.theme === skin.id }"
          >
            <div class="theme-pack-preview">
              <img v-if="skin.preview" :src="skin.preview" :alt="skin.name + ' 预览'" />
              <div
                v-else
                class="theme-pack-mockup"
                :class="{ 'is-topbar': skin.layout === 'topbar' }"
                :style="{ background: skinSwatches(skin)[0] }"
              >
                <div
                  class="theme-pack-mockup-nav"
                  :style="{ background: skinSwatches(skin)[3] }"
                ></div>
                <div
                  class="theme-pack-mockup-body"
                  :style="{ background: skinSwatches(skin)[1] }"
                >
                  <div
                    class="theme-pack-mockup-bar"
                    :style="{ background: skinSwatches(skin)[2] }"
                  ></div>
                  <div class="theme-pack-mockup-chips">
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                    <span :style="{ background: skinSwatches(skin)[2] }"></span>
                  </div>
                </div>
              </div>
            </div>
            <div class="theme-pack-body">
              <div class="theme-pack-title-row">
                <strong>{{ skin.name }}</strong>
                <span v-if="skin.version" class="badge mono">v{{ skin.version }}</span>
              </div>
              <small class="muted" style="font-size: 11.5px; line-height: 1.35">
                {{ skin.description || (skin.mode === 'dark' ? '深色自定义主题' : '浅色自定义主题') }}
              </small>
              <div class="theme-pack-meta">
                <span v-if="skin.author">{{ skin.author }}</span>
                <span class="badge">{{ skin.layout === 'topbar' ? '顶栏' : '侧栏' }}</span>
                <span v-if="skin.gallery_layout && skin.gallery_layout !== 'grid'" class="badge badge-accent">{{ GALLERY_LAYOUT_LABELS[skin.gallery_layout] || skin.gallery_layout }}</span>
                <span v-if="skin.nav_style && skin.nav_style !== 'default'" class="badge">{{ NAV_STYLE_LABELS[skin.nav_style] || skin.nav_style }}</span>
                <span v-if="skin.control_shape && skin.control_shape !== 'default'" class="badge">{{ CONTROL_SHAPE_LABELS[skin.control_shape] || skin.control_shape }}</span>
                <span v-if="skin.surface_style === 'glass'" class="badge badge-accent">毛玻璃</span>
                <span v-if="skin.font && skin.font !== 'sans'" class="badge">{{ skin.font === 'serif' ? '衬线' : '等宽' }}</span>
                <span v-if="skin.has_assets" class="badge">资源包</span>
              </div>
              <div class="theme-pack-actions">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="setPref('theme', skin.id)"
                >
                  {{ prefs.theme === skin.id ? "使用中" : "启用" }}
                </button>
                <button
                  v-if="skin.config_schema && skin.config_schema.length"
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'配置主题 ' + skin.name"
                  title="主题选项"
                  @click="$emit('open-studio', skin, 'config')"
                >
                  <SlidersHorizontal :size="13" />
                </button>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'编辑皮肤 ' + skin.name"
                  title="编辑"
                  @click="$emit('open-studio', skin, 'studio')"
                >
                  <Pencil :size="13" />
                </button>
                <a
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :href="exportSkinZipUrl(skin.id)"
                  :download="skin.id + '.picdock-theme.zip'"
                  :aria-label="'导出主题包 ' + skin.name"
                  title="导出 .zip 主题包"
                >
                  <Package :size="13" />
                </a>
                <button
                  type="button"
                  class="btn-icon"
                  style="width: 26px; height: 26px"
                  :aria-label="'导出皮肤 ' + skin.name"
                  title="导出 JSON 清单"
                  @click="exportSkinJson(skin)"
                >
                  <Download :size="13" />
                </button>
                <button
                  type="button"
                  class="btn-icon danger"
                  style="width: 26px; height: 26px; margin-left: auto"
                  :aria-label="'删除皮肤 ' + skin.name"
                  title="删除"
                  @click="$emit('delete-skin', skin)"
                >
                  <Trash2 :size="13" />
                </button>
              </div>
            </div>
          </article>
        </div>
        <p v-else class="field-help" style="margin-top: 4px">
          尚未创建或安装自定义主题。点击上方「新建主题」可实时调整布局/字体/质感/配色，或「安装主题包」上传 <code>.zip</code> / <code>.json</code>。
        </p>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>内置皮肤导航布局</strong>
          <span>切换左侧边栏或顶部横栏导航（仅对内置皮肤生效，自定义主题使用自身布局设置）。</span>
        </div>
        <div class="segmented" role="group" aria-label="导航布局设置">
          <button
            v-for="opt in LAYOUT_OPTIONS"
            :key="opt.id"
            type="button"
            :class="{ active: prefs.layout === opt.id }"
            @click="setPref('layout', opt.id)"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>默认图库视图</strong>
          <span>与主题独立，随时可在图片库工具栏切换。</span>
        </div>
        <div class="segmented">
          <button type="button" :class="{ active: prefs.viewMode === 'grid' }" @click="setPref('viewMode', 'grid')">网格</button>
          <button type="button" :class="{ active: prefs.viewMode === 'table' }" @click="setPref('viewMode', 'table')">列表</button>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>上传后自动复制</strong>
          <span>控制上传完成后的剪贴板行为及默认格式。</span>
        </div>
        <div class="toolbar-group">
          <select class="select" :value="prefs.autoCopyMode" @change="setPref('autoCopyMode', $event.target.value)">
            <option value="all">上传后自动复制</option>
            <option value="single">仅单张时复制</option>
            <option value="off">关闭自动复制</option>
          </select>
          <select class="select" :value="prefs.autoCopyFormat" @change="setPref('autoCopyFormat', $event.target.value)">
            <option value="url">直链 URL</option>
            <option value="markdown">Markdown</option>
            <option value="html">HTML &lt;img&gt;</option>
            <option value="bbcode">BBCode</option>
            <option value="custom">自定义模板</option>
          </select>
        </div>
      </div>

      <div class="setting-row">
        <div class="setting-info">
          <strong>浏览器端自动转为 WebP</strong>
          <span>上传 JPEG/PNG 前在本地转换（GIF 动图不受影响；若转换后变大则保留原图）。</span>
        </div>
        <div class="toolbar-group">
          <label class="inline-check">
            <input type="checkbox" :checked="prefs.autoWebP" @change="setPref('autoWebP', $event.target.checked)" />
            <span>启用</span>
          </label>
          <span class="muted" style="font-size: 12px">质量 {{ prefs.webpQuality }}%</span>
          <input
            type="range"
            min="50"
            max="95"
            step="1"
            :value="prefs.webpQuality"
            @input="setPref('webpQuality', Number($event.target.value))"
          />
        </div>
      </div>
    </section>

    <form class="card settings-card" @submit.prevent="saveServerSettings">
      <h2>服务端策略（保存在 PostgreSQL）</h2>
      <div class="form-grid-2">
        <label class="field">
          <span class="field-label">回收站自动清空周期</span>
          <select v-model.number="form.trash_retention_days" class="input">
            <option :value="0">永不自动清空</option>
            <option :value="1">1 天后物理删除</option>
            <option :value="7">7 天后物理删除</option>
            <option :value="30">30 天后物理删除</option>
            <option :value="90">90 天后物理删除</option>
            <option :value="180">180 天后物理删除</option>
            <option :value="365">365 天后物理删除</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">SHA-256 重复图片策略</span>
          <select v-model="form.dedupe_mode" class="input">
            <option value="off">允许重复保存</option>
            <option value="reuse">自动复用已有图片（秒传）</option>
          </select>
        </label>
      </div>
      <label class="field">
        <span class="field-label">自定义复制模板</span>
        <input v-model="form.custom_copy_template" class="input mono" placeholder="![{alt}]({url})" maxlength="500" />
        <span class="field-help">支持变量：<code>{url}</code>、<code>{name}</code>、<code>{alt}</code>。</span>
      </label>
      <label class="field">
        <span class="field-label">防盗链 Referer 白名单（可选）</span>
        <textarea
          v-model="form.hotlink_allowlist"
          class="textarea"
          placeholder="留空表示允许所有来源。多个域名用逗号或换行分隔，支持通配符，例如：&#10;example.com&#10;*.blog.com"
        ></textarea>
        <span class="field-help">空 Referer（如浏览器直接打开直链）默认放行；本站点 <code>PUBLIC_URL</code> 域名始终放行。</span>
      </label>
      <div class="setting-row" style="padding: 8px 0">
        <div class="setting-info">
          <strong>上传时自动清除 JPEG EXIF/GPS 隐私元数据</strong>
          <span>无损剥离手机照片中的 GPS 经纬度、相机型号与拍摄信息，同时自动保留方向（Orientation）标签避免竖拍照片倒转。</span>
        </div>
        <label class="inline-check">
          <input v-model="form.strip_exif" type="checkbox" />
          <span>{{ form.strip_exif ? "已开启" : "已关闭" }}</span>
        </label>
      </div>
      <div>
        <button type="submit" class="btn btn-primary" :disabled="saving">
          <LoaderCircle v-if="saving" :size="15" class="spin" />
          <Save v-else :size="15" />
          保存服务端策略
        </button>
      </div>
    </form>

    <section class="card settings-card">
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap">
        <h2>系统状态与诊断</h2>
        <a class="btn btn-secondary btn-sm" href="/api/system/export" download="picdock-metadata-backup.json">
          <Download :size="14" />导出元数据备份（JSON）
        </a>
      </div>
      <div v-if="sysInfo" class="stats-grid">
        <div class="card stat-card"><span>活跃图片</span><strong>{{ sysInfo.active_images }}</strong></div>
        <div class="card stat-card"><span>图库占用</span><strong>{{ formatBytes(sysInfo.active_bytes) }}</strong></div>
        <div class="card stat-card"><span>回收站</span><strong>{{ sysInfo.trash_images }}（{{ formatBytes(sysInfo.trash_bytes) }}）</strong></div>
        <div class="card stat-card"><span>相册 / 存储 / 凭证</span><strong>{{ sysInfo.album_count }} / {{ sysInfo.storage_count }} / {{ sysInfo.token_count }}</strong></div>
      </div>
      <dl v-if="sysInfo" class="kv-list">
        <div><dt>版本</dt><dd>v{{ sysInfo.version }}</dd></div>
        <div><dt>对外地址（PUBLIC_URL）</dt><dd class="mono">{{ sysInfo.public_url }}</dd></div>
        <div><dt>单文件上传上限</dt><dd>{{ sysInfo.max_upload_mb }} MB</dd></div>
        <div><dt>上次后台清理时间</dt><dd>{{ formatDate(sysInfo.last_cleanup_at, "尚未执行") }}</dd></div>
        <div v-if="sysInfo.disk_total_bytes">
          <dt>本地挂载盘剩余空间</dt>
          <dd>{{ formatBytes(sysInfo.disk_free_bytes) }} / {{ formatBytes(sysInfo.disk_total_bytes) }}（已用 {{ diskPercent }}%）</dd>
        </div>
      </dl>
      <div v-if="sysInfo?.disk_total_bytes" class="progress-bar wide">
        <div :style="{ width: diskPercent + '%' }"></div>
      </div>
    </section>

    <section class="card settings-card">
      <h2>账号安全</h2>
      <div class="setting-row">
        <div class="setting-info">
          <strong>当前管理员：{{ username }}</strong>
          <span>修改密码后，其他设备上的登录会话将立即失效。</span>
        </div>
        <button type="button" class="btn btn-secondary" @click="$emit('open-password')">
          <KeyRound :size="15" />修改密码
        </button>
      </div>
    </section>
  </div>
</template>
