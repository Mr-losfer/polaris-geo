# 搜索引擎站长验证：HTML 标签 + 验证文件上传 —— 增量契约（v0.1.6）

> 与 `docs/CONTRACT.md`、`docs/SUBMISSIONS_CONTRACT.md`、`docs/PUBLIC_SITE_CONTRACT.md` 共同生效。冲突处以本文件为准。

## 1. 目标

1. 后台可配置并自动在公开页 `<head>` 注入站长验证 `<meta>` 标签（Google / Bing / 百度 / 360 / 搜狗 / 神马 / 头条 / Yandex 等）。
2. 后台可上传验证文件（`BingSiteAuth.xml`、`google<code>.html`、`baidu_verify_*.html`、`sogou_verify_*.html`、`so_verify_*.txt`、`360_verify_*.html` 等），自动托管在站点根路径 `/<filename>`。
3. 保持已有 `/BingSiteAuth.xml` 手动设置与 IndexNow `/{key}.txt` 兼容。

## 2. 数据与设置

- 设置键 `site.verify_meta`（string，≤4096 字节，默认 `""`）：用户保存的原始多行文本。
- 新增表 `verify_files`（`migrations.go` 中 `CREATE TABLE IF NOT EXISTS`）：
  - `name TEXT PRIMARY KEY`
  - `content BLOB NOT NULL`
  - `content_type TEXT NOT NULL`
  - `size INTEGER NOT NULL`
  - `created_at INTEGER NOT NULL`
  - `updated_at INTEGER NOT NULL`
- `store` 方法：`UpsertVerifyFile(name, content, contentType)`、`GetVerifyFile(name)`、`ListVerifyFiles()`、`DeleteVerifyFile(name)`。

## 3. API

### 3.1 站点设置扩展

- `GET /api/v1/settings/site` 增加：
  - `verify_meta`: string（原始文本）
  - `verify_metas`: `[{ "name": "...", "content": "..." }]`（后端解析后的结果）
- `PUT /api/v1/settings/site` 接受 `verify_meta`（string，≤4096 字节，超出 400）。

**解析规则（后端集中实现，幂等、可单测）**：
- 扫描文本中的所有 `<meta ...>` 标签（大小写不敏感，支持一行多个标签、属性跨行、直接粘贴整段 `<head>` 片段）；不是 `<meta` 开头的片段忽略。
- 只提取 `name` 与 `content` 属性；含 `http-equiv`、`charset`、`property` 的行直接忽略。
- `name` 必须匹配 `(?i)^[a-z0-9._:-]{1,64}$` 且包含 `verif` 或 `validat` 子串（覆盖 `google-site-verification`、`msvalidate.01`、`baidu-site-verification`、`sogou_site_verification`、`360-site-verification`、`so_verify`、`shenma-site-verification`、`bytedance-verification-code`、`yandex-verification`、`p:domain_verify` 等）。
- `content` 必须非空、≤512 字符、且不含 `<`、`>`、`"`、`'`、换行等危险字符（允许字母数字与 `._:-+/=` 等）。
- 最多保留 20 条，按 `name` 去重（后者覆盖前者）。

### 3.2 验证文件管理（认证，`/api/v1`）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/v1/site/verify-files` | — | `{ "items": [{ "name", "size", "content_type", "url", "updated_at" }] }`，`url` 为 `{site_base}/{name}`（site_url 为空时用相对 `/{name}`） |
| POST | `/api/v1/site/verify-files` | `{ "name": "BingSiteAuth.xml", "content": "<users>...</users>" }` | 新建 201，覆盖 200；`{ "item": {...} }` |
| DELETE | `/api/v1/site/verify-files/{name}` | — | 204；不存在 404 `{error, code:"not_found"}` |

**校验**：
- `name` 匹配 `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`，不含 `..`；扩展名（小写）仅允许 `html`、`htm`、`xml`、`txt`；否则 400 `invalid_filename`（中文提示）。
- `content` 非空且 ≤ 65536 字节；否则 400 `invalid_content`。
- `content_type` 由扩展名决定：`html/htm` → `text/html; charset=utf-8`；`xml` → `application/xml; charset=utf-8`；`txt` → `text/plain; charset=utf-8`。
- 覆盖上传更新 `updated_at`。

### 3.3 公开访问（不在 `/api` 下）

