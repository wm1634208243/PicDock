<script setup>
import { computed, ref } from "vue";
import {
  BarChart3,
  Copy,
  ExternalLink,
  HardDrive,
  LoaderCircle,
  RefreshCw,
  ShieldAlert,
  TrendingUp,
} from "@lucide/vue";
import { api, formatBytes, tryCopy } from "../lib/api.js";

const emit = defineEmits(["notify"]);

const days = ref(30);
const loading = ref(false);
const data = ref(null);
const hoveredViewIdx = ref(-1);
const hoveredUploadIdx = ref(-1);

const PERIOD_OPTIONS = [
  { value: 7, label: "近 7 天" },
  { value: 30, label: "近 30 天" },
  { value: 90, label: "近 90 天" },
];

async function load() {
  loading.value = true;
  try {
    data.value = await api("stats/overview", { days: days.value });
  } catch (error) {
    emit("notify", error.message, true);
  } finally {
    loading.value = false;
  }
}

load();

function setDays(next) {
  if (days.value === next) return;
  days.value = next;
  load();
}

const summary = computed(() => data.value?.summary || {});
const viewTrend = computed(() => data.value?.view_trend || []);
const uploadTrend = computed(() => data.value?.upload_trend || []);
const formats = computed(() => data.value?.formats || []);
const storages = computed(() => data.value?.storages || []);
const topViewed = computed(() => data.value?.top_viewed || []);
const topLargest = computed(() => data.value?.top_largest || []);
const topReferers = computed(() => data.value?.top_referers || []);

const maxDailyViews = computed(() =>
  Math.max(1, ...viewTrend.value.map((d) => (d.views || 0) + (d.live_views || 0))),
);
const maxDailyUploads = computed(() =>
  Math.max(1, ...uploadTrend.value.map((d) => d.count || 0)),
);
const totalFormatCount = computed(() =>
  Math.max(1, formats.value.reduce((s, f) => s + (f.count || 0), 0)),
);
const totalStorageBytes = computed(() =>
  Math.max(1, storages.value.reduce((s, st) => s + (st.bytes || 0), 0)),
);

const activeViewPoint = computed(() => {
  if (!viewTrend.value.length) return null;
  const idx = hoveredViewIdx.value >= 0 ? hoveredViewIdx.value : viewTrend.value.length - 1;
  return viewTrend.value[idx] || null;
});

const activeUploadPoint = computed(() => {
  if (!uploadTrend.value.length) return null;
  const idx = hoveredUploadIdx.value >= 0 ? hoveredUploadIdx.value : uploadTrend.value.length - 1;
  return uploadTrend.value[idx] || null;
});

function shortDay(day) {
  return day ? day.slice(5) : "";
}

function barHeight(val, max, maxPx = 110) {
  if (!val || !max) return 2;
  return Math.max(4, Math.round((val / max) * maxPx));
}

function pct(part, total) {
  if (!part || !total) return 0;
  return Math.max(2, Math.round((part / total) * 100));
}

async function copyLink(url) {
  if (await tryCopy(url)) {
    emit("notify", "已复制图片直链");
  } else {
    emit("notify", "复制失败，请手动复制", true);
  }
}

const KIND_LABELS = {
  local: "本地磁盘",
  minio: "MinIO",
  s3: "Amazon S3",
  oss: "阿里云 OSS",
  github: "GitHub",
  gitee: "Gitee",
};
</script>

