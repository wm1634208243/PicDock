# PicDock

[English](README.en.md) · 简体中文

自托管图床，支持网页上传、苹果/安卓实况照片、图片直链和 PicGo。使用 Vue 3、Go 与 PostgreSQL，可将图片保存在本地磁盘、MinIO、Amazon S3、阿里云 OSS 以及 GitHub / Gitee 仓库。

## 界面预览

![PicDock 管理后台 · 晴岚液态玻璃（默认）](docs/screenshots/gallery-soft.png)

| 杂志（暖纸双线报头 + 装裱画刊） | 玄夜（黑曜石窄侧轨 + 青碧精密网格） |
| --- | --- |
| ![杂志](docs/screenshots/gallery-magazine.png) | ![玄夜](docs/screenshots/gallery-dark.png) |
| **靛序（深靛侧栏 + 斑马纹数据行）** | **胶片（熏黑玻璃顶栏 + 琥珀拼图墙 + 皮肤面板）** |
| ![靛序](docs/screenshots/gallery-dense.png) | ![胶片与快捷皮肤面板](docs/screenshots/gallery-photo-popover.png) |
| **无遮罩停靠主题工坊（实时预览顶栏与毛玻璃）** | **公开画廊 SPA（瀑布流 / 相册筛选）** |
| ![无遮罩停靠主题工坊](docs/screenshots/skin-studio-drawer.png) | ![公开画廊 SPA](docs/screenshots/public-gallery.png) |
| **接入指南与内嵌文档（直下 PicGo 插件）** | **数据统计看板（访问/上传趋势、存储分布与热门排行）** |
| ![接入指南与内嵌文档](docs/screenshots/guide-docs.png) | ![数据统计看板](docs/screenshots/stats-dashboard.png) |
| **自定义头像（图片库挑选 + 圆形自由裁切）** | **账号安全与诊断（2FA 两步验证、备份恢复与审计日志）** |
| ![自定义头像与圆形裁切](docs/screenshots/avatar-cropper.png) | ![账号安全与审计日志](docs/screenshots/settings-security.png) |

## 功能

