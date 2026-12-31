# Agent 工作流程

## 谁负责什么

主 Agent（Super Agent）是你的协调员，可以由 ChatGPT、Gemini 或其他宿主担任。它读原始想法、查重复事项、提出任务和验收条件。你决定哪些任务可以开放。每个执行者保留自己的工具、上下文和定时设置，使用稳定名称向同一个工作区领取任务。

## 从想法到验收

1. **记录**。在工作托盘或通过 AI 记下原话。建议按「谁来干、是否需要验收」分流（可交由 AI 自动判断，也可手动指定）：未决灵感放 **`IDEA`**（收集箱），人肉勾选的轻量事项放 **`TODO`**，需要派给 Agent 执行并附带验收条件与交付证据的研发工作建 **`TASK`**。
2. **安排**。主 Agent 通过 `inbox preview` 预览整理结果，获准后执行 `inbox apply`。新任务进入待安排，通过 `ready` 开放领取。
3. **领取**。在执行工具自己的定时任务里运行 `workdeck poll --actor atlas`（或通过 `workdeck mcp` 调用 `workdeck_next` / `workdeck_claim`）。同一台机器、同一个数据目录内，选择任务与登记领取人在同一个锁内完成，未满足 `depends_on` 前置条件的任务不会放出；领取时自动附带已完成前置任务的 `upstream` 交付摘要。`claimed` 才开工，Git 共享仓还需 `confirmed=true`。`pending_claim`、`idle` 或 `busy` 结束本轮。先确认原主机停工再收回领取。
4. **执行**。需要方案的任务先用 `plan` 提交并等待批准，批准后重新领取。用 `progress` 记进度，遇阻用 `block --note 原因`，需要人拍板决策时附带 `--need-decision` 触发置顶提醒。
5. **验收**。执行者逐项 `check`，再用 `report` 提交结果、证据和体验步骤（包含真实 URL、端口、PR 或文档路径，双端自动提取为一键体验入口）。你可以亲自验收、退回修改，或委派另一个执行者独立复核。

## 读哪份 Skill（CLI / Skills / MCP 三层分工）

为避免工具 Schema 撑爆上下文，WorkDeck 明确三层职责边界：

1. **CLI（唯一全功能事实源）**：凡有终端能力的 Coding Agent（Codex / Claude Code / Cursor / Grok Build / Antigravity / OpenCode）**优先直接调用 `workdeck` CLI**（零常驻工具 Token，支持 `--format md --compact` 与 `--json`）。
2. **Skills（渐进式使用手册）**：教 Agent 何时分流、并发认领防撞与门禁红线，按需加载、体积轻量。
3. **MCP（无 Shell 宿主的极简薄壳）**：仅服务 ChatGPT / Claude Desktop / 远程 Bot 等无终端宿主；`workdeck mcp` 通过 `--profile core|admin|full`（或 `WORKDECK_MCP_PROFILE`）分层暴露：
   - **`core`（默认）**：仅暴露高频读写与完整验收闭环（含 `workdeck_accept`、`workdeck_todo_claim`、`workdeck_todo_release`），Schema 体积大幅瘦身；
   - **`admin`**：在 `core` 基础上补充排班、Worker 管控、信号、周期与 `doctor`；
   - **`full`**：向后兼容暴露全部历史工具。

先运行 `workdeck workspace.paths` 核对根目录与数据目录。默认分别是 `~/Github` 和 `~/Github/.workdeck`。宿主定时任务应固定同一数据目录。

- 协调员使用 `workdeck skills.show --title workspace-coordinator` 读取随包协议。
- 执行者使用 `workdeck skills.show --title workspace-worker` 读取随包协议。
- 在「工作区设置 → Skill 与工作流程」可阅读正文并查看已安装文件的位置及版本差异。安装按钮只写入当前数据目录的 `.agents/skills/`。

## 设计参考

这里的 Super Agent 指主 Agent 协调多个执行者。Anthropic 描述了协调员拆解任务、交给专门执行者并汇总结果的模式。OpenAI 描述了由管理者保持用户对话、把范围明确的工作交给专门 Agent 的做法。WorkDeck 把交接落在持久任务记录上：各工具按自己的节奏领取，执行停止后，人仍能找到负责人、证据和下一步。

[Anthropic · Building effective agents](https://www.anthropic.com/engineering/building-effective-agents) · [OpenAI Agents SDK · Multi-agent orchestration](https://openai.github.io/openai-agents-python/multi_agent/)

## Mac 内嵌对话（WorkDeck Bot）

选择左侧「WorkDeck Bot」（默认主 Agent，支持按工作区自定义名称）直接发送消息，或从想法的「与 WorkDeck Bot 对话」带入该事项。主 Agent 右栏同时支持本机 **Codex**（`codex app-server`）以及基于通用 **ACP（Agent Client Protocol）** 底座的 **OpenCode**、**Gemini CLI**、**Claude Code**、**CodeBuddy**，可在工具菜单间热切并按引擎分别恢复会话。

发送第一条消息后，若使用 Codex，可在同一台 Mac 的 Codex 中搜索 `WorkDeck ·` 和首句关键词，或在回复结束后点右栏「在 Codex 打开」续聊。WorkDeck 仅在数据目录保存各引擎的会话编号与上次选用引擎，聊天记录与认证由对应宿主工具管理；Git 跨机交接可忽略会话编号与 `.coordinator-chat.lock`。生成期间支持流式正文、思考摘要、工具/命令输出展开、停止回复与权限审批。[OpenCode ACP](https://opencode.ai/docs/cli/acp/)

## 移动端与远程轻量访问

WorkDeck 刻意不维护重型独立手机 App，而是依托外部 AI 宿主生态低成本补齐移动场景：

- **日常在线模式（零配置，推荐）**：在手机上直接使用已连接本机电脑的 AI 客户端，语音下达「记一条 `[P1][产品]` 想法/待办」「查一下 WorkDeck 当前待办和待拍板项」或「截一张当前界面图」，由客户端直接调用本机 `workdeck` CLI 与 Skill 完成读写。
- **离家/Mac 休眠兜底**：在已连接的在线主机或云端恢复私有数据仓，核对工作区、分支和远端后使用 CLI。个人事项可先本机保存。先核对 `sync preview` 的全部待推改动，整批获得授权后才运行 `sync auto`。详见[远程使用指南](remote-and-agents-guide.md)。

首次初始化与资料库的来源见[工作区目录说明](catalog.md)。
