# PicDock 主题与皮肤包开发文档

PicDock 提供**两套职责清晰、互不干扰**的扩展机制，分别用于**公开画廊前台**和**管理后台**：

| 机制 | 作用路径 | 清单文件 | 可执行第三方 JS | 适用场景 |
| --- | --- | --- | --- | --- |
| **公开画廊 SPA 主题包** | `/`（公开画廊） | `picdock-spa-theme.json` | **支持**（独立前端 `dist/`） | 使用 React / Vue / Svelte / 原生 JS 从零打造瀑布流、摄影展、博客图库等前台页面 |
| **管理后台样式皮肤包** | `/admin/`（后台） | `picdock-theme.json` | **不支持**（纯样式与静态资源） | 调整后台布局、字体、密度、质感、配色、壁纸、自定义字体与安全 CSS |

> **隔离原则**：管理后台固定在 `/admin/`，始终使用内置受控前端与严格 CSP（`script-src 'self'`），任何第三方主题包都无法覆盖或替换 `/admin/` 界面。

---

## 一、公开画廊 SPA 主题包（`picdock-spa-theme.json`）

### 1.1 目录结构

打包为标准 `.zip` 文件（允许根目录多套一层文件夹，系统在安装时会自动剥离，直接兼容 GitHub Release 压缩包）：

```text
my-spa-theme.zip
├── picdock-spa-theme.json   # 必填：主题清单
├── preview.png              # 可选：后台卡片预览图（也支持 .jpg/.webp/.svg，自动识别）
└── dist/                    # 必填：编译后的静态前端产物
    ├── index.html           # 必填：SPA 入口文件
    └── assets/              # JS、CSS、字体、图片等资源
        ├── index-xxxxx.js
        └── index-xxxxx.css
```

可在管理后台「公开画廊 → 下载 SPA 开发模板」一键获取可运行的官方零依赖模板（即内置 `default` 主题源码）。

### 1.2 清单字段规范（`picdock-spa-theme.json`）

```json
{
  "name": "Waterfall Pro",
  "short": "waterfall-pro",
  "description": "极简响应式瀑布流公开画廊主题",
  "version": "1.0.0",
  "author": "YourName",
  "url": "https://github.com/yourname/picdock-theme-waterfall",
  "preview": "preview.png",
  "configuration": {
    "type": "managed",
    "name": "主题设置",
    "data": [
      {
        "key": "layout",
        "name": "默认排版",
        "type": "select",
        "options": "grid,masonry",
        "default": "masonry",
        "help": "访客打开画廊时使用的默认图片排布"
      },
      {
        "key": "columns",
        "name": "桌面端列数",
        "type": "select",
        "options": "2,3,4,5",
        "default": "4"
      },
      {
        "key": "show_meta",
        "name": "显示图片信息",
        "type": "switch",
        "default": true
      },
      {
        "key": "accent",
        "name": "主题强调色",
        "type": "color",
        "default": "#2563eb"
      },
      {
        "key": "hero_title",
        "name": "自定义顶部标题",
        "type": "string",
        "default": ""
      },
      {
        "key": "footer_note",
        "name": "页脚文案",
        "type": "textbox",
        "default": "Powered by PicDock"
      }
    ]
  }
}
```

#### 字段说明

- `short`（必填）：唯一标识，作为存储目录名（`UPLOAD_DIR/.spa-themes/<short>/`）。仅允许小写字母、数字、`-`、`_`，长度 1–48 位，禁止使用保留名 `default`。
- `name`（必填）：主题展示名称（1–80 字节）。
- `description` / `version` / `author` / `url`：可选元信息，显示在后台主题卡片中。
- `preview`：可选预览图相对路径（未填写时自动查找根目录 `preview.png` / `preview.webp` / `preview.jpg` / `preview.jpeg` / `preview.svg`）。
- `configuration`：可选配置声明，支持 3 种 `type`：
  - **`managed`**：后台根据 `data` 数组动态渲染配置表单，用户保存的值存储在 PostgreSQL `spa_theme_configs` 表中，并在每次访问 `/` 时注入到页面。
    - 支持的字段 `type`：`string`、`number`、`select`（`options` 为逗号分隔字符串或 `{ label, value }[]`）、`switch`、`color`、`textbox`、`title`（仅作分组标题）。
  - **`raw`**：`data` 为字符串，后台弹窗以说明文本形式原样展示（适合复杂配置指引）。
  - **`redirect`**：`data` 为以 `/` 开头的站内相对路径（禁止 `//`、`..`、外链），点击「配置」时在新标签页打开。

