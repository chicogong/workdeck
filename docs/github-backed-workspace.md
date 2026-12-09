# WorkDeck 方案设计：本地 MCP + GitHub 模板仓库双层互补架构

> 状态：评审已定稿，Phase 1（模板仓）与 Phase 2（自动同步 / UI 标签与文档跳转 / RFC PR 评论同步）已完成实现
> 关联代码：`store.go`、`transfer.go`、`mcp.go`、`pr_comments.go`、`BLUEPRINT.md`、`DESIGN.md`

## 1. 背景与设计目标

WorkDeck 的核心定位是**面向多产品、多 AI 工具个人开发者的本地优先（Local-First）共享工作区**。在多端实际协作中，存在两类天然张力：

1. **本地高频端**（WorkDeck 桌面托盘、Cursor、agy、Codex、Gemini App）：需要毫秒级读写、离线可用、本机文件锁保护与结构化工具协议。
2. **云端与多端协作场景**（ChatGPT Web、Claude Web、GitHub Copilot Coding Agent、手机离线随手记、小团队协作者）：无法直接访问本机目录，但若为个人本地工具自建云后端、公网 Remote MCP 隧道和 OAuth 2.1 鉴权，运维成本高且违背 Local-First 初衷。

本方案的目标是引入**「本地实时层 + GitHub 异步协作层」双层互补架构**：

- **零自建后端、零公网隧道**：复用 GitHub 原生的私有仓库、OAuth 鉴权、权限管理、Actions 门禁、Issue 与 PR 机制。
- **不牺牲本地手感**：日常读写仍发生在本地 `.workdeck/`（通过 CLI、`workdeck mcp` stdio 和桌面端），GitHub 负责异步同步、云端 Agent 接入与多人协作。
- **对外极低分发门槛**：外部开发者通过 GitHub 模板仓库（`Use this template`）30 秒即可创建自己的私有 WorkDeck 工作区。

## 2. 双层互补架构

```mermaid
flowchart LR
    subgraph Local["本地实时层 (Mac 毫秒级读写)"]
        App["WorkDeck 桌面托盘"]
        MCP["workdeck mcp (stdio) / CLI"]
        LocalAgents["Cursor / agy / Codex / Gemini App"]
        Store[("~/Github/.workdeck (独立 Git 仓)")]
        LocalAgents --> MCP --> Store
        App --> Store
    end

    subgraph GitHub["GitHub 异步协作层 (Private Repo from Template)"]
        Repo["私有工作区仓库"]
        CI["Actions: validate.yml (协议门禁)"]
        IssueFlow["Actions: issue-to-workdeck (离线手机收集)"]
        CloudAgents["ChatGPT / Claude / Copilot / 协作者"]
        CloudAgents -->|"PR / Issue"| Repo
        Repo --> CI
        Repo --> IssueFlow
    end

    Store <-->|"workdeck sync (pull --rebase / push)"| Repo
```

### 职责分工矩阵

| 场景 | 承载层 | 接入方式 | 优势 |
| :--- | :--- | :--- | :--- |
| 本地高频读写、任务拆解与桌面验收 | 本地层 | `workdeck` CLI / `workdeck mcp` (stdio) / Mac App | 5ms 落盘、离线可用、`Flock` 原子保护 |
| ChatGPT / Claude / Copilot 等云端 Agent | GitHub 层 | 直接连接私有工作区仓库 | 复用 GitHub 原生鉴权与连接器，免维护 Remote 隧道 |
| 手机随手收集 | 本地层 + GitHub 层互补 | Mac 在线走本机代理（如轻舟）；Mac 离线走 GitHub App 开 Issue | 全天候不漏记，离线收集由 Actions 自动规范化落盘 |
| 多人协作、方案评审、交付审计 | GitHub 层 | Branch + PR + `validate.yml` + GitHub Review | 天然具备权限隔离、评论讨论与完整审计历史 |

## 3. 与现有 WorkDeck 存储协议的兼容性

核对现有代码实现，模板仓库方案与当前协议 **100% 向下兼容**：

1. **`transfer.go`（`gitSync`）**：已明确要求 WorkDeck 数据目录本身必须是独立 Git 仓库的根（`real == top`）。将模板仓库生成的私有仓直接 `git clone` 到 `~/Github/.workdeck`（或任意独立数据目录）即可直接使用 `workdeck sync`，不会污染父目录 `~/Github`。
2. **`store.go`（`readStore` / `initDir`）**：`readStore` 仅扫描 `inbox/`、`todos/`、`tasks/`、`catalog/` 四个子目录下的 `*.md` 文件；当根目录已存在 `workdeck.version`（`WorkDeck/1`）时，`initDir` 直接返回成功。因此模板仓库根目录放置 `.github/`、`AGENTS.md`、`.agents/`、`README.md` 不会干扰任何现有读写或备份流程。

