# Changelog

本文件记录 WorkDeck 的重要变更，遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 约定。

## [Unreleased]

## [1.9.3] - 2026-12-28

### Performance
- **macOS & Web 视图缓存与搜索防抖（`#54`）**：为工作区列表、大盘快照与记录查询引入缓存与搜索输入防抖，并修复 `schedule.edit` 与多处 UI 细节。
- **消除 8 条高频热路径点击卡顿（`#55`）**：针对侧栏切换、任务卡片点选、面板复用回调与 24h 新鲜度边界缓存完成 10 轮点击延迟专项优化，显著降低主线程阻塞。

### Fixed
- **macOS 搜索支持记录 ID、正文、元数据与全局兜底（`#56`）**：在搜索框输入 `TASK-*` / `TODO-*` / `IDEA-*` 编号、正文关键词或元数据时可跨区域准确命中，并新增 `testSearchMatchesRecordIDAndBodyAcrossAreas` 单测覆盖。

### Documentation
- **原生 macOS v1.9.2 洁净截图与文档体系刷新（`a62ec6e`）**：将中英文 `README` 与 `docs/images/` 全部替换为 `1920×1050` 原生 macOS 演示截图（新增实时时间线 `timeline-v1.9.png`），更新 `docs/guide.md`、`docs/desktop-web-parity.md` 与 `docs/README.md`。

## [1.9.2] - 2026-12-27

### Added & Changed
- **Sync Push-Failure & Unreported-Task Self-Healing Alerts (`#49`, `#53`)**: Tracks consecutive `sync:push` failures in gitignored `.runtime/sync-state.json` with 6h cooldown and detects 100%-checked unreported `doing` tasks in `doctor`, `brief`, and `schedules`.
- **Store `Record` Modularization (`#52`)**: Extracted `ScheduleFields`, `NoticeFields`, and `AgentFields` embedded structs into `Record` with 100% flat YAML/JSON backward compatibility and regression tests.
- **CI Path Gate & Code/Script Hygiene Gates (`#51`, `scripts/check-release-meta.sh`)**: Switched `check.yml` `mac-chat` runner to `macos-15` with changed-path gating and `workflow_dispatch`; extended `scripts/check-release-meta.sh` to enforce `gofmt` formatting, `bash -n scripts/*.sh`, `python3 -m py_compile scripts/*.py`, and `node --check scripts/test_ui.cjs`.

### Fixed
- **Apple Silicon Atomic CLI Install (`#50`)**: Updated `Makefile` (`install` / `install-safe`) and `scripts/dev.sh` to stage, ad-hoc codesign, and atomically `mv -f` the global CLI binary, preventing macOS `CS_KILL` (exit 137) on repeated installs.
- **Go Formatting Drift**: Formatted `internal/workspace/examples.go` with `gofmt`.

## [1.9.1] - 2026-12-26

### Changed & Hardened
- **CI/CD & Release Pipeline Hardening (`.github/workflows/*`)**:
  - Pinned `actions/checkout`, `actions/setup-go`, and `actions/setup-node` to immutable commit SHAs with `persist-credentials: false`, explicit `timeout-minutes`, `concurrency` groups, and least-privilege `permissions` across all 5 workflows.
  - Fixed `package.yml` manual `workflow_dispatch` by adding `inputs.tag` and tag checkout ref (aligned with `publish-npm.yml` and `release-macos.yml`).
- **Automated Release Metadata Gate (`scripts/check-release-meta.sh`, `Makefile` `test-meta`, `check.yml`)**: Enforces `VERSION` ↔ `macos/Info.plist` ↔ `CHANGELOG.md` ↔ `README.md`/`README.en.md` parity, `packaging/npm/package.json` validity, and GitHub Actions YAML validation on every PR and push.
- **Sync, Doctor & Stats Reliability (`#47`)**: Aligned 1 MiB attachment cap in `sync auto`, trusted persistent LaunchAgent plist log path in `doctor`, and added `other` bucket to `stats`.
- **Documentation**: Updated `README.md` and `README.en.md` release badges and download links from `v1.6.0` to `v1.9.1`.

## [1.9.0] - 2026-12-26

