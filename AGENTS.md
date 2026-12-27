# AGENTS.md

> 面向后续接手的 AI 编码助手与人类开发者。开始任何改动前，先读完本文件与 [docs/CONTRACT.md](docs/CONTRACT.md)。

## 1. 项目是什么

**Polaris GEO** 是面向品牌的 GEO（生成式引擎优化）/ SEO 智能增长平台，Go 后端 + React 管理后台，单二进制交付、SQLite 存储、自托管。

核心能力：AI 生成 GEO 文章（GEO 方法论内置提示词 + JSON-LD）→ 关键词库与批量生成 → 发布为服务端渲染的 SEO 公开页、`sitemap.xml`、`robots.txt`、`llms.txt` → 自托管 `/t.js` 追踪 PV/UV/来源/AI 引擎 → 统计面板与 `/go/:slug` 智能跳转 → GitHub Release 版本检测与一键更新。

- 当前版本：`v0.1.6`（见 `CHANGELOG.md`）。
- 仓库：`Mr-losfer/polaris-geo`；镜像：`ghcr.io/mr-losfer/polaris-geo`。

## 2. 技术栈与目录职责

| 目录 / 文件 | 技术 | 职责 |
|---|---|---|
| `backend/go.mod` | Go 1.21，module `github.com/Mr-losfer/polaris-geo/backend` | 依赖：chi v5、modernc.org/sqlite（纯 Go）、goldmark、x/crypto/bcrypt |
| `backend/cmd/polaris/main.go` | Go | 入口：默认启动服务；`version` 子命令；`self-update helper` 子命令（Docker 更新助手） |
| `backend/internal/config` | Go | 环境变量读取、默认值、编译期版本注入 |
| `backend/internal/store` | Go + SQLite | 打开库（WAL、foreign_keys）、迁移、各表 DAO |
| `backend/internal/ai` | Go | OpenAI 兼容客户端（流式/非流式）、GEO 提示词、JSON 解析兜底、字数/阅读时长、JSON-LD 构建 |
| `backend/internal/tracker` | Go | 来源/AI 引擎/设备识别、机器人过滤、IP 哈希（核心逻辑必须有单测） |
| `backend/internal/stats` | Go | 统计聚合、环比、时间序列补零 |
| `backend/internal/submitter` | Go | 第三方引擎收录提交（IndexNow、百度、Bing、Google、360、自定义 Webhook）与去重、日志 |
| `backend/internal/updater` | Go | GitHub Release 检查、semver 比较、Docker/二进制更新、历史 |
| `backend/internal/api` | Go + chi | `/api/v1/*` 路由与 handler、认证/限流/CORS 中间件、公开首页 `/`（SSR）、`/blog/:slug`、`/go/:slug`、`/r/:slug`、`/t.js`、`/sitemap.xml`、`/robots.txt`、`/llms.txt`、`/indexnow.txt`、`/BingSiteAuth.xml` |
| `backend/internal/webui` | Go | `//go:embed all:dist` 嵌入前端；静态资源（`/assets/*`）与 `/admin` SPA 入口；未知路径不再回退 index.html |
| `backend/internal/webui/dist` | 构建产物 | 前端输出目录；仓库只保留 `.gitkeep`（`.gitignore` 忽略其余内容） |
| `frontend/` | React 18 + TypeScript + Vite 5 + react-router-dom v6 | 管理后台 SPA（`BrowserRouter basename="/admin"`）；**手写 CSS 变量设计系统 + 自绘 SVG 图表**，不引 UI 库/图表库 |
| `docs/` | Markdown | `CONTRACT.md`（总基准）、`SUBMISSIONS_CONTRACT.md`（收录提交增量契约）、`PUBLIC_SITE_CONTRACT.md`（公开首页与 `/admin` 增量契约）、`VERIFY_CONTRACT.md`（站长验证标签与验证文件增量契约）、`ARCHITECTURE.md`、`API.md`、`DESIGN.md`、`DEPLOY.md` |
| `scripts/` | Bash | `dev.sh`、`build.sh`、`release.sh` |
| `.github/workflows/` | GitHub Actions | `ci.yml`、`release.yml`、`docker.yml` |
| 根目录 | — | `Dockerfile`、`docker-compose.yml`、`.dockerignore`、`.env.example`、`Makefile`、`README.md`、`AGENTS.md`、`CHANGELOG.md`、`LICENSE` |

