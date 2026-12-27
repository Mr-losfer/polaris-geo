# Polaris GEO — 收录提交专项契约（v0.1.2）

> 本文件是 `docs/CONTRACT.md` 的增量契约，定义「第三方引擎对接、自动提交收录、提交统计」的全部接口与行为。实现必须以本文件为准。

## 1. 设计原则与合规口径

- **所有提交只是「通知引擎来抓取」，不保证收录、排名或展示效果**；UI 与文档不得承诺收录成功。
- **三类接入方式并存**：
  1. **免配置（zero_config）**：无需任何外部平台 token / API Key。
     - `indexnow`：系统自动生成 32 位十六进制 key，持久化在 settings，并由本服务公开托管 `GET /<key>.txt`（内容为 key 本身，text/plain）。提交时向 `https://api.indexnow.org/indexnow` POST JSON `{host, key, keyLocation, urlList}`，一次覆盖 Bing / Yandex / Naver / Seznam / Yep / Amazon 等 IndexNow 成员。keyLocation = `<site_url>/<key>.txt`。
     - `baidu_js`：无需 token。公开文章页 `/blog/:slug` 注入百度官方自动推送 JS（`https://zz.bdstatic.com/linksubmit/push.js`），由百度蜘蛛访问时自动推送；该方式为页面端行为，后端不伪造提交成功计数。
  2. **Token / API Key 模式**：用户在后台填写后启用，后端自动提交。
     - `baidu_api`：`POST http://data.zz.baidu.com/urls?site=<site>&token=<token>`（**必须 HTTP**：该域名证书仅覆盖 `*.baidu.com` 一级子域，HTTPS 会 x509 校验失败；且 `site` 与 `token` 须**原样拼入查询串、不能 URL 编码**，百度不解析编码后的 site，会返回 `400 site init fail`），`Content-Type: text/plain`，URL 每行一条，单批最多 2000；解析 `success`、`remain`、`error`/`message`。
     - `bing_api`：`POST https://ssl.bing.com/webmaster/api.svc/json/SubmitUrlBatch?apikey=<key>`，JSON `{siteUrl, urlList}`，单批最多 500，成功返回 HTTP 200 `{"d":null}`。
     - `google_indexing`：填写 Google Service Account JSON（加密存储），后端自实现 OAuth2 JWT（RS256，scope `https://www.googleapis.com/auth/indexing`）换取 access token，逐条 `POST https://indexing.googleapis.com/v3/urlNotifications:publish`，body `{url, type:"URL_UPDATED"}`。**UI 必须注明 Google 官方限制：Indexing API 主要面向 JobPosting / BroadcastEvent 等限时内容，普通网页建议同时使用 sitemap.xml 与 Search Console。**
     - `so360`：`POST https://data.360.cn/api/submit?site=<site>&token=<token>`，`text/plain` 每行一个 URL；允许自定义 `endpoint` 覆盖。文档注明接口以 360 站长平台当前说明为准。
  3. **自定义 Webhook（custom_webhook）**：适配搜狗、神马、自建服务或 AI 搜索分发平台。可配置 `endpoint`、`method`（POST/PUT）、`headers_json`、`body_template`（支持 `{{urls}}`、`{{url}}`、`{{site_url}}`、`{{token}}` 占位符）、`token`（可选，加密存储）、`batch_mode`（true=批量，false=逐条）。
- **AI 搜索引擎说明**：ChatGPT / Perplexity / 豆包 / Kimi / DeepSeek 等无公开 URL 提交 API；通过 `/llms.txt`、`/sitemap.xml`、IndexNow 与权威信源交叉印证提升可发现性，不得伪造「提交到 AI 引擎成功」。
- **凭据安全**：所有 token / api_key / service_account_json 使用既有 `store.EncryptedSetting` AES-256-GCM 加密落库，GET 接口只返回掩码 + `has_credential`；日志与提交记录不输出完整凭据。

