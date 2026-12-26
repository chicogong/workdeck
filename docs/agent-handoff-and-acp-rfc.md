# RFC: Agent 对话跳转与多宿主统一架构（DeepLink + ACP Registry）

> 状态：已落地 · 现行参考规范（v1.4+，v1.5 升级为「执行台账」+ `/workdeck-shift` 值班分发）


## 1. 背景与问题根因

WorkDeck 中「与 Agent 对话」与「派发编排」曾存在三套割裂逻辑：

1. **前端宿主推断分叉且兜底过粗**：`macos/WorkspaceModel.swift`（`openChat`）、`macos/DetailViews.swift`（`AgentDetail`）与 `ui/workspace.js`（`defaultHost`）各自硬编码了 `claude / gemini -> codex` 规则，导致 `cursor`、`orca`、`t3code` 等执行者在未绑定对话链接时全部误跳 Codex。
2. **后端宿主表缺失与响应解码隐患**：`internal/workspace/agents.go` 的 `handoff()` 缺少 `cursor` 宿主；且 `orca`/`t3code` 返回包含 `command`/`prompt` 字符串字段的 JSON，macOS 端旧代码按 `[String: Bool]` 解码会触发类型不匹配错误；Web 端 toast 硬编码了「已打开 Codex 对话草稿」。
3. **缺少会话级指针（`session_ref`）**：任务和 Agent 记录目前只记录 `owner` 与少量外部 `url`，未能持久化各 Agent 的 `session_id` / `thread_url`，导致多数外部跳转只能新建对话，无法精准回到原上下文线程。

## 2. 可复用的开源生态与协议

| 项目 / 协议 | 能力与特点 | 在 WorkDeck 中的定位 |
| :--- | :--- | :--- |
| **ACP Official Registry**（`agentclientprotocol/registry`） | 标准化 `agent.json` 清单与 CDN 索引，覆盖 40+ Agent（含官方 `cursor`、`codex-acp`、`claude-acp`、`antigravity-acp`、`gemini`、`opencode`、`codebuddy-code`、`kimi-code`、`qwen-code` 等） | 升级 `AgentConnection.swift` 内置对话底座，从硬编码枚举演进为 Registry / 配置驱动 |
| **Cursor Deeplink** | `cursor://anysphere.cursor-deeplink/prompt?text=...`（上限 10,000 字符，预填对话不自动执行） | 作为 `agent.open` 的 `cursor` 宿主主路径，超长时回退 `pbcopy` + `open -a Cursor <cwd>` |
| **Emdash Classic**（`generalaction/emdash`，Apache-2.0） | 本机 Provider CLI 自动探测 + 轻量 lifecycle hooks 追踪状态与恢复会话 | 借鉴其本机 CLI 探测与 hook 回写 `session_id` 的设计 |
| **Orca**（MIT）/ **T3 Code** | 多 `git worktree` 并行编码编排器 | 继续作为外部编码工厂，通过 MCP + `派发编排` 与 WorkDeck 互补 |

## 3. 分阶段演进计划

### Phase 1：止血修复与三端对齐（已落地）
- **Go 后端（`internal/workspace/agents.go`）**：新增统一 `inferHost(actor)` 推断函数与 `cursor` 宿主分支（优先 `cursor://anysphere.cursor-deeplink/prompt?text=...`，超过 9,500 字符或唤起失败时回退 `pbcopy` + `open -a Cursor <cwd>`）；在 `Handoff` 与 `openHandoff` 响应中返回规范的 `host` 字段；`allowedConversation` 放行 `cursor.com/agents/<id>`。
- **macOS 端（`WorkspaceModel.swift`、`DetailViews.swift`）**：抽离统一 `inferredAgentHost(for:linked:)` 与 `agentHostLabel(_:)`；用 `AgentOpenResult` 结构体替换 `[String: Bool]` 修复混合 JSON 解码问题；`AgentDetail` 宿主选择器补齐 `Cursor`。
- **Web 端（`ui/workspace.js`）**：同步 `defaultHost()` 与 `showAgent` 下拉菜单；修复 toast 硬编码「Codex」的提示错误。

### Phase 2：精准恢复原会话（已落地）
- **数据模型与校验（`internal/workspace/store.go`、`workflow.go`）**：在 `Record` 与 `Input` 引入可选 `session_ref` 字段；新增 `cleanSessionRef`（单行无空格、<=512 字符、放行白名单对话 URL 与 `<host>:<id>` 简写，拒绝 `javascript:`/`data:`/`file:` 等危险 scheme）。
- **CLI 与 MCP 透传（`internal/cli/cli.go`、`internal/mcp/mcp.go`）**：`claim`、`progress`、`report`（以及 `todo.claim`、MCP `workdeck_claim` / `workdeck_report`）均支持可选 `--session-ref` / `session_ref` 回写。
- **路由优先级（`internal/workspace/agents.go`、`ui/workspace.js`、`macos/WorkspaceModel.swift`）**：点击「与 Agent 对话」时，若记录已有 `session_ref`，优先解析并精准回到原会话（`resumed: true`），支持 `codex:<id>`、`cursor:<id>`、`claude:<id>`、`chatgpt:<id>`、`gemini:<id>` 及完整白名单 URL；未设置或用户显式切换其他宿主时平滑回退到 `linked` → `inferHost(actor)`。

### Phase 3：ACP Registry 驱动内置对话（已落地）
- **可配置 Provider 注册表（`macos/AgentConnection.swift`）**：将硬编码 `enum ChatProvider` 升级为 `struct ChatProvider` + `ChatProviderRegistry`，保留全部既有调用兼容性并内置 7 个常用 ACP Agent（`Codex`、`Cursor`、`Claude`、`Gemini`、`OpenCode`、`CodeBuddy`、`Antigravity`）。
- **官方清单与本地扩展**：启动时自动合并 `~/.workdeck/acp-registry.json` 与 `~/.workdeck/acp-agents.json`（仅信任本机用户配置，禁止从共享工作区加载可执行命令），同时兼容自定义数组格式与 ACP Official Registry（`cdn.agentclientprotocol.com/registry/v1/latest/registry.json`）的 `{ "agents": [...] }` 格式。
- **内置对话 UI（`macos/CoordinatorChat.swift`、`CoordinatorChatView.swift`）**：Agent 选择器动态渲染注册表并标注本机未安装项（`（未安装）`）；外部宿主菜单补齐 `Cursor` 并改用 `AgentOpenResult` 解码。
