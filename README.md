# WorkDeck

一个给人和 Agent 共用的本地工作区。人用 Mac 客户端收想法、看方案、体验成果。协调员和执行者用同一个 CLI 维护 Markdown 文件。

## 打开应用

在本仓运行下列命令。开发构建需要 Go 1.25 或更新版本及 macOS Swift 编译器。构建好的应用内含 CLI，使用时无需安装 Go、Node 或 Python。

```sh
./scripts/build.sh
open build/WorkDeck.app
export PATH="$PWD/build:$PATH"
workdeck brief
```

首次打开会建立 `~/Library/Application Support/WorkDeck/Workspace`。通过「文件 → 打开工作区」选择空目录或已有的 WorkDeck 数据目录。让 CLI 配合自选目录时设置 `WORKDECK_HOME`，也可以每次传 `--dir`。用「在 Finder 中显示工作区」查实际位置。网页模式运行 `workdeck serve`，在本机浏览器打开终端输出的完整地址；退出该进程即关闭服务。

## 使用工作台

首页输入一句话即可记录想法，切换为「个人待办」即可创建可勾选的事项。需要实施的工作可从待办清单「＋ 任务」安排。方案和交付直接出现在「待我确认」，可就地批准、验收、退回或展开证据。

右侧展示每位 Agent 已领取的任务、最近操作和时间。「发起对话」在 Codex 桌面端打开草稿，携带所选事项、角色、CLI 和本地工作区路径，由用户发送。首次在 Codex 打开数据目录时，宿主可能要求确认是否信任该目录。选中其他 Agent 可以设置对话宿主或关联已有聊天。Claude、Gemini 和 ChatGPT 网页入口会将当前上下文复制到剪贴板，用户在宿主粘贴后发送。已有关联可用具体聊天链接返回同一段讨论。

原始想法可交主 Agent 拆解，也可在侧栏预览并导入任务包。本机 Ollama 仍可生成任务建议。需要方案评审的任务，批准后重新开放领取。Worker 提交结果、证据和体验步骤后，由人或独立验收者复核。

「产品」汇集产品定位、形态、蓝图、下一步和仓库目录，可以编辑产品档案。既有产品矩阵与组合快照按本机资料读取，历史规划显示其快照日期。WorkDeck 自身的设计入口见[产品蓝图](BLUEPRINT.md)。

「资料库」在右侧排版显示 Markdown、表格与链接。仓库与既有事项可以展开查阅。产品、文档、任务和编辑表单共用一个侧栏。

### Agent 接入

「Codex Skills → 管理」检查当前工作区、所属 Git 项目及用户和系统目录中的安装文件，并与包内版本比较。点击「安装到当前工作区」只在该数据目录的 `.agents/skills/<名称>/SKILL.md` 安装选中的 Skill。已有不同版本会保留。安装状态表示磁盘文件的检测结果，宿主启用状态以其自身设置为准。宿主配置了定时检查后，可用 Worker Skill 按周期查询任务。

```sh
workdeck inbox add --body '先把登录体验走通，视觉改版以后再做。'
workdeck inbox prompt IDEA编号
workdeck inbox preview IDEA编号 --file pack.json
workdeck inbox apply IDEA编号 --file pack.json --actor coordinator
workdeck ready TASK编号 --actor coordinator
workdeck next --actor codex
workdeck claim TASK编号 --actor codex
workdeck show TASK编号
workdeck check TASK编号 --index 1 --actor codex
workdeck report TASK编号 --actor codex --note '实际结果' --evidence '验证记录' --steps '入口、操作、预期现象'
```

将占位编号替换为命令返回的实际 ID。返回值默认是 JSON，`inbox prompt` 默认输出文本。完整参数见 `workdeck help`。P0 至 P3 按优先级进入常规查询，`next --idle` 同时纳入已开放的 P4。执行中可以用 `progress`、`block` 或 `release`。执行者异常退出时，核对其已停止，可在客户端「收回领取」；CLI 等价操作为 `reclaim TASK编号 --actor human --revision 当前修订 --note 原因`。

### 工作区来源

现有目录默认读取 `~/Github`，可用 `WORKDECK_CATALOG` 或 `--catalog-root` 覆盖。产品与仓库来自恢复清单、产品导航、产品矩阵和组合规划。查看远端 PR 和 Issue 需要已登录的 `gh`，各返回最多 20 条。云盘、部署和其他资源可登记为 HTTPS 指针。

## 保存、同步与恢复

`workdeck.version` 标识专用工作区。`inbox/`、`todos/`、`tasks/`、`catalog/` 保存每条记录的 Markdown。YAML 文件头保存稳定编号、状态、修订和事件，正文保存需求、复选框、方案、报告和体验步骤。可以查看 Git 差异；手工编辑请保留段落标记，并避开正在写入的 Agent。App 与 CLI 通过同一个目录锁串行化读写，未完成的批量写入会在下一次访问时重放。

通过「文件 → 导出工作区备份」保存 ZIP，或在 CLI 中运行：

```sh
workdeck export --path workdeck-backup.zip
workdeck --dir /path/to/new-workspace init
workdeck --dir /path/to/new-workspace import --path workdeck-backup.zip
```

恢复只写空白工作区。导出只含协议记录，产品源码、附件原件、Git 历史、目录中额外文件不在包内。任务正文中自行填写的信息会随记录导出。恢复时正在执行的任务进入阻塞状态，确认原执行者停止后可再次开放。原始数据与 ZIP 均保存在用户选择的位置。

数据目录可作为独立私有 Git 仓库。自行审阅并提交要同步的工作区文件，配置好 upstream 后运行 `workdeck sync pull` 或 `workdeck sync push`；`workdeck sync status` 展示状态。仅对干净的独立仓库执行同步，拉取只接受 fast-forward。跨机使用采用单个活跃执行端交接，同一仓库的两个克隆没有分布式领取锁。

## 验证

```sh
./scripts/build.sh
go test -race ./...
go vet ./...
python3 scripts/test_flow.py
NODE_PATH="$(npm root -g)" node scripts/test_ui.cjs
swift scripts/test_desktop.swift
```

网页测试使用 Playwright 和本机 Google Chrome。桌面测试使用 macOS 辅助功能操作独立测试窗口，从应用包内 CLI 回读写入数据，需测试宿主已获辅助功能权限。CLI 测试使用临时目录及本地 bare Git 仓库；界面测试通过真实网页操作和独立 CLI 进程衔接，截图在 `build/ui-smoke.png`。本机模型接口测试使用受控的 Ollama 格式响应。

[首版设计评审](DESIGN.md)


## 开发预览版

[GitHub 开发版本](https://github.com/chicogong/workdeck/releases) 提供 Mac 应用 ZIP 和 SHA-256 文件。版本号由 `VERSION` 记录，CLI 的 `--version` 显示完整预览版本。构建机器使用本地 ad-hoc 签名，此开发包尚未经过 Developer ID 签名与 Apple 公证。

```sh
./scripts/package-dev.sh
```

本机重建图标使用 `scripts/make-icon.sh`。应用包和网页标识共用同一份绘图源。