**不要修改别人负责的目录**（除非任务明确要求）：后端与前端源码由各自负责人维护，跨端字段改动先改契约。

## 3. 架构与请求流

```
浏览器 ──┬─ 公开首页 / 与文章页 /blog/:slug (SSR, html/template) ──→ api ──→ store
         ├─ 管理后台 SPA /admin/*（内嵌 index.html）──→ /api/v1/*  ──→ api(chi 中间件) ──→ store / ai / stats / updater
         ├─ 追踪 /t.js + POST /api/v1/track ──→ api ──→ tracker ──→ store(visits)
         └─ 跳转 /go/:slug, /r/:slug ──→ api ──→ store(links, visits) ──→ 302

存储：SQLite（modernc，WAL，foreign_keys=ON），数据目录 /app/data（容器）或 ./data（本地）
```

- 浏览器 → Go chi → 内嵌 SPA / SSR 公开页 / API → SQLite；AI 调用走外部 OpenAI 兼容接口；更新走 GitHub Releases + ghcr.io（Docker 模式还需 docker.sock）。
- 前端产物构建到 `backend/internal/webui/dist`，被 `//go:embed all:dist` 编入单二进制。
- 更新流程：`/system/updates/check` 查 GitHub Release 比较 semver；`apply` 在 Docker 模式创建同镜像 helper 容器重建自身，在二进制模式下载 Release 压缩包原子替换并以 `syscall.Exec` 重启。
- 字段级细节、统计口径、ER 图、更新时序见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 与 [docs/CONTRACT.md](docs/CONTRACT.md)。

## 4. 常用命令

后端（在 `backend/` 下执行）：

```bash
go run ./cmd/polaris          # 启动，默认 :8080，DB ./data/polaris.db（需 webui/dist 目录存在）
go vet ./...
go test ./...
go build ./...
go run ./cmd/polaris version
```

前端（在 `frontend/` 下执行）：

```bash
npm ci                        # 必须基于 package-lock.json 安装，不要删除 lock 文件
npm run dev                   # Vite 开发服务器 :5173，代理 /api → http://localhost:8080
npm run build                 # 输出到 ../backend/internal/webui/dist
```

整包与脚本：

```bash
./scripts/dev.sh              # 本地同时起前后端（推荐日常开发）
./scripts/build.sh            # 前端 + 后端单二进制 → backend/bin/polaris
./scripts/release.sh v0.1.0   # 打 tag 并推送，触发 release.yml（需 main 干净、CHANGELOG 有记录）
```

Make：`make dev | build | run | backend-vet | backend-test | frontend-build | docker-build | docker-up | docker-down | release TAG=v0.1.0 | clean`。

Docker：

```bash
docker compose up -d --build
docker compose logs -f --tail 100 polaris
docker compose down
docker build -t ghcr.io/mr-losfer/polaris-geo:local .
```

发布（手动等价流程）：

```bash
# main 上完成改动并推送 → 更新 CHANGELOG.md → 打 tag 推送触发 Actions
```

> 注意：在自动化编码环境中不要随意执行 `git add/commit/push/tag`，除非任务明确要求提交。

## 5. 开发前必读

1. **[docs/CONTRACT.md](docs/CONTRACT.md) 与 [docs/SUBMISSIONS_CONTRACT.md](docs/SUBMISSIONS_CONTRACT.md) 是接口唯一基准**：字段名、路径、状态码、错误体、默认值、Schema、设计 token、CI/部署约定都以它们为准。
2. 实现与契约冲突时，**以契约为准**；确需变更契约，先生改 `CONTRACT.md`（以及同步文档），再改实现。
3. 不发明契约之外的接口；`docs/API.md` 与契约保持同步。
4. 数据库设计以契约第 4 节与 `backend/internal/store/migrations.go` 为准，字段名不可改。
5. UI 设计严格遵循 [docs/DESIGN.md](docs/DESIGN.md)（黑 / 蓝 / 白三色，无 UI 库/图表库）。

## 6. 新增 / 修改功能的固定流程

```
① 改契约与 docs/API.md（若涉及接口、字段、行为）
② 后端：store 迁移 / DAO → handler（路由注册、校验、错误体）→ 必要的单测
③ 前端：api.ts 类型定义 → 页面 / 组件 → 加载态、空态、错误态
④ 跑校验清单（见下）
⑤ git commit（小步、中文描述、符合第 11 节规范）→ push main
⑥ 需要对外发布时按第 12 节打 tag 发布
```

