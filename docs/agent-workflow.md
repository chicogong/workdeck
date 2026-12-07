# Agent 工作流程

## 谁负责什么

主 Agent（Super Agent）是你的协调员，可以由 ChatGPT、Gemini 或其他宿主担任。它读原始想法、查重复事项、提出任务和验收条件。你决定哪些任务可以开放。每个执行者保留自己的工具、上下文和定时设置，使用稳定名称向同一个工作区领取任务。

## 从想法到验收

1. **记录**。在工作托盘记下原话。个人待办可以直接勾选。
2. **安排**。主 Agent 通过 `inbox preview` 预览整理结果，获准后执行 `inbox apply`。新任务进入待安排，通过 `ready` 开放领取。
3. **领取**。在执行工具自己的定时任务里运行 `workdeck poll --actor atlas`。同一台机器、同一个数据目录内，选择任务与登记领取人在同一个锁内完成。`claimed` 才开工，`idle` 或 `busy` 结束本轮。
4. **执行**。需要方案的任务先用 `plan` 提交并等待批准，批准后重新领取。用 `progress` 记进度，遇阻用 `block` 说明原因。
5. **验收**。执行者逐项 `check`，再用 `report` 提交结果、证据和体验步骤。你可以亲自验收、退回修改，或委派另一个执行者独立复核。

## 读哪份 Skill

先运行 `workdeck workspace.paths` 核对根目录与数据目录。默认分别是 `~/Github` 和 `~/Github/.workdeck`。宿主定时任务应固定同一数据目录。

- 协调员使用 `workdeck skills.show --title workspace-coordinator` 读取随包协议。
- 执行者使用 `workdeck skills.show --title workspace-worker` 读取随包协议。
- 在「工作区设置 → Skill 与工作流程」可阅读正文并查看已安装文件的位置及版本差异。安装按钮只写入当前数据目录的 `.agents/skills/`。

## 设计参考

这里的 Super Agent 指主 Agent 协调多个执行者。Anthropic 描述了协调员拆解任务、交给专门执行者并汇总结果的模式。OpenAI 描述了由管理者保持用户对话、把范围明确的工作交给专门 Agent 的做法。WorkDeck 把交接落在持久任务记录上：各工具按自己的节奏领取，执行停止后，人仍能找到负责人、证据和下一步。

[Anthropic · Building effective agents](https://www.anthropic.com/engineering/building-effective-agents) · [OpenAI Agents SDK · Multi-agent orchestration](https://openai.github.io/openai-agents-python/multi_agent/)

## Mac 内嵌对话

选择「主 Agent」直接发送消息，或从想法的「与主 Agent 对话」带入该事项。WorkDeck 启动本机已登录的 `codex app-server`，使用标准输入输出收发消息。右栏按时间显示流式正文、Codex 提供的思考摘要、工具和命令进度。命令输出可展开查看。可以停止当前轮次，以及处理命令、文件修改和本轮权限请求。Codex 的新对话使用只读沙箱。在标准布局下，对话归入所选工作区根目录，任务仍存入根下的 `.workdeck/`。旧对话和独立数据目录沿用原路径。使用其他宿主可从右上角对话选项打开。

发送第一条消息后，在同一台 Mac 的 Codex 中搜索 `WorkDeck ·` 和首句关键词。回复结束后可点右栏「在 Codex 打开」续聊，返回 WorkDeck 时会重新载入这条对话。只打开主 Agent 面板时还没有聊天记录。

Codex 按自己的配置保存登录信息与会话历史。WorkDeck 在数据目录中只记录 `coordinator-thread` 编号；重开后核对工作目录再恢复。Git 跨机交接可以忽略这个编号和 `.coordinator-chat.lock`，聊天历史由 Codex 管理。切换工作区会关闭旧连接。接收回复的状态在对话栏显示，任务状态仍由执行者的领取、进度和交付记录决定。

在主 Agent 右栏的工具菜单选 OpenCode，它会启动本机的 `opencode acp`。OpenCode 使用自己的模型、登录与权限配置。工具需要审批时，右栏列出 OpenCode 返回的选项，可以允许一次、拒绝或取消请求。生成期间可以停止回复，结束后可以继续提问或切换工具。

工作区数据目录的 `coordinator-provider` 保存上次选用的工具，`coordinator-opencode-thread` 保存 OpenCode 会话编号。切换工具会恢复各自的会话，恢复 OpenCode 前会核对会话所属的工作目录。「新对话」只作用于当前工具。[OpenCode ACP](https://opencode.ai/docs/cli/acp/)

首次初始化与资料库的来源见[工作区目录说明](catalog.md)。