- **高效上传、AVIF 与实况照片**：原生支持 JPEG、PNG、GIF、WebP、**AVIF**（纯 Go / WASM 解码与服务端缩略图生成）；网页全屏拖拽、**`Ctrl+V / Cmd+V` 粘贴上传**、多文件并发上传（含实时进度条与失败重试）、可选浏览器端自动转 WebP（自动保留 GIF、AVIF 与实况/动态照片）、SHA-256 秒传去重、**上传时无损剥离 JPEG EXIF/GPS 隐私信息（保留方向标签）**；原生支持 **Apple Live Photos**（同名前缀图片 + `.MOV`/`.MP4` 自动配对）与 **Android Motion Photos**（自动提取 Pixel/小米/三星/OPPO/vivo 动态照片及 UltraHDR 内嵌视频），独立 `/v/{file}` 接口全存储支持 HTTP Range 播放（兼容 iOS Safari），图库与弹窗支持 LIVE 角标与长按/悬停播放。
- **图库组织、沉浸式灯箱预览与移动端适配**：独立的**网格 / 列表双视图**、缩略图自由缩放（140–380 px）与「完整 / 裁剪」切换；支持相册、标签、Alt 文本编辑、文件名/Alt/标签搜索、格式/存储/相册筛选及排序；图库分页可选择每页 12 / 24 / 48 / 96 张，默认 24 张，选择会保存在浏览器中；**增强图片灯箱预览**以接近全屏的看图界面打开，默认按舞台尺寸适应显示（读数「适应」），`100%` 表示 1:1 原始像素；支持滚轮缩放、图片超出舞台时可拖拽平移（含旋转后溢出）、双击/快捷键 `1` 在适应与 100% 之间切换、90° 旋转（`R`/`Shift+R`）、深色/浅色/棋盘格背景（默认深色，棋盘格仅铺在图片后方）、信息栏收起（`I`）与全屏预览（`F`，全屏时默认收起信息栏，`Esc` 先退出全屏）、缩略图渐进占位与加载失败重试、一键下载原图、复制图片到剪贴板、`← / →` 翻页及移动端左右滑动/双指捏合手势；640 px 以下移动端自动切换双列网格、紧凑统计条与动态视口弹窗。
- **分享、批量操作与 ZIP 下载**：支持直链、Markdown、HTML `<img>`、BBCode 及自定义模板；上传后可选「全部自动复制 / 仅单张复制 / 关闭」，支持批量复制、批量移动相册及**批量打包 ZIP 下载**（零压缩流式打包，自动附带实况伴生视频）。
- **数据统计看板**：内存聚合 + 30 秒异步批量刷盘（零热路径 DB 写入，自动保留 90 天，自动排除后台自身预览），可视化展示 7/30/90 天上传与访问趋势、格式与存储分布、热门外链 Top 10、最大体积文件及防盗链来源统计。
- **回收站**：删除先移入回收站（对外直链立即返回 404，后台缩略图私密缓存），可自定义自动清空周期（永不 / 1–365 天），支持恢复、批量彻底删除与清空回收站（从存储物理删除文件）。
- **多存储管理**：支持本地磁盘、MinIO、Amazon S3 / S3 兼容服务、阿里云 OSS 以及 **GitHub / Gitee 仓库**；支持编辑域名与凭证（留空保留原密钥）、保存前测试连接、一键复制 Storage ID、准确统计活跃/回收站数量与占用空间、**跨存储批量迁移**（并发数为 `min(16, max(2, CPU 核数))`；迁入 GitHub / Gitee 时同一批文件会合并为尽量少的提交），并提供**可选额度保护**（适用于 Cloudflare R2 等按免费额度计费的服务）。
- **上传凭证 & PicGo**：独立上传凭证支持绑定默认存储和设置有效期；管理后台「接入指南」支持**一键下载 `picgo-plugin-picdock.zip`**（内附预填当前站点 `PUBLIC_URL` 的说明），并内置 **API 参考与主题/皮肤包开发文档**（支持中英文切换、代码块复制与 `cURL / JS / Python` 上传示例）。
- **5 套原创皮肤 + 自定义后台皮肤包**：默认启用 **晴岚（macOS 液态玻璃质感）**，内置**晴岚、杂志、玄夜、靛序、胶片** 5 套风格鲜明的原创皮肤及跟随系统；右上角面板随时切换皮肤、导航布局（**侧栏 / 顶栏**）、视图、缩放和填充方式。内置**无遮罩侧边停靠主题工坊**（支持左右停靠切换与收起全屏预览，实时调整布局、字体、密度、扁平/描边/阴影/毛玻璃质感、**独立结构维度** `gallery_layout` 图库结构 / `nav_style` 导航形态 / `control_shape` 控件形态、核心配色、背景壁纸与安全 CSS）、声明式 `config_schema` 主题选项、**`.zip` / `.json` 皮肤包上传与导出**（`picdock-theme.json`、`theme.css`、`preview.png`、壁纸与 `.woff2` 字体，资源存放于 `UPLOAD_DIR/.themes/<id>`）及 GitHub HTTPS 远程安装，不执行第三方 JS。
- **公开画廊 & 可插拔 SPA 主题包**：管理后台固定锁定在 **`/admin/`**（安全隔离），公开画廊运行在 **`/`**（默认关闭，关闭时自动跳转至 `/admin/`；开启后支持「仅公开标记的相册」或「全部非回收站图片」）。支持上传包含 `picdock-spa-theme.json` 与编译后 `dist/` 的完整 SPA 主题包（React/Vue/Svelte/原生 JS 均可），支持 GitHub 仓库最新 Release 自动安装、`managed`/`raw`/`redirect` 三种配置模式、HTML 占位符注入（`window.__PICDOCK_SITE__` / `window.__PICDOCK_THEME_CONFIG__`），并内置默认响应式画廊与 `.zip` 模板。详见 [主题与皮肤包开发文档](docs/theme-development.md)。
- **多用户与权限**：首次启动仍用 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 创建一名拥有全部权限的管理员。管理员可在「用户管理」中创建用户、停用/启用、重置密码并分配权限：管理图片、上传、管理存储、管理上传凭证、管理用户、管理站点设置。管理员始终拥有全部权限；缺少权限的请求会被接口拒绝。不能停用或删除最后一位仍启用的管理员。普通用户只能在图库、搜索、预览、编辑、删除、回收站、相册计数、统计和批量操作中看到自己上传的图片；管理员仍可查看和管理全部图片。会话上传记入当前登录用户。上传凭证绑定创建者，通过该凭证上传的图片归创建者所有；升级前没有所有者的旧凭证归引导管理员。没有上传者记录的旧图片也归引导管理员。存储仍为站点共享。公开直链 `/i`、`/t`、`/v` 保持可公开访问，但管理接口不能读取他人图片的元数据或回收站预览。登录、会话、2FA、改密和头像均按账号独立保存。
- **账号安全、备份恢复与部署**：支持点击左下角头像直接**从图片库挑选、本地上传或填直链并自由圆形裁切自定义头像**；内置 **TOTP 两步验证（2FA）**、**安全审计日志（保留 180 天）**、**元数据 JSON 备份导出与一键导入恢复**、可配置直链 `Cache-Control` 缓存时长、Session 绑定 HMAC CSRF 令牌、同源公开画廊与后台 API 隔离、SSRF Link-Local 拦截、AES-256-GCM 加密存储凭证与 2FA 密钥、Docker Compose 部署与 GHCR 预构建镜像。

