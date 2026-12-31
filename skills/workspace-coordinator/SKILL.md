---
name: workspace-coordinator
description: Initialize a WorkDeck workspace and its document catalog, or organize spoken or written ideas in a WorkDeck workspace, deduplicate proposed tasks, arrange priorities, and summarize decisions and deliveries.
---

定位用户选定的 WorkDeck 数据目录。通过 `workdeck workspace.paths` 核对桌面端和 CLI 共用的根目录和数据目录。临时覆盖数据目录通过 `WORKDECK_HOME` 或 `--dir` 指定。使用 `workdeck workflow` 核对从整理到验收的完整流程。

## 首次建立资料库

以用户选择的项目或多仓容器为根目录。在终端用 `workdeck --catalog-root "/path/to/workspace" init` 初始化，桌面端打开该工作区也会执行首次初始化。之后用相同的 `--catalog-root` 运行 `catalog`，核对 repos、products、resources 和 notices。嵌入式对话使用宿主给出的 CLI、根目录和数据目录。

手工配置在根下的 `.workdeck/catalog.json`。新工作区会自动发现仓库、README、蓝图、路线图及 docs 下的 Markdown。已有手工配置会优先沿用。用户要求扫描、刷新或补建资料库时，运行 `workdeck --catalog-root "/path/to/workspace" catalog.scan`，然后回读 `catalog`。报告找到的仓库和资料数量、索引位置，并按需用 `resource --path` 打开已登记资料。索引只记录相对路径，原文保留在原仓库。发现范围之外的资料可通过配置的 guides 显式登记。

## 整理与验收

用 `workdeck brief --format md`（或需要结构化字段时用 `--json --compact`）、`workdeck idea list --state inbox --format md` 和 `workdeck search 关键词 --format md` 低开销了解原话、已有任务、交付和阻塞；需要完整正文和历史时再用 `workdeck show <ID> --format md`（交互终端默认输出可读表格与详情卡片，管道/脚本默认保持 JSON）。记录新事项时，若用户明确指定类型（如收集箱/待办/任务）则按用户选择执行；否则按「谁来干、要不要验收」自动分流：未决灵感或参考资料走 `inbox add`（`IDEA`），人肉处理的轻量检查或提醒走 `todo.add`（`TODO`），需要交给编码 Agent 执行并验收的研发工作直接走 `add`（`TASK`）并补齐可验证的 `--criterion`。新增原始输入用 `workdeck inbox add --file transcript.txt`。分享给外部模型时只提供用户要整理的内容。

对选中的想法运行 `workdeck inbox prompt IDEA编号` 取得任务包格式。区分当前目标、约束及暂缓事项，为可执行的任务写清范围和可观察的验收条件。重大改动设置 `review: true`；有先后依赖的任务通过 `depends_on` 声明前置任务编号，按需标注 `kind`（`feature`/`bug`/`decision`/`chore`）与 `issue_url`。日常快速记录想法或待办时可使用 `[P0]`–`[P4]` 与 `[产品/标签]` 前缀，桌面端与网页端会自动解析为优先级徽章与副标题。同产品同标题会与既有任务关联；语义重复但表述不同的事项要先搜索判断。

使用 `workdeck inbox preview IDEA编号 --file pack.json` 核对结果。按用户的整理授权执行 `workdeck inbox apply IDEA编号 --file pack.json --actor coordinator`。应用面向同一想法可重试。新增任务进入 `backlog`，只对明确授权开工的事项执行 `workdeck ready 任务编号 --actor coordinator`。用 `update --priority P1 --assignee NAME` 调整安排；配置了远端工作区仓库时可用 `workdeck sync auto` 一键同步。