## 4. 模板仓库 `workdeck-workspace-template` 设计

新建一个公开的 GitHub Template Repository（用户点击 **Use this template** 创建自己的 **Private** 仓库）：

```text
workdeck-workspace-template/
├── workdeck.version
├── .gitignore
├── README.md
├── AGENTS.md
├── .agents/
│   └── skills/
│       └── workdeck-todo/
│           └── SKILL.md
├── inbox/.gitkeep
├── todos/.gitkeep
├── tasks/.gitkeep
├── catalog/.gitkeep
└── .github/
    ├── ISSUE_TEMPLATE/
    │   └── quick-capture.yml
    └── workflows/
        ├── validate.yml
        └── issue-to-workdeck.yml
```

### 4.1 `.gitignore` 规范（隔离本机运行态）

Git 只追踪纯净的协议记录与工作区配置，必须忽略所有本机运行态、锁文件和缓存：

```gitignore
.DS_Store
.workdeck-pending.json
.coordinator-chat.lock
coordinator-thread
catalog-index.json
```

### 4.2 `AGENTS.md` 与 `SKILL.md`（统一多 Agent 写入契约）

任何连接该仓库的云端或本地 Agent 必须遵循统一契约：

- 所有写入优先走 `workdeck` CLI（严禁自编不符合 `^(IDEA|TASK|CARD|LINK|TODO|AGENT)-[0-9a-f]{16}$` 的文件名）。
- 统一携带 `--actor <source>`（如 `cursor`、`chatgpt`、`agy`、`gemini`、`qingzhou`、`copilot`、`github-issue`、`human`）。
- 优先级统一使用 `P0`–`P4`（默认 `P2`），明确归属时补充 `--product`。
- 修改已有 `TASK-*` 状态或交付报告时，云端 Agent 走分支 + PR 提交，由 `validate.yml` 校验后再合并。

### 4.3 协议门禁：`.github/workflows/validate.yml`（仅 PR 与手动巡检）

- **触发时机**：仅 `pull_request`（改动涉及 `inbox/**`、`todos/**`、`tasks/**`、`catalog/**`、`workdeck.version`）与 `workflow_dispatch`，**不挂 `push`**，并开启 `concurrency`（`cancel-in-progress: true`）取消连推旧任务。
- **校验动作**：安装对应版本 `workdeck` CLI，拦截运行态脏文件，执行 `workdeck --dir . brief`、`list` 与 `inbox list`。
- **价值**：把云端 Actions 分钟数集中在不可信的外部协作入口（团队 PR / 云端 Agent PR），个人日常本地推送零云端消耗。

### 4.4 手机离线收集：`.github/workflows/issue-to-workdeck.yml`

- **入口**：配套 `.github/ISSUE_TEMPLATE/quick-capture.yml` 表单（字段：类型 `todo` / `idea`、优先级 `P0`–`P4`、产品名、内容）。
- **执行流**：
  1. 手机在 GitHub App 中提交带 `quick-capture` 标签的 Issue。
  2. Actions 解析表单，调用 `workdeck --dir . todo.add` 或 `inbox add`（自动带 `--actor github-issue`、`--priority`、`--product`），并在落盘前自带 `workdeck --dir . brief` 校验。
  3. 自动 commit 并推送到默认分支，在 Issue 下回复生成的记录 ID（如 `TODO-xxxx` / `IDEA-xxxx`）并关闭 Issue（因 `validate.yml` 不监听 `push`，绝不二次计费）。

### 4.5 三层省流校验与成本控制策略

GitHub 对私有仓库 Actions 按每次运行向上取整 1 分钟计费，因此按场景分层执行校验：

1. **本机高频层（0 分钟/月）**：日常读写和 `workdeck sync auto` 在 `withStore` 锁内本机 5ms 全量校验；模板仓附带 `.githooks/pre-push`（`git config core.hooksPath .githooks` 启用），防止原生 `git push` 提交脏文件或损坏记录。Mac 在线时的手机采集走本地代理（如轻舟），同样零云端消耗。
2. **团队与云端 Agent PR 层（约 5–20 分钟/月）**：仅在 `pull_request` 触发 `validate.yml`，并自动取消同分支旧任务。
3. **远程离线 Issue 层（约 5–15 分钟/月）**：仅在 Mac 离线提交 `quick-capture` Issue 时触发 `issue-to-workdeck.yml`，单次完成落盘、自检与关闭。

## 5. 并发、冲突与安全边界

