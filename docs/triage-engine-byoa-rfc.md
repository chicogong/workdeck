# WorkDeck 整理台（Triage Engine）纯 BYOA 架构设计（OpenCode 优先）

- **状态**：Proposed（待实现）
- **关联分支**：`feat/triage-desk-redesign`
- **关联任务**：`TASK-20fd88816829bec8`
- **日期**：2026-12-24

## 1. 背景与痛点诊断

在现有 macOS 客户端实现中，`CoordinatorChat` 承担了全部助手能力，导致「整理待办」这类高频轻量场景体感偏重，根因有三点：

1. **进程与 UI 状态强耦合**：`CoordinatorChat` 仅维护单一 `AgentConnection`、一把 `.coordinator-chat.lock` 锁和一个 `busy` 状态。打开窗口时触发 `restore()` 会冷启动/恢复重型 ACP 会话，期间按钮不可用。
2. **指令强迫多轮工具探索**：当前 `instructions` 要求 Agent 通过 `workdeck-cli` 依次执行 `skills.show`、`brief`、`show` 等命令收集上下文，一次简单整理需要 3–5 轮工具调用（15–30 秒），且输出为大段 Markdown，无法直接触发 UI 操作。
3. **同步等待与无缓存**：每次整理都需要现场发消息干等回复，结果混杂在聊天记录中，关闭后无法秒开复用。

## 2. 设计原则（4 条硬约束）

1. **坚持 100% 纯 BYOA（默认 OpenCode）**：零额外 API Key、零额外付费，直接复用本机已登录的 `opencode`（以及其他已安装的 CLI），数据不出本机可控边界。
2. **建议与写入彻底分离**：Tier 1 模型只负责输出结构化 `TriageProposal` JSON，禁止任何文件/Shell 写入；用户点击「采纳」后，由 Swift 直接调用内置 `workdeck-cli` 确定性落库。
3. **上下文一次喂饱，消灭多轮探索**：直接从内存 `WorkspaceModel` 裁剪出紧凑快照（≤ 35 条、约 1,500 tokens）一次性注入 Prompt，把 5 轮工具调用压缩为 **1 轮直出（目标 3–5 秒）**。
4. **异步缓存 + 零会话污染**：提案持久化在 `.workdeck/triage-cache.json`，打开整理台 0ms 秒出；调用 OpenCode 时强制携带 `--archived`，跑完不进入用户的日常会话列表。

## 3. 三层架构与 OpenCode 主通道

| 层级 | 模块 | 耗时与状态 | 实现方式 |
| --- | --- | --- | --- |
| **Tier 0** | 本地确定性规则（已上线） | 0ms 同步，永不阻塞 | 直读内存 `WorkspaceModel`（阻塞雷达、产品集群、陈旧项统计） |
| **Tier 1** | 异步整理引擎（新增 `TriageEngine.swift`） | 打开 0ms 看缓存；刷新 3–5 秒后台异步 | 默认走 `opencode run --archived --format json`；按需扩展 `claude -p` / `codex exec` / `ollama` |
| **Tier 2** | 深度对话与派工（现有 `CoordinatorChat`） | 按需唤醒 | 保留现有 ACP / Codex 长会话，与 Tier 1 物理隔离，互不抢锁 |

### OpenCode 调用方式（默认主通道）

利用本机已安装的 `opencode` 非交互短命令，跑完即退出，0 常驻内存、0 会话污染：

```bash
opencode run \
  --archived \
  --format json \
  [-m <optional-fast-model>] \
  "<prompt-with-compact-snapshot>"
```

- **默认零配置**：不填 `-m` 时，直接复用本机 OpenCode 当前默认模型；如果用户在 `.workdeck/triage-config.json` 中配置了快模型（例如 `provider/model` 形式的轻量非推理档），则自动透传 `-m`。
- **多 BYOA 兼容预留**（同一套 `TriageRunner` 协议）：
  - `OpenCode`（默认）：`opencode run --archived --format json`
  - `Claude Code`（可选）：`claude -p --model haiku --json-schema <schema> --disallowedTools Bash,Edit,Write`
  - `Codex`（可选）：`codex exec -`
  - `Ollama`（可选离线）：本地 `http://localhost:11434/api/chat` + JSON Schema `format`
  - `openai_compatible`（可选直连 HTTP 兜底）：当配置 `base_url` 时走原生 `URLSession` 直连 `/chat/completions`（适合无 harness 环境或本机 Ollama；日常仍以 OpenCode 等 BYOA harness 为首选）

## 4. 核心数据结构与配置

### 4.1 可选配置文件（`.workdeck/triage-config.json`，不存在即走零配置默认）

```json
{
  "provider": "opencode",
  "model": "",
  "max_items": 35,
  "timeout_sec": 25
}
```

### 4.2 Swift 提案与缓存模型（`macos/TriageEngine.swift`）

```swift
enum TriageActionKind: String, Codable {
  case archiveOrDrop = "archive_or_drop"     // 重复 / 疑似已完成 / 过期噪音
  case promoteToTask = "promote_to_task"     // 把 1~4 条碎 TODO 聚合成 1 个规范 TASK
  case unblockHint   = "unblock_hint"        // 针对 blocked TASK 的下一步解阻建议
}

struct TriageProposal: Identifiable, Codable, Equatable {
  let id: String                             // 本地生成 UUID
  let signature: String                      // kind + sorted(targetIDs)，用于去重与「忽略」持久化
  let kind: TriageActionKind
  let title: String                          // <= 24 字，行动卡片标题
  let reason: String                         // <= 40 字，判断依据
  let targetIDs: [String]                    // 必须全部命中本次输入快照 ID 白名单
  let suggestedTaskTitle: String?            // promoteToTask 时必填
  let suggestedProduct: String?              // 必须命中 catalog 已有产品名
  let suggestedPriority: String?             // P0 | P1 | P2 | P3
}

struct TriageCache: Codable {
  let fingerprint: String                    // 输入快照 SHA-256 指纹
  let provider: String
  let model: String
  let generatedAt: Date
  var proposals: [TriageProposal]
  var dismissedSignatures: [String]          // 用户点「忽略」后不再重复推送
}
```

