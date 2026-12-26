# Polaris GEO — 工程契约（v1.0）

> 本文件是后端、前端、部署三条线的唯一接口基准。任何实现与本文件冲突的地方，以本文件为准；确需变更，先改本文件再做实现。
>
> **异步生成补充（v0.1.4）**：`POST /api/v1/articles/generate/async` 与 `POST /api/v1/articles/generate` 请求体一致，返回 `202 {"job_id","status","message"}`；`GET /api/v1/jobs/:id` 的 DTO 增加可选 `result` 字段（`article_id`、`article_title`、`article_slug`、`article_status`、`word_count`）。后台「AI 生成」默认使用此模式，避免长连接超时。
>
> **增量契约**：收录提交（各搜索引擎对接、自动提交、提交统计）见 [docs/SUBMISSIONS_CONTRACT.md](SUBMISSIONS_CONTRACT.md)，与本文档共同构成完整接口基准。

## 1. 产品定位

**Polaris GEO**（北极星 GEO）— 面向品牌的 GEO（生成式引擎优化）/ SEO 智能增长平台。

核心能力：
1. **AI 内容引擎**：基于关键词自动生成 GEO 文章（结论前置、结构化小标题、FAQ、数据/证据占位、JSON-LD），支持任何 OpenAI 兼容协议的第三方模型。
2. **关键词管理**：关键词库、意图分类、优先级、目标 URL、批量导入。
3. **收录与流量统计**：自托管追踪脚本，记录 PV/UV、来源分类（AI 搜索 / 自然搜索 / 直接访问 / 社交媒体 / 外部引荐）、AI 引擎识别（ChatGPT、Perplexity、Gemini、Claude、豆包、Kimi、DeepSeek、元宝、文心、通义、秘塔、Copilot 等）与设备、页面、点击。
4. **智能路由 / 可收录地址重定向**：`/go/:slug`、`/r/:slug` 301/302 跳转，支持 UTM 追加、过期时间、点击统计，供文章内链与投放链接使用。
5. **SEO 公开层**：已发布文章的服务端渲染公开页 `/blog/:slug`（完整 meta / OG / JSON-LD Article + FAQPage + BreadcrumbList）、`/sitemap.xml`、`/robots.txt`、`/llms.txt`。
6. **版本检测与一键更新**：后台对接 GitHub 仓库，检测 Release 新版本，支持 Docker 模式（重建容器）与二进制模式（替换并重启）。
7. **统计面板**：KPI 卡、趋势、来源占比、引擎分布、Top 文章/链接/关键词、实时访问、访问明细。

## 2. 技术栈与目录

- 后端：Go 1.21+，路由 `github.com/go-chi/chi/v5`，SQLite `modernc.org/sqlite`（纯 Go，无 CGO），Markdown `github.com/yuin/goldmark`，密码 `golang.org/x/crypto/bcrypt`。JWT 用自实现 HMAC-SHA256 token。
- 前端：React 18 + TypeScript + Vite 5 + react-router-dom v6，**手写 CSS 变量设计系统 + 自绘 SVG 图表**（不引 UI 库/图表库，保证极简与轻量）。
- 前端构建产物输出到 `backend/internal/webui/dist`，由 Go `//go:embed all:dist` 嵌入，单二进制交付。
- 数据库文件：`POLARIS_DB_PATH`，默认 `./data/polaris.db`。

```
polaris-geo/
├── AGENTS.md
├── README.md
├── Dockerfile
├── docker-compose.yml
├── .github/workflows/{ci.yml,release.yml}
├── docs/{CONTRACT.md,SUBMISSIONS_CONTRACT.md,ARCHITECTURE.md,API.md,DESIGN.md,DEPLOY.md}
├── scripts/{dev.sh,update.sh?}
├── backend/
│   ├── go.mod (module github.com/Mr-losfer/polaris-geo/backend)
│   ├── cmd/polaris/main.go          # 入口：server / self-update helper 子命令 / version
│   └── internal/
│       ├── config/    # 环境变量、编译期版本
│       ├── store/     # SQLite 打开、迁移、各表 DAO
│       ├── ai/        # OpenAI 兼容客户端 + GEO 提示词 + 输出解析
│       ├── tracker/   # 来源/引擎识别 UA Referer 分类
│       ├── stats/     # 统计聚合查询
│       ├── submitter/ # 各搜索引擎/自定义 Webhook 提交引擎（v0.1.2）
│       ├── updater/   # GitHub Release 检查、Docker/二进制更新
│       ├── api/       # HTTP handlers、中间件、路由
│       └── webui/     # go:embed dist + SPA fallback
└── frontend/
    ├── package.json   # name: polaris-geo-web
    ├── vite.config.ts # outDir: ../backend/internal/webui/dist, proxy /api -> http://localhost:8080
    ├── tsconfig.json / index.html
    └── src/...
```

