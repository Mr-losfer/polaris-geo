# 架构说明（ARCHITECTURE）

本文描述 Polaris GEO 的整体结构、模块职责、关键请求流、数据模型、统计口径、更新机制与扩展点。接口与字段以 [CONTRACT.md](CONTRACT.md) 为准，本文不重复全部字段定义。

## 1. 总体架构

单个 Go 二进制内聚合 HTTP 服务、SPA 管理后台、SEO 公开页、追踪脚本、AI 客户端与更新器；状态存储在本地 SQLite 文件。前端在构建期打包为静态资源，通过 `go:embed` 编入二进制，运行时无需 Node。

```mermaid
flowchart TD
    subgraph Client["浏览器 / AI 引擎 / 外部站点"]
        Admin["管理后台 SPA<br/>React + Vite"]
        Public["公开页面<br/>/blog/:slug"]
        Script["追踪脚本 /t.js<br/>第三方页面嵌入"]
        Crawler["搜索引擎 / AI 爬虫<br/>sitemap / robots / llms"]
    end

    subgraph Go["Go 单二进制 polaris (chi)"]
        MW["中间件<br/>JWT 认证 / CORS / 限流 / 日志"]
        API["api 包<br/>REST Handlers /api/v1/*"]
        SSR["webui 包<br/>embed SPA + 公开页 SSR"]
        TRK["tracker 包<br/>来源 / 引擎 / 设备识别"]
        AI["ai 包<br/>OpenAI 兼容客户端 + GEO 提示词"]
        STATS["stats 包<br/>聚合查询"]
        UPD["updater 包<br/>版本检测 / Docker 与二进制更新"]
        STORE["store 包<br/>迁移 + DAO"]
    end

    subgraph Data["持久化"]
        DB[("SQLite<br/>polaris.db (WAL)")]
        FS["数据目录 /app/data<br/>备份 / 临时文件"]
    end

    subgraph Ext["外部服务"]
        LLM["第三方 AI 接口<br/>OpenAI 兼容"]
        GH["GitHub Releases API"]
        GHCR["ghcr.io 镜像仓库"]
        Docker["Docker Engine API<br/>仅 Docker 模式更新"]
    end

    Admin -->|"/api/v1/* JSON / SSE"| MW
    Public --> SSR
    Script -->|"POST /api/v1/track"| MW
    Crawler --> SSR
    MW --> API
    API --> AI
    API --> STATS
    API --> UPD
    API --> STORE
    SSR --> STORE
    MW -->|"/api/v1/track"| TRK
    TRK --> STORE
    STATS --> STORE
    STORE --> DB
    AI --> LLM
    UPD --> GH
    UPD --> GHCR
    UPD --> Docker
    UPD --> FS
    UPD --> STORE
    SSR -->|"内嵌 /t.js 上报"| TRK
```

部署形态：

- **容器镜像**：多阶段构建，运行阶段为 Alpine，非 root 用户 `polaris`（UID/GID 10001），二进制 `/app/polaris`，数据卷 `/app/data`，监听 8080。
- **二进制**：同一二进制可直接在 Linux 运行，默认数据目录 `./data`。

## 2. 模块职责