- `GET /{name}`（根路径单段）按以下优先级：
  1. 已注册静态路由（`/t.js`、`/robots.txt`、`/sitemap.xml`、`/llms.txt`、`/indexnow.txt`、`/indexnow-key.txt`、`/BingSiteAuth.xml` 等）。
  2. `verify_files` 表中存在 `name` → 原样输出 `content`，`Content-Type` 按上表，`Cache-Control: public, max-age=300`，`X-Content-Type-Options: nosniff`（全局已有则不必重复）。
  3. `name` 等于 `{indexnow_key}.txt` → 输出 key 原文（保持旧行为）。
  4. 否则 404（沿用 404 HTML 页）。
- `/BingSiteAuth.xml` 优先级：`site.bing_site_auth` 非空 → 输出该设置内容；否则若 `verify_files` 存在 `BingSiteAuth.xml` → 输出上传内容；否则 404。
- 路由实现建议：移除 `/{key}.txt` 单独路由，由统一的根文件 handler 处理（静态路由优先由 chi 保证）；不要影响 `/admin`、`/api`、`/blog/*`、`/go/*`、`/r/*`。
- `GET /{name}` 仅允许 GET/HEAD；非白名单文件名不会进入数据库查询。

## 4. HTML 标签注入

- 公开首页 `/` 与文章页 `/blog/:slug` 的 `<head>` 中，在 `<title>`/description 之后输出解析后的验证标签，每个一行：
  `<meta name="google-site-verification" content="...">`
  （属性值 HTML 转义；不输出原始用户文本，只输出后端解析后重建的标准标签）。
- 404 页与其他页面不注入。

## 5. 前端（`frontend/src/pages/SettingsSite.tsx`）

- 「搜索引擎验证」卡片扩展为三块（保持现有卡片/按钮/textarea 风格，使用已有 CSS 变量，不引新依赖）：
  1. **HTML 标签验证**：textarea 绑定 `verify_meta`，说明「粘贴完整 `<meta name="...-site-verification" content="...">` 标签，一行一个；保存后自动注入首页与文章页 `<head>`」，并展示当前已解析出的标签数量/名称（来自 `verify_metas`）。保存复用整页保存。
  2. **验证文件上传**：文件选择 `<input type="file" multiple accept=".html,.htm,.xml,.txt">`，读取文本后逐个调用 `POST /site/verify-files`，成功 toast 并刷新列表；另提供「手动添加」折叠表单（文件名 + 内容 textarea）作为备用。常见文件名提示：`BingSiteAuth.xml`、`google<code>.html`、`baidu_verify_*.html`、`sogou_verify_*.html`、`so_verify_*.txt`、`360_verify_*.html`。
  3. **已上传验证文件**：列表展示名称、访问地址（完整 URL，可复制）、大小、更新时间、删除按钮（删除前确认或直接删除并 toast）；空状态说明。
  4. 保留原有 BingSiteAuth.xml 手动粘贴字段（并注明与上传 `BingSiteAuth.xml` 同时存在时手动字段优先）。
- 类型与 API：`SiteSettings` 增加 `verify_meta?: string`、`verify_metas?: {name:string;content:string}[]`；新增 `VerifyFile` 类型；在 `lib/api.ts` 增加 `siteVerifyFiles.list/create/remove`（路径 `/site/verify-files`）。
- 保持 1440 / 900 / 390 无横向溢出，按钮触达 ≥ 40px。

## 6. 文档与版本

- 新增本文件 `docs/VERIFY_CONTRACT.md`；更新 `docs/API.md`、`README.md`、`AGENTS.md`、`CHANGELOG.md`（`[0.1.6] - 2026-12-27`），`docker-compose.yml` VERSION 改 `v0.1.6`。

## 7. 验收

- 后端：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go build ./...` 全通过；新增测试覆盖：meta 解析（乱序/单双引号/非法行/http-equiv 忽略/去重/上限）、首页与文章页注入、verify_files 上传/覆盖/列表/删除/公开访问/非法文件名/超长/删除不存在、`BingSiteAuth.xml` 回退上传文件、`/{key}.txt` 仍可用、未知根路径 404。
- 前端：`npm run build` 通过；Playwright 验证设置页上传 `google-test.html` 与保存 meta 后，首页与文章页 `<head>` 含对应标签、`/google-test.html` 返回 200 内容一致、删除后 404、390 宽度无溢出、控制台 0 错误。