### 1.3 服务端注入变量

PicDock 每次响应 `dist/index.html` 时，会替换 `<title>...</title>` 为后台配置的画廊标题，并在 `</head>` 前注入两个只读全局变量（已做 `</script>` 与 `<!--` 安全转义），同时在对应位置插入后台可选的自定义 `Head` / `Body` 代码片段：

```js
window.__PICDOCK_SITE__ = {
  title: "PicDock 画廊",
  subtitle: "精选公开图片与相册",
  scope: "albums",          // "albums"（仅公开相册）或 "all"（全部非回收站图片）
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

主题在首屏渲染时即可直接读取这两个对象，无需额外请求站点配置。

### 1.4 公开画廊只读 API

所有公开接口均为 `GET`，返回统一包装 `{ "success": true, "data": ... }`。当管理员关闭公开画廊时：`/api/public/site` 返回 `enabled: false`，其余公开接口返回 HTTP `403`（`gallery_disabled`）。

#### `GET /api/public/site`

```json
{
  "success": true,
  "data": {
    "enabled": true,
    "title": "PicDock 画廊",
    "subtitle": "精选公开图片与相册",
    "scope": "albums",
    "active_theme": "waterfall-pro",
    "theme_config": { "columns": "4" },
    "version": "1.2.0"
  }
}
```

#### `GET /api/public/albums`

仅返回可见范围内的相册（`scope=albums` 时只返回 `is_public=true` 的相册）。

```json
{
  "success": true,
  "data": [
    {
      "id": "11111111-1111-4111-8111-111111111111",
      "name": "旅行摄影",
      "image_count": 42,
      "cover_url": "/t/33992331-dc45-4b01-9c85-fb38b4bf4ef0.webp"
    }
  ]
}
```

#### `GET /api/public/images`

支持查询参数：

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `page` | 页码（从 1 开始） | `1` |
| `page_size` | 每页条数（1–100） | `24` |
| `album_id` | 按相册 UUID 筛选 | 空 |
| `q` | 关键词搜索（匹配文件名、Alt、标签） | 空 |
| `format` | 格式筛选：`jpg` / `jpeg` / `png` / `gif` / `webp` / `avif` | 空 |
| `sort` | 排序：`newest`（最新） / `oldest`（最早） | `newest` |

响应示例：

```json
{
  "success": true,
  "data": {
    "items": [
      {
        "id": "33992331-dc45-4b01-9c85-fb38b4bf4ef0",
        "filename": "sunset.webp",
        "alt": "海边日落",
        "tags": ["风景", "日落"],
        "album_id": "11111111-1111-4111-8111-111111111111",
        "album_name": "旅行摄影",
        "url": "https://img.example.com/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.webp",
        "thumbnail_url": "/t/33992331-dc45-4b01-9c85-fb38b4bf4ef0.webp",
        "extension": "webp",
        "size": 182400,
        "width": 1920,
        "height": 1080,
        "created_at": "2026-12-19T08:00:00Z"
      }
    ],
    "total": 42,
    "page": 1,
    "page_size": 24
  }
}
```

> **提示**：公开接口严格过滤 `state='ready' AND deleted_at IS NULL`，绝不会返回回收站图片、存储凭证或上传令牌。

### 1.5 使用 Vite 构建注意事项

- `base` 保持默认值 **`"/"`**（不要设为 `"/admin/"`）。
- 建议将图片、脚本、样式打包进 `dist/assets/`，后端会对 `assets/` 下资源返回长期强缓存头 `Cache-Control: public, max-age=31536000, immutable`。
- 路由建议使用 `Hash` 或 `History` 模式（非文件后缀的路由回退到 `dist/index.html`；缺失的 `.js`/`.css`/图片会返回 `404`）。
- **禁止**占用的根路径前缀：`/admin/`、`/api/`、`/i/`、`/t/`、`/theme-assets/`、`/healthz`。
- 打包示例：

```bash
npm run build
mkdir -p release && cp picdock-spa-theme.json preview.png release/ && cp -r dist release/
(cd release && zip -r ../my-spa-theme.zip .)
```

### 1.6 打包限制与安全校验

- `.zip` 文件最大 **32 MB**，最多 **500** 个文件，单文件最大 **10 MB**，解压总大小最大 **60 MB**。
- 允许扩展名：`.json`、`.html`、`.htm`、`.js`、`.mjs`、`.cjs`、`.css`、`.png`、`.jpg`、`.jpeg`、`.webp`、`.gif`、`.svg`、`.ico`、`.avif`、`.woff`、`.woff2`、`.ttf`、`.eot`、`.otf`、`.map`、`.txt`、`.xml`、`.webmanifest`。
- 拒绝符号链接、`..` 路径穿越及 `.php` / `.sh` 等服务端脚本；自动跳过 `__MACOSX/` 与 `.DS_Store`。
- 远程安装（`POST /api/spa-themes/install-url`）仅允许 HTTPS 的 GitHub 域名（`github.com`、`raw.githubusercontent.com`、`codeload.github.com`、`objects.githubusercontent.com`、`api.github.com`）。传入仓库地址 `https://github.com/owner/repo` 时会自动解析最新 Release 中的 `.zip` 附件或源码归档。

