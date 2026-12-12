# WorkDeck 开源架构与工作区蓝图设计方案

> 状态：设计草案（待评审拍板后分阶段实施）
> 关联文档：[`github-backed-workspace.md`](./github-backed-workspace.md)、[`cross-device-remote-collab-plan.md`](./cross-device-remote-collab-plan.md)、[`desktop-web-parity.md`](./desktop-web-parity.md)

## 1. 设计目标与产品定位

WorkDeck 的目标是成为一套**个人与团队都能 5 分钟开源搭建、长期可控演进的 Local-First AI 协作工作区**。

为了让外部开发者、技术团队与开源社区都能无痛采用（而不只是作者个人自用），整体架构围绕 4 个核心特质设计：

- **完整性**：覆盖从「L0 纯本地零配置试用」→「L1 本地多 AI 工具接入」→「L2 跨设备 Git 同步」→「L3 团队与云端 Agent 协同」的完整生命周期，任何阶段都自洽可用、无死胡同。
- **灵活性**：不绑架目录结构（不必固定 `~/Github`）、不绑定单一托管平台（GitHub / GitLab / Gitea / 纯本地均可）、不绑定单一 AI 宿主（Cursor / Codex / Claude / OpenCode / Gemini / ChatGPT 共用同一套 Markdown + CLI/MCP 协议）。
- **巧妙性**：程序与数据彻底解耦；蓝图采用「单一真源 + 双形态分发（GitHub 模板仓 + CLI 内嵌骨架）」，无论全新建仓还是已有本地目录原地升级，最终目录结构 100% 一致；零自建云后端、零公网隧道、日常同步零 CI 费用。
- **规整性**：清晰的「引擎层 / 蓝图层 / 工作区数据层」三层边界，清晰的 `.workdeck/` 目录契约，以及可版本化、可自检、可平滑升级的治理机制。

## 2. 三层解耦架构（覆盖个人、团队与开源协作）

WorkDeck 在开源生态中拆分为三个职责单一的层级，**工作区数据层不再限定为“个人私有层”**，而是面向多种组织形态的统一 **工作区数据层（Workspace Data Layer）**：

| 层级 | 对应载体 | 可见性 | 核心职责 | 演进与升级方式 |
| :--- | :--- | :--- | :--- | :--- |
| **引擎层（Engine Layer）** | `chicogong/workdeck` | Public (MIT) | Go CLI、MCP Server、Web 工作台、macOS 原生 App | 通过 Homebrew / npm / DMG 独立升级，不触碰用户数据 |
| **蓝图层（Blueprint Layer）** | `chicogong/workdeck-workspace-template` + CLI 内嵌骨架 | Public (Template) | 工作区标准目录骨架、协作契约、本地门禁钩子、CI 与场景 Profile | 按语义化版本演进，通过 `workdeck sync upgrade` 安全增量同步 |
| **工作区数据层（Workspace Data Layer）** | `<owner>/<workspace-repo>`（个人仓 / 团队仓 / 项目协作仓） | 按场景分级（见下表） | 存放真实业务记录（`inbox/`、`todos/`、`tasks/`、`catalog/`、`attachments/`）与工作区配置 | 纯 Markdown + Git 历史，完全归属使用者，脱离 App 亦可裸读与检索 |

### 工作区数据层的三种典型形态

| 使用形态 | 推荐仓库形态 | 权限与协作模式 | 典型场景 |
| :--- | :--- | :--- | :--- |
| **个人工作区（Solo）** | 个人账号下 **Private** 仓库（如 `alice/workdeck-data`） | 单人直推主干 + 本机 `.githooks/pre-push` 零成本校验 | 独立开发者多台 Mac + 手机 + 多 AI 工具协同 |
| **团队工作区（Team）** | 组织账号下 **Private** 仓库（如 `acme-org/eng-workdeck`） | 主干分支保护 + PR + `validate.yml` 门禁 + `CODEOWNERS`；按 `--actor` / `--reviewer` / `--assignee` 区分人类与各 Agent | 2–20 人研发小队共享任务池、方案评审与交付验收 |
| **开源项目协作区（Open / Community）** | 组织或项目下 **Public** 仓库（如 `org/proj-workdeck`） | 外部贡献者通过 Issue / PR 提建议（`kind: suggestion`）；`issue-to-workdeck.yml` 严格限制仅 `OWNER/MEMBER/COLLABORATOR` 自动落盘 | 开源项目公开 Roadmap、RFC 讨论与维护者交付透明化 |

