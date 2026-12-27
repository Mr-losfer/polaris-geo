# API 文档

Polaris GEO 的全部 HTTP 接口说明。字段定义、行为与错误约定以 [CONTRACT.md](CONTRACT.md) 为准；本文是面向调用方的可操作手册，不新增契约之外的接口。

## 1. 通用约定

- **Base URL**：`http(s)://<你的域名>`，管理接口统一前缀 `/api/v1`。公开页与追踪路径（`/t.js`、`/api/v1/track` 等）见对应章节。
- **认证**：除标注「公开」的接口外，均需请求头 `Authorization: Bearer <token>`。`token` 由登录 / 初始化接口签发（JWT，HMAC-SHA256，有效期 7 天）。
- **请求 / 响应格式**：请求体与响应体均为 JSON（`Content-Type: application/json`），流式生成接口例外（`text/event-stream`）。
- **成功响应**：HTTP 200（创建类可为 201，删除为 204），直接返回数据对象，不再额外包裹 `data`。
- **错误响应**：HTTP 4xx / 5xx，统一结构：

```json
{ "error": "中文错误信息", "code": "machine_code" }
```

  常见状态语义：`400` 参数错误 / 运行环境不支持、`401` 未登录或凭据错误、`404` 资源不存在、`409` 冲突（如重复关键词、slug 冲突、已初始化）、`429` 触发限流。

- **分页**：查询参数 `?page=1&page_size=20`，`page_size` 上限 100；响应结构：

```json
{ "items": [], "total": 0, "page": 1, "page_size": 20 }
```

- **时间范围**：统计接口接受 `range=7d|30d|90d`，也支持 `from=YYYY-MM-DD&to=YYYY-MM-DD`。
- **时间字段**：数据库存 Unix 秒；API 返回 ISO 8601 UTC 字符串（`time.RFC3339`，如 `2026-12-24T08:00:00Z`），前端本地化展示。
- **密钥掩码**：`ai.api_key`、`update.token` 在 GET 响应中仅返回掩码（如 `sk-…abcd`）并附带 `has_key` / `has_token`；PUT 时传空字符串或掩码值表示不覆盖原值。明文密钥不会出现在任何响应或日志中。
- **限流**：`POST /auth/login` 同一 IP 5 次/60 秒，超出返回 429；`POST /track` 同一 IP 120 次/分钟。

## 2. 认证与系统

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/system/status` | 公开 | 系统状态；`initialized=false` 时前端进入初始化页 |
| POST | `/api/v1/auth/setup` | 公开 | 首次初始化管理员，仅在无用户时可调用；已初始化返回 409 |
| POST | `/api/v1/auth/login` | 公开 | 登录，失败 401，同一 IP 限流（5 次/60s → 429） |
| GET | `/api/v1/auth/me` | 需要 | 当前登录用户 |
| POST | `/api/v1/auth/change-password` | 需要 | 修改密码 |

`user = {id, username, role, created_at}`。

### GET /system/status

```json
{ "initialized": true, "version": "v0.1.0", "site_name": "Polaris GEO", "brand_name": "" }
```

### POST /auth/setup

请求体：

```json
{ "username": "admin", "password": "至少 8 位的强密码" }
```

响应（200）：

```json
{
  "token": "eyJhbGciOi...",
  "user": { "id": 1, "username": "admin", "role": "admin", "created_at": "2026-12-24T08:00:00Z" }
}
```

错误：已初始化 → 409。

### POST /auth/login

请求体 `{ "username": "admin", "password": "..." }`。响应同上（`{token, user}`），成功后更新 `last_login_at`。
错误：凭据错误 401；同一 IP 60 秒内失败超过 5 次 → 429。

### GET /auth/me

响应：`{ "user": { "id": 1, "username": "admin", "role": "admin", "created_at": "..." } }`

### POST /auth/change-password

请求体 `{ "old_password": "...", "new_password": "..." }`，响应 `{ "ok": true }`。

## 3. 设置

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/settings/site` | 需要 | 读取站点与品牌设置 |
| PUT | `/api/v1/settings/site` | 需要 | 局部更新站点与品牌设置 |
| GET | `/api/v1/settings/ai` | 需要 | 读取 AI 配置（Key 掩码） |
| PUT | `/api/v1/settings/ai` | 需要 | 保存 AI 配置（Key 加密存储） |
| GET | `/api/v1/settings/update` | 需要 | 读取更新配置（Token 掩码） |
| PUT | `/api/v1/settings/update` | 需要 | 保存更新配置（Token 加密存储） |
| POST | `/api/v1/ai/test` | 需要 | 测试 AI 连通性 |
| GET | `/api/v1/ai/models` | 需要 | 拉取上游可用模型列表 |