### Added
- **Exact Product Filtering (`WorkspaceModel` / `TrayViews`)**: Clicking a product from the Products catalog or Board now applies an exact `productFilter` (with a dismissible filter banner in the Desk list) instead of injecting the product name into free-text search, eliminating false-positive body-text matches.
- **Done Stage Multi-Filters (macOS & Web)**: Added `全部 / 任务 / 待办` type pills and a `执行者` contributor filter to the `已完成` stage across both macOS (`TrayViews`) and Web (`ui/workspace.js`).
- **Board Inline Accept & 1-Line Send Back (`BoardView`)**: Added compact inline `验收` and `退回` controls with an inline single-line rejection reason input directly on `verify` rows in `待我最后一步验收 / 拍板`.
- **Web Visual Record History Timeline & Expanded Search (`ui/app.js`, `ui/style.css`)**: Upgraded the Web detail panel's `操作记录` into a visual `流转时间线` with colored actor badges, semantic action pills, and timestamps; expanded global search display cap from 12 to 40 matches with total count feedback.
- **Unit Tests**: Added `Tests/WorkDeckTests/FilterTests.swift` covering exact product filtering and Done stage type/actor filters.

## [1.8.0] - 2026-12-26

### Added

- **实时完成时间线与 Bot 归属可视化（macOS）**：在「提交历史」总览页新增「实时时间线 / 协作者分布」双视角与「交付与完成」「✦ 主动发现闭环」核心 KPI，融合 Git 提交与已交付任务 / 待验收 / 退回修改 / 已完成待办事件，支持按类型（全部 / 交付与完成 / Git 提交 / ✦ 主动发现）与协作者筛选，并采用彩色 Bot 头像轨道（实心环=已完成/已推送，虚线环=待验收/仅本地）与一键跳转关联记录。
- **记录详情页「流转时间线」升级**：将详情页原本纯文本流水账的「记录」折叠区重构为带垂直连接线、Bot 头像与语义动作胶囊（创建 / 认领 / 提交交付 / 验收通过 / 退回修改 / 待办完成）的可视化流转时间线。

## [1.7.0] - 2026-12-26

### Added

- **主动发现（`discovery_mode`）与建议处理人路由全链路支持**：为 `IDEA`、`TODO`、`TASK` 统一新增 `discovery_mode`（`user` / `reactive` / `proactive`）与 `--proactive` 快捷标记，并打通 CLI（含 `--suggested-agent` 别名）、HTTP API（含 `suggested_agent` 别名）、MCP、`todo.update` 建议路由字段更新、`ideaTodo` / `inbox.adopt` 流转继承，以及 `inbox.list` / `todo.list` / `list` / `ready.queue` / `search` 过滤。
- **工作台「收集」多维筛选条（macOS + Web）**：在 macOS 工作台「收集」视图与 Web 收集箱新增单行防折行筛选条，支持一键切换「✦ 仅看主动发现」（带计数）、按「建议处理人 / 产品 / 优先级」筛选与一键重置。
- **详情页快速路由与一键转任务**：在 macOS 记录详情页新增「路由与来源」快速操作栏，可直接切换建议处理人与发现方式；普通想法的「交给 Agent」菜单新增「直接转为任务」快捷入口。

### Fixed

- **提交历史顶部待推徽章防折行**：为 `SyncHistoryView` 顶部 `statusBanner` 中的分支名、`N 条待推` 胶囊、`统计总览` 与 `立即同步` 按钮加上单行与防压缩约束，避免详情栏展开时待推数字折成两行。

## [1.6.2] - 2026-12-26

### Fixed

- **侧栏分组与全端折叠区整行可点击展开/收起**：将左侧栏「工作区」「执行团队」分组头重构为整行可点击的 `SidebarSectionHeader`（带平滑箭头旋转与悬停态，不再必须去点右侧小三角，且 `+` 按钮独立触发）；并将产品「已完成 / 已取消」、执行台账「高级：外部宿主窗口跳转」与提交历史「原始 Commit 信息与 Trailers」统一替换为整行可点击的 `WorkDeckDisclosure`。

## [1.6.1] - 2026-12-26

### Fixed

