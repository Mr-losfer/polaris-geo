# Changelog

本项目的所有重要变更都记录在此文件。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [0.1.7] - 2026-12-27

### Fixed

- **百度普通收录 API 推送失败**：
  - 默认端点改为官方 HTTP 地址 `http://data.zz.baidu.com/urls`（`data.zz.baidu.com` 的 HTTPS 证书只覆盖 `*.baidu.com` 一级子域，Go 严格校验必然报 `x509: certificate is valid for ...`）；已保存的 `https://data.zz.baidu.com/urls` 会自动降级为 HTTP。
  - 查询串改为手工拼接：百度不解析 URL 编码后的 `site` 参数，之前的 `site=https%3A%2F%2F...` 会被拒绝为 `400 site init fail`；现在 `site`、`token` 原样传递，并对站点 URL 与 token 做安全字符校验。
  - 证书类错误追加可操作的中文提示。

## [0.1.6] - 2026-12-27

### Added

- **HTML 标签验证**：站点设置新增 `verify_meta`，粘贴 `<meta name="...-site-verification" content="...">` 后自动解析、校验并注入公开首页与文章页 `<head>`（Google / Bing / 百度 / 360 / 搜狗 / 神马 / 头条 / Yandex 等）；`GET /settings/site` 返回解析后的 `verify_metas`。
- **验证文件上传托管**：新增 `verify_files` 表与 `/api/v1/site/verify-files`（列表 / 上传覆盖 / 删除）；上传 `BingSiteAuth.xml`、`google<code>.html`、`baidu_verify_*.html`、`sogou_verify_*.html`、`so_verify_*.txt`、`360_verify_*.html` 等后自动在根路径 `/<filename>` 原样提供（扩展名白名单 html/htm/xml/txt、单文件 ≤64KB、名称白名单）。
- 后台「站点与品牌 → 搜索引擎验证」增加标签输入、文件上传/手动添加与已上传文件管理（复制地址、删除）。

### Changed

- `/BingSiteAuth.xml` 支持回退到上传的 `BingSiteAuth.xml` 文件（`site.bing_site_auth` 手动内容优先）。
- 根路径单段文件访问统一由 `/{file}` 处理：验证文件 > IndexNow key > 404。

## [0.1.5] - 2026-12-27

### Added

- **公开首页**：`GET /` 改为服务端渲染的 SEO/GEO 首页（品牌介绍、四项能力、最新已发布文章、WebSite / Organization / WebPage JSON-LD、canonical / OG / Twitter Card、可选 `/t.js` 统计），不再直接展示后台登录页。
- **管理后台迁移 `/admin`**：后台所有路由位于 `/admin/*`（`/admin/login`、`/admin/articles`、`/admin/settings/ai` 等）；旧路径 `/login`、`/articles`、`/keywords`、`/links`、`/analytics`、`/submissions`、`/settings` 301 重定向到 `/admin` 前缀。
- **IndexNow 固定可发现路径**：新增 `/indexnow.txt` 与 `/indexnow-key.txt`（同时保留 `/{key}.txt`），提交时 `keyLocation` 指向 `{site_url}/indexnow.txt`。
- **BingSiteAuth.xml 托管**：站点设置新增 `bing_site_auth`，配置后自动在 `/BingSiteAuth.xml` 输出；未配置返回 404。
- 未知路径统一返回真正的 404（不再被 SPA 回退吞掉，避免站长验证文件误判 200）。

### Fixed

- 百度 `401 site error`、Bing `NotAuthorized` 等失败现在会返回可操作的中文诊断提示（不含密钥明文）。

## [0.1.4] - 2026-12-26

### Fixed

- **根治 AI 生成连接中断**：新增异步生成接口 `POST /api/v1/articles/generate/async`，立即返回 `job_id`，由后端独立 goroutine 调用第三方 OpenAI 兼容上游并完成落库；前端「AI 生成」改用后台任务 + 轮询（2 秒间隔，显示进度与状态），彻底不依赖 SSE/长连接，避免浏览器预览通道或反向代理超时导致的「服务暂时不可用」「生成连接中断」。
- `GET /api/v1/jobs/:id` 增加 `result` 字段，返回 `article_id`、`article_title`、`article_slug`、`article_status`、`word_count`。
- 流式接口在收到 5xx 或不兼容响应时也回退普通模式；保留 `: connected` / `: keepalive` 心跳。

## [0.1.3] - 2026-12-26

### Fixed

- **AI 流式生成容错**：当 SSE 流在建立阶段或读取阶段被浏览器预览通道 / 反向代理提前断开且尚未收到任何增量时，自动回退到非流式接口 `/api/v1/articles/generate` 完成生成，并提示用户已切换模式；避免「生成连接中断」导致整次生成失败。
- 流式保活心跳（`: connected` / 每 15 秒 `: keepalive`）与前端错误提示文案完善。

## [0.1.2] - 2026-12-26

### Added

- **收录提交引擎**：对接 IndexNow（免配置自动生成并托管 key 文件，覆盖 Bing / Yandex / Naver 等）、百度自动推送 JS（免配置页面端）、百度普通收录 API、Bing URL Submission API、Google Indexing API（Service Account OAuth2）、360 搜索主动推送、自定义 Webhook（适配搜狗/神马/自建服务）。
- **自动提交与去重**：文章发布/更新自动通知引擎；定时补提交；按 URL + 引擎 + 文章更新时间去重，避免重复消耗配额；支持手动批量提交与单引擎连通测试。
- **提交统计**：新增 `submission_logs` 表、`/api/v1/submissions/*` 接口、后台「收录提交」页面与统计面板的提交收录统计区块（KPI、按引擎分布、按天趋势、提交明细）。
- 详见 [docs/SUBMISSIONS_CONTRACT.md](docs/SUBMISSIONS_CONTRACT.md)。提交仅通知引擎抓取，不保证收录效果。

