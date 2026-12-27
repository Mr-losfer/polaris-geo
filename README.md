# Polaris GEO

> 面向品牌的 GEO（生成式引擎优化）/ SEO 智能增长平台 — 一个 Go 二进制，内置后台、AI 内容引擎、自托管追踪与 SEO 公开层。

Polaris GEO 帮你在一个自托管的控制台里完成：**用 AI 批量生产符合 GEO 方法论的品牌内容 → 发布为对搜索引擎与 AI 引擎友好的公开页面 → 用自带追踪脚本看清来自 ChatGPT、Perplexity、豆包等 AI 搜索和传统搜索的流量 → 基于数据持续迭代关键词与内容**，并通过跳转短链把内容与投放链接的点击统一纳入统计。

- 单二进制交付：后端 Go 内嵌 React 前端，SQLite 存储，零外部依赖。
- 数据完全自托管：访问日志、文章、密钥都在你自己的服务器上。
- 对 AI 友好：公开页服务端渲染完整 meta / OG / JSON-LD，并提供 `/llms.txt`。

## 功能特性

### GEO 内容引擎
- 接入任意 OpenAI 兼容协议模型（OpenAI、DeepSeek、Kimi、通义千问、Ollama 本地模型等），可随时切换模型、配置系统提示词。
- 关键词驱动生成 GEO 文章：结论前置、问题式小标题、步骤/对比表、至少 5 条 FAQ、证据与数据占位提示。
- 自动生成 `Article + FAQPage + BreadcrumbList` JSON-LD，输出可直接发布的 HTML。
- 支持同步生成、流式生成（SSE 实时预览）与关键词批量异步生成（进度可查）。
- 生成结果全部可由人工编辑、修改 FAQ、调整 meta 后再发布；模型输出异常时降级为草稿，不丢内容。

### 关键词与内容管理
- 关键词库：意图分类（informational / commercial / transactional / brand）、优先级、目标 URL、多语言 locale、批量导入。
- 文章管理：草稿 / 已发布 / 失败状态，Markdown 编辑与实时预览，一键发布 / 下线，每篇文章的浏览量与点击量。
- SEO 公开层：`/` 服务端渲染的公开首页（品牌介绍、能力说明、最新文章、JSON-LD）、`/blog/:slug` 服务端渲染文章页（canonical、OG、Twitter Card、JSON-LD、相关文章、CTA 按钮），自动生成 `/sitemap.xml`、`/robots.txt`、`/llms.txt`；管理后台独立在 `/admin`。

### 数据与追踪
- 自托管追踪脚本 `/t.js`：一行 `<script>` 接入，自动记录 PV、UV、来源、设备、AI 引擎。
- 识别 AI 搜索来源：ChatGPT、Perplexity、Gemini、Claude、Copilot、豆包、Kimi、DeepSeek、腾讯元宝、文心一言、通义千问、秘塔、Grok 等。
- 来源五分类：AI 搜索 / 自然搜索 / 直接访问 / 社交媒体 / 外部引荐；支持传统搜索引擎与社媒识别。
- 智能跳转 `/go/:slug`、`/r/:slug`：301/302、UTM 参数自动追加、过期时间、点击计数，适合文章内链与投放链接。
- 统计面板：PV/UV/点击/AI 来源占比 KPI 与环比、按天趋势、来源与引擎占比、Top 文章 / 链接 / 关键词、访问明细与筛选。