## 3. 设计系统（黑 / 蓝 / 白，仅此三色系）

```css
:root {
  --bg: #ffffff; --bg-subtle: #f5f7fa; --surface: #ffffff;
  --ink: #0a0d12; --ink-2: #2b3340; --muted: #5b6472; --line: #e6e9ef;
  --brand: #1d5bff; --brand-ink: #0b3fcc; --brand-soft: #eaf0ff;
  --nav-bg: #0a0d12; --nav-fg: #f5f7fa; --nav-muted: #8b95a7; --nav-line: #1e2530;
  --ok: #0a7f4f; --warn: #9a6700; --danger: #b42318;
  --radius: 12px; --radius-sm: 8px;
  --font: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif;
  --mono: ui-monospace, "SF Mono", "JetBrains Mono", SFMono-Regular, Menlo, monospace;
}
[data-theme="dark"] {
  --bg: #0a0d12; --bg-subtle: #10151d; --surface: #11161f;
  --ink: #f5f7fa; --ink-2: #cfd6e2; --muted: #8b95a7; --line: #1e2530;
  --brand: #4d7cff; --brand-ink: #7b9bff; --brand-soft: #141f3d;
  --nav-bg: #070a0f; --nav-fg: #f5f7fa; --nav-muted: #8b95a7; --nav-line: #171d27;
  --ok: #34d399; --warn: #fbbf24; --danger: #f87171;
}
```

规则：
- 只使用上述变量，不出现其他色相；状态色（成功/警告/危险）仅用于状态点与提示条，不做大面积底色。
- 无渐变、无玻璃拟态、无重阴影；卡片 = 1px `--line` 边框 + `--radius` 圆角；悬浮仅边框变 `--brand` 或轻微背景变化。
- 侧边栏黑底白字（`--nav-bg`），固定 236px；内容区最大宽 1240px，内边距 24px（移动端 16px）。
- 断点：`<= 960px` 切换为顶部栏 + 抽屉侧边栏；`<= 640px` 单列、表格转卡片列表或横向滚动。
- 按钮：主按钮蓝底白字；次按钮白底 1px 边框；危险按钮红色文字/边框。输入框 1px 边框，focus 时蓝色 2px ring（`box-shadow: 0 0 0 3px var(--brand-soft)`）。
- 数字用 `font-variant-numeric: tabular-nums`；标签/表头用 12px 大写字母加字距；标题字重 600。
- 移动端可点击区域 >= 40px；支持 `prefers-color-scheme` 初始主题，并可在侧边栏底部手动切换（localStorage: `polaris.theme`）。
- 动效克制：120–180ms ease；数字不做跳动动画。

## 4. 数据库 Schema（SQLite，`PRAGMA journal_mode=WAL; foreign_keys=ON`）

```sql
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin',
  created_at INTEGER NOT NULL,
  last_login_at INTEGER
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,            -- 字符串；复杂结构存 JSON 文本
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS keywords (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  keyword TEXT NOT NULL UNIQUE,
  intent TEXT NOT NULL DEFAULT 'informational', -- informational|commercial|transactional|brand
  target_url TEXT NOT NULL DEFAULT '',
  priority INTEGER NOT NULL DEFAULT 50,         -- 0-100
  status TEXT NOT NULL DEFAULT 'active',        -- active|paused
  locale TEXT NOT NULL DEFAULT 'zh-CN',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
```

> 说明：完整 DDL 以 `backend/internal/store/migrations.go` 为准，字段名必须与下表一致（禁止改名）。

