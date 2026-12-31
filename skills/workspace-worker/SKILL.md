---
name: workspace-worker
description: Claim authorized WorkDeck tasks, submit plans and progress, and deliver evidence and hands-on verification steps for review.
---

使用稳定的 Agent 名称和指定的 WorkDeck 数据目录。使用 `workdeck`，完整交接流程见 `workdeck workflow`。自定义数据目录使用 `WORKDECK_HOME` 或 `--dir`。

1. 宿主每次触发时运行一次 `workdeck poll --actor NAME`。同一宿主使用稳定名称和数据目录，工作区位置可从 `workdeck workspace.paths` 查看。有空闲工作授权时加 `--idle` 纳入 P4。前置依赖（`depends_on`）未完成的任务会自动跳过；领取带依赖的任务时返回结果附带已完成前置任务的 `upstream` 交付摘要，直接用于上下文接力。
2. 只在 `status` 为 `claimed` 时执行返回的 `task`。共享仓还要核对 `confirmed=true`。遇到 `pending_claim` 时保留记录 ID、主机和申请号并停止。若需提案，按仓库规则走 PR，合入后用原主机和 `--request-id` 核对。`idle` 或 `busy` 时立即结束本轮。用 `show 任务编号 --format md`（终端直接运行默认渲染可读卡片）阅读原要求、来源、前置依赖和验收项，按目标仓库说明工作。手动检查队列可用 `next --actor NAME --format md`，手动开工前须成功 `claim 任务编号 --actor NAME`。若宿主通过 `workdeck mcp` 接入，等价使用 `workdeck_next`、`workdeck_claim`、`workdeck_plan`、`workdeck_check`、`workdeck_report`、`workdeck_block`。
3. `review` 为真且 `approved` 为假时，使用 `plan 任务编号 --actor NAME --file plan.md` 提交方案并停止该任务。批准后在新的领取轮次继续。用 `progress --note 进展` 报告里程碑；遇到技术阻塞用 `block --note 原因`，需要人拍板决策时加 `--need-decision` 置顶提醒；无法继续时用 `release` 交还任务。这些命令都带任务编号和 `--actor NAME`。
4. 逐项核验后运行 `check 任务编号 --index 1 --actor NAME`（序号从 1 开始）。用 `report 任务编号 --actor NAME --note 结果 --evidence 实测证据 --steps 体验步骤 --issues 遗留问题` 提交。步骤中给出真实入口（URL、端口、PR 或相对文档路径）、操作与预期现象，客户端会自动提取为「一键体验入口」。独立验收项提交后进入 `verify`，免验收项直接完成。
5. 独立验收任务带 `target` 及该次交付的内容与体验步骤。亲自验证后报告观察结果，由授权验收人决定原任务。操作人名称用于协作归属；沿用现有工作区的授权边界。
6. 若工作区包含周期性任务模板（`schedules/SCHED-*.md`），可先运行 `workdeck schedule list --due` 或 `workdeck schedule tick --host TAG --dry-run`（或调用 MCP `workdeck_list_schedules` / `workdeck_tick_schedules`）确保到期周期任务已实例化为 `TODO-*` / `TASK-*`；完成后按常规 `todo set --state completed` 或 `report`/`accept` 闭环，`after_completion` 类型的下次周期会自动顺延。
