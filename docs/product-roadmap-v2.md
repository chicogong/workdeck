# WorkDeck V2 产品演进方案：验收闭环、多 Agent 底座与工程审计

> 状态：待评审（2026-12-09，已补全边界细节与 UI / 架构 / 性能深度审计）
> 前置方案：`experiments/workdeck/docs/github-backed-workspace.md`（Phase 1–3 已完成并合入 `develop`）

## 0. 重点前置：一页看懂本次方案

**一句话定位**：WorkDeck 是面向「一人多产品 × 多 AI 工具」的**本地优先验收与协作协议层**。它不和 Linear/Jira 卷任务表格，而是专治 AI 时代最痛的瓶颈——**把随口想法变成受控派工，再把 AI 交付压缩成 10 秒可体验验收的闭环**。

### 核心拍板结论

1. **先打通日常最高频的 3 个卡点（Phase A，1–2 天落地）**：交付详情**一键直达体验入口**（自动提取 PR / 预览链接 / 本地路径）、**macOS 原生待验收通知 + Dock 红色角标 + 后台低频轮询**、以及**桌面端补齐 `doc` 跳转 / 徽章 / 条件化一键同步**，同步修复原生端 `WorkRecord` 漏解 `doc` 与全局 `busy` 阻塞打字等高感知工程问题。
2. **再补齐多 Agent 协议底座与性能护城河（Phase B）**：把 `workdeck mcp` 补齐完整任务生命周期（`add_task` / `next` / `claim` / `plan` / `report` / `block`），给 `TASK-*` 增加纯 Markdown 的 `depends_on` 依赖字段，并落地 `store.go` 读缓存与锁降级，保证数百条记录下多 Agent 并发依然丝滑。
3. **三条反模式红线坚决不碰**：不引入数据库后端（吸取 Beads 切 Dolt 变重教训）、不自建云端托管编排后端（吸取 Vibe Kanban 停运教训）、不内置重型浏览器/IDE Diff 器。

### 优先级总览

| 阶段 | 核心交付 | 解决的真实痛点 | 关键文件 |
| :--- | :--- | :--- | :--- |
| **Phase A（立刻做）** | 一键体验入口 + macOS 后台通知/Dock 角标 + 原生端对齐（`doc` 跳转/徽章/同步/拆 `busy` 锁/缓存 `rows`） | 验收手工复制链接；切到 Cursor 干活收不到交付提醒；原生端缺 `doc` 跳转且打字触发全量列表重算 | `macos/DeskWindow.swift`、`macos/WorkspaceModel.swift`、`macos/TrayViews.swift`、`macos/TrayTable.swift`、`ui/app.js` |
| **Phase B（紧接着）** | `workdeck mcp` 全生命周期 + `depends_on` 依赖 + Go 读盘缓存/共享锁 + 网页端暗色模式与脏检查 | 复杂派工需退回 CLI；多 Agent 乱序抢任务；历史记录增多后 `LOCK_EX` 全盘重读拖慢响应 | `mcp.go`、`store.go`、`server.go`、`ui/app.js`、`ui/style.css` |
| **Phase C（跑起来后）** | `~/Github/.workdeck` 迁私有模板仓 + 轻量周度复盘 + `⌘K`/`⌘R` 快捷键补齐 | 打通多端/手机离线同步；每周 5 分钟看清真实交付、退回率与沉底想法 | 个人工作区迁移、`ui/workspace.js`、`macos/WorkDeck.swift` |

## 1. 整体闭环与 V2 增量位置

```mermaid
flowchart LR
    subgraph Capture["1. 多端捕捉与分流"]
        In["随口想法 / 拖入 / 轻舟 / Issue"]
        Coord["主 Agent 整理"]
        Todo["个人待办 TODO"]
        In --> Coord
        Coord --> Todo
    end

    subgraph Exec["2. 受控执行与 MCP 底座 (Phase B)"]
        Pool["任务池 TASK (depends_on 过滤)"]
        Agents["Cursor / Codex / Claude / Gemini (MCP)"]
        Pool -->|"next / claim"| Agents
    end

    subgraph Verify["3. 10 秒验收闭环 (Phase A 重点)"]
        Notify["后台低频轮询 -> 通知 + Dock 角标"]
        Action["一键打开 PR / 预览 / Finder"]
        Decide["人工 / 独立验收"]
        Notify --> Action --> Decide
    end

    Coord --> Pool
    Agents -->|"report (结果+证据+体验)"| Notify
    Decide -->|"退回修改"| Pool
```

