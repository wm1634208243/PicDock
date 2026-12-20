const CSRF_STORAGE_KEY = "picdock-csrf";
let csrfToken = "";

function readCsrfToken() {
  if (csrfToken) return csrfToken;
  try {
    csrfToken = sessionStorage.getItem(CSRF_STORAGE_KEY) || "";
  } catch {
    /* ignore storage errors */
  }
  return csrfToken;
}

export function setCsrfToken(token) {
  csrfToken = token || "";
  try {
    if (csrfToken) {
      sessionStorage.setItem(CSRF_STORAGE_KEY, csrfToken);
    } else {
      sessionStorage.removeItem(CSRF_STORAGE_KEY);
    }
  } catch {
    /* ignore storage errors */
  }
}

export async function api(path, body = {}) {
  const isForm = body instanceof FormData;
  const headers = isForm ? {} : { "Content-Type": "application/json" };
  const token = readCsrfToken();
  if (token) {
    headers["X-PicDock-CSRF"] = token;
  }
  const response = await fetch("/api/" + path, {
    method: "POST",
    credentials: "same-origin",
    headers,
    body: isForm ? body : JSON.stringify(body),
  });
  let result;
  try {
    result = await response.json();
  } catch {
    throw new Error(`请求失败（HTTP ${response.status}）`);
  }
  if (!response.ok || !result.success) {
    const err = new Error(result.error?.message || "请求失败，请重试");
    err.status = response.status;
    err.code = result.error?.code || "";
    throw err;
  }
  if (result.data && typeof result.data.csrf_token === "string") {
    setCsrfToken(result.data.csrf_token);
  } else if (path === "logout" || (path === "session" && result.data?.authenticated === false)) {
    setCsrfToken("");
  }
  return result.data;
}

export async function downloadBatchZip(ids) {
  const headers = { "Content-Type": "application/json" };
  const token = readCsrfToken();
  if (token) {
    headers["X-PicDock-CSRF"] = token;
  }
  const response = await fetch("/api/images/batch-download", {
    method: "POST",
    credentials: "same-origin",
    headers,
    body: JSON.stringify({ ids }),
  });
  if (!response.ok) {
    let msg = `打包下载失败（HTTP ${response.status}）`;
    try {
      const err = await response.json();
      if (err?.error?.message) msg = err.error.message;
    } catch {
      /* ignore */
    }
    throw new Error(msg);
  }
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "picdock-images.zip";
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

export function uploadWithProgress(formData, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/upload");
    xhr.withCredentials = true;
    const token = readCsrfToken();
    if (token) {
      xhr.setRequestHeader("X-PicDock-CSRF", token);
    }
    xhr.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable && onProgress) {
        onProgress(Math.round((event.loaded / event.total) * 100));
      }
    });
    xhr.addEventListener("load", () => {
      let result;
      try {
        result = JSON.parse(xhr.responseText);
      } catch {
        reject(new Error(`上传失败（HTTP ${xhr.status}）`));
        return;
      }
      if (xhr.status >= 200 && xhr.status < 300 && result.success) {
        resolve(result.data);
      } else {
        const err = new Error(result.error?.message || "上传失败，请重试");
        err.status = xhr.status;
        err.code = result.error?.code || "";
        reject(err);
      }
    });
    xhr.addEventListener("error", () => reject(new Error("网络错误，上传中断")));
    xhr.addEventListener("abort", () => reject(new Error("上传已取消")));
    xhr.send(formData);
  });
}

function copyWithFallback(value) {
  try {
    const area = document.createElement("textarea");
    area.value = value;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.top = "-9999px";
    area.style.opacity = "0";
    const host = document.activeElement?.closest("[role='dialog']") || document.body;
    host.appendChild(area);
    area.focus();
    area.select();
    area.setSelectionRange(0, value.length);
    const ok = document.execCommand("copy");
    area.remove();
    return ok;
  } catch {
    return false;
  }
}

export async function tryCopy(value) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value);
      return true;
    }
  } catch {
    /* fallback below */
  }
  return copyWithFallback(value);
}

export function formatBytes(value) {
  const n = Number(value) || 0;
  if (n < 1024) return `${n} B`;
  if (n < 1048576) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1073741824) return `${(n / 1048576).toFixed(1)} MB`;
  return `${(n / 1073741824).toFixed(2)} GB`;
}