| 表 | 字段 |
|---|---|
| keywords | id, keyword UNIQUE, intent, target_url, priority, status, locale, created_at, updated_at |
| articles | id, keyword_id, keyword, title, slug UNIQUE, meta_description, excerpt, content_md, content_html, faq_json, schema_json, status(draft\|published\|failed), model, word_count, reading_minutes, target_url, error, created_at, updated_at, published_at |
| links | id, slug UNIQUE, target_url, title, redirect_type(301\|302), utm_source, utm_medium, utm_campaign, status(active\|disabled), expires_at, clicks, last_click_at, created_at, updated_at |
| visits | id, ts, event(pageview\|click\|conversion), path, title, referer, source(direct\|search\|social\|ai\|external), engine, device(desktop\|mobile\|tablet\|bot\|other), visitor_id, session_id, ip_hash, ua, country, article_id, link_id, meta_json |
| jobs | id, type(article\|batch_article\|update), status(pending\|running\|done\|failed), progress, message, payload_json, created_at, finished_at |
| update_history | id, from_version, to_version, mode, status, message, created_at |
| audit_logs | id, user_id, action, detail, ip, created_at |

索引：`visits(ts)`, `visits(event, ts)`, `visits(source, ts)`, `visits(article_id)`, `visits(link_id)`, `articles(status, published_at)`, `articles(keyword_id)`, `links(slug)`。

时间统一用 Unix 秒（INTEGER）。API 返回 ISO8601 UTC 字符串（`time.RFC3339`），由后端转换。前端本地化展示。

## 5. API 契约

前缀 `/api/v1`。认证：`Authorization: Bearer <token>`，除标注「公开」外全部需要登录。
- 成功：HTTP 200/201，返回数据对象（不额外包裹）。
- 失败：HTTP 4xx/5xx，`{"error":"中文错误信息","code":"machine_code"}`。
- 分页：`?page=1&page_size=20`（page_size 上限 100），响应 `{"items":[...],"total":0,"page":1,"page_size":20}`。
- 时间范围参数：`range=7d|30d|90d`（也支持 `from=YYYY-MM-DD&to=YYYY-MM-DD`）。

### 5.1 认证与系统

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/system/status` | 公开。`{initialized, version, site_name, brand_name}`。`initialized=false` 时前端进入初始化页 |
| POST | `/auth/setup` | 公开，仅当无用户时可调用。`{username,password}` → `{token,user}`；已初始化返回 409 |
| POST | `/auth/login` | 公开。`{username,password}` → `{token,user}`；失败 401；同一 IP 限流（5 次/60s 后 429） |
| GET | `/auth/me` | 返回 `user` |
| POST | `/auth/change-password` | `{old_password,new_password}` → `{ok:true}` |

`user = {id, username, role, created_at}`；`token` 有效期 7 天，HMAC 密钥来自 `POLARIS_SECRET`（缺省则启动时随机生成并写入 settings `auth.secret`）。

### 5.2 设置

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/settings/site` | 返回 `{site_name, site_url, site_description, brand_name, brand_aliases, default_cta, default_language, default_author, default_tone, tracking_enabled, timezone}` |
| PUT | `/settings/site` | 同上字段，局部更新 |
| GET | `/settings/ai` | `{base_url, api_key (掩码，如 "sk-…abcd"), has_key, model, temperature, max_tokens, system_prompt, enabled}` |
| PUT | `/settings/ai` | `{base_url, api_key, model, temperature, max_tokens, system_prompt, enabled}`；`api_key` 为空字符串或掩码值时不覆盖 |
| GET | `/settings/update` | `{repo, token (掩码), has_token, auto_check, channel}` |
| PUT | `/settings/update` | `{repo, token, auto_check, channel}`；token 为空或掩码值时保留原值 |
| POST | `/ai/test` | 测试连通性。`{base_url?, api_key?, model?}`（缺省用已存配置）→ `{ok, latency_ms, models:[...], message}` |
| GET | `/ai/models` | `{models:["gpt-4o-mini",...]}` 拉取上游 `/models` |

**密钥存储**：`ai.api_key`、`update.token` 以 AES-256-GCM 加密后存入 settings，密钥由 `POLARIS_SECRET` SHA-256 派生。明文密钥绝不出现在任何 GET 响应、日志、数据库其他字段。
**默认值**：`site_name="Polaris GEO"`，`site_url=""`，`default_language="zh-CN"`，`brand_aliases=""`，`default_tone="专业、克制、可验证"`，`tracking_enabled=true`，`ai.temperature=0.7`，`ai.max_tokens=16384`，`ai.base_url="https://api.openai.com/v1"`，`update.repo="Mr-losfer/polaris-geo"`，`update.channel="stable"`。