当前版本支持多用户账号与可分配权限。支持 JPEG、PNG、GIF、WebP、AVIF 及实况伴生视频（`.MOV`/`.MP4`），默认单文件上限 20 MB，可配置为 1–512 MB。上传时采用流式处理与格式/尺寸校验，上限为一亿像素。

## 快速部署

准备 Docker Engine 和 Docker Compose v2，在部署机器运行下面的命令。

```bash
git clone https://github.com/wm1634208243/PicDock.git
cd PicDock
cp .env.example .env
```

编辑 `.env`，填写以下必填项。密码示例是生成命令，请将运行结果填入文件。

| 变量                | 配置方式                                                             |
| ------------------- | -------------------------------------------------------------------- |
| `PUBLIC_URL`        | 本地使用 `http://localhost:8080`，生产填写 `https://img.example.com` |
| `ADMIN_USERNAME`    | 首次启动的管理员用户名，默认 `admin`                                 |
| `ADMIN_PASSWORD`    | 首次启动的管理员密码，12–72 字节，可用 `openssl rand -hex 24` 生成   |
| `ENCRYPTION_KEY`    | 运行 `openssl rand -base64 32`，保存输出的完整一行                   |
| `POSTGRES_PASSWORD` | 运行 `openssl rand -hex 24`，使用单独生成的密码                      |
| `APP_PORT`          | 宿主机映射端口，默认 `8080`，对应容器内 8080                         |
| `MAX_UPLOAD_MB`     | 单张图片上传大小上限（MB），默认 `20`，可设为 1–512                  |
| `TRUST_PROXY`       | 是否信任反向代理的 `X-Real-IP`/`X-Forwarded-For`（默认 `true`，仅对内网/回环代理生效） |

`POSTGRES_USER` 和 `POSTGRES_DB` 默认均为 `picdock`。Compose 使用数据库连接 URL，数据库密码建议使用上面的十六进制生成方式。自定义密码包含 URL 保留字符时，需自行对连接 URL 中的密码进行百分号编码。

```bash
docker compose up -d --build
docker compose ps
docker compose logs -f app
```

打开 `PUBLIC_URL/admin/`（公开画廊未开启时，访问 `PUBLIC_URL` 也会自动跳转至 `/admin/`），使用 `.env` 中的管理员账号登录。默认存储为本地磁盘，上传后即可复制图片直链。

`PUBLIC_URL` 需要与浏览器实际访问的协议、域名和端口一致，仅支持域名根路径部署。更改它会影响新返回的直链。首次启动后，引导管理员账号保存在数据库中，修改 `.env` 中的初始账号配置只对新数据库生效。升级已有数据库时会把原管理员标记为拥有全部权限的管理员，不会丢失该账号。管理员登录后可创建其他用户并分配权限；每位用户可自行修改密码、开启 TOTP 两步验证（2FA）及更换个人头像，新密码长度为 12–72 字节。

## 数据目录

所有持久化挂载源都以 `./data/` 开头。单个 `compose.yaml` 部署时，相对路径以该文件所在目录为基准。

```text
PicDock/
├── compose.yaml
├── .env
└── data/
    ├── postgres/    # PostgreSQL 数据
    ├── uploads/     # 本地图片，按存储实例 UUID 隔离
    └── minio/       # 可选 MinIO 数据
```

