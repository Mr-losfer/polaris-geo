# 部署与运维（DEPLOY）

本文覆盖 Polaris GEO 的四种部署方式（Docker Compose、Docker 单容器、纯二进制、源码构建）、反向代理与 HTTPS、数据备份恢复、升级回滚、一键更新权限配置、监控日志与常见问题。

## 1. 部署方式

| 方式 | 适用场景 | 一键更新 |
|---|---|---|
| Docker Compose（推荐） | 绝大多数自托管场景，多架构镜像开箱即用 | 可选（需挂载 docker.sock） |
| Docker 单容器 | 只需一条 `docker run`、无 compose 文件的轻量部署 | 可选（需挂载 docker.sock） |
| 纯二进制 + systemd | 不便使用 Docker 的服务器、自行管理进程 | 支持（二进制可写时） |
| 从源码构建 | 二次开发或内网无法拉取镜像 | 支持（二进制可写时） |

### 1.1 Docker Compose 一键部署（推荐）

前提：Docker 24+ 与 Docker Compose v2。

**最短一键命令**（已克隆仓库或已备好 `docker-compose.yml` / `.env` 时）：

```bash
docker compose pull && docker compose up -d
```

首次部署完整步骤：

```bash
# 1) 获取部署文件（二选一）
#    a. 克隆仓库
git clone https://github.com/Mr-losfer/polaris-geo.git && cd polaris-geo
#    b. 或仅下载 docker-compose.yml 与 .env.example 到部署目录

# 2) 配置环境变量（务必修改 POLARIS_SECRET）
cp .env.example .env
openssl rand -base64 32        # 将输出填入 .env 的 POLARIS_SECRET
$EDITOR .env

# 3) 启动（首次使用本地构建；生产可直接拉取官方镜像）
docker compose pull && docker compose up -d
#    或本地构建：docker compose up -d --build

# 4) 检查状态
docker compose ps
docker inspect --format '{{.State.Health.Status}}' polaris-geo
curl -s http://localhost:8080/api/v1/system/status
```

- 访问 `http://<服务器 IP>:8080/admin` 完成首次初始化；`http://<服务器 IP>:8080/` 为公开的 SEO/GEO 首页。
- 数据持久化在命名卷 `polaris-geo-data`（容器内 `/app/data`）。
- 修改 `.env` 中的 `POLARIS_PORT` 可改宿主机端口；若前面有反向代理，建议端口只绑定内网，如 `127.0.0.1:8080:8080`。
- 中国境内服务器若拉取 `ghcr.io` 困难，可使用镜像加速或改为本地 `docker compose up -d --build`（构建时可通过 `--build-arg GOPROXY=https://goproxy.cn,direct` 加速 Go 模块下载）。

### 1.2 Docker 单容器一键部署

不需要 `docker-compose.yml` 或源码，单条命令即可启动；数据持久化在命名卷 `polaris-geo-data`，容器异常退出自动重启。

**最简一键命令**（未设置 `POLARIS_SECRET` 时后端首次启动自动生成随机密钥并持久化到数据库，重启后仍有效）：

```bash
docker run -d --name polaris-geo --restart unless-stopped \
  -p 8080:8080 -v polaris-geo-data:/app/data \
  ghcr.io/mr-losfer/polaris-geo:latest
```

**生产推荐**（显式指定管理员与固定密钥；**重建容器时必须复用同一个 `POLARIS_SECRET`**，否则已加密的 AI API Key / GitHub Token 与登录态将失效）：

```bash
docker run -d --name polaris-geo --restart unless-stopped \
  -p 8080:8080 -v polaris-geo-data:/app/data \
  -e POLARIS_SECRET="$(openssl rand -base64 32)" \
  -e POLARIS_ADMIN_USER=admin \
  -e POLARIS_ADMIN_PASSWORD='改成强密码' \
  -e TZ=Asia/Shanghai \
  ghcr.io/mr-losfer/polaris-geo:v0.1.0
```

常用运维命令：

```bash
docker ps --filter name=polaris-geo
docker logs -f --tail 100 polaris-geo
docker inspect --format '{{.State.Health.Status}}' polaris-geo
curl -s http://localhost:8080/api/v1/system/status
docker stop polaris-geo && docker start polaris-geo
```

- 更换宿主机端口：把 `-p 8080:8080` 改为 `-p 9000:8080`；配合反向代理时可绑定内网，如 `-p 127.0.0.1:8080:8080`。
- 升级镜像：见第 4.2 节；升级时先 `docker rm -f polaris-geo`，再用**完全相同的卷与环境变量**重新 `docker run`。
- 若需开启后台一键更新，追加 `-v /var/run/docker.sock:/var/run/docker.sock --group-add "$(stat -c '%g' /var/run/docker.sock)"`，风险与说明见第 5 节。