| 包 / 目录 | 职责 | 关键约定 |
|---|---|---|
| `backend/cmd/polaris` | 程序入口：`polaris`（启动服务）、`polaris version`、`polaris self-update helper ...`（更新辅助进程） | ldflags 注入 `main.version` / `main.commit` / `main.buildTime` |
| `internal/config` | 读取环境变量、默认值、运行时信息（版本、提交、构建时间） | 默认值见契约第 7 节 |
| `internal/store` | 打开 SQLite（WAL + foreign_keys）、建表迁移、各表 DAO | 迁移只增不改；时间戳统一 Unix 秒 |
| `internal/ai` | OpenAI 兼容客户端（流式/非流式）、GEO 系统提示词、JSON 输出解析与容错、字数与阅读时长估算 | Base URL 统一规整为 `.../v1`；不信任模型生成的 JSON-LD，由后端构建 |
| `internal/tracker` | 从 UA / Referer / UTM 推导来源、AI 引擎、设备；机器人过滤；IP 哈希 | 纯函数为主，必须有单元测试 |
| `internal/stats` | KPI、环比、时间序列补零、来源/引擎/设备/页面聚合、访问明细查询 | 口径见第 5 节 |
| `internal/updater` | GitHub Release 检查、semver 比较、Docker 模式 helper 更新、二进制模式下载校验替换、任务与历史 | 任何失败写入 `jobs` 与 `update_history` |
| `internal/api` | chi 路由、认证/限流/CORS 中间件、所有 `/api/v1/*` handler、公开跳转 `/go/:slug` 与 `/r/:slug`、追踪接口 | 错误统一 `{"error","code"}` |
| `internal/webui` | `//go:embed all:dist` 嵌入前端；静态资源服务；SPA fallback；SSR 公开页 `/blog/:slug`、`/sitemap.xml`、`/robots.txt`、`/llms.txt`、`/t.js` | 公开页用 `html/template` 转义；Markdown 渲染关闭 unsafe |
| `frontend` | React 18 + TypeScript + Vite 5 管理后台 | 构建输出到 `backend/internal/webui/dist` |

## 3. 请求流

### 3.1 管理 API 请求

```mermaid
sequenceDiagram
    participant B as 浏览器 (SPA)
    participant MW as chi 中间件
    participant H as api handler
    participant S as store (SQLite)
    B->>MW: 请求 /api/v1/... (Bearer token)
    MW->>MW: 解析并校验 JWT；限流（登录/追踪）
    MW->>H: 注入用户上下文
    H->>H: 校验参数 / 业务规则
    H->>S: 读写（事务）
    S-->>H: 结果
    H-->>B: 200 JSON（或 4xx/5xx {"error","code"}）
```

- 认证：`POST /api/v1/auth/login`（或首次 `/auth/setup`）签发 HMAC-SHA256 JWT，有效期 7 天；前端存于本地并在每次请求带 `Authorization: Bearer`。401 时前端跳转 `/login`，未初始化时进入初始化流程。
- SSE 生成：`POST /api/v1/articles/generate/stream` 返回 `text/event-stream`，后端流式转发上游模型增量，结束时发送 `{"type":"done","article":{...}}` 并落库（或 `{"type":"error","message":"..."}`）。
- 批量生成：`POST /api/v1/keywords/batch-generate` 创建 `jobs` 记录并立即返回 `job_id`，后台 goroutine 逐条调用生成逻辑并更新 `progress`；前端轮询 `GET /api/v1/jobs/:id`。

### 3.2 公开页（SSR）

1. 请求 `GET /blog/:slug`，`webui` 按 slug 查询 `articles`，只接受 `status=published`。
2. 用 Go `html/template` 渲染完整 HTML：`<title>`、meta description、canonical（`site_url` + `/blog/:slug`）、OG/Twitter、JSON-LD（Article + FAQPage + BreadcrumbList，来自 `schema_json`，缺失则即时生成）、`<article>` 正文 `content_html`、FAQ `<details>`、发布日期/阅读时长/作者、CTA、相关文章 3 篇（同关键词优先）、内嵌 `/t.js`。
3. 未发布或不存在返回 404 简洁中文页并带 `noindex`。
4. `/sitemap.xml`、`/robots.txt`、`/llms.txt` 动态读取站点设置与已发布文章生成。
5. 非 API、非公开资源路径由 SPA fallback 返回内嵌 `index.html`。

### 3.3 追踪上报