图库缩略图按需生成并缓存在 `data/uploads/.thumbnails/`，列表最多显示 480 像素预览，删除图片时会清除缓存（该目录同时缓存远程非 Seek 存储的实况视频以支持 HTTP Range，7 天自动清理）。单张超过 2500 万像素时直接使用原图预览。该目录中的缓存可安全删除，之后访问会重新生成。

Compose 包含一次性的 `permissions` 服务，为本地上传目录设置容器 UID 10001 的写权限。应用容器使用非 root 用户运行。PostgreSQL 使用自己的容器用户管理其目录。

## 配置存储

登录后进入「存储空间」，点击「添加存储」。先创建 Bucket 或仓库，再保存配置，运行「测试连接」验证写入、读取和删除权限，之后可设为默认存储。

| 类型        | Endpoint                                  | Region / 分支       | 其他配置                                              |
| ----------- | ----------------------------------------- | ------------------- | ----------------------------------------------------- |
| 本地磁盘    | 无需配置                                  | 无需配置            | 自动使用 `./data/uploads/<storage-id>/`               |
| MinIO       | 如 `http://minio:9000`                    | 通常 `us-east-1`    | Bucket、Access Key、Secret Key，自动使用 path-style   |
| Amazon S3   | 可留空                                    | 如 `ap-southeast-1` | Bucket、Access Key、Secret Key                        |
| S3 兼容服务 | 服务提供的 HTTP(S) Endpoint               | 按服务要求填写      | 可启用 path-style                                     |
| 阿里云 OSS  | 如 `https://oss-cn-hangzhou.aliyuncs.com` | 可留空              | Bucket、AccessKey ID、AccessKey Secret                |
| GitHub 仓库 | 可留空（默认 `https://api.github.com`）   | 分支（默认 `main`） | `owner/repo` 与 Personal Access Token（建议单文件 ≤25 MB）。单张上传仍走 Contents API，一次提交一个文件；迁移时用 Git Data API（blob / tree / commit / ref）把同一批文件写入尽量少的提交 |
| Gitee 仓库  | 可留空（默认 `https://gitee.com`）        | 分支（默认 `main`） | `owner/repo` 与私人令牌（建议单文件 ≤10 MB）。单张上传仍走 Contents API；迁移时用 `POST /repos/{owner}/{repo}/commits` 的 `actions` 一次提交多个文件。Gitee 不提供 Git Data 写入接口 |

Endpoint 填写协议和主机，可包含端口。路径前缀是 Bucket 内部的目录，例如 `images/blog`。

「公开访问域名」为可选项，应指向 Bucket 根路径，例如 `https://cdn.example.com`。配置后，图片直链会重定向到该域名，目标文件需要允许公开读取。留空时，PicDock 通过服务端凭证读取对象，适合私有 Bucket。

「额度保护」可为存储设置总量和本月上传对象数上限。达到上限后，新上传和迁移会被拒绝，适合给 Cloudflare R2 等服务保留免费额度。该开关基于 PicDock 记录做本地安全阀；控制台手动上传的文件和外部直链读取不会计入统计，建议上限略低于服务商免费额度。

每张图片的直链格式为 `PUBLIC_URL/i/<uuid>.<extension>`。网页和 PicGo 使用同一格式。切换默认存储后，已有图片继续从各自所属的存储读取。

已保存的存储支持在线编辑名称、公开访问域名、Endpoint、Region 和密钥（留空保留原密钥），也支持保存前测试连接。已有图片的存储会锁定 Bucket 与路径前缀以保护历史直链。需要更换存储后端时，可在存储卡片点击「迁移」将图片分批迁移至目标存储，清空后再移除旧实例。每批默认最多 20 张。服务端并发迁移数按 `min(16, max(2, runtime.NumCPU()))` 计算：下限 2，单核机器仍可并行复制；上限 16，大机器的存储连接数保持有界。单张图片的实况视频仍随该图片顺序复制。迁入 GitHub 或 Gitee 时，图片下载仍按上述并发进行，同一迁移批次里通过大小检查的文件会尽量写入一次提交：默认一批最多 20 张图，实况视频作为额外文件计入同一次提交。GitHub 超过 95 MB、Gitee 超过 50 MB 的文件会单独失败，同批其余文件仍可提交。GitHub 按文件创建 blob，某个 blob 失败只影响该文件；Gitee 的批量提交接口是整次请求原子的，接口拒绝时该次提交中的文件会一起失败。同一仓库的写入保持串行。只有目标提交和数据库切换都成功后才会删除源文件。某张失败不会回滚已经完成的其他图片，接口会返回 `migrated`、`remaining` 与 `failed`。