### 站点设置 GET/PUT /settings/site

字段：

```json
{
  "site_name": "Polaris GEO",
  "site_url": "",
  "site_description": "",
  "brand_name": "",
  "brand_aliases": "",
  "default_cta": "",
  "default_language": "zh-CN",
  "default_author": "",
  "default_tone": "专业、克制、可验证",
  "tracking_enabled": true,
  "timezone": "",
  "bing_site_auth": "",
  "verify_meta": "",
  "verify_metas": [ { "name": "google-site-verification", "content": "xxxx" } ]
}
```

PUT 可只传需要修改的字段（局部更新）。默认值：`site_name="Polaris GEO"`、`site_url=""`、`default_language="zh-CN"`、`brand_aliases=""`、`default_tone="专业、克制、可验证"`、`tracking_enabled=true`、`bing_site_auth=""`（长度上限 8192 字节；填写后在 `/BingSiteAuth.xml` 原样输出）、`verify_meta=""`（≤4096 字节，原始 `<meta>` 标签文本；`verify_metas` 为只读解析结果，自动注入首页与文章页 `<head>`）。

### 站长验证文件（v0.1.6）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/site/verify-files` | 列出已上传验证文件：`{items:[{name,size,content_type,url,updated_at}]}` |
| POST | `/api/v1/site/verify-files` | 上传/覆盖：`{name, content}`；扩展名仅 html/htm/xml/txt，单文件 ≤ 65536 字节；新建 201，覆盖 200 |
| DELETE | `/api/v1/site/verify-files/{name}` | 删除，204；不存在 404 |

上传后文件在根路径 `/<name>` 原样提供（`text/html` / `application/xml` / `text/plain`）。
`site_url` 用于生成 canonical、sitemap、llms.txt 的绝对链接，上线前务必填写正确。

### AI 配置 GET /settings/ai

```json
{
  "base_url": "https://api.openai.com/v1",
  "api_key": "sk-…abcd",
  "has_key": true,
  "model": "gpt-4o-mini",
  "temperature": 0.7,
  "max_tokens": 16384,
  "system_prompt": "",
  "enabled": true
}
```

### AI 配置 PUT /settings/ai

请求体字段：`{base_url, api_key, model, temperature, max_tokens, system_prompt, enabled}`。
- `api_key` 为空字符串或掩码值（如 `sk-…abcd`）时不覆盖原值；传入新值则加密入库。
- 默认：`base_url="https://api.openai.com/v1"`、`temperature=0.7`、`max_tokens=16384`。
- `base_url` 可填 `https://api.xxx.com`、`https://api.xxx.com/v1` 或 `https://api.xxx.com/v1/chat/completions`，后端统一规整为 `.../v1` 后调用 `/chat/completions`。

### 更新配置 GET /settings/update

```json
{
  "repo": "Mr-losfer/polaris-geo",
  "token": "",
  "has_token": false,
  "auto_check": true,
  "channel": "stable"
}
```

### 更新配置 PUT /settings/update

字段 `{repo, token, auto_check, channel}`；`token` 为空或掩码值时保留原值并加密存储。默认 `repo="Mr-losfer/polaris-geo"`、`channel="stable"`。

### POST /ai/test

请求体（均可选，缺省使用已存配置）：`{ "base_url": "...", "api_key": "...", "model": "..." }`。

响应：

```json
{ "ok": true, "latency_ms": 420, "models": ["gpt-4o-mini", "gpt-4o"], "message": "连接成功" }
```

### GET /ai/models

响应：`{ "models": ["gpt-4o-mini", "gpt-4o"] }`（来自上游 `/models`）。

