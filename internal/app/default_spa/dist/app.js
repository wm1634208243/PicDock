const site = window.__PICDOCK_SITE__ || {};
const cfg = window.__PICDOCK_THEME_CONFIG__ || {};

const state = {
  layout: cfg.layout === "masonry" ? "masonry" : "grid",
  albumId: "",
  query: "",
  page: 1,
  pageSize: 24,
  total: 0,
  items: [],
  lightboxIndex: -1,
};

const $ = (id) => document.getElementById(id);

function showToast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => el.classList.add("hidden"), 2200);
}

function applyConfig() {
  if (cfg.accent && /^#[0-9a-fA-F]{6}$/.test(cfg.accent)) {
    document.documentElement.style.setProperty("--accent", cfg.accent);
  }
  const cols = Number(cfg.columns);
  if (cols >= 2 && cols <= 5) {
    document.documentElement.style.setProperty("--cols", String(cols));
  }
  const title = (cfg.hero_title || "").trim() || site.title || "PicDock 画廊";
  $("site-title").textContent = site.title || title;
  $("hero-title").textContent = title;
  $("hero-subtitle").textContent = site.subtitle || "";
  if (cfg.footer_note !== undefined) {
    $("footer-note").textContent = cfg.footer_note || "Powered by PicDock";
  }
  document.title = title;
  updateLayoutButtons();
}

function updateLayoutButtons() {
  const gallery = $("gallery");
  gallery.className = state.layout === "masonry" ? "gallery-masonry" : "gallery-grid";
  $("btn-grid").classList.toggle("active", state.layout === "grid");
  $("btn-masonry").classList.toggle("active", state.layout === "masonry");
}

function fmtBytes(n) {
  n = Number(n) || 0;
  if (n < 1024) return n + " B";
  if (n < 1048576) return (n / 1024).toFixed(1) + " KB";
  return (n / 1048576).toFixed(1) + " MB";
}

async function loadAlbums() {
  const res = await fetch("/api/public/albums");
  if (!res.ok) return;
  const json = await res.json();
  const albums = json.data || [];
  const tabs = $("album-tabs");
  tabs.innerHTML = "";
  const makeTab = (id, name, count) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "album-tab" + (state.albumId === id ? " active" : "");
    btn.textContent = name;
    if (count !== undefined) {
      const span = document.createElement("span");
      span.textContent = count;
      btn.appendChild(span);
    }
    btn.addEventListener("click", () => {
      state.albumId = id;
      state.page = 1;
      for (const el of tabs.querySelectorAll(".album-tab")) el.classList.remove("active");
      btn.classList.add("active");
      loadImages();
    });
    return btn;
  };
  if (albums.length > 0) {
    tabs.appendChild(makeTab("", "全部"));
    for (const a of albums) tabs.appendChild(makeTab(a.id, a.name, a.image_count));
  }
}