## 5. 输入快照切片与防翻车护栏

### 5.1 快照切片策略（锁死 ≤ 35 条、~1,500 tokens）

直接从 `WorkspaceModel` 内存组装，不触发任何磁盘重扫或 CLI 子进程：

1. **全部 `blocked` 状态的 TASK**（最高优先级，全量进入）；
2. **最近 14 天新增或更新的 Top 20 活跃 TODO**；
3. **标题词法相似度最高的 Top 10 疑似重复 TODO 对**（补足至总量 ≤ 35 条）。

每条记录仅保留 6 个精简字段：`id`、`type`（`todo`/`task`）、`title`、`product`、`priority`、`status`、`age_days`（不带长正文与执行日志）。

### 5.2 四道校验护栏

1. **禁止工具调用**：Prompt 明确告知“全部数据已随输入提供，严禁调用任何工具、命令或读取文件，直接输出 JSON”。
2. **容错 JSON 提取**：解析 `opencode run --format json` 的事件流文本，提取首个合法 `{...}` JSON 对象（兼容模型外包 Markdown 代码块的情况）。
3. **ID 与枚举白名单校验**：
   - `targetIDs` 非空且**全部存在于本次快照 ID 集合**；任何包含幻觉 ID 的提案直接丢弃；
   - `suggestedProduct` 若非空，必须命中当前工作区已知产品列表，否则置空；
   - `suggestedPriority` 仅允许 `P0`/`P1`/`P2`/`P3`；
   - 自动过滤已存在于 `dismissedSignatures` 中的提案，最多保留 5 张高价值卡片。
4. **指纹防重算**：对输入快照计算 SHA-256；若与 `triage-cache.json` 中 `fingerprint` 一致且非用户强制刷新，直接复用缓存，0 Token 消耗。

## 6. 一键采纳 → `workdeck-cli` 确定性执行映射

| 提案类型 | 卡片主按钮 | 执行的 `workdeck-cli` 命令 | 交互反馈 |
| --- | --- | --- | --- |
| `archive_or_drop` | `一键清理` | 逐条执行 `workdeck todo done <id>` | 移除卡片 + 刷新看板 + 底部 5 秒状态提示 |
| `promote_to_task` | `聚合为 Task` | `workdeck task add --title ... --product ... --priority ...`，成功后将源 TODO 标为 `done` | 展示新生成的 `TASK-xxx` 并移除卡片 |
| `unblock_hint` | `去对话处理 ↗` / `查看详情` | 不自动改库；预填阻塞上下文跳转至 Tier 2 对话或展开 Task 详情 | 零误操作风险 |

## 7. 整理台 UI 交互状态机

1. **打开整理台（0ms）**：立即渲染 Tier 0 阻塞雷达 + 产品集群 + `triage-cache.json` 缓存的提案卡片（顶部轻字标 `基于 X 分钟前 · OpenCode`）。
2. **数据变动提示**：当实时快照指纹 ≠ 缓存指纹时，整理台顶部「AI 整理」按钮旁出现轻提示（如 `有新变动`），**不自动偷跑额度**，由用户决定是否点刷新。
3. **后台非阻塞运行**：点击「AI 整理」后，按钮变为 `OpenCode 整理中…`（附取消按钮），**Tier 0 卡片、任务列表、侧栏、对话 Tab 全部可正常操作，永不变灰**。
4. **失败优雅降级**：若 `opencode` 超时（>25s）、未登录或输出非法 JSON，仅在提案区显示一行轻量错误提示 +「重试」按钮，不影响 Tier 0 雷达与任何其他功能。

## 8. 明确不做的边界（YAGNI）

- **不做 App 启动常驻多 Agent 进程池**：WorkDeck 是轻量任务枢纽，不是重度编码 IDE；采用 `opencode run --archived` 按需短进程，避免常驻内存占用与僵尸进程维护成本。
- **不做无人值守后台定时自动跑**：避免静默消耗用户主订阅额度，保持手动可控。
- **不做无确认自动写库**：所有状态变更必须由用户 1-Click 确认后经 `workdeck-cli` 执行。

## 9. 实施清单与验收标准

1. 新增 `macos/TriageEngine.swift`：实现快照裁剪、SHA-256 指纹、`.workdeck/triage-cache.json` 读写、`opencode run --archived --format json` 执行器、JSON 提取与白名单校验、以及 `workdeck-cli` 采纳执行器。
2. 更新 `macos/CoordinatorChatView.swift`：在整理台接入「AI 整理提案」卡片区（支持刷新、取消、采纳、忽略、转对话）。
3. 验收标准：
   - `swiftc -typecheck -target arm64-apple-macosx13.0` 0 错误；
   - 打开整理台 0ms 出缓存，无按钮变灰；
   - 点击「AI 整理」后 `opencode run --archived` 独立运行，不产生新的 OpenCode 历史会话、不阻塞「对话」Tab；
   - 返回提案经过 ID 白名单校验，点击「一键清理 / 聚合为 Task」后真实落库并实时同步到看板。
