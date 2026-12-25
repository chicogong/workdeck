# WorkDeck 结构化提交协议、协作者徽章与今日交付日志（RFC）

- 状态：`Implemented`（Go 自动提交协议 + `workdeck://` 深度链接 + macOS 品牌徽章与今日交付日志）
- 关联想法：`IDEA-9e74b64f464cd49e`

## 1. 背景与边界澄清

在多 Agent 并行协作场景下，WorkDeck 的 `.workdeck/` 自动同步仓库原先每次 `sync auto` 只生成类似 `sync: +1 todo, 2 updated` 的通用提交标题，导致两个核心痛点：

1. **GitHub / Git 历史缺乏可读性**：无法一眼看出「谁（哪个 Agent 或人）完成了什么功能、交付结论是什么、点哪里直接验收」。
2. **「今天到底迭代了什么」不够清晰可靠**：原始时间线容易被高频状态微调刷屏，缺少按**交付结果**聚合的视图和跨 Agent 的产出共性统计。

### 关键边界（零成本、不侵入业务仓库）

- **只约束 `.workdeck/` 自动同步仓库**：由 WorkDeck Go CLI (`internal/workspace/commit_protocol.go`) 在 `sync auto` 阶段自动生成结构化提交，**完全不调用 LLM（0 token 消耗，毫秒级确定性解析）**。
- **不改变业务代码仓库提交历史**：业务仓库允许高频提交、自由 commit 风格，完全不需要强制遵循本规范。

## 2. 零 Token 结构化自动提交协议（`.workdeck/`）

当 `workdeck sync auto` 检测到暂存区变更时，`buildSyncCommitMessage` 直接读取暂存 `.md` 记录的 YAML frontmatter 与最新 `history` 事件，确定性组装三段式提交消息：

### 2.1 标题行（Subject）

- 单条记录变更：`<verb>(<product>): <title> [<ID>]`
- 多条记录变更：按信号权重（`ship > verify > reopen > block > wip > task > todo > idea`）选出主事项，格式为 `<verb>(<product>): <title> (+N more)`
- 纯附件/记忆文件变更：回退到紧凑统计 `sync: +1 memory, +1 attachment`

### 2.2 正文明细与直达链接（Body）

每条变更记录输出一行摘要、一行最新结果/备注，以及双端直达链接：

```text
ship(workdeck): 升级助手简报与温和按钮风格 [TASK-e6a106396974f7e0]

Summary: sync: 1 updated

- [✓ ship] [TASK-e6a106396974f7e0] (workdeck) 升级助手简报与温和按钮风格 — @grok-bot
  > 已通过 swift test 与 make check，合并 PR 并安装最新版
  Open: workdeck://record/TASK-e6a106396974f7e0
  Web:  <remote-web-url>/blob/<branch>/tasks/TASK-e6a106396974f7e0.md
```

### 2.3 标准 Git Trailers

遵循 `git interpret-trailers` 规范，方便 `git log`、GitHub Insights 与后续分析脚本直接消费：

- `WorkDeck-Records`: 涉及的记录 ID（最多 10 个）
- `WorkDeck-Products`: 涉及的产品名（去重排序）
- `WorkDeck-Actors`: 实际执行者/提交者（去重排序）
- `WorkDeck-Reviewers`: 评审者/验收者（如有）
- `WorkDeck-Link`: 主事项直达链接（待验收为 `workdeck://verify/<ID>`，其余为 `workdeck://record/<ID>`）
- `Co-Authored-By`: 为每个参与的非人类 Agent 自动附加 `Co-Authored-By: <Display Name> <<actor>@agents.workdeck.local>`

## 3. `workdeck://` 桌面端深度链接

`macos/Info.plist` 注册自定义 URL Scheme `workdeck`，`macos/DeepLinkRouter.swift` 与 `macos/WorkDeck.swift` 处理热启动与冷启动路由：

- `workdeck://record/<ID>`：唤起 WorkDeck 并定位到指定记录详情
- `workdeck://verify/<ID>`：唤起 WorkDeck 并直接进入对应任务的待验收视图
- `workdeck://agent/<name>`：打开指定 Agent 视图
- `workdeck://product/<name>`：按产品筛选工作台
- `workdeck://board`：打开全局大盘

## 4. 统一协作者品牌徽章与今日交付日志

### 4.1 统一品牌徽章（`macos/ActorBadgeView.swift`）

为常见 AI 家族提供内置矢量几何徽章（零外网依赖、Retina 清晰、自动适配浅色/深色模式）：

- `grok` / `grok-bot` / `grok-build` → Grok 轨道斜线标
- `gemini` / `agy` → Gemini 四角星芒标
- `codex` / `codex-dev` / `codex-qa` / `openai` → Codex 六瓣几何标
- `claude` / `claude-code` → Claude 暖陶太阳芒标
- `cursor` / `opencode` / `human` / `system` → 对应专属图标
- 自定义人格名称（如 `xiaozhi`、`dot` 等）→ 确定性配色 + 双字首字母徽章

### 4.2 今日交付日志与协作者共性（`macos/ShipLogView.swift`）

嵌入全局大盘 `BoardOverview`，提供：

1. **按交付结果聚合的时间线**（支持 `今天` / `近 7 天` / `近 30 天` 与按产品单点过滤），每条记录仅展示最新可靠结果、证据标记（`checks` + `有验证证据`）与一键复制 `workdeck://` 链接。
2. **轻量原位验收/退回流**：待验收卡片支持一键 `验收` 与展开单行原因输入 `退回`。
3. **协作者产出与共性卡片**：统计每个 Agent/人类在当前窗口内的交付数、待验数、活跃数、一次通过率（`delivered / (delivered + reopen)`）、主攻产品与角色倾向标签。

## 5. 提交时机与双层触发策略（本地原子里程碑 + 远端节流推送）

为避免「定时 15 分钟把不相关改动混进同一个 commit」以及「高频编辑直接 push 触发 GitHub 429 限流」，WorkDeck 将**本地语义提交**与**远端推送**解耦：

1. **新增本地原子提交模式 `workdeck sync commit`**：仅执行暂存与结构化本地 `git commit`，不触发任何网络拉取/推送（0ms 网络等待、零 429 风险）。
2. **Tier 1 · 里程碑事件 3 秒防抖本地提交**：当桌面端完成 `accept`（验收通过）、`report`（提交交付）、`reopen`（退回）、`approve`（批准方案）或待办标记 `completed` 时，3 秒后自动触发 `sync commit`，确保每个关键交付独立成一条清晰 commit。
3. **Tier 2 · 日常编辑 90 秒静默批量提交**：随手记想法、新增待办或状态微调在停止操作 90 秒后再合并生成一条本地 commit，不打扰且不刷屏。
4. **远端 60 秒节流批量推送**：本地产生新提交且已配置远端上游时，桌面端在 60 秒节流窗口后静默执行一次 `sync auto`，将多条干净的本地里程碑提交一次性推送到 GitHub，同时完全遵守既有 429 冷却退避机制。可在「工作区设置 → 同步仓库」中随时开关。