### 收录提交（多引擎对接与自动提交）
- **免配置通道**：IndexNow（系统自动生成 32 位 key，固定托管在 `/indexnow.txt`、`/indexnow-key.txt` 与 `/{key}.txt`，一次通知 Bing / Yandex / Naver / Seznam / Yep 等成员）、百度自动推送 JS（公开文章页自动注入官方 `push.js`）、自动更新的 `/sitemap.xml`。
- **Token / API Key 通道**：百度普通收录 API（官方 HTTP 端点，自动处理百度不解析 URL 编码 site 参数的问题）、Bing URL Submission API、Google Indexing API（Service Account OAuth2）、360 搜索主动推送，以及自定义 Webhook（可适配搜狗、神马、自建分发服务）。
- **自动化**：文章发布/更新后异步提交，定时补提交失败引擎；按 URL + 引擎 + 更新时间去重，避免重复消耗配额；支持手动批量提交与单引擎连通测试。
- **提交统计**：后台「收录提交」与统计面板展示 KPI、按引擎分布、按天趋势、提交日志（时间/URL/触发方式/状态/HTTP/消息）。
- 合规说明：提交只是通知引擎抓取，不保证收录或排名；Google Indexing API 主要面向限时内容，普通网页请配合 sitemap 与 Search Console；AI 搜索引擎无公开 URL 提交 API，可通过 `/llms.txt` 与 `/sitemap.xml` 提升可发现性。详见 [docs/SUBMISSIONS_CONTRACT.md](docs/SUBMISSIONS_CONTRACT.md)。

### 运维与安全
- 版本检测与一键更新：自动比对 GitHub Release，Docker 模式重建容器，二进制模式原子替换并重启，保留更新历史。
- 密钥加密存储：AI API Key、GitHub Token 使用 AES-256-GCM 加密落库，接口只返回掩码。
- 单二进制 / Docker 多架构镜像（linux/amd64、linux/arm64），非 root 容器运行，内置健康检查。
- 可选的响应式暗色主题、移动端适配。

## 界面预览

![登录页](docs/screenshots/login.png)

![统计面板](docs/screenshots/dashboard.png)

![文章管理](docs/screenshots/articles.png)

> 以上为首次部署后的实际界面（黑 / 蓝 / 白三色、亮色主题，支持深色模式与移动端自适应）。

## 一键部署（Docker）

### 方式 A：Docker Compose（推荐）

前提：已安装 Docker 与 Docker Compose v2。

```bash
git clone https://github.com/Mr-losfer/polaris-geo.git && cd polaris-geo
cp .env.example .env        # 建议修改 POLARIS_SECRET：openssl rand -base64 32
docker compose pull && docker compose up -d
# 若要以本地源码构建：docker compose up -d --build
```

不克隆源码、仅获取部署文件时：

```bash
curl -fsSL -o docker-compose.yml https://raw.githubusercontent.com/Mr-losfer/polaris-geo/main/docker-compose.yml
curl -fsSL -o .env.example https://raw.githubusercontent.com/Mr-losfer/polaris-geo/main/.env.example
cp .env.example .env && docker compose pull && docker compose up -d
```

### 方式 B：Docker 单容器（无需 compose / 源码）

```bash
docker run -d --name polaris-geo --restart unless-stopped \
  -p 8080:8080 -v polaris-geo-data:/app/data \
  ghcr.io/mr-losfer/polaris-geo:latest
```

生产建议显式设置管理员与固定密钥（**重建容器时必须复用同一个 `POLARIS_SECRET`**，否则已加密的密钥与登录态会失效）：

```bash
docker run -d --name polaris-geo --restart unless-stopped \
  -p 8080:8080 -v polaris-geo-data:/app/data \
  -e POLARIS_SECRET="$(openssl rand -base64 32)" \
  -e POLARIS_ADMIN_USER=admin \
  -e POLARIS_ADMIN_PASSWORD='改成强密码' \
  ghcr.io/mr-losfer/polaris-geo:v0.1.0
```

检查运行状态：`docker ps --filter name=polaris-geo`、`curl -s http://localhost:8080/api/v1/system/status`。

`http://localhost:8080` 是公开的 SEO/GEO 首页，管理后台入口为 `http://localhost:8080/admin`。按以下步骤完成首次配置：

