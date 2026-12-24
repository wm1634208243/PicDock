# PicDock

English · [简体中文](README.md)

Self-hosted image hosting with browser uploads, Apple Live Photos / Android Motion Photos, direct image URLs, and PicGo integration. Built with Vue 3, Go, and PostgreSQL, with local disk, MinIO, Amazon S3, Alibaba Cloud OSS, and GitHub / Gitee repository storage.

## Screenshots

![PicDock Admin Console · Liquid Glass Skin (Default)](docs/screenshots/gallery-soft.png)

| Editorial Print (Double-Rule Masthead & Framed Prints) | Obsidian Studio (Slim Dark Rail & Teal Spec Grid) |
| --- | --- |
| ![Editorial print skin](docs/screenshots/gallery-magazine.png) | ![Obsidian studio skin](docs/screenshots/gallery-dark.png) |
| **Engineering Console (Indigo Sidebar & Zebra Rows)** | **Analog Darkroom (Smoked Glass Topbar, Mosaic & Popover)** |
| ![Engineering console skin](docs/screenshots/gallery-dense.png) | ![Analog darkroom skin and appearance popover](docs/screenshots/gallery-photo-popover.png) |
| **Non-blocking Docked Theme Studio (Topbar & Glass)** | **Public Gallery SPA (Masonry & Album Filter)** |
| ![Docked theme studio drawer](docs/screenshots/skin-studio-drawer.png) | ![Public gallery SPA](docs/screenshots/public-gallery.png) |
| **Integration Guide & In-App Docs (PicGo Download)** | **Analytics Dashboard (Trends, Breakdown & Top Assets)** |
| ![Integration guide and docs](docs/screenshots/guide-docs.png) | ![Analytics dashboard](docs/screenshots/stats-dashboard.png) |
| **Custom Avatar (Gallery Picker & Circular Cropper)** | **Security & Diagnostics (2FA, Restore & Audit Logs)** |
| ![Custom avatar picker and cropper](docs/screenshots/avatar-cropper.png) | ![Security settings and audit logs](docs/screenshots/settings-security.png) |

## Features