## 4. 关键词

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/keywords?q=&status=&page=&page_size=` | 需要 | 关键词列表 |
| POST | `/api/v1/keywords` | 需要 | 新增关键词；重复返回 409 |
| POST | `/api/v1/keywords/bulk` | 需要 | 批量导入（换行/逗号分隔），返回 `{created, skipped}` |
| PUT | `/api/v1/keywords/:id` | 需要 | 局部更新 |
| DELETE | `/api/v1/keywords/:id` | 需要 | 删除关键词（已生成文章保留，`keyword_id` 置 NULL） |
| POST | `/api/v1/keywords/batch-generate` | 需要 | 批量生成文章，返回 job_id |

列表项：

```json
{
  "id": 1,
  "keyword": "GEO 优化怎么做",
  "intent": "informational",
  "target_url": "",
  "priority": 50,
  "status": "active",
  "locale": "zh-CN",
  "article_count": 0,
  "created_at": "2026-12-24T08:00:00Z",
  "updated_at": "2026-12-24T08:00:00Z"
}
```

- `intent`：`informational` | `commercial` | `transactional` | `brand`；默认 `informational`。
- `status`：`active` | `paused`；默认 `active`。
- `priority`：0–100，默认 50；`locale` 默认 `zh-CN`。

### POST /keywords

```json
{ "keyword": "GEO 优化怎么做", "intent": "informational", "target_url": "", "priority": 50, "locale": "zh-CN" }
```

响应为新建的关键词对象；关键词已存在返回 409。

### POST /keywords/bulk

```json
{ "keywords": "GEO 优化怎么做\nAI 搜索优化工具, 品牌词监控" }
```

响应：`{ "created": 3, "skipped": 0 }`（重复项计入 skipped）。

### PUT /keywords/:id

局部更新，字段同创建。响应为更新后的关键词对象。

### DELETE /keywords/:id

成功返回 204；关联文章保留（`keyword_id` 置 NULL）。

### POST /keywords/batch-generate

请求体：`{ "ids": [1,2,3], "status": "active", "limit": 10 }`（`ids` 与 `status` 可互补筛选，`limit` 限制条数）。

响应：`{ "job_id": 12 }`。后台异步逐条生成，通过 `GET /api/v1/jobs/:id` 轮询进度。

## 5. 文章

`articleListItem = {id, title, slug, keyword, keyword_id, status, word_count, reading_minutes, model, target_url, views, clicks, created_at, updated_at, published_at}`

`article = articleListItem + { meta_description, excerpt, content_md, content_html, faq: [{"q":"","a":""}], schema_json: {...}, error }`

- `schema_json` 为 JSON 对象（非字符串）；`faq` 为数组。
- `views` = 该文章公开页 PV；`clicks` = 来自该文章页触发的 click 事件数。

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/articles?q=&status=&keyword_id=&page=&page_size=` | 需要 | 分页列表 |
| GET | `/api/v1/articles/:id` | 需要 | 文章详情 |
| POST | `/api/v1/articles/generate` | 需要 | 同步生成文章（前端超时建议 180s） |
| POST | `/api/v1/articles/generate/stream` | 需要 | 流式生成（SSE） |
| PUT | `/api/v1/articles/:id` | 需要 | 编辑文章；修改 `content_md` 时重渲染 HTML 并重算字数与 schema |
| DELETE | `/api/v1/articles/:id` | 需要 | 删除文章，返回 204 |
| POST | `/api/v1/articles/:id/publish` | 需要 | 发布（自动生成 slug、重算 schema） |
| POST | `/api/v1/articles/:id/unpublish` | 需要 | 下线，返回 `{article}` |
| GET | `/api/v1/jobs/:id` | 需要 | 查询异步任务（批量生成进度） |

### POST /articles/generate

请求体：

```json
{
  "keyword": "GEO 优化怎么做",
  "keyword_id": 1,
  "title": "",
  "angle": "",
  "tone": "",
  "length": "medium",
  "auto_publish": false
}
```

- `keyword` 与 `keyword_id` 至少提供一个（`keyword_id` 存在时使用其关键词文本与目标 URL）。
- `length`：`short` | `medium` | `long`。
- `auto_publish=true` 时生成后直接发布，否则保存为 `draft`。

响应：`{ "article": { ...article } }`。

- 模型输出 JSON 解析失败时：先尝试提取 ```json 代码块；仍失败则全文作为 `content_md`、标题用关键词生成，`error` 记录说明，仍保存为草稿供人工编辑。
- 生成失败（网络/鉴权等）返回错误，错误体遵循统一结构。

### POST /articles/generate/stream

请求体同 `/articles/generate`。响应 `Content-Type: text/event-stream`，SSE 事件示例：

```
data: {"type":"delta","text":"## 先说结论\n"}

