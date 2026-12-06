---
name: workspace-worker
description: Claim authorized WorkDeck tasks, submit plans and progress, and deliver evidence and hands-on verification steps for review.
---

使用稳定的 Agent 名称和指定的 WorkDeck 数据目录。使用 `workdeck`，或产品仓 `build/workdeck`、应用包 `Contents/MacOS/workdeck-cli`。自定义数据目录使用 `WORKDECK_HOME` 或 `--dir`。

1. 运行 `workdeck next --actor NAME`。默认按优先级列出可领取任务；有空闲工作授权时加 `--idle` 纳入 P4。队列为空即可结束。所有并行执行者使用同一数据目录。
2. 运行 `workdeck claim 任务编号 --actor NAME`。领取失败说明任务可能已被取走，重新查询。用 `show 任务编号` 阅读任务要求、来源和验收项，按涉及仓库的实际说明开展工作。
3. `review` 为真且 `approved` 为假时，使用 `plan 任务编号 --actor NAME --file plan.md` 提交方案并停止该任务。批准后在新的领取轮次继续。用 `progress --note 进展` 报告里程碑，`block --note 原因` 登记阻塞，或 `release` 交还任务。这些命令都带任务编号和 `--actor NAME`。
4. 逐项核验后运行 `check 任务编号 --index 1 --actor NAME`（序号从 1 开始）。用 `report 任务编号 --actor NAME --note 结果 --evidence 实测证据 --steps 体验步骤 --issues 遗留问题` 提交。步骤中给出真实入口、操作与预期现象。提交后任务进入 `verify`。
5. 独立验收任务带 `target` 及该次交付的内容与体验步骤。亲自验证后报告观察结果，由授权验收人决定原任务。操作人名称用于协作归属；沿用现有工作区的授权边界。

宿主支持定时执行且用户已设定检查周期时，可以从第 1 步开始运行一次。
