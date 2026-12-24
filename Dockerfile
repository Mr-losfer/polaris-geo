# syntax=docker/dockerfile:1
#
# Polaris GEO — 单镜像多阶段构建
#   1) web     : Node 22 构建前端（Vite 产物输出到 backend/internal/webui/dist）
#   2) server  : Go 1.21 静态编译后端（前端产物通过 go:embed 嵌入单二进制）
#   3) runtime : Alpine 3.20 最小运行时，非 root 用户 polaris(10001)，数据卷 /app/data
#
# 构建示例：
#   docker build -t polaris-geo:local \
#     --build-arg VERSION=v0.1.0 \
#     --build-arg COMMIT=$(git rev-parse --short HEAD) \
#     --build-arg BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ) .

# ---------- 1. 前端构建 ----------
FROM node:22-alpine AS web

WORKDIR /src

# 先只拷贝依赖清单，最大化利用 Docker 层缓存
COPY frontend/package*.json ./frontend/

RUN cd frontend \
    && if [ -f package-lock.json ]; then npm ci; else npm install; fi

# Vite 的 outDir 是相对 frontend 的 ../backend/internal/webui/dist
RUN mkdir -p /src/backend/internal/webui

COPY frontend/ ./frontend/

RUN cd frontend && npm run build

# ---------- 2. 后端编译（内嵌前端产物） ----------
FROM golang:1.21-alpine AS server

ARG VERSION=v0.1.0
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

WORKDIR /src/backend

# 设置 Go 模块代理（如需国内加速可在构建时覆盖 GOPROXY）
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY} CGO_ENABLED=0 GOOS=linux

COPY backend/go.mod backend/go.sum* ./

RUN go mod download

COPY backend/ ./

# 覆盖拷贝前端构建产物（webui 通过 //go:embed all:dist 嵌入）
COPY --from=web /src/backend/internal/webui/dist ./internal/webui/dist

RUN go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" \
      -o /out/polaris ./cmd/polaris

# ---------- 3. 运行时 ----------
FROM alpine:3.20 AS runtime

ARG VERSION=v0.1.0
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

LABEL org.opencontainers.image.title="Polaris GEO" \
      org.opencontainers.image.description="GEO / SEO 智能增长平台（单镜像，SQLite 存储）" \
      org.opencontainers.image.source="https://github.com/Mr-losfer/polaris-geo" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_TIME}" \
      org.opencontainers.image.licenses="MIT"

# ca-certificates: 访问第三方 AI 接口 / GitHub API；tzdata: 正确的本地时区显示
# wget 由 busybox 提供，用于 HEALTHCHECK
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 polaris \
    && adduser -u 10001 -D -G polaris -h /app polaris \
    && mkdir -p /app/data \
    && chown -R polaris:polaris /app

COPY --from=server --chown=polaris:polaris /out/polaris /app/polaris

WORKDIR /app

ENV POLARIS_ADDR=":8080" \
    POLARIS_DB_PATH="/app/data/polaris.db" \
    POLARIS_LOG="info" \
    TZ="Asia/Shanghai"

VOLUME ["/app/data"]
EXPOSE 8080

USER polaris

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/v1/system/status >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/app/polaris"]