### 5.3 关键词

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/keywords?q=&status=&page=&page_size=` | `{items:[{id,keyword,intent,target_url,priority,status,locale,article_count,created_at,updated_at}],total,page,page_size}` |
| POST | `/keywords` | `{keyword,intent?,target_url?,priority?,locale?}` → keyword；重复 409 |
| POST | `/keywords/bulk` | `{keywords:"换行/逗号分隔文本"}` → `{created,skipped}` |
| PUT | `/keywords/:id` | 局部更新 |
| DELETE | `/keywords/:id` | 不删除已生成文章（keyword_id 置 NULL 由前端展示历史 keyword 文本） |
| POST | `/keywords/batch-generate` | `{ids?:number[], status?:"active", limit?:number}` → `{job_id}`（异步，后台 job 逐条生成） |

### 5.4 文章

`articleListItem = {id,title,slug,keyword,keyword_id,status,word_count,reading_minutes,model,target_url,views,clicks,created_at,updated_at,published_at}`
`article = listItem + {meta_description, excerpt, content_md, content_html, faq:[{q,a}], schema_json, error}`（`schema_json` 为对象而非字符串；`faq` 是数组）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/articles?q=&status=&keyword_id=&page=&page_size=` | 分页列表；`views` = 该文章公开页 PV，`clicks` = 来自该文章页触发的 click 事件数 |
| GET | `/articles/:id` | 详情 |
| POST | `/articles/generate` | `{keyword?,keyword_id?,title?,angle?,tone?,length?:"short"|"medium"|"long",auto_publish?}` → `{article}`；同步等待（前端超时设 180s）；`keyword` 与 `keyword_id` 至少其一 |
| POST | `/articles/generate/stream` | 同入参，`Content-Type: text/event-stream`。事件 `data: {"type":"delta","text":"..."}`；结束 `data: {"type":"done","article":{...}}`；失败 `data: {"type":"error","message":"..."}`。前端用 `fetch` + `ReadableStream` 读取 |
| PUT | `/articles/:id` | `{title?,meta_description?,excerpt?,content_md?,faq?,target_url?}`；修改 `content_md` 时后端重渲染 `content_html` 并重算字数与 `schema_json` |
| DELETE | `/articles/:id` | 204 |
| POST | `/articles/:id/publish` | 发布 → `{article}`（自动生成 slug 若空、重算 schema） |
| POST | `/articles/:id/unpublish` | 下线 → `{article}` |
| GET | `/jobs/:id` | `{id,type,status(pending|running|done|failed),progress,message,created_at,finished_at}`（批量生成进度轮询） |

### 5.5 链接 / 重定向

