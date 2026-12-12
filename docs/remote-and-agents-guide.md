# 多 Agent 接入与手机远程操控指南

> 适用版本：WorkDeck `v1.1.0+`
> 核心思路：**不需要自建公网后端或复杂中转网关**。WorkDeck 保持本地优先（Local-First），把 `.workdeck` 放在你的电脑上；不同 AI Agent（Codex、Claude Code、Cursor、Gemini、OpenCode、Grok Bot / IM 机器人、Orca、T3 Code）通过原生 **MCP / CLI** 读写同一份工作区，再直接用它们各自自带的**手机端 / 网页端远程控制能力**，就能随时随地记想法、派任务、看进度和验收。

## 1. 一张表看懂各主流 Agent 怎么连 + 怎么远程控

| Agent / 工具 | 本机接入 WorkDeck 方式 | 官方远程 / 手机端能力 | 前提条件 |
| :--- | :--- | :--- | :--- |
| **Codex（OpenAI）** | `workdeck mcp`（stdio）或 CLI | **ChatGPT 手机端 Remote Control**：扫码配对本机 ChatGPT 桌面端，手机直连本机仓库、选分支/worktree、审批命令、看 diff 与截图 | 电脑保持开机联网，ChatGPT 桌面端在线 |
| **Claude Code（Anthropic）** | `claude mcp add workdeck -- workdeck mcp` | **Claude Code Remote Control**：通过 Claude 手机 App 或 `claude.ai/code` 直接接管本机会话，完整保留本机文件系统与本地 MCP 服务，支持发图与断网自动重连 | 电脑保持开机，本机 `claude` 会话在线 |
| **Cursor** | `.cursor/mcp.json` 配置 `workdeck mcp` | **Cursor iOS Remote Control**（手机直连本机桌面端 Agent）+ **Cloud Agents**（iOS / Web / Slack / Linear 触发云端异步执行） | 本地遥控需电脑开机不休眠；Cloud Agents 需 GitHub 同步仓 |
| **Gemini App / Gemini CLI** | Gemini Mac **Desktop Task 模式直接配置 Skill** + 授权工作区目录；Gemini CLI 配 `~/.gemini/settings.json` | **Gemini Mac App** 原生支持 Skill 驱动的 Task/定时任务、本地目录读写、后台隔离窗口 **Computer Use** 与语音交互；Gemini CLI 需配合手机端远程终端（如 OpenAgents / Termly / Macky） | 本机目录已授权；桌面 UI 走查需开启辅助功能与录屏权限 |
| **OpenCode / 通用 ACP** | `opencode.json` 注册 `workdeck mcp` | WorkDeck 桌面端右侧栏原生内嵌会话，亦可通过多 Agent 移动控台远程调度 | 本机安装对应 CLI |
| **Grok Bot / 飞书·钉钉·IM 机器人** | 绑定本机 `.workdeck` 路径，调用 `workdeck --dir <路径>` CLI | 直接在手机 IM 聊天或群里 `@Bot` 记待办、领任务、催进度、跑定时巡检 | Bot 运行在本机或已挂载工作区的宿主机 |
| **Orca / T3 Code** | MCP（`workdeck mcp`）+ `workdeck poll` | 专注多 `git worktree` 并行编码；WorkDeck `v1.1` 支持任务详情「派发编排」一键生成隔离 worktree 指令 | 本机安装 Orca 或 T3 Code |

---

## 2. 通用前置：安装 WorkDeck CLI（1 分钟）

所有 Agent 接入都依赖同一个本机命令 `workdeck`：

```bash
# 方式 A：通过 npm 全局安装（推荐，跨工具 PATH 最稳定）
npm install -g workdeck

# 方式 B：直接下载 macOS Release（WorkDeck.app 内置 CLI）
# 验证安装成功与版本
workdeck version
```

如果你不想手动配任何配置文件，直接把仓库根目录的 [`INSTALL_BY_AI.md`](../INSTALL_BY_AI.md) 发给你正在用的任意 AI 助手，让它替你自动装好。

---

## 3. 各 Agent 详细配置与远程用法

### 3.1 Codex（OpenAI）

**① 接入 WorkDeck**
```bash
codex mcp add workdeck -- workdeck mcp
```
也可顺手把随包 Skill 安装到当前工作区，让 Codex 自动遵守领取与交付协议：
```bash
workdeck skills.install --title workspace-worker
```

**② 开启手机远程操控（Codex Remote Control）**
1. 在 Mac / Windows 上打开 **ChatGPT 桌面端**，进入 `Settings → Connections → Control this Mac`，开启远程控制并完成验证；
2. 打开手机 **ChatGPT App**（iOS / Android）扫描桌面端二维码配对；
3. 出门在外打开手机里的 **Codex / Remote**，选中你的电脑和工作区目录，直接说：
   - *「往 WorkDeck 记一条 P1 待办：修复支付回调重试，归类到 xxx」*
   - *「执行 `workdeck poll --actor codex` 领一条任务，建独立 worktree 做完并回写证据」*

---

### 3.2 Claude Code（Anthropic）

**① 接入 WorkDeck**
```bash
claude mcp add workdeck -- workdeck mcp
```

