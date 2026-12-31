# 用手机、平板或电脑给 WorkDeck 记待办

想起一件事时，打开平时用的 AI，选中**能运行 WorkDeck 的那台电脑或云环境**。第一次连接先让它做一次只读检查。以后在同一个会话里，直接说下面这句话。

> 给「示例产品」记一条 P2 待办「检查导出 PDF 的分页」。先在 WorkDeck 查重，只记这一条，别开始做。同步后回我编号、写在哪台机器和同步结果。已有同一条就回原编号。

## 我手上拿的是什么设备

| 手边的设备 | 先打开什么 | 怎么找到要操作的工作区 |
| --- | --- | --- |
| **Mac 或 Windows 电脑** | Cursor、ChatGPT、Claude Code 或 Gemini 桌面端 | 在本机打开项目，确认这个会话能调用 WorkDeck。也可以从电脑连接另一台已配对的主机。 |
| **iPhone** | Cursor 的 Inbox、ChatGPT 的 Codex、Claude 的 Code 或 Gemini 的 Task | 选已连接的电脑和刚才的会话。第一次配对通常要在电脑上操作。 |
| **iPad** | Cursor、ChatGPT 或 Claude 的 iPad 客户端，也可用 Safari | 在侧栏选已有会话。用浏览器时打开电脑生成的安全会话链接。 |
| **Android 手机或平板** | ChatGPT、Claude、Gemini、GitHub Mobile，或浏览器 | 选已连接的主机、会话或云环境。使用 Cursor 云端时可打开 [网页版](https://cursor.com/agents)。 |
| **电脑已关机** | Codex Cloud、Cursor Cloud Agents 或已经配置过的云工作机 | 选有 WorkDeck CLI 和数据仓权限的环境，先拉取已推送的记录。关机电脑上未推送的内容暂时不可见。 |

第一次可以只问「你现在用哪台电脑或云环境？能找到已配置的 WorkDeck 和数据目录吗？只检查，不修改，也别贴出待办正文。」

## 在常用的 App 里接着做

### Cursor · 从电脑转到 iPhone 或 iPad

1. **在电脑上**打开 Cursor 的 **Agents Window**，进入 **Settings → Agents**，开启 **Remote Control**。先在目标项目里开一个本地 Agent。若设置不可见，检查桌面版本、团队策略和云端存储权限。
2. **在 iPhone 或 iPad 上**登录同一账号。若出现电脑列表，点选目标电脑，在电脑上确认配对。接续已有对话时，也可以在电脑的 Agent 输入框运行 `/remote-control`，再发一条消息，到手机或 iPad 的 **Inbox** 打开该会话。
3. **在会话中**发上面的待办。远程控制期间，终端、文件和测试仍在所选电脑上运行。让它保持联网、唤醒，项目保持打开。iPad 可把对话和改动并排查看。

只想在云端工作时，从 App 或 [Cursor 网页版](https://cursor.com/agents) 选 **Cloud Agent** 和数据仓库。这里使用云工作机的副本。Android 用户可先用网页云端入口。

[Cursor 手机端说明](https://cursor.com/docs/cloud-agent/mobile) · [iPad 版](https://cursor.com/changelog/ipad) · [本机远程控制](https://cursor.com/changelog/remote-control-local-agents)

### Gemini · 在 Mac 做任务，从手机连接 Mac

1. **在 Mac 上**运行 Gemini，切到 **Task（任务）**，在 **Connected folders（已连接的文件夹）** 添加工作所需的目录。只授予必要范围，保留应用运行。
2. **在手机上**使用同一 Google 账号，在 **Task → Add Computer（添加电脑）** 选择这台 Mac，按提示在 Mac 上确认。先检查两端是否在同一 Wi-Fi 或已通过蓝牙连接。这条路径适合在电脑附近使用。
3. **先试读**。能看文件、分享屏幕或接续聊天，仍需另行确认能否调用 WorkDeck。若会话只能浏览文件，让它整理待办文本，别让它手写数据文件。

出门后需要从手机或 iPad 操作电脑上的命令行，可以另用 **Google Antigravity**。在支持该功能的电脑上执行 `agy --remote-control`，或在已有会话输入 `/remote-control`，用自己设备的浏览器打开会话链接。该会话和 Gemini App 的聊天分开。使用 Gemini CLI 的人也可以连接已配置好的远程终端。

[Gemini 桌面端](https://gemini.google/desktop/) · [连接 Mac 的要求](https://support.google.com/gemini/answer/17208717) · [Antigravity 远程会话发布记录](https://github.com/google-antigravity/antigravity-cli/blob/main/CHANGELOG.md) · [Gemini CLI 命令执行](https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/shell.md)

### ChatGPT 与 Codex · 选自己的电脑或 Cloud

- **用自己的电脑**。在 Mac 或 Windows 的 ChatGPT 桌面端打开 **Settings → Connections → Control this Mac / PC**，选择 **Set up** 或 **Add**。用要连接的设备扫码，确认账号和工作区一致。每台设备分别配对。
- **在手机或 iPad 继续**。打开 ChatGPT 的 **Codex**，部分版本显示 **Remote**。点电脑名称，再选项目和会话。另一台电脑若有 **Control other devices**，也可以从那里连接。
- **用云端**。在 Codex 选 **Cloud** 和已经装好 WorkDeck、能访问私有数据仓的环境。即使原电脑关机也能记录。切换执行位置后，重新确认数据目录。

[Codex 移动端](https://learn.chatgpt.com/docs/mobile) · [远程连接与配对](https://learn.chatgpt.com/docs/remote-connections) · [OpenAI 移动端说明](https://openai.com/index/work-with-codex-from-anywhere/)

### Claude · 从 Code 标签接续本地或云端会话

在电脑的 Claude Code 会话输入 `/remote-control`，或在项目目录运行 `claude remote-control`。在 iPhone、iPad 或 Android 上打开 Claude，登录相同账号和组织，进入 **Code**，从列表选已有会话，也可扫描终端显示的二维码。命令继续在原电脑运行。

在 **Code** 里新建云端任务时，另选仓库与分支。要在云端记录，先确认那里也能运行 WorkDeck。

[Claude 移动端](https://code.claude.com/docs/en/mobile) · [Remote Control](https://code.claude.com/docs/en/remote-control) · [官方发布记录](https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md)

### 其他常用入口

- **GitHub Copilot CLI**。电脑会话里输入 `/remote on`，用手机扫码或在 GitHub Mobile 的 **Agent sessions** 选对应会话。平板和另一台电脑也可用同账号打开生成的网页链接。结束时输入 `/remote off`。[官方操作步骤](https://github.com/github/docs/blob/main/content/copilot/how-tos/copilot-cli/use-copilot-cli/steer-remotely.md)
- **VS Code**。电脑端在 Agents 窗口选 SSH 主机及文件夹。平板浏览器可通过已认证的 Dev Tunnel 或已注册的远程环境打开同一工作目录。[连接方式](https://github.com/microsoft/vscode-docs/blob/main/docs/agents/run/remote-agent-sessions.md)
- **OpenCode**。在支持配对的版本运行 `opencode pair`，通过一次性链接或二维码连接 App 或浏览器。若服务只在本机监听，使用已有的安全 SSH 转发。[配对说明](https://github.com/anomalyco/opencode/blob/dev/services/site/src/docs/content/cli/web.mdx)
- **WorkBuddy**。从微信小程序进入，选「本机模式」并确认目标电脑在线。选「云上模式」时要检查云端是否有 WorkDeck 和数据仓权限。微信助理是单独的绑定入口。[小程序与微信助理操作记录](https://github.com/AlephAITech/WorkBuddyGuide)
- **Grok Bot**。在 iOS 或 Android 的 Grok Bot App 使用与桌面端相同的账号，选已有 Bot。先确认它的云电脑已接入数据仓。[手机端](https://cursor.com/help/grok-bot/mobile) · [云电脑](https://cursor.com/docs/grok-bot/computers)
- **其他聊天助手与编排器**。机器人需要先绑定可执行命令的主机，才可以用私聊交办。Orca 与 T3 Code 见[编排器接入](./orchestrator-integration.md)。

### 需要直接点桌面客户端时

只记一条待办，通常用 CLI 就够了。要亲自看 WorkDeck.app 里的列表或检查按钮，可以在手机或平板上用 [RustDesk](https://github.com/rustdesk/doc.rustdesk.com/blob/master/v3/src/content/post/zh-cn/rustdesk-remote-control-android-ios.md) 连接获授权的电脑，打开那台电脑的 WorkDeck。让 AI 代为点击时，先确认客户端支持[桌面操作](https://github.com/github/docs/blob/main/content/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/computer-use.md)，按需授权屏幕与输入。结束后断开，不要分享配对码或把本机服务暴露到公网。

## 另一台电脑什么时候能看到

**另一台电脑能否自己收到进展，取决于那台电脑的自动拉取开关。** 例如，用 iPad 连家中 Mac 的 Cursor 记录了一条待办，家中 Mac 上的 WorkDeck 会刷新。同一账号的办公室 Mac 要等家中 Mac 推送后，再拉取这条记录。

| 你想做什么 | 操作 | 会发生什么 |
| --- | --- | --- |
| 看当前电脑的最新记录 | 打开 WorkDeck 或点「刷新」 | 重读本地目录。Mac 窗口的轮询在前台约 3 秒一次，后台约 15 秒一次。 |
| 只收另一台电脑的进展 | 确认分支、上游和本地改动后，执行 `workdeck --dir ~/Github/.workdeck sync pull` | 工作树干净时只做快进拉取，不推送。本例路径请按工作区替换。 |
| 把本机记录也同步出去 | 检查待推内容，再点 Mac 的「同步工作区」或「立即同步工作区」，网页端点「一键同步」 | 调用 `sync auto`，可能提交多条本地记录，再拉取、推送。没有上游时可能只在本地提交。 |

**已发布的 1.9.3** 在 Mac「工作区设置 → 目录与同步」中默认关闭自动拉取。开启后，启动、回到前台和约每分钟检查一次。仅干净、可快进的副本会拉取，休眠、断网或有草稿时可能延后。该版本的里程碑自动提交默认开启，约 3 秒提交里程碑，普通编辑约 90 秒合批，有上游时还可能在约 60 秒后发送整批内容。共享机器先检查实际开关和定时任务。

**本分支的保护措施** 停用上述后台合批，保留自动保存和待推提示。手动整批发送会预览变更及待推历史。`sync auto` 仍是整批授权，包含 `memories/` 和 `notices/`。只想接收时用 `sync auto-pull`，查看 `status` 的待推、待拉和上次联网时间。零待拉只代表当前副本没有需要拉取的提交。

请让 AI 回报「在哪台机器写入、待办 ID、是否已推送」。要确认另一台已收到，就在那台电脑拉取后查同一个编号。断网时保留原 ID，恢复后继续同步，避免重复新增。

<details>
<summary>资料与适用范围（2026-12-15）</summary>

以上入口可能随版本、账号、地区和团队策略调整。部分厂商帮助页通过公开文档副本和操作记录交叉核对，未逐台登录实测。登录与配对只使用官方客户端。

- Cursor 的 [iPhone / iPad 文档副本](https://github.com/RanulfoMNeto/docs/blob/5a081cf799a1f220c83ee39f654bb770d6de0bed/sources/raw/cursor/cursor.com/docs/cloud-agent/mobile.md)与[操作记录](https://github.com/the-machine-herald/machineherald.io/blob/44a56cc7d138ce7c56b8ada36a60d691837285b3/src/content/articles/2026-10/07-cursor-adds-remote-control-its-ios-app-can-now-view-and-message-local-agents-running-on-a-paired-computer.md)。
- Gemini 的 [Mac 任务与连接条件](https://github.com/RealNarcissus/mantel/blob/0b8d577e9401f3fcdf1349b7c72288de82eff792/docs/research/GEMINI_DESKTOP_FEATURE_INVENTORY.md)与[设备操作记录](https://github.com/fdshg693/AI-skills/blob/47eb36ae1f4816417f31b8206e9a1bee74dc0da2/plugins/ai-tools-knowledge/skills/ai-chat-apps/desktop.md)。
- [ChatGPT 移动端文档副本](https://github.com/RanulfoMNeto/docs/blob/5a081cf799a1f220c83ee39f654bb770d6de0bed/sources/raw/openai/learn.chatgpt.com/docs/mobile.md)与 [Claude 移动端文档副本](https://github.com/ericbuess/claude-code-docs/blob/4f180ffe73256e9ac6a1b4fc5d967b468ef4c28e/docs/mobile.md)。
- WorkDeck 的[窗口轮询](../macos/DeskWindow.swift)、[本机刷新与同步按钮](../macos/WorkspaceModel.swift)和 [Git 同步实现](../internal/workspace/transfer.go)。

</details>

## 给执行端的操作步骤

以下例子使用 WorkDeck 1.9.3 和跟踪 `origin/main` 的独立私有数据仓库。仅本机使用可跳过 Git 步骤。先核对路径，数据目录应已有 `workdeck.version`。如需安装，见 [安装指南](../INSTALL_BY_AI.md)。同一台机器上让 App、CLI 和 AI 使用同一个数据目录。

### 1. 核对后拉取

```bash
workdeck version
workdeck workspace.paths
D="$HOME/Github/.workdeck"   # 换成已核对的数据目录
git -C "$D" status --short --branch
git -C "$D" rev-parse --abbrev-ref '@{u}'
git -C "$D" rev-parse HEAD
git -C "$D" ls-remote origin refs/heads/main
```

工作树干净、分支和上游正确且没有本地未推送提交时，运行 `workdeck --dir "$D" sync pull`。若分叉、目录不匹配或有别人未提交的改动，停下核对。不要对空目录执行初始化来冒充原有数据。

### 2. 查重并写入一条

```bash
workdeck --dir "$D" search "检查导出 PDF 的分页"
```

没有重复且获得授权后才执行下例。把 `cursor` 换成真实入口，标题和内容换成用户原意。保留结构化优先级，便于客户端按字段筛选。

```bash
workdeck --dir "$D" todo.add --actor cursor --priority P2 --product demo \
  --title "[P2][demo] 检查导出 PDF 的分页" --body "核对目录和正文跨页处的排版。"
```

保存返回的 `TODO-…` 编号。随手想法可用 `inbox add`。已有相同待办时回读原编号。不要自行拼文件名、认领任务或标记完成。

### 3. 核对范围后同步

```bash
git -C "$D" status --short --untracked-files=all
```

`sync auto` 会提交多个协议目录里的改动。只有确认都是本次授权的记录、仓库允许直接推送，才继续。若只允许提 PR，按项目规则交付分支和 PR，明确告知尚未合入。

```bash
workdeck --dir "$D" --json sync auto
git -C "$D" rev-parse HEAD
git -C "$D" ls-remote origin refs/heads/main
```

确认 `pushed` 为 `true`，并核对本地与远端提交。若有并发推进，重新获取远端核对原提交和编号。在另一台干净的设备上 `sync pull` 后，用 `workdeck --dir "$D" show TODO-…` 回读真实编号。回复时分别说明「已本地保存」「已同步」「另一台已回读」中哪些已验证。

断网或没有上游时，保留原编号和本地改动，恢复后继续同步。遇到冲突，先保留双方版本，按编号核对内容，禁止强推。1.9.3 的 `claim` 只检查当前副本，跨机执行前先指定唯一负责人并同步。升级后，个人双机私仓默认推荐 `claim_pr: false`（直推 `main` + 本地 `pre-push` 校验）；若仓库显式启用了 `claim_pr: true`，共享领取须等到 `confirmed: true`，遇到 `pending_claim` 就暂缓执行。详见 [多机验收清单](./cross-device-remote-collab-plan.md)。

## 可选的本机 MCP 接入

已能调用 CLI 的会话可跳过。需要工具发现时，让客户端通过 stdio 启动 `workdeck --dir /absolute/path/.workdeck mcp`。将路径替换为真实绝对路径。Codex 可用 `codex mcp add workdeck -- workdeck --dir /absolute/path/.workdeck mcp`，Claude Code 可用 `claude mcp add workdeck -- workdeck --dir /absolute/path/.workdeck mcp`。

在 Cursor 的 `.cursor/mcp.json` 或支持该配置的 [Gemini CLI](https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/mcp-server.md) 的 `~/.gemini/settings.json` 中，将这个条目合并到已有配置，重启客户端并检查只读工具。

```json
{
  "mcpServers": {
    "workdeck": {
      "command": "workdeck",
      "args": ["--dir", "/absolute/path/.workdeck", "mcp"]
    }
  }
}
```

如客户端找不到 `workdeck`，把 `command` 换成该电脑上的可执行文件绝对路径。不要为了远程访问把本机 WorkDeck 网页或 MCP 服务直接开放到公网。