## 2. 数据库新增表

```sql
CREATE TABLE IF NOT EXISTS submission_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  engine TEXT NOT NULL,              -- indexnow|baidu_api|bing_api|google_indexing|so360|custom_webhook
  url TEXT NOT NULL,
  article_id INTEGER,
  mode TEXT NOT NULL DEFAULT 'auto', -- auto|manual|scheduled|test
  status TEXT NOT NULL,              -- success|failed
  http_status INTEGER NOT NULL DEFAULT 0,
  submitted_count INTEGER NOT NULL DEFAULT 0,
  message TEXT NOT NULL DEFAULT '',
  response_json TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_submission_logs_ts ON submission_logs(ts); -- 注意字段名为 created_at
CREATE INDEX IF NOT EXISTS idx_submission_logs_engine_ts ON submission_logs(engine, created_at);
CREATE INDEX IF NOT EXISTS idx_submission_logs_url_engine ON submission_logs(url, engine, created_at);
```

> 索引请按 `created_at` 建，不要写 `ts`。

新增 settings 键（通过 `config.DefaultSettings` 补默认值，不改变已有键）：
- `submit.auto_on_publish` = `"true"`
- `submit.auto_on_update` = `"true"`
- `submit.scheduled_retry` = `"true"`
- `submit.indexnow_key` = 首次使用时自动生成 32 位小写十六进制字符串并持久化（不加密，需公开托管）
- `submit.engine.indexnow_enabled` = `"true"`（免配置默认开启）
- `submit.engine.baidu_js_enabled` = `"true"`（免配置默认开启）
- `submit.engine.baidu_api_enabled` = `"false"`，`submit.baidu_token` = `""`（加密）
- `submit.engine.bing_api_enabled` = `"false"`，`submit.bing_api_key` = `""`（加密）
- `submit.engine.google_indexing_enabled` = `"false"`，`submit.google_service_account` = `""`（加密）
- `submit.engine.so360_enabled` = `"false"`，`submit.so360_token` = `""`（加密），`submit.so360_endpoint` = `""`
- `submit.engine.custom_webhook_enabled` = `"false"`，`submit.webhook_endpoint` = `""`，`submit.webhook_method` = `"POST"`，`submit.webhook_headers` = `""`，`submit.webhook_body_template` = `""`，`submit.webhook_token` = `""`（加密），`submit.webhook_batch_mode` = `"true"`

## 3. 引擎元数据（GET 返回给前端）

| id | 名称 | mode | 默认启用 | 凭据 |
|---|---|---|---|---|
| `indexnow` | IndexNow（Bing / Yandex / Naver 等） | `zero_config` | 是 | 自动生成 key（可自定义） |
| `baidu_js` | 百度自动推送 JS（页面端） | `zero_config` | 是 | 无 |
| `baidu_api` | 百度普通收录 API | `api_key` | 否 | `token` |
| `bing_api` | Bing URL Submission API | `api_key` | 否 | `api_key` |
| `google_indexing` | Google Indexing API | `api_key` | 否 | `service_account_json` |
| `so360` | 360 搜索主动推送 | `api_key` | 否 | `token`（可选 `endpoint`） |
| `custom_webhook` | 自定义 Webhook（搜狗/神马/自建） | `api_key` | 否 | `endpoint` + 可选 `token` |

## 4. API 契约（`/api/v1`，除标注公开外均需 Bearer 认证）

### 4.1 设置