- **Fast uploads, AVIF & Live / Motion Photos**: Native JPEG, PNG, GIF, WebP, and **AVIF** support (pure-Go/WASM decoding & server-side thumbnail generation); full-window drag-and-drop, **`Ctrl+V / Cmd+V` clipboard paste**, concurrent multi-file uploads with progress bars and per-file retries, optional browser-side WebP conversion (preserves GIFs, AVIFs & Live/Motion Photos), optional SHA-256 deduplication (`reuse`), and **lossless JPEG EXIF/GPS privacy stripping (preserving Orientation)**. Native support for **Apple Live Photos** (auto-pairing matching still + `.MOV`/`.MP4`) and **Android Motion Photos** (auto-extracting embedded MP4s from Pixel, Xiaomi, Samsung, OPPO, vivo, and UltraHDR JPEGs), served via `/v/{file}` with full HTTP Range support across all storages (iOS Safari compatible), LIVE badges, and hover/long-press playback.
- **Organization, interactive lightbox & mobile polish**: Independent **Grid / Table views**, thumbnail zoom slider (140–380 px), `cover` / `contain` toggle, albums, tags, editable alt text, search across filename/alt/tags, format/storage/album filters, and sorting. Gallery pagination can show 12 / 24 / 48 / 96 images per page (default 24); the choice is saved in the browser. **Enhanced image lightbox** that opens as a near-viewport viewer, fits the image to the stage by default (readout `适应` / Fit), and treats `100%` as 1:1 actual pixels; cursor-centered wheel zoom, drag-to-pan whenever the image overflows the stage (including after rotation), double-click/`1` to toggle Fit and 100%, 90° rotation (`R`/`Shift+R`), dark/light/checkerboard stage backgrounds (dark by default; checkerboard only behind the image), collapsible info panel (`I`), fullscreen mode (`F`, which hides the info panel; `Esc` leaves fullscreen first), progressive thumbnail placeholder with retry, one-click original download, copy image to clipboard, `← / →` navigation, and mobile swipe/pinch gestures; responsive mobile layout (`≤640px` 2-column grid, compact stats strip, `dvh` modals).
- **Sharing & batch ZIP download**: Copy direct URLs, Markdown, HTML `<img>`, BBCode, or a custom template; configurable auto-copy mode (`all` / `single` / `off`); batch copy, batch move to album, and **streaming batch ZIP download** (`zip.Store`, auto-includes Live companion videos).
- **Lightweight analytics dashboard**: In-memory aggregation with 30-second batched DB flushes (90-day retention, automatically excludes admin console self-views), visualizing 7/30/90-day upload & view trends, format/storage breakdown, Top 10 viewed/largest images, and referer/hotlink-block stats.
- **Recycle bin**: Deleting moves images to the recycle bin (public `/i/`, `/t/`, `/v/` return 404 immediately, private cached thumbnails for admins). Supports configurable auto-purge days (`0` to disable, or `1–365`), restore, batch physical purge, and empty trash.
- **Multi-storage**: Local disk, MinIO, Amazon S3 / S3-compatible services, Alibaba Cloud OSS, and **GitHub / Gitee repositories**. Edit endpoint/public URL/credentials (leave blank to keep saved keys), test connections before saving, copy Storage IDs, view active/trash byte stats, **migrate images across storages** (concurrency is `min(16, max(2, CPU count))`; GitHub / Gitee destinations pack one migrate batch into as few commits as practical), and optionally enforce a **quota guard** for free-tier services such as Cloudflare R2.
- **Tokens & PicGo**: Upload tokens support optional default storage binding and expiration. Download **`picgo-plugin-picdock.zip`** directly from **Integration Guide** (with a pre-filled `PUBLIC_URL` README) and browse the built-in **API reference, multi-language upload snippets, and theme developer docs** in-app.
- **Five distinct built-in skins + custom admin skin packs**: Defaults to **Liquid Glass (`soft`)**, with five distinct built-in skins (`soft`, `magazine`, `dark`, `dense`, `photo`) plus `system`, accessible from the top-right appearance popover along with navigation layout (**sidebar / topbar**), view mode, zoom, and fit controls. Includes a **non-blocking docked theme studio drawer** (left/right dock toggle & collapse-to-peek full-page preview for layout, font family, density, flat/border/shadow/glass surfaces, **composable structural axes** `gallery_layout` / `nav_style` / `control_shape`, colors, wallpaper with blur & tint, safe custom CSS), declarative `config_schema` options, **`.zip` / `.json` skin-pack upload & export** (`picdock-theme.json`, `theme.css`, `preview.png`, wallpaper, `.woff2` fonts stored under `UPLOAD_DIR/.themes/<id>`), and HTTPS GitHub remote install—no third-party JS executed.
- **Public gallery & pluggable SPA theme packs**: The admin console is locked at **`/admin/`** while `/` serves the public gallery (disabled by default, redirecting `/` to `/admin/`; when enabled, exposes either only public-flagged albums or all non-trashed images). Upload full compiled SPA `.zip` archives (`picdock-spa-theme.json` + `dist/`) built with any framework (React/Vue/Svelte/vanilla JS), install from GitHub latest releases, configure via `managed`/`raw`/`redirect` schemas, receive server-injected `window.__PICDOCK_SITE__` / `window.__PICDOCK_THEME_CONFIG__`, or start from the embedded default gallery template. See the [Theme & Skin Pack Developer Guide](docs/theme-development.en.md).
- **Multi-user accounts & permissions**: First startup still bootstraps one full-permission administrator from `ADMIN_USERNAME` / `ADMIN_PASSWORD`. Administrators can create users, disable or enable accounts, reset passwords, and assign permissions: manage images, upload, manage storage, manage upload tokens, manage users, and manage site settings. Administrators always have every permission; APIs reject actions the signed-in user is not allowed to perform. The last enabled administrator cannot be disabled or deleted. A regular user sees, searches, previews, edits, deletes, restores, and downloads only images they uploaded; albums, trash, stats, and batch actions use the same scope. Administrators still see and manage every image. Session uploads record the signed-in user. Upload tokens are bound to the user who created them, so token uploads belong to that user; tokens created before this change belong to the bootstrap administrator. Existing images with no uploader also belong to the bootstrap administrator. Storages remain site-wide. Public `/i`, `/t`, and `/v` URLs stay publicly reachable, but admin APIs cannot read another user's image metadata or trash preview. Login, sessions, 2FA, password changes, and avatars stay per account.
- **Security, avatar, backup restore & deployment**: Click the bottom-left avatar to **pick from the gallery, upload a local image, or paste a URL with an interactive circular cropper**; built-in **TOTP 2FA**, **security audit logs (180-day retention)**, **JSON metadata export & one-click idempotent restore**, configurable `Cache-Control` TTL for `/i/`, `/t/`, `/v/`, session-bound HMAC CSRF tokens, same-origin public-SPA/admin API isolation, link-local SSRF protection, AES-256-GCM encrypted storage credentials & TOTP secrets, Docker Compose deployment, and prebuilt GHCR images.