> **安全提醒**：第三方 SPA 主题包会在 `/` 同源执行自定义 JavaScript。作为站点管理员，请仅安装来源可信、经过审查的主题包。

---

## 二、管理后台样式皮肤包（`picdock-theme.json` v2）

后台样式皮肤包用于安全定制 `/admin/` 的视觉外观（导航布局、字体、密度、卡片质感、配色、圆角、壁纸、自定义 `.woff2` 字体与安全 CSS），**绝不执行任何第三方 JS**。

### 2.1 目录结构

既可导入单个 `.picdock-theme.json` 清单，也可上传 `.zip` 压缩包（资源存放于 `UPLOAD_DIR/.themes/<id>/`，并通过公开路由 `/theme-assets/<id>/<path>` 读取）：

```text
my-admin-theme.zip
├── picdock-theme.json   # 必填：样式皮肤清单
├── theme.css            # 可选：自定义 CSS（也可写在清单 custom_css 中）
├── preview.png          # 可选：预览缩略图
├── wallpaper.webp       # 可选：本地背景壁纸
└── fonts/
    └── custom.woff2     # 可选：本地字体文件
```

### 2.2 清单字段规范（`picdock-theme.json`）

可在后台「系统设置 → 自定义主题与主题包 → v2 清单模板」一键下载完整示例。

```json
{
  "schema": "picdock-theme/v2",
  "id": "aurora-glass",
  "name": "极光毛玻璃",
  "description": "顶部导航 + 轻透毛玻璃卡片",
  "author": "YourName",
  "version": "1.0.0",
  "mode": "light",
  "layout": "topbar",
  "density": "normal",
  "font": "sans",
  "surface_style": "glass",
  "gallery_layout": "mosaic",
  "nav_style": "floating",
  "control_shape": "pill",
  "preview": "preview.png",
  "wallpaper": "wallpaper.webp",
  "wallpaper_blur": 8,
  "wallpaper_opacity": 40,
  "css_file": "theme.css",
  "variables": {
    "--bg": "#f1f5f9",
    "--surface": "#ffffff",
    "--ink": "#0f172a",
    "--accent": "#6366f1",
    "--radius": "14px"
  },
  "config_schema": [
    {
      "key": "accent_override",
      "label": "主强调色",
      "type": "color",
      "css_var": "--accent",
      "default": "#6366f1",
      "help": "在「主题选项」标签页实时调整"
    },
    {
      "key": "card_radius",
      "label": "卡片圆角",
      "type": "range",
      "css_var": "--radius",
      "unit": "px",
      "min": 0,
      "max": 24,
      "step": 2,
      "default": 14
    }
  ],
  "config_values": {
    "accent_override": "#6366f1",
    "card_radius": 14
  }
}
```

#### 结构化样式枚举

