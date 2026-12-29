# WorkDeck AI 自动安装与配置指南（INSTALL_BY_AI）

> 本文档专门写给 **AI 助手（Cursor / Claude Code / Codex / Gemini / OpenCode 等）** 执行。
> **核心原则：不要让用户手动敲任何终端命令。** 你（AI）负责执行检查、安装、初始化、建仓与接入；只用大白话向用户确认最少的偏好选择。

## 你的目标

帮用户在几分钟内把 WorkDeck 装好、建好工作区、把你自己接入该工作区，并打开 WorkDeck 界面让用户立刻看到效果。

## 执行步骤（严格按顺序）

### 第 1 步：用大白话问用户 2 个选择题（先不要抛 Git 或命令行术语）

向用户简短发问（一次问清即可）：
1. **工作区存放方式**：
   - A. 先只在这台电脑本地使用（最快，1 分钟搞定，以后随时能升级同步）；
   - B. 直接建一个私有 Git 仓库，方便多台电脑或和队友共享进展、待办。
2. **是否先放几条演示示例数据**：
   - 建议选「是」——界面打开就有完整的大盘、进度条和待验收卡片，熟悉后在界面点一下「清空示例」即可删干净，不会影响真实数据。

### 第 2 步：检查并安装 WorkDeck CLI（与可选 Mac App）

由你自己在终端执行：

1. 检查是否已安装：
   ```bash
   command -v workdeck && workdeck version
   ```
2. 若未安装，优先通过 npm 全局安装（先检查 `node`/`npm`）：
   ```bash
   npm install -g workdeck@latest
   ```
   - 若本机没有 Node/npm 但有 Go 1.25+，或用户想装 macOS 桌面应用，可从 [WorkDeck Releases](https://github.com/chicogong/workdeck/releases) 下载对应版本或克隆 `https://github.com/chicogong/workdeck.git` 后运行 `make install`（macOS）。
   - 如果需要用户交互（例如系统弹窗授权或下载安装包），用一句大白话说明，不要丢一堆命令让用户自己拼。

### 第 3 步：建立工作区（根据用户第 1 步选择）

默认推荐目录为 `~/Github/.workdeck`（若用户已有习惯的工作目录如 `~/Workspace/.workdeck`，以用户习惯为准）。**如果目标目录里已经存在真实 WorkDeck 数据，严禁删除或覆盖！**

- **如果用户选了 A（仅本机使用）**：
  ```bash
  workdeck --dir ~/Github/.workdeck init
  ```
- **如果用户选了 B（多台电脑 / 团队共享）**：
  1. 先检查 `gh auth status` 是否已登录 GitHub：
     - **已登录且目录尚为空**：直接基于公开模板仓创建私有工作区仓库并克隆到本地：
       ```bash
       gh repo create my-workdeck --private --template chicogong/workdeck-workspace-template --clone
       mv my-workdeck ~/Github/.workdeck
       git -C ~/Github/.workdeck config core.hooksPath .githooks
       ```
     - **已登录且目录已有本地数据**：原地补齐模板治理文件（绝不覆盖已有记录）并推送到新建私有仓：
       ```bash
       workdeck --dir ~/Github/.workdeck sync init
       gh repo create my-workdeck --private --source ~/Github/.workdeck --remote origin --push
       ```
     - **未登录 `gh`**：先本地初始化并补齐模板骨架（`workdeck --dir ~/Github/.workdeck init && workdeck --dir ~/Github/.workdeck sync init`），然后用大白话告诉用户：「我已帮你把本地工作区和同步配置都准备好了；等你登录 GitHub 后再说一声，我帮你一键绑上云端仓库。」

### 第 4 步：按用户选择载入演示示例数据

如果用户同意先看演示示例，且工作区当前为空，由你运行：

```bash
workdeck --dir ~/Github/.workdeck examples.seed
```

> 告诉用户：这些示例数据带专用标记，熟悉界面后在大盘顶部点一下「清空示例」（或直接对我说“把示例数据删掉”）就能一键清干净，绝不会误删你的真实待办。

### 第 5 步：把当前 AI 工具接入该工作区

1. 安装随包工作流 Skill 到工作区：
   ```bash
   workdeck --dir ~/Github/.workdeck skills.install --title workspace-coordinator
   workdeck --dir ~/Github/.workdeck skills.install --title workspace-worker
   ```
2. 如果当前宿主支持 MCP（如 Cursor、Claude Desktop、Codex 等），帮用户把以下 MCP 配置写入对应配置文件（不要让用户手改 JSON）：
   ```json
   {
     "mcpServers": {
       "workdeck": {
         "command": "workdeck",
         "args": ["--dir", "/Users/<username>/Github/.workdeck", "mcp"]
       }
     }
   }
   ```
   （把路径替换为实际绝对路径。）

### 第 6 步：验证并打开 WorkDeck 界面

1. 运行一次快速体检，确认零报错：
   ```bash
   workdeck --dir ~/Github/.workdeck brief
   ```
2. 打开界面给用户看：
   - 如果已安装 `/Applications/WorkDeck.app`：`open /Applications/WorkDeck.app`；
   - 否则在后台启动网页工作台并打开浏览器：`workdeck --dir ~/Github/.workdeck open`。
3. 最后用 3 句大白话汇报结果：工作区建在哪儿了、是否已连云端同步、现在打开页面能看到什么（例如“直接告诉我你的想法或待办，我就会写进大盘里”）。