This release supports multiple user accounts with assignable permissions. Supported formats are JPEG, PNG, GIF, WebP, AVIF, and Live Photo companion videos (`.MOV`/`.MP4`). The default upload limit is 20 MB per file, configurable from 1 to 512 MB. Uploads use constant-memory streaming validation with a 100-megapixel limit.

## Quick start

Install Docker Engine and Docker Compose v2 on your deployment machine, then run the following commands.

```bash
git clone https://github.com/wm1634208243/PicDock.git
cd PicDock
cp .env.example .env
```

Edit `.env` and fill in the required settings below. Run the password generation commands and paste their output into the file.

| Variable            | Configuration                                                                                  |
| ------------------- | ---------------------------------------------------------------------------------------------- |
| `PUBLIC_URL`        | `http://localhost:8080` locally, or `https://img.example.com` in production                    |
| `ADMIN_USERNAME`    | Initial administrator username, defaults to `admin`                                            |
| `ADMIN_PASSWORD`    | Initial administrator password, 12–72 bytes, generate with `openssl rand -hex 24`              |
| `ENCRYPTION_KEY`    | Run `openssl rand -base64 32` and save the entire output line                                  |
| `POSTGRES_PASSWORD` | Generate a separate password with `openssl rand -hex 24`                                       |
| `APP_PORT`          | Host port published by Compose, defaults to `8080`, maps to container port 8080                |
| `MAX_UPLOAD_MB`     | Per-file upload size limit in MB, defaults to `20`, valid range 1–512                          |
| `TRUST_PROXY`       | Trust `X-Real-IP`/`X-Forwarded-For` from loopback/private reverse proxies, defaults to `true`  |

`POSTGRES_USER` and `POSTGRES_DB` both default to `picdock`. Compose uses a database connection URL. A hexadecimal password generated above works directly. If a custom password contains URL-reserved characters, percent-encode the password in the connection URL.

```bash
docker compose up -d --build
docker compose ps
docker compose logs -f app
```

Open `PUBLIC_URL/admin/` (when the public gallery is disabled, `PUBLIC_URL` automatically redirects to `/admin/`) and sign in with the administrator credentials from `.env`. Local disk is the initial default storage. Upload an image to obtain a direct URL.

`PUBLIC_URL` must match the browser's actual scheme, hostname, and port. Deploy at the domain root. Changing this value affects newly returned image URLs. The bootstrap administrator is stored in PostgreSQL on first startup. Changes to the bootstrap credentials in `.env` take effect when initializing a new database. Upgrading an existing database marks the original administrator as a full-permission administrator and keeps that account. After signing in, an administrator can create other users and assign permissions. Each user can change their own password (12–72 bytes), enable TOTP 2FA, and customize their avatar.

## Persistent data

Every persistent bind mount starts with `./data/`. With a single `compose.yaml`, relative paths resolve against the directory containing that file.

```text
PicDock/
├── compose.yaml
├── .env
└── data/
    ├── postgres/    # PostgreSQL data
    ├── uploads/     # Local images, isolated by storage instance UUID
    └── minio/       # Optional MinIO data
```

Gallery thumbnails are generated on demand and cached in `data/uploads/.thumbnails/`. The gallery uses previews up to 480 pixels (this directory also caches remote non-seekable Live Photo videos for HTTP Range support, auto-pruned after 7 days). Images larger than 25 megapixels use the original image. Deleting an image removes its cached thumbnail and live cache. The cache can be safely deleted and will be rebuilt on demand.

A one-shot `permissions` service prepares the upload directory for container UID 10001. The application container runs as a non-root user. PostgreSQL manages its directory with its own container user.

