# WorkDeck 跨设备同步与远程协作落地设计方案

> 状态：设计定稿，待按 Phase 0 → Phase 3 顺序逐步落地
> 承接文档：[`github-backed-workspace.md`](./github-backed-workspace.md)、[`architecture-v3.md`](./architecture-v3.md)
> 适用范围：`~/Github/.workdeck` 个人多机同步、手机离线收集、云端 Agent 与协作者远程协作

## 1. 目标与核心平衡原则

这套方案解决两个实际诉求：**多台设备（多台 Mac + 手机）无缝共享同一个 `.workdeck` 工作区**，以及**让本机 Agent、云端 Agent 与协作者在安全可控的边界内远程协作**。

为了不把轻量本地工具做成重运维的云服务，整体设计围绕 5 组核心权衡取舍：

| 权衡维度 | 不选的做法 | 采用的平衡方案 |
| :--- | :--- | :--- |
| **实时性 vs. 本地手感** | 自建云后端 + 数据库，本地改完要等网络回包 | **Local-First + 异步 Git 同步**：本机仍保持 5ms 落盘、离线可用；通过 `workdeck sync auto` 一键/半自动与私有 GitHub 仓同步 |
| **远程访问 vs. 运维与安全** | 开公网 Remote MCP 隧道 + 自维护 OAuth 鉴权 | **零公网隧道**：本机 Agent 走 `workdeck mcp`（stdio）；云端 Agent 与协作者复用 GitHub 原生鉴权与私有仓权限 |
| **自由协作 vs. 主干秩序** | 给所有远程 Agent 直接写主干、直接派工开工 | **分级准入**：外部/Agent 提议先进 `kind: suggestion`（待看/采纳/不采纳）；改已有 `TASK` 走 Branch + PR；分工用 `suggested_harness/model/bot` 做软建议，不锁死领取 |
| **全天候收集 vs. 云端成本** | 每次 `push` 都跑 GitHub Actions，消耗私有仓免费额度 | **三层省流**：日常本地 `push` 零 Actions 消耗；`validate.yml` 仅挂 PR；Mac 在线时手机走本机代理，仅 Mac 离线时走 GitHub Issue → Actions 兜底（月耗约 5–35 分钟） |
| **完整同步 vs. 隐私边界** | 把整个 `~/Github` 或运行态文件一起同步 | **严格目录隔离**：`.workdeck` 独立建 **Private** 仓库；`.gitignore` 排除本机锁与缓存；密钥、账单、`personal/notes` 严禁进入工作区 |

## 2. 总体拓扑与角色分工

```mermaid
flowchart TB
    subgraph MacA["主力 Mac (Local-First)"]
        AppA["WorkDeck 桌面端 / CLI"]
        McpA["本地 Agent (Cursor / Codex / OpenCode / Gemini)"]
        DirA["~/Github/.workdeck (Private Git Repo)"]
        AppA --> DirA
        McpA -->|"workdeck mcp (stdio)"| DirA
    end

    subgraph MacB["备用 Mac / 公司或便携机"]
        AppB["WorkDeck 桌面端 / CLI"]
        DirB["~/Github/.workdeck (git clone)"]
        AppB --> DirB
    end

    subgraph Remote["GitHub 私有工作区仓库 (chicogong/workdeck-data)"]
        Main["main 分支 (纯净协议数据)"]
        PRGate["PR + validate.yml 门禁"]
        IssueFlow["quick-capture Issue + Actions"]
        PRGate --> Main
        IssueFlow --> Main
    end

    subgraph External["手机 & 远程协作"]
        Phone["手机 GitHub App (离线兜底)"]
        Cloud["云端 Agent (ChatGPT / Claude / GorkBotCloud / Copilot)"]
        Collab["人类协作者"]
        Phone --> IssueFlow
        Cloud -->|"Branch + PR / suggestion"| PRGate
        Collab -->|"Branch + PR / RFC 评论"| PRGate
    end

    DirA <-->|"workdeck sync auto"| Main
    DirB <-->|"workdeck sync auto"| Main
```

### 四类入口的写入规则

1. **本机人 & 本机 Agent**：直接读写本地 `.workdeck`，需要跨机同步时运行 `workdeck sync auto`（或切机前拉一次、收工推一次）。
2. **手机端**：主力 Mac 在线时优先走本机代理实时写入；主力 Mac 离线时在 GitHub App 对私有仓提交 `quick-capture` Issue，由 Actions 调用 `workdeck` CLI 规范落盘并自动关闭 Issue。
3. **云端 Agent（ChatGPT / Claude / Copilot / GorkBotCloud）**：通过 GitHub 连接器读取私有仓上下文；提建议时写 `kind: suggestion`（注明 `reporter`、`source_url`），修改任务状态或交付报告一律走分支 + PR，经 `validate.yml` 校验后合入。
4. **人类协作者**：只给最小范围分支/PR 协作权限；技术方案评审直接挂对应代码仓的 Draft PR 行内评论，不另造第二套评论系统。

## 3. `.workdeck` 同步文件边界与工程细节

经核查，当前 `~/Github/.workdeck/catalog.json` 全部使用相对路径（如 `workspace/workspace-repos.tsv`、`products`、`experiments/workdeck`），无单机绝对路径依赖，天然支持跨 Mac 复用。

### 3.1 纳管与忽略清单

