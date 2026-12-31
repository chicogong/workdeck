# WorkDeck 多机同步与远程协作验收清单

以下区分已发布的 1.9.3 和本分支的改动。只想用手机或另一台电脑记一条待办，直接看 [远程使用指南](./remote-and-agents-guide.md)。本页供配置工作区和排查同步问题时使用。

手机、平板和浏览器都可以连接一个已获授权的会话。**实际写入由在线电脑或云环境中的 WorkDeck 客户端完成。** 每个执行端有自己的工作副本。私有 Git 仓库收集已推送的记录，其他机器只有拉取后才能看到。若所有执行端均不可用，先留草稿，恢复连接后查重补录。

```mermaid
flowchart LR
    User["手机、平板、电脑"] --> Session["选择一个有执行权限的 AI 会话"]
    Session --> A["在线电脑的 CLI 或本机 MCP"]
    Session --> B["独立云环境的 CLI"]
    A --> DA["电脑上的 .workdeck"]
    B --> DB["云端的 .workdeck"]
    DA <-->|"Git"| Main["私有数据仓库"]
    DB <-->|"Git"| Main
    Other["另一台电脑的 .workdeck"] <-->|"Git"| Main
    Collaborator["协作者"] --> Review["分支、校验结果、PR 评审"]
    Review --> Main
```

## Phase 0　保全原有数据

- 确认 `workdeck workspace.paths` 给出的目录与 App 当前工作区一致。已有目录先做独立备份，测试恢复请用空目录。`workdeck export` 只含协议记录，附件原件和 Git 历史另行备份。
- 确认数据目录单独建仓，远端为私有仓库。检查忽略规则、附件与待提交内容。密钥、账单、私密笔记、项目源代码、会话和机器缓存不得混入。
- 在隔离的测试仓库做以下写入、并发和冲突演练。正式数据只用已授权的改动验收。

## Phase 1　单台电脑

把数据仓库克隆到空路径，配置当前用户的 Git 身份、上游和 CLI。已有独立 Git 仓库的用户先核对分支与远端，避免覆盖。每个副本都要独立检查 Git 钩子和凭据。

| 操作 | 验收信号 |
| --- | --- |
| `workdeck --dir "$D" sync status` | 展示本地分支和缓存的跟踪状态，另用 `git -C "$D" ls-remote origin refs/heads/main` 查实时远端 |
| 在干净的跟踪分支执行 `sync pull` | 可快进到目标版本。分叉时保留现场 |
| 通过 CLI 新增示例并运行 `--json sync auto` | 仅本次授权记录发生变更，`pushed=true`。本地提交与远端一致 |
| 再运行一次 `sync auto` | 没有额外改动时 `committed=false`，原编号不变 |
| 在没有上游的测试分支重复 | 能本地提交，但 `pushed=false`。不应报告同步完成 |

`D` 表示已确认的数据目录，下文的子命令都以 `workdeck --dir "$D"` 运行。`sync auto` 会暂存协议范围的改动，提交后执行 `pull --rebase --autostash` 和推送。开始前检查所有改动与未推送提交。

| 内容 | 1.9.3 的整批同步范围 |
| --- | --- |
| `workdeck.version`、`inbox/`、`todos/`、`tasks/`、`schedules/`、`memories/`、`notices/`、`catalog/`、`catalog.json` | 属于自动提交范围 |
| `attachments/` | 保留小于 1,048,576 字节的非视频文件。本分支在创建提交前拦截超限批次，保留原件。处理前自动拉取可能跳过 |
| `AGENTS.md`、`.gitignore`、钩子与工作流 | 不在自动提交列表内。复核隐私和授权后独立处理 |
| 本机锁、待恢复事务、会话、扫描缓存 | 留在本机。检查 `.gitignore`，不要强制添加 |

## Phase 2　另一台电脑与远程入口

先区分刷新和拉取。在 A 推送后、B 拉取前，检查 B 的本地提交和列表仍保持原样。先关闭 B 的自动拉取和定时同步，再观察刷新是否只重读本地目录。另测开启自动拉取后的启动、前台、定时和断网恢复。执行 `sync pull` 后再核对同一个 ID。若 B 在此之前已经收到记录，检查是否启用了其他同步脚本或共享目录。

1. A、B 使用同版本 CLI 和独立副本。A 从远程会话记一条测试待办，保存 ID、来源、优先级和提交。B 拉取后按 ID 回读，在 B 的客户端核对展示。
2. B 用 `todo.set` 更新测试待办，带上真实 `--actor` 和刚读到的 `--revision`。同步后 A 拉取，核对状态和修订号。换云端执行时，再用第三份干净副本回读。
3. 在两份测试副本分别新增不同编号，交替同步，验证两条都在。若并发推送被拒，先获取最新远端并核对差异，再同步原记录。不要重复新增。
4. 在两端基于同一修订修改同一字段，确认冲突时双方内容可恢复。检查分支、未推送提交和工作树，保存双方版本后再人工决定取舍。不得强推。
5. 实机再核对一次 App 当前目录、实际账号、休眠唤醒及界面刷新。两份临时克隆只验证协议与 Git 链路。

本阶段的通过条件是授权记录能够在不同设备上按同一编号回读。手机直接使用已连接的会话即可，**不再要求实现或验收手机 Issue 采集协议**。

## Phase 3　协作者、校验与成本