### 1.3 纯二进制 + systemd

1. 从 GitHub Releases 下载对应架构的压缩包并校验：

```bash
VERSION=v0.1.0
ARCH=amd64   # 或 arm64
curl -LO "https://github.com/Mr-losfer/polaris-geo/releases/download/${VERSION}/polaris_${VERSION}_linux_${ARCH}.tar.gz"
curl -LO "https://github.com/Mr-losfer/polaris-geo/releases/download/${VERSION}/checksums.txt"
sha256sum -c checksums.txt --ignore-missing
tar -xzf "polaris_${VERSION}_linux_${ARCH}.tar.gz"
```

2. 安装到 `/opt/polaris-geo`，创建专用用户与数据目录：

```bash
sudo useradd --system --home /opt/polaris-geo --shell /usr/sbin/nologin polaris
sudo mkdir -p /opt/polaris-geo/data
sudo cp polaris /opt/polaris-geo/polaris
sudo chown -R polaris:polaris /opt/polaris-geo
sudo chmod +x /opt/polaris-geo/polaris
```

> 二进制模式一键更新要求运行用户对 `/opt/polaris-geo` 目录与 `polaris` 文件有写权限；若以只读方式部署，请用 systemd 关闭自动更新能力（届时后台会提示手动更新）。

3. 创建 `/etc/polaris-geo.env`（权限 `0600`）：

```ini
POLARIS_ADDR=127.0.0.1:8080
POLARIS_DB_PATH=/opt/polaris-geo/data/polaris.db
POLARIS_SECRET=<openssl rand -base64 32 的结果>
POLARIS_LOG=info
POLARIS_GITHUB_REPO=Mr-losfer/polaris-geo
TZ=Asia/Shanghai
```

4. 创建 systemd 单元 `/etc/systemd/system/polaris-geo.service`：

```ini
[Unit]
Description=Polaris GEO
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=polaris
Group=polaris
WorkingDirectory=/opt/polaris-geo
EnvironmentFile=/etc/polaris-geo.env
ExecStart=/opt/polaris-geo/polaris
Restart=on-failure
RestartSec=3
# 可选加固（启用后二进制自更新需确保目录可写）
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ReadWritePaths=/opt/polaris-geo

[Install]
WantedBy=multi-user.target
```

5. 启动并设为开机自启：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now polaris-geo
sudo systemctl status polaris-geo
curl -s http://127.0.0.1:8080/api/v1/system/status
```

### 1.4 从源码构建

前提：Go 1.21+、Node 22+。

```bash
git clone https://github.com/Mr-losfer/polaris-geo.git
cd polaris-geo
./scripts/build.sh                 # 前端 + 后端单二进制 → backend/bin/polaris
./backend/bin/polaris version
# 直接运行（默认 ./data/polaris.db）
POLARIS_ADDR=:8080 ./backend/bin/polaris
```

或使用 Docker：

```bash
docker build -t ghcr.io/mr-losfer/polaris-geo:local \
  --build-arg VERSION=v0.1.0 \
  --build-arg COMMIT=$(git rev-parse --short=7 HEAD) \
  --build-arg BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ) .
```

## 2. 反向代理与 HTTPS

对外提供服务时建议在前面加 Nginx 或 Caddy 终止 TLS，并把 `site_url` 配置为最终公开地址（如 `https://geo.example.com`），否则 canonical、sitemap、llms.txt 中的链接会不正确。

### 2.1 Nginx

```nginx
server {
    listen 80;
    server_name geo.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    server_name geo.example.com;

    ssl_certificate     /etc/letsencrypt/live/geo.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/geo.example.com/privkey.pem;

    client_max_body_size 2m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # 流式生成（SSE）必须关闭缓冲，否则前端看不到增量输出
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 300s;
    }
}
```

要点：

- **SSE**：`/api/v1/articles/generate/stream` 使用 `text/event-stream`，务必设置 `proxy_buffering off` 与足够长的 `proxy_read_timeout`（建议 300s），并 `proxy_http_version 1.1`。
- **客户端 IP**：`X-Forwarded-For` 用于来源 IP 哈希、登录与追踪限流；Nginx 需覆盖/追加该头。后端只信任来自反向代理的该头（部署时限制 8080 仅监听 127.0.0.1）。
- 若使用 CDN 或双层代理，确保最左侧真实客户端 IP 的传递方式与后端信任策略一致。
- 大模型生成长文章可能耗时 1–3 分钟，Nginx 的 `send_timeout` / `proxy_read_timeout` 不宜过短；后端 SSE 每 15 秒发送 `: keepalive` 注释保活，但仍建议保持 300s 读超时。
- 若前端报「生成连接中断，请检查网络后重试」，按顺序排查：① 上游模型是否为推理模型且 `ai.max_tokens` 过小（默认 16384，可继续调高）；② 反向代理 / CDN 是否存在 60s 读超时或缓冲；③ 上游 AI 服务是否中途断开（查看 `docker logs` / 服务日志）；④ 后台「设置 → AI 配置」点击「测试连接」确认 Base URL 与密钥有效。

