# WorkDeck 助手与 AI 参谋简报（Triage Engine）纯 BYOA 架构设计

- **状态**：Implemented（已落地并端到端实测通过）
- **关联分支**：`feat/triage-desk-redesign`
- **关联任务**：`TASK-20fd88816829bec8`
- **更新日期**：2026-12-25

## 1. 背景与定位演进

在早期 macOS 客户端实现中，`CoordinatorChat` 承担了全部助手能力，存在进程强耦合、多轮工具探索慢、以及同步阻塞 UI 等问题。同时，日常真正稀缺的不是「人去手动整理 100 条碎想法」，而是**替人把注意力省下来**：

1. **只暴露需要人拍板和重点关注的高信号事项**（P0/P1 主线、对外发布、阻塞滞留）；
2. **主动暴露隐蔽风险**（同产品多任务堵塞、长期未动）；
3. **把低风险常规交付自动分流给其他 Agent 交叉代审**（严格防止同人自审）。

## 2. 设计原则（4 条硬约束）

1. **100% 纯 BYOA（默认 OpenCode）**：复用本机已登录的 `opencode`（或 `claude` / `codex` / 直连 OpenAI-Compatible API），无需 WorkDeck 托管密钥。
2. **建议与写入彻底分离**：Tier 1 模型只输出结构化 JSON，禁止调用工具或写入文件；用户点选操作后由 Swift 调用 `workdeck-cli` 确定性落库。
3. **紧凑快照一次喂饱**：从内存 `WorkspaceModel` 按优先级裁剪 ≤ 35 条活跃任务与待办快照，单轮直出，不阻塞主 UI。
4. **0ms 本地缓存 + 零会话污染**：提案持久化在 `.workdeck/.runtime/triage-cache.json`，打开「助手」秒开；调用 OpenCode 时强制 `--archived`，不污染日常会话列表。

## 3. 三层架构与 OpenCode 主通道

| 层级 | 模块 | 耗时与状态 | 实现方式 |
| --- | --- | --- | --- |
| **Tier 0** | 卡点雷达（本地确定性扫描） | 0ms 同步，永不阻塞 | 直读内存 `WorkspaceModel`（告警、受阻、待验收、待审方案、超 24h） |
| **Tier 1** | AI 参谋简报（`TriageEngine.swift`） | 0ms 读缓存；刷新后台异步 | 默认走 `opencode run --archived --format default`（`NO_COLOR=1` + ANSI 清洗）；支持 `claude -p` / `codex exec` / `openai_compatible` |
| **Tier 2** | 深度对话（`CoordinatorChat`） | 按需唤醒，独立 Tab | 保留现有 ACP / Codex 长会话，与 Tier 1 物理隔离，互不抢锁 |

> **OpenCode v2.4.3 兼容说明**：部分第三方 Provider（如 SiliconFlow DeepSeek）在 `--format json` 模式下会丢弃 `text` 事件导致空输出；因此默认采用 `--format default` 搭配 `NO_COLOR=1`、`TERM=dumb` 与 ANSI 转义清洗，同时保留对 NDJSON 错误事件和 JSON 对象的兼容解析。

## 4. 配置文件与数据结构

### 4.1 可选配置文件（`~/.config/workdeck/triage-config.json（兼容回退 `.workdeck/.runtime/triage-config.json`）`）

```json
{
  "provider": "opencode",
  "model": "siliconflow/deepseek-ai/DeepSeek-V3.2",
  "max_items": 35,
  "timeout_sec": 45
}
```

### 4.2 参谋简报提案模型（`macos/TriageEngine.swift`）

- `focus_priority`（**重点关注**）：今天最值得亲自看/拍板的 1~2 项高优任务或对外发布 → 卡片提供「查看详情」与「追问进度」。
- `risk_alert`（**风险预警**）：主动暴露受阻滞留、P1 长期未动、同产品多任务冲突等隐患 → 卡片提供「去对话处理」与「查看详情」。
- `delegate_review`（**交 Agent 代审**）：低风险常规交付（尤其是 `verify`/`review`），推荐一位**不同于原执行者**的 Agent（`codex` / `claude` / `opencode` / `grok-bot`）交叉代审 → 一键通过 `workdeck add` 创建代审任务并指派给目标 reviewer，或点「自己看」亲自接手。
- 向下兼容历史缓存中的 `archive_or_drop` / `promote_to_task` / `unblock_hint`。

## 5. 防翻车护栏与 UI 体验

- **严格白名单校验**：丢弃任何不在本次快照中的幻觉 `target_ids`；`suggested_product` 与 `suggested_reviewer` 均做白名单校验；产品名大小写重复使用 `uniquingKeysWith:` 防崩溃。
- **跨 Agent 防自审校验**：执行 `delegate_review` 时代码层二次校验 `reviewer != author`，若撞车自动回退到候选列表中的其他 Agent。
- **轻量化视觉层级**：在 `CoordinatorChatView.swift` 引入 `SubtleActionButtonStyle`（`.tinted(Color)` 柔色描边胶囊、`.neutral` 中性浅底胶囊、`.ghost` 右侧静默「忽略」），取代笨重的深色实心按钮。
- **诊断日志**：每次运行的原始输出截断保存至 `.workdeck/.runtime/triage-last-raw.txt`（≤ 24KB），CLI 报错经 `stripANSICodes` 清洗后展示。
