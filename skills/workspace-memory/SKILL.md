---
name: workspace-memory
description: Progressively read user-linked memory pointers from .workdeck/memories/links.yaml by domain and scenario, and stage newly discovered pitfalls or user corrections into _inbox.md without modifying original files.
---

按「先读索引、按域过滤、按需顺链读原件、只写待审池」的原则消费与沉淀跨工具记忆，避免上下文膨胀与跨域泄漏。

## 1. 渐进读取流程

1. **先读轻量索引**：运行 `workdeck memory list`（可加 `--target <domain>` 按域过滤），只获取链接标题、域、标签、注入模式与一句话摘要。
2. **严格按域过滤**：确定当前任务所属 `domain`（`global` / `open-source` / `personal` / `work`），禁止将 `personal` 域私密规则串入开源或企业代码仓。
3. **按 `inject_mode` 决定是否读原件**：
   - `always`：视为当前工作区基础底线。
   - `on_demand`：仅当当前任务命中 `tags` 或 `summary` 场景时，再运行 `workdeck memory show <id>` 按需读取原件。
   - `manual` / `off`：平时静默，仅当用户显式勾选或指定时读取。
4. **权威源优先级**：目标仓库当前的最新代码、`README.md`、`AGENTS.md` 与 Git 状态高于任何历史记忆；若冲突，以仓库现状为准，并向待审池提议修正。

## 2. 沉淀与安全边界

- **禁止直接改写用户原件**：不得直接修改 `links.yaml` 指向的本地文件或笔记。
- **唯一写入口（待审池）**：在验收退回、踩坑或被用户纠正时，运行 `workdeck memory propose --title "简短标题" --note "可执行经验" --target <domain> --actor <tool>` 追加到 `_inbox.md`，由用户后续审阅合入或提纯进 Skill。
- **不自动抓取外链**：对 `web_url` 类型的外链只展示标题与地址，不自动抓取注入上下文。