1. 页面加载 `/t.js`，脚本读取/生成 `localStorage.polaris_vid`（访客 UUID）与 `sessionStorage.polaris_sid`（会话 ID）。
2. 以 `navigator.sendBeacon('/api/v1/track', json)` 上报（不支持时 `fetch(..., {keepalive:true})`），负载含 `event=pageview`、`path`、`title`、`referer`、`visitor_id`、`session_id`、`screen`、`language`；也可由 `window.Polaris.track(event, extra)` 上报 click 等事件。
3. 后端 `/api/v1/track`（公开、按 IP 120 次/分钟限流）：
   - 机器人 UA（bot / spider / crawler / headless 等）直接返回 204 不记录；
   - `tracker` 依据 Referer 主机、UTM `utm_source`、站点自身 host 推导 `source` 与 `engine`，依据 UA 推导 `device`；
   - 计算 `ip_hash`（IP + salt 的 SHA-256 前 16 位，不保存明文 IP）；
   - 写入 `visits`。若为站内 `/blog/:slug` 页面访问，可关联 `article_id`；若为跳转点击关联 `link_id`（由调用方上下文决定）。
4. `/api/v1/track/px.gif` 提供无 JS 场景的 1×1 GIF 像素上报。

### 3.4 短链跳转

1. `GET /go/:slug`（或 `/r/:slug`）查 `links`。
2. 校验 `status=active` 且未过期（`expires_at` 为空或大于当前时间）。
3. 命中：记录一条 `visits`（`event=click`、UA/Referer/来源推导、`ip_hash`、`link_id`），`links.clicks+1`、更新 `last_click_at`；按配置的 `utm_*` 合并追加到 `target_url`（保留原有 query），返回配置的 301/302 跳转。
4. 未命中/禁用/过期：返回简洁 404 HTML 页。

### 3.5 更新请求

- `GET /api/v1/system/updates/check`：调用 GitHub Releases API（可带 token），semver 比较当前版本与最新 Release，返回版本、更新说明、资产列表、`update_mode` 与 `can_auto_update`；网络失败或仓库无 Release 仍返回 200 并在 `error` 字段说明。
- `POST /api/v1/system/updates/apply`：创建 `jobs`（type=update）并异步执行，按环境选择 Docker 模式或二进制模式（见第 6 节）。不支持时返回 400 `update_unsupported`。
- 前端轮询 `GET /api/v1/system/updates/jobs/:id` 展示进度，`GET /api/v1/system/updates/history` 展示历史。

## 4. 数据库 ER 概览

SQLite，开启 `journal_mode=WAL` 与 `foreign_keys=ON`。完整 DDL 以 `backend/internal/store/migrations.go` 为准，字段名不可更改。所有时间字段为 Unix 秒（API 层转为 RFC3339 UTC 字符串）。

```mermaid
erDiagram
    users {
        INTEGER id PK
        TEXT username UK
        TEXT password_hash
        TEXT role
        INTEGER created_at
        INTEGER last_login_at
    }
    settings {
        TEXT key PK
        TEXT value
        INTEGER updated_at
    }
    keywords {
        INTEGER id PK
        TEXT keyword UK
        TEXT intent
        TEXT target_url
        INTEGER priority
        TEXT status
        TEXT locale
        INTEGER created_at
        INTEGER updated_at
    }
    articles {
        INTEGER id PK
        INTEGER keyword_id FK
        TEXT keyword
        TEXT title
        TEXT slug UK
        TEXT meta_description
        TEXT excerpt
        TEXT content_md
        TEXT content_html
        TEXT faq_json
        TEXT schema_json
        TEXT status
        TEXT model
        INTEGER word_count
        INTEGER reading_minutes
        TEXT target_url
        TEXT error
        INTEGER created_at
        INTEGER updated_at
        INTEGER published_at
    }
    links {
        INTEGER id PK
        TEXT slug UK
        TEXT target_url
        TEXT title
        INTEGER redirect_type
        TEXT utm_source
        TEXT utm_medium
        TEXT utm_campaign
        TEXT status
        INTEGER expires_at
        INTEGER clicks
        INTEGER last_click_at
        INTEGER created_at
        INTEGER updated_at
    }
    visits {
        INTEGER id PK
        INTEGER ts
        TEXT event
        TEXT path
        TEXT title
        TEXT referer
        TEXT source
        TEXT engine
        TEXT device
        TEXT visitor_id
        TEXT session_id
        TEXT ip_hash
        TEXT ua
        TEXT country
        INTEGER article_id FK
        INTEGER link_id FK
        TEXT meta_json
    }
    jobs {
        INTEGER id PK
        TEXT type
        TEXT status
        INTEGER progress
        TEXT message
        TEXT payload_json
        INTEGER created_at
        INTEGER finished_at
    }
    update_history {
        INTEGER id PK
        TEXT from_version
        TEXT to_version
        TEXT mode
        TEXT status
        TEXT message
        INTEGER created_at
    }
    audit_logs {
        INTEGER id PK
        INTEGER user_id
        TEXT action
        TEXT detail
        TEXT ip
        INTEGER created_at
    }

    keywords ||--o{ articles : "keyword_id (删除关键词时置 NULL)"
    articles ||--o{ visits : "article_id (公开页访问)"
    links ||--o{ visits : "link_id (跳转点击)"
```