- **提交历史单行徽章与筛选胶囊**：修复 `SyncHistoryView` 筛选栏 `历史旧提交` 与提交行 `actor`/`product`/`仅本地` 徽章在窄栏下折成两行的问题，同时关联记录改用清洗后的标题。
- **全视图去重 `[P0-P4][product]` 标题前缀**：扩展 `WorkRecord.parsedMeta` 至 `TASK-*` 与 `SCHED-*`，即使 frontmatter 已填写 `priority`/`product` 仍自动剥离标题中的重复优先级与小写产品/子模块前缀，并统一应用至工作台、周期任务、产品关联工作、执行团队侧栏与执行台账。
- **周期任务到期时间格式化**：将 `RecordDetail` 中的 `nextRunAt` 从裸露 ISO8601 字符串格式化为易读的 `YYYY-MM-DD HH:MM`。
- **助手对话草稿即时清空**：修复 `CoordinatorChat.send()` 与 `CoordinatorChatView.sendPrompt()` 在流式回复期间输入框残留已发送草稿的问题（仅在发送前报错时恢复草稿）。

## [1.6.0] - 2026-12-26

### Added

- **macOS 助手「巡检 / AI 参谋简报」（纯 BYOA）**：侧栏主 Agent 升级为「助手」（巡检 | 对话双标签），上层保留 0ms 本地「卡点雷达」，下层新增异步 `TriageEngine`（默认 `opencode run --archived --format default`，配置优先读取 `~/.config/workdeck/triage-config.json`，缓存与诊断日志写入 `.workdeck/.runtime/` 不污染根目录），输出 **重点关注**、**风险预警** 与 **交 Agent 交叉代审**（代码层强制防同人自审）。
- **Record v1.6 结构化扩展与跨状态评论**：`Record` 92 字段按 7 个领域区块清晰分区（零破坏）；新增 `tags`、`category`、`score`、`comments`（YAML Frontmatter 100% 兼容 v1.5）、`workdeck comment` 跨状态评论与 `workdeck idea archive` 收集箱归档，并同步 Swift `WorkRecordModels`。
- **`make install-safe` 分离式安全替换**：新增 `nohup` 后台分离替换目标，避免在 `/Applications/WorkDeck.app` 内嵌 Bot 进程执行 `make install` 时被同步 `killall WorkDeck` 误杀。
- **文档体系建设与定位收敛**：重构 `docs/README.md` 五栏总导航，更新 `docs/desktop-web-parity.md` 与 `docs/guide.md`，归档 2 份旧构想稿至 `docs/archive/`。

### Changed

- **助手对话体验全面升级**：将 macOS 聊天输入区重构为 16pt 一体化悬浮卡片（`axis: .vertical` 1–8 行自动增高、`@FocusState` 松绿聚焦描边、输入时自动隐藏快捷提示词、底部集成圆形发送/停止按钮）；Bot 正文升级为带缓存的 `MarkdownView` 富文本渲染（标题、列表、行内代码与带「复制」按钮的代码块），同时精简工具调用胶囊中冗长的 `workdeck-cli` 路径。
- **全端多行输入自动增高与大盘层级优化**：macOS 5 处多行输入统一为自动增高组件、Web 对话框启用 `field-sizing: content`；卡点雷达与参谋简报采用柔和描边胶囊按钮（`SubtleActionButtonStyle`）；大盘将「待我最后一步验收 / 拍板」提至 KPI 卡正下方并与左栏计数对齐。

### Fixed

- 修复 `workdeck sync commit/auto` 遇到 `.gitignore` 匹配的 `attachments/` 子目录（如 `attachments/aimake-preview/`）时 `git add` 报错的问题（改用 `git check-ignore --stdin -z` 预先过滤）。
- 修复 CLI 一致性：`workdeck idea/inbox/suggestion show` 别名、`idea add --reporter` 默认回落 capture `actor` 与 `idea list --reporter` 过滤生效。
- 修复 `TriageEngine.stripANSICodes` 正则未正确匹配真实 ESC 字节（`\u{001B}`）的问题，以及工作区存在大小写重复产品名（如 `WorkDeck` / `workdeck`）时字典构造崩溃的问题。

## [1.5.0] - 2026-12-25

### Added