data: {"type":"done","article":{ ...article }}

data: {"type":"error","message":"上游模型返回 401：API Key 无效"}
```

前端用 `fetch` + `ReadableStream` 读取（因为需要携带 `Authorization` 头，不能直接用 EventSource）。

### PUT /articles/:id

局部更新字段：`{title, meta_description, excerpt, content_md, faq, target_url}`。修改 `content_md` 时后端重渲染 `content_html`、重算 `word_count` / `reading_minutes` 与 `schema_json`。响应 `{ "article": { ...article } }`（或直接返回 article，按实现一致为准，前端以 `article` 对象读取）。

### POST /articles/:id/publish 与 /unpublish

无请求体（可传 `{}`）。发布时如 slug 为空则自动生成并保证唯一（冲突追加 `-2`、`-3`），重算 `schema_json`，设置 `published_at`。响应均为 `{ "article": { ...article } }`。

### GET /jobs/:id

```json
{
  "id": 12,
  "type": "batch_article",
  "status": "running",
  "progress": 40,
  "message": "已完成 4/10",
  "created_at": "2026-12-24T08:00:00Z",
  "finished_at": null
}
```

`type`：`article` | `batch_article` | `update`；`status`：`pending` | `running` | `done` | `failed`；`progress` 为 0–100。

## 6. 跳转链接（智能路由）

`link = {id, slug, target_url, title, redirect_type, utm_source, utm_medium, utm_campaign, status, expires_at, clicks, last_click_at, created_at, updated_at}`

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/links?q=&page=&page_size=` | 需要 | 分页列表 |
| POST | `/api/v1/links` | 需要 | 新增链接；slug 冲突 409 |
| PUT | `/api/v1/links/:id` | 需要 | 局部更新 |
| DELETE | `/api/v1/links/:id` | 需要 | 删除，返回 204 |
| GET | `/go/:slug`、`/r/:slug` | 公开 | 跳转（不在 `/api` 下） |

### POST /links

```json
{
  "slug": "geo-guide",
  "target_url": "https://example.com/geo-guide",
  "title": "GEO 指南",
  "redirect_type": 302,
  "utm_source": "article",
  "utm_medium": "cta",
  "utm_campaign": "launch",
  "expires_at": null,
  "status": "active"
}
```

- `slug` 为空时自动生成 6 位 `[a-z0-9]`；冲突返回 409。
- `redirect_type`：`301` | `302`，默认 302。
- `status`：`active` | `disabled`，默认 `active`。
- `expires_at`：ISO8601 时间或 null；过期后跳转返回 404。

### 公开跳转 GET /go/:slug 与 /r/:slug

行为：查 `links` → 校验 `status=active` 且未过期 → 记录 click 事件（UA、Referer、IP hash，关联 `link_id`）→ `links.clicks+1` 并更新 `last_click_at` → 302（或配置的 301）跳转到 `target_url`（配置了 UTM 时按已有 query 合并追加）。链接不存在 / 禁用 / 过期返回简洁 404 HTML 页。

