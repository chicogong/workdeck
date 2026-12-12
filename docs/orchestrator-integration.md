# 编排器集成指南（T3 Code / Orca / MCP）

WorkDeck 定位为**本地优先的多 Agent 事实源、跨项目大盘与验收门禁**；而 **T3 Code**、**Orca** 这类新一代 Agent 编排器擅长**多 `git worktree` 并行编码与终端/沙箱调度**。两者互补而非替代：

```
你（手机 / 聊天 / 终端 / GitHub Issue）
        │  随时写入想法与任务
        ▼
┌───────────────────────────────────────────┐
│  WorkDeck（本地 Markdown + Git + 全局大盘） │  ← 事实源 / 优先级 / 依赖图 / 验收门禁
└────────────────────┬──────────────────────┘
                     │  workdeck mcp / CLI（原子领取 + 上下文接力）
        ┌────────────┴────────────┐
        ▼                         ▼
┌──────────────────┐      ┌──────────────────┐
│     T3 Code      │      │       Orca       │  ← 隔离 git worktree 并行编码工厂
│  Codex / Claude  │      │  Orca CLI / Bots │
│  OpenCode / ...  │      │  Worktree / Cron │
└──────────────────┘      └──────────────────┘
        │                         │
        └────────────┬────────────┘
                     ▼
        workdeck report（结果 + 证据 + 体验步骤）
                     │
                     ▼
       回到 WorkDeck 全局大盘：人工或 Computer Use Agent 验收
```

## 1. 接入 T3 Code（Pull 模式，现已可用）

T3 Code 是基于本机 CLI 的多 Agent 编排控制台（支持 Codex、Claude Code、OpenCode、Cursor 等，每个线程自带独立 `git worktree`），并原生支持 MCP 工具接入。

1. 在 T3 Code 中打开 **Settings → Tools（MCP Servers）**，新增一条本地 stdio MCP 服务：
   - **Command**：`workdeck`
   - **Args**：`["mcp"]`
2. 在 T3 Code 里新建线程或 Agent 模板时，附上 WorkDeck 的执行者约定（也可直接运行 `workdeck skills.show --title workspace-worker` 复制给它）：
   - 先调用 `workdeck_next` 或 `workdeck_claim` 原子领取一个已开放（`ready`）任务，自动获取前置任务的 `upstream` 交付摘要；
   - 在 T3 Code 分配的独立 `git worktree` 中完成开发、测试与截图；
   - 完成后调用 `workdeck_check` 勾选验收清单，再调用 `workdeck_report` 提交结果、证据和可点击的体验步骤（PR / 本地预览地址 / 文档路径）。
3. 回到 WorkDeck 的 **全局大盘** 或 **待我确认**，即可看到 T3 Code 交付的成果与一键体验入口，确认无误后一键验收通过。

## 2. 接入 Orca（Pull 模式 + 自动定时巡检，现已可用）

Orca 是面向并行 Agent 开发的 ADE（Agent Development Environment），核心能力是隔离 `git worktree`、`Orca CLI` 与支持定时/事件触发的 `Orca Bots`。

1. **MCP 接入**：在 Orca 的 MCP 配置中注册 `workdeck mcp`（stdio 模式，无需端口与 Token）。
2. **Orca Bot 自动领单闭环**：
   - 在 Orca Bot 的规则文档（如 `SOUL.md` / 定时任务指令）中写入：
     ```text
     每隔 10 分钟运行 `workdeck poll --actor orca`。
     - 若返回 idle 或 busy，直接结束本轮。
     - 若返回 claimed，使用 Orca CLI 为对应仓库拉起独立 git worktree，按任务验收标准完成实现与验证。
     - 完成后运行 `workdeck report <TASK_ID> --actor orca --note "..." --evidence "..." --steps "..."` 交付到 WorkDeck 等待验收。
     ```
3. **Computer Use 闭环验收**：交付进入 WorkDeck 的 `verify` 状态后，你既可以亲自在桌面端验收，也可以把体验步骤交给具备 Computer Use 能力的桌面 Agent（或 Orca 浏览器/桌面能力）跑一遍 UI 走查，有问题直接退回队列。

## 3. Push 模式一键派工（v1.1 现已可用）

在已验证稳定的 Pull 模式基础上，`v1.1` 已补齐 **Push 模式一键派工**：

- 在 WorkDeck macOS 任务详情的「派发编排」菜单（及 Web/macOS 执行团队宿主选择器）中，新增 **「派发到 Orca Worktree」** 与 **「在 T3 Code 新建线程」** 快捷入口；
- CLI 亦支持 `workdeck agent.draft --actor orca --state orca <TASK_ID>` 或 `--state t3code`，自动把 `TASK_ID`、验收清单与上游交付摘要打包进隔离 worktree 启动指令并复制到剪贴板，做到「大盘一键派单 → 编排器并行开干 → 大盘统一验收」。