## 2. 2025–2026 竞品调研与行业验证

| 参考产品 | 核心形态 | 值得吸收的设计 | 必须规避的坑 |
| :--- | :--- | :--- | :--- |
| [Backlog.md](https://github.com/MrLesk/Backlog.md) | 纯 Markdown + Git + 本地 Web/TUI | **审需求 → 审方案 → 审代码** 三检查点、`depends_on` 依赖、DoD 验收清单 | 偏单仓任务列表，缺多产品组合视图与随手口述收集 |
| [Beads (`bd`)](https://getfrostbyte.dev/articles/beads-vs-backlog-md-vs-claude-code-tasks) | Git-backed Issue Tracker（[Thoughtworks 雷达 Trial](https://www.thoughtworks.com/en-br/radar/tools)） | 任务依赖图（`ready` 只出无阻塞任务）、防冲突短 ID、原子 `--claim` | 底层切为 Dolt 数据库和原地 schema 迁移后变重，跨版本不兼容 |
| [Vibe Kanban](https://www.vibekanban.com/) | 本地并行编排 + Worktree + 内置预览 QA | 把开发者角色转为「Plan & Review」，强调交付后直达预览 QA | [2026 年 4 月母公司 Bloop AI 停运](https://ai.engineer/orgs/vibe-kanban)并转为纯本地开源，验证云端托管编排难盈利 |
| [Linear (Coding Sessions)](https://blog.mean.ceo/linear-news-november-2026/) | 云端 SaaS + Agent 派单中心 | 明确 **20 分钟周复盘**（看真实交付与退回率，不看虚荣关闭数） | 按席位 + Agent 额度双收费，数据锁在云端 |
| [Agent Notifications MCP](https://mcpservers.org/servers/777genius/agent-notifications) | 本地 MCP 通知服务（840+ Star） | 长任务完工或需人工介入时弹 macOS 原生桌面通知 | 只管通知不管协议状态 |

**关键实证**：[Frostbyte 2026 年 12 月基准测试](https://getfrostbyte.dev/articles/beads-vs-backlog-md-vs-claude-code-tasks)显示，即便接入 Beads 或 Backlog.md，Agent 会记得更新任务状态，但**决策原因和交付证据在 6 次运行中只有 1 次写进任务**。这直接验证了 WorkDeck 协议层强制 `report` 携带 `note` + `evidence` + `steps` 且禁止提交者自审的差异化壁垒。

## 3. Phase A 详细设计（推荐立即实施）

### A1. 交付详情「一键直达体验入口」

- **目标**：打开任意 `verify`（待验收）或 `review`（方案评审）卡片，无需复制文本，直接点按钮进入体验。
- **确定性提取与清洗规则（零协议破坏）**：
  - 扫描 `r.steps`、`r.evidence`、`r.report`、`r.url`、`r.doc`；
  - 提取 URL/路径时剥离末尾常见中英文标点（`、`、`。`、`）`、`)`、`,`、`.`、`` ` ``），严格去重；
  - 按优先级排序并上限展示 **3–4 个**高价值入口：**GitHub PR ↗ > 在线/本机预览 ↗ > 工作区内本地路径（Finder / 侧栏阅读 `.md`） > CI 链接**；
  - 本机回环预览地址标注为 **「本地预览 (:端口)」**，降低本地 dev server 已关闭时的误解成本。
- **安全边界**：仅放行 HTTPS 与本机回环预览地址，拒绝非安全协议与工作区外越界路径，绝不自动执行文本中的任意命令行。

### A2. macOS 原生待验收通知 + Dock 角标兜底

- **关键架构修正（后台轮询）**：当前 `macos/DeskWindow.swift` 仅在 `NSApp.isActive` 时每 3 秒调用 `model.refresh()`，用户切去 Cursor、终端或浏览器干活时轮询完全暂停。Phase A 改为**双速轮询**：前台活跃 3 秒一次，后台非活跃降频至 **15–20 秒**一次（轻量 `brief` 带 `since` 指纹，无变更几乎零开销），确保切屏干活也能及时收到提醒。
- **防轰炸与点击直达**：首次启动仅记录内存基线快照；仅当 `TASK-*` 状态**新变更为** `verify`、`review` 或 `blocked` 时触发系统通知，点击后激活主窗口并直接定位到该记录。
- **自签名重装兜底**：本地 `scripts/build.sh` 使用 ad-hoc 签名重装 `/Applications/WorkDeck.app` 后，macOS 有时会重置通知中心权限导致静默。因此同步维护**零权限 Dock 红色角标**（`NSApp.dockTile.badgeLabel` 显示当前 `verify + review` 总数，为 0 时清空），权限失效时仍一眼可见。

### A3. 桌面端与网页端对齐

- **补齐原生 `doc` 字段与跳转**：在 `macos/WorkspaceModel.swift` 的 `WorkRecord` 结构体补上 `doc: String?`（当前 Go 已下发但 Swift 静默丢弃），在 `RecordDetail` 中为带 `doc` 的 `TODO-*` / `TASK-*` 显示 **「阅读关联文档」** 按钮，直接唤起右侧嵌入式 Web 面板渲染 Markdown 与 Mermaid。
- **待办行视觉升级**：`macos/TrayTable.swift` 渲染原生 `P0`/`P1` 优先级高亮与 `product` 徽章，解决长标题被截断看不清归属的问题。
- **条件化一键同步**：仅当 `sync status` 确认当前工作区是独立 Git 仓时，才在侧栏底部展示 **「同步工作区」** 按钮；非独立 Git 仓时收进「工作区设置」作为引导项，避免日常误点报错。

## 4. Phase B 详细设计（多 Agent 调度底座）

### B1. `workdeck mcp` 全生命周期与防刷池护栏

在 `mcp.go` 现有 4 个工具（`workdeck_brief`、`workdeck_list`、`workdeck_add_todo`、`workdeck_add_idea`）基础上，新增 6 个任务协作工具，全部复用 `dispatch()` 与 `withStore()` 原子锁：

| MCP 工具名 | 对应动作 | 核心参数与护栏 |
| :--- | :--- | :--- |
| `workdeck_add_task` | `add` | `title`, `body`, `criteria[]`（**强制 ≥ 1 条**）, `priority`, `product`, `doc`, `review`, `depends_on[]`, `actor`；**默认落入 `backlog`**（不直接进 `ready`，防止 Agent 刷爆可领取池） |
| `workdeck_next` | `next` | `actor`, `idle`（自动过滤前置依赖未 `done` 的任务） |
| `workdeck_claim` | `claim` | `id`, `actor`（同样校验 `depends_on` 全部 `done`，防 Agent 绕过 `next` 硬领） |
| `workdeck_plan` | `plan` | `id`, `actor`, `note` |
| `workdeck_report` | `report` | `id`, `actor`, `note`, `evidence`, `steps`, `issues` |
| `workdeck_block` | `block` | `id`, `actor`, `note` |

### B2. 纯 Markdown 任务依赖 `depends_on`

- **数据协议**：在 `Record`（`store.go`）新增 `DependsOn []string`（JSON/YAML `depends_on,omitempty`），100% 向前兼容旧版客户端。
- **调度与容错**：
  - `workdeck next` 与 `workdeck claim` 双重校验所有前置依赖必须处于 `done` 状态；
  - 写入/更新时执行 DFS 环检测，拒绝自依赖或循环依赖；
  - `readStore` 读取时**容忍悬空 ID**（如前置记录被手工删除或归档），在 UI 标注「前置缺失」而不阻断整个工作区加载。

## 5. 工程深度审计：UI、软件架构、性能与关键细节

以下发现均直接来自当前代码库（`store.go`、`server.go`、`macos/*.swift`、`ui/app.js`、`ui/style.css`）的实测走读，并按收益与风险排入对应阶段。

### 5.1 UI 与交互体验细节

| 发现的问题（代码位置） | 实际影响 | 改造方案 | 归属阶段 |
| :--- | :--- | :--- | :--- |
| **原生列表行高固定且单行截断**（`macos/TrayTable.swift` `heightOfRow = 48`、`byTruncatingTail`） | 长标题（如 `[P1][aimake-studio] ...`）后半段被截断，且缺少 `P0`/`P1` 视觉分层与 `product` 芯片 | 为 `TODO-*`/`TASK-*` 补齐 `priority` 徽章与 `product` 副标题行，优先展示关键前缀或支持 2 行紧凑排版 | Phase A |
| **原生详情正文为纯文本**（`macos/TrayViews.swift` `DetailText`） | 正文里的 `**加粗**`、`## 标题`、反引号代码直接裸露，与网页端渲染体验割裂 | **明确双端分工**：原生详情轻量化处理常见行内加粗/代码与可点击体验条；长文档与含 Mermaid 图统一走嵌入式 Web 面板 | Phase A |
| **独立浏览器缺少暗色模式**（`ui/style.css:906`） | `@media (prefers-color-scheme: dark)` 目前仅作用域在 `.native-panel`，在 Chrome 独立打开时永远是亮色 | 将核心 CSS 变量与 Mermaid 暗色规则提取到 `:root` 的 `prefers-color-scheme: dark`，并保留手动覆盖空间 | Phase B |
| **桌面端快捷键未对齐网页端**（`macos/WorkDeck.swift` / `DeskWindow.swift`） | 原生端 `⌘F` 仅搜当前列表，缺网页端同款的 `⌘K` 全局跨区搜索和 `⌘R` 手动刷新 | 补齐 `⌘R` 立即刷新工作区与目录、`⌘K` 全局搜索定位 | Phase C |

### 5.2 软件架构细节

| 发现的问题（代码位置） | 实际影响 | 改造方案 | 归属阶段 |
| :--- | :--- | :--- | :--- |
| **Swift / Go 数据契约漂移**（`macos/WorkspaceModel.swift` vs `store.go`） | Go 端 `Record` 已持久化 `doc`，但 Swift `WorkRecord` 漏了 `doc: String?` 静默丢弃；后续加 `depends_on` 极易再次漏同步 | 补齐 `doc` 与 `depends_on`；增加一份共用 JSON fixture，同时跑 `go test` 与 Swift 解码单测锁死字段契约 | Phase A / B |
| **单全局 `busy` 锁阻塞轻交互**（`macos/WorkspaceModel.swift`） | 执行慢操作（`sync auto`、`agent.open`、`catalog.scan`）时全局 `busy = true`，连勾选一条本地待办或敲字提交想法都被锁死 | 拆分为 `syncing`（后台同步指示）与 `mutating`（本地快速写），后台同步不阻断本地捕捉与勾选 | Phase A |
| **双端 UI 职责边界模糊**（`TrayViews.swift` vs `ui/app.js`） | 同样的新功能（如体验入口、关联文档、PR 评审）要在 Swift 和 JS 写两遍，长期维护成本翻倍 | 确立清晰边界：**原生 SwiftUI 管高频列表、捕捉、导航、角标与通知；嵌入式 WebView 管富 Markdown、Mermaid、PR 评审与复杂表单** | Phase A 确立 |
| **目录配置变更不热更新**（`catalog.json` → `model.catalog`） | 新增/编辑 `catalog.json` 文档后，`WorkDeck.app` 需重启或手动扫描才能看到新文档 | `⌘R` 或轮询检测到 `catalog.json` mtime 变化时自动触发轻量 `catalog` 刷新 | Phase B |
| **根目录散落 20 个 Go 源文件**（根目录平铺 `*.go`） | 随着 MCP、依赖图、读缓存等模块增长，根目录越来越拥挤、包边界不清晰，不利于长期维护与单测隔离 | **已完成（`chore/go-layout`）**：重构为标准 Go 分层目录，根目录仅保留 22 行 `embed.go`（集中导出 5 处 `//go:embed` 资源），入口迁至 `cmd/workdeck/`，内部按单向 DAG 拆分为 `internal/{cli,server,mcp,workspace}`，并同步更新 `Makefile`、`scripts/build.sh`、`scripts/package-npm.sh` 与 CI | 已完成（`chore/go-layout`） |

### 5.3 性能细节

| 发现的瓶颈（代码位置） | 当前表现与规模拐点 | 优化方案 | 归属阶段 |
| :--- | :--- | :--- | :--- |
| **读盘全量扫描 + 排他锁 + 双重序列化**（`store.go:readStore`） | 每次 `brief` 轮询都加目录排他锁 `LOCK_EX`，重读 4 个子目录全部 `.md`，且 `decode()` 对每个文件执行 `yaml → json → struct` 两次序列化。30 条记录 <2ms，但到 500–2,000 条 + 多 MCP Agent 并发时会产生明显锁竞争与 CPU 抖动 | 在服务端引入按 `(path, mtime, size)` 索引的内存缓存（未变文件走 `stat` 快路径跳过解析）；只读操作改共享锁 `LOCK_SH`（仅存在 `.workdeck-pending.json` 或写入时升级 `LOCK_EX`） | Phase B |
| **SwiftUI 每击键全量重算列表**（`macos/WorkspaceModel.swift` `rows()`、`recentDeliveryCount`） | `TrayTable.updateNSView` 在任意 `@Published` 变化时触发（包括在输入框 `draft` 每打一个字），每次都全量过滤、排序所有记录，并重复解析 ISO8601 时间戳 | 将 `filteredRows` 与 `recentDeliveryCount` 改为按依赖键缓存的派生状态，仅在 `records`/`area`/`search`/`showCompleted`/`includeRepos` 变化时重算 | Phase A |
| **网页端任意更新触发详情整块重绘**（`ui/app.js:146`） | 虽已有 `snapshot` 门控与 `!document.hidden` 暂停，但只要工作区其他记录变化，`refresh()` 就会重绘当前打开的 `recordDetail(current)`（含重建 Mermaid SVG），阅读长详情时有轻微闪烁 | 缓存当前详情的 `(id, revision)`，仅当当前查看记录的 `revision` 真正变化时才重绘详情区 | Phase B |
| **原生端后台停轮询 vs 耗电平衡**（`macos/DeskWindow.swift:59`） | 前台 3 秒轮询，后台完全停摆导致无法发通知 | 改为前台 3 秒 + 后台 15–20 秒低频轮询，且携带 `since` 指纹，无变更时后端直接 304 语义空响应，几乎不耗电 | Phase A |

## 6. Phase C 详细设计（真实闭环与周度复盘）

1. **迁移 `~/Github/.workdeck` 到私有模板仓**：
   - 基于公开的 `chicogong/workdeck-workspace-template` 创建私有仓（如 `chicogong/my-workdeck`），备份现有 `~/Github/.workdeck` 后迁入并启用 `.githooks/pre-push`，实测手机 GitHub App 提 Issue → Actions 落盘 → 桌面端一键同步。
2. **轻量「周度复盘」视图**：
   - 基于已有 `history` 时间戳实时计算（零新增存储字段），聚焦三项真指标：**近 7 天验收通过清单**、**被退回修改的交付与原因**、**滞留超过 14 天未处理的想法清单**（支持一键归档或转待办）。

## 7. 待拍板的 3 个决策项

| 决策项 | 推荐默认方案 | 备选方案 |
| :--- | :--- | :--- |
| **1. 实施顺序** | **先做 Phase A**（含 4 项高感知 UI/架构/性能快修），跑顺手后再做 Phase B | Phase A + B 一起做完再发版 |
| **2. 桌面端详情正文渲染** | Phase A 保持**原生详情 + 一键体验条 + `doc` 跳嵌入式 Web 面板**，不重复造轮子 | 把原生 `RecordDetail` 正文整体换成嵌入式 WebView |
| **3. 个人目录迁移时机** | 等 Phase A 在本机跑稳 1–2 天后，再迁 `~/Github/.workdeck` 到私有模板仓 | 本轮直接一起迁 |