| 维度 | 设计约束与处理策略 |
| :--- | :--- |
| **并发新增** | `IDEA-*` / `TODO-*` / `TASK-*` 采用一文件一随机 16 位 hex ID，多端同时新增零文件冲突，`git pull --rebase` 自动合并。 |
| **并发修改同一记录** | 个人跨端通过 `workdeck sync` 的 rebase 同步解决绝大多数场景；多人/云端 Agent 修改已有 `TASK-*` 统一走分支 + PR，禁止强推覆盖。高频双机/多人同时抢单不在本阶段范围，未来如需支持再引入基于 GitHub API `sha` 的乐观锁或 Issue Assignee 仲裁。 |
| **隐私与数据边界** | 模板生成的个人工作区仓库**默认必须为 Private**。凭证、个人隐私笔记（如 `personal/notes/`）、账单与纯个人生活提醒不得进入该同步仓库。 |
| **远端权限最小化** | `issue-to-workdeck.yml` 仅使用最小 `contents: write` 与 `issues: write` 权限，并限制仅仓库 Owner / Collaborator 触发，防止公开仓库被外部恶意刷 Issue。 |

## 6. WorkDeck 本体配套演进

为让本地层与 GitHub 层真正丝滑咬合，WorkDeck 主仓库建议按优先级配套以下 5 项演进：

1. **增强 `workdeck sync`（`transfer.go`）**：
   - 保留现有严格的 `sync status` / `sync pull`（`--ff-only`）/ `sync push`。
   - 新增 `workdeck sync auto`：仅暂存 `inbox/ todos/ tasks/ catalog/` → 按变更摘要自动提交（如 `sync: +2 todo, 1 updated`）→ 执行 `git pull --rebase --autostash` → `git push`；遇到 rebase 冲突时自动 `git rebase --abort` 并返回清晰提示，绝不留下半截冲突状态。
2. **桌面端同步状态与 `TODO-*` 标签（`ui/workspace.js`）**：
   - 在托盘顶部或设置区提供同步状态指示与一键触发 `sync auto`。
   - 在 `todoRow` 与想法列表中渲染原生 `priority`、`product` 和 `history[0].actor` 徽章，让来自本地 MCP 与 GitHub 层的记录一眼可辨。
3. **MCP 定位收束（`mcp.go`）**：
   - 主推 **`workdeck mcp`（`stdio` 模式）** 给本地客户端（Cursor、Claude Desktop、Codex、agy），并按需补齐 Task 派工与交付工具（`workdeck_add_task`、`workdeck_next`、`workdeck_claim`、`workdeck_report`）。
   - `--http` Remote MCP 降级为可选的高级自托管能力，不再作为打通云端机器人的必选项。
4. **方案文档评审评论与 GitHub PR 双向同步（路线 A：RFC Draft PR）**：
   - **单一数据源**：重要方案文档（如 `docs/*.md`）在 GitHub 开一个 **Draft PR（RFC PR）**，以 GitHub PR Review Comments 作为唯一评论后端，避免自造本地批注存储与双边同步冲突。
   - **读取与锚定**：WorkDeck 资料库打开文档时，若检测到所在仓库当前分支关联了 Open/Draft PR，通过本机 `gh api`（或 GitHub REST API）拉取该文件的行内评论（`GET /repos/{owner}/{repo}/pulls/{pr}/comments`）并展示在对应段落旁，同时标出未解决（unresolved）计数。
   - **发表、回复与 Resolve**：用户在 WorkDeck 桌面端选中段落/行发表评论、回复或标记 Resolve 时，直接写回 GitHub PR Review Comments / GraphQL Thread API，云端协作者和 AI Agent 在 GitHub 上可实时看到并参与讨论。
5. **TODO / Task 与方案文档双向绑定跳转**：
   - 在 `Record` 中新增可选字段 `doc`（工作区相对路径，如 `experiments/workdeck/docs/github-backed-workspace.md`，CLI 支持 `--doc` 参数，MCP `workdeck_add_todo` 同步支持 `doc`）。
   - 桌面端 `ui/app.js` 的 `recordDetail` 在渲染 `TODO-*` / `TASK-*` 时，若存在 `r.doc` 则直接渲染「阅读关联文档 ›」按钮（复用现有的 `data-act="guide"` 与 `sideTrail` 返回栈），点一下直接跳进资料库阅读器与对应 Draft PR 评论区，点「返回」即可回到待办。

## 7. 分阶段实施路线与验收清单