1. **初始化管理员**：首次访问 `/admin` 会进入初始化页，设置管理员用户名与密码（也可在 `.env` 中通过 `POLARIS_ADMIN_USER` / `POLARIS_ADMIN_PASSWORD` 预先指定）。
2. **配置 AI**：进入「设置 → AI 配置」，填写 Base URL（如 `https://api.openai.com/v1`）、API Key、模型名，点击「测试连接」确认可用后保存。
3. **配置站点**：进入「设置 → 站点与品牌」，填写站点名称、站点 URL（如 `https://geo.example.com`，用于生成 canonical 与 sitemap）、品牌名与默认 CTA。
4. **添加关键词并生成第一篇 GEO 文章**：进入「关键词库」添加 1–5 个目标关键词 → 点击「生成文章」（或到「文章管理 → AI 生成」选择关键词、角度、篇幅）→ 预览并编辑正文 → 发布。
5. **接入追踪脚本**：在「设置 → 站点与品牌」开启追踪后，将下面代码放到需要统计的站点 `<head>` 中：

```html
<script defer src="https://geo.example.com/t.js"></script>
```

发布后的文章公开地址为 `https://geo.example.com/blog/<slug>`，可在文章详情页复制链接；跳转链接为 `https://geo.example.com/go/<slug>`。

> 追踪脚本会自动上报当前页面浏览量，并提供 `window.Polaris.track('click', { label: '...' })` 供按钮/链接埋点。`/blog/:slug` 公开页已自动内嵌脚本。

## 本地开发

前提：Go 1.21+、Node 22+、npm。

```bash
# 一条命令同时启动后端 :8080 与前端 :5173（Vite 代理 /api）
./scripts/dev.sh

# 或分别启动
cd backend && go run ./cmd/polaris          # 后端，默认 DB ./data/polaris.db
cd frontend && npm ci && npm run dev        # 前端 http://localhost:5173

# 校验与构建
cd backend && go vet ./... && go test ./...
./scripts/build.sh                          # 前端 + 后端单二进制 → backend/bin/polaris
./scripts/build.sh && ./backend/bin/polaris version
```

前端构建产物输出到 `backend/internal/webui/dist`，由后端通过 `go:embed` 嵌入；该目录已有 `.gitkeep` 保证未构建时也能编译。更多约定见 [AGENTS.md](AGENTS.md)。

## 配置（环境变量）

| 变量 | 默认值 | 说明 |
|---|---|---|
| `POLARIS_ADDR` | `:8080` | 监听地址 |
| `POLARIS_DB_PATH` | `./data/polaris.db`（容器内 `/app/data/polaris.db`） | SQLite 数据库文件路径 |
| `POLARIS_SECRET` | 首次启动随机生成并持久化 | 主密钥：JWT 签名 + API Key/Token 加密；更换后需重新填写已加密的密钥 |
| `POLARIS_ADMIN_USER` | 空 | 可选，首次启动无用户时创建管理员 |
| `POLARIS_ADMIN_PASSWORD` | 空 | 可选，配合上一项使用 |
| `POLARIS_LOG` | `info` | 日志级别：`debug` / `info` / `warn` / `error` |
| `POLARIS_GITHUB_REPO` | `Mr-losfer/polaris-geo` | 版本检测与更新默认仓库（`owner/repo`） |
| `POLARIS_CORS_ORIGINS` | 空 | 可选，逗号分隔的跨域允许 Origin；同源部署留空即可 |
| `POLARIS_PORT` | `8080` | 仅 Compose：宿主机映射端口 |

其余配置（AI 模型、站点信息、更新仓库与 Token、追踪开关等）均在后台「设置」页面中维护，无需重启。完整示例见 [.env.example](.env.example)。

## 追踪与公开页

