# Changelog

本文件记录 WorkDeck 的重要变更，遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 约定。

## [Unreleased]

### Added
- `workdeck open` 与 `workdeck serve --open` CLI 命令，以及 macOS 桌面端侧栏/菜单栏「在浏览器中打开」（`⌘B`）入口。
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