## [0.1.1] - 2026-12-24

### Fixed

- **推理型模型兼容**：修复部分 OpenAI 兼容服务（如 Hy4.1-flash 等先输出 `reasoning_content` 再输出 `content` 的推理模型）在默认 `max_tokens=4096` 下思考过程耗尽额度、导致「AI 服务返回内容为空」的问题。
  - 默认 `ai.max_tokens` 提升至 `16384`，老数据库启动时一次性自动迁移（不覆盖用户自定义值）。
  - 流式解析正确跳过 `: heartbeat` 注释与 `reasoning_content` 增量，仅向前端预览与落库输出正式内容。
  - 检测 `finish_reason=length` 且正文为空时，返回明确提示引导调高 `max_tokens`。
  - 补充单元测试覆盖心跳、推理增量与截断诊断；同步更新前端提示与文档。

## [0.1.0] - 2026-12-24

首个版本。单二进制交付（Go 后端内嵌 React 前端），SQLite 存储，支持 Docker Compose 与二进制两种部署方式。

### Added

- **认证与系统**
  - 首次启动初始化管理员、登录、修改密码，JWT（HMAC-SHA256，7 天有效），登录失败按 IP 限流。
  - 环境变量注入管理员（`POLARIS_ADMIN_USER` / `POLARIS_ADMIN_PASSWORD`）可选自动建号。
  - 系统状态接口 `/api/v1/system/status`（公开）与运行信息 `/api/v1/system/info`。
- **AI 内容引擎**
  - 兼容任意 OpenAI 协议的第三方模型（OpenAI、DeepSeek、Kimi、通义、Ollama 等），支持配置 Base URL / API Key / 模型 / 温度 / 最大 Token / 系统提示词，支持测试连通与拉取模型列表。
  - 基于关键词生成 GEO 文章：结论前置、问题式小标题、对比表格或步骤清单、FAQ、JSON-LD（Article + FAQPage + BreadcrumbList）。
  - 同步生成与流式（SSE）生成两种方式；解析失败降级为草稿并保留错误说明，可人工编辑。
  - 文章 Markdown 编辑、发布 / 下线、自动生成唯一 slug、字数与阅读时长估算。
- **关键词管理**
  - 关键词库增删改查、搜索筛选、意图分类、优先级、目标 URL、批量导入、按活跃状态批量生成异步任务与进度轮询。
- **智能路由 / 重定向**
  - `/go/:slug`、`/r/:slug` 短链跳转，支持 301/302、UTM 追加、过期时间、启停与点击统计。
- **追踪与统计**
  - 公开追踪脚本 `/t.js`：自动记录 pageview，暴露 `window.Polaris.track` 记录点击；`sendBeacon` + `fetch` 兜底。
  - 公开上报接口 `POST /api/v1/track`（限流）、像素接口 `/api/v1/track/px.gif`，机器人 UA 过滤。
  - 后端识别来源（AI 搜索 / 自然搜索 / 直接访问 / 社交媒体 / 外部引荐）与 20+ AI 引擎 / 搜索引擎、设备类型。
  - 统计面板：KPI（PV/UV/点击/AI 占比等）与环比、按天趋势、来源与引擎分布、Top 文章/链接/关键词、访问明细（分页与筛选）、流量分析页。
- **SEO 公开层（服务端渲染）**
  - `/blog/:slug` 已发布文章公开页：完整 meta / OG / Twitter / canonical / JSON-LD、FAQ 折叠、相关文章、CTA。
  - `/sitemap.xml`、`/robots.txt`、`/llms.txt`。
- **版本检测与一键更新**
  - 对接 GitHub Releases 检测新版本、展示更新日志与资产列表。
  - Docker 模式：通过挂载的 `docker.sock` 启动 helper 容器重建自身；二进制模式：下载 Release 压缩包、校验并原子替换后重启。
  - 更新历史记录与更新任务进度，不支持的运行环境给出明确提示与手动命令。
- **密钥安全**
  - AI API Key 与 GitHub Token 使用 AES-256-GCM 加密存储（主密钥由 `POLARIS_SECRET` 派生），GET 接口仅返回掩码。
- **前端**
  - React 18 + TypeScript + Vite 5，自研黑 / 蓝 / 白三色设计系统与自绘 SVG 图表，无第三方 UI / 图表库。
  - 统计面板、文章管理、文章编辑、关键词库、跳转管理、流量分析、AI 配置、站点设置、版本更新、账号安全，共 10 个页面。
  - 亮 / 暗主题切换（跟随系统 + 手动），响应式适配桌面 / 平板 / 手机。
- **部署与交付**
  - 多阶段 Dockerfile（Node 22 → Go 1.21 → Alpine 3.20），非 root 用户运行，内置 HEALTHCHECK。
  - `docker-compose.yml`（含一键更新所需的 `docker.sock` 注释说明）、`.env.example`。
  - GitHub Actions：`ci.yml`（main 与 PR 检查）、`release.yml`（tag 触发二进制 + 多架构镜像 + GitHub Release）、`docker.yml`（main 推送 `:edge` 镜像）。
  - 文档：`README.md`、`AGENTS.md`、`docs/ARCHITECTURE.md`、`docs/API.md`、`docs/DESIGN.md`、`docs/DEPLOY.md`。

[0.1.0]: https://github.com/Mr-losfer/polaris-geo/releases/tag/v0.1.0