| 路径 | 说明 |
|---|---|
| `/` | 公开首页（服务端渲染）：品牌介绍、GEO 能力说明、最新已发布文章、WebSite/Organization/WebPage JSON-LD；`site.tracking_enabled` 开启时注入 `/t.js`。 |
| `/admin`、`/admin/*` | 管理后台 SPA（登录、文章、关键词、链接、统计、设置）。旧路径 `/login`、`/articles` 等会 301 到 `/admin` 前缀。 |
| `/t.js` | 公开追踪脚本（缓存 5 分钟）。自动记录 pageview，暴露 `window.Polaris.track` 用于点击埋点。 |
| `/api/v1/track` | 公开上报接口（POST JSON），按 IP 限流；浏览器优先用 `sendBeacon`。 |
| `/api/v1/track/px.gif` | 像素上报接口（1×1 GIF），用于不支持 JS 的场景。 |
| `/blog/:slug` | 已发布文章的服务端渲染公开页，含完整 SEO meta 与 JSON-LD；未发布或不存在返回 404。 |
| `/sitemap.xml` | 自动站点地图（首页 + 全部已发布文章）。 |
| `/robots.txt` | 允许抓取，封禁 `/api/` 与 `/go/`，声明 sitemap 地址。 |
| `/llms.txt` | 面向大模型的站点说明与最新 50 篇已发布文章索引（Markdown 格式）。 |
| `/go/:slug`、`/r/:slug` | 短链跳转（301/302），记录点击并追加 UTM；过期或禁用返回简洁 404 页。 |
| `/indexnow.txt`、`/indexnow-key.txt`、`/{key}.txt` | IndexNow 域名所有权验证文件（返回当前 key 原文）。 |
| `/BingSiteAuth.xml` | Bing 站长验证文件；在「设置 → 站点与品牌」粘贴验证 XML 或上传该文件后自动托管，未配置返回 404。 |
| `/<验证文件名>` | 站长验证文件托管：后台「站点与品牌 → 搜索引擎验证」上传 `google<code>.html`、`baidu_verify_*.html`、`sogou_verify_*.html`、`so_verify_*.txt`、`BingSiteAuth.xml` 等后，自动在根路径原样提供。 |
| `<head>` 验证标签 | 后台「站点与品牌 → HTML 标签验证」粘贴 `<meta name="...-site-verification" content="...">` 后，自动注入公开首页与文章页 `<head>`。 |

## 接入第三方 AI

后台「设置 → AI 配置」中填写 Base URL、API Key 与模型名即可，所有兼容 OpenAI `chat/completions` 协议的服务均可使用：

| 服务 | Base URL | 模型示例 |
|---|---|---|
| OpenAI | `https://api.openai.com/v1` | `gpt-4o-mini` |
| DeepSeek | `https://api.deepseek.com/v1` | `deepseek-chat` |
| Kimi（Moonshot） | `https://api.moonshot.cn/v1` | `moonshot-v1-8k` |
| 通义千问（DashScope 兼容模式） | `https://dashscope.aliyuncs.com/compatible-mode/v1` | `qwen-plus` |
| 本地 Ollama | `http://host.docker.internal:11434/v1` | `llama3.1` 等本地已拉取模型 |

- Base URL 容错：填 `https://api.xxx.com`、`.../v1` 或 `.../v1/chat/completions` 均可，后端会统一规整。
- 容器内访问宿主机上的 Ollama 请使用 `host.docker.internal`（Linux 需在 compose 中加 `extra_hosts: ["host.docker.internal:host-gateway"]`）或宿主机局域网 IP。
- 填入后点击「测试连接」可验证连通性并拉取可用模型列表。
- **推理型模型**（返回 `reasoning_content` 先思考再输出，如 Hy4.1-flash、DeepSeek 推理版等）：默认 `max_tokens=16384`，如长文仍被截断，可继续调高；系统会自动跳过心跳与思考内容，只展示与落库正式输出，并在额度不足时给出明确提示。

## 版本更新