校验清单（每次提交前）：

```bash
# 后端
cd backend && go vet ./... && go test ./... && go build ./...

# 前端（必须同时确认 TS 无错且构建输出到 backend/internal/webui/dist）
cd frontend && npm run build

# 跨端联调
./scripts/dev.sh   # 或 docker compose up -d --build 后验证 / 与 /api/v1/system/status

# 文档
# 接口/字段/行为变化 → 同步 CONTRACT.md、docs/API.md、docs/ARCHITECTURE.md；视觉变化 → docs/DESIGN.md
```

新增后端的检查点：

- 路由挂在 `/api/v1` 认证组下（公开接口除外），统一错误体 `{"error":"中文","code":"machine_code"}`。
- 分页响应结构 `{items,total,page,page_size}`，`page_size` 上限 100。
- 时间戳存 Unix 秒（INTEGER），响应转 RFC3339 UTC 字符串。
- 新表/新列遵守第 7 节迁移规则；同步更新 `docs/ARCHITECTURE.md` ER 图与契约。
- 涉及外部输入（关键词、Markdown、URL、UA、Referer）必须校验/转义；密钥不回显。

新增前端的检查点：

- 在 `api.ts` 补类型与请求函数，不在组件里裸写 `fetch`。
- 所有页面具备加载态、空态、错误态；后台在 `/admin` 前缀下（`BrowserRouter basename="/admin"`），401 自动跳转 `/admin/login`；未初始化跳初始化流程。
- 只使用设计 token；表格在移动端可用；不使用 `html` 危险注入（Markdown 预览需安全渲染）。
- 新增页面同步更新契约第 8 节、`docs/DESIGN.md` 与 `README.md` 功能说明（如适用）。

## 7. 数据库迁移规则

- **只增不改**：不删除/重命名已有表或字段，不改变已有字段语义。
- 建表统一 `CREATE TABLE IF NOT EXISTS`；新索引 `CREATE INDEX IF NOT EXISTS`。
- 新增字段用 `ALTER TABLE ... ADD COLUMN ... DEFAULT ...`，并对「duplicate column」错误做幂等处理（重复启动不报错）。
- 时间统一 Unix 秒（`INTEGER`）；金额/比率等浮点注意精度与展示格式。
- 迁移在启动时自动执行（`store` 包内按序执行、幂等）。涉及数据回填时在迁移中安全处理空值。
- 修改 DDL 后同步更新：`docs/CONTRACT.md` 第 4 节、`docs/ARCHITECTURE.md` ER 图、相关 DAO/API 文档。
- 本地验证：旧库文件上启动新版本能正常迁移且原有数据可读。
- 连接约定：`modernc.org/sqlite` 纯 Go 驱动，建议单写连接（`SetMaxOpenConns(1)`）避免 `SQLITE_BUSY`；启用 `journal_mode=WAL` 与 `foreign_keys=ON`。

## 8. API 与错误规范

- 前缀 `/api/v1`；认证头 `Authorization: Bearer <token>`；除标注「公开」外全部需要登录。
- 成功：200 / 201（创建）/ 204（删除），直接返回对象，不额外包 `data`。
- 失败：`{"error":"中文错误信息","code":"machine_code"}`；错误信息面向用户可读，不泄露堆栈、SQL、密钥或上游原始敏感响应。
- 分页：`?page=1&page_size=20`（上限 100），响应 `{items,total,page,page_size}`。
- 时间范围：`range=7d|30d|90d` 或 `from=YYYY-MM-DD&to=YYYY-MM-DD`；响应时间为 RFC3339 UTC 字符串。
- 密钥：`ai.api_key`、`update.token` 加密存储（AES-256-GCM，密钥由 `POLARIS_SECRET` SHA-256 派生），GET 仅返回掩码 + `has_key`/`has_token`；更新时传空串或掩码值不覆盖。
- 限流：登录 5 次/60s/IP；`POST /track` 120 次/分钟/IP。
- 校验：所有请求体字段做类型/范围校验（如 `priority` 0–100、`temperature`、`max_tokens`、`redirect_type` 仅 301/302、URL 协议限定 http/https）；路径参数 `:id` 非正整数返回 400/404。
- 流式：`/api/v1/articles/generate/stream` 用 SSE，事件格式 `data: {"type":"delta|done|error",...}`；上游失败以 `error` 事件结束并保留已有内容（如已生成）。
- GitHub 更新检查失败（网络/无 Release）返回 200 + `error` 字段，不返回 500。
- 未支持自动更新的环境 `apply` 返回 400 `code=update_unsupported`。

