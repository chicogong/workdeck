# WorkDeck V3 设计方案：WorkDeck Bot、三概念边界与 Workflow 流水线

> 状态：V3 方案定稿（2026-12-09），V3.1 实施中
> 前置演进：`docs/product-roadmap-v2.md`（V2 Phase A、Go 标准分层重构、Phase B 已合入 `develop`）

## 0. 核心哲学：AI 管流转，人看水位、下指令、做验收

WorkDeck 是面向「一人多产品 × 多 AI 工具 × 轻量远程协作」的**本地优先研发指挥台**。它与传统看板/工单软件的根本区别在于操作主体：

- **前期 90% 的维护工作由主 Agent 自动完成**：拆解口语想法、排优先级、流转状态、清理僵尸条目、催进度，全部由主 Agent 和执行 Agent 通过 MCP 自动落盘。
- **人几乎不需要手工维护 App**：只需三件事——**看一眼 Workflow 水位、对主 Agent 说一句指令、在关键节点拍板或体验勾销**。
- **绝不做低配 IDE**：不内嵌多 Worker 终端刷屏日志，不做重型代码 Diff 编辑器；深入看代码一键跳 Cursor / 终端 / GitHub PR。

## 1. 三概念一刀切清（5 秒看懂）

为了让任何人打开 WorkDeck 都零学习成本，不再按“大小”区分概念，而是按 **「谁来做」** 划分：

| 概念 | 一句话定义 | 谁操作 | 是否走流转 |
| :--- | :--- | :--- | :--- |
| **收集箱（Inbox）** | 随口说的想法、手机提的 Issue、还没想清楚的念头 | 人扔进来，主 Agent 负责梳理、分流与清理 | 否（统一入口） |
| **待办（TODO）** | **人自己动手**的轻量事项（买域名、回邮件、开会） | 人勾掉（或让 Bot 代记/代清） | 否（就叫待办，不叫需求） |
| **任务单（Tasks）** | **交给 AI 执行并交付**的工作（标签区分 `需求` / `Bug` / `决策`） | AI 自动流转状态，人负责关键评审与体验勾销 | 是（完整 Workflow） |

> 一句话记忆：**随口说的进「收集箱」；你自己动手勾的叫「待办」；交给 AI 干完来验收的叫「任务单」。**

## 2. 主 Agent（默认 `WorkDeck Bot`，可自定义）与多引擎/多总管架构

### 命名与连接现成工具
- 默认名称：**`WorkDeck Bot`**，用户可在界面设置里自定义为任意名称（持久化在工作区 `coordinator-name`）。
- 直接连接现成 Agent 工具，不造轮子：
  - **通用 ACP 客户端（`ACPSession`）**：泛化现有 `OpenCodeSession`，一套协议接入 OpenCode、Gemini CLI、Claude Code（ACP adapter）、CodeBuddy（ACP）等任意支持 ACP v1 的工具；
  - **Codex 原生会话（`CodexSession`）**：保留现有 `codex app-server` 接入与桌面端跳转；
  - **MCP 统一工具面（`workdeck mcp`）**：ChatGPT / Cursor / 任意外部 Agent 均可通过 14 个 MCP 工具读写同一工作台。

### 多主 Agent 怎么维护而不打架
1. **无状态 Bot + 唯一权威磁盘状态**：所有状态都在 `.workdeck` 仓库（受 `flock` 锁 + `revision` 乐观并发保护），任何 Bot 冲突写入都会收到版本过期错误并重读，绝不静默覆盖。
2. **默认模式：单总管 + 多引擎热切**（推荐 90% 场景）：界面只展示一个 `WorkDeck Bot`，顶部下拉随时切换底层引擎（如规划用 Claude/ChatGPT、查代码用 Codex、省成本用 OpenCode），换引擎不丢工作台上下文。
3. **进阶模式：多总管按边界分工**：如需同时运行多个主 Agent，按 `scope` 划清边界（例如按 `product` 分仓管理，或 `Planner Bot` 管拆单清理、`Reviewer Bot` 管交付预审），避免两个总管争抢修改同一批任务。

## 3. 精简需求单模型、分级评审与上下文接力

### 反 Jira 精简字段（100% 向下兼容旧 Markdown）