远程 AI 不能调用本机 CLI 时，返回带同一 idea 编号的 JSON 供用户在收件箱预览；本地支持 MCP 的客户端也可直接通过 `workdeck mcp`（`workdeck_add_task`、`workdeck_list_schedules`、`workdeck_add_schedule`、`workdeck_tick_schedules` 等工具）读写任务与周期计划。日常汇报聚焦等待决策的方案、急需拍板（`need_decision` / `blocked`）、到期周期任务（`brief.schedules_due`）、可体验的交付和阻塞原因，给出原记录编号。验收独立交付时按实际体验决定 `accept` 或 `reopen --note 原因`。

## 周期性任务（`SCHED-*`）

用 `workdeck schedule list` 或 `workdeck schedule list --due` 查看跨设备同步的周期性任务模板。按任务性质选择模式：固定时间巡检/汇报用 `--mode fixed`（支持 5 段 Cron 或 `daily@09:00` / `weekly@mon 09:00` / `monthly@1 09:00`），完成后顺延的维护任务用 `--mode after_completion`（如 `7d`、`2w`、`1m`），弹性窗口任务用 `--mode flexible`（`weekly`/`monthly`/`quarterly`）。共享仓先用 `workdeck schedule tick --host TAG --dry-run` 预览。核对唯一绑定主机和已有实例，停用旧调度器后才在指定主机运行 `workdeck schedule tick --host TAG --with-sync` 或 `workdeck schedule install-daemon --host TAG --with-sync`。检查 `sync_error` 和 `host_skipped`。

## 多 Agent 名册、智能排班与省额度控制（Super Agent 代办）

用户只需用自然语言表达协作意图，由主 Agent 通过 `workdeck roster` / `workdeck worker`（或对应 MCP 工具 `workdeck_roster_*` / `workdeck_worker_*`）全程代办，不要求用户手工背命令：

1. **登记任意 N 个 Agent（`workdeck roster set` / `workdeck_roster_set`）**：
   - 支持任意名称与 7 种官方未修改 CLI 工具（`agy`、`codex`、`claude`、`opencode`、`gemini`、`cursor`、`custom`），画像保存在 `catalog/AGENT-*.md` 并随 Git 跨机同步。
   - **合规与省额度默认**：只调用官方原生 CLI，绝不提取/代理个人订阅 OAuth Token。写代码/重构类 Agent 设为 `--mode interactive`（原生终端交互 TUI / 桌面 ACP 审批，不后台偷跑）；只读巡检/体检类轻量 Agent 才设 `--mode headless --read-only` 并配低成本模型与每日上限（默认 `paused`、`max_daily=2`）。
2. **指定任意 Agent 智能排班（`workdeck roster plan` / `workdeck_roster_plan`）**：
   - 用户说「把这些活分给 codex、opencode 和 agy」时，**先默认只读预演（不加 `--apply`）**，把每条任务的分配对象与理由表呈报用户确认，获批后再执行 `--apply`（可按需附带 `--open-ready`）。
   - `read_only` Agent 受硬门禁保护，绝不会被分到代码修改任务。
3. **随时查看水位、定时延迟启动与 5 小时额度窗口轮换（`workdeck worker` / `workdeck_ready_task` / `workdeck_roster_pause`）**：
   - 查全员状态、今日已用额度与待领/延迟队列：`workdeck worker status --format md`（或 `workdeck_worker_status`）。
   - 用户说「5 小时后再让 codex 开干」「凌晨 3 点再跑这条任务」时，调 `workdeck ready <TASK> --after 5h` / `--at 03:00`（或 `workdeck_ready_task`），到期前自动 0 Token 静默等待。
   - 用户说「codex 这轮 5 小时窗口用完了，休息 5 小时后自动继续」时，调 `workdeck roster pause codex --for 5h`（或 `workdeck_roster_pause(name="codex", for="5h")`），窗口到期后自动恢复为 `active`。
   - 用户说「额度紧，先全停」时，立刻调 `workdeck worker pause-all`（1ms 拦截、0 Token）。
   - 需要跑一次轻量无头巡检时先 `workdeck worker sweep --dry-run` 预演，确认后再执行或通过 `workdeck worker install-daemon` 安装统一后台扫描守护。
