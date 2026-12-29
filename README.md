# WorkDeck

简体中文 · [English](README.en.md)

[![CI](https://github.com/chicogong/workdeck/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/chicogong/workdeck/actions/workflows/check.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-146554)](LICENSE)
[![Release](https://img.shields.io/badge/release-v1.9.3-146554)](https://github.com/chicogong/workdeck/releases/tag/v1.9.3)
[![Mac app](https://img.shields.io/badge/Mac_app-Apple_Silicon-333333)](https://github.com/chicogong/workdeck/releases)
[![CLI](https://img.shields.io/badge/CLI-macOS_%7C_Linux-29495a)](packaging/npm/README.md)

把随口想到的一件事交给 Agent，几天后打开 Mac，仍能看到是谁接了、做到了哪一步，以及自己该试什么。WorkDeck 把这段过程保存在本机的一组 Markdown 文件里。

![WorkDeck 全局大盘：3 秒看清所有产品进度、Agent 状态、高优待办与待拍板队列](docs/images/dashboard-v1.png)

*图中「星云笔记」为内置一键演示数据，可随时一键清空且不影响真实记录。*

## 零门槛上手：让你的 AI 帮你装好

不想手动折腾 `git clone`、目录初始化或 MCP 配置？把本仓库的 [`INSTALL_BY_AI.md`](INSTALL_BY_AI.md) 交给 **Cursor / Claude Code / Codex / Gemini / OpenCode**，直接发送：

> 帮我按照 WorkDeck 仓库里的 `INSTALL_BY_AI.md` 在本机安装并配置 WorkDeck：全程由你执行，先用大白话问我是仅本机使用还是多端/团队共享、是否放入演示示例数据，然后建好工作区并打开界面。

第一次使用先看[一页指南](docs/guide.md)。想让 AI 远程记待办，见[手机、iPad、电脑和云端操作指南](docs/remote-and-agents-guide.md)，含 Cursor、Gemini、Codex、Claude Code 和 Copilot 的使用方法。

编排器对接见[集成文档](docs/orchestrator-integration.md)。自定义扩展与协作贡献见[扩展架构](docs/extension-architecture.md)和[贡献指南](CONTRIBUTING_FOR_AI.md)。

## 为什么做 WorkDeck

对话适合讨论，代码仓库适合保存实现。但跨几个工具推进同一个产品时，一条语音想法、某次领取和最后一份体验说明往往散在三个地方。隔天回来，最费时间的是重新找出当时决定了什么，还差谁确认。

| 遇到的事 | 在 WorkDeck 里怎么处理 |
| --- | --- |
| 随手说了三个想法，只有一个值得现在做 | 先保存原话。协调员提出任务包，你预览后只开放选中的任务。 |
| 两个工具同时看到了同一项工作 | 它们定时调用同一个 CLI。在同一台机器的同一数据目录，一次领取同时登记所有者；已有任务的执行者跳过本轮。 |
| 收到一句「做完了」，还得追问怎么试 | 交付时填写结果、证据和体验步骤。你在同一窗口验收、退回或委派独立复核。 |
| 换了工具，讨论背景和产品方向跟着丢失 | 产品档案关联蓝图、仓库和事项。下一个工具可从相同的文件和编号接手。 |

### 从想法到验收

工作托盘记录原话 → 主 Agent 整理并等待开放 → 执行者领取 → 复杂任务先审方案 → 执行并提交证据 → 人体验并确认。个人待办可以直接勾选完成。

设计上，人做取舍和验收，工具负责执行。Mac 右栏通过本机的 Codex 或 OpenCode 提供内嵌对话，执行工具使用各自的定时任务，两个 Skill 描述角色，Go CLI 负责领取与状态校验。Mac 界面和浏览器界面都读取同一份记录。跨机器使用 Git 或 ZIP 交接，同一时间由一台机器执行。

![WorkDeck 提交历史与实时完成时间线：融合 Git 提交、Bot 头像归属与主动发现闭环统计](docs/images/timeline-v1.9.png)

![WorkDeck 交付验收视图：结果摘要、验收清单、体验步骤与可视化流转时间线同屏展示](docs/images/review-v1.png)

![WorkDeck 内置使用指南：一键复制 AI 接入指令与一键载入或清空演示数据](docs/images/guide-v1.png)

## 获取正式版（v1.9.3）

[Codex 后台接单与验收](docs/codex-worker.md)支持按产品和优先级分派任务。编码任务会在本机授权仓库的独立工作树中执行，交付后由另一位验收人复测。

- **Mac 应用**适用于 Apple Silicon、macOS 13 及以上。解压 ZIP 后打开 WorkDeck.app。开发包使用 ad-hoc 签名，尚未经过 Apple 公证。[下载 v1.9.3](https://github.com/chicogong/workdeck/releases/tag/v1.9.3)
- **CLI** 支持 macOS 和 Linux 的 arm64、x86_64。运行 `npm install -g workdeck@latest` 安装公共 npm 稳定版，再用 `workdeck --version` 核对版本。离线安装可先在有网络时运行 `npm pack workdeck@latest` 下载 npm 安装包 `workdeck-<版本>.tgz`，再在离线机器上运行 `npm install -g ./workdeck-<版本>.tgz`（GitHub Release 目前只附带 Mac 应用 ZIP 和校验文件，不含 `.tgz`）。Mac 应用已自带 CLI。[公共 npm 包](https://www.npmjs.com/package/workdeck) · [包说明](packaging/npm/README.md)

想先体验，可以直接用临时目录：

```sh
demo=$(mktemp -d)
workdeck --dir "$demo" init
workdeck --dir "$demo" inbox add --body '试试把海岸路线保存到离线地图'
workdeck --dir "$demo" brief
```

## 打开应用

在本仓运行下列命令。开发构建需要 Go 1.25 或更新版本及 macOS Swift 编译器。构建好的应用内含 CLI，使用时无需安装 Go、Node 或 Python。

```sh
./scripts/build.sh
open build/WorkDeck.app
export PATH="$PWD/build:$PATH"
workdeck brief
```

默认工作区是 `~/Github`。产品和资料从根目录的清单读取，想法、待办、任务和 Agent 记录集中在 `~/Github/.workdeck/`。打开「工作区设置」（⌘,）查看两个完整路径，或选择另一个根目录。CLI 的 `workdeck workspace.paths` 显示同一选择，`workdeck workspace.use --path /path/to/root` 切换它。显式传入 `--dir` 或 `WORKDECK_HOME` 仍可直接使用独立的数据目录。

从旧版升级时，先退出旧版 App 和执行者。首次打开默认根目录会在目录锁内复制原默认工作区，保留原件和记录编号。目标已有工作区时直接使用它。旧默认位置 `~/Library/Application Support/WorkDeck/Workspace` 作为升级备份保留。切换自定义根目录时，WorkDeck 在 Application Support 中用 `root.json` 记住选择。已有自选数据目录可以继续打开。网页模式运行 `workdeck serve`，在本机浏览器打开终端输出的完整地址；退出该进程即关闭服务。

## 使用 Mac 工作托盘

左栏选择工作托盘、产品或资料库。中栏用方向键或鼠标选择事项，右栏显示当前事项的内容和下一步操作。两条系统分隔线可直接拖动。点工具栏侧栏按钮可腾出阅读空间。

- **收集**。在记录框输入原话，按 Return 保存。⌘N 聚焦记录，⌘F 搜索当前列表。将选中的文字、链接或 Finder 文件拖入清单也能记录，文件以位置引用保存。
- **安排**。把想法拖到「个人待办」，或在右栏点「列为待办」。再次转换会定位已有关联待办。将一条个人待办拖到另一条前面可调整顺序，复选框或空格键勾选完成。已处理事项从列表选项查看。
- **验收**。打开托盘时优先选中待决定的事项。方案或交付正文、体验步骤和证据显示在右栏，批准、验收、退回和独立验收按所选状态提供。
- **助手巡检与 AI 参谋简报**。左栏「助手」拆分为 **巡检** 与 **对话** 双标签：巡检页上层为 0ms 本地「卡点雷达」（受阻、待验收、待审方案与告警），下层为纯 BYOA 异步「AI 参谋简报」（默认复用本机 `opencode run --archived`，可通过 `.workdeck/triage-config.json` 指定模型或直连兼容 API），自动提炼 **重点关注**、**风险预警** 与 **交 Agent 交叉代审**（防同人自审），不阻塞、不污染对话记录。详见[AI 参谋简报架构设计](docs/triage-engine-byoa-rfc.md)。
- **协作**。选择执行者后，只显示该执行者的工作。在「助手 → 对话」可直接发起多轮对话，可选本机 Codex 或 OpenCode，分别保存会话，支持流式回复、停止、审批和重开续聊。使用 Codex 时，第一条消息发出后可在 Codex 搜索 `WorkDeck ·` 和首句关键词，或在回复结束后点「在 Codex 打开」续聊。其他宿主仍可从对话选项打开。
- **浏览产品**。选择产品即可查看定位、蓝图、下一步、关联事项和真实仓库路径。资料库支持同页阅读 Markdown；列表选项可展开按工作区分区排列的仓库与历史事项。[WorkDeck 产品蓝图](BLUEPRINT.md)

窗口、分栏、列表、搜索、复选框与主要操作使用 AppKit 和 SwiftUI，支持 5 阶段流水线筛选、乐观更新即时反馈与按记录粒度并发操作。Markdown 表格和多字段编辑沿用内嵌 WebKit 阅读器及表单。浏览器工作台可通过 `workdeck serve` 或 `workdeck open` 打开，支持暗色模式、文字与链接拖入、想法转待办、待办排序以及键盘导航（`j`/`k` 移动、`Enter` 打开、`Escape` 关闭、`c` 快速记录、`⌘K` 搜索、`⌘J` 对话、`⌘R` 刷新）。

### Agent 接入

这里的 Super Agent 指协调角色。主 Agent 和你讨论方向，把工作整理成有验收条件的任务；每个执行工具按自己的周期领取并交付。打开「工作区设置 → Skill 与工作流程」可直接读到完整流程和两个随包 Skill。终端使用 `workdeck workflow`、`workdeck skills.show --title workspace-coordinator` 或 `workdeck skills.show --title workspace-worker`。安装 CLI 后，日常命令使用 `workdeck`，独立 Mac 应用仍自带匹配版本。[工作流程与设计参考](docs/agent-workflow.md) · [协调员 Skill](skills/workspace-coordinator/SKILL.md) · [执行者 Skill](skills/workspace-worker/SKILL.md)

「工作区设置 → Skill 与工作流程」检查当前工作区、所属 Git 项目及用户和系统目录中的安装文件，并与包内版本比较。点击「安装到当前工作区」只在该数据目录的 `.agents/skills/<名称>/SKILL.md` 安装选中的 Skill。已有不同版本会保留。安装状态表示磁盘文件的检测结果，宿主启用状态以其自身设置为准。每个执行工具可以设置自己的定时任务。选中执行者后点「复制定时任务指令」，在宿主中指定周期。每次 `poll` 同时记录检查时间并尝试领取一项。返回 `claimed` 才开工，`idle` 表示没有符合条件的任务，`busy` 表示该名称已有执行中的任务。工具意外退出时，核对后可在托盘收回领取。

```sh
workdeck inbox add --body '先把登录体验走通，视觉改版以后再做。'
workdeck inbox prompt IDEA编号
workdeck inbox preview IDEA编号 --file pack.json
workdeck inbox apply IDEA编号 --file pack.json --actor coordinator
workdeck ready TASK编号 --actor coordinator
workdeck poll --actor codex
workdeck show TASK编号
workdeck check TASK编号 --index 1 --actor codex
workdeck report TASK编号 --actor codex --note '实际结果' --evidence '验证记录' --steps '入口、操作、预期现象'
```

将占位编号替换为命令返回的实际 ID。返回值默认是 JSON，`inbox prompt` 默认输出文本。完整参数见 `workdeck help`。P0 至 P3 按优先级进入常规查询，`next --idle` 同时纳入已开放的 P4。执行中可以用 `progress`、`block` 或 `release`。执行者异常退出时，核对其已停止，可在客户端「收回领取」；CLI 等价操作为 `reclaim TASK编号 --actor human --revision 当前修订 --note 原因`。

### 周期性任务（`SCHED-*` · 跨设备 / 多 AI）

所有周期规则作为纯 Markdown 模板保存在 `.workdeck/schedules/SCHED-*.md`，随 Git 同步到任意电脑，任何接入 CLI 或 MCP 的 AI 都可读取 `workdeck brief`（`schedules_due`）与 `workdeck schedule list`：

- **固定日历型（`fixed`）**：支持标准 5 段 Cron 与可读简写（`daily@09:00`、`weekdays@09:00`、`weekly@mon 09:00`、`monthly@1 09:00`、`hourly`），支持 `miss_policy`（`catch_up_once` / `skip`）。
- **完成后顺延型（`after_completion`）**：支持 `12h`、`7d`、`2w`、`1m`，在对应 `TODO-*` / `TASK-*` 关闭后自动按实际完成时间顺延下一次到期。
- **弹性周期窗口型（`flexible`）**：支持 `daily`、`weekly`、`biweekly`、`monthly`、`quarterly`，在窗口内灵活完成即可。
- **运行态管理与 Agent 认领标识**：Web 端与 macOS 原生 App 的「周期任务」页与「全局大盘」会实时标注当前是否在运行及具体认领执行的 Agent（如 `● 运行中 · claude-code`），并支持按 `运行中 / 未运行` 筛选；对未运行或暂停中的周期，可直接一键 `立即运行`（CLI：`workdeck schedule run` / MCP：`workdeck_run_schedule`）、`暂停` 或 `编辑`。
- **中英文界面设置**：Web 顶栏 `⚙` 设置抽屉与 macOS 原生 App 设置页均支持 `简体中文 / English` 即时切换并本地记忆偏好，不改动工作区原始记录。

```sh
workdeck schedule add --title '每周依赖安全巡检' --body '检查依赖漏洞与构建' --mode fixed --spec 'weekly@mon 09:00' --target todo
workdeck schedule add --title '清理临时构建产物' --body '完成后 14 天再提醒' --mode after_completion --spec 14d --target todo
workdeck schedule run SCHED编号      # 手动立即运行一次（未运行时派生新实例）
workdeck schedule tick --dry-run
workdeck schedule install-daemon   # macOS 单心跳 launchd（com.aimake.workdeck.tick），换电脑只需运行一次
```

完整架构与跨设备防重复设计见 [`docs/recurring-schedules-rfc.md`](docs/recurring-schedules-rfc.md)。

### 异常信号与本地通知（`NOTICE-*` · `Notifier`）

站点巡检、CI 告警等高频信号与可执行任务分层解耦，正常心跳零 Git 噪音，只在异常边沿触发提醒：

- **正常心跳不污染仓库**：`status=ok` 仅更新本地 `.runtime/probes.json`（自动加入 `.git/info/exclude`，`syncInit` 写入 `.gitignore`），不生成 Markdown。
- **异常去重与防抖**：`status=fail` 按 `key` 聚合，连续失败达到阈值才写入 `notices/NOTICE-<16-hex>.md`；Web 端在有活跃告警时于顶部展示紧凑横幅，支持一键 **升级待办**、**暂缓 24h**、**关闭**。
- **本地多通道推送**：通道配置存放在 `~/.config/workdeck/notifiers.yaml`（可用 `WORKDECK_NOTIFIERS_CONFIG` 覆盖），支持 **Bark**、**Webhook** 与 **macOS 系统通知**，密钥永不入 Git；支持静默时段与 `critical` 穿透。
- **内部任务流转提醒**：任务 `report`（待验收）或 `block`（受阻/急需拍板）时直接发送边沿通知，不落盘 `NOTICE-*.md`（设 `WORKDECK_DISABLE_INTERNAL_NOTICES=1` 可关闭）。

```sh
workdeck notice report --key site:example --status fail --severity critical --title 'example HTTP 502' --threshold 2
workdeck notice report --key site:example --status ok    # 自动恢复并触发恢复通知
workdeck notice list --state open
workdeck notice promote NOTICE编号 --target todo --priority P1
workdeck notifier status
workdeck notifier test --channel bark --severity info
```

完整设计与配置示例见 [`docs/notice-and-notifiers-rfc.md`](docs/notice-and-notifiers-rfc.md)。

### 工作区来源

目录与 App 共用当前根目录，可用 `WORKDECK_CATALOG` 或 `--catalog-root` 覆盖。首次初始化从工作区发现仓库与 Markdown，索引写在数据目录的 `catalog-index.json`。设置中的「重新扫描工作区」和 `workdeck catalog.scan` 都能刷新。手工指定的来源单独保存在 `.workdeck/catalog.json`。示例见[目录来源配置](docs/catalog.md)。查看远端 PR 和 Issue 需要已登录的 `gh`，各返回最多 20 条。云盘、部署和其他资源可登记为 HTTPS 指针。

## 保存、同步与恢复

`workdeck.version` 标识专用工作区。`inbox/`、`todos/`、`tasks/`、`schedules/`、`notices/`、`catalog/` 保存每条记录的 Markdown。YAML 文件头保存稳定编号、状态、修订和事件，正文保存需求、复选框、方案、报告和体验步骤。可以查看 Git 差异；手工编辑请保留段落标记，并避开正在写入的 Agent。App 与 CLI 通过同一个目录锁串行化读写，未完成的批量写入会在下一次访问时重放。

通过「文件 → 导出工作区备份」保存 ZIP，或在 CLI 中运行：

```sh
workdeck export --path workdeck-backup.zip
workdeck --dir /path/to/new-workspace init
workdeck --dir /path/to/new-workspace import --path workdeck-backup.zip
```

恢复只写空白工作区。导出只含协议记录，产品源码、附件原件、Git 历史、目录中额外文件不在包内。任务正文中自行填写的信息会随记录导出。恢复时正在执行的任务进入阻塞状态，确认原执行者停止后可再次开放。原始数据与 ZIP 均保存在用户选择的位置。

电脑在线时可连接原有 AI 会话，电脑关机时可选已配置 WorkDeck 的云环境。让 AI 用 CLI 查重、写入并返回编号。跨设备共享时，把数据目录单独放入私有 Git 仓库，或从 [workdeck-workspace-template](https://github.com/chicogong/workdeck-workspace-template) 创建私有副本。检查模板自带的工作流，日常记待办和同步无需 Issue 或 GitHub Actions。

WorkDeck 默认自动刷新本机数据，并可在桌面端设置中按需开启可选的 fast-forward 自动 pull（远端有冲突或本地工作区不干净时自动跳过）。手动拉取时，确认数据分支和上游正确后，在干净的工作区运行 `workdeck sync pull`。核对本次改动后用 `workdeck sync auto` 自动提交并推送，再从另一端拉取并按 ID 回读。没有上游时可能只完成本地提交。详见[多机同步验收清单](docs/cross-device-remote-collab-plan.md)和[本地 MCP 与 GitHub 模板设计](docs/github-backed-workspace.md)。

## 验证

```sh
./scripts/build.sh
go test -race ./...
go vet ./...
node --check ui/app.js && node --check ui/workspace.js && node --check ui/markdown.js
python3 scripts/test_flow.py
WORKDECK_TEST_OPENCODE="$(command -v opencode)" swift test
NODE_PATH="$(npm root -g)" node scripts/test_ui.cjs
WORKDECK_TEST_OPENCODE="$(command -v opencode)" swift scripts/test_desktop.swift
```

OpenCode 集成测试使用已安装的 CLI（CI 固定为 2.4.3）、临时账户目录和本机模拟模型。省略 `WORKDECK_TEST_OPENCODE` 可只跑 Codex 夹具与其余回归。

网页测试使用 Playwright 和本机 Google Chrome。桌面测试使用 macOS 辅助功能操作独立测试窗口，从应用包内 CLI 回读写入数据，需测试宿主已获辅助功能权限。CLI 测试使用临时目录及本地 bare Git 仓库；界面测试通过真实网页操作和独立 CLI 进程衔接，截图在 `build/ui-smoke.png`。本机模型接口测试使用受控的 Ollama 格式响应。

[首版设计评审](DESIGN.md)


## 打包

运行 `./scripts/package-npm.sh` 生成包含四种原生可执行文件的 CLI 安装包。安装 GitHub Packages 版本时，使用有包读取权限的账户运行 `npm install -g @chicogong/workdeck@dev --registry=https://npm.pkg.github.com`。

[GitHub 开发版本](https://github.com/chicogong/workdeck/releases) 提供 Mac 应用 ZIP 和 SHA-256 文件。版本号由 `VERSION` 记录，CLI 的 `--version` 显示完整预览版本。构建机器使用本地 ad-hoc 签名，此开发包尚未经过 Developer ID 签名与 Apple 公证。

```sh
./scripts/package-dev.sh
```

本机重建图标使用 `scripts/make-icon.sh`。应用图标、网页图标均从仓库内的原始工作托盘图生成。[图标源文件](artwork/WorkDeck.png)

## 许可证

WorkDeck 代码、文档和随附素材采用 [MIT 许可证](LICENSE)。使用名称或 Logo 时请清楚标明发布者。Mac 和 npm 安装包随附第三方许可声明。
