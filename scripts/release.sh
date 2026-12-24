#!/usr/bin/env bash
# Polaris GEO — 发布脚本（本地打标签并推送，触发 GitHub Actions release.yml）
# 用法：./scripts/release.sh v0.1.0
# 发布前请确认：
#   1) 已更新 CHANGELOG.md，加入对应版本条目
#   2) main 分支已同步（git pull --rebase）
#   3) 工作区干净（无未提交改动）
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-}"

if [ -z "$TAG" ]; then
  echo "用法：$0 vX.Y.Z（例如 $0 v0.1.0）" >&2
  exit 1
fi

if ! [[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
  echo "版本号不符合语义化规范（应为 vMAJOR.MINOR.PATCH，如 v0.1.0）：$TAG" >&2
  exit 1
fi

cd "$ROOT"

BRANCH="$(git rev-parse --abbrev-ref HEAD)"
if [ "$BRANCH" != "main" ]; then
  echo "当前分支是 $BRANCH，请切换到 main 后再发布" >&2
  exit 1
fi

if [ -n "$(git status --porcelain)" ]; then
  echo "工作区存在未提交改动，请先提交或暂存" >&2
  exit 1
fi

if ! grep -q "^## \[${TAG#v}\]" CHANGELOG.md; then
  echo "CHANGELOG.md 中缺少 '## [${TAG#v}]' 条目，请先补充变更记录" >&2
  exit 1
fi

if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
  echo "标签 $TAG 已存在" >&2
  exit 1
fi

echo "==> 创建附注标签 $TAG"
git tag -a "$TAG" -m "Release $TAG"

echo "==> 推送标签到 origin（将触发 GitHub Actions 构建 Release 与多架构镜像）"
git push origin "$TAG"

echo "==> 已推送 $TAG。请在 GitHub Actions 与 Releases 页面确认产物："
echo "    - polaris_${TAG}_linux_amd64.tar.gz / _arm64.tar.gz / checksums.txt"
echo "    - ghcr.io/mr-losfer/polaris-geo:${TAG} 与 :latest"
