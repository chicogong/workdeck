# Contributing to WorkDeck (Human & AI Guide)

WorkDeck 欢迎人类开发者以及你驱动的 AI Coding Agent（Codex、Claude Code、Cursor、OpenCode、Gemini 等）共同参与共建。本文档同时面向人类维护者与 AI Agent，帮助你快速定位模块边界、运行验证并提交高质量 PR。

## 两种贡献路径

1. **轻量玩法贡献（推荐，零编译门槛）**
   参考 [`docs/extension-architecture.md`](docs/extension-architecture.md)，将你用 AI 打造的好用工作流模板、视图配置或 `SKILL.md` 整理为自包含目录提交 PR。
2. **核心引擎与客户端贡献（Go + SwiftUI）**
   修复 Bug、优化 macOS/Web 交互、增强 MCP 协议或新增底层视图能力。

## 仓库模块边界

| 目录 | 语言 / 技术栈 | 职责 |
| :--- | :--- | :--- |
| `cmd/workdeck/` | Go | CLI 入口、本地 HTTP/MCP 服务启动 |
| `internal/workspace/` | Go | `.workdeck/` Markdown 读写、文件锁（`flock`）、乐观并发（`revision`）、Git 同步与示例数据管理 |
| `internal/mcp/` | Go | MCP 工具协议暴露，供外部 AI 客户端连接 |
| `internal/server/` | Go | 本地 REST API 与 Web 端嵌入服务 |
| `macos/` | Swift / SwiftUI | 原生 macOS 桌面端（大盘、工作台、产品、资料库、WorkDeck Bot 与工作区设置） |
| `docs/` | Markdown | 产品架构、使用指南与扩展规范 |

## 提交前必跑验证

1. **后端测试与静态检查**：
   ```bash
   go test ./...
   go vet ./...
   ```
2. **macOS 客户端构建（macOS 环境）**：
   ```bash
   make install
   ```
   SwiftUI 修改请务必注意复杂视图拆分与 `foregroundStyle` 类型一致（避免 `Color` 与 `HierarchicalShapeStyle` 在三元表达式中混用）。
3. **数据安全红线**：
   - 任何修改不得破坏现有 `.workdeck/` 目录的向后兼容性。
   - 示例数据必须使用可识别的前缀或标记，确保支持一键载入与一键无损清空，不污染用户真实记录。

## PR 规范

- 保持单一职责，一次 PR 聚焦解决一个明确问题或落地一个清晰特性。
- 提交信息遵循 Conventional Commits（如 `feat(macos): ...`、`fix(workspace): ...`、`docs: ...`）。
- 涉及 UI 改动时，请在 PR 描述中附上改动前后的界面截图，方便维护者快速完成视觉验收。