`GET /settings/submissions` →
```json
{
  "auto_submit_on_publish": true,
  "auto_submit_on_update": true,
  "scheduled_retry": true,
  "indexnow_key": "<32 hex>",
  "indexnow_key_location": "https://example.com/<key>.txt",
  "baidu_js_script": "https://zz.bdstatic.com/linksubmit/push.js",
  "engines": [
    {
      "id": "indexnow", "name": "IndexNow", "mode": "zero_config",
      "enabled": true, "configured": true, "has_credential": false,
      "credential_mask": "", "endpoint": "", "hint": "..."
    }
  ]
}
```
`PUT /settings/submissions` 请求体（局部更新；凭据字段传空字符串或掩码值表示保留原值）：
```json
{
  "auto_submit_on_publish": true,
  "auto_submit_on_update": true,
  "scheduled_retry": true,
  "engines": {
    "indexnow": {"enabled": true, "key": ""},
    "baidu_js": {"enabled": true},
    "baidu_api": {"enabled": true, "token": "your-token"},
    "bing_api": {"enabled": true, "api_key": "your-key"},
    "google_indexing": {"enabled": true, "service_account_json": "{...}"},
    "so360": {"enabled": true, "token": "", "endpoint": ""},
    "custom_webhook": {"enabled": true, "endpoint": "https://...", "method": "POST", "headers_json": "{}", "body_template": "{\"urls\":{{urls}}}", "token": "", "batch_mode": true}
  }
}
```
响应同 GET。`indexnow.key` 若提供须满足 8–128 位 `[A-Za-z0-9-]`；不提供则自动生成并持久化。

### 4.2 提交操作

`POST /submissions/submit`：
```json
{"article_ids": [1,2], "urls": ["https://example.com/blog/a"], "all_published": false, "engines": ["indexnow","baidu_api"], "mode": "manual"}
```
- `article_ids` / `urls` / `all_published` 至少提供其一；`engines` 为空表示所有已启用且已配置的引擎（不含 `baidu_js`，其为页面端行为）。
- 创建 `jobs` 记录（`type="submit"`，`status="pending"`），异步执行并更新 progress/message；返回 `{"job_id": 123}`。
- `GET /jobs/:id`（既有接口）可查询进度；另提供 `GET /submissions/jobs/:id` 别名。
- 状态消息格式：`已完成 X/Y，成功 A，失败 B`。

`POST /submissions/engines/:engine/test`：
- 使用 `site_url`（若为空返回 400 `site_url_required`）首页 URL 向该引擎发起一次真实提交（会消耗一次配额，UI 需提示）；响应 `{ok, engine, http_status, message, latency_ms}`。
- `baidu_js` 不支持服务端测试，返回 400 `test_unsupported` 并说明原因。

### 4.3 统计与日志

`GET /submissions/overview?range=7d|30d|90d` →
```json
{
  "range": "30d",
  "kpis": {"urls_submitted": 0, "success": 0, "failed": 0, "success_rate": 0, "enabled_engines": 0, "zero_config_engines": 0},
  "engines": [{"engine": "indexnow", "name": "IndexNow", "mode": "zero_config", "enabled": true, "success": 0, "failed": 0, "success_rate": 0, "last_submitted_at": null}],
  "timeseries": [{"date": "2026-12-01", "success": 0, "failed": 0}],
  "recent": [{"id": 1, "ts": "2026-12-24T06:00:00Z", "engine": "indexnow", "url": "", "article_id": 1, "mode": "auto", "status": "success", "http_status": 200, "message": "accepted"}]
}
```
- `urls_submitted` = 区间内 `submitted_count` 之和（成功记录）；`success_rate` = success / (success + failed)，保留 4 位小数（无记录为 0）。
- `timeseries` 补齐区间内每一天（无数据填 0），按站点时区切日。
- `engines` 返回所有已配置/启用引擎（含 0 值）以及日志中出现过的引擎。

`GET /submissions/logs?range=&engine=&status=&page=&page_size=` → `{items:[...], total, page, page_size}`，`ts` 倒序。

**Dashboard 扩展**：`GET /dashboard/overview?range=30d` 增加字段：
```json
"submissions": {"urls": 0, "success": 0, "failed": 0, "success_rate": 0, "engines": [{"name": "IndexNow", "success": 0, "failed": 0}], "recent": []}
```
与 `submissions/overview` 同源，字段缺失时前端按 0 处理，保证向后兼容。