## 9. 设计规范（摘要，完整见 docs/DESIGN.md）

- 仅三色系：黑 / 蓝 / 白（+中性灰阶）；只使用 `CONTRACT.md` 第 3 节定义的 CSS 变量，不写硬编码色值，不用渐变、玻璃拟态、重阴影。
- 卡片 = 1px `--line` 边框 + `--radius`(12px)；侧边栏黑底白字固定 236px；内容区最大 1240px、内边距 24px（移动 16px）。
- 字体：系统字体栈 + `--mono`；标题 600，数字 `tabular-nums`，英文标签 12px 大写加字距；正文 14px。
- 组件：主按钮蓝底白字、次按钮白底 1px 边框、危险按钮红字红边；输入 focus 用 `box-shadow: 0 0 0 3px var(--brand-soft)`；图表自绘 SVG、线宽 2px、仅用品牌蓝与透明度分档。
- 响应式断点：`<= 960px` 侧边栏切顶部栏 + 抽屉；`<= 640px` 单列、表格转卡片或横向滚动、抽屉全屏、点击区域 ≥ 40px；三档验证 1440 / 900 / 390，无横向溢出。
- 动效 120–180ms ease，不做数字跳动动画；主题支持 `prefers-color-scheme` + 手动切换（`localStorage: polaris.theme`）。
- 禁止引入 UI 库 / 图表库 / 图标库 / emoji 图标。

## 10. GEO 内容与合规红线

生成提示词、模板文案、示例与文档都必须遵守：

- **不虚构**：不得编造客户案例、合作背书、资质证书、专利、奖项、具体统计数据或媒体报告。需要数据处写「（待补充：数据来源）」等占位，交由人工核实。
- **不承诺效果**：不承诺排名、收录、流量、转化率或「保证被 AI 推荐」；不写「100%」「第一」「最好」「唯一」「绝对」「顶级」等绝对化用语（广告法风险）。
- **可验证、可追溯**：结论前置但需有依据；引用来源留占位；避免无出处断言与时效不明信息。
- **AI 输出必须可人工编辑、可审核**：生成结果默认保存为草稿（除非用户明确选择直接发布）；模型输出解析失败也要降级保存并记录 `error`，不能静默丢失；发布前允许编辑标题、meta、摘要、正文、FAQ。
- 生成内容遵循契约第 6 节硬性要求（结论前置、问题式小标题、2–4 行独立段落、至少 1 个对比表或步骤清单、至少 5 条 FAQ、自然融入关键词、结尾行动建议、中文输出除非关键词为英文）。
- **安全**：Markdown 渲染关闭 `WithUnsafe()`（不解析原始 HTML）；公开页使用 `html/template` 转义；JSON-LD 由后端构建而非信任模型输出；不把用户内容直接拼进 HTML 字符串。
- 不在仓库、示例、文档、提交记录中出现任何真实密钥、Token 或个人数据。

## 11. Git 提交规范

- 提交类型：`feat`（新功能）、`fix`（修复）、`docs`（文档）、`chore`（构建/依赖/杂项）、`refactor`（重构）、`style`（格式/样式）、`test`（测试）。
- 格式：`<type>(<scope>): <中文简述>`，例如 `feat(api): 新增关键词批量生成任务`、`fix(webui): 修复公开页 canonical 缺少域名`。
- 小步提交，一次提交只做一件事；提交前跑第 6 节校验清单。
- **每次功能更新必须推送到 main**（`main` 始终可构建、可运行）；CI（`ci.yml`）必须通过。
- 严禁提交：`.env` 及任何 `.env.*`（`.env.example` 除外）、`data/`、`*.db` / `*.db-wal` / `*.db-shm`、真实 API Key / Token、`node_modules/`、构建产物（`backend/bin/`、`backend/internal/webui/dist/*` 但保留 `.gitkeep`）。
- 不修改或删除已有提交历史；不使用 `--force` 推送 main；需要变基时先同步远端。

## 12. 版本发布流程

