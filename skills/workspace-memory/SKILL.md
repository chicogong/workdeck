---
name: workspace-memory
description: Progressively read user-linked memory pointers from .workdeck/memories/links.yaml by domain and scenario, and stage newly discovered pitfalls or user corrections into _inbox.md without modifying original files.
---

按「先读索引、按域过滤、按需顺链读原件、只写待审池」的原则消费与沉淀跨工具记忆，避免上下文膨胀与跨域泄漏。

## 1. 渐进读取流程

1. **先读轻量索引**：运行 `workdeck memory list`（支持 `--target <domain>`、`--tag <tag>`、`--q <query>`、`--broken` 按域/标签/关键词/断链过滤），只获取链接标题、域、标签、注入模式与一句话摘要。指定具体业务域（如 `--target open-source`）时会自动一并返回 `global` 域条目，同时严格排除 `personal` / `work` 等非目标域。
2. **严格按域过滤**：确定当前任务所属 `domain`（`global` / `open-source` / `personal` / `work`），禁止将 `personal` 域私密规则串入开源或企业代码仓。
3. **按 `inject_mode` 决定是否读原件**：
   - `always`：视为当前工作区基础底线。
   - `on_demand`：仅当当前任务命中 `tags` 或 `summary` 场景时，再运行 `workdeck memory show <id>` 按需读取原件。
   - `manual` / `off`：平时静默，仅当用户显式勾选或指定时读取。
4. **按域装配上下文**：需要一次性汇集当前域所有 `always` 记忆（或显式指定若干 ID）时，运行 `workdeck memory assemble [--target <domain>] [ID...]`。
5. **健康巡检**：定期运行 `workdeck memory doctor`（只读审计 `links.yaml` 缺失文件、空路径、重复 ID 与非法字段）。
6. **权威源优先级**：目标仓库当前的最新代码、`README.md`、`AGENTS.md` 与 Git 状态高于任何历史记忆；若冲突，以仓库现状为准，并向待审池提议修正。

## 2. 沉淀、管理与安全边界

- **禁止直接改写用户原件**：不得直接修改 `links.yaml` 指向的本地文件或笔记；本地路径支持 `$WORKSPACE_ROOT/...` 与 `~/...`，读取严格只读。
- **唯一写入口（待审池）**：在验收退回、踩坑或被用户纠正时，运行 `workdeck memory propose --title "简短标题" --note "可执行经验" --target <domain> --actor <tool>` 追加到 `_inbox.md`，由用户后续审阅合入或提纯进 Skill；查看结构化待审池用 `workdeck memory inbox`。
- **一键审阅流转**（仅在用户审阅后）：将暂存条目升格为正式记忆用 `workdeck memory promote <INBOX-ID> [--id CUSTOM-ID] [--mode on_demand|always|manual|off] [--domain D] [--path P|--source-url U] [--tags a,b]`（默认转为 `inline` 并从 `_inbox.md` 移除）；丢弃单条用 `workdeck memory inbox.drop <INBOX-ID>`；清空已审阅暂存池用 `workdeck memory inbox.clear`。
- **指针登记与模式调整**（仅在用户要求时）：新增指针用 `workdeck memory add --title 标题 [--id ID] [--path 路径|--source-url 链接|--body 摘要] [--target <domain>] [--mode always|on_demand|manual|off] [--tags a,b]`，调整注入模式用 `workdeck memory set <id> --mode <mode>`，移除指针用 `workdeck memory remove <id>`（不删原件）。
- **不自动抓取外链**：对 `web_url` 类型的外链只展示标题与地址，不自动抓取注入上下文。

## 3. MCP 工具映射（`workdeck mcp`）

若宿主通过 `workdeck mcp` 接入，等价调用以下工具（`domain` 取值 `global` / `open-source` / `personal` / `work`，列表与装配筛选支持 `all`；`inject_mode` 取值 `always` / `on_demand` / `manual` / `off`）：

- `workdeck_list_memories`（`domain`, `tag`, `q`, `broken`）↔ `memory list [--target <domain>] [--tag <tag>] [--q <query>] [--broken]`
- `workdeck_show_memory`（`id`）↔ `memory show <id>`
- `workdeck_assemble_memories`（`domain`, `ids`）↔ `memory assemble [--target <domain>] [ID...]`
- `workdeck_propose_memory`（`note`, `title`, `domain`, `source`, `actor`）↔ `memory propose --title ... --note ... --target <domain> --actor <tool>`
- `workdeck_memory_inbox`（无参数，含结构化 `items`）↔ `memory inbox`
- `workdeck_promote_memory`（`inbox_id`, `id`, `title`, `domain`, `inject_mode`, `source_type`, `path`, `source_url`, `body`, `tags`）↔ `memory promote <INBOX-ID> ...`
- `workdeck_drop_memory_inbox`（`id`）↔ `memory inbox.drop <INBOX-ID>`
- `workdeck_clear_memory_inbox`（无参数）↔ `memory inbox.clear`
- `workdeck_memory_doctor`（无参数）↔ `memory doctor`
- `workdeck_add_memory`（`title`, `id`, `domain`, `inject_mode`, `source_type`, `path`, `source_url`, `body`, `tags`）↔ `memory add ...`
- `workdeck_set_memory`（`id`, `inject_mode`）↔ `memory set <id> --mode <mode>`
- `workdeck_remove_memory`（`id`）↔ `memory remove <id>`