### 2.2 Caddy

```caddyfile
geo.example.com {
    encode zstd gzip
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
        transport http {
            read_timeout 300s
        }
    }
}
```

- Caddy 自动申请与续期 HTTPS 证书；`flush_interval -1` 即关闭响应缓冲，保证 SSE 实时输出。
- Caddy 默认自动传递 `X-Forwarded-For` 与 `X-Forwarded-Proto`，无需额外配置。
- 若 `site_url` 已配为 https 域名，`/t.js`、`/blog/:slug` 会自动使用该域名。

## 3. 数据备份与恢复

需要备份的全部状态都在数据目录中（Docker 卷 `polaris-geo-data` → 容器内 `/app/data`，默认文件 `polaris.db`；WAL 模式下还会有 `polaris.db-wal`、`polaris.db-shm`）。

### 3.1 热备份（推荐，不停服）

使用 SQLite 在线备份，本身会生成一致快照：

```bash
# 容器内没有 sqlite3 时，可在宿主机对数据卷中的文件执行（需要 sqlite3 命令）
docker run --rm -v polaris-geo-data:/data -v "$PWD":/backup alpine:3.20 \
  sh -c "apk add --no-cache sqlite >/dev/null && sqlite3 /data/polaris.db \".backup '/backup/polaris-$(date +%F).db'\""
```

或者用 `VACUUM INTO`（只读快照，无需安装 sqlite 到容器）：

```bash
docker run --rm -v polaris-geo-data:/data -v "$PWD":/backup alpine:3.20 \
  sh -c "apk add --no-cache sqlite >/dev/null && sqlite3 /data/polaris.db \"VACUUM INTO '/backup/polaris-$(date +%F).db'\""
```

说明：

- 不要只复制 `polaris.db` 而忽略 `-wal` / `-shm`，否则可能丢失最近事务或得到不一致快照。
- 备份文件包含加密后的 AI Key 与 GitHub Token；其解密依赖 `POLARIS_SECRET`，请把 `.env` 或 `POLARIS_SECRET` 一并妥善保管在安全位置。

### 3.2 停服冷备份

```bash
docker compose stop
docker run --rm -v polaris-geo-data:/data -v "$PWD":/backup alpine:3.20 \
  tar -czf /backup/polaris-data-$(date +%F).tar.gz -C /data .
docker compose start
```

二进制部署时直接停掉 systemd 服务后复制整个数据目录即可：

```bash
sudo systemctl stop polaris-geo
sudo tar -czf /backup/polaris-data-$(date +%F).tar.gz -C /opt/polaris-geo/data .
sudo systemctl start polaris-geo
```

### 3.3 恢复

```bash
docker compose down
# 将备份的 db 文件写回卷内（先清空旧文件）
docker run --rm -v polaris-geo-data:/data -v "$PWD":/backup alpine:3.20 \
  sh -c "rm -f /data/polaris.db /data/polaris.db-wal /data/polaris.db-shm && cp /backup/polaris-2026-12-24.db /data/polaris.db && chown 10001:10001 /data/polaris.db"
docker compose up -d
```

- 恢复时确保目标文件属主为 `10001:10001`（容器内 `polaris` 用户），否则启动会报权限错误。
- 恢复完成后检查 `/api/v1/system/status` 与后台登录是否正常。
- 建议配置每日定时备份并异地保存，升级前额外备份一次。

## 4. 升级与回滚

### 4.1 后台一键更新

入口：后台「设置 → 版本与更新」→ 「检查更新」→ 「一键更新」。

**Docker 模式**（容器内且可访问 docker.sock）：拉取 `ghcr.io/mr-losfer/polaris-geo:<新版本>`，启动同镜像 helper 容器，由 helper 通过 Docker Engine API 停止旧容器、按原配置用新镜像重建并启动同名容器。数据在持久化卷中，不受影响。进度与结果写入更新历史；失败会尽量恢复旧容器并在任务消息与历史中给出原因。