### 使用 Compose 自带的 MinIO

在 `.env` 中设置 `MINIO_ROOT_PASSWORD`，至少 8 个字符，建议使用 `openssl rand -hex 24` 生成。

```bash
docker compose --profile minio up -d --build
```

可选 MinIO 服务从固定的官方源码版本构建，首次构建需要下载 Go 依赖并编译。镜像包含 `mc`，使用以下命令创建 Bucket。

```bash
docker compose exec minio sh -c 'mc alias set local http://localhost:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" && mc mb --ignore-existing local/picdock'
```

本机访问 `http://localhost:9001`，使用 `MINIO_ROOT_USER` 与 `MINIO_ROOT_PASSWORD` 登录对象浏览器。远程服务器可通过 SSH 转发控制台端口。

```bash
ssh -L 9001:127.0.0.1:9001 user@your-server
```

然后在 PicDock 添加 MinIO 存储。

| 字段         | 值                              |
| ------------ | ------------------------------- |
| Endpoint     | `http://minio:9000`             |
| Region       | `us-east-1`                     |
| Bucket       | `picdock`                       |
| Access Key   | `.env` 的 `MINIO_ROOT_USER`     |
| Secret Key   | `.env` 的 `MINIO_ROOT_PASSWORD` |
| 公开访问域名 | 留空                            |

MinIO 的 9000 和 9001 端口默认仅绑定主机回环地址，应用容器通过 Compose 网络连接 MinIO。正式部署可在 MinIO 创建仅具有该 Bucket 所需读写删除权限的独立凭证，再将其填入 PicDock。

可选 MinIO 服务及 `mc` 使用 AGPL-3.0 协议，镜像内附许可证，构建版本与源码地址见 `deploy/minio.Dockerfile`。

## PicGo 接入

本仓库附带 `picgo-plugin-picdock/`，无需发布 npm 包即可导入使用。

### PicGo 桌面端

1. 登录 PicDock 管理后台（`/admin/`），在「接入指南」直接点击 **下载 PicGo 插件 (.zip)** 并解压（或直接克隆本仓库使用 `picgo-plugin-picdock` 目录）。
2. 在 PicGo「插件设置」中选择「导入本地插件」，选择解压后的 `picgo-plugin-picdock` 文件夹。
3. 在图床设置中选择 `PicDock`，填写下面的参数。
4. 保存并设为默认图床，选择图片上传。

| 字段       | 填写内容                                           |
| ---------- | -------------------------------------------------- |
| Server URL | 如 `https://img.example.com`，填写站点根地址       |
| Token      | PicDock「上传凭证」页面创建的凭证                  |
| Storage ID | 可选，留空使用默认存储，可通过存储列表 API 查看 ID |

### PicGo Core

```bash
npm install -g picgo
picgo install ./picgo-plugin-picdock
picgo set uploader picdock
picgo use uploader picdock
picgo upload ./photo.png
```

在仓库根目录运行安装命令。配置提示中填入 Server URL、Token 和可选 Storage ID。

## HTTP 接口

上传接口为 `POST /api/upload`，使用 `multipart/form-data`。`file` 为必填图片文件，`live_video`（苹果实况 `.MOV`/`.MP4` 伴生视频）、`storage_id`、`album_id`、`alt`、`tags` 为可选字段；安卓动态照片直接上传 JPEG 即可自动提取内嵌视频。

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

上传凭证只具有上传权限。管理接口通过登录会话 Cookie 及 Session 绑定 CSRF 令牌（`X-PicDock-CSRF`）鉴权，并按账号权限校验。管理接口均使用 POST 和 JSON 请求体。

公开路由使用 GET 或 HEAD，无需鉴权。

| 路由            | 用途                                                      |
| --------------- | --------------------------------------------------------- |
| `/healthz`      | 健康检查，正常时返回 200                                  |
| `/i/{file}`     | 原图直链，`{file}` 为 `<uuid>.<extension>`                |
| `/t/{file}`     | 图库缩略图，文件名格式与原图相同                          |
| `/v/{file}`     | 实况/动态照片伴生视频（`.mov`/`.mp4`），支持 HTTP Range   |