要点：

- `settings` 为键值表，站点设置、AI 配置、更新配置、加密后的密钥与自动生成的 `auth.secret` 都以 JSON 或密文形式存放；`ai.api_key` 与 `update.token` 永不以明文出现在响应、日志或其它字段中。
- `articles.keyword_id` 删除关键词时置 NULL，`articles.keyword` 保留关键词文本用于展示。
- 索引：`visits(ts)`、`visits(event, ts)`、`visits(source, ts)`、`visits(article_id)`、`visits(link_id)`、`articles(status, published_at)`、`articles(keyword_id)`、`links(slug)`。
- `modernc.org/sqlite` 纯 Go 驱动，建议保持单写连接（`SetMaxOpenConns(1)`）以避免 `SQLITE_BUSY`，WAL 下读多写一足够本应用负载。

## 5. 统计口径

时间区间由 `range=7d|30d|90d` 或 `from=YYYY-MM-DD&to=YYYY-MM-DD` 指定，按站点配置时区分桶为「天」。

| 指标 | 口径 |
|---|---|
| PV | 区间内 `visits` 中 `event='pageview'` 的条数（`/dashboard/overview` 的 `kpis.pv`） |
| UV | 区间内 `event='pageview'` 记录按 `visitor_id` 去重；`visitor_id` 为空时用 `ip_hash` 去重 |
| 点击 clicks | 区间内 `event='click'` 的条数（含短链跳转点击与页面内 `Polaris.track('click')`） |
| CTR | `clicks / pv`，范围 0–1，保留 4 位小数；`pv=0` 时为 0 |
| AI 来源占比 ai_share | `ai_pv / pv`，其中 `ai_pv` 为 `source='ai'` 的 pageview 数 |
| 来源分类 source | `ai`（AI 搜索）/ `search`（自然搜索）/ `direct`（直接访问）/ `social`（社交媒体）/ `external`（外部引荐）。`sources` 数组固定输出这五类中文名，值为 0 的省略 |
| AI 引擎 engine | 由 Referer 主机识别出的 AI 产品名（ChatGPT、Perplexity、Gemini、Claude、Copilot、豆包、Kimi、DeepSeek、腾讯元宝、文心一言、通义千问、秘塔、Grok 等）；`engines` 按访问量降序取前 10，仅输出出现次数 >0 的项 |
| 传统搜索引擎 | Google、百度、Bing、搜狗、360、Yandex、DuckDuckGo 等归入 `source=search`，同时记录对应 `engine` |
| 文章 views | 该文章公开页（`/blog/:slug`）产生的 pageview 数（通过 `article_id` 关联） |
| 文章 clicks | 该文章页上下文中触发的 `event='click'` 数 |
| 环比 deltas | 与紧邻的上一等长周期比较：`(cur - prev) / prev * 100`，保留 1 位小数；`prev = 0` 时为 `null` |
| timeseries | 区间内每一天必须补齐，无数据的天填 0；每项含 `date`、`pv`、`uv`、`clicks` |
| Top 榜单 | `top_articles` 按 views 降序；`top_links` 按 clicks 降序；`top_keywords` 按关联文章数与访问量聚合 |