<template>
  <div class="page-header">
    <div>
      <h1>数据统计</h1>
      <p>实时资产分布与轻量异步访问统计（内存聚合、每 30 秒自动刷盘，自动保留近 90 天记录）。</p>
    </div>
    <div class="toolbar-group">
      <div class="segmented" role="group" aria-label="统计周期">
        <button
          v-for="opt in PERIOD_OPTIONS"
          :key="opt.value"
          type="button"
          :class="{ active: days === opt.value }"
          @click="setDays(opt.value)"
        >
          {{ opt.label }}
        </button>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load">
        <LoaderCircle v-if="loading" :size="14" class="spin" />
        <RefreshCw v-else :size="14" />
        刷新
      </button>
    </div>
  </div>

  <div class="stats-grid">
    <div class="card stat-card">
      <span>活跃图片（含实况）</span>
      <strong>{{ summary.total_images ?? 0 }}</strong>
      <small class="muted" style="font-size: 11px">实况照片 {{ summary.live_photos ?? 0 }} 张</small>
    </div>
    <div class="card stat-card">
      <span>总占用空间</span>
      <strong>{{ formatBytes((summary.total_bytes || 0) + (summary.live_bytes || 0)) }}</strong>
      <small class="muted" style="font-size: 11px">回收站 {{ formatBytes(summary.trash_bytes || 0) }}</small>
    </div>
    <div class="card stat-card">
      <span>累计直链访问</span>
      <strong>{{ (summary.total_views ?? 0).toLocaleString() }}</strong>
      <small class="muted" style="font-size: 11px">今日 {{ (summary.today_views ?? 0).toLocaleString() }}</small>
    </div>
    <div class="card stat-card">
      <span>近 {{ days }} 天访问</span>
      <strong>{{ (summary.period_views ?? 0).toLocaleString() }}</strong>
      <small class="muted" style="font-size: 11px">实况播放 {{ (summary.period_live_views ?? 0).toLocaleString() }}</small>
    </div>
    <div class="card stat-card">
      <span>防盗链拦截</span>
      <strong>{{ (summary.period_blocked ?? 0).toLocaleString() }}</strong>
      <small class="muted" style="font-size: 11px">近 {{ days }} 天拦截</small>
    </div>
  </div>

  <!-- Trend charts -->
  <div class="stats-charts-grid">
    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2><TrendingUp :size="15" />每日访问趋势</h2>
        <span v-if="activeViewPoint" class="stats-hover-note mono">
          {{ activeViewPoint.day }} · 访问 {{ activeViewPoint.views }}
          <template v-if="activeViewPoint.live_views"> · 实况 {{ activeViewPoint.live_views }}</template>
          <template v-if="activeViewPoint.blocked"> · 拦截 {{ activeViewPoint.blocked }}</template>
        </span>
      </div>
      <div v-if="viewTrend.length" class="svg-chart-wrap">
        <svg class="svg-bar-chart" :viewBox="`0 0 ${viewTrend.length * 14} 130`" preserveAspectRatio="none" role="img" aria-label="每日访问趋势图">
          <g
            v-for="(pt, idx) in viewTrend"
            :key="pt.day"
            @mouseenter="hoveredViewIdx = idx"
            @mouseleave="hoveredViewIdx = -1"
          >
            <rect
              class="svg-bar-hit"
              :x="idx * 14"
              y="0"
              width="14"
              height="130"
            />
            <rect
              class="svg-bar"
              :class="{ active: hoveredViewIdx === idx }"
              :x="idx * 14 + 2"
              :y="122 - barHeight((pt.views || 0) + (pt.live_views || 0), maxDailyViews)"
              width="10"
              :height="barHeight((pt.views || 0) + (pt.live_views || 0), maxDailyViews)"
              rx="2"
            />
          </g>
        </svg>
        <div class="svg-chart-axis">
          <span>{{ shortDay(viewTrend[0]?.day) }}</span>
          <span>{{ shortDay(viewTrend[Math.floor(viewTrend.length / 2)]?.day) }}</span>
          <span>{{ shortDay(viewTrend[viewTrend.length - 1]?.day) }}</span>
        </div>
      </div>
    </section>

    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2><BarChart3 :size="15" />每日上传趋势</h2>
        <span v-if="activeUploadPoint" class="stats-hover-note mono">
          {{ activeUploadPoint.day }} · {{ activeUploadPoint.count }} 张 · {{ formatBytes(activeUploadPoint.bytes) }}
        </span>
      </div>
      <div v-if="uploadTrend.length" class="svg-chart-wrap">
        <svg class="svg-bar-chart" :viewBox="`0 0 ${uploadTrend.length * 14} 130`" preserveAspectRatio="none" role="img" aria-label="每日上传趋势图">
          <g
            v-for="(pt, idx) in uploadTrend"
            :key="pt.day"
            @mouseenter="hoveredUploadIdx = idx"
            @mouseleave="hoveredUploadIdx = -1"
          >
            <rect
              class="svg-bar-hit"
              :x="idx * 14"
              y="0"
              width="14"
              height="130"
            />
            <rect
              class="svg-bar svg-bar-upload"
              :class="{ active: hoveredUploadIdx === idx }"
              :x="idx * 14 + 2"
              :y="122 - barHeight(pt.count, maxDailyUploads)"
              width="10"
              :height="barHeight(pt.count, maxDailyUploads)"
              rx="2"
            />
          </g>
        </svg>
        <div class="svg-chart-axis">
          <span>{{ shortDay(uploadTrend[0]?.day) }}</span>
          <span>{{ shortDay(uploadTrend[Math.floor(uploadTrend.length / 2)]?.day) }}</span>
          <span>{{ shortDay(uploadTrend[uploadTrend.length - 1]?.day) }}</span>
        </div>
      </div>
    </section>
  </div>

  <!-- Distributions -->
  <div class="stats-charts-grid">
    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2>格式分布</h2>
        <span class="muted" style="font-size: 12px">活跃图片按格式统计</span>
      </div>
      <div v-if="formats.length" class="dist-list">
        <div v-for="f in formats" :key="f.format" class="dist-row">
          <div class="dist-row-head">
            <strong>{{ f.format }}</strong>
            <span class="muted mono">{{ f.count }} 张 · {{ formatBytes(f.bytes) }}</span>
          </div>
          <div class="progress-bar wide">
            <div :style="{ width: pct(f.count, totalFormatCount) + '%' }"></div>
          </div>
        </div>
      </div>
      <p v-else class="muted" style="font-size: 13px">暂无图片数据</p>
    </section>

    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2><HardDrive :size="15" />存储空间占用</h2>
        <span class="muted" style="font-size: 12px">含实况伴生视频体积</span>
      </div>
      <div v-if="storages.length" class="dist-list">
        <div v-for="st in storages" :key="st.id" class="dist-row">
          <div class="dist-row-head">
            <strong>{{ st.name }} <span class="badge">{{ KIND_LABELS[st.kind] || st.kind }}</span></strong>
            <span class="muted mono">{{ st.count }} 张 · {{ formatBytes(st.bytes) }}</span>
          </div>
          <div class="progress-bar wide">
            <div :style="{ width: pct(st.bytes, totalStorageBytes) + '%' }"></div>
          </div>
        </div>
      </div>
      <p v-else class="muted" style="font-size: 13px">暂无存储数据</p>
    </section>
  </div>

  <!-- Top rankings -->
  <div class="stats-charts-grid">
    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2>热门外链图片 Top 10</h2>
        <span class="muted" style="font-size: 12px">按累计访问次数</span>
      </div>
      <div v-if="topViewed.length" class="rank-list">
        <div v-for="(img, idx) in topViewed" :key="img.id" class="rank-item">
          <span class="rank-num mono">{{ idx + 1 }}</span>
          <img class="rank-thumb" :src="img.thumbnail_url" :alt="img.filename" loading="lazy" />
          <div class="rank-info">
            <div class="rank-title text-truncate" :title="img.filename">
              {{ img.filename }}
              <span v-if="img.is_live" class="badge badge-accent">LIVE</span>
            </div>
            <div class="rank-sub muted">{{ img.storage_name }} · {{ formatBytes(img.size) }}</div>
          </div>
          <strong class="rank-metric mono">{{ img.views.toLocaleString() }} 次</strong>
          <button type="button" class="btn-icon" style="width: 26px; height: 26px" aria-label="复制直链" title="复制直链" @click="copyLink(img.url)">
            <Copy :size="13" />
          </button>
          <a class="btn-icon" style="width: 26px; height: 26px" :href="img.url" target="_blank" rel="noopener noreferrer" aria-label="打开原图" title="打开原图">
            <ExternalLink :size="13" />
          </a>
        </div>
      </div>
      <p v-else class="muted" style="font-size: 13px">暂无直链访问记录（访问 /i/ 直链后将自动累计）</p>
    </section>

    <section class="card stats-panel">
      <div class="stats-panel-head">
        <h2>最大体积图片 Top 10</h2>
        <span class="muted" style="font-size: 12px">便于定位占空间文件</span>
      </div>
      <div v-if="topLargest.length" class="rank-list">
        <div v-for="(img, idx) in topLargest" :key="img.id" class="rank-item">
          <span class="rank-num mono">{{ idx + 1 }}</span>
          <img class="rank-thumb" :src="img.thumbnail_url" :alt="img.filename" loading="lazy" />
          <div class="rank-info">
            <div class="rank-title text-truncate" :title="img.filename">
              {{ img.filename }}
              <span v-if="img.is_live" class="badge badge-accent">LIVE</span>
            </div>
            <div class="rank-sub muted">{{ img.width }} × {{ img.height }} · {{ img.storage_name }}</div>
          </div>
          <strong class="rank-metric mono">{{ formatBytes(img.size) }}</strong>
          <a class="btn-icon" style="width: 26px; height: 26px" :href="img.url" target="_blank" rel="noopener noreferrer" aria-label="打开原图" title="打开原图">
            <ExternalLink :size="13" />
          </a>
        </div>
      </div>
      <p v-else class="muted" style="font-size: 13px">暂无图片数据</p>
    </section>
  </div>

  <!-- Top referers -->
  <section class="card stats-panel">
    <div class="stats-panel-head">
      <h2><ShieldAlert :size="15" />来源域名 Top 10（近 {{ days }} 天）</h2>
      <span class="muted" style="font-size: 12px">(direct) 表示直接打开直链或无 Referer</span>
    </div>
    <div v-if="topReferers.length" class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>来源域名</th>
            <th style="text-align: right">放行命中</th>
            <th style="text-align: right">防盗链拦截</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="ref in topReferers" :key="ref.host">
            <td class="mono">{{ ref.host }}</td>
            <td class="mono" style="text-align: right">{{ ref.hits.toLocaleString() }}</td>
            <td class="mono" style="text-align: right">
              <span v-if="ref.blocked > 0" class="badge badge-warn">{{ ref.blocked.toLocaleString() }}</span>
              <span v-else class="muted">0</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="muted" style="font-size: 13px">近 {{ days }} 天暂无外链访问记录</p>
  </section>
</template>