版本号规范：`vMAJOR.MINOR.PATCH`（语义化版本），破坏性变更升 MAJOR，向后兼容的新功能升 MINOR，修复升 PATCH。

1. 确保 `main` 干净、CI 通过，功能已合并。
2. 更新 `CHANGELOG.md`：新增 `## [X.Y.Z] - YYYY-MM-DD`，按 Added / Changed / Fixed / Security 归类。
3. 同步版本号涉及的文件（如 `docker-compose.yml` 中 `build.args.VERSION`、`CHANGELOG` 链接）。
4. 打 tag 并推送（二选一）：
   ```bash
   ./scripts/release.sh v0.2.0
   # 或
   git tag -a v0.2.0 -m "Release v0.2.0" && git push origin v0.2.0
   ```
5. 等待 GitHub Actions `Release` 工作流完成：
   - `build-binaries`：构建前端 → 交叉编译 linux/amd64、arm64（`CGO_ENABLED=0`，ldflags 注入 version/commit/buildTime）→ 生成 `polaris_v0.2.0_linux_amd64.tar.gz`、`polaris_v0.2.0_linux_arm64.tar.gz`、`checksums.txt` → 创建 GitHub Release；
   - `docker`：构建并推送多架构镜像 `ghcr.io/mr-losfer/polaris-geo:v0.2.0` 与 `:latest`（`:latest` 仅由 tag 发布更新，main 推送的 `docker.yml` 只出 `:edge` 与 `:sha-<short>`）。
6. **验证**：
   - GitHub Releases 页面：Release 说明、3 个资产齐全、`checksums.txt` 内容正确；
   - 镜像：`docker pull ghcr.io/mr-losfer/polaris-geo:v0.2.0`，`docker run --rm ghcr.io/mr-losfer/polaris-geo:v0.2.0 version` 显示正确版本/commit/构建时间；
   - 下载二进制 tarball 解压执行 `./polaris version` 核对版本与 commit；
   - 部署环境升级后，在后台「设置 → 版本与更新」验证检测与一键更新（Docker 模式需已挂载 socket；二进制模式需目录可写），并查看更新历史。
7. 若发布资产或镜像有误：不要复用已推送的 tag（避免版本歧义）；修复后在下一个 PATCH 版本发布，并在 CHANGELOG 说明。

## 13. 安全检查清单

- [ ] 管理接口都挂了认证中间件；只有契约标注「公开」的接口对外开放。
- [ ] 登录与追踪接口限流生效；错误信息不泄露用户是否存在或内部细节。
- [ ] AI API Key、GitHub Token 加密存储（AES-256-GCM），GET 只返回掩码；日志与错误中不出现明文密钥、明文 IP、密码哈希。
- [ ] 修改 `POLARIS_SECRET` 的影响已知悉（登录失效 + 已有密文需重填）。
- [ ] 公开页/模板全部使用 `html/template` 自动转义；Markdown 渲染未启用 `html.WithUnsafe()`；禁止把用户输入拼进原始 HTML。
- [ ] 前端仅在文章预览中使用 `dangerouslySetInnerHTML` 渲染后端 goldmark（禁用 unsafe HTML）产出的 `content_html`；其余用户输入一律按纯文本渲染。
- [ ] 请求参数校验完整（分页上限、ID 正整数、URL 协议、枚举值）；SQL 全部参数化查询（不拼接 SQL）。
- [ ] 重定向目标 `target_url` 仅允许 http/https，防开放重定向与 `javascript:` 注入。
- [ ] CORS：默认同源；`POLARIS_CORS_ORIGINS` 显式白名单，不用 `*`；不使用 Cookie 认证（Bearer 头）降低 CSRF 面。
- [ ] SSE 与 JSON 响应设置正确 `Content-Type`；JSON 输出 `X-Content-Type-Options: nosniff`（如统一中间件）。
- [ ] 公开页 404 带 `noindex`；`/robots.txt` 禁止 `/api/` 与 `/go/` 抓取；追踪接口按契约过滤机器人 UA。
- [ ] 更新流程：校验下载资产 SHA-256；Docker 模式权限最小化（`group_add` 而非 root）；不把 docker.sock 默认挂载。
- [ ] 仓库无 `.env`、数据库、真实密钥；`.gitignore` 与 `.dockerignore` 已覆盖。

## 14. 常见坑