**二进制模式**（非容器且当前二进制可写）：下载 Release 资产 `polaris_<version>_linux_<arch>.tar.gz` 与 `checksums.txt`，校验后原子替换二进制并重启进程（`syscall.Exec`，保留参数与环境变量）。失败时保留原二进制并记录原因。

**不支持的环境**：`apply` 会返回 400（`update_unsupported`），页面会提示手动更新命令。

### 4.2 手动升级

Docker Compose：

```bash
# 升级前备份
# 更新到最新发布版本
docker compose pull
docker compose up -d
docker compose ps
docker logs --tail 100 polaris-geo
```

如需固定到某一版本，可在 `docker-compose.yml` 中把 image 改为 `ghcr.io/mr-losfer/polaris-geo:v0.2.0` 后 `docker compose up -d`。

Docker 单容器（务必沿用首次创建时的 `-p`、`-v`、`-e POLARIS_SECRET` 等全部参数）：

```bash
docker pull ghcr.io/mr-losfer/polaris-geo:latest
docker rm -f polaris-geo
docker run -d --name polaris-geo --restart unless-stopped \
  -p 8080:8080 -v polaris-geo-data:/app/data \
  -e POLARIS_SECRET='<沿用原来的密钥>' \
  -e POLARIS_ADMIN_USER=admin \
  -e POLARIS_ADMIN_PASSWORD='<沿用原来的密码>' \
  ghcr.io/mr-losfer/polaris-geo:latest
curl -s http://localhost:8080/api/v1/system/status
```

> 提示：若首次创建时未显式设置 `POLARIS_SECRET`，密钥由后端自动生成并保存在数据卷数据库中，重建容器时**不要**再新增该变量，直接沿用原卷即可。

二进制：

```bash
# 备份旧二进制与数据后，解压新版本覆盖
tar -xzf polaris_v0.2.0_linux_amd64.tar.gz
sudo install -m 0755 polaris /opt/polaris-geo/polaris.new
sudo mv /opt/polaris-geo/polaris.new /opt/polaris-geo/polaris
sudo systemctl restart polaris-geo
```

### 4.3 回滚

- **Docker Compose**：把 compose 中的镜像 tag 改回旧版本（如 `:v0.1.0`），`docker compose up -d`；或直接 `docker compose down` 后用旧镜像重建。
- **Docker 单容器**：按第 4.2 节流程把 `docker run` 的镜像标签改为旧版本（如 `:v0.1.0`），保持相同容器名、数据卷与密钥重建。
- **二进制**：将升级前备份的旧二进制覆盖回 `/opt/polaris-geo/polaris` 并 `sudo systemctl restart polaris-geo`。
- **数据**：数据库迁移遵循「只增不改」，新版本通常兼容旧库；如遇数据结构问题，停服后按第 3.3 节恢复升级前的数据备份（会丢失升级后新产生的数据）。

## 5. 开启 Docker 一键更新的权限配置与风险

`docker-compose.yml` 默认注释了 socket 挂载。开启时需要：

1. 在 `docker-compose.yml` 的 `volumes` 中取消注释：
   ```yaml
   - /var/run/docker.sock:/var/run/docker.sock
   ```
2. 处理 socket 权限。宿主机 `/var/run/docker.sock` 通常属 `root:docker`、权限 `0660`；容器默认以非 root 的 `polaris`（UID/GID 10001）运行，无法直接访问。二选一：
   - **推荐**：在 compose 中为服务添加 `group_add`，填入 socket 所属组的 GID：
     ```bash
     stat -c '%g' /var/run/docker.sock     # 常见为 999 / 998 / 120
     ```
     ```yaml
     group_add:
       - "999"
     ```
   - 或（不推荐）改用 root 运行容器：`user: "0:0"`。
3. 若未做上述任一配置，应用会判定无法访问 socket，一键更新失败并提示权限原因；此时用 `docker logs polaris-geo` 可看到相关错误。
4. 单容器部署时，在 `docker run` 中追加以下参数（同样需知悉安全风险）：
   ```bash
   -v /var/run/docker.sock:/var/run/docker.sock --group-add "$(stat -c '%g' /var/run/docker.sock)"
   ```

安全风险与缓解：

- 挂载 docker.sock 等于让容器拥有宿主机 Docker 的完整控制权（可创建特权容器、挂载宿主机根目录）。**仅在你信任本容器及其中运行的代码、且已限制后台访问权限时开启。**
- 缓解建议：后台仅内网可访问或加反向代理认证；及时升级；不使用 `user: "0:0"` 而用 `group_add` 最小化权限；把 `docker.sock` 暴露面限制在单机；定期备份数据卷。
- 不需要一键更新时保持挂载注释即可，改用 `docker compose pull && docker compose up -d` 手动升级更安全。

