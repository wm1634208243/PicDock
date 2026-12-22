# PicDock Theme & Skin Pack Developer Guide

PicDock provides **two cleanly separated** theming mechanisms for the **public gallery** and the **admin console**:

| Mechanism | Path Scope | Manifest File | Third-Party JS | Best For |
| --- | --- | --- | --- | --- |
| **Public Gallery SPA Theme Pack** | `/` (public gallery) | `picdock-spa-theme.json` | **Yes** (compiled `dist/`) | Building a complete custom gallery frontend with React, Vue, Svelte, or vanilla JS |
| **Admin Skin Pack** | `/admin/` (admin console) | `picdock-theme.json` | **No** (CSS & static assets only) | Customizing admin layout, font, density, surface style, colors, wallpaper, fonts, and safe CSS |

> **Isolation**: The admin console is locked at `/admin/` and always renders the embedded built-in frontend with a strict CSP (`script-src 'self'`). Third-party theme packs can never override or replace `/admin/`.

---

## 1. Public Gallery SPA Theme Pack (`picdock-spa-theme.json`)

### 1.1 Archive Structure

Package as a `.zip` archive (a single top-level wrapper folder is stripped automatically, matching GitHub Release archives):

```text
my-spa-theme.zip
├── picdock-spa-theme.json   # Required: theme manifest
├── preview.png              # Optional: preview thumbnail (.jpg/.webp/.svg also auto-detected)
└── dist/                    # Required: compiled static SPA output
    ├── index.html           # Required: SPA entry HTML
    └── assets/              # JS, CSS, fonts, images
        ├── index-xxxxx.js
        └── index-xxxxx.css
```

Download a working zero-dependency starter pack anytime from **Public Gallery → Download SPA Template** in `/admin/`.

### 1.2 Manifest Specification (`picdock-spa-theme.json`)

```json
{
  "name": "Waterfall Pro",
  "short": "waterfall-pro",
  "description": "Responsive masonry gallery theme",
  "version": "1.0.0",
  "author": "YourName",
  "url": "https://github.com/yourname/picdock-theme-waterfall",
  "preview": "preview.png",
  "configuration": {
    "type": "managed",
    "name": "Theme Settings",
    "data": [
      {
        "key": "layout",
        "name": "Default Layout",
        "type": "select",
        "options": "grid,masonry",
        "default": "masonry",
        "help": "Default image layout shown to visitors"
      },
      {
        "key": "columns",
        "name": "Desktop Columns",
        "type": "select",
        "options": "2,3,4,5",
        "default": "4"
      },
      {
        "key": "show_meta",
        "name": "Show Image Metadata",
        "type": "switch",
        "default": true
      },
      {
        "key": "accent",
        "name": "Accent Color",
        "type": "color",
        "default": "#2563eb"
      },
      {
        "key": "hero_title",
        "name": "Custom Hero Title",
        "type": "string",
        "default": ""
      },
      {
        "key": "footer_note",
        "name": "Footer Text",
        "type": "textbox",
        "default": "Powered by PicDock"
      }
    ]
  }
}
```

#### Configuration Modes (`configuration.type`)

- **`managed`**: Renders a dynamic settings form in `/admin/` from `configuration.data`. Values are persisted in PostgreSQL (`spa_theme_configs`) and injected on every HTML render. Supported field types: `string`, `number`, `select` (comma-separated string or `{ label, value }[]`), `switch`, `color`, `textbox`, `title`.
- **`raw`**: Displays `configuration.data` string in the admin config modal as plain instructions.
- **`redirect`**: Opens a safe relative path (must start with `/`; no `//`, `..`, or external hosts).

### 1.3 Server-Injected Globals

When serving `dist/index.html`, PicDock replaces `<title>...</title>` with the configured gallery title and injects two escaped read-only globals before `</head>` (plus optional custom `Head`/`Body` snippets):

```js
window.__PICDOCK_SITE__ = {
  title: "PicDock Gallery",
  subtitle: "Curated public photos and albums",
  scope: "albums",          // "albums" (public albums only) or "all"
  active_theme: "waterfall-pro",
  version: "1.2.0"
};

window.__PICDOCK_THEME_CONFIG__ = {
  layout: "masonry",
  columns: "4",
  show_meta: true,
  accent: "#2563eb",
  hero_title: "",
  footer_note: "Powered by PicDock"
};
```

### 1.4 Read-Only Public API

All endpoints use `GET` and return `{ "success": true, "data": ... }`. When the public gallery is disabled, `/api/public/site` returns `enabled: false` and the others return HTTP `403` (`gallery_disabled`).

- **`GET /api/public/site`**: Returns `{ enabled, title, subtitle, scope, active_theme, theme_config, version }`.
- **`GET /api/public/albums`**: Returns visible albums `[{ id, name, image_count, cover_url }]`.
- **`GET /api/public/images`**: Supports `page` (default `1`), `page_size` (1–100, default `24`), `album_id`, `q`, `format` (`jpg`/`jpeg`/`png`/`gif`/`webp`/`avif`), and `sort` (`newest`/`oldest`). Returns `{ items, total, page, page_size }`.

