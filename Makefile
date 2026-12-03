SHELL := /bin/sh
VERSION ?= 0.1.0
GO ?= go

.PHONY: help bootstrap web build run dev api test tidy clean

help:
	@echo "make bootstrap  安装本地 Go 工具链（无系统 Go 时）"
	@echo "make web        构建前端到 internal/webui/dist"
	@echo "make build      web + 单二进制 bin/lingua-ops"
	@echo "make run        运行已构建的二进制（读取 .env）"
	@echo "make dev        前端热更新（另开终端跑 make api）"
	@echo "make api        仅启动后端（供前端代理）"
	@echo "make test       go vet + go test ./..."

bootstrap:
	@sh scripts/bootstrap.sh

web:
	cd web && npm install --no-audit --no-fund && npm run build

build: web
	@mkdir -p bin
	# On macOS, overwriting a binary in place while the old process still maps it
	# invalidates the file's code signature, and every later launch gets SIGKILL.
	# Unlink first so the build writes a fresh inode (the running process is unaffected).
	@rm -f bin/lingua-ops
	$(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/lingua-ops ./cmd/lingua-ops

run:
	@test -f .env && set -a && . ./.env && set +a; ./bin/lingua-ops

api:
	@test -f .env && set -a && . ./.env && set +a; $(GO) run ./cmd/lingua-ops

dev:
	cd web && npm run dev

test:
	$(GO) vet ./...
	$(GO) test ./...

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin data web/node_modules
