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

## 从想法到验收

1. 在「想法收件箱」记录原话。输入框接受文字、粘贴内容和系统听写的转写结果。
2. 打开记录，选择「交给主 Agent 整理」。可复制带原始编号的提示词给 ChatGPT 或 Gemini，再粘贴返回的 JSON；或选择已运行的本机 Ollama 和一个已安装模型。两条路径都支持预览、修改 JSON、勾选建议。具有本机 CLI 的协调员可直接使用 `inbox preview` 和 `inbox apply`。
3. 在「任务池」核对范围、优先级、验收项及是否先审方案，再点击「开放领取」。Agent 按优先级、指派和空闲策略查询，成功领取后开始执行。
4. 需要评审的任务先提交方案，人可以批准或退回。批准后任务重新开放领取。简单任务可直接核验清单并提交交付报告。
5. 在「评审与验收」打开交付。查看成果、证据和体验步骤，选择验收通过、退回修改，或交给另一位 Agent 独立核验。委派形成关联到本次交付修订的普通任务；原任务的最终验收单独记录。

### Agent 接入

将本仓 `skills/workspace-coordinator` 和 `skills/workspace-worker` 复制到对应 Agent 的技能发现目录。使用坐席名称作为 `--actor`，让所有本机执行者指向同一个数据目录。宿主已有定时功能时，其周期任务可以运行 Worker Skill 的一次检查。未配置宿主定时器时，CLI 可随时手动调用。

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

### 产品、资源与现有看板

「产品与仓库」显示恢复清单与正式产品目录中的仓库，可查看本机 Git 状态、在 Finder 中打开、按需查询开放的 PR 和 Issue（每类最多 20 条，需要有相应权限的 `gh`）。指挥中心旧事项按只读历史目录展示。可以登记产品定位、蓝图、下一步与外部链接，任务通过所属产品名归集。

「资源与看板」可读工作台、产品组合、域名与云资源等已有 Markdown，并可打开原文件。自有云盘、部署和看板可登记为 HTTPS 指针。预设导航针对本机多仓目录。默认目录为 `~/Github`，服务与 CLI 可用 `WORKDECK_CATALOG` 或 `--catalog-root` 覆盖。缺少这些目录时仍能创建产品档案和工作任务。

## 保存、同步与恢复

`workdeck.version` 标识专用工作区。`inbox/`、`tasks/`、`catalog/` 保存每条记录的 Markdown。YAML 文件头保存稳定编号、状态、修订和事件，正文保存需求、复选框、方案、报告和体验步骤。可以查看 Git 差异；手工编辑请保留段落标记，并避开正在写入的 Agent。App 与 CLI 通过同一个目录锁串行化读写，未完成的批量写入会在下一次访问时重放。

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