| 字段 | DOM 属性 | 可选值 | 说明 |
| --- | --- | --- | --- |
| `mode` | `data-theme`（映射为 `soft`/`dark`） | `light` / `dark` | 明暗基底 |
| `layout` | `data-layout` | `sidebar` / `topbar` | 左侧边栏 / 顶部横栏导航 |
| `density` | `data-density` | `compact` / `normal` / `spacious` | 紧凑 / 标准 / 宽松间距 |
| `font` | `data-font` | `sans` / `serif` / `mono` | 无衬线 / 衬线体 / 等宽体 |
| `surface_style` | `data-surface` | `border` / `flat` / `shadow` / `glass` | 描边 / 扁平 / 阴影 / 毛玻璃 |
| `gallery_layout` | `data-gallery-layout` | `grid` / `editorial` / `hero` / `mosaic` / `rows` | 图库独立结构：标准网格 / 杂志无框 / 3列大图墙 / 无缝拼图墙 / 高密度行表 |
| `nav_style` | `data-nav-style` | `default` / `floating` / `slim` / `editorial` | 导航形态：常规 / 悬浮圆角或胶囊 / 188px 极窄侧栏 / 报刊细线顶栏 |
| `control_shape` | `data-control-shape` | `default` / `sharp` / `compact` / `rounded` / `pill` | 控件形态：跟随圆角 / 直角 / 紧凑 / 圆润 / 胶囊按钮与大圆角卡片 |

> **结构属性生效前提**：
> - `nav_style` 的 `floating`、`slim`、`editorial` 仅在桌面端视口（`≥ 960px`）生效；其中 `slim` 仅在 `layout: "sidebar"` 下生效，`editorial` 仅在 `layout: "topbar"` 下生效（`floating` 两种布局均支持）。
> - `gallery_layout` 的独立排版（`editorial`、`hero`、`mosaic`、`rows`）仅在默认缩略图尺寸（`220px`，即 `.image-grid` 不含 `data-custom-size="true"`）下启用；拖动缩放滑块时会切回等宽响应网格以便自由缩放。
> - 窄屏（`≤ 860px`）下 `editorial`、`hero`、`mosaic` 会自动降级为双列网格，`rows` 会自动改为纵向元信息排列。

#### 支持的 CSS 变量白名单（`variables`）

- 背景与表面：`--bg`、`--bg-subtle`、`--surface`、`--surface-hover`
- 文字与边框：`--ink`、`--ink-secondary`、`--muted`、`--border`、`--border-strong`
- 语义色：`--accent`、`--accent-hover`、`--accent-ink`、`--accent-soft`、`--danger`、`--danger-soft`、`--ok`、`--ok-soft`、`--warn`、`--warn-soft`
- 侧栏导航：`--sidebar-bg`、`--sidebar-ink`、`--sidebar-muted`、`--sidebar-hover`、`--sidebar-border`、`--sidebar-active`、`--sidebar-active-ink`
- 圆角/字体/阴影：`--radius-sm`、`--radius`、`--radius-lg`、`--font`、`--font-display`、`--shadow-sm`、`--shadow-md`、`--shadow-lg`

#### 限制与安全规则

- `.zip` 最大 **12 MB**、最多 **100** 个文件、单文件 ≤ **5 MB**、解压总大小 ≤ **20 MB**，CSS 总长度 ≤ **64 KB**。
- 允许扩展名：`.json`、`.css`、`.png`、`.jpg`、`.jpeg`、`.webp`、`.gif`、`.svg`、`.woff2`。
- CSS 中禁止包含 `@import`、`expression(`、`javascript:`、`behavior:`、`-moz-binding`、`<`、`>`（为防止 `</style>` 逃逸，自定义 `theme.css` 请使用后代选择器 `.a .b` 代替子选择器 `.a > .b`）。
- 变量值中禁止包含 `<`、`>`、`;`、`{`、`}`、`url(`、`@import`、`javascript:`、`expression(`。
- 皮肤 `id` 不可与内置皮肤重名（`magazine`、`soft`、`dark`、`dense`、`photo`、`system`）。

---

## 三、开发与发布自检清单

- [ ] 清单文件名正确（公开画廊 SPA 用 `picdock-spa-theme.json`，后台皮肤用 `picdock-theme.json`）。
- [ ] `short` / `id` 仅含小写字母、数字、`-`、`_`，未占用保留名。
- [ ] SPA 主题已执行构建且 `dist/index.html` 位于预期路径，Vite `base` 为 `"/"`。
- [ ] SPA 主题正确读取 `window.__PICDOCK_SITE__` 与 `window.__PICDOCK_THEME_CONFIG__`，未硬编码域名或接口地址。
- [ ] 附带清晰的 `preview.png` 预览图、版本号与作者信息。
- [ ] 本地打包上传测试通过后，可发布到 GitHub Release，用户粘贴仓库地址即可一键安装。