| 接口                     | 请求体                                              | 用途                                               |
| ------------------------ | --------------------------------------------------- | -------------------------------------------------- |
| `/api/login`             | `{"username":"admin","password":"...","totp_code":""}` | 登录并设置会话 Cookie（开启 2FA 时需传 6 位动态码） |
| `/api/logout`            | `{}`                                                | 注销当前会话                                       |
| `/api/session`           | `{}`                                                | 获取当前用户名、角色、权限、头像、CSRF 令牌、2FA 状态与版本号 |
| `/api/password`          | `{"current_password":"...","new_password":"..."}`   | 校验当前密码后更新当前账号密码（12–72 字节）         |
| `/api/avatar`            | `{"avatar_url":"..."}`                              | 更新自定义头像（支持图片 data URI、`/i/` 或 HTTPS 直链，空串恢复默认） |
| `/api/2fa/status`        | `{}`                                                | 查询当前管理员 TOTP 两步验证开启状态               |
| `/api/2fa/setup`         | `{}`                                                | 生成 TOTP 密钥与 `otpauth://` 绑定链接             |
| `/api/2fa/enable`        | `{"code":"123456"}`                                 | 校验 6 位动态码并启用两步验证                      |
| `/api/2fa/disable`       | `{"password":"...","code":"123456"}`                | 校验密码与动态码后关闭两步验证                     |
| `/api/audit/list`        | `{"limit":50}`                                      | 查询近期安全审计日志（保留 180 天）                |
| `/api/images/list`       | `{"page":1,"page_size":24,"search":"","storage_id":"","album_id":"","format":"","sort":"newest","trashed":false}` | 查询图片或回收站。`page_size` 默认 24，有效范围 1–100；超出范围时夹紧到该区间 |
| `/api/images/update`     | `{"id":"...","filename":"...","alt":"...","tags":[],"album_id":""}` | 更新文件名、Alt、标签或所属相册     |
| `/api/images/delete`     | `{"id":"..."}`                                      | 将图片移入回收站（对外直链立即返回 404）           |
| `/api/images/batch-delete` | `{"ids":["..."]}`                                 | 批量移入回收站（单次最多 100 张）                  |
| `/api/images/batch-album` | `{"ids":["..."],"album_id":"..."}`                 | 批量移动至指定相册（留空移至未分类）               |
| `/api/images/batch-download` | `{"ids":["..."]}`                               | 批量流式打包下载 ZIP（含实况视频，单次最多 100 张） |
| `/api/images/restore`    | `{"ids":["..."]}`                                   | 从回收站恢复图片                                   |
| `/api/images/purge`      | `{"ids":["..."]}`                                   | 物理删除指定图片（存储文件与数据库记录同步移除）   |
| `/api/trash/empty`       | `{}`                                                | 清空回收站并物理删除所有回收站文件                 |
| `/api/trash/settings`    | `{"retention_days":30}`                             | 读取或更新回收站自动清空天数（0 为永不自动清空）   |
| `/api/trash/preview/{file}` | GET                                              | 管理员鉴权的回收站缩略图预览（`?full=1` 返回原图） |
| `/api/albums/list`       | `{}`                                                | 查询相册列表及活跃图片数量                         |
| `/api/albums/create`     | `{"name":"Blog"}`                                   | 创建相册                                           |
| `/api/albums/rename`     | `{"id":"...","name":"Notes"}`                       | 重命名相册                                         |
| `/api/albums/delete`     | `{"id":"..."}`                                      | 删除相册（相册内图片变为未分类）                   |
| `/api/storages/list`     | `{}`                                                | 查询存储列表、ID 与活跃/回收站统计及占用字节数     |
| `/api/storages/create`   | `{"name":"Blog","kind":"s3","config":{...}}`        | 创建存储（支持 `local`/`minio`/`s3`/`oss`/`github`/`gitee`） |
| `/api/storages/update`   | `{"id":"...","name":"Blog","config":{...}}`         | 编辑存储（密钥留空则保留原密钥）                   |
| `/api/storages/default`  | `{"id":"..."}`                                      | 设置默认存储                                       |
| `/api/storages/test`     | `{"id":"..."}`                                      | 对已保存存储执行写入、读取和删除测试               |
| `/api/storages/test-config` | `{"kind":"s3","config":{...}}`                   | 保存前测试存储连接配置                             |
| `/api/storages/migrate`  | `{"source_id":"...","target_id":"...","limit":20}`  | 分批迁移图片与实况视频；并发数为 `min(16, max(2, CPU 核数))`，返回 migrated / remaining / failed |
| `/api/storages/delete`   | `{"id":"..."}`                                      | 移除空的非默认存储                                 |
| `/api/tokens/list`       | `{}`                                                | 查询上传凭证、绑定存储与过期时间                   |
| `/api/tokens/create`     | `{"name":"PicGo","storage_id":"","expires_days":0}` | 创建上传凭证（仅返回一次明文）                     |
| `/api/tokens/revoke`     | `{"id":"..."}`                                      | 撤销上传凭证                                       |
| `/api/users/list`        | `{}`                                                | 列出全部账号、角色、启用状态与权限                 |
| `/api/users/create`      | `{"username":"editor","password":"...","role":"user","permissions":["images","upload"]}` | 创建用户；`role` 为 `admin` 时拥有全部权限 |
| `/api/users/enabled`     | `{"username":"editor","enabled":false}`             | 停用或启用账号；不能停用最后一位管理员             |
| `/api/users/password`    | `{"username":"editor","password":"..."}`            | 重置指定用户密码并使其现有会话失效                 |
| `/api/users/permissions` | `{"username":"editor","role":"user","permissions":["images"]}` | 分配角色与权限；不能取消最后一位管理员角色 |
| `/api/users/delete`      | `{"username":"editor"}`                             | 删除用户；不能删除最后一位管理员                   |
| `/api/settings`          | `{"trash_retention_days":30,"dedupe_mode":"off","strip_exif":true,"image_cache_seconds":300,"hotlink_allowlist":"","custom_copy_template":"..."}` | 读取或更新服务端策略（写入需要站点设置权限） |
| `/api/stats/overview`    | `{"days":30}`                                       | 获取 7/30/90 天上传与访问趋势、分布、热门排行与来源统计 |
| `/api/skins/list`        | `{}`                                                | 查询已安装的自定义主题 / 主题包列表                |
| `/api/skins/save`        | `{"id":"","name":"极光毛玻璃","layout":"topbar","surface_style":"glass",...}` | 创建或更新自定义主题 / 保存主题选项 |
| `/api/skins/upload`      | `multipart/form-data`（`file`）                    | 上传并校验 `.zip` 或 `.json` 主题包（上限 12 MB）  |
| `/api/skins/install-url` | `{"url":"https://raw.githubusercontent.com/..."}`   | 从 GitHub HTTPS 地址远程下载并安装主题包           |
| `/api/skins/export`      | GET `?id=<id>`                                      | 将指定主题打包导出为 `.picdock-theme.zip`          |
| `/api/skins/delete`      | `{"id":"..."}`                                      | 删除自定义主题及 `.themes/<id>` 资源目录           |
| `/theme-assets/{id}/{path}` | GET（公开）                                      | 访问已安装主题包的预览图、壁纸与 `.woff2` 字体资源 |
| `/api/albums/visibility` | `{"id":"...","is_public":true}`                     | 设置相册在公开画廊中的可见性                       |
| `/api/spa-themes/list`   | `{}`                                                | 查询内置默认与已安装的可插拔 SPA 主题包列表        |
| `/api/spa-themes/upload` | `multipart/form-data`（`file`）                     | 上传并校验 `.zip` SPA 主题包（上限 32 MB）        |
| `/api/spa-themes/install-url` | `{"url":"https://github.com/owner/repo"}`      | 从 GitHub 仓库最新 Release 或直链安装 SPA 主题包   |
| `/api/spa-themes/activate` | `{"short":"..."}`                                 | 切换公开画廊 `/` 当前启用的 SPA 主题               |
| `/api/spa-themes/settings` | `{"short":"...","data":{...}}`                    | 保存 SPA 主题 `managed` 配置项                     |
| `/api/spa-themes/delete` | `{"short":"..."}`                                   | 删除非默认 SPA 主题包及其 `dist/` 目录             |
| `/api/spa-themes/template` | GET                                               | 下载可改写的 SPA 主题开发模板（`.zip`）            |
| `/api/guide/picgo-plugin` | GET                                                | 下载预填当前 `PUBLIC_URL` 的 `picgo-plugin-picdock.zip` |
| `/api/docs/theme-development` | GET `?lang=zh\|en`                             | 读取内嵌的主题与皮肤包开发文档（Markdown）         |
| `/api/public/site`       | GET（公开）                                         | 读取公开画廊开关、站点信息与当前主题配置           |
| `/api/public/albums`     | GET（公开）                                         | 读取公开相册列表与封面                             |
| `/api/public/images`     | GET（公开 `?page=&album_id=&q=`）                   | 分页查询公开图片（严格排除回收站与未公开相册）     |
| `/api/system/info`       | `{}`                                                | 返回版本、空间占用、磁盘剩余及上次清理时间         |
| `/api/system/export`     | GET                                                 | 下载 JSON 元数据备份（不含存储密钥和凭证哈希）     |
| `/api/system/import`     | 导出的 JSON 备份体                                  | 幂等导入恢复设置、相册、皮肤、SPA 配置与图片元数据 |