- 用户明确要求的待办用 `todo.add`。主动建议进入 `kind: suggestion`，注明来源。协作者修改已有正式任务时按仓库规则走分支和 PR，附上本地校验结果和对应提交。
- 跨机领取前先确定一个执行人和一台执行主机，推送分工后在执行端拉取并复核。1.9.3 的独立副本各自有锁，离线时都可能领取到同一条未指派记录。周期任务只在指定主机触发，按主机过滤时每次 `schedule tick` 都传 `--host`。
- 检查本地暂存内容，并在推送前用可信的校验程序读待推送提交。至少覆盖 CLI 能否读取记录、记录 ID、附件和意外文件。按仓库规则用隔离副本核验 PR，禁止直接执行未经审查的外来钩子。
- 私有仓库可只保留手动 `workflow_dispatch` 巡检。手动使用 GitHub 托管运行器仍可能消耗额度，见 [官方计费说明](https://github.com/github/docs/blob/main/content/billing/concepts/product-billing/github-actions.md)。检查分支保护是否仍要求已停止的自动检查。需要强制服务端校验的团队应保留可用的必需检查，并明确由谁维护。
- 在测试仓中验证正常同步、损坏记录被拒、未触发自动 Actions 和断网恢复。仅在启用可选外部 Issue 导入的团队里，另行测试该集成。

## 本分支升级与回退

部署前先关闭旧客户端的后台合批和其他调度器，保留一台执行主机。不要混用旧版写入端测试互斥。代码合入、安装新版、确认另一台收到进展是三个独立步骤。

### 控制发送

- `sync info`、`status` 和 `sync history` 使用本机缓存。`sync preview` 列出工作树和待推历史。`sync auto-pull` 仅快进接收，`pending_push` 表示有本地提交待发。若分叉，核对两边提交和记录版本，禁止强推。
- `sync commit` 仅做本地提交。仅当协议目录内所有改动及全部待推提交均获授权时，手动运行 `sync auto`。桌面和网页会先确认整批预览。后台不会借用该命令。
- 运行 `sync hooks-status` 核对 Git 实际选中的钩子。默认目录可以用 `sync hooks-install` 安装或升级。自定义、仓库内或共享路径由维护者手动整合。保留已有 pre-push。旧模板若直接读取被锁住的当前目录，先改为校验隔离的待推提交。
- 在测试仓只暂存获准文件，检查 `git diff --cached`。仅对这一次手动提交执行 `WORKDECK_AUTHORIZE_PUSH=1 git commit -m "sync: approved record"`。不要在环境中长期导出此变量。默认等 60 秒，只发送以目标上游为唯一父提交的原 SHA。出现新草稿、分支或上游变化、未授权祖先，查看 `sync preview` 和 `sync hooks-status`，先查远端再决定重试。移除钩子用 `sync hooks-remove`，不影响已保存的草稿。不要依赖一个推送时间戳证明对端已收到。

### 共享派工

1. 先看 `list --state verify`、`list --state blocked`、`todo list --state todo --priority P1`，然后用 `next --actor NAME` 选择候选并 `show ID`。`ready --state todo` 单列未占用待办，`ready --state ready --actor NAME` 看任务。`poll` 会尝试领取。提前领取需 `--force-early --note "实际原因"`，不能跳过依赖或执行人限制。
2. 在跟踪共享默认分支的干净副本执行 `claim ID --actor NAME --host TAG --revision N`。未指定主机时使用该副本的随机标签。仅无 Git 的独立工作区仍使用本机领取。共享操作会在临时目录生成提交，通过已有 pre-push 校验和远端快进确认后再更新当前副本。待办用 `todo claim`。离线随时可记个人待办和想法。
3. 个人单机/双机私仓默认推荐 `"claim_pr": false` 直接推送 `main`（搭配本地 `pre-push` 离线校验与唯一 `"scheduler_host"`）；仅在多协作者或不可信远端 Agent 治理场景下，才按需在 `.github/workdeck.json` 设置 `{"data":["tasks","todos","inbox","catalog","schedules","notices","memories","attachments","catalog.json","workdeck.version"],"claim_pr":true}`。启用 `claim_pr: true` 时，`data` 只能收窄程序内置范围。`pending_claim` 会非零退出。若返回 `proposal_ref`，先用 `git show` 查看该本地引用，再按权限将其推至独立分支并创建 PR。合入后在原副本 `sync auto-pull`，以相同 ID、执行人和主机重试 `claim`，附 `--request-id` 和原申请号。仅在 `confirmed=true` 时开工。未确认或响应中断，先回读所有者和历史，不能在新主机重复启动。Git 确认不提供持续租约，原主机失联须人工确认已停工才可 `reclaim`。
4. 用 `schedule list --state active` 和 `schedule tick --dry-run --host TAG` 盘点模板。`host_skipped` 列出缺少指定主机、遗留 `any` 或不匹配项。确认旧主机停止和现有实例后，按模板逐条 `schedule update SCHED-ID --host TAG --actor NAME --revision N`，走正常评审同步。共享仓只保留一个活跃主机标签，也可在上述配置指定 `scheduler_host`。只在该主机执行 `schedule tick --host TAG --with-sync` 或安装同参数的 daemon。无到期项不推送，`sync_error` 须停下排查。回退时停用 daemon，保留现有实例并只读预览。
5. 只由领取人提交真实结果、证据、体验步骤。独立验收由另一人核对后决定通过或退回。免验收项提交后直接完成。PR 合并是回读提示，不能替代验收。
