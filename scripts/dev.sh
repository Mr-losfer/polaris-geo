#!/usr/bin/env bash
# Polaris GEO — 本地开发启动脚本
# 同时启动后端（:8080，自动编译）与前端 Vite 开发服务器（:5173，代理 /api 与 /t.js 到后端）。
# 用法：./scripts/dev.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

command -v go >/dev/null 2>&1 || { echo "未找到 go，请安装 Go 1.21+"; exit 1; }
command -v node >/dev/null 2>&1 || { echo "未找到 node，请安装 Node 22+"; exit 1; }

# go:embed all:dist 要求该目录存在（仓库内通过 .gitkeep 保证）
mkdir -p "$ROOT/backend/internal/webui/dist"

if [ ! -d "$ROOT/frontend/node_modules" ]; then
  echo "==> 安装前端依赖 (npm ci)"
  (cd "$ROOT/frontend" && (npm ci || npm install))
fi

mkdir -p "$ROOT/data"
export POLARIS_DB_PATH="${POLARIS_DB_PATH:-$ROOT/data/polaris.db}"
export POLARIS_ADDR="${POLARIS_ADDR:-:8080}"
export POLARIS_LOG="${POLARIS_LOG:-debug}"

BACK_PID=""
FRONT_PID=""
cleanup() {
  echo ""
  echo "==> 停止开发进程"
  [ -n "$FRONT_PID" ] && kill "$FRONT_PID" 2>/dev/null || true
  [ -n "$BACK_PID" ] && kill "$BACK_PID" 2>/dev/null || true
  wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

echo "==> 启动后端 http://localhost:${POLARIS_ADDR#:}  (DB: ${POLARIS_DB_PATH})"
(cd "$ROOT/backend" && exec go run ./cmd/polaris) &
BACK_PID=$!

echo "==> 启动前端 http://localhost:5173"
(cd "$ROOT/frontend" && exec npm run dev) &
FRONT_PID=$!

wait -n "$BACK_PID" "$FRONT_PID" 2>/dev/null || wait "$BACK_PID" "$FRONT_PID"