**② 开启手机与网页远程操控（Claude Code Remote Control）**
1. 在你的工作区终端启动 Claude Code 并开启 Remote Control（按界面提示扫码或打开 `claude.ai/code`）；
2. 你的代码、本地文件系统和刚刚配好的 `workdeck` MCP 服务**全部继续留在你本机**，手机 Claude App 或任意浏览器只是它的遥控窗口；
3. 你可以直接在手机里发截图、追加要求，让 Claude Code 查 WorkDeck 看板、认领待办（`workdeck todo claim <ID> --actor claude`）或验收交付。

---

### 3.3 Cursor

**① 接入 WorkDeck**
在项目根目录（或全局 `~/.cursor/mcp.json`）添加：

```json
{
  "mcpServers": {
    "workdeck": {
      "command": "workdeck",
      "args": ["mcp"]
    }
  }
}
```

**② 开启手机远程操控**
- **连本机电脑（Cursor Remote Control）**：在手机安装 **Cursor iOS App** 并登录同一账号，点选你的电脑并在桌面端 Cursor 确认配对；开启「Keep this computer awake」后，手机就能直接查看并指挥本机 Cursor Agent 读写 WorkDeck。
- **云端异步跑（Cursor Cloud Agents）**：如果你已把 `.workdeck` 同步到 GitHub 私有仓，也可以直接从 iOS App、`cursor.com/agents` 或 Slack `@Cursor` 发起云端任务并提 PR。

---

### 3.4 Gemini App（macOS）与 Gemini CLI

**① Gemini Mac App（Desktop / Task 模式原生支持配置 Skill，推荐用于多仓开发 + UI 实机验收）**
1. 安装 Gemini for Mac，在 **Connected Folders** 中授权你的工作区根目录（例如 `~/Github`）；
2. **在 Gemini App 的 Skills 中直接配置 WorkDeck Skill**：把随包的 `workspace-coordinator` / `workspace-worker`（或自定义的 `workdeck-todo`）导入/保存为 Skill；之后在 **Desktop Task 模式**下新建任务或定时任务时，无需再手配 MCP JSON，Gemini 会自动按 Skill 规范调用 `workdeck --dir ~/Github/.workdeck` 读写待办、认领任务（`todo claim`）并核对跨仓台账；
3. 当任务进入 `verify`（待验收）状态时，可以直接让 Gemini Mac App 开启后台隔离窗口 **Computer Use** 实机点击体验步骤、截图留证并回报问题。

**② Gemini CLI**
在 `~/.gemini/settings.json` 中加入：

```json
{
  "mcpServers": {
    "workdeck": {
      "command": "workdeck",
      "args": ["mcp"]
    }
  }
}
```
> 说明：Gemini CLI 目前以本地进程运行为主，没有官方手机端遥控界面；如需手机连本机 Gemini CLI，可配合支持端到端加密的移动终端桥接工具（如 OpenAgents Mobile、Termly 或 Macky）。

---

### 3.5 Grok Bot / 飞书·钉钉·IM 机器人

适合**不想切开发工具、平时习惯在手机聊天或群聊里一句话派活**的场景：
1. 在 Bot 的系统提示词或工作区配置中写明数据目录与 CLI 路径（例如 `/opt/homebrew/bin/workdeck --dir ~/Github/.workdeck`）；
2. 约定三条基础纪律，避免多个 Bot 撞车：
   - **记需求**：用 `workdeck todo add --actor <bot名> --title "[P1][产品] 标题" --body "..."`；
   - **领待办先占位**：开工前先执行 `workdeck todo claim <ID> --actor <bot名>`（若已被其他 Agent 领走会自动拦截提醒）；
   - **改完同步**：收工时跑一次 `workdeck sync auto`。

---

### 3.6 OpenCode / Orca / T3 Code

- **OpenCode**：在 `opencode.json` 中注册 stdio MCP（`command: ["workdeck", "mcp"]`），即可在终端或 WorkDeck 桌面端右侧栏无缝联动。
- **Orca 与 T3 Code**：配置 `workdeck mcp` 后支持自动领单（Pull 模式），同时在 WorkDeck `v1.1+` 任务详情页点击 **「派发编排」** 即可一键生成隔离 `git worktree` 派工指令（Push 模式）。详细配置见 [`orchestrator-integration.md`](./orchestrator-integration.md)。

---

## 4. 多 Agent 协同的 4 条最佳实践

1. **所有 Agent 共享同一个 `.workdeck` 目录，各自用独立的 `--actor` 署名**：例如 `codex`、`claude`、`cursor`、`gemini`、`grok-bot`，全局大盘一眼分清谁干了什么。
2. **开工前先 `claim` 占位**：Task 用 `workdeck claim`，TODO 用 `workdeck todo claim`（`v1.1+`），防止两个 Agent 同时抢做同一件事。
3. **本机常开不休眠（或放一台 Mac mini 当常驻宿主机）**：只要宿主机在线，手机端 Codex / Cursor / Claude Code / IM Bot 全天都能零延迟操控本机 WorkDeck，完全省去维护云端服务器的成本。
4. **多台电脑用 `workdeck sync auto` 对齐**：把 `.workdeck` 绑定到一个私有 GitHub 仓库，换电脑前拉一次、收工推一次，本地手感依然毫秒级。