- **零 Token 结构化自动提交协议与独立三栏「提交历史」**：`.workdeck/` 自动同步按暂存记录生成语义标题、交付摘要、`workdeck://` 深度链接与 `WorkDeck-*` / `Co-Authored-By` Git Trailers；macOS 新增独立三栏「提交历史」视图（含协作者贡献分布统计、批量旧提交按类别聚合、协作者徽章去重、一键返回统计总览）与左下角防误触 `FooterSyncSplitPill`（`● 提交历史 | ↻`）。
- **非阻塞 `post-commit` 自动推送 Hook**：新增 `workdeck sync hooks-install / hooks-remove / hooks-status` 与本地只提交模式（`sync commit`），采用「首次秒推 + 60 秒窗口合并」策略与 `WORKDECK_SKIP_POST_COMMIT=1` 防递归保护，在桌面端提交历史顶部支持一键启用。
- **`workdeck://` 桌面端深度链接与大盘「迭代与交付日志（Ship Log）」**：支持 `workdeck://record/<ID>`、`verify/<ID>`、`agent/<name>`、`product/<name>`、`board` 热/冷启动跳转；大盘新增今天/近7天/近30天交付日志与统一协作者品牌徽章（真人支持 GitHub 头像，各 AI Agent 拥有独立品牌徽章）。
- **「执行台账 + `/workdeck-shift` 按需值班派活」**：将侧边栏「执行团队」升级为品牌头像 + 空闲协作者自动折叠；右侧详情页重构为「执行台账」（4 项产出 KPI、一键复制全量/`quick`/`analyze` 值班指令、可点击任务卡片、旧版外部跳窗折叠收纳），并在仓库内置 `skills/workdeck-shift/SKILL.md` 分层值班技能。

### Fixed

- 修复 `FooterSyncSplitPill.swift` 缺失 `SwiftUI` 导入与 `ActorAvatarRegistry` 并发读写安全（加 `NSLock`）。
- 修复旧版大批量同步提交误取首条记录标题的问题，以及详情页 `Co-Authored-By` 与主执行者大小写重复渲染的问题。

## [1.4.1] - 2026-12-22

### Added

- **按需独立验收与任务取消（#37）**：新增 `verify` 开关（`--verify` / `--no-verify`、`report --request-verify`）与 `workdeck cancel`（`workdeck_cancel` MCP 工具，复用 `canceled` 终态）。普通任务仍须勾完 `check` 并填全 `report` 证据后自动进入 `done`（记录 `report` + `auto-done`）；`--review`、`--verifier`、`--verify` 与后台无人值守写代码 `worker` 仍强制进 `verify` 独立验收。
- **工作台与产品视图分组（#37、#38）**：大盘中间栏与 macOS 工作台/产品关联视图按活跃执行、新想法、待办与最近完成清晰分组。

### Changed

- **性能与存储快路径（#38）**：`briefCache` 增加 stat-only `StoreFingerprint` 快路径（含 2s racy-clean 与时间边界保护）；`Record`/`Event` 补齐 `yaml` tag 直解并支持并发/按目录加载；macOS 缓存 ISO8601 日期解析并将 JSON 解码移至后台；清理无用函数与 CSS。实测本机 CLI `list` -55.6%、`roster list` -55.1%、`inbox list` -46.1%、`todo list` -44.2%、`schedule list` -31.6%。
- **模块化拆分与截图更新（#39、#40）**：零行为变更拆分 `internal/cli/format.go`、`internal/workspace/workflow.go` 与 `macos/WorkspaceModel.swift`；使用隔离演示数据刷新中英文 README 截图。

### Fixed

- **空轮询心跳与 sync 退避（#35）**：`lastPoll` 迁移至 `.runtime/agent-polls.json`，空轮询不再污染 `catalog/AGENT-*.md`；`sync auto` 遇 GitHub HTTP 429 自动写入退避冷却。
- **幽灵蓝图与长文档卡顿（#36）**：`portfolio.go` 按 `catalog.json` 读取 `selfRepo/BLUEPRINT.md`，消除重复幽灵入口；macOS `MarkdownView` 改为后台异步解析缓存并支持表格局部刷新。
- **Doctor 兼容与文档对齐（#33）**：将可选消费者 `gemini-cli` 标记为 optional，CI/文档统一对齐 `workdeck@latest`。

## [1.4.0] - 2026-12-19

### Added

- 执行者名册、任务分派、定时扫描、延迟开工和冷却恢复。使用 `workdeck doctor` 检查本机环境，使用 `workdeck setup` 预览配置。
- [Codex 后台执行](docs/codex-worker.md)支持只读检查和隔离编码。编码需要本机仓库授权，执行者在独立工作树中修改和测试，保留差异供验收。
- 桌面端支持恢复 Agent 会话、识别长时间未更新的进行中任务和快捷提交验收。

### Fixed