## 5. 自动触发与去重

- **发布文章** `POST /articles/:id/publish` 成功 → 若 `auto_submit_on_publish=true`，异步提交 `/blog/<slug>`。
- **更新已发布文章** `PUT /articles/:id` 成功且 `status=published` → 若 `auto_submit_on_update=true`，异步提交。
- **定时补提交**：若 `scheduled_retry=true`，启动后每 6 小时（可用 `POLARIS_SUBMIT_INTERVAL` 覆盖，支持 Go duration，如 `30m`）扫描已发布文章补提交；失败引擎下次重试。
- **去重**：同一 `(url, engine)` 若存在 `status='success'` 且 `created_at >= article.updated_at` 的记录，则跳过，避免重复消耗配额。手动提交可传 `"force": true` 忽略去重。
- 自动触发失败不得阻塞文章发布/编辑主流程；错误记入 `submission_logs`，日志脱敏。

## 6. 公开路由（非 SPA）

- `GET /<indexnow_key>.txt`：返回当前 IndexNow key 原文（`text/plain; charset=utf-8`，无认证），供搜索引擎验证域名所有权。必须在 SPA fallback 之前注册。
- `GET /blog/:slug`：当 `baidu_js` 启用时，在 `<head>` 注入官方自动推送 JS（百度现有代码，不引入其他外链）：
```html
<script>
(function(){var bp=document.createElement('script');var curProtocol=window.location.protocol.split(':')[0];
if(curProtocol==='https'){bp.src='https://zz.bdstatic.com/linksubmit/push.js';}
else{bp.src='http://push.zhanzhang.baidu.com/push.js';}
var s=document.getElementsByTagName('script')[0];s.parentNode.insertBefore(bp,s);})();
</script>
```

## 7. 前端页面与统计面板

- 新增导航项「收录提交」`/submissions`：
  - KPI：提交 URL 数、成功、失败、成功率、启用引擎数；时间范围切换 7d/30d/90d。
  - 引擎配置区：每个引擎一张卡片（名称、免配置/API Key 徽章、启用开关、凭据输入框、endpoint 等扩展字段、保存、测试连通）；IndexNow 卡片展示自动生成 key 与 keyLocation 并提供复制；百度 JS 卡片展示启用状态与说明。
  - 手动提交区：选择文章或输入 URL，勾选引擎，提交并显示 job 进度。
  - 提交记录表：时间、引擎、URL、触发方式、状态、HTTP、消息；筛选（引擎/状态）与分页。
  - 合规说明条：提交仅通知引擎抓取，不保证收录；Google Indexing API 限制；AI 引擎无公开提交 API，通过 `llms.txt` / `sitemap.xml` 支持。
- Dashboard 增加「提交收录统计」区块：按引擎成功/失败分布 + 按天提交趋势 + 最近提交记录，与现有黑蓝白风格一致。
- 响应式：桌面两列、移动端单列，零横向溢出。

## 8. 验收标准

- 后端：`go vet ./...`、`go test ./...`、`go build ./...` 全通过；新增 `internal/submitter` 包单测覆盖 IndexNow payload、百度 text/plain、Bing batch、Google JWT 构造、Webhook 模板、去重逻辑、统计聚合。
- 用本地 mock 引擎服务器真实跑通：免配置 IndexNow（含 `/<key>.txt` 验证）、百度 API、Bing API、自定义 Webhook 的成功/失败/限流场景；发布文章自动触发并写入 `submission_logs` 与 dashboard 统计。
- 前端：`npm run build` 通过；Playwright 验证 `/submissions` 与 Dashboard 新区块在 1440/390 宽度无溢出、无控制台错误。
- 文档：`CONTRACT.md` 增加对本文件的引用，`API.md`、`README.md`、`AGENTS.md`、`CHANGELOG.md` 同步更新；严禁写入任何真实凭据。
