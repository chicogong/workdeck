# 在手机、另一台电脑或云端用 AI 记 WorkDeck 待办

**挑一台能运行 WorkDeck 的机器，把下面这句话发到它的 AI 会话。** 手机发语音、浏览器打字、在编辑器里发消息都可以。只记待办时，执行端能运行命令就够了，WorkDeck.app 可以关着。

> 用 WorkDeck 记一条 P2 待办，产品是 demo，内容是「检查导出 PDF 的分页」。先说清在哪台机器操作，核对工作区并查重。只授权新增和同步这一条，不要开始做。把编号、状态和同步结果发给我。已有同一条就只回编号，没有写入权限就告诉我。

第一次连接时，先发一句只读指令。

> 请只检查当前是本机、远程电脑还是云环境，WorkDeck 的版本、数据目录、分支和上游是否正确。不要新建工作区，不要改文件，也别贴出私人待办、凭据或配对码。

## 选哪种连接

| 你的情况 | 具体做法 | 数据在哪 |
| --- | --- | --- |
| 办公电脑开着，想用原来的客户端 | 在电脑启动已授权的 AI 会话，从手机或其他电脑连接该会话。让它在原目录调用 CLI。 | 原电脑的工作区，能看到那台电脑上尚未推送的记录 |
| 办公电脑关机了 | 选择已配置 WorkDeck 的云环境，或连接另一台在线电脑。先拉取私有数据仓库的最新版本。 | 执行端自己的副本，只能看到已经同步的其他设备改动 |
| 想点击桌面客户端或检查界面 | 用受信任的远程桌面亲自操作，或单独授权支持桌面操作的 AI。确认打开的是目标电脑的 WorkDeck.app。 | 被操作的电脑。若看到的是云端浏览器，先核实它能访问哪个工作区 |
| 只有普通聊天、屏幕共享或只读仓库 | 先让 AI 整理成一句待办，再转发到能执行命令的会话。 | 没有可写工作区时只能保留草稿 |

远程会话要保持宿主机在线、唤醒和已登录。云端需要独立配置 CLI、数据仓库和写权限。**已有可用入口就直接用它**，无需为手机另建采集服务、GitHub Issue 表单或 Actions 流程。

## 各工具从哪里进入

以下用法按 2026-12-14 的官方资料整理，链接指向相应文档、发布记录或实现。具体入口受版本、账号与管理员策略影响。首次使用以只读检查和实际执行位置为准。

| 工具 | 最短使用路径 | 需要确认 |
| --- | --- | --- |
| **Cursor** | 电脑开着时，在目标电脑的 Cursor 里打开工作区，选能执行终端命令的 Agent。如果移动端提供本机连接，配对后选择该电脑及其会话。也可从 [Cloud Agents](https://cursor.com/agents) 选择已授权的仓库和环境。 | [官方 SDK](https://www.npmjs.com/package/@cursor/sdk) 区分本地执行和云端 VM。[自托管工作机](https://github.com/cursor/cookbook/tree/main/self-hosted-cloud-agent) 也在自己的环境执行。只有云端选项时，无法直接使用 Mac 未推送的内容。 |
| **Gemini / Google Antigravity** | 如果 Gemini 桌面端有获授权的本地任务工具，先试只读检查。需要从手机接续终端时，在目标电脑执行 `agy --remote-control` 或在会话输入 `/remote-control`，用自己的设备打开配对链接。 | [Antigravity 发布记录](https://github.com/google-antigravity/antigravity-cli/blob/main/CHANGELOG.md) 有账号与授权限制。已有 [Gemini CLI](https://github.com/google-gemini/gemini-cli) 的用户可通过已配置的 SSH 终端连接电脑后运行 CLI，用其 [Shell 工具](https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/shell.md) 调用 WorkDeck。普通 Gemini 聊天或看屏幕本身不授予命令权限。 |
| **ChatGPT / Codex** | 有已配置的 Codex 云环境时，选中带数据仓库的环境发指令。连接自己的电脑时，先在那台电脑查看 `codex remote-control --help`，支持的版本可按提示 `start`、`pair`，用完 `stop`。 | [CLI 入口](https://github.com/openai/codex/blob/main/codex-rs/cli/src/main.rs) 标注实验性，[配对命令](https://github.com/openai/codex/blob/main/codex-rs/cli/src/remote_control_cmd.rs) 会生成短期代码。只把代码输入自己的受信任客户端。 |
| **Claude Code** | 在工作区终端启动 `claude remote-control`，或在现有会话输入 `/remote-control`，按提示用手机或 [Claude 网页端](https://claude.ai/code) 打开该会话。 | [官方发布记录](https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md)。检查连到的会话仍在目标电脑上运行。 |
| **GitHub Copilot CLI** | 在交互会话输入 `/remote on`，用 GitHub Mobile 扫码或打开网页链接。完成后 `/remote off`。 | [接续会话](https://github.com/github/docs/blob/main/content/copilot/how-tos/copilot-cli/use-copilot-cli/steer-remotely.md) 与 [桌面操作预览](https://github.com/github/docs/blob/main/content/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/computer-use.md) 各有权限要求。 |
| **VS Code** | 在 [Agents 窗口](https://github.com/microsoft/vscode-docs/blob/main/docs/agents/run/remote-agent-sessions.md) 选 SSH 主机和文件夹。浏览器使用已认证的 Dev Tunnel 或已注册的远程环境。 | 应在远端终端中找到 WorkDeck。浏览器不能直接通过 SSH 连接。 |
| **OpenCode** | 支持 `opencode pair` 的版本可在宿主机配对 App 或网页。只监听本机时使用已有的安全 SSH 转发，参见 [官方指南](https://github.com/anomalyco/opencode/blob/dev/services/site/src/docs/content/cli/web.mdx)。 | 手机上的 `127.0.0.1` 指向手机。不要公开监听端口来解决连接问题。 |
| **聊天机器人、其他客户端** | 已绑定的 WorkBuddy、Grok Bot、飞书或钉钉机器人，可把私聊指令交给已授权的工作机。Orca、T3 Code 等见 [编排器接入](./orchestrator-integration.md)。 | 先核实执行账号、工作机和允许的目录。仅有聊天入口时不能假定已接入 WorkDeck。 |

**需要自己点电脑时**，例如用 [RustDesk 手机端](https://github.com/rustdesk/doc.rustdesk.com/blob/master/v3/src/content/post/zh-cn/rustdesk-remote-control-android-ios.md) 连接已授权的电脑，在该电脑打开 Cursor、Gemini 或 WorkDeck.app。可以直接在 WorkDeck 新增待办，也可以把上面的指令交给电脑上的 AI。涉及 GUI 的验收要检查目标窗口和数据目录，按需授权屏幕与输入，结束后断开连接。配对链接、二维码、令牌和私有仓库内容不要发到群聊或放入仓库。

## 给执行端的操作步骤

以下例子使用 WorkDeck 1.2 和跟踪 `origin/main` 的独立私有数据仓库。仅本机使用可跳过 Git 步骤。先核对路径，数据目录应已有 `workdeck.version`。如需安装，见 [安装指南](../INSTALL_BY_AI.md)。同一台机器上让 App、CLI 和 AI 使用同一个数据目录。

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

断网或没有上游时，保留原编号和本地改动，恢复后继续同步。遇到冲突，先保留双方版本，按编号核对内容，禁止强推。`claim` 只检查当前副本，跨机执行前先指定唯一负责人并同步。详见 [多机验收清单](./cross-device-remote-collab-plan.md)。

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