## 3. 蓝图层（Blueprint Layer）深度设计

蓝图层是“让别人也能优雅搭建”的关键枢纽。它不能只是一个静态示例仓库（否则老用户无法升级、已有本地数据的用户无法接入，且极易与主仓代码漂移）。

### 3.1 蓝图分层：通用核心底座 + 可选场景模块（Profiles）

将蓝图拆为**核心底座（Core）**与**按需启用的扩展模块（Add-ons）**，避免个人用户被一堆团队文件淹没，也避免团队用户缺治理配置：

```text
workdeck-workspace-template/
├── workdeck.version                    # [Core] 协议版本声明（WorkDeck/1）
├── .workdeck-blueprint.json            # [Core] 蓝图版本与已启用模块清单（供 upgrade / doctor 识别）
├── .gitignore                          # [Core] 严格隔离本机运行态、锁文件与缓存
├── AGENTS.md                           # [Core] 统一的人类与多 Agent 写入/分工/附件护栏契约
├── README.md                           # [Core] 工作区上手说明与常用命令
├── .githooks/
│   └── pre-push                        # [Core] 零成本本机推送前校验钩子（拦截脏文件与损坏记录）
├── inbox/.gitkeep                      # [Core] 原始想法与外部建议（kind: suggestion）
├── todos/.gitkeep                      # [Core] 轻量待办清单
├── tasks/.gitkeep                      # [Core] 派工任务、方案、交付证据与验收步骤
├── catalog/.gitkeep                    # [Core] 产品档案、资源指针与 Agent 档案
├── attachments/.gitkeep                # [Core] 验收截图附件目录（内置 5 MiB 与禁视频护栏）
├── .agents/
│   └── skills/
│       └── workdeck-todo/SKILL.md      # [Core] Agent 自动发现的随仓 Skill
└── .github/                            # [Add-on: github] GitHub 异步协作与门禁模块
    ├── ISSUE_TEMPLATE/
    │   └── quick-capture.yml           # 手机/浏览器结构化快速提报表单
    ├── PULL_REQUEST_TEMPLATE.md        # [Add-on: team] 团队/云端 Agent 修改 TASK 的 PR 模板
    ├── CODEOWNERS.example              # [Add-on: team] 团队审阅人示例（按需重命名为 CODEOWNERS）
    └── workflows/
        ├── validate.yml                # 仅 PR + 手动触发的协议门禁（日常 push 0 消耗）
        └── issue-to-workdeck.yml       # Issue 自动入库、自检、回帖编号并关闭
```

`.workdeck-blueprint.json` 示例（极简、可读、用于后续升级与巡检）：

```json
{
  "blueprint_version": "1.0.0",
  "profile": "solo",
  "addons": ["github"],
  "managed_files": [
    ".gitignore",
    ".githooks/pre-push",
    ".github/workflows/validate.yml",
    ".github/workflows/issue-to-workdeck.yml"
  ]
}
```

### 3.2 单一真源 + 双形态分发（杜绝两份模板漂移）

蓝图层同时服务两种入口，但必须保持 **100% 同源**：

1. **形态一：GitHub 公开模板仓（`chicogong/workdeck-workspace-template`）**
   - 面向浏览器新用户：打开仓库点 **Use this template** → 选个人或团队组织、选 Private/Public → `git clone` 到本地即用。
   - 作为**唯一公开模板样板**，严禁包含任何个人路径（如私有 `catalog.json`）或业务记录。