- Worker 回读任务状态、交付版本、报告人和证据。进程正常退出但缺少本轮交付时返回 `missing_report`。
- 后台 Codex 仅领取明确指派且符合范围的任务，未批准的方案不会自动执行。冷却计算统一使用同一参考时间。
- 待办的前置依赖未全部完成时，直接执行 `todo claim` 也会拒绝领取且保留原记录。

## [1.3.0] - 2026-12-17

### Added

- **CLI 人类与 AI 双友好输出与高密度摘要（`--format` / `--compact` / `status` / `--pending`）**：
  - 新增 `--format auto|table|md|json`（支持 `WORKDECK_FORMAT` 环境变量）、`--compact` 与 `--limit N`：交互终端（TTY）默认渲染中英文对齐表格、详情卡片（`show`）与单行流转确认，管道与脚本默认保持 JSON 向下兼容；面向 AI/Agent 的 `--format md` 将 `brief`/`list` 输出体积压缩 91%–99%。
  - 新增 `workdeck status` 工作区精简总览（计数、Doing/Verify/高优 P0-P1 焦点、到期周期、未关闭信号与 Git 同步脏文件告警），并新增 `idea list --pending` / `suggestion list --pending` 快捷筛选。
  - 新增 `task supersede`、`--ready`、`--id-only`、工作区绝对 `--doc` 路径归一化、严格参数校验与子命令 `--help`。
- **指针式记忆工作台 v2 与手动 Skill 装卸**：
  - 新增指针式记忆管理（`memory list|show|add|remove|set|propose|assemble|inbox|promote|inbox.drop|inbox.clear|doctor`）、标签/关键词/断链巡检过滤及完整 MCP 记忆工具，同步落地 Web UI 与 macOS 原生侧栏视图；支持手动装卸与更新随包 Skill（`skills.install` / `skills.uninstall`）；`workdeck sync auto` 完整纳入 `memories/` 协议目录。
- **macOS 原生端自动拉取与顶部信号横幅**：
  - 支持桌面端可选 fast-forward 自动拉取（`auto-pull`）与紧凑型顶部 `NoticeBannerStrip` 异常横幅及一键静默/处理操作。

- **轻量通用信号与通知层（`NOTICE-*` & Notifier）**：
  - 新增 `notices/NOTICE-<16-hex>.md` 异常信号记录类型与 `.runtime/probes.json`（Git 忽略）心跳缓存：正常巡检零 Git 噪音，支持按 `notice_key` 幂等去重、`--threshold` 连续失败防抖、恢复自动关闭（`resolved`）、静默（`snoozed`）以及一键升级为 `TODO` / `TASK`（`promoted`）。
  - 新增本机推送通道配置 `~/.config/workdeck/notifiers.yaml`（凭证不入库），支持 **Bark**、**通用 Webhook** 与 **macOS 系统通知**，内置免打扰时段（`quiet_hours`）与 `critical` 穿透，并在任务 `report` / `block` 边沿状态自动触发通知。
  - 新增 CLI 子命令（`workdeck notice report|list|snooze|resolve|dismiss|promote` 与 `workdeck notifier status|test`）、6 个 MCP 工具（`workdeck_report_notice` 等，总计 29 个）、`brief.open_notices` 字段及 Web UI 顶部零打扰异常横幅（无异常时完全隐藏），附设计文档 `docs/notice-and-notifiers-rfc.md`。

### Changed

- 远程记录指南按电脑、手机和平板列出各客户端的连接步骤，补充本地刷新、拉取与双向同步的区别。

## [1.2.0] - 2026-12-13