async function loadImages() {
  const params = new URLSearchParams({
    page: String(state.page),
    page_size: String(state.pageSize),
  });
  if (state.albumId) params.set("album_id", state.albumId);
  if (state.query) params.set("q", state.query);
  const res = await fetch("/api/public/images?" + params.toString());
  const gallery = $("gallery");
  const empty = $("empty");
  const pager = $("pager");
  if (!res.ok) {
    gallery.innerHTML = "";
    empty.classList.remove("hidden");
    $("empty-text").textContent = "公开画廊暂不可用";
    pager.classList.add("hidden");
    return;
  }
  const json = await res.json();
  state.items = json.data?.items || [];
  state.total = json.data?.total || 0;
  gallery.innerHTML = "";
  if (state.items.length === 0) {
    empty.classList.remove("hidden");
    $("empty-text").textContent = state.query ? "没有匹配的公开图片" : "暂无公开图片";
    pager.classList.add("hidden");
    return;
  }
  empty.classList.add("hidden");
  const showMeta = cfg.show_meta !== false;
  state.items.forEach((item, idx) => {
    const card = document.createElement("article");
    card.className = "card";
    const img = document.createElement("img");
    img.src = state.layout === "masonry" ? item.url : item.thumbnail_url || item.url;
    img.alt = item.alt || item.filename || "";
    img.loading = "lazy";
    card.appendChild(img);
    if (showMeta) {
      const meta = document.createElement("div");
      meta.className = "card-meta";
      const title = document.createElement("span");
      title.className = "card-title";
      title.textContent = item.alt || item.filename;
      const sub = document.createElement("span");
      sub.className = "card-sub";
      sub.textContent = item.width && item.height ? `${item.width}×${item.height}` : fmtBytes(item.size);
      meta.appendChild(title);
      meta.appendChild(sub);
      card.appendChild(meta);
    }
    card.addEventListener("click", () => openLightbox(idx));
    gallery.appendChild(card);
  });
  const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
  if (totalPages > 1) {
    pager.classList.remove("hidden");
    $("page-info").textContent = `第 ${state.page} / ${totalPages} 页 · 共 ${state.total} 张`;
    $("prev-page").disabled = state.page <= 1;
    $("next-page").disabled = state.page >= totalPages;
  } else {
    pager.classList.add("hidden");
  }
}

function openLightbox(idx) {
  const item = state.items[idx];
  if (!item) return;
  state.lightboxIndex = idx;
  $("lb-img").src = item.url;
  $("lb-img").alt = item.alt || item.filename || "";
  $("lb-name").textContent = item.alt || item.filename || "";
  $("lb-info").textContent = `${item.width || 0}×${item.height || 0} · ${fmtBytes(item.size)}`;
  $("lb-open").href = item.url;
  $("lb-prev").classList.toggle("hidden", idx <= 0);
  $("lb-next").classList.toggle("hidden", idx >= state.items.length - 1);
  $("lightbox").classList.remove("hidden");
}

function closeLightbox() {
  $("lightbox").classList.add("hidden");
  state.lightboxIndex = -1;
}

$("btn-grid").addEventListener("click", () => {
  state.layout = "grid";
  updateLayoutButtons();
  loadImages();
});
$("btn-masonry").addEventListener("click", () => {
  state.layout = "masonry";
  updateLayoutButtons();
  loadImages();
});

let searchTimer;
$("search-input").addEventListener("input", (e) => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    state.query = e.target.value.trim();
    state.page = 1;
    loadImages();
  }, 240);
});

$("prev-page").addEventListener("click", () => {
  if (state.page > 1) {
    state.page--;
    loadImages();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }
});
$("next-page").addEventListener("click", () => {
  const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
  if (state.page < totalPages) {
    state.page++;
    loadImages();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }
});

$("lb-close").addEventListener("click", closeLightbox);
$("lb-prev").addEventListener("click", () => openLightbox(state.lightboxIndex - 1));
$("lb-next").addEventListener("click", () => openLightbox(state.lightboxIndex + 1));
$("lightbox").addEventListener("click", (e) => {
  if (e.target === $("lightbox")) closeLightbox();
});
$("lb-copy").addEventListener("click", async () => {
  const item = state.items[state.lightboxIndex];
  if (!item) return;
  try {
    await navigator.clipboard.writeText(item.url);
    showToast("已复制图片直链");
  } catch {
    showToast("复制失败，请手动打开原图");
  }
});
window.addEventListener("keydown", (e) => {
  if (state.lightboxIndex < 0) return;
  if (e.key === "Escape") closeLightbox();
  if (e.key === "ArrowLeft" && state.lightboxIndex > 0) openLightbox(state.lightboxIndex - 1);
  if (e.key === "ArrowRight" && state.lightboxIndex < state.items.length - 1) openLightbox(state.lightboxIndex + 1);
});

applyConfig();
loadAlbums();
loadImages();