- **自动更新（Docker 模式）**：需要把 `/var/run/docker.sock` 挂载进容器（默认在 `docker-compose.yml` 中注释掉）。开启后，后台「设置 → 版本与更新」检测到新版本可一键拉取 `ghcr.io/mr-losfer/polaris-geo:<tag>` 并通过 helper 容器重建自身。挂载 socket 会显著扩大攻击面，只建议在可信环境开启；非 root 容器还需额外授权访问 socket（见 [docs/DEPLOY.md](docs/DEPLOY.md)）。
- **自动更新（二进制模式）**：直接运行二进制且当前文件可写时，自动下载 Release 资产 `polaris_<version>_linux_<arch>.tar.gz` 校验后原子替换并重启。
- **手动更新（Compose）**：`docker compose pull && docker compose up -d`（数据卷 `polaris-geo-data` 自动保留）。
- **手动更新（单容器）**：先 `docker pull ghcr.io/mr-losfer/polaris-geo:latest`，再 `docker rm -f polaris-geo`，用上文相同的 `docker run` 参数重新创建容器（务必复用同一 `POLARIS_SECRET` 与数据卷）。
- **手动更新（二进制）**：下载 Release 压缩包替换二进制后重启服务。
- 生产环境建议先备份数据目录，再执行更新。详见 [docs/DEPLOY.md](docs/DEPLOY.md)。

## 架构简图

```
                 ┌──────────────────────────── 浏览器 ────────────────────────────┐
                 │  管理后台 SPA (React, 内嵌 index.html)                          │
                 │  公开页: /blog/:slug (SSR)  /t.js  /go/:slug  /sitemap.xml ...  │
                 └───────────────┬───────────────────────────────┬─────────────────┘
                                 │ /api/v1/*                     │ HTML / 静态 / 追踪
                 ┌───────────────▼───────────────────────────────▼─────────────────┐
                 │                    Go 单二进制 (chi router)                      │
                 │  api(认证/JWT/限流)  ai(OpenAI 兼容)  tracker(来源识别)          │
                 │  stats(聚合)  updater(版本检测/更新)  webui(embed + SSR 公开页)  │
                 └───────────────────────────────┬─────────────────────────────────┘
                                                 │ database/sql (modernc sqlite, WAL)
                                       ┌─────────▼─────────┐
                                       │  SQLite polaris.db │  users / settings / keywords /
                                       │  (/app/data)       │  articles / links / visits / jobs /
                                       └────────────────────┘  update_history / audit_logs
```

更详细的模块职责、请求流、ER 概览与更新时序见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## 安全说明

- 所有管理接口除公开接口外均需 `Authorization: Bearer <token>`；登录失败按 IP 限流。
- AI API Key 与 GitHub Token 使用 AES-256-GCM 加密存储，接口只返回掩码；请妥善保管 `POLARIS_SECRET` 并备份数据卷。
- 公开页与追踪脚本始终同源部署；如通过反向代理对外，请配置 HTTPS（Nginx / Caddy 示例见部署文档）。
- Markdown 渲染不启用原始 HTML（`WithUnsafe` 关闭），避免存储型 XSS；模板通过 Go `html/template` 转义。
- 建议将后台放在内网或加访问控制；不要将 `.env`、数据库文件、`docker.sock` 暴露给不可信环境。
- 一键更新会重启服务，请先在测试环境验证并做好备份。

## 文档索引

- [docs/CONTRACT.md](docs/CONTRACT.md) — 工程契约（接口、Schema、设计、部署的唯一基准）
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — 架构、模块职责、请求流、更新时序、扩展点
- [docs/API.md](docs/API.md) — 全部 HTTP 接口说明与 curl 示例
- [docs/DESIGN.md](docs/DESIGN.md) — 设计系统与组件规范
- [docs/DEPLOY.md](docs/DEPLOY.md) — 部署、反向代理、备份恢复、升级回滚、排查
- [AGENTS.md](AGENTS.md) — 面向 AI 编码助手与开发者的开发约定与流程
- [CHANGELOG.md](CHANGELOG.md) — 版本变更记录

## License

[MIT](LICENSE) © Mr-losfer