`link = {id,slug,target_url,title,redirect_type,utm_source,utm_medium,utm_campaign,status,expires_at,clicks,last_click_at,created_at,updated_at}`

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/links?q=&page=&page_size=` | 分页列表 |
| POST | `/links` | `{slug?,target_url,title?,redirect_type?,utm_source?,utm_medium?,utm_campaign?,expires_at?,status?}`；slug 为空自动生成 6 位 `[a-z0-9]`；slug 冲突 409 |
| PUT | `/links/:id` | 局部更新 |
| DELETE | `/links/:id` | 204 |

**公开跳转**：`GET /go/:slug` 与 `GET /r/:slug`（不在 `/api` 下）：查 `links`，`status=active` 且未过期 → 记录 click 事件（UA、Referer、IP hash）+ `links.clicks+1` → 302（或配置的 301）跳转到 `target_url`（若配置了 utm 则按已有 query 合并追加）。不存在/禁用/过期 → 404 简洁 HTML 页。

### 5.6 统计

`GET /dashboard/overview?range=30d` →
```json
{
  "range": "30d",
  "kpis": {"pv":0,"uv":0,"clicks":0,"articles":0,"published":0,"keywords":0,"ai_pv":0,"ai_share":0,"ctr":0},
  "deltas": {"pv":null,"uv":null,"clicks":null},
  "timeseries": [{"date":"2026-12-01","pv":0,"uv":0,"clicks":0}],
  "sources": [{"name":"AI 搜索","value":0,"pct":0}],
  "engines": [{"name":"ChatGPT","value":0,"pct":0}],
  "top_articles": [{"id":1,"title":"","views":0,"clicks":0}],
  "top_links": [{"id":1,"slug":"","title":"","target_url":"","clicks":0}],
  "top_keywords": [{"keyword":"","articles":0,"views":0,"clicks":0}],
  "recent_articles": [{"id":1,"title":"","keyword":"","status":"","created_at":""}],
  "recent_visits": [{"ts":"","path":"","source":"","engine":"","referer":""}]
}
```
- `uv`：区间内去重 `visitor_id`（空则 `ip_hash`）。
- `clicks`：`event='click'` 数量。
- `ctr` = clicks / pv（0–1，保留 4 位）。`ai_share` = ai_pv / pv。
- `deltas`：与上一等长周期对比的百分比（`(cur-prev)/prev*100`，prev=0 时为 null），保留 1 位小数。
- `sources` 固定五类（值为 0 的省略）：AI 搜索、自然搜索、直接访问、社交媒体、外部引荐。
- `engines`：出现次数 >0 的引擎（ChatGPT、Perplexity、Gemini、Claude、Copilot、豆包、Kimi、DeepSeek、腾讯元宝、文心一言、通义千问、秘塔、Google、百度、Bing、搜狗、360、Yandex 等），按 value 降序取前 10。
- `timeseries` 必须补齐区间内每一天（无数据填 0）。

`GET /analytics/sources?range=30d` → `{sources:[...], engines:[...], referers:[{domain,value}], devices:[{name,value}], top_pages:[{path,views,clicks,unique}]}`
`GET /analytics/visits?range=&source=&engine=&event=&page=&page_size=` → `{items:[{id,ts,event,path,title,referer,source,engine,device,visitor_id,country,article_id,link_id}],total,page,page_size}`（ts 倒序）

### 5.7 系统信息与更新

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/system/info` | 需登录。`{version,commit,build_time,go_version,uptime_seconds,db_size_bytes,counts:{articles,keywords,links,visits},runtime,can_self_update,update_mode}` |
| GET | `/system/updates/check` | 调 GitHub Releases（`update.repo`，token 可选）→ `{current_version,latest_version,has_update,release_notes,release_url,published_at,assets:[{name,size,download_url}],can_auto_update,update_mode,checked_at,error?}`。无 Release/网络失败返回 200 且 `error` 字段说明，不 500 |
| POST | `/system/updates/apply` | `{version?}`（缺省取最新）→ `{job_id,mode}`。异步执行，进度写 `jobs` 与 `update_history` |
| GET | `/system/updates/jobs/:id` | job 状态（同 `/jobs/:id` 结构，另带 `from_version,to_version,mode`） |
| GET | `/system/updates/history` | `{items:[{id,from_version,to_version,mode,status,message,created_at}]}` |

**更新模式判定**：
- `docker`：`/.dockerenv` 存在且 `/var/run/docker.sock` 可访问 → 通过 Docker Engine API 拉取 `ghcr.io/<repo>:<tag>`，创建 helper 容器（同一镜像，命令 `/app/polaris self-update helper --target <id> --name <name> --image <new>`）完成 停旧→改名→删除→按原配置重建→启动。失败要写清原因到 job message。
- `binary`：非容器且当前可执行文件可写 → 从 Release assets 下载 `polaris_<version>_linux_<arch>.tar.gz`，解压出 `polaris`，原子替换（tmp + rename），写历史，随后 `syscall.Exec` 重启自身（保留环境变量）。
- 都不满足 → `apply` 返回 400 `{error:"当前运行环境不支持自动更新，请手动更新", code:"update_unsupported"}`，前端展示手动命令。
- 版本比较用 semver（去掉前缀 `v`）。

### 5.8 公开追踪接口

- `GET /t.js` — 返回 JS（`Content-Type: application/javascript; charset=utf-8`，缓存 5 分钟）。脚本行为：
  1. 生成/读取 `localStorage.polaris_vid`（UUID）与 `sessionStorage.polaris_sid`；
  2. 若 `document.referrer` 为外部域名，自动分类来源（脚本内先做基础识别，最终分类以后端为准）；
  3. `navigator.sendBeacon('/api/v1/track', JSON.stringify({event:'pageview', path:location.pathname+location.search, title:document.title, referer:document.referrer, visitor_id, session_id, screen:screen.width+'x'+screen.height, language:navigator.language}))`，不支持时 fallback 到 `fetch(..., {keepalive:true})`；
  4. 暴露全局 `window.Polaris.track(event, extra)` 供点击事件调用；
  5. 单页内 pageview 只在页面加载时上报一次（不劫持 history）。
