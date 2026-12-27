# 公开首页 / 后台 /admin / IndexNow / Bing 验证 —— 增量契约（v0.1.5）

> 本文件是 v0.1.5 改造的唯一增量基准，与 `docs/CONTRACT.md`、`docs/SUBMISSIONS_CONTRACT.md` 共同生效。冲突处以本文件为准。

## 1. 目标

1. `GET /` 改为**公开 SEO/GEO 首页（服务端渲染）**，不再直接展示后台登录页。
2. 管理后台整体迁移到 **`/admin`** 前缀（`/admin/login`、`/admin/articles`、`/admin/settings/ai` 等）。
3. IndexNow key 增加**固定可发现路径**，提交时的 `keyLocation` 改为固定路径。
4. 支持托管真实的 **`/BingSiteAuth.xml`** 站长验证文件（由设置项提供内容）。
5. 未知路径返回真正 404（不再全部 200 index.html），并兼容旧后台路径 301 重定向。
6. 完善百度 / Bing 失败的中文诊断提示。

## 2. 公开首页 `GET /`（SSR，`internal/api`）

- 响应：`200`，`Content-Type: text/html; charset=utf-8`，`Cache-Control: public, max-age=120`，不设 noindex。
- 不加载 React SPA，不出现登录表单；`<script src="/t.js" defer></script>` 仅在 `site.tracking_enabled=true` 时注入。
- `<head>` 必须包含：
  - charset、viewport
  - `<title>`：`{site_name}`；若 `site_description` 非空：`{site_name} — {site_description 前 60 字}`
  - `meta description`：`site_description`；为空时使用默认文案：
    `面向 GEO 与 SEO 的内容增长平台：以结构化、可验证的内容，让搜索引擎与 AI 更准确地理解你的品牌。`
  - `link rel="canonical"`：`{base}/`（`base = site.url`，为空时由请求 Host 推导）
  - `og:type=website`、`og:title`、`og:description`、`og:url`、`og:site_name`、`twitter:card=summary`
  - `<link rel="alternate" type="text/plain" href="{base}/llms.txt">`
  - JSON-LD（单个 `<script type="application/ld+json">`，输出 `@graph`）：
    - `WebSite`：name、url、description、inLanguage
    - `Organization`：name（brand_name 优先，否则 site_name）、url、description
    - `WebPage`：name、url、description、isPartOf 指向 WebSite
  - 所有站内字段必须经 `html/template` 自动转义；JSON-LD 用 `template.JS` 输出已序列化 JSON。
- 页面结构（简体中文，语义化标签，黑/蓝/白极简风，内联 `<style>`，1440/390 自适应、无横向溢出）：
  1. 顶栏：站点名（链接 `/`）、锚点「能力」「最新文章」、右侧按钮「进入后台」→ `/admin`。
  2. Hero：`<h1>` 站点名（或一句定位标题）、默认/自定义描述一段、两个 CTA：「阅读文章」(`#articles`)、「进入后台」(`/admin`)。
  3. 能力区（4 条，基于真实能力、不夸大、不承诺排名）：
     - GEO 结构化内容：结论前置、FAQ、对比表格，自动生成 Article/FAQPage/BreadcrumbList JSON-LD。
     - 多引擎收录提交：IndexNow、百度、Bing、360 与自定义 Webhook，发布后自动通知抓取。
     - 流量与来源统计：区分 AI 搜索、自然搜索、直接访问、社交与外部引荐。
     - 开放机器可读入口：`/sitemap.xml`、`/robots.txt`、`/llms.txt`、`/blog/:slug`。
  4. 最新文章 `id="articles"`：取 `LatestPublishedArticles(12)`；每篇显示标题（链接 `/blog/{slug}`）、摘要（`excerpt` 为空用 `meta_description`，截断 120 字）、发布日期（`YYYY-MM-DD`，按 `site.timezone`）与阅读时长。无文章时显示「暂无已发布文章」。
  5. 页脚：`/sitemap.xml`、`/robots.txt`、`/llms.txt` 链接 + `© {year} {site_name}` + 「进入后台」。
- 测试（`internal/api`）：`GET /` 返回 200、含 `application/ld+json`、含已发布文章标题、不包含 `polaris.token`/登录表单；无文章时 200 正常。

## 3. 后台迁移 `/admin`

### 3.1 后端（`internal/api/router.go`、`internal/webui`）

- `GET /admin` 与 `GET /admin/*`：返回嵌入的 `index.html`（SPA 入口，no-cache）。`/admin/assets/*` 如不存在回退 `index.html` 亦可。
- 静态资源 `/assets/*` 等嵌入文件仍由 `webui.Handler()` 服务（Vite `base` 保持 `/`，`index.html` 内 `/assets/xxx` 不变）。
- 旧后台路径 **301** 到 `/admin` 前缀（保留 query）：
  `/login`、`/articles`、`/articles/*`、`/keywords`、`/links`、`/analytics`、`/submissions`、`/settings`、`/settings/*`。
  例：`/articles/3` → `/admin/articles/3`；`/login` → `/admin/login`。