2. **形态二：引擎内嵌骨架（`workdeck` 主仓 `internal/blueprint/assets/`，通过 Go `embed` 打包）**
   - 面向已有本地数据的用户、离线用户，或使用 GitLab / Gitea / 自建 Git 的团队。
   - 执行 `workdeck sync init [--profile solo|team] [--addon github|none]` 即可把同一套蓝图骨架写入现有工作区。
3. **防漂移机制**：
   - 在 `workdeck` 主仓提供单一同步/校验脚本（如 `scripts/sync-blueprint.sh` 与 CI 校验），保证 `internal/blueprint/assets/` 与 `workdeck-workspace-template` 的核心文件完全一致；
   - **自用即 1 号样板（Dogfooding）**：作者自身的工作区数据仓严格由蓝图派生与升级，任何规则演进遵循 **「改蓝图 → 同步内嵌骨架 → 升级自有工作区 & 发布社区」** 单向流。

### 3.3 三层文件边界契约（工作区内部规整性）

| 目录/文件层 | 包含内容 | 同步策略 | 升级覆盖策略 |
| :--- | :--- | :--- | :--- |
| **业务协议层** | `inbox/`、`todos/`、`tasks/`、`catalog/`、`attachments/`（<= 5 MiB、禁视频）、`catalog.json`（仅相对路径） | `workdeck sync auto` 自动暂存与同步 | **永不触碰** |
| **蓝图治理层** | `.gitignore`、`.githooks/pre-push`、`.github/workflows/*`、`AGENTS.md`、`.workdeck-blueprint.json` | 随 Git 仓同步，低频变更 | `init` 只补不盖；`upgrade` 仅更新 `managed_files`（修改过的文件展示 diff 供确认） |
| **本机运行态层** | `.DS_Store`、`*.tmp`、`.workdeck-pending.json`、`.coordinator-chat.lock`、`coordinator-thread`、`coordinator-provider`、`catalog-index.json` | 严格 `.gitignore`，绝不入仓 | 由本机 App/CLI 自动维护 |

## 4. 渐进式上手与双路径接入流程

不强迫用户在第 1 分钟就理解 Git、Actions 和 MCP，按实际需要分 4 级渐进解锁：

```mermaid
flowchart TB
    L0["L0 本地零配置 (1 分钟)<br/>安装 App / CLI -> 选目录即记想法与待办"] --> L1["L1 接入本地 AI 工具 (3 分钟)<br/>一键装 Skill / 配置 workdeck mcp (stdio)"]
    L1 --> D{"需要多设备 / 团队协作?"}
    D -- "暂不需要" --> Daily["日常节奏: 全局大盘只读观测 + 最后一步验收"]
    D -- "路径 A: 全新建仓" --> PA["GitHub Use this template (Solo / Team)<br/>git clone -> workdeck workspace.use"]
    D -- "路径 B: 已有本地数据 / 非 GitHub" --> PB["workdeck sync init --profile solo|team<br/>原地只补不盖写入蓝图 -> 绑定任意 Git 远端"]
    PA --> L2["L2 跨设备 & 手机同步<br/>workdeck sync auto + pre-push 零成本校验"]
    PB --> L2
    L2 --> L3["L3 团队 & 云端 Agent 协同 (可选)<br/>Branch + PR + validate.yml + suggestion 收件箱 + Draft PR 评审"]
    L3 --> Daily
```

### 两条接入路径对比

| 维度 | 路径 A：模板仓一键派生 | 路径 B：本地原地升级（`workdeck sync init`） |
| :--- | :--- | :--- |
| **适用人群** | 新建团队工作区、或一开始就确定用 GitHub 同步的新用户 | 先在本地试用攒了数据、或使用 GitLab / Gitea / 自建 Git 的用户 |
| **操作步骤** | 1. 点 `Use this template` 建仓<br/>2. `git clone` 到本地<br/>3. 打开 WorkDeck 指向该目录 | 1. 在现有工作区点「配置跨机同步」或跑 `workdeck sync init`<br/>2. 自动补齐蓝图文件并启用 `pre-push`<br/>3. 绑定远端 URL（或 `gh` 一键建仓）并首推 |
| **最终目录结构** | 标准蓝图结构 | 与路径 A **100% 一致** |

