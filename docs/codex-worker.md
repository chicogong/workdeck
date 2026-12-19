# Codex 后台接单与验收

将交互式 Codex 和后台执行者分别登记，避免两个会话共用领取身份。以下示例使用已登录的 Codex CLI、已有的 WorkDeck 数据目录和 macOS 用户级 Worker 服务。先用 `workdeck worker daemon-status` 确认服务状态。安装或更新服务时，确保 PATH 中最先找到的 workdeck 是含本修复的版本。

```sh
workdeck roster set codex-qa --actor codex --harness codex --mode headless \
  --products workdeck,aimake-studio --priorities P2,P3 --read-only \
  --max-daily 3 --timeout 2700 --status active
workdeck worker status codex-qa
```

把带有验收条件的 TASK 指派给 codex-qa 并开放领取。任务中写明产品目录、要执行的检查和期望证据。后台 Codex 跳过未指派、未获方案批准、依赖未满足或尚未到时间的任务。设置了产品或优先级范围时，两者都必须匹配。普通交互式 poll 保持原有规则。

已有服务会按配置间隔执行 worker sweep。没有服务时，可用 `workdeck worker install-daemon --interval 1800` 安装。该服务会扫描全部启用的 headless 执行者。暂停单个执行者可用 `workdeck roster pause codex-qa --actor codex`，添加 `--for 5h` 后会在窗口结束后的下一轮自动恢复。暂停不会中断已经运行的进程。

后台 Codex 从一次性临时目录启动，工作区沙箱允许写入该目录和 WorkDeck 数据目录，避免将整个产品目录树加入写入范围。只读配置要求执行者仅读取产品源码。数据目录授权覆盖整个目录，任务级操作范围由指令和 CLI 协议约束。仅向受信任的执行者派发任务，避免在任务中放入密钥。任务的持久证据写入 report，临时目录会在退出后清理。

当进程正常退出，Worker 回读任务，确认报告属于本次领取的执行者、交付版本晚于认领版本，并检查结果、证据和复现步骤。completed 表示交付已核实，仍需独立验收人复测 verify 任务并 accept。missing_report 表示缺少有效交付，先用 show 检查状态和日志，确认进程已停止后再决定补报或收回。blocked 和 review 分别等待排障和方案评审。不要仅凭退出码验收。

## 单独启用编码执行者

保留只读检查账号。编码使用另一个 headless 账号，并在执行主机的 `~/.config/workdeck/codex-repos.json` 中登记执行者、产品和已有仓库的绝对路径。如果设置了 `WORKDECK_WORKER_STATE_DIR`，文件放在该目录下。示例配置如下，请替换本机路径。

```json
{"codex-dev":{"workdeck":"/absolute/path/to/workdeck"}}
```

```sh
workdeck roster set codex-dev --actor codex --harness codex --mode headless \
  --products workdeck --priorities P2,P3 --read-write \
  --max-daily 3 --timeout 2700 --status active
```

仅在运行支持隔离工作树的 Worker 版本时启用。名册所在的数据目录可能跨机同步，仓库授权文件应只保存在受信任的执行主机。不同账号分别计费计次，显式指派给 codex-dev 的任务才进入编码队列。

领取后 Worker 检查本地授权和 Git 根目录，抓取 origin/main，在 /tmp 创建独立分支和工作树，并将路径写入任务进展。建树失败会阻塞任务。执行者在新目录修改代码、运行测试和提交报告。主仓库和 Git 管理目录无需加入沙箱写入范围。不要在任务正文提供凭据。执行者不负责合并或发布。

验收人根据报告中的基线和工作树路径检查 git status（含未跟踪文件）、差异、回归用例和实际用户操作。退出后保留工作树供复核。/tmp 可能被清理，重要差异请及时另存补丁或在获授权后提交到工作分支。验收通过后按仓库规则处理合并和清理。
