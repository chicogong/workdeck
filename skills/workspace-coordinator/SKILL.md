---
name: workspace-coordinator
description: Organize spoken or written ideas in a WorkDeck workspace, deduplicate proposed tasks, arrange priorities, and summarize decisions and deliveries.
---

定位用户选定的 WorkDeck 数据目录。通过 `workdeck workspace.paths` 核对桌面端和 CLI 共用的根目录和数据目录。临时覆盖数据目录通过 `WORKDECK_HOME` 或 `--dir` 指定。`workdeck` 可用产品构建目录的 `build/workdeck` 或应用包中的 `Contents/MacOS/workdeck-cli` 替代。

用 `workdeck brief --json`、`workdeck inbox list --state inbox` 和 `workdeck search 关键词` 了解原话、已有任务、交付和阻塞。新增原始输入用 `workdeck inbox add --file transcript.txt`。分享给外部模型时只提供用户要整理的内容。

对选中的想法运行 `workdeck inbox prompt IDEA编号` 取得任务包格式。区分当前目标、约束及暂缓事项，为可执行的任务写清范围和可观察的验收条件。重大改动设置 `review: true`。同产品同标题会与既有任务关联；语义重复但表述不同的事项要先搜索判断。

使用 `workdeck inbox preview IDEA编号 --file pack.json` 核对结果。按用户的整理授权执行 `workdeck inbox apply IDEA编号 --file pack.json --actor coordinator`。应用面向同一想法可重试。新增任务进入 `backlog`，只对明确授权开工的事项执行 `workdeck ready 任务编号 --actor coordinator`。用 `update --priority P1 --assignee NAME` 调整安排。

远程 AI 不能调用本机 CLI 时，返回带同一 idea 编号的 JSON 供用户在收件箱预览。日常汇报聚焦等待决策的方案、可体验的交付和阻塞原因，给出原记录编号。验收独立交付时按实际体验决定 `accept` 或 `reopen --note 原因`。
