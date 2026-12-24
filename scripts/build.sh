#!/usr/bin/env bash
# Polaris GEO — 本地整包构建（前端 + 后端单二进制）
# 用法：./scripts/build.sh
# 环境变量：VERSION（默认取最近的 git tag，否则 dev）、COMMIT、BUILD_TIME
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="$ROOT/backend/bin"
OUT_BIN="$OUT_DIR/polaris"

command -v go >/dev/null 2>&1 || { echo "未找到 go，请安装 Go 1.21+"; exit 1; }
command -v node >/dev/null 2>&1 || { echo "未找到 node，请安装 Node 22+"; exit 1; }

VERSION="${VERSION:-$(git -C "$ROOT" describe --tags --abbrev=0 2>/dev/null || echo dev)}"
COMMIT="${COMMIT:-$(git -C "$ROOT" rev-parse --short=7 HEAD 2>/dev/null || echo unknown)}"
BUILD_TIME="${BUILD_TIME:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

echo "==> 构建前端 (VERSION=$VERSION COMMIT=$COMMIT)"
if [ ! -d "$ROOT/frontend/node_modules" ]; then
  (cd "$ROOT/frontend" && (npm ci || npm install))
fi
(cd "$ROOT/frontend" && npm run build)

echo "==> 构建后端单二进制 -> $OUT_BIN"
mkdir -p "$OUT_DIR"
(cd "$ROOT/backend" && CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" \
  -o "$OUT_BIN" ./cmd/polaris)

echo "==> 完成：$OUT_BIN"
"$OUT_BIN" version || true