Trashed/pending images, storage credentials, and upload tokens are never exposed.

### 1.5 Build & Security Notes

- Keep Vite `base` as **`"/"`** (do not use `"/admin/"`).
- Avoid claiming reserved root prefixes: `/admin/`, `/api/`, `/i/`, `/t/`, `/theme-assets/`, `/healthz`.
- Limits: **32 MB** zip max, **500** files, **10 MB** per file, **60 MB** total extracted.
- Allowed extensions: `.json`, `.html`, `.htm`, `.js`, `.mjs`, `.cjs`, `.css`, `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.svg`, `.ico`, `.avif`, `.woff`, `.woff2`, `.ttf`, `.eot`, `.otf`, `.map`, `.txt`, `.xml`, `.webmanifest`.
- Symlinks, `..` traversal, and server scripts (e.g. `.php`, `.sh`) are rejected.
- Remote GitHub installs (`POST /api/spa-themes/install-url`) only allow HTTPS GitHub hosts (`github.com`, `raw.githubusercontent.com`, `codeload.github.com`, `objects.githubusercontent.com`, `api.github.com`).

> **Security notice**: Third-party SPA theme packs run custom JavaScript on the public origin (`/`). Only install archives from authors you trust.

---

## 2. Admin Skin Pack (`picdock-theme.json` v2)

Admin skin packs safely customize `/admin/` with structured appearance settings, CSS custom properties, wallpapers, `.woff2` fonts, and validated CSS—**no third-party JS is ever executed**.

### 2.1 Structure

Import either a standalone `.picdock-theme.json` or a `.zip` archive (stored under `UPLOAD_DIR/.themes/<id>/` and served via `/theme-assets/<id>/<path>`):

```text
my-admin-theme.zip
├── picdock-theme.json   # Required manifest
├── theme.css            # Optional extra CSS
├── preview.png          # Optional card preview
├── wallpaper.webp       # Optional local wallpaper
└── fonts/
    └── custom.woff2     # Optional font asset
```

### 2.2 Manifest Fields

Download a complete sample via **Settings → Custom Themes → v2 Template**.

- **Structured appearance enums** (applied to `<html>` as `data-*` attributes):
  - `mode`: `light` | `dark` (maps to `data-theme="soft|dark"`)
  - `layout` (`data-layout`): `sidebar` | `topbar`
  - `density` (`data-density`): `compact` | `normal` | `spacious`
  - `font` (`data-font`): `sans` | `serif` | `mono`
  - `surface_style` (`data-surface`): `border` | `flat` | `shadow` | `glass`
  - `gallery_layout` (`data-gallery-layout`): `grid` | `editorial` | `hero` | `mosaic` | `rows` (independent gallery layouts: standard grid, borderless editorial, 3-col hero wall, seamless mosaic, high-density rows)
  - `nav_style` (`data-nav-style`): `default` | `floating` | `slim` | `editorial` (floating rounded sidebar / pill topbar, 188px slim sidebar, editorial hairline topbar)
  - `control_shape` (`data-control-shape`): `default` | `sharp` | `compact` | `rounded` | `pill`
  - *Activation rules*: `nav_style` overrides apply on desktop (`≥ 960px`); `slim` only applies when `layout: "sidebar"`, `editorial` only when `layout: "topbar"`, while `floating` supports both. Curated `gallery_layout` structures apply at the default `220px` thumbnail size (`.image-grid:not([data-custom-size="true"])`); dragging the zoom slider switches back to a uniform grid. On narrow screens (`≤ 860px`), `editorial`/`hero`/`mosaic` fall back to 2 columns and `rows` stacks metadata vertically.
- **`variables`**: Allowlisted design tokens (`--bg`, `--bg-subtle`, `--surface`, `--surface-hover`, `--ink`, `--ink-secondary`, `--muted`, `--border`, `--border-strong`, `--accent`, `--accent-hover`, `--accent-ink`, `--accent-soft`, `--danger*`, `--ok*`, `--warn*`, `--sidebar-*`, `--radius*`, `--font*`, `--shadow-*`).
- **`config_schema` / `config_values`**: Optional declarative options (`color`, `select`, `boolean`, `range`, `text`) mapped to `css_var` (or `--cfg-<key>`) and `data-cfg-<key>` attributes.
- **Limits & CSS safety**: **12 MB** zip max, **100** files, **5 MB** per file, **20 MB** total extracted, **64 KB** max CSS. Disallows `@import`, `expression(`, `javascript:`, `behavior:`, `-moz-binding`, `<`, `>` (use descendant selectors `.a .b` instead of `.a > .b` in custom `theme.css`). Allowed extensions: `.json`, `.css`, `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.svg`, `.woff2`.
