.PHONY: help check test test-go test-js test-meta test-flow test-ui build install install-safe dev watch clean

APP_DEST := /Applications/WorkDeck.app
NPM_ROOT := $(shell npm root -g 2>/dev/null)
NPM_BIN := $(if $(NPM_ROOT),$(NPM_ROOT),/opt/homebrew/lib/node_modules)/workdeck/bin/workdeck-darwin-arm64

help:
	@echo "WorkDeck 常用开发与验证命令："
	@echo "  make dev       增量 Debug 秒级编译并热重启本地开发版 WorkDeck-Dev.app（约 2-3 秒）"
	@echo "  make watch     监听 macos/ 与 Go 源码变动，保存即自动增量编译并热重启"
	@echo "  make check     运行全量门禁（go vet + go test -race + 前端单测 + test_flow.py）"
	@echo "  make test-go   运行 Go 静态检查与竞态测试"
	@echo "  make test-js   运行前端 JS 语法检查与零依赖单元测试"
	@echo "  make test-flow 构建 CLI 并运行端到端协议流程测试"
	@echo "  make test-ui   运行本地 Playwright + Chrome UI 冒烟测试"
	@echo "  make build     构建 Release 版 Go CLI 与 macOS WorkDeck.app"
	@echo "  make install   构建 Release 版并安装到 /Applications/WorkDeck.app，同时同步全局 CLI"
	@echo "  make install-safe 构建并通过后台分离进程安全替换应用（防止应用内 Bot 自杀）"
	@echo "  make clean     清理本地 build/ 产物与缓存"

check: test-go test-js test-meta test-flow

test: check

test-go:
	go vet ./...
	go test -race ./...

test-js:
	node --check ui/helpers.js && node --check ui/app.js && node --check ui/workspace.js && node --check ui/markdown.js

test-meta:
	./scripts/check-release-meta.sh

test-flow:
	mkdir -p build
	go build -o build/workdeck ./cmd/workdeck
	python3 scripts/test_flow.py

test-ui:
	mkdir -p build
	go build -o build/workdeck ./cmd/workdeck
	node scripts/test_ui.cjs

dev:
	./scripts/dev.sh

watch:
	./scripts/dev.sh --watch

build:
	./scripts/build.sh

install: build
	-killall WorkDeck 2>/dev/null || true
	rm -rf "$(APP_DEST)"
	cp -R build/WorkDeck.app "$(APP_DEST)"
	@if [ -d "$$(dirname "$(NPM_BIN)")" ]; then \
		tmp="$(NPM_BIN).new.$$$$"; \
		if cp build/workdeck "$$tmp" && { [ "$$(uname -s)" != "Darwin" ] || codesign --force --sign - "$$tmp"; } && mv -f "$$tmp" "$(NPM_BIN)"; then \
			echo "Synced global CLI -> $(NPM_BIN)"; \
		else \
			rm -f "$$tmp"; \
			exit 1; \
		fi; \
	fi
	open "$(APP_DEST)"

install-safe: build
	@if [ -d "$$(dirname "$(NPM_BIN)")" ]; then \
		tmp="$(NPM_BIN).new.$$$$"; \
		if cp build/workdeck "$$tmp" && { [ "$$(uname -s)" != "Darwin" ] || codesign --force --sign - "$$tmp"; } && mv -f "$$tmp" "$(NPM_BIN)"; then \
			echo "Synced global CLI -> $(NPM_BIN)"; \
		else \
			rm -f "$$tmp"; \
			exit 1; \
		fi; \
	fi
	@nohup sh -c 'sleep 2; killall WorkDeck 2>/dev/null || true; sleep 1; rm -rf "$(APP_DEST)" && cp -R "$(CURDIR)/build/WorkDeck.app" "$(APP_DEST)" && open "$(APP_DEST)"' >/tmp/workdeck-swap.log 2>&1 </dev/null &
	@echo "Detached swap scheduled (2s delay) -> /tmp/workdeck-swap.log"

clean:
	rm -rf build .ruff_cache coverage.out