存储 `config` 支持 `endpoint`、`region`、`bucket`、`access_key`、`secret_key`、`prefix`、`public_url`、`path_style`。失败响应为 `{"success":false,"error":{"code":"...","message":"..."}}`。

## HTTPS 与反向代理

将 `PUBLIC_URL` 设为公网 HTTPS 域名，并将流量反向代理到应用容器的 8080 端口。下面是 Nginx 的站点配置片段，TLS 证书按你的服务器配置。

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

代理的请求大小上限应大于 `MAX_UPLOAD_MB`，预留约 1 MB multipart 开销。HTTPS 模式下，会话 Cookie 自动启用 `Secure`。

## 备份和升级

备份 PostgreSQL、图片存储和 `.env` 中的加密密钥。数据库元数据和文件存储需要配套恢复。对在线数据库使用 `pg_dump` 生成逻辑备份。

```bash
docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > backup.sql
```

本地图片保存在 `data/uploads/`。MinIO 数据保存在 `data/minio/`，在线备份使用对象存储支持的备份或复制方式。妥善保存原 `ENCRYPTION_KEY`，已有存储凭证需要该密钥解密。

升级时先备份，然后执行以下命令。启动时自动执行数据库结构初始化和版本登记。

```bash
git pull
docker compose up -d --build
```