export function formatDate(value, emptyLabel = "尚未使用") {
  if (!value) return emptyLabel;
  return new Intl.DateTimeFormat("zh-CN", {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(value));
}

export function byteLength(str) {
  return new TextEncoder().encode(str || "").length;
}

export function buildCopyText(image, format = "url", customTemplate = "![{alt}]({url})") {
  if (!image) return "";
  const url = image.url || "";
  const name = image.filename || "image";
  const alt = (image.alt && image.alt.trim()) || name;
  switch (format) {
    case "markdown":
      return image.markdown || `![${alt}](${url})`;
    case "html":
      return image.html || `<img src="${escapeHtml(url)}" alt="${escapeHtml(alt)}" />`;
    case "bbcode":
      return image.bbcode || `[img]${url}[/img]`;
    case "custom":
      return (customTemplate || "![{alt}]({url})")
        .replaceAll("{url}", url)
        .replaceAll("{name}", name)
        .replaceAll("{alt}", alt);
    case "url":
    default:
      return url;
  }
}

function escapeHtml(s) {
  return String(s)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

const MP4_BRANDS = new Set([
  "mp41", "mp42", "isom", "iso2", "iso5", "iso6",
  "avc1", "M4V ", "qt  ", "3gp4", "3gp5", "mmp4", "dash", "hvc1",
]);

function findPrimaryJPEGEOI(bytes) {
  let pos = 2;
  const n = bytes.length;
  while (pos + 1 < n) {
    if (bytes[pos] !== 0xff) return -1;
    while (pos < n && bytes[pos] === 0xff) pos++;
    if (pos >= n) return -1;
    const marker = bytes[pos++];
    if (marker === 0xd9) return pos;
    if (marker === 0x00 || marker === 0x01 || (marker >= 0xd0 && marker <= 0xd7)) continue;
    if (marker === 0xda) {
      if (pos + 2 > n) return -1;
      const segLen = (bytes[pos] << 8) | bytes[pos + 1];
      if (segLen < 2 || pos + segLen > n) return -1;
      pos += segLen;
      while (pos + 1 < n) {
        if (bytes[pos] !== 0xff) {
          pos++;
          continue;
        }
        const next = bytes[pos + 1];
        if (next === 0x00) {
          pos += 2;
          continue;
        }
        if (next === 0xff) {
          pos++;
          continue;
        }
        if (next >= 0xd0 && next <= 0xd7) {
          pos += 2;
          continue;
        }
        if (next === 0xd9) return pos + 2;
        break;
      }
      continue;
    }
    if (pos + 2 > n) return -1;
    const segLen = (bytes[pos] << 8) | bytes[pos + 1];
    if (segLen < 2 || pos + segLen > n) return -1;
    pos += segLen;
  }
  return -1;
}

export async function isMotionPhotoJPEG(file) {
  if (!file || file.type !== "image/jpeg" || typeof file.arrayBuffer !== "function") {
    return false;
  }
  try {
    const buf = await file.arrayBuffer();
    const bytes = new Uint8Array(buf);
    if (bytes.length < 64 || bytes[0] !== 0xff || bytes[1] !== 0xd8) return false;
    const eoiEnd = findPrimaryJPEGEOI(bytes);
    if (eoiEnd <= 0 || eoiEnd >= bytes.length - 32) return false;
    // Scan trailing bytes for an ISO BMFF ftyp box with a known video brand.
    for (let i = eoiEnd + 4; i + 8 <= bytes.length; i++) {
      if (
        bytes[i] === 0x66 && // f
        bytes[i + 1] === 0x74 && // t
        bytes[i + 2] === 0x79 && // y
        bytes[i + 3] === 0x70 // p
      ) {
        const brand = String.fromCharCode(
          bytes[i + 4],
          bytes[i + 5],
          bytes[i + 6],
          bytes[i + 7],
        );
        if (MP4_BRANDS.has(brand)) return true;
      }
    }
    return false;
  } catch {
    return false;
  }
}

export async function convertToWebP(file, quality = 0.82) {
  if (!file || !file.type) return file;
  if (!["image/jpeg", "image/png"].includes(file.type)) return file;
  if (file.type === "image/jpeg" && (await isMotionPhotoJPEG(file))) {
    return file;
  }
  if (typeof createImageBitmap !== "function" || typeof document === "undefined") {
    return file;
  }
  try {
    const bitmap = await createImageBitmap(file);
    const canvas = document.createElement("canvas");
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const ctx = canvas.getContext("2d");
    if (!ctx) return file;
    ctx.drawImage(bitmap, 0, 0);
    if (bitmap.close) bitmap.close();
    const blob = await new Promise((resolve) =>
      canvas.toBlob(resolve, "image/webp", Math.min(1, Math.max(0.4, quality))),
    );
    if (!blob || blob.size >= file.size) return file;
    const base = file.name.replace(/\.[^.]+$/, "") || "image";
    return new File([blob], base + ".webp", { type: "image/webp" });
  } catch {
    return file;
  }
}
