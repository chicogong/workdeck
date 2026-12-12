# WorkDeck 开源极简架构与工作区模板方案

> 状态：已定稿，按 Step 1 → Step 3 落地
> 核心原则：**2 个概念、零命令行上手、1 人与多人共享同一套工作区模型**

## 1. 极简产品心智（只保留 2 个核心载体）

WorkDeck 不做复杂的「个人版 / 团队版 / 开源版」区分。**1 个人带着几个 AI Agent 本质上就是一个团队**；再多加 1 个或几个人类协作者，只是在同一个工作区里多了几个 `actor`，共享同一套进展、待办、想法与交付记录。

| 载体 | 定位 | 演进方式 |
| :--- | :--- | :--- |
| **WorkDeck（工具本体）** | `chicogong/workdeck`：CLI、MCP Server、Web 大盘/工作台、macOS 原生 App | 通过 npm / Mac App 独立升级，不触碰用户数据 |
| **工作区（Workspace）** | 一个存放进展、待办（`todos/`）、想法（`inbox/`）、任务（`tasks/`）和截图（`attachments/`）的标准目录；可选绑定任意 Git 仓库实现多设备与多人共享 | 通过公开模板仓 `chicogong/workdeck-workspace-template` 一键派生，或通过 `workdeck sync init` 原地补齐治理文件 |

如果用户同时想管两套互不干扰的事（例如「团队主项目」和「其他实验项目」），直接**切换工作区目录**即可，无需在数据模型里硬拆多种模式。

## 2. 零门槛安装：把安装交给用户的 AI

普通用户不需要懂 `git clone`、`core.hooksPath` 或 `mcpServers` JSON。WorkDeck 提供两条并行的上手路径，默认优先推荐第 1 条：

1. **AI 自动代装（默认推荐，用户零命令）**：
   - 用户只需从 `README.md` 顶部复制 3 行指令发给自己常用的 AI（Cursor / Claude Code / Codex / Gemini / OpenCode）；
   - AI 读取仓库根目录的 [`INSTALL_BY_AI.md`](../INSTALL_BY_AI.md)，全程用大白话确认 2 个问题（本机用还是多端/团队共享？是否先放入示例数据方便体验？），自动完成安装、建仓/初始化、接入 MCP/Skill 与打开界面。
2. **手动模板派生 / 原地升级（给习惯命令行的开发者）**：
   - **从零建共享工作区**：在 GitHub 点 `chicogong/workdeck-workspace-template` 的 **Use this template** → `git clone` → 打开 WorkDeck；
   - **已有本地目录原地升级**：运行 `workdeck sync init`，在不覆盖任何已有记录的前提下补齐 `.gitignore`、`AGENTS.md`、`.githooks/pre-push` 与 `.github/` 骨架，并自动启用零成本本地 `pre-push` 校验。

## 3. 工作区模板结构（1 人与团队共用同一份）

```text
workdeck-workspace-template/
├── workdeck.version                    # 协议版本标记（WorkDeck/1）
├── .gitignore                          # 严格隔离本机运行态、锁文件与缓存
├── AGENTS.md                           # 人类与多 AI 协作者统一写入与附件护栏契约
├── README.md                           # 简明上手说明
├── .githooks/pre-push                  # 零成本本机推送前校验（拦截脏文件与损坏记录）
├── .agents/skills/workdeck-todo/       # Agent 自动发现的随仓 Skill
├── inbox/.gitkeep                      # 原始想法与外部建议（kind: suggestion）
├── todos/.gitkeep                      # 共享待办与进展
├── tasks/.gitkeep                      # 派工任务、方案、交付证据与验收步骤
├── catalog/.gitkeep                    # 产品档案、资源与 Agent 记录
├── attachments/.gitkeep                # 验收截图（自动同步内置 5 MiB 与禁视频护栏）
└── .github/                            # 用 GitHub 时自动生效，不用 GitHub 也不碍事
    ├── ISSUE_TEMPLATE/quick-capture.yml
    └── workflows/
        ├── validate.yml                # 仅 PR 与手动触发（日常本地推送 0 Actions 消耗）
        └── issue-to-workdeck.yml       # 手机 GitHub App 离线提单自动入库
```

## 4. 可一键清空的演示示例（新手友好 & 录屏即用）

空白工作区对新用户和产品演示视频都不够直观。WorkDeck 内置一组安全的演示示例数据：

- **命令与界面入口**：`workdeck examples.seed`（载入示例）与 `workdeck examples.clear`（清空示例），大盘视图在检测到示例数据时直接展示「一键清空示例」按钮，空工作区则展示「载入演示示例」。
- **100% 不误伤真实数据**：示例记录全部采用确定性合法 16 位十六进制 ID（`000000000000e001`–`000000000000e008`），幂等写入、精准清理，绝不会删除用户自己创建的任何记录。
- **开箱即见完整协作场景**：包含虚拟产品「星云笔记」的进行中任务、待验收交付（附完整证据与体验步骤）、需拍板决策、多条带「新」标记的待办，以及来自不同 AI 的想法与建议。

## 5. 应用内小白友好体验

- **内嵌 1 页纸指南（`docs/guide.md`）**：直接嵌入网页端与桌面端，讲清 3 个概念与 4 步日常用法，并内置「一键复制：让 AI 接入当前工作区」按钮。
- **白话同步引导**：未绑定 Git 远端时显示「当前仅本机保存」+「原地开启同步 / 复制给 AI 帮我配」，同步过程展示三段式进度条与操作明细。
- **工作区切换**：支持随时切换本地或团队共享工作区目录，互不干扰。