## Storage configuration

Sign in, open the storage page, and add a storage instance. Create the bucket or repository first, save the configuration, then use the connection test to verify write, read, and delete permissions before making it the default.

| Type                  | Endpoint                                           | Region / Branch              | Other settings                                                    |
| --------------------- | -------------------------------------------------- | ---------------------------- | ----------------------------------------------------------------- |
| Local disk            | Automatic                                          | Automatic                    | Uses `./data/uploads/<storage-id>/`                               |
| MinIO                 | For example `http://minio:9000`                    | Usually `us-east-1`          | Bucket, Access Key, Secret Key, automatic path-style access       |
| Amazon S3             | Optional                                           | For example `ap-southeast-1` | Bucket, Access Key, Secret Key                                    |
| S3-compatible service | Provider's HTTP(S) endpoint                        | As required by the provider  | Optional path-style access                                        |
| Alibaba Cloud OSS     | For example `https://oss-cn-hangzhou.aliyuncs.com` | Optional                     | Bucket, AccessKey ID, AccessKey Secret                            |
| GitHub repository     | Optional (defaults to `https://api.github.com`)    | Branch (defaults to `main`)  | `owner/repo` and Personal Access Token (recommended ≤25 MB/file). Single-image uploads still use the Contents API, one commit per file. Migration uses the Git Data API (blob / tree / commit / ref) to put one migrate batch into as few commits as practical |
| Gitee repository      | Optional (defaults to `https://gitee.com`)         | Branch (defaults to `main`)  | `owner/repo` and access token (recommended ≤10 MB/file). Single-image uploads still use the Contents API. Migration uses `POST /repos/{owner}/{repo}/commits` with an `actions` array. Gitee does not offer Git Data write APIs |

An endpoint contains the scheme and host, with an optional port. The path prefix is a directory inside the bucket, for example `images/blog`.

The optional public URL points to the bucket root, for example `https://cdn.example.com`. When configured, image URLs redirect to that domain and objects need public-read access. Leave it empty to have PicDock read objects using server-side credentials, including from private buckets.

The quota guard sets a storage-size cap and an optional monthly uploaded-object cap. New uploads and migrations stop when a limit is reached, which is useful for preserving Cloudflare R2 free allowances. The guard is based on PicDock records; files uploaded directly in the provider console and external reads are not counted. Set the cap below the provider's free allowance for a safety margin.

Image URLs use the format `PUBLIC_URL/i/<uuid>.<extension>`. Browser uploads and PicGo share this format. Each image retains its own storage instance, so existing images keep working after a default-storage change.

Saved storage instances support editing name, public URL, endpoint, region, and credentials (leave key fields blank to keep saved secrets), as well as testing configurations before saving. Bucket and path prefix are locked when images exist to protect historical links. To move images to another storage instance, click Migrate on the storage card to copy and switch objects in batches. Each batch defaults to 20 images. The server chooses migrate concurrency with `min(16, max(2, runtime.NumCPU()))`: at least 2 so a single-core machine still overlaps copies, and at most 16 so a large machine does not open unbounded storage connections. A Live Photo companion video stays sequential with its still image. When the destination is GitHub or Gitee, image downloads still use that concurrency, while commits to the same repository stay serialized. Files from that migrate batch that pass the size check are packed into as few commits as practical: a default batch of 20 images, plus any Live companion videos, usually lands in one commit. A GitHub file over 95 MB or a Gitee file over 50 MB fails by itself, and the rest of the batch can still commit. GitHub creates blobs per file, so one blob failure does not drop the others. Gitee's multi-file commit API is atomic, so if that request is rejected, every file in that commit fails together. Writes to the same repository stay serialized. The source object is deleted only after the destination commit and database switch succeed. A failure on one image does not roll back others that already finished; the API returns `migrated`, `remaining`, and `failed`.

### Bundled MinIO service

Set `MINIO_ROOT_PASSWORD` in `.env` to at least 8 characters. Generate a value with `openssl rand -hex 24`.

```bash
docker compose --profile minio up -d --build
```

The optional MinIO service builds from a pinned official source release. The first build downloads Go dependencies and compiles the binaries. The image includes `mc`. Create the bucket with the following command.