## 7. 统计

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/dashboard/overview?range=30d` | 需要 | 面板总览 |
| GET | `/api/v1/analytics/sources?range=30d` | 需要 | 来源 / 引擎 / Referer / 设备 / 页面排行 |
| GET | `/api/v1/analytics/visits?range=&source=&engine=&event=&page=&page_size=` | 需要 | 访问明细（按时间倒序） |

### GET /dashboard/overview

```json
{
  "range": "30d",
  "kpis": {
    "pv": 1234, "uv": 860, "clicks": 96, "articles": 24, "published": 18,
    "keywords": 40, "ai_pv": 210, "ai_share": 0.1702, "ctr": 0.0778
  },
  "deltas": { "pv": 12.5, "uv": null, "clicks": -3.2 },
  "timeseries": [
    { "date": "2026-12-01", "pv": 0, "uv": 0, "clicks": 0 },
    { "date": "2026-12-02", "pv": 42, "uv": 31, "clicks": 3 }
  ],
  "sources": [ { "name": "AI 搜索", "value": 210, "pct": 0.1702 } ],
  "engines": [ { "name": "ChatGPT", "value": 88, "pct": 0.4189 } ],
  "top_articles": [ { "id": 7, "title": "GEO 优化怎么做", "views": 310, "clicks": 22 } ],
  "top_links": [ { "id": 3, "slug": "geo-guide", "title": "GEO 指南", "target_url": "https://example.com/geo-guide", "clicks": 45 } ],
  "top_keywords": [ { "keyword": "GEO 优化", "articles": 3, "views": 410, "clicks": 28 } ],
  "recent_articles": [ { "id": 7, "title": "GEO 优化怎么做", "keyword": "GEO 优化", "status": "published", "created_at": "2026-12-20T09:00:00Z" } ],
  "recent_visits": [ { "ts": "2026-12-24T08:12:00Z", "path": "/blog/geo-guide", "source": "ai", "engine": "ChatGPT", "referer": "https://chatgpt.com/" } ]
}
```

字段口径（与 ARCHITECTURE 第 5 节一致）：

- `kpis.pv`：区间内 `event='pageview'` 条数；`kpis.uv`：去重 `visitor_id`（空则 `ip_hash`）；`kpis.clicks`：`event='click'` 条数。
- `kpis.ctr = clicks / pv`（0–1，保留 4 位）；`kpis.ai_share = ai_pv / pv`（`ai_pv` 为 `source='ai'` 的 pageview 数）。
- `deltas`：与上一等长周期比较的百分比，保留 1 位小数；上一周期为 0 时为 `null`。
- `sources` 固定五类（AI 搜索、自然搜索、直接访问、社交媒体、外部引荐），值为 0 的省略。
- `engines`：仅出现次数 >0 的引擎，按 value 降序取前 10。
- `timeseries` 补齐区间内每一天，无数据填 0。

### GET /analytics/sources

```json
{
  "sources": [ { "name": "AI 搜索", "value": 210, "pct": 0.1702 } ],
  "engines": [ { "name": "ChatGPT", "value": 88, "pct": 0.4189 } ],
  "referers": [ { "domain": "chatgpt.com", "value": 88 } ],
  "devices": [ { "name": "desktop", "value": 720 } ],
  "top_pages": [ { "path": "/blog/geo-guide", "views": 310, "clicks": 22, "unique": 240 } ]
}
```

### GET /analytics/visits

查询参数：`range`、`source`、`engine`、`event`、`page`、`page_size`。响应：

```json
{
  "items": [
    {
      "id": 9012, "ts": "2026-12-24T08:12:00Z", "event": "pageview",
      "path": "/blog/geo-guide", "title": "GEO 优化怎么做", "referer": "https://chatgpt.com/",
      "source": "ai", "engine": "ChatGPT", "device": "desktop",
      "visitor_id": "0b1c...", "country": "", "article_id": 7, "link_id": null
    }
  ],
  "total": 1234,
  "page": 1,
  "page_size": 20
}
```

## 8. 系统信息与更新

| 方法 | 路径 | 认证 | 说明 |
|---|---|---|---|
| GET | `/api/v1/system/info` | 需要 | 运行信息与环境能力 |
| GET | `/api/v1/system/updates/check` | 需要 | 检查 GitHub Release 新版本 |
| POST | `/api/v1/system/updates/apply` | 需要 | 触发一键更新（异步） |
| GET | `/api/v1/system/updates/jobs/:id` | 需要 | 更新任务进度 |
| GET | `/api/v1/system/updates/history` | 需要 | 更新历史 |

### GET /system/info

```json
{
  "version": "v0.1.0",
  "commit": "a1b2c3d",
  "build_time": "2026-12-24T08:00:00Z",
  "go_version": "go1.21.13",
  "uptime_seconds": 3600,
  "db_size_bytes": 245760,
  "counts": { "articles": 24, "keywords": 40, "links": 6, "visits": 1234 },
  "runtime": "docker",
  "can_self_update": true,
  "update_mode": "docker"
}
```

- `update_mode` / `can_self_update` 由运行环境判定：Docker 模式（容器内且 docker.sock 可访问）、二进制模式（非容器且可执行文件可写），否则为不支持。

### GET /system/updates/check

调用 GitHub Releases API（`update.repo`，可选 token）。响应：

```json
{
  "current_version": "v0.1.0",
  "latest_version": "v0.2.0",
  "has_update": true,
  "release_notes": "## 新增\n- ...",
  "release_url": "https://github.com/Mr-losfer/polaris-geo/releases/tag/v0.2.0",
  "published_at": "2026-12-30T10:00:00Z",
  "assets": [
    { "name": "polaris_v0.2.0_linux_amd64.tar.gz", "size": 12345678, "download_url": "https://..." },
    { "name": "checksums.txt", "size": 160, "download_url": "https://..." }
  ],
  "can_auto_update": true,
  "update_mode": "docker",
  "checked_at": "2026-12-24T08:30:00Z"
}
```

- 仓库没有 Release 或网络失败时仍返回 200，并通过 `error` 字段说明原因（如 `"error": "访问 GitHub API 失败：..."`），不返回 500。
- 版本比较为 semver（去掉 `v` 前缀）。

### POST /system/updates/apply

请求体：`{ "version": "v0.2.0" }`（缺省取最新版本）。成功响应：

```json
{ "job_id": 15, "mode": "docker" }
```

- 当前环境不支持自动更新时返回 400：`{ "error": "当前运行环境不支持自动更新，请手动更新", "code": "update_unsupported" }`。
- 失败原因写入 job 的 `message` 与 `update_history`。

### GET /system/updates/jobs/:id

结构同 `/jobs/:id`，另带 `from_version`、`to_version`、`mode`：

```json
{
  "id": 15, "type": "update", "status": "running", "progress": 30,
  "message": "正在拉取镜像 ghcr.io/mr-losfer/polaris-geo:v0.2.0",
  "created_at": "2026-12-24T08:31:00Z", "finished_at": null,
  "from_version": "v0.1.0", "to_version": "v0.2.0", "mode": "docker"
}
```

### GET /system/updates/history

```json
{
  "items": [
    {
      "id": 1, "from_version": "v0.1.0", "to_version": "v0.2.0",
      "mode": "docker", "status": "success",
      "message": "更新完成，新容器已启动", "created_at": "2026-12-24T08:32:00Z"
    }
  ]
}
```

## 9. 公开追踪接口

以下接口无需认证，供任意站点嵌入使用。

### GET /t.js

返回追踪脚本 JavaScript（`Content-Type: application/javascript; charset=utf-8`，`Cache-Control` 5 分钟）。脚本行为：

1. 生成/读取 `localStorage.polaris_vid`（访客 UUID）与 `sessionStorage.polaris_sid`（会话 ID）；
2. 基础识别 `document.referrer`（最终来源分类以后端为准）；
3. 通过 `navigator.sendBeacon('/api/v1/track', JSON.stringify({event:'pageview', path, title, referer, visitor_id, session_id, screen, language}))` 上报；不支持时回退 `fetch(..., {keepalive:true})`；
4. 暴露全局 `window.Polaris.track(event, extra)` 用于点击/转化事件；
5. 每个页面加载只在初始化时上报一次 pageview（不劫持 `history`）。

嵌入示例：

```html
<script defer src="https://geo.example.com/t.js"></script>
<script>
  // 按钮/链接点击埋点（可选）
  document.querySelector('#cta').addEventListener('click', function () {
    window.Polaris && window.Polaris.track('click', { label: 'article-cta' });
  });