| 分类 | 文件 / 目录 | 策略 | 说明 |
| :--- | :--- | :--- | :--- |
| **核心协议数据** | `workdeck.version`、`inbox/`、`todos/`、`tasks/`、`catalog/` | **必须同步** | `workdeck sync auto` 默认暂存范围；每条记录独立文件 + 随机 16 位 hex ID，并发新增零冲突 |
| **工作区配置** | `catalog.json`、`.gitignore`、`AGENTS.md`、`.github/` | **手工提交同步** | 变动频率低，明确变更后单独提交，避免被自动同步误改 |
| **验收截图附件** | `attachments/` | **按体积控制** | 单张验收图建议 `< 1MB`；超过 2MB 或临时大文件不入仓，必要时后续改走对象存储/CDN 链接 |
| **本机运行态** | `.DS_Store`、`.workdeck-pending.json`、`.coordinator-chat.lock`、`coordinator-thread`、`coordinator-provider`、`catalog-index.json`、`.agents/` | **严格 `.gitignore`** | 含本机锁、会话指针与本地扫描索引，绝不入 Git |

### 3.2 冲突处理机制

- **多机并发新增**：不同设备各自生成随机 16 位 hex ID 文件，执行 `workdeck sync auto` 时 `git pull --rebase --autostash` 自动无冲突合并。
- **多机修改同一条记录**：`workdeck sync auto` 在 rebase 冲突时会自动执行 `git rebase --abort` 恢复现场并返回明确提示，不留半截冲突文件，由人决定保留哪边。
- **多机版本差**：存储层保持宽进严出（忽略未知字段），确保一台 Mac 先升级到带 `suggestion` / `suggested_*` 字段的新版时，另一台旧版仍可安全拉取与读取。

## 4. 分阶段按流程落地计划（Phase 0 → Phase 3）

严格按「先备份脱敏 → 单机私有仓跑通 → 多机与手机接入 → 远程 Agent 与协作者接入」四步推进，每步验收通过后再进入下一步。

### Phase 0：备份、体积核查与脱敏审计（零风险前置）

- **执行动作**：
  1. 用 `workdeck export --path ~/Downloads/workdeck-backup-$(date +%Y%m%d).zip` 导出完整离线备份。
  2. 扫描 `~/Github/.workdeck/{todos,inbox,tasks,attachments}`：检查总大小、`attachments/` 是否存在大文件，以及是否存在敏感凭据、私人账单或密码片段。
- **验收标准**：离线备份 ZIP 可正常解压；确认无敏感密钥与超限大文件。

### Phase 1：私有同步仓初始化与单机闭环

- **执行动作**：
  1. 在 `~/Github/.workdeck` 写入标准 `.gitignore` 与 `AGENTS.md`（约定多端写入契约与 actor 规范）。
  2. 执行 `git init -b main`，仅暂存协议数据与配置文件并完成首个干净 commit。
  3. 宿主机创建 **Private** 仓库 `chicogong/workdeck-data` 并推送：`gh repo create chicogong/workdeck-data --private --source ~/Github/.workdeck --remote origin --push`。
  4. 实测 `workdeck sync status` 与 `workdeck sync auto`（新增 1 条测试待办 → 自动提交推送 → 二次运行验证幂等 `committed=false`）。
- **验收标准**：GitHub 私有仓仅包含纯净协议文件，运行态文件全部被忽略；`workdeck sync auto` 端到端通过。
- **回滚预案**：删除 `~/Github/.workdeck/.git` 即完全退回纯本地目录，不影响任何现有待办文件。

### Phase 2：第二台设备接入与手机离线收集

- **执行动作**：
  1. 在第二台 Mac 上执行 `git clone git@github.com:chicogong/workdeck-data.git ~/Github/.workdeck` 并安装同版本 `workdeck` CLI。
  2. 双机各新增一条记录，交替执行 `workdeck sync auto`，验证零冲突双向同步。
  3. 在私有仓补入 `.github/ISSUE_TEMPLATE/quick-capture.yml` 与 `.github/workflows/issue-to-workdeck.yml`（仅允许 `OWNER` / `COLLABORATOR` 触发，输入通过环境变量传参防注入）。
  4. 用手机 GitHub App 提交 1 条测试 Issue，确认 Actions 自动生成 `TODO-*` / `IDEA-*`、回复编号并关闭 Issue，Mac 端 `workdeck sync pull` 拉回可见。
- **验收标准**：双机双向同步零报错；手机离线收集闭环验证通过；日常本地 `push` 触发 Actions 次数为 0。

### Phase 3：远程 Agent 与协作者协作收口

- **执行动作**：
  1. 在私有仓启用仅监听 `pull_request` 的 `.github/workflows/validate.yml` 协议门禁。
  2. 接入云端 Agent（如 GorkBotCloud / ChatGPT / Claude GitHub 连接器）：只读主干上下文，写入建议统一走 `kind: suggestion`（附 `reporter` 与 `source_url`），修改 `TASK` 走分支 + PR。
  3. 结合已落地的「建议分工」字段（`suggested_harness` / `suggested_model` / `suggested_bot` / `suggest_reason`），在跨端任务中标明推荐执行席位而不锁死领取。
  4. 需要多方评审的技术文档走对应仓库 Draft PR，配合 WorkDeck `doc` 字段一键跳转与行内评论同步。
- **验收标准**：云端提交的建议在本地 WorkDeck「建议」筛选视图清晰可见并可一键采纳/婉拒；PR 门禁可拦截非法文件名与脏文件。