```bash
docker compose exec minio sh -c 'mc alias set local http://localhost:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" && mc mb --ignore-existing local/picdock'
```

Open `http://localhost:9001` on the host and sign in to the object browser with `MINIO_ROOT_USER` and `MINIO_ROOT_PASSWORD`. For remote servers, forward the console port over SSH.

```bash
ssh -L 9001:127.0.0.1:9001 user@your-server
```

Add a MinIO instance in PicDock using the following settings.

| Field      | Value                             |
| ---------- | --------------------------------- |
| Endpoint   | `http://minio:9000`               |
| Region     | `us-east-1`                       |
| Bucket     | `picdock`                         |
| Access Key | `MINIO_ROOT_USER` from `.env`     |
| Secret Key | `MINIO_ROOT_PASSWORD` from `.env` |
| Public URL | Leave empty                       |

Ports 9000 and 9001 bind to the host loopback address by default. The application connects to MinIO over the Compose network. Production deployments can create dedicated MinIO credentials scoped to the required bucket read, write, and delete permissions and configure those in PicDock.

The optional MinIO service and `mc` use the AGPL-3.0 license. Their licenses are included in the image. See `deploy/minio.Dockerfile` for the pinned versions and source URLs.

## PicGo integration

The repository includes `picgo-plugin-picdock/`, which can be imported locally.

### PicGo desktop

1. Sign in to the admin console (`/admin/`), open **Integration Guide**, and click **Download PicGo Plugin (.zip)**, then extract it (or clone this repo to use `picgo-plugin-picdock`).
2. Open PicGo's plugin settings, choose the local-plugin import option, and select the extracted `picgo-plugin-picdock` directory.
3. Select `PicDock` in the uploader settings and configure the fields below.
4. Save, make it the default uploader, and upload an image.

| Field      | Value                                                                                        |
| ---------- | -------------------------------------------------------------------------------------------- |
| Server URL | Site origin, for example `https://img.example.com`                                           |
| Token      | Create a token on PicDock's upload-token page                                                |
| Storage ID | Optional, defaults to the current default storage. Retrieve IDs through the storage-list API |

### PicGo Core

```bash
npm install -g picgo
picgo install ./picgo-plugin-picdock
picgo set uploader picdock
picgo use uploader picdock
picgo upload ./photo.png
```

Run the plugin installation command from the repository root. Enter the server URL, token, and optional storage ID at the configuration prompts.

## HTTP API

Use `POST /api/upload` with `multipart/form-data`. The image file field is `file`; `live_video` (Apple Live Photo `.MOV`/`.MP4` companion), `storage_id`, `album_id`, `alt`, and `tags` are optional. Android Motion Photos are auto-detected from standard JPEG uploads.

```bash
curl -X POST 'https://img.example.com/api/upload' \
  -H 'Authorization: Bearer YOUR_UPLOAD_TOKEN' \
  -F 'file=@./photo.png'
```

```json
{
  "success": true,
  "data": {
    "id": "33992331-dc45-4b01-9c85-fb38b4bf4ef0",
    "url": "https://img.example.com/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
    "markdown": "![photo.png](https://img.example.com/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png)",
    "filename": "photo.png",
    "size": 1024,
    "width": 800,
    "height": 600,
    "storage_id": "870dbafd-6f43-4f22-9b4d-ff4117e1f482"
  }
}
```

Upload tokens grant upload access. Management APIs authenticate with a signed-in session cookie plus a session-bound CSRF token (`X-PicDock-CSRF`) and enforce the account's permissions. Management requests use POST and JSON bodies.

Public routes support GET and HEAD without authentication.

| Route           | Purpose                                                               |
| --------------- | --------------------------------------------------------------------- |
| `/healthz`      | Health check; returns 200 when the service is up                      |
| `/i/{file}`     | Full image URL; `{file}` is `<uuid>.<extension>`                      |
| `/t/{file}`     | Gallery thumbnail; same filename format as the full image route       |
| `/v/{file}`     | Live / Motion Photo companion video (`.mov`/`.mp4`) with HTTP Range   |