上传先登记 `pending` 记录，成功写入后转为 `ready`。后台每十分钟尝试清理一小时前中断的上传。删除操作先删除存储对象再移除记录，失败时可重试。

## 本地开发与验证

需要 Go 1.26.5+、Node.js 24 和 PostgreSQL 17。先创建 UTF-8 数据库。

```bash
npm ci --prefix web
npm run build --prefix web
export DATABASE_URL='postgres://picdock:password@localhost:5432/picdock?sslmode=disable'
export PUBLIC_URL='http://localhost:8080'
export ADMIN_PASSWORD='a-long-development-password'
export ENCRYPTION_KEY="$(openssl rand -base64 32)"
go run ./cmd/picdock
```

数据库服务需先启动，`picdock` 用户和数据库需提前创建。保留并复用开发环境的 `ENCRYPTION_KEY`。

运行 Vite 热更新时设置 `PUBLIC_URL=http://localhost:5173`，Go 服务继续监听 8080，再在另一个终端启动 `npm run dev --prefix web`。从 `http://localhost:5173/admin/` 使用后台，Vite 会代理 API、原图、缩略图和主题资源请求。

```bash
go vet ./...
TEST_DATABASE_URL='postgres://picdock:password@localhost:5432/picdock_test?sslmode=disable' go test -race ./...
npm test --prefix web
node --test picgo-plugin-picdock/index.test.js
```

集成测试会在测试数据库创建并删除隔离 schema，需要测试用户拥有 schema 创建权限。设置 `TEST_S3_ENDPOINT`、`TEST_S3_ACCESS_KEY`、`TEST_S3_SECRET_KEY` 后，同时验证 MinIO 与 S3 适配器。该测试 Endpoint 使用本地 HTTP MinIO。

CI 使用真实 PostgreSQL 和 MinIO 运行测试，构建前端、Go 二进制和 Docker 镜像，并通过 Compose 启动服务检查健康状态。OSS 适配器使用官方 SDK 和 HTTP 协议测试，实际阿里云账号的权限、Endpoint 与网络连通性需要在部署环境通过连接测试验证。

## 许可证

[Apache License 2.0](LICENSE)
