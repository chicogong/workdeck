# WorkDeck 仓库工程规范（AGENTS.md）

本文件约束所有在 `experiments/workdeck` 仓库工作的开发者与 AI Agent（Codex / Claude Code / Cursor / Gemini / OpenCode）。

## 0. 产品与架构原则

- **默认 Agent-first / CLI-friendly**：新增协作能力优先隐式融合进既有主流程 CLI（如 `claim --worktree --json`、`progress --json`、`report --json`）并输出精简结构化 JSON 与被动预警，避免造平行命令体系；并行 worktree 统一收口于 `$WORKSPACE_ROOT/.worktrees/<repo>/<agent>-<slug>`，独立子命令仅保留 `worktree status` 与 `worktree prune`。
- **对轻量 UI 能力保持开放**：不教条拒绝 UI 增强；对有清晰实际理由、能降低人类巡检与决策摩擦的轻量能力（如只读态势雷达、状态徽标、单行 `last_step`、一键复制给 Agent 的指令）保持开放，同时避免在 UI 内复制重型 Git 写流程与弹窗表单。

## 1. 分支与提交规范

- **默认主开发分支**：`develop`。**禁止直接向 `develop` 提交功能代码**（紧急单行文档修正除外），所有改动必须从 `develop` 切出短生命周期分支并通过 PR 合入。
- **分支命名**：
  - `feat/<topic>`：新功能（如 `feat/v2-phase-a-verify-loop`）
  - `fix/<topic>`：缺陷修复
  - `chore/<topic>`：工程规范、CI、构建脚本、依赖清理
  - `docs/<topic>`：纯文档与 RFC 方案
- **提交信息**：遵循 Conventional Commits，例如 `feat(macos): add background polling and dock badge`、`fix(store): tolerate dangling depends_on ids`。
- **合并后清理**：PR 合入 `develop` 后及时删除远程与本地已合并分支，避免陈旧分支堆积。

## 2. 目录职责边界

- `embed.go`（根目录唯一 Go 文件）：集中声明 `//go:embed` 静态资源（`VERSION`、`BLUEPRINT.md`、`docs/agent-workflow.md`、`ui/*`、`skills/*/SKILL.md`），满足 Go 不允许 `//go:embed` 跨父目录的限制。
- `cmd/workdeck/`：CLI 二进制精简入口（`go build ./cmd/workdeck`）。
- `internal/cli/`：命令行参数解析与子命令分发。
- `internal/server/`：本地 HTTP API、静态网页托管与 `briefCache` 读缓存。
- `internal/mcp/`：零依赖 MCP 协议服务（stdio + Streamable HTTP JSON-RPC）与测试。
- `internal/workspace/`：核心领域引擎（Markdown 文件存储与文件锁、任务状态机、个人待办、目录/仓库/产品发现、Skill/Handoff、PR 评论、Git 同步与导出导入）及全量单测。保持零数据库、零重型外部依赖。
- `ui/`：零构建步骤的原生 ES/CSS 网页工作台与嵌入式面板（`app.js`、`workspace.js`、`markdown.js`、`style.css`）。
- `macos/` & `Tests/`：macOS 原生 SwiftUI 壳层（侧栏、列表、捕捉、系统通知、Dock 角标）与 Swift 测试。
- `skills/`：随应用分发的 Agent Skills（`workdeck-coordinator`、`workdeck-worker`）。
- `scripts/`：构建打包脚本（`build.sh`、`package-npm.sh`）与端到端测试（`test_flow.py`、`test_ui.cjs`、`test_desktop.swift`）。
- `docs/`：设计文档、工作流说明与演进 RFC（索引见 `docs/README.md`）。

## 3. 核心工程红线

1. **Go / Swift 双端数据契约必须同步**：凡是在 `internal/workspace/store.go` 的 `Record` 新增或修改 JSON/YAML 字段（如 `doc`、`depends_on`），必须在同一 PR 中同步更新 `macos/WorkspaceModel.swift` 的 `WorkRecord` 并补齐解码测试。
2. **明确双端 UI 职责**：高频列表、捕捉、导航、角标与通知归原生 SwiftUI；富 Markdown、Mermaid 图、PR 评审与复杂表单统一复用嵌入式 Web 面板，避免两套代码重复实现同一重组件。
3. **协议向前兼容**：所有新增 Markdown frontmatter 字段必须是可选（`omitempty`），旧版客户端与 `readStore` 宽进严出不得崩盘。
4. **安全与目录红线**：绝不访问或修改任何 `personal/notes/` 目录；绝不把 `build/`、`.build/`、`.DS_Store`、`.ruff_cache/` 等本地产物提交进 Git。

## 4. 合并前必跑门禁

提交或发起 PR 前，按改动范围执行对应门禁：

- **改动 Go / 协议 / MCP / 同步**：`make check`（包含 `go vet ./...`、`go test -race ./...`、`python3 scripts/test_flow.py`）
- **改动 `ui/` 网页端**：`make check` + `make test-ui`（本地 Chrome + Playwright）
- **改动 `macos/` Swift 原生端**：`make build`（确保 `swift build -c release` 与 `codesign --verify` 通过）+ `swift test --disable-automatic-resolution`
- **本机安装联调**：`make install`（一键构建、替换 `/Applications/WorkDeck.app`、同步全局 CLI 并重启）
