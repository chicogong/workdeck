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

## 使用 Mac 工作托盘

左栏选择工作托盘、产品或资料库。中栏用方向键或鼠标选择事项，右栏显示当前事项的内容和下一步操作。两条系统分隔线可直接拖动。点工具栏侧栏按钮可腾出阅读空间。

- **收集**。在记录框输入原话，按 Return 保存。⌘N 聚焦记录，⌘F 搜索当前列表。将选中的文字、链接或 Finder 文件拖入清单也能记录，文件以位置引用保存。
- **安排**。把想法拖到「个人待办」，或在右栏点「列为待办」。再次转换会定位已有关联待办。将一条个人待办拖到另一条前面可调整顺序，复选框或空格键勾选完成。已处理事项从列表选项查看。
- **验收**。打开托盘时优先选中待决定的事项。方案或交付正文、体验步骤和证据显示在右栏，批准、验收、退回和独立验收按所选状态提供。
- **协作**。在左栏选择主 Agent 或执行者，可查看近期任务、输入消息并打开宿主对话。可从「文件 → 添加 Agent」登记其他执行者。Codex 使用本地草稿，Claude、Gemini 和 ChatGPT 网页使用剪贴板交接。首次使用的数据目录可能触发宿主信任确认。
- **浏览产品**。选择产品即可查看定位、蓝图、下一步、关联事项和真实仓库路径。资料库支持同页阅读 Markdown；列表选项可展开按工作区分区排列的仓库与历史事项。[WorkDeck 产品蓝图](BLUEPRINT.md)

窗口、分栏、列表、搜索、复选框与主要操作使用 AppKit 和 SwiftUI。Markdown 表格和多字段编辑沿用内嵌 WebKit 阅读器及表单。浏览器工作台仍可通过 `workdeck serve` 打开，也支持文字与链接拖入、想法转待办和待办排序。

### Agent 接入

左栏的「Skill 安装状态」检查当前工作区、所属 Git 项目及用户和系统目录中的安装文件，并与包内版本比较。点击「安装到当前工作区」只在该数据目录的 `.agents/skills/<名称>/SKILL.md` 安装选中的 Skill。已有不同版本会保留。安装状态表示磁盘文件的检测结果，宿主启用状态以其自身设置为准。宿主配置了定时检查后，可用 Worker Skill 按周期查询任务。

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

本机重建图标使用 `scripts/make-icon.sh`。应用图标、网页图标均从仓库内的原始工作托盘图生成。[图标源文件](artwork/WorkDeck.png)