补充约定：

- 机器人流量在写入前过滤，不进入任何统计。
- `source` 判定优先级：站内 Referer → `direct`；UTM `utm_source` 可辅助判定；外部 Referer 先匹配 AI 引擎列表，再匹配搜索引擎列表，再匹配社交媒体列表，其余为 `external`。
- 趋势图默认以 `range` 的天数生成连续日期序列；`from/to` 自定义范围同样补零。

## 6. 更新机制时序

版本检查基于 GitHub Releases：`GET https://api.github.com/repos/<update.repo>/releases/latest`，semver 比较（去掉 `v` 前缀）。Release 资产命名约定：

- 二进制：`polaris_<version>_linux_amd64.tar.gz`、`polaris_<version>_linux_arm64.tar.gz`（`<version>` 含 `v` 前缀，如 `polaris_v0.1.0_linux_amd64.tar.gz`）；
- 校验：`checksums.txt`（`sha256sum` 格式，每行 `<hash>  <filename>`）；
- 镜像：`ghcr.io/<owner>/<repo>:<version>` 与 `:latest`。

### 6.1 模式判定

- `docker`：`/.dockerenv` 存在且 `/var/run/docker.sock` 可访问。
- `binary`：非容器环境，且当前可执行文件所在路径可写。
- 均不满足：`can_self_update=false`，`apply` 返回 400 `update_unsupported`，前端提示手动命令。

### 6.2 Docker 模式（helper 容器重建）

设置环境变量更新时也能把宿主机 Docker socket 透传给 helper。整体思路是「新容器负责换掉旧容器」，因为容器无法在运行中可靠地删除并重建自身：

```mermaid
sequenceDiagram
    participant U as 用户 (后台)
    participant App as 旧容器 polaris
    participant Job as updater job (goroutine)
    participant D as Docker Engine API (/var/run/docker.sock)
    participant H as helper 容器 (同镜像)
    participant DB as SQLite /app/data

    U->>App: POST /api/v1/system/updates/apply {version}
    App->>D: 读取旧容器配置 (inspect: 环境变量、挂载、网络、重启策略、端口)
    App-->>U: {job_id, mode:"docker"}
    App->>Job: 异步执行
    Job->>DB: 写 jobs(running) 与 update_history
    Job->>D: 拉取 ghcr.io/<repo>:<version>
    Job->>D: 创建 helper 容器（同一镜像，挂载 docker.sock 与同一数据卷，命令 /app/polaris self-update helper --target <旧id> --name <name> --image <新镜像>）
    Job->>H: 启动 helper，旧容器随后停止
    H->>D: 停止旧容器 → 重命名旧容器 → 删除旧容器（或保留为回滚备份）
    H->>D: 按原配置（env/volumes/ports/network/restart）用新镜像创建同名容器
    H->>D: 启动新容器
    alt 创建或启动失败
        H->>D: 用旧镜像与原配置重建并启动，恢复服务
        H->>DB: 写 jobs(failed) 与 update_history(failed, message)
    else 成功
        H->>DB: 写 jobs(done) 与 update_history(success)
    end
```

要点与注意：

- helper 容器必须能访问 `/var/run/docker.sock` 与数据卷；在 compose 中默认关闭 socket 挂载，开启方式与权限风险见 [DEPLOY.md](DEPLOY.md)。
- helper 完成后通常自行退出，由 Docker 清理；新容器继续使用原有数据卷，无需迁移数据。
- 旧容器不一定要保留；若采用「重命名 + 短暂保留」策略，失败时可用旧镜像回滚。
- 需要把原因（拉取失败、无权限访问 socket、创建失败等）写进 job 的 `message`，便于前端展示。常见失败原因之一是容器内非 root 用户无权访问属主 `root:docker`、权限 0660 的 socket。