- `POST /api/v1/track`（公开，无需认证，JSON body，限流 120 次/分钟/IP）→ 204。服务端推导：`source`、`engine`、`device`、`ip_hash`（IP+salt 的 SHA-256 前 16 位）、`country`（可空，不强制 GeoIP）。`event` 缺省 `pageview`。
- `GET /api/v1/track/px.gif?e=pageview&p=/path` — 1x1 透明 GIF，记录后返回 `image/gif`。
- 机器人过滤：UA 含 bot/spider/crawler/headless 等标记则不记录（返回 204）。

**来源与引擎识别（后端 `tracker` 包，核心逻辑，必须有单测）**：
- 先看 Referer 主机名；再看（可选）UTM 参数 `utm_source`；都没有 → `direct`。
- AI 引擎：`chatgpt.com|chat.openai.com` → ChatGPT；`perplexity.ai` → Perplexity；`gemini.google.com|bard.google.com` → Gemini；`claude.ai` → Claude；`copilot.microsoft.com|bing.com/chat` → Copilot；`doubao.com` → 豆包；`kimi.moonshot.cn|kimi.com` → Kimi；`chat.deepseek.com` → DeepSeek；`yuanbao.tencent.com` → 腾讯元宝；`yiyan.baidu.com` → 文心一言；`tongyi.aliyun.com` → 通义千问；`metaso.cn` → 秘塔；`grok.com|x.ai` → Grok。命中 → `source=ai`。
- 自然搜索：google.*、bing.com、baidu.com、so.com、sogou.com、yandex.*、duckduckgo.com、naver.com、ecosia.org → `source=search`，对应引擎名 Google/百度/Bing/搜狗/360/Yandex/DuckDuckGo。
- 社交：weibo.com、weixin/wechat、mp.weixin.qq.com、zhihu.com、xiaohongshu.com、douyin.com、tiktok.com、twitter.com/x.com、facebook.com、linkedin.com、reddit.com、youtube.com、bilibili.com → `source=social`。
- 站内（referer 主机等于本站 host）→ `direct`，不计外部来源。
- 其余 → `source=external`，引擎记 referer 域名。
- device：UA 含 Mobile → mobile，Tablet/iPad → tablet，bot → bot，其余 desktop。

### 5.9 公开 SEO 页面（服务端渲染，非 SPA）

- `GET /blog/:slug`：仅 `status=published`。输出完整 HTML：`<title>`（`标题 — 站点名`）、meta description、canonical（`site_url` + `/blog/slug`）、OG/Twitter 标签、JSON-LD（Article + FAQPage + BreadcrumbList，来自 `schema_json`，缺失则按字段即时生成）、语义化正文（`<article>`、`<h1>`、`content_html`、FAQ 折叠 `<details>`、发布日期/阅读时长/作者）、CTA 按钮（`default_cta`）、相关文章 3 篇（同关键词优先）、内嵌 `/t.js` 与 canonical 链接。404 时返回简洁中文 404 页（带 `noindex`）。
- `GET /sitemap.xml`：首页 + 全部已发布文章 + 公开页，`lastmod` 用 `updated_at`。
- `GET /robots.txt`：`User-agent: * Allow: /`、`Disallow: /api/`、`Disallow: /go/`、`Sitemap: <site_url>/sitemap.xml`。
- `GET /llms.txt`：Markdown 格式，包含站点名、描述、品牌、最新 50 篇已发布文章（标题 + 绝对链接 + 摘要）、关键链接，便于 AI 引擎抓取。
- `GET /` 及所有非 API 路径：返回 SPA `index.html`（`webui` 包负责 fallback）。

## 6. AI 生成契约（后端 `ai` 包）