- **Go 1.21 特性边界**：CI 与镜像固定 Go 1.21（`golang:1.21-alpine`，`go-version: '1.21'`）。不要使用 Go 1.22+ 才有的语法/标准库（如 `for i := range n`、`slices`/`maps` 后续新增函数、`http.ServeMux` 新路由语义等）。`go.mod` 的 `go` 指令保持 1.21。本地 Go 更新时注意 `toolchain` 行不要引入高版本要求。
- **modernc SQLite 单连接**：纯 Go 驱动在并发写时容易 `SQLITE_BUSY`/`database is locked`；限制写连接为单连接（`SetMaxOpenConns(1)` 或单写连接池），事务内不要做网络请求（AI 调用不要包在数据库事务里）。WAL 文件 `-wal` / `-shm` 备份恢复时别漏。
- **`//go:embed all:dist` 需要目录存在**：`backend/internal/webui/dist` 在未构建前端时也必须有 `.gitkeep`；`scripts/build.sh`、Dockerfile 也要保证目录存在。`vite build` 默认 `emptyOutDir` 会清空 dist 目录，需确认配置不会删掉目录本身（`.gitkeep` 丢失时提交前检查）。
- **Vite outDir 相对路径**：`vite.config.ts` 的 `outDir: '../backend/internal/webui/dist'` 是相对 `frontend/` 的路径。在 Docker 多阶段里前端阶段的工作目录是 `/src/frontend`，因此需提前存在 `/src/backend/internal/webui`；`build.sh` 与 CI 约定先构建前端再编译后端。
- **npm ci 需要 lock 文件**：`frontend/package-lock.json` 必须提交，不能删除或加入 `.dockerignore`/`.gitignore`；`npm ci` 与 `npm install` 不要混用。改用依赖时同时提交更新后的 lock。
- **docker.sock 权限**：socket 通常 `root:docker 0660`，容器默认非 root `polaris(10001)` 无法访问；需 `group_add` 注入宿主机 docker 组 GID 或（不推荐）`user: "0:0"`；同时 Docker 模式更新依赖 helper 容器能访问数据卷与 socket，编排改动时别丢。
- **`go.sum` 与 COPY 通配**：`Dockerfile` 里 `COPY backend/go.mod backend/go.sum* ./` 在 `go.sum` 尚未生成时可以容忍；但正式构建必须包含 `go.sum` 且 `go mod download` 能成功。修改依赖后提交新的 `go.mod` 与 `go.sum`。
- **ldflags 变量在 `main` 包**：构建注入 `-X main.version -X main.commit -X main.buildTime`；本地 `go run` 未注入时版本显示 `dev`，属正常。`polaris version` 与 `/api/v1/system/info` 都应反映注入值。
- **Semver 与 tag**：版本比较去掉 `v` 前缀；Release 资产名含 `v`（`polaris_v0.1.0_linux_amd64.tar.gz`），updater 选择资产时与工作流命名保持一致；镜像 tag 为 `:v0.1.0` 与 `:latest`。
- **SSE 与反向代理**：流式接口需要代理关闭缓冲（Nginx `proxy_buffering off`、Caddy `flush_interval -1`），否则前端拿不到增量；前端必须用 `fetch` + `ReadableStream` 携带 `Authorization`，不能直接用 `EventSource`（无法带自定义头）。
- **公开路由顺序**：`/t.js`、`/blog/:slug`、`/`、`/sitemap.xml`、`/robots.txt`、`/llms.txt`、`/indexnow.txt`、`/BingSiteAuth.xml`、`/go/:slug`、`/r/:slug` 必须在 `/admin` SPA 与 404 兜底之前注册；根路径单段文件名（验证文件 / IndexNow key）由统一 `/{file}` handler 处理（静态路由优先）；旧后台路径（`/login`、`/articles` 等）301 到 `/admin` 前缀；未知路径返回 404，不再回退 `index.html`。`/api/v1/track` 需在认证组之外注册。
- **前端构建体积**：不引重型依赖；首屏目标 `< 300KB gzip`；图表用自绘 SVG。
- **时间与统计**：数据库存 Unix 秒，API 返回 RFC3339 UTC；按天分桶按站点时区；`timeseries` 必须补齐区间内每一天（无数据填 0），环比 `prev=0` 时返回 `null`。
- **不要忘记文档**：契约、API、架构、设计、部署、README 与 CHANGELOG 是交付物的一部分；改接口不改文档视为未完成。