## 5. 产品内引导与生命周期运维（CLI + App/Web 联动）

要让外部用户不翻长文档也能搭起来，产品本身需要闭环三个轻入口：

1. **客户端「未配置远端」引导卡片**（Web 同步卡片 + macOS 设置页）：
   - 当检测到当前工作区未绑定 Git 远端时，不再只显示冷冰冰的「未配置远端」，而是直接提供两个清晰动作：
     - **「原地初始化同步（保留当前数据）」** → 引导运行或调用 `sync init`；
     - **「查看 GitHub 模板仓 ↗」** → 直达 `workdeck-workspace-template`。
2. **蓝图平滑升级命令（`workdeck sync upgrade`）**：
   - 对比 `.workdeck-blueprint.json` 中的 `blueprint_version` 与当前 CLI 内嵌蓝图版本；
   - 默认 `--dry-run` 展示哪些治理文件有更新（如新护栏、新 workflow），确认后仅更新未手工魔改的托管文件，绝不动业务记录与用户自定义 `AGENTS.md` 段落。
3. **工作区健康巡检（`workdeck doctor`）**：
   - 一条命令检查 5 项健康度并给出修复建议：
     1. 协议文件完整性（`workdeck.version` 与全部 Markdown frontmatter）；
     2. `.gitignore` 有效性（确认无运行态/锁文件被误追踪）；
     3. `.githooks/pre-push` 是否已激活（`core.hooksPath`）；
     4. `attachments/` 是否存在超 5 MiB 或视频类大文件；
     5. 蓝图版本是否落后于当前 CLI 内嵌版本。

## 6. 分阶段实施路线（评审通过后执行）

| 阶段 | 交付内容 | 验收标准 |
| :--- | :--- | :--- |
| **Phase 1：蓝图定型与目录规整** | 1. 将 `workdeck-workspace-template` 迁至 `products/open-source/workdeck-workspace-template`；<br/>2. 升级蓝图文件：补齐 `.workdeck-blueprint.json`、`attachments/.gitkeep`、`.gitignore` 完整项、`AGENTS.md`（个人/团队双场景 + 附件 5 MiB 护栏 + `suggestion` 规范）、`PULL_REQUEST_TEMPLATE.md`、`CODEOWNERS.example` 与加固版 `issue-to-workdeck.yml`；<br/>3. 同步更新主仓 `README.md` / `README.en.md`。 | 公开模板仓在 GitHub 上 `Use this template` 可直接跑通 Solo 与 Team 两种场景，无任何个人隐私或硬编码路径。 |
| **Phase 2：内嵌蓝图与 `sync init` 原地升级** | 1. 在 `workdeck` 主仓新增 `internal/blueprint`（Go `embed`）与 `scripts/sync-blueprint.sh` 一致性校验；<br/>2. 实现 `workdeck sync init [--profile solo\|team] [--addon github\|none]` 与单元测试（只补不盖、自动配置 `pre-push`）；<br/>3. 在 Web 同步卡片与 macOS 设置页补齐「未配置远端」时的模板与初始化引导。 | 已有本地数据的用户 1 条命令即可无痛升级为标准蓝图工作区；`go test ./...` 与一致性校验全绿。 |
| **Phase 3：样板自举与运维闭环** | 1. 将自有 `~/Github/.workdeck` 严格对齐蓝图并推送到目标工作区仓，实测双机同步 + 手机 Issue 收集；<br/>2. 补齐 `workdeck doctor` 5 项巡检与 `workdeck sync upgrade` 蓝图升级能力；<br/>3. 落地桌面端通过 `EmbeddedPanel` 复用 Web 全局大盘。 | 自有工作区作为 1 号样板跑通全链路；`workdeck doctor` 输出全绿。 |
