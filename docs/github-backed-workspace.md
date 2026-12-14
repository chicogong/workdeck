# WorkDeck 方案设计：本地 MCP + GitHub 模板仓库双层互补架构

> 本页记录模板的设计取舍。个人使用请按[远程客户端指南](./remote-and-agents-guide.md)和[多机验收清单](./cross-device-remote-collab-plan.md)操作。下述可选工作流以各仓库实际文件和权限为准。
> 关联代码：`store.go`、`transfer.go`、`mcp.go`、`pr_comments.go`、`BLUEPRINT.md`、`DESIGN.md`

## 1. 背景与设计目标

WorkDeck 的核心定位是**面向多产品、多 AI 工具个人开发者的本地优先（Local-First）共享工作区**。在多端实际协作中，存在两类天然张力：

1. **本地高频端**（WorkDeck 桌面托盘、Cursor、agy、Codex、Gemini App）：需要毫秒级读写、离线可用、本机文件锁保护与结构化工具协议。
2. **云端与多端协作**。远程会话可以在已授权的电脑上调用本机客户端。独立云环境需要自己的数据副本。

本方案的目标是引入**「本地实时层 + GitHub 异步协作层」双层互补架构**：

- **无需公开 WorkDeck 服务**。通过私有 Git 仓库同步，按需配置分支、PR 和额外检查。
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
        CI["可选人工巡检"]
        IssueFlow["可选外部 Issue 集成"]
        CloudAgents["ChatGPT / Claude / Copilot / 协作者"]
        CloudAgents -->|"Git 或 PR"| Repo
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
| 在手机或另一台电脑记录 | 已授权的执行端 | 在线工作机或独立云环境调用 CLI | 返回记录 ID，按需验证远端提交 |
| 多人协作、方案评审、交付审计 | GitHub 层 | 分支、PR、本地校验结果与评审 | 保留审核记录 |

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
- 修改已有 `TASK-*` 状态或交付报告时，云端 Agent 走分支和 PR，附本地校验结果，按仓库要求完成评审和检查。

### 4.3 本地校验与可选 Actions

私有数据仓库可以保留仅由 `workflow_dispatch` 触发的巡检，日常在本地校验后再推送。手动触发托管运行器仍计入相应的使用额度，见 [GitHub 计费说明](https://github.com/github/docs/blob/main/content/billing/concepts/product-billing/github-actions.md)。如果分支规则要求自动检查，先确定可持续的替代检查和审批办法。

### 4.4 可选外部 Issue 导入

部分模板会附带 Issue 表单和工作流。它们适合另有外部反馈需求的团队。个人远程记待办无需启用。表单本身不会写入 WorkDeck，启用前应在隔离仓验证授权、CLI 生成的记录、失败处理和防重。

### 4.5 推送前的检查

检查目标分支、协议目录、ID 和附件。用可信程序隔离读取准备推送的提交，并在第二份副本验证能按编号回读。某些模板的钩子会在 `sync auto` 内跳过校验以免重复获取文件锁。先分别验证原生 Git 和 CLI 同步的行为，不能仅凭安装过钩子就认定校验生效。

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
  - 检查私有副本的 `AGENTS.md`、本地钩子与工作流触发器，确认日常记录和同步不依赖 Actions。
  - 从已授权的 AI 会话调用 CLI 新增一条测试记录，推送后在另一端 `sync pull` 并按 ID 回读。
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

## 9. 架构评审决议（2026-12-08，远程记录路径于 2026-12-14 更新）

| 决策项 | 拍板方案 | 核心理由 |
| :--- | :--- | :--- |
| **1. 个人工作区接入方式** | **先建公开模板仓 + 隔离测试私有仓试跑**，验证无误后再接管 `~/Github/.workdeck` | 保护正在日常使用的真实待办目录，不拿主工作区当首个同步与 Actions 门禁的试验田；跑通后迁移成本极低。 |
| **2. 个人远程记录** | **直接使用现有 WorkDeck 客户端** | 手机、浏览器、桌面等入口共享 CLI 操作办法。外部 Issue 导入单独评估。 |
| **3. `workdeck sync auto` 节奏** | **半自动（启动自动 pull + 显式一键 sync auto）** | 对齐 `DESIGN.md` 不打扰原则，避免后台静默把草稿或误操作推上远端，同时把多步 Git 压成一键操作。 |
| **4. Phase 2 实施先后顺序** | **先做模板仓与 `workdeck sync auto`，再做 `doc` 跳转与 Draft PR 评论同步** | 底层先于上层：先补齐 ChatGPT / 云端 Agent / 多机同步这条最缺的链路，底座跑稳后再叠加 RFC PR 评论与文档跳转体验。 |