| Endpoint                    | Request body                                                                                                                    | Purpose                                                             |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `/api/login`                | `{"username":"admin","password":"...","totp_code":""}`                                                                          | Sign in and set session cookie (pass 6-digit code when 2FA enabled) |
| `/api/logout`               | `{}`                                                                                                                            | End the current session                                             |
| `/api/session`              | `{}`                                                                                                                            | Return username, role, permissions, avatar, CSRF token, 2FA status, and version |
| `/api/password`             | `{"current_password":"...","new_password":"..."}`                                                                               | Update the current account password (12–72 bytes)                   |
| `/api/avatar`               | `{"avatar_url":"..."}`                                                                                                          | Update custom avatar (image data URI, `/i/`, or HTTPS URL; `""` resets) |
| `/api/2fa/status`           | `{}`                                                                                                                            | Check whether TOTP 2FA is enabled                                   |
| `/api/2fa/setup`            | `{}`                                                                                                                            | Generate TOTP secret and `otpauth://` provisioning URI              |
| `/api/2fa/enable`           | `{"code":"123456"}`                                                                                                             | Verify 6-digit TOTP code and enable 2FA                             |
| `/api/2fa/disable`          | `{"password":"...","code":"123456"}`                                                                                            | Verify password + TOTP code and disable 2FA                         |
| `/api/audit/list`           | `{"limit":50}`                                                                                                                  | List recent security audit logs (180-day retention)                 |
| `/api/images/list`          | `{"page":1,"page_size":24,"search":"","storage_id":"","album_id":"","format":"","sort":"newest","trashed":false}`              | Query gallery or recycle bin. `page_size` defaults to 24 and is clamped to 1–100 |
| `/api/images/update`        | `{"id":"...","filename":"...","alt":"...","tags":[],"album_id":""}`                                                             | Update filename, alt text, tags, or album                           |
| `/api/images/delete`        | `{"id":"..."}`                                                                                                                  | Soft-delete image into recycle bin (public routes 404)              |
| `/api/images/batch-delete`  | `{"ids":["..."]}`                                                                                                               | Move up to 100 images to recycle bin                                |
| `/api/images/batch-album`   | `{"ids":["..."],"album_id":"..."}`                                                                                              | Move up to 100 images to an album                                   |
| `/api/images/batch-download` | `{"ids":["..."]}`                                                                                                              | Stream a ZIP archive of up to 100 images (includes Live videos)     |
| `/api/images/restore`       | `{"ids":["..."]}`                                                                                                               | Restore images from recycle bin                                     |
| `/api/images/purge`         | `{"ids":["..."]}`                                                                                                               | Physically delete specified images from storage and DB              |
| `/api/trash/empty`          | `{}`                                                                                                                            | Empty recycle bin and physically delete all files                   |
| `/api/trash/settings`       | `{"retention_days":30}`                                                                                                         | Get or set auto-purge retention days (0 = never)                    |
| `/api/trash/preview/{file}` | GET                                                                                                                             | Admin-only cached trash thumbnail (`?full=1` for original)          |
| `/api/albums/list`          | `{}`                                                                                                                            | List albums and active image counts                                 |
| `/api/albums/create`        | `{"name":"Blog"}`                                                                                                               | Create an album                                                     |
| `/api/albums/rename`        | `{"id":"...","name":"Notes"}`                                                                                                   | Rename an album                                                     |
| `/api/albums/delete`        | `{"id":"..."}`                                                                                                                  | Delete an album (images become uncategorized)                       |
| `/api/storages/list`        | `{}`                                                                                                                            | List storages, IDs, active/trash counts, and byte totals            |
| `/api/storages/create`      | `{"name":"Blog","kind":"s3","config":{...}}`                                                                                    | Create storage (`local`/`minio`/`s3`/`oss`/`github`/`gitee`)        |
| `/api/storages/update`      | `{"id":"...","name":"Blog","config":{...}}`                                                                                     | Update storage (blank keys preserve saved secrets)                  |
| `/api/storages/default`     | `{"id":"..."}`                                                                                                                  | Select default storage                                              |
| `/api/storages/test`        | `{"id":"..."}`                                                                                                                  | Write, read, and delete a temporary test object                     |
| `/api/storages/test-config` | `{"kind":"s3","config":{...}}`                                                                                                  | Test an unsaved storage configuration                               |
| `/api/storages/migrate`     | `{"source_id":"...","target_id":"...","limit":20}`                                                                              | Batch-migrate images and Live videos; concurrency is `min(16, max(2, CPU count))`; returns migrated / remaining / failed |
| `/api/storages/delete`      | `{"id":"..."}`                                                                                                                  | Remove an empty, non-default storage instance                       |
| `/api/tokens/list`          | `{}`                                                                                                                            | List upload tokens, bound storages, and expirations                 |
| `/api/tokens/create`        | `{"name":"PicGo","storage_id":"","expires_days":0}`                                                                             | Create a token and return its plaintext once                        |
| `/api/tokens/revoke`        | `{"id":"..."}`                                                                                                                  | Revoke an upload token                                              |
| `/api/users/list`           | `{}`                                                                                                                            | List accounts, roles, enabled state, and permissions                |
| `/api/users/create`         | `{"username":"editor","password":"...","role":"user","permissions":["images","upload"]}`                                        | Create a user; `role=admin` grants every permission                 |
| `/api/users/enabled`        | `{"username":"editor","enabled":false}`                                                                                         | Disable or enable an account; the last administrator cannot be disabled |
| `/api/users/password`       | `{"username":"editor","password":"..."}`                                                                                        | Reset a user's password and invalidate that user's sessions         |
| `/api/users/permissions`    | `{"username":"editor","role":"user","permissions":["images"]}`                                                                  | Assign role and permissions; the last administrator cannot be demoted |
| `/api/users/delete`         | `{"username":"editor"}`                                                                                                         | Delete a user; the last administrator cannot be deleted             |
| `/api/settings`             | `{"trash_retention_days":30,"dedupe_mode":"off","strip_exif":true,"image_cache_seconds":300,"hotlink_allowlist":"","custom_copy_template":"..."}` | Get or update server policies (writes require site-settings permission) |
| `/api/stats/overview`       | `{"days":30}`                                                                                                                   | 7/30/90-day upload & view trends, breakdown, top images & referers  |
| `/api/skins/list`           | `{}`                                                                                                                            | List installed custom themes / theme packs                          |
| `/api/skins/save`           | `{"id":"","name":"Aurora","layout":"topbar","surface_style":"glass",...}`                                                       | Create/update a custom theme or save theme options                  |
| `/api/skins/upload`         | `multipart/form-data` (`file`)                                                                                                  | Upload and validate a `.zip` or `.json` theme pack (≤12 MB)         |
| `/api/skins/install-url`    | `{"url":"https://raw.githubusercontent.com/..."}`                                                                               | Install a theme pack from an HTTPS GitHub URL                       |
| `/api/skins/export`         | GET `?id=<id>`                                                                                                                  | Export a theme as a `.picdock-theme.zip` archive                    |
| `/api/skins/delete`         | `{"id":"..."}`                                                                                                                  | Delete a custom theme and its `.themes/<id>` assets                 |
| `/theme-assets/{id}/{path}` | GET (public)                                                                                                                    | Serve preview images, wallpapers, and `.woff2` fonts                |
| `/api/albums/visibility`    | `{"id":"...","is_public":true}`                                                                                                 | Toggle album visibility on the public gallery                       |
| `/api/spa-themes/list`      | `{}`                                                                                                                            | List embedded default and installed SPA theme packs                 |
| `/api/spa-themes/upload`    | `multipart/form-data` (`file`)                                                                                                  | Upload a `.zip` SPA theme pack (≤32 MB)                             |
| `/api/spa-themes/install-url` | `{"url":"https://github.com/owner/repo"}`                                                                                     | Install an SPA theme pack from a GitHub release or zip URL          |
| `/api/spa-themes/activate`  | `{"short":"..."}`                                                                                                               | Switch the active public gallery SPA theme at `/`                   |
| `/api/spa-themes/settings`  | `{"short":"...","data":{...}}`                                                                                                  | Persist `managed` SPA theme configuration values                    |
| `/api/spa-themes/delete`    | `{"short":"..."}`                                                                                                               | Delete a custom SPA theme pack and its `dist/` directory            |
| `/api/spa-themes/template`  | GET                                                                                                                             | Download the starter SPA theme `.zip` template                      |
| `/api/guide/picgo-plugin`   | GET                                                                                                                             | Download `picgo-plugin-picdock.zip` pre-filled with `PUBLIC_URL`    |
| `/api/docs/theme-development` | GET `?lang=zh\|en`                                                                                                            | Read embedded theme & SPA pack developer docs (Markdown)            |
| `/api/public/site`          | GET (public)                                                                                                                    | Public gallery status, metadata, and active theme config            |
| `/api/public/albums`        | GET (public)                                                                                                                    | List public albums and cover thumbnails                             |
| `/api/public/images`        | GET (public `?page=&album_id=&q=`)                                                                                              | Paginate public images (excludes trash & private albums)            |
| `/api/system/info`          | `{}`                                                                                                                            | Diagnostics: version, usage, disk free space, last cleanup          |
| `/api/system/export`        | GET                                                                                                                             | Download JSON metadata backup (no secrets or token hashes)          |
| `/api/system/import`        | Exported JSON backup payload                                                                                                    | Idempotently restore settings, albums, skins, SPA configs & images  |