## 6. 监控与日志

- **健康检查**：镜像内置 `HEALTHCHECK`（每 30s 请求 `/api/v1/system/status`，超时 5s，重试 3 次）。`docker compose ps` 或 `docker inspect --format '{{.State.Health.Status}}' polaris-geo` 查看。
- **日志**：写标准输出 / 标准错误，由 Docker `json-file` 驱动收集，compose 已配置单文件 10MB、最多保留 3 个（`docker compose logs -f --tail 200 polaris-geo`）。systemd 部署用 `journalctl -u polaris-geo -f`。
- **日志级别**：`POLARIS_LOG=debug|info|warn|error`，生产用 `info`；排查问题临时用 `debug`（任何级别都不会输出明文密钥）。
- **外部可用性监控**：探活 `GET /api/v1/system/status`，期望 200 且包含 `"initialized":true`。
- **资源观察**：单二进制内存占用通常较低；关注数据卷大小（`visits` 表会随访问量增长）与备份周期。`/api/v1/system/info` 返回数据库大小与各表计数，可用于巡检。
- **时间与时区**：容器默认 `TZ=Asia/Shanghai`，影响日志显示与统计按天分桶；如需 UTC 可在 `.env` 设置 `TZ=UTC`。服务器与宿主机时间请开启 NTP 同步。

## 7. 常见问题

**Q1：端口 8080 被占用 / 启动后无法访问？**

修改 `.env` 的 `POLARIS_PORT`（如 `18080`），`docker compose up -d`。确认防火墙与安全组放行对应端口；若用反向代理，只绑定 `127.0.0.1`：把端口映射改为 `127.0.0.1:${POLARIS_PORT:-8080}:8080`。

**Q2：容器启动后报数据库权限错误？**

数据卷内文件属主必须是容器用户 `10001:10001`。检查是否曾以 root 运行或手动拷入文件；执行：

```bash
docker run --rm -v polaris-geo-data:/data alpine:3.20 chown -R 10001:10001 /data
```

**Q3：`docker compose pull` 拉取镜像失败（401/403/超时）？**

- 仓库为公开镜像，确认网络可访问 `ghcr.io`；超时可配置 Docker 镜像加速或改用 `docker compose up -d --build` 本地构建。
- 私有仓库/派生仓库需先 `docker login ghcr.io`。
- 检查镜像名是否全小写：`ghcr.io/mr-losfer/polaris-geo`。

**Q4：SSE 流式生成没有逐字输出，最后一次性出现？**

反向代理开启了响应缓冲。Nginx 加 `proxy_buffering off;` 并设置 `proxy_http_version 1.1`；Caddy 用 `flush_interval -1`。另外把 `proxy_read_timeout` 调到 300s，避免长文生成超时。

**Q5：一键更新提示无权限或失败？**

Docker 模式请确认已按第 5 节挂载 socket 并配置 `group_add`（或 `user: "0:0"`），且容器内可访问 `/var/run/docker.sock`；二进制模式请确认运行用户对二进制所在目录可写。失败详情见「更新历史」任务消息与容器日志。任何情况下都可以按第 4.2 节手动升级。

**Q6：时间不对 / 统计按天边界偏差？**

设置 `TZ=Asia/Shanghai`（或所需时区）后重启容器；统计按站点配置的时区切天。确认宿主机时间准确。

**Q7：更新了 `POLARIS_SECRET` 后 AI 配置的 Key 失效、GitHub Token 无法解密、登录态全部失效？**

这是预期行为：所有密钥加密与 JWT 签名都由该值派生。更换后需在后台重新填写 AI API Key 与 GitHub Token。请提前备份旧值或避免随意更换。

**Q8：`/blog/:slug` 404 或 sitemap 里的链接不是正式域名？**

文章状态需为 `published`；并检查「设置 → 站点与品牌」的 `site_url` 是否为带协议的公开地址（如 `https://geo.example.com`），不带末尾斜杠为佳。

**Q9：追踪脚本没有数据？**

确认「站点与品牌」中已开启追踪开关；第三方页面是否正确引入 `<script defer src="https://你的域名/t.js"></script>`；检查浏览器控制台是否有被拦截的请求（广告拦截插件可能拦截 `track`）；机器人 UA 会被过滤，属正常。`/api/v1/track` 按 IP 限流 120 次/分钟，请勿在单页高频手动触发。

**Q10：登录提示被限流（429）？**

同一 IP 60 秒内登录失败超过 5 次会触发限流。等待一分钟后重试；确认不是反向代理把真实 IP 覆盖为同一个（检查 `X-Forwarded-For` 配置）。