| 层级 | 字段 | 说明 |
| :--- | :--- | :--- |
| **卡片显性 4 要素** | `product`、`priority`（P0–P3）、`kind`（`feature` / `bug` / `chore` / `decision`）、`review`（免审直干 / 先审方案） | 主视觉只留 4 项，杜绝大厂工单表单噪音 |
| **动态责任状态** | `assignee` / `owner`（执行 Agent）、`reviewer`（可选交叉审查 Agent 或人） | 只展示「谁在干」和「卡在谁手里」 |
| **后台自动元数据**（`omitempty`） | `reporter`（提报人）、`source_channel`（`desktop` / `voice` / `github-issue` / `cli` / `mcp` / `agent`）、`verifier`（默认本人）、`issue_url`、`need_decision` | 自动写入 frontmatter，不占卡片视觉与手填成本 |

### 分级评审与 `claim` 上下文接力
- **分级评审**：简单 `bug` / 小改动默认 `review: false` 直接进 `ready` 开干；关键或跨模块 `feature` 默认 `review: true`，先出 3–5 行方案确认再动工，防止并发 Review 爆炸。
- **`depends_on` 上下文接力**：Worker 调用 `workdeck_claim` 领取带 `depends_on` 的任务时，返回体保留完整 `Record` 字段的同时附带 `upstream` 摘要列表（每个已完成前置任务的 `id`、`title`、`product`、`report`、`evidence`、`url`、`doc`），上游交付直接成为下游开工简报。

## 4. Workflow 流水线 UI 与双节奏提醒

采用 **顶部 5 段 Workflow 流水线 + 中间焦点台 + 右侧轻量 `WorkDeck Bot` 对话框**，替代传统手工拖拽看板：

1. **顶部 5 段流水线（可点击过滤）**：`收集` → `规划/待审` → `AI 执行中` → `待我验收/拍板` → `已完成`，打开 3 秒看清产线全局水位。
2. **中间焦点台**：上半区集中「待我拍板 / 待我体验」卡片（带一键 PR/预览入口与通过/退回按钮）；下半区只读展示 AI 正在跑和排队中的产线进度与依赖状态。
3. **右侧轻量 `WorkDeck Bot` 对话框**：支持语音/文字自然语言下指令（整理收集箱、拆单派工、改优先级、清理过期项），并在对话流里渲染结构化确认卡防口误。
4. **双节奏提醒**：
   - **阻塞 / 缺资源 / 待拍板（`need_decision` / `blocked`）或关键方案待审（`review`）**：即时弹窗通知，30 秒解阻；
   - **完工待体验（`verify`）**：静默攒批在角标里，午休或收工统一 10 分钟体验勾销。

## 5. 多人协作与手机/远程提需求（单向权威架构）

- **`.workdeck` 私有 Git 仓 = 唯一真相源**，不做脆弱的双向同步。
- **手机（GitHub App）或外部协作者**直接开带模板的 GitHub Issue（无需安装 WorkDeck）→ GitHub Actions 自动落盘进 `.workdeck` 并写入 `reporter`、`source_channel: github-issue`、`issue_url`。
- WorkDeck 详情页只读拉取 Issue 评论与 PR 状态/预览链接；当你验收勾掉 `done` 时，WorkDeck **单向**往原 Issue 回写进度评论并关闭 Issue。

## 6. 分阶段落地计划

| 阶段 | 核心交付 | 状态 |
| :--- | :--- | :--- |
| **V3.1 协议与通用 ACP 底座** | Go `Record` + CLI + MCP + Server + Swift 补齐可选字段（`kind`、`reporter`、`source_channel`、`reviewer`、`verifier`、`issue_url`、`need_decision`）；`claim` 附带 `upstream` 前置交付摘要；`OpenCodeSession` 泛化为通用 `ACPSession`（支持 OpenCode / Gemini CLI / Claude Code ACP / CodeBuddy ACP + Codex 热切 + 自定义 Bot 名称） | 进行中（`feat/v3-1-protocol-and-acp`） |
| **V3.2 Workflow 流水线 UI 与 Bot 确认卡** | 顶部 5 段 Workflow 流水线 + 焦点验收/决策区 + 对话流结构化确认卡 + 双节奏提醒（阻塞/决策弹窗、验收静默角标） | 待启动 |
| **V3.3 远程协作与收口** | `~/Github/.workdeck` 迁私有模板仓；GitHub Issue 模板 + Actions 自动导入 + `done` 单向回写；`⌘K`/`⌘R`、菜单栏常驻与轻量周度复盘 | 待启动 |