Storage `config` accepts `endpoint`, `region`, `bucket`, `access_key`, `secret_key`, `prefix`, `public_url`, and `path_style`. Error responses use `{"success":false,"error":{"code":"...","message":"..."}}`.

## HTTPS and reverse proxy

Set `PUBLIC_URL` to the public HTTPS origin and proxy requests to the application's port 8080. The following Nginx location block can be used inside a server configured with your TLS certificate.

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    client_max_body_size 21m;
    proxy_read_timeout 180s;
}
```

Set the proxy's body-size limit above `MAX_UPLOAD_MB`, allowing roughly 1 MB of multipart overhead. Session cookies automatically use `Secure` when `PUBLIC_URL` uses HTTPS.

## Backups and upgrades

Back up PostgreSQL, image storage, and the encryption key from `.env`. Restore metadata together with its corresponding files. Use `pg_dump` for a logical backup of a running PostgreSQL database.

```bash
docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > backup.sql
```

Local images are stored in `data/uploads/`. MinIO data is stored in `data/minio/`; use supported object-storage backup or replication procedures for online backups. Preserve the original `ENCRYPTION_KEY` to decrypt existing storage credentials.

Back up before upgrading, then run the following commands. Database initialization and schema-version registration happen automatically at startup.

```bash
git pull
docker compose up -d --build
```

Uploads register a `pending` record before writing the object, then transition to `ready`. A background task runs every ten minutes to clean up interrupted uploads older than one hour. Image deletion removes the object before removing its database record, allowing failed deletions to be retried.

## Local development and verification

Use Go 1.26.5+, Node.js 24, and PostgreSQL 17. Create a UTF-8 database first.

```bash
npm ci --prefix web
npm run build --prefix web
export DATABASE_URL='postgres://picdock:password@localhost:5432/picdock?sslmode=disable'
export PUBLIC_URL='http://localhost:8080'
export ADMIN_PASSWORD='a-long-development-password'
export ENCRYPTION_KEY="$(openssl rand -base64 32)"
go run ./cmd/picdock
```

Start PostgreSQL and create the `picdock` role and database beforehand. Save and reuse your development `ENCRYPTION_KEY`.

For Vite hot reload, set `PUBLIC_URL=http://localhost:5173`, keep the Go server listening on port 8080, and run `npm run dev --prefix web` in another terminal. Open `http://localhost:5173/admin/`; Vite proxies API, image, thumbnail, and theme-asset requests.

```bash
go vet ./...
TEST_DATABASE_URL='postgres://picdock:password@localhost:5432/picdock_test?sslmode=disable' go test -race ./...
npm test --prefix web
node --test picgo-plugin-picdock/index.test.js
```

Integration tests create and remove isolated schemas in the test database. The test role needs schema-creation permission. Set `TEST_S3_ENDPOINT`, `TEST_S3_ACCESS_KEY`, and `TEST_S3_SECRET_KEY` to also test the MinIO and S3 adapters against a local HTTP MinIO instance.

CI uses real PostgreSQL and MinIO, builds the frontend, Go binary, and Docker image, then starts the application through Compose and checks its health. The OSS adapter uses the official SDK and HTTP protocol tests. Verify actual Alibaba Cloud permissions, endpoints, and connectivity through the storage connection test in your deployment environment.

## License

[Apache License 2.0](LICENSE)