- 其余未知路径（含 `/BingSiteAuth.xml` 未配置时、`/indexnow.txt` key 为空时等由各自 handler 处理）：返回真正 **404** `writeNotFoundHTML`，不得回退 `index.html`。
- `GET /` 路由到公开首页 handler；`/blog/*`、`/t.js`、`/go/*`、`/r/*`、`/sitemap.xml`、`/robots.txt`、`/llms.txt` 不变。

### 3.2 前端（`frontend/`）

- `BrowserRouter basename="/admin"`。现有路由路径写法不变（`/login`、`/articles`、`/settings/ai` 等），由 basename 自动加前缀。
- 检查所有站内跳转：必须使用 react-router 的 `Link`/`navigate`/`Navigate`；不得出现写死的 `window.location.href = '/...'`。`window.location.origin` 仅用于拼接公开链接（如 `/blog/:slug`），保持不变。
- 登录页、401 跳转、退出登录、侧边栏 brand 链接等均需落在 `/admin` 下（由 basename 自动处理，逐一验证）。
- 浏览器直接访问 `/admin/anything` 未登录时应跳 `/admin/login`；登录后回到原地址。

## 4. IndexNow 固定路径

- 新增公开路由（在 SPA/404 之前注册）：
  - `GET /indexnow.txt` → 返回当前 `submit.indexnow_key` 原文
  - `GET /indexnow-key.txt` → 同上（别名）
  - 保留 `GET /{key}.txt` 原行为（`/admin`、`/indexnow` 等已有路由不受影响：chi 中静态路由优先）
- 响应头：`Content-Type: text/plain; charset=utf-8`，`Cache-Control: public, max-age=3600`；key 为空时 404 `text/plain`。
- `IndexNowKeyLocation(st)` 改为：`site_url + "/indexnow.txt"`（site_url 为空返回 `""`）。
- IndexNow 引擎提交 payload 的 `keyLocation` 使用同一地址（`{site_url}/indexnow.txt`），`host` 为 site_url 主机名，`key` 为当前 key。
- `GET /api/v1/settings/submissions` 的 `indexnow_key_location` 随之为 `{site_url}/indexnow.txt`。
- 前端「收录提交」页 IndexNow 卡片：展示固定地址 `{site_url}/indexnow.txt`（可复制）与 key；说明「系统同时托管 `/indexnow.txt` 与 `/{key}.txt`，可直接用 IndexNow 官方校验」。
- 测试：`/indexnow.txt`、`/indexnow-key.txt`、`/{key}.txt` 均返回 key 原文；未设置时 404；IndexNow 提交 payload 的 `keyLocation` 以 `/indexnow.txt` 结尾。

## 5. BingSiteAuth.xml

- 站点设置新增字段 `bing_site_auth`（字符串，最长 8192 字节；`GET/PUT /api/v1/settings/site` 均含该字段）。
- `GET /BingSiteAuth.xml`：
  - 已配置非空：`200`，`Content-Type: application/xml; charset=utf-8`，原样输出内容。
  - 未配置：`404` `text/plain`（不返回 index.html）。
- 前端「站点与品牌」页面新增多行输入「Bing 站长验证 XML（BingSiteAuth.xml）」：说明从 Bing Webmaster Tools 获取的验证文件原文粘贴于此，保存后自动托管在 `/BingSiteAuth.xml`；留空即关闭。保存调用 `PUT /settings/site` 传 `bing_site_auth`。
- 测试：未配置 404；PUT 后 GET 返回 XML 原文与正确 Content-Type。

## 6. 引擎失败诊断文案（`internal/submitter`）

- Bing：响应含 `ErrorCode` 14 或 `NotAuthorized`（或 HTTP 401/403）时，消息必须包含：
  `Bing Webmaster API Key 无效或无权限：请在 Bing Webmaster Tools → Settings → API access 重新生成 API key，并确认站点已验证；也可改用免配置的 IndexNow。`
- 百度：HTTP 401 且响应 `message` 为 `site error`（或任意 401）时，消息必须包含：
  `百度 token 与站点不匹配：请确认该 token 属于已验证站点，且「站点与品牌」中的站点 URL 与百度搜索资源平台验证的站点一致。`
- 其余错误沿用原逻辑；所有消息不得包含 token / api key 明文。
- 测试：用 httptest 模拟上述响应断言中文指引存在。

## 7. 文档与版本

- `docs/API.md`：补充 `GET /`（公开首页）、`/admin` 入口、`/indexnow.txt`、`/BingSiteAuth.xml`、`bing_site_auth` 字段。
- `README.md`：后台入口改为 `http://localhost:8080/admin`；说明首页为公开页、IndexNow 固定路径、Bing 验证文件设置。
- `AGENTS.md`：更新路由约定（后台 `/admin`、首页 SSR、404 行为、IndexNow/Bing 文件）。
- `CHANGELOG.md` 增加 `[0.1.5] - 2026-12-27`；`docker-compose.yml` VERSION 改 `v0.1.5`。

## 8. 验收

- 后端：`gofmt -l .` 无输出、`go vet ./...`、`go test ./... -count=1`、`go build ./...` 全通过；新增测试覆盖第 2/3/4/5/6 节。
- 前端：`npm run build` 通过；Playwright 验证 `/` 公开首页（1440/390 无横向溢出）、`/admin` 登录与主要页面、`/admin/articles/1` 直达、`/login` 301 到 `/admin/login`、控制台 0 错误、失败 API 0。