### Added
- **可移植多设备周期性任务引擎（`SCHED-*`）**：
  - 支持三大周期模式：**固定日历型（`fixed`）**（标准 5 段 Cron + 可读简写 `daily@09:00` / `weekdays@09:00` / `weekly@mon 09:00` / `monthly@1 09:00` / `hourly`，可选 `miss_policy`: `catch_up_once` | `skip`）、**完成后顺延型（`after_completion`）**（`12h` / `7d` / `2w` / `1m`，在对应实例关闭时自动按实际完成时间重算下次到期）、以及**弹性周期窗口型（`flexible`）**（`daily` / `weekly` / `biweekly` / `monthly` / `quarterly`）。
  - 模板（`schedules/SCHED-*.md`）与执行实例（`TODO-*` / `TASK-*`）彻底分离，借助 `schedule_id` + `period_key` 实现跨设备、跨 AI 的幂等实例化；`todo.set completed/canceled` 与 `accept` 自动推进顺延型模板的 `next_run_at`。
  - 新增完整 CLI 子命令：`workdeck schedule add|list|update|pause|resume|archive|tick|install-daemon|uninstall-daemon|daemon-status`，以及 4 个 MCP 工具（`workdeck_list_schedules`、`workdeck_add_schedule`、`workdeck_set_schedule`、`workdeck_tick_schedules`），使任意 AI 均可在 `brief`（`schedules_due`）或 MCP 中查看与调度周期任务。
  - 内置单心跳 macOS `launchd` LaunchAgent 管理（`com.aimake.workdeck.tick`），只托管一个轻量级心跳（默认 15 分钟调用 `workdeck schedule tick`），零漂移、换电脑仅需 `git clone` 后执行一次 `workdeck schedule install-daemon`。
  - 完整接入 `workdeck sync auto` 协议路径暂存与 `export`/`import` 备份恢复，并附架构设计文档 `docs/recurring-schedules-rfc.md`。

## [1.1.0] - 2026-12-12

### Added
- **声明式扩展引擎与首个官方示例包（`annual-review`）**：
  - 支持从 `.workdeck/catalog/taxonomy.yaml` 热加载自定义产品分类与时间维度（如 `year`、`quarter`），并支持从 `.workdeck/views/*.yaml` 与 `.workdeck/extensions/*/views/*.yaml` 声明式解析分栏视图。
  - 新增 `workdeck extensions list`、`workdeck extensions init [--title annual-review]`、`workdeck views list`、`workdeck views show <VIEW_ID>` 与 `workdeck taxonomy` 命令及对应 HTTP API。
  - 内置首个纯 YAML + Markdown + `SKILL.md` 官方示例扩展包 **「年度规划与项目汇报（今年/明年）」**（非破坏性初始化，自动跳过已有文件）。
- **T3 Code 与 Orca Push 模式一键派工**：
  - `agent.draft` / `agent.open` 新增 `orca` 与 `t3code` 宿主支持：自动组装含 `TASK_ID`/`TODO_ID`、验收清单与上游交付摘要的独立 `git worktree` 派工指令与提示词，一键复制到剪贴板并尝试唤起对应桌面应用。
  - macOS 原生端任务详情新增「派发编排」菜单（`派发到 Orca Worktree` / `在 T3 Code 新建线程`），Web 端与 macOS 端执行团队宿主选择器同步支持 Orca 与 T3 Code。
- **待办认领标记（`todo.claim` / `todo.release`）**：
  - 支持任意 Agent 或执行者通过 `workdeck todo claim <TODO_ID> --actor <NAME>` 认领待办（冲突时拦截提醒），并在 Web 端与 macOS 端清晰展示认领人标记，避免多 Agent 重复撞车。

## [1.0.0] - 2026-12-12

### Added
- **首个开源正式版体验升级（大盘、上手指南与零门槛装机）**：
  - **原生全局大盘（`全局大盘`）**：双端统一呈现 KPI 概览、多 Agent 实时状态、高优待办与验收队列，一个人轻松掌控多个项目与多条 AI 产线。
  - **一键演示数据与内嵌使用指南（`使用指南`）**：开箱即可一键载入「星云笔记」示例体验完整工作流，体验后一键清空且不伤真实记录；内嵌 4 步日常闭环指南，覆盖远程指挥任意 AI 写入、AI/定时任务领取执行、全局大盘盯盘以及人工或 Computer Use Agent 验收打磨。
  - **AI 一键安装与 AI 原生扩展蓝图**：新增 `INSTALL_BY_AI.md`（复制给任意 AI 即可自动完成安装配置）、`docs/extension-architecture.md` 与 `CONTRIBUTING_FOR_AI.md`，为自定义分类/视图与 AI 协作贡献预留清晰路径。
  - **UI 质感与细节打磨**：统一松石绿主按钮质感、精简顶栏与按钮悬浮提示（Tooltip）、在 `工作区设置 → 目录与同步` 中直接展示远端同步仓库地址与分支状态，并修复侧栏底部遮挡与拖拽遮盖问题。