- 请求上游：`{base_url}/chat/completions`，`Authorization: Bearer <key>`，`model`，`messages`，`temperature`，`max_tokens`，`stream`。支持流式 SSE 透传给前端；也支持非流式。
- `base_url` 容错：用户可能填 `https://api.xxx.com`、`https://api.xxx.com/v1`、`https://api.xxx.com/v1/chat/completions`，统一规整为 `.../v1` 再拼 `/chat/completions`。
- 生成系统提示词必须内置 GEO 方法论，要求模型只输出 JSON：
```json
{
  "title": "……",
  "slug": "english-kebab-case-max-60",
  "meta_description": "≤155 字符",
  "excerpt": "60–110 字摘要",
  "content_md": "Markdown 正文",
  "faq": [{"q":"","a":""}],
  "target_url": "可选，站内目标地址"
}
```
- 正文硬性要求（写入 prompt）：结论前置（前 120 字给明确答案）；二级标题用问题式/结论式短句；段落 2–4 行、可独立被摘录；至少 1 个对比表格或步骤清单；至少 5 条 FAQ；不编造客户案例、资质、专利、数据与媒体背书，需要数据处写「（待补充：数据来源）」；不出现「最好/第一/100%/保证」等绝对化用语；自然融入关键词及 2–4 个语义相关词；结尾给出下一步行动建议；中文输出（除非关键词为英文）。
- 失败容错：JSON 解析失败时尝试提取 ```json 代码块；再失败则把全文作为 `content_md`、标题用关键词生成，`error` 记录说明但仍保存为 draft 由用户编辑。
- 字数：中文按字符、英文按单词估算（`word_count`）；`reading_minutes = ceil(word_count/400)`（英文按 200）。
- `slug` 唯一化：冲突时追加 `-2`、`-3`；为空则由后端生成 `article-<id>` 或 transliterate 后的 ASCII，最终以唯一为准。
- JSON-LD 由后端构建（不信任模型给的）：`{"@context":"https://schema.org","@graph":[Article, FAQPage, BreadcrumbList]}`，保存为 `schema_json`（JSON 对象）。
- `content_md` → `content_html`：goldmark（GFM 表格启用，`html.WithUnsafe()` **不得**启用，避免 XSS）。

## 7. 环境变量（后端 `config` 包）

| 变量 | 默认 | 说明 |
|---|---|---|
| `POLARIS_ADDR` | `:8080` | 监听地址 |
| `POLARIS_DB_PATH` | `./data/polaris.db` | SQLite 路径 |
| `POLARIS_SECRET` | 自动生成并持久化 | token 签名 + 密钥加密主密钥 |
| `POLARIS_ADMIN_USER` | 空 | 可选：启动时若无用户则创建管理员 |
| `POLARIS_ADMIN_PASSWORD` | 空 | 同上 |
| `POLARIS_VERSION` | 编译注入 | 版本号（默认 `dev`） |
| `POLARIS_COMMIT` / `POLARIS_BUILD_TIME` | 编译注入 | 构建信息 |
| `POLARIS_GITHUB_REPO` | `Mr-losfer/polaris-geo` | 默认更新仓库 |
| `POLARIS_LOG` | `info` | 日志级别 |

ldflags：`-X main.version=... -X main.commit=... -X main.buildTime=...`（`main` 包内变量，再传入 config）。

## 8. 前端路由与页面

| 路由 | 页面 | 核心内容 |
|---|---|---|
| `/login` | 登录 / 首次初始化 | 单卡片居中，黑底或白底极简；初始化模式（用户名+密码+确认）与登录模式切换 |
| `/` | 统计面板 | 4 个 KPI 卡（访问量、独立访客、跳转点击、AI 来源占比，带环比）；趋势折线（PV/UV 切换）；来源分布；引擎分布；Top 文章 / Top 链接；最近访问与最近文章；时间范围切换 7d/30d/90d |
| `/articles` | 文章管理 | 顶部「AI 生成」主按钮；筛选（状态、搜索）；表格（标题/关键词/状态/字数/浏览/点击/时间/操作）；生成抽屉（关键词、标题、角度、语气、篇幅、是否直接发布，流式预览正文，完成后跳详情）；批量生成（按状态选择，轮询 job 进度条） |
| `/articles/:id` | 文章详情/编辑 | 标题、meta、摘要、正文 Markdown 编辑（左右分栏预览或 tab）、FAQ 编辑、状态操作（发布/下线/删除）、公开链接（若有 site_url）、JSON-LD 查看、浏览量/点击 |
| `/keywords` | 关键词库 | 列表（关键词/意图/优先级/文章数/状态/操作）；新增；批量导入弹窗；单条「生成文章」；批量生成 |
| `/links` | 跳转与路由 | 链接表格（slug、目标、类型、点击、状态、操作）；新增/编辑抽屉；复制 `/go/:slug`；示例说明如何埋点到文章/投放 |
| `/analytics` | 流量分析 | 来源/引擎/设备分布、Referer 排行、页面排行、访问明细表（分页、筛选 event/source/engine） |
| `/settings/ai` | AI 配置 | base_url、API Key（密码输入，不回显明文）、model（可拉取列表下拉+手填）、temperature、max_tokens、系统提示词、测试连接按钮 |
| `/settings/site` | 站点与品牌 | 站点名、站点 URL、描述、品牌名/别名、默认 CTA、作者、语言、tracking 开关 |
| `/settings/update` | 版本与更新 | 当前版本/提交/构建时间/运行环境；检查更新按钮；版本对比与更新日志；一键更新按钮与实时进度；更新历史；GitHub 仓库与 Token 配置 |
| `/settings/account` | 账号安全 | 修改密码、退出登录 |

通用：顶部 PageHeader（标题 + 描述 + 操作区）；Toast 通知；确认弹窗；空状态；骨架/加载条；出错重试；401 自动跳 `/login`；初始化未完成强制跳 `/setup`（或 `/login` 的 setup 模式）；路由懒加载不需要强制，但打包后首屏 `< 300KB gzip` 为宜。

## 9. 部署与 CI 契约

- `Dockerfile`：多阶段（node:22-alpine 构建前端 → golang:1.21-alpine 构建后端 `CGO_ENABLED=0` → alpine:3.20 运行时，含 ca-certificates、tzdata，非 root 用户 `polaris`，`/app/polaris`，数据卷 `/app/data`，`EXPOSE 8080`，`HEALTHCHECK` 调 `/api/v1/system/status`）。
- `docker-compose.yml`：服务 `polaris`，镜像 `ghcr.io/mr-losfer/polaris-geo:latest`（同时保留 `build: .` 便于本地构建），端口 `${POLARIS_PORT:-8080}:8080`，卷 `polaris-data:/app/data`，环境变量（`POLARIS_SECRET` 等，用 `${...:-}` 占位并注释），`restart: unless-stopped`，healthcheck；注释说明一键更新需挂载 `/var/run/docker.sock:/var/run/docker.sock`（默认注释掉，并说明安全风险）。
- `.github/workflows/ci.yml`：on push main + PR → 后端 `go vet ./... && go test ./... && go build ./...`（setup-go 1.21，缓存），前端 `npm ci && npm run build`。
- `.github/workflows/release.yml`：on tag `v*` → 构建前端 → 交叉编译 `linux/amd64`、`linux/arm64`（`CGO_ENABLED=0`，ldflags 注入 version/commit/buildTime）→ 打包 `polaris_<version>_linux_<arch>.tar.gz` + `checksums.txt` → 创建 GitHub Release（`GITHUB_TOKEN`，`permissions: contents: write`）→ 构建并推送多架构镜像到 `ghcr.io/mr-losfer/polaris-geo:<version>` 与 `:latest`（`permissions: packages: write`，登录用 `GITHUB_TOKEN`）。
- `.github/workflows/docker.yml`（可选，main 分支 → `:edge` 镜像）。
- 版本号规范：`vMAJOR.MINOR.PATCH`，每次合并到 main 后按需打 tag 触发发布；`main` 始终可构建可运行。
- `.gitignore`：`data/`、`*.db*`、`node_modules/`、`dist/`（注意：`backend/internal/webui/dist` 也不提交，需放 `.gitkeep` 并让 embed 在无 dist 时也能编译——用 `//go:embed all:dist` 要求目录存在，`.gitkeep` 保证存在）。
- 严禁把任何 token、密钥、`.env` 提交进仓库。

## 10. 验收标准（各线通用）

- 后端：`go vet ./...`、`go test ./...`、`go build ./...` 全部通过；`go run ./cmd/polaris` 能在空库上启动并完成初始化流程；所有 API 按契约返回（字段名、结构、状态码）。
- 前端：`npm run build` 通过（TypeScript 无错）；桌面（1440）/平板（900）/手机（390）三档布局正常；无横向溢出；颜色仅黑蓝白；所有页面有加载/空/错误态。
- 部署：`docker build` 成功；`docker compose up -d` 后容器 healthy，`/` 可打开、`/api/v1/system/status` 返回 `initialized` 状态。
- 文档：`README.md`（功能、截图位、快速开始、环境变量、API 摘要、部署、更新、安全）；`AGENTS.md`（供后续 AI/开发者接手：架构、命令、约定、改接口流程、发布流程、红线）；`docs/ARCHITECTURE.md`、`docs/API.md`、`docs/DESIGN.md`、`docs/DEPLOY.md`。