</script>
```

### POST /api/v1/track

- 公开，JSON 请求体，限流 120 次/分钟/IP。
- 请求体字段：`{ "event": "pageview", "path": "/blog/geo-guide", "title": "...", "referer": "https://chatgpt.com/", "visitor_id": "...", "session_id": "...", "screen": "1440x900", "language": "zh-CN", "meta": {} }`（`event` 缺省 `pageview`，可为 `click` / `conversion`）。
- 服务端推导：`source`、`engine`、`device`（desktop|mobile|tablet|bot|other）、`ip_hash`（IP+salt 的 SHA-256 前 16 位）、`country`（可空）。命中机器人 UA 标记（bot / spider / crawler / headless 等）不记录，直接返回 204。
- 响应：204 No Content。

来源识别规则摘要（详细规则见契约第 5.8 节，实现位于 `backend/internal/tracker`）：
- 先看 Referer 主机名，再看 UTM `utm_source`，都没有则为 `direct`；
- AI 引擎命中（chatgpt.com、perplexity.ai、gemini.google.com、claude.ai、copilot.microsoft.com、doubao.com、kimi.com、chat.deepseek.com、yuanbao.tencent.com、yiyan.baidu.com、tongyi.aliyun.com、metaso.cn、grok.com 等）→ `source=ai`；
- 传统搜索引擎（google.*、bing.com、baidu.com、so.com、sogou.com、yandex.*、duckduckgo.com、naver.com、ecosia.org）→ `source=search`；
- 社交媒体（weibo.com、weixin/wechat、mp.weixin.qq.com、zhihu.com、xiaohongshu.com、douyin.com、tiktok.com、twitter.com/x.com、facebook.com、linkedin.com、reddit.com、youtube.com、bilibili.com）→ `source=social`；
- 站内 Referer（主机等于本站 host）→ `direct`；
- 其余 → `source=external`，`engine` 记 Referer 域名。

### GET /api/v1/track/px.gif

查询参数 `e`（事件，默认 pageview）、`p`（路径）。记录一次访问后返回 1×1 透明 GIF（`image/gif`），用于不支持 JS 的场景。

## 10. 公开 SEO 页面

以下路径不在 `/api/v1` 下，均无需认证。

| 路径 | 说明 |
|---|---|
| `/blog/:slug` | 已发布文章服务端渲染页：`<title>`（`标题 — 站点名`）、meta description、canonical（`site_url` + `/blog/slug`）、OG/Twitter、JSON-LD（Article + FAQPage + BreadcrumbList）、语义化正文、FAQ `<details>`、发布日期/阅读时长/作者、CTA、相关文章 3 篇、内嵌 `/t.js`。未发布或不存在返回 404 简洁中文页并带 `noindex` |
| `/sitemap.xml` | 首页 + 全部已发布文章 + 公开页，`lastmod` 取 `updated_at` |
| `/robots.txt` | `User-agent: *`、`Allow: /`、`Disallow: /api/`、`Disallow: /go/`、`Sitemap: <site_url>/sitemap.xml` |
| `/llms.txt` | Markdown 格式：站点名、描述、品牌、最新 50 篇已发布文章（标题 + 绝对链接 + 摘要）、关键链接 |
| `/` | 公开首页（服务端渲染，HTML）：站点名/描述、canonical、OG/Twitter、JSON-LD（WebSite + Organization + WebPage）、四项能力、最新 12 篇已发布文章、页脚资源链接；`site.tracking_enabled=true` 时注入 `/t.js` |
| `/admin`、`/admin/*` | 管理后台 SPA 入口（`/admin/login` 等）；旧路径 `/login`、`/articles`、`/settings` 等 301 到 `/admin` 前缀 |
| `/indexnow.txt`、`/indexnow-key.txt`、`/{key}.txt` | IndexNow 域名所有权验证文件，返回当前 key 原文（`text/plain`）；key 为空时 404 |
| `/BingSiteAuth.xml` | Bing 站长验证文件：优先 `bing_site_auth`，其次已上传的 `BingSiteAuth.xml`（`application/xml`），都没有则 404 |
| `/<验证文件名>` | 已上传的站长验证文件原样输出；未命中时若为 `{indexnow_key}.txt` 返回 IndexNow key，否则 404 |
| 其他未知路径 | 404 简洁中文页（`noindex, nofollow`），不再回退 `index.html` |

## 11. curl 实战示例

以下示例假设服务运行在 `http://localhost:8080`，使用 shell 变量简化。依次演示：登录 → 保存 AI 配置 → 生成文章 → 发布 → 查看概览。

```bash
BASE=http://localhost:8080

# 1) 首次初始化管理员（已初始化则跳过，直接登录）
curl -s -X POST "$BASE/api/v1/auth/setup" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"ChangeMe-2026!"}'

# 2) 登录并取 token
TOKEN=$(curl -s -X POST "$BASE/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"ChangeMe-2026!"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')
AUTH="Authorization: Bearer $TOKEN"

# 3) 保存 AI 配置（API Key 加密入库，后续 GET 只返回掩码）
curl -s -X PUT "$BASE/api/v1/settings/ai" \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"base_url":"https://api.openai.com/v1","api_key":"sk-你的真实密钥","model":"gpt-4o-mini","enabled":true}'

# 4) 测试连通性
curl -s -X POST "$BASE/api/v1/ai/test" -H "$AUTH" -H 'Content-Type: application/json' -d '{}'

# 5) 配置站点（site_url 用于 canonical / sitemap）
curl -s -X PUT "$BASE/api/v1/settings/site" \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"site_name":"Polaris GEO","site_url":"https://geo.example.com","brand_name":"Polaris"}'

# 6) 生成一篇文章（同步等待；前端超时设置 180s）
curl -s -X POST "$BASE/api/v1/articles/generate" \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"keyword":"GEO 优化怎么做","length":"medium","auto_publish":false}' \
  | python3 -c 'import sys,json;a=json.load(sys.stdin)["article"];print(a["id"], a["title"], a["status"])'

# 7) 发布文章（假设文章 id 为 1）
curl -s -X POST "$BASE/api/v1/articles/1/publish" -H "$AUTH" -H 'Content-Type: application/json' -d '{}'

# 8) 查看公开页与站点地图
curl -s "$BASE/blog/<slug-from-step-6>" | head -40
curl -s "$BASE/sitemap.xml"

# 9) 查看统计概览（30 天）
curl -s "$BASE/api/v1/dashboard/overview?range=30d" -H "$AUTH" | python3 -m json.tool | head -60

# 10) 创建跳转链接并测试
curl -s -X POST "$BASE/api/v1/links" \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"target_url":"https://example.com/landing","title":"落地页","utm_source":"article"}'
curl -sI "$BASE/go/<slug>"     # 期望 302 Location: https://example.com/landing?utm_source=article

# 11) 检查更新（无 Release 或网络失败也返回 200，error 字段说明原因）
curl -s "$BASE/api/v1/system/updates/check" -H "$AUTH" | python3 -m json.tool
```

## 11.1 异步 AI 生成（v0.1.4，推荐）

推理型模型单次生成常需 60–120 秒，长连接易被代理或浏览器预览通道切断。推荐改用异步任务模式：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/articles/generate/async` | 请求体同 `/articles/generate`，立即返回 `202` 与 `{job_id, status, message}`；生成在后端独立执行，与 HTTP 连接生命周期无关 |
| GET | `/jobs/:id` | 轮询任务状态；`status=done` 时 `result.article_id` 可用于跳转文章详情，`status=failed` 时 `message` 为具体失败原因 |

```bash
# 提交异步生成任务
curl -s -X POST http://localhost:8080/api/v1/articles/generate/async \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"keyword":"企业如何做 GEO 优化","length":"short"}'
# => {"job_id":12,"status":"pending","message":"已提交生成任务，请轮询任务状态"}

# 轮询结果
curl -s http://localhost:8080/api/v1/jobs/12 -H "Authorization: Bearer $TOKEN"
# => {"id":12,"status":"done","progress":100,"result":{"article_id":5,...}}
```

## 12. 收录提交（v0.1.2）

> 完整契约见 [SUBMISSIONS_CONTRACT.md](SUBMISSIONS_CONTRACT.md)。所有接口需 Bearer 认证，除公开 `GET /<indexnow_key>.txt`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/settings/submissions` | 引擎列表、模式、启用与配置状态、自动提交策略、IndexNow key 与 keyLocation |
| PUT | `/settings/submissions` | 局部更新策略与各引擎配置（凭据加密存储，传空或掩码保留原值） |
| POST | `/submissions/submit` | 批量提交（`article_ids` / `urls` / `all_published`、`engines`、`force`），返回 `job_id` |
| GET | `/submissions/jobs/:id` | 提交任务进度（与 `/jobs/:id` 同源） |
| POST | `/submissions/engines/:engine/test` | 单引擎连通测试（用站点首页 URL，会消耗一次配额） |
| GET | `/submissions/overview?range=30d` | 提交统计 KPI、按引擎、按天趋势、最近记录 |
| GET | `/submissions/logs?range=&engine=&status=&page=&page_size=` | 提交日志分页 |
| GET | `/<indexnow_key>.txt`（公开） | IndexNow 域名所有权验证文件 |

`GET /dashboard/overview` 自 v0.1.2 起增加 `submissions` 字段（`urls`、`success`、`failed`、`success_rate`、`engines`、`recent`），与 `/submissions/overview` 口径一致。

示例：

```bash
# 查看引擎与 IndexNow 自动生成的 key
curl -s http://localhost:8080/api/v1/settings/submissions -H "Authorization: Bearer $TOKEN"

# 手动将全部已发布文章提交到已启用的引擎
curl -s -X POST http://localhost:8080/api/v1/submissions/submit \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"all_published":true,"mode":"manual","force":false}'
```