- **交互丝滑度与工程卫生升级（Web + macOS 双向）**：
  - **0ms 乐观更新与失败回滚**：高频动作（待办勾选 `todo.set`、开放领取 `ready`、批准方案 `approve`、验收通过 `accept`）在 Web 端与 macOS 原生端实现本地状态即时切换与动效反馈，服务端异常时自动回滚。
  - **按记录粒度并发（告别全局 `busy` 锁死）**：macOS 端用 `inFlightIDs` 替代全局 `busy` 禁用，连续处理多条待办/验收不再互相阻塞；Web 端点击列表即刻切换选中态。
  - **键盘流、骨架屏与微交互**：Web 端支持 `j`/`k`/`↑`/`↓` 列表导航、`Enter` 打开详情、`Escape` 关闭、`c` 聚焦快速记录；补齐文档加载骨架屏、详情/表单平滑入场动效、双栏滚动隔离（`overscroll-behavior: contain`）与 `prefers-reduced-motion` 降级；macOS 端抽离 `PressScaleButtonStyle` 与 `StagePillButton` 可复用触感组件。
  - **统一 `[P0]`–`[P4]` 与 `[tag]` 前缀解析**：Web（列表/阶段筛选/搜索/详情页）与 macOS（托盘列表/详情页）统一剥离 `IDEA-` 与 `TODO-` 标题中的优先级与标签前缀，渲染为结构化徽章与副标题。
  - **CI 与本地工程门禁加固**：`.github/workflows/check.yml` 补齐 `node --check ui/{app,workspace,markdown}.js` 前端语法校验，`Makefile` 改为动态解析全局 npm 路径，修复 `scripts/import_issue.py` 可执行权限并同步更新随包协调员/执行者 Skill。
- **V3.3 远端多人协作（GitHub Issue 单向入库与回写）**：
  - 新增 `.github/ISSUE_TEMPLATE/workdeck-request.yml` 结构化提单模板（支持手机/浏览器快速提报需求、Bug、决策项与验收标准）。
  - 新增零依赖脚本 `scripts/import_issue.py` 与 `.github/workflows/workdeck-issue-intake.yml` 模板：支持 Issue 自动入库到 `.workdeck`（携带 `source_channel: github-issue`、`issue_url`、`reporter`）以及任务验收后单向评论并关闭 Issue。
- **V3.2 5 阶段 Workflow 流水线、聚焦拍板与双节奏提醒**：
  - Web 端与 macOS 原生端同步上线 5 阶段可视化流水线筛选条（`① 收集` → `② 规划/待审` → `③ AI 执行中` → `④ 待我确认` → `⑤ 已完成`），带实时计数与一键阶段聚焦。
  - 将 `blocked` 与 `need_decision` 置顶为「急需拍板」暖红卡片/横幅，附一键「拍板并开放领取」与「与 WorkDeck Bot 讨论」；详情与列表完整展示 `kind`（需求/Bug/决策/杂项）、提报人/来源/审查人元数据以及可点击的 `打开 Issue ↗` 入口。
  - macOS 原生端启用双节奏提醒：仅对 `blocked` / `need_decision` / `review` 触发即时弹窗通知，常规 `verify` 交付静默累计到 Dock 角标与工作托盘徽章。
  - 双端补齐 `⌘R`（立即刷新）与 `⌘K`（全局搜索，Web 端支持 `↑↓` / `↵` 键盘直达）快捷键，全面打磨按钮按压微动效、Toast 反馈与暗色模式细节。
- **V3.1 需求单精简协议、上下文接力与通用 ACP 底座**：
  - Go `Record` / CLI / MCP / Server 与 Swift `WorkRecord` 同步新增 7 个可选元数据字段（`kind`、`reporter`、`source_channel`、`reviewer`、`verifier`、`issue_url`、`need_decision`），100% 向下兼容旧版 Markdown；`block --need-decision` 标记待决策并在 `ready`/`accept` 时自动清除。
  - `claim` 与 `poll` 领取带 `depends_on` 的任务时自动附带已完成前置任务的 `upstream` 交付摘要（`report`、`evidence`、`steps`、`doc`、`url`），实现多 Agent 上下文接力且不污染磁盘 frontmatter。
  - macOS 原生端将 `OpenCodeSession` 泛化为通用 `ACPSession`，支持在 `Codex`、`OpenCode`、`Gemini CLI`、`Claude Code`、`CodeBuddy` 之间热切并按引擎独立保存会话；主 Agent 默认命名 **`WorkDeck Bot`** 并支持按工作区自定义名称。
  - 新增 V3 架构设计文档 `docs/architecture-v3.md`。