- **Phase 1（模板仓 MVP 与自用验证）**
  - 创建 `workdeck-workspace-template` 仓库（含骨架、`AGENTS.md`、`validate.yml`、`issue-to-workdeck.yml`）。
  - 将个人 `~/Github/.workdeck` 关联至基于该模板创建的私有仓库，实测手机 GitHub App 开 Issue → Actions 落盘 → 本机 `workdeck sync pull` 完整闭环。
- **Phase 2（自动同步、桌面端体验与 RFC PR 评论同步）**
  - 在 `experiments/workdeck` 实现 `workdeck sync auto` 与冲突回退单元测试。
  - 补齐桌面端 `TODO-*` 的 `priority` / `product` / `actor` 徽章展示、关联文档一键跳转（`doc` 字段）与同步入口。
  - 在资料库阅读器接入 GitHub Draft PR 行内评论双向同步（基于本机 `gh` 凭证读取、回复与 Resolve）。
- **Phase 3（开源发布与生态文档）**
  - 将 `workdeck-workspace-template` 设为公开 GitHub Template Repository。
  - 在 `workdeck` 主仓 `README.md` / `README.en.md` 首页展示「Use this template」一键建仓入口与 `workdeck mcp` 配置，形成 **Local-First + GitHub-Backed** 完整开源叙事。

## 8. 工程边界与反推补充约束

以下 5 条约束用于防止实施阶段踩坑，须在编码与 Workflow 编写前作为硬性验收条件：

1. **跨仓库定位（文档归属子仓而非 `.workdeck` 仓）**：从 TODO 的 `doc` 字段跳到资料库拉取 PR 评论时，必须按文档所在的**子 Git 仓库**解析 remote 与当前分支关联的 PR（而非查询 `.workdeck` 仓库）；若当前分支尚未创建 PR，阅读器应平滑降级为纯阅读模式，并提供可选的「创建 Draft PR」入口。
2. **完整覆盖两类 PR 评论并处理行号漂移**：RFC 评审意见既包含行内评论（PR Review Comments），也包含 PR 主评论区（Issue Comments）的整体结论；阅读器需同时拉取两类评论，并对文档修改后变为 `outdated` 的行内批注显式标注状态，避免遗漏上下文。
3. **Actions 写入防刷与防命令注入**：`issue-to-workdeck.yml` 必须校验 `github.event.issue.author_association` 仅允许 `OWNER` / `COLLABORATOR` 触发；解析 Issue 标题与正文时严禁直接拼接进 Shell 命令，必须通过环境变量或 `--file` 传给 `workdeck` CLI，且在 push 前自跑一次 `workdeck brief` 校验。
4. **协议向前兼容与同步节流**：YAML/JSON 解码必须保持「忽略未知字段（宽进严出）」，禁止启用严格未知字段拒绝，确保多台 Mac 存在版本差（如新版写入 `doc` 字段）时旧版仍可正常拉取；`workdeck sync auto` 应采用「启动拉取 + 30–60 秒防抖合并提交 + 手动一键同步」，避免高频写入产生大量碎 commit。
5. **公开模板仓脱敏与 CI 二进制获取**：公开的 `workdeck-workspace-template` 严禁包含任何个人路径（如私有的 `catalog.json`）；`validate.yml` 与 `issue-to-workdeck.yml` 应通过全局安装 `workdeck@dev`（正式版发布后切 `latest`）或固定版本 Release 二进制运行校验，避免每次 CI 重新编译 Go。

## 9. 架构评审决议（2026-12-08）

| 决策项 | 拍板方案 | 核心理由 |
| :--- | :--- | :--- |
| **1. 个人工作区接入方式** | **先建公开模板仓 + 隔离测试私有仓试跑**，验证无误后再接管 `~/Github/.workdeck` | 保护正在日常使用的真实待办目录，不拿主工作区当首个同步与 Actions 门禁的试验田；跑通后迁移成本极低。 |
| **2. Phase 1 是否带 Issue 手机收集** | **带上 `issue-to-workdeck.yml` + Issue 表单** | 仅几十行 YAML、零 Go 代码改动；既解决 Mac 离线时的手机兜底，也让外部无轻舟用户开箱即用。 |
| **3. `workdeck sync auto` 节奏** | **半自动（启动自动 pull + 显式一键 sync auto）** | 对齐 `DESIGN.md` 不打扰原则，避免后台静默把草稿或误操作推上远端，同时把多步 Git 压成一键操作。 |
| **4. Phase 2 实施先后顺序** | **先做模板仓与 `workdeck sync auto`，再做 `doc` 跳转与 Draft PR 评论同步** | 底层先于上层：先补齐 ChatGPT / 云端 Agent / 多机同步这条最缺的链路，底座跑稳后再叠加 RFC PR 评论与文档跳转体验。 |
