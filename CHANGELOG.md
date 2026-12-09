# Changelog

本文件记录 WorkDeck 的重要变更，遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 约定。

## [Unreleased]

### Added
- **V3.1 需求单精简协议、上下文接力与通用 ACP 底座**：
  - Go `Record` / CLI / MCP / Server 与 Swift `WorkRecord` 同步新增 7 个可选元数据字段（`kind`、`reporter`、`source_channel`、`reviewer`、`verifier`、`issue_url`、`need_decision`），100% 向下兼容旧版 Markdown；`block --need-decision` 标记待决策并在 `ready`/`accept` 时自动清除。
  - `claim` 与 `poll` 领取带 `depends_on` 的任务时自动附带已完成前置任务的 `upstream` 交付摘要（`report`、`evidence`、`steps`、`doc`、`url`），实现多 Agent 上下文接力且不污染磁盘 frontmatter。
  - macOS 原生端将 `OpenCodeSession` 泛化为通用 `ACPSession`，支持在 `Codex`、`OpenCode`、`Gemini CLI`、`Claude Code`、`CodeBuddy` 之间热切并按引擎独立保存会话；主 Agent 默认命名 **`WorkDeck Bot`** 并支持按工作区自定义名称。
  - 新增 V3 架构设计文档 `docs/architecture-v3.md`。
- **V2 Phase B 多 Agent 协议底座、依赖图与性能升级**：
  - `workdeck mcp` 新增 7 个全生命周期任务工具（`workdeck_add_task` 默认落入 `backlog` 且强制 ≥1 条验收标准、`workdeck_next`、`workdeck_claim`、`workdeck_plan`、`workdeck_check`、`workdeck_report`、`workdeck_block`），覆盖从派单到交付的完整 MCP 闭环。
  - `TASK-*` 新增纯 Markdown `depends_on` 依赖字段（Go/CLI/MCP/Swift/Web 双端同步）：支持 DFS 循环依赖与自依赖拦截、`next`/`poll`/`claim` 双重前置完成门控、悬空 ID 容错加载，并在桌面端与网页端展示依赖状态与一键跳转。
  - `store.go` 只读操作降级为 `LOCK_SH` 共享锁并引入 Git 风格 racy-clean `(path, mtime, size, hash)` 读缓存；`brief` 携带 `catalogStamp` 支持 `.workdeck/catalog.json` 热更新。
  - 独立浏览器工作台支持 `@media (prefers-color-scheme: dark)` 暗色模式（含 Mermaid 图与体验入口适配）。
- **V2 Phase A 验收闭环与原生体验增强**：
  - 交付详情「一键直达体验入口」（网页端与 macOS 原生端同步支持）：自动提取并清洗 GitHub PR、在线/本机预览（标注端口）、工作区 `.md` 文档与本地路径，按优先级排序并上限展示 4 项。
  - macOS 原生待验收/待评审/受阻通知（点击直达目标记录）、零权限 Dock 红色角标（实时显示 `verify + review` 待确认数）以及前台 3 秒 / 后台 15 秒双速轮询。
  - 桌面端补齐 `WorkRecord.doc` 字段与「阅读关联文档」按钮、待办/任务行 `P0`/`P1` 优先级高亮徽章、以及条件化侧栏「同步工作区」入口。
- `workdeck open` 与 `workdeck serve --open` CLI 命令，以及 macOS 桌面端侧栏/菜单栏「在浏览器中打开」（`⌘B`）入口。

### Changed
- **Go 工程目录标准化（`chore/go-layout`）**：清理根目录散落的 20 个 `.go` 文件，根目录仅保留精简 `embed.go`；CLI 入口迁至 `cmd/workdeck/`，核心按严格无环分层拆入 `internal/{cli,server,mcp,workspace}`，同步更新 `Makefile`、`scripts/build.sh`、`scripts/package-npm.sh`、GitHub Actions CI 与 `AGENTS.md`。
- **桌面端架构与性能优化**：拆分 `WorkspaceModel` 的全局 `busy` 锁与后台 `syncing` 状态（同步不再阻塞打字与勾选待办）；缓存 `rows()` 列表与 `recentDeliveryCount` 派生状态，消除捕捉框每击键全量重算。
- 网页端记录详情（`TODO-*`、`IDEA-*`、`TASK-*`、产品、资源）支持 Markdown 渲染与零依赖 CSP 安全 Mermaid 流程图渲染。
- `workdeck mcp` 零依赖 MCP 服务（stdio + HTTP）与原生 TODO `priority`/`product` 字段支持（PR #4）。
- GitHub-backed 工作区方案落地：`sync auto` 自动同步、文档 `doc` 跳转、RFC PR 评论同步（PR #5）。
- 仓库工程规范基础设施：`Makefile`、`AGENTS.md`、PR 模板、`docs/README.md` 与 `docs/product-roadmap-v2.md` V2 演进方案。

### Fixed
- 修复 `pre-push` 钩子触发的 `Flock` 死锁，收紧同步提交范围到协议路径并清理空待办元数据。
- 加固同步路径解析、worktree rebase 中止处理、暗色模式 PR 评论框样式。

## [0.5.0-dev.1]

### Added
- 右侧栏内嵌主 Agent 对话（支持 Codex App Server 与 OpenCode ACP），按工作区与工具恢复会话。
- 以 MIT 协议开源发布 WorkDeck。

## [0.4.2-dev.1]

### Added
- 暴露标准 Agent 工作流与可移植 Worker 领取/交付命令。

## [0.4.1-dev.1]

### Added
- 打包 CLI 分发产物并完善方案评审工作流文档。