- **V2 Phase B 多 Agent 协议底座、依赖图与性能升级**：
  - `workdeck mcp` 新增 7 个全生命周期任务工具（`workdeck_add_task` 默认落入 `backlog` 且强制 ≥1 条验收标准、`workdeck_next`、`workdeck_claim`、`workdeck_plan`、`workdeck_check`、`workdeck_report`、`workdeck_block`），覆盖从派单到交付的完整 MCP 闭环。
  - `TASK-*` 新增纯 Markdown `depends_on` 依赖字段（Go/CLI/MCP/Swift/Web 双端同步）：支持 DFS 循环依赖与自依赖拦截、`next`/`poll`/`claim` 双重前置完成门控、悬空 ID 容错加载，并在桌面端与网页端展示依赖状态与一键跳转。
  - `store.go` 只读操作降级为 `LOCK_SH` 共享锁并引入 Git 风格 racy-clean `(path, mtime, size, hash)` 读缓存；`brief` 携带 `catalogStamp` 支持 `.workdeck/catalog.json` 热更新。
  - 独立浏览器工作台支持 `@media (prefers-color-scheme: dark)` 暗色模式（含 Mermaid 图与体验入口适配）。
- **V2 Phase A 验收闭环与原生体验增强**：
  - 交付详情「一键直达体验入口」（网页端与 macOS 原生端同步支持）：自动提取并清洗 GitHub PR、在线/本机预览（标注端口）、工作区 `.md` 文档与本地路径，按优先级排序并上限展示 4 项。
  - macOS 原生待验收/待评审/受阻通知（点击直达目标记录）、零权限 Dock 红色角标（实时显示 `verify + review` 待确认数）以及前台 3 秒 / 后台 15 秒双速轮询。
  - 桌面端补齐 `WorkRecord.doc` 字段与「阅读关联文档」按钮、待办/任务行 `P0`/`P1` 优先级高亮徽章、以及条件化侧栏「同步工作区」入口。
- `workdeck open` 与 `workdeck serve --open` CLI 命令，以及 macOS 桌面端侧栏/菜单栏「在浏览器中打开」（`⌘B`）入口。

### Changed
- **Go 工程目录标准化（`chore/go-layout`）**：清理根目录散落的 20 个 `.go` 文件，根目录仅保留精简 `embed.go`；CLI 入口迁至 `cmd/workdeck/`，核心按严格无环分层拆入 `internal/{cli,server,mcp,workspace}`，同步更新 `Makefile`、`scripts/build.sh`、`scripts/package-npm.sh`、GitHub Actions CI 与 `AGENTS.md`。
- **桌面端架构与性能优化**：拆分 `WorkspaceModel` 的全局 `busy` 锁与后台 `syncing` 状态（同步不再阻塞打字与勾选待办）；缓存 `rows()` 列表与 `recentDeliveryCount` 派生状态，消除捕捉框每击键全量重算。
- 网页端记录详情（`TODO-*`、`IDEA-*`、`TASK-*`、产品、资源）支持 Markdown 渲染与零依赖 CSP 安全 Mermaid 流程图渲染。
- `workdeck mcp` 零依赖 MCP 服务（stdio + HTTP）与原生 TODO `priority`/`product` 字段支持（PR #4）。
- GitHub-backed 工作区方案落地：`sync auto` 自动同步、文档 `doc` 跳转、RFC PR 评论同步（PR #5）。
- 仓库工程规范基础设施：`Makefile`、`AGENTS.md`、PR 模板、`docs/README.md` 与 `docs/product-roadmap-v2.md` V2 演进方案。

### Fixed
- 修复 `pre-push` 钩子触发的 `Flock` 死锁，收紧同步提交范围到协议路径并清理空待办元数据。
- 加固同步路径解析、worktree rebase 中止处理、暗色模式 PR 评论框样式。

## [0.5.0-dev.1]

### Added
- 右侧栏内嵌主 Agent 对话（支持 Codex App Server 与 OpenCode ACP），按工作区与工具恢复会话。
- 以 MIT 协议开源发布 WorkDeck。

## [0.4.2-dev.1]

### Added
- 暴露标准 Agent 工作流与可移植 Worker 领取/交付命令。

## [0.4.1-dev.1]

### Added
- 打包 CLI 分发产物并完善方案评审工作流文档。
