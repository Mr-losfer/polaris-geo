# Polaris GEO — 常用命令封装
# 用法：make <target>

SHELL := /bin/bash
ROOT  := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
VERSION ?= $(shell git -C $(ROOT) describe --tags --abbrev=0 2>/dev/null || echo dev)
COMMIT  ?= $(shell git -C $(ROOT) rev-parse --short=7 HEAD 2>/dev/null || echo unknown)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BIN := $(ROOT)/backend/bin/polaris

.PHONY: help dev build run backend-build backend-run backend-test backend-vet frontend-install frontend-build frontend-dev docker-build docker-up docker-down release clean

help: ## 显示所有命令
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

dev: ## 同时启动前后端开发服务器（后端 :8080，前端 :5173）
	@bash $(ROOT)/scripts/dev.sh

build: ## 构建前端 + 后端单二进制到 backend/bin/polaris
	@VERSION=$(VERSION) COMMIT=$(COMMIT) BUILD_TIME=$(BUILD_TIME) bash $(ROOT)/scripts/build.sh

run: build ## 构建后直接运行二进制
	@cd $(ROOT) && $(BIN)

backend-build: ## 仅编译后端（需先构建前端产物）
	@cd $(ROOT)/backend && CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)" \
		-o $(BIN) ./cmd/polaris

backend-run: ## 仅启动后端（go run，需存在 webui/dist）
	@cd $(ROOT)/backend && go run ./cmd/polaris

backend-vet: ## 后端静态检查
	@cd $(ROOT)/backend && go vet ./...

backend-test: ## 后端测试
	@cd $(ROOT)/backend && go test ./...

frontend-install: ## 安装前端依赖
	@cd $(ROOT)/frontend && npm ci

frontend-build: ## 构建前端到 backend/internal/webui/dist
	@cd $(ROOT)/frontend && npm run build

frontend-dev: ## 启动前端 Vite 开发服务器
	@cd $(ROOT)/frontend && npm run dev

docker-build: ## 本地构建 Docker 镜像
	@cd $(ROOT) && docker build -t ghcr.io/mr-losfer/polaris-geo:local \
		--build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg BUILD_TIME=$(BUILD_TIME) .

docker-up: ## 使用 Compose 启动（首次会本地构建）
	@cd $(ROOT) && docker compose up -d --build

docker-down: ## 停止并移除 Compose 容器（保留数据卷）
	@cd $(ROOT) && docker compose down

release: ## 打标签并推送触发发布：make release TAG=v0.1.0
	@[ -n "$(TAG)" ] || (echo "请指定 TAG，例如：make release TAG=v0.1.0" && exit 1)
	@bash $(ROOT)/scripts/release.sh $(TAG)

clean: ## 清理构建产物（保留 dist/.gitkeep 与数据）
	@rm -rf $(ROOT)/backend/bin $(ROOT)/frontend/dist
	@find $(ROOT)/backend/internal/webui/dist -mindepth 1 ! -name '.gitkeep' -delete 2>/dev/null || true
	@echo "已清理构建产物"