### 6.3 二进制模式

1. 根据 `runtime.GOARCH` 选择资产 `polaris_<version>_linux_<arch>.tar.gz` 与 `checksums.txt`，下载到临时目录（数据目录或系统临时目录）。
2. 校验 SHA-256，解压出 `polaris`。
3. 将当前可执行文件路径的旁边写入临时文件（`<path>.new`），设置可执行权限；用 `rename` 原子替换原文件（同文件系统）。
4. 写入 `update_history` 与 `jobs` 状态，随后 `syscall.Exec` 以相同参数与环境变量重启自身。
5. 任一环节失败：保留原二进制、清理临时文件，写入 `update_history(status=failed)` 与 job message。

### 6.4 失败回滚与记录

- 两种模式都以 `update_history` 记录 `from_version → to_version`、`mode`、`status`、`message`、`created_at`。
- 进程在更新中途崩溃时，原数据与旧二进制（Docker 模式下旧容器/旧镜像）仍可恢复；升级前备份数据目录是最稳妥的保障。
- 前端「版本与更新」页展示当前版本/提交/构建时间、更新日志、实时进度与历史，不支持更新时给出手动命令提示。

## 7. 扩展点

### 7.1 新增来源 / 引擎识别

- 修改 `backend/internal/tracker` 中的主机匹配表（AI 引擎、搜索引擎、社交媒体各自一张表，主机匹配规则为后缀/精确匹配，注意 `google.*` 这类通配）。
- 在对应表的注释与 `docs/API.md` 的引擎列表中同步说明；为 `tracker` 增加针对新域名的表驱动单测（含带路径、带端口、大小写混合、站内 referer 等用例）。
- 不需要改数据库 schema；已有 `engine` 字段为文本，统计聚合按值分组自动生效。
- 如涉及新的来源大类，需要同时修改契约第 5.8 节、`stats` 的固定五类输出与前端来源文案。

### 7.2 新增 AI Provider

- 只要兼容 OpenAI `chat/completions` 协议，无需改代码：用户在「AI 配置」中填写对应的 Base URL 与模型名即可。
- 若需要适配非 OpenAI 协议的特殊字段或鉴权方式：在 `internal/ai` 中扩展客户端请求构造（保持 `base_url` 规整逻辑与流式 SSE 透传行为一致），在设置中增加 provider 字段时同步更新契约第 5.2 节与 `docs/API.md`，前端在 AI 配置页补充选项。
- 任何新 provider 都不改变「模型只输出 JSON、后端不信任模型 JSON-LD、失败降级草稿」的安全约定。

### 7.3 新增公开页 / SEO 端点

- 在 `internal/webui` 中新增 `html/template` 模板与路由，并在 SPA fallback 之前注册，避免被 `index.html` 吞掉。
- 公开页如需被索引，必须同步加入 `sitemap.xml`；需要让 AI 引擎发现的内容同步输出到 `llms.txt`。
- 遵守安全约定：所有用户内容经 `html/template` 转义；Markdown 渲染保持 `html.WithUnsafe()` 关闭；404 页带 `noindex`。
- 新增公开端点需要在契约第 5.9 节登记，并补充 `/robots.txt` 的允许/禁止策略（如有必要）。

### 7.4 其它常见扩展

- **新增数据表或字段**：只增不改，迁移使用 `CREATE TABLE IF NOT EXISTS`，新列通过 `ALTER TABLE ... ADD COLUMN` 兼容旧库；同步更新契约第 4 节、`docs/ARCHITECTURE.md` ER 图与 `docs/API.md`。
- **新增后台接口**：遵循 `/api/v1` 前缀、统一错误体、分页结构；需要认证的接口在路由组上挂认证中间件；同步更新契约与 `docs/API.md`。
- **新增统计维度**：在 `stats` 中实现聚合查询，时间序列需补零；明确口径并写入契约与本文第 5 节。
