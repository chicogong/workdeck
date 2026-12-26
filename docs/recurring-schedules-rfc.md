# WorkDeck 周期性任务设计方案（RFC · v1.2.0）

> 状态：已落地 · 现行参考规范（v1.2+，周期任务引擎与单心跳守护进程已投入日常使用）


> 状态：v1.2.0 正式实现
> 关联文档：[`architecture-v3.md`](./archive/architecture-v3.md)、[`cross-device-remote-collab-plan.md`](./cross-device-remote-collab-plan.md)

## 1. 设计目标

解决个人多设备开发与多 AI 协同中的周期性事务管理问题：

1. **换电脑不丢**：周期规则与调度状态作为纯净协议数据保存在 `.workdeck/schedules/`，随 Git 私有仓跨设备同步。
2. **任何 AI 随时可见**：`workdeck brief`、CLI 与 MCP 原生暴露周期任务列表与到期状态（`schedules_due`），Cursor、Claude Code、Codex、Gemini、Grok Bot 接入即见。
3. **区分固定与非固定周期**：原生支持 `fixed`（固定日历锚点）、`after_completion`（完成后滚动间隔）与 `flexible`（弹性周期桶）。
4. **模板与实例分离**：周期规则本身不污染看板；到期自动派生标准 `TODO-*` 或 `TASK-*` 实例，完整复用现有的领取、评审、验收与留痕流转。
5. **极薄触发层 + 惰性兜底**：macOS 仅注册 1 个统一 `launchd` 定时 tick 守护（`workdeck schedule install-daemon`），配合 `brief` / `tick` 惰性检查，彻底规避休眠/关机/换机漏跑。

## 2. 周期模式与执行边界

| 维度 | 取值 | 语义与适用场景 |
| :--- | :--- | :--- |
| `schedule_mode` | `fixed` | 固定日历周期（支持标准 5 段 cron 及 `daily@09:00`、`weekdays@09:00`、`weekly@mon 09:00`、`monthly@1 09:00`、`hourly`）。适合周报、站点巡检、固定例会准备。 |
| `schedule_mode` | `after_completion` | 非固定 / 完成后滚动周期（支持 `12h`、`3d`、`2w`、`1m`）。只有上一条派生实例完成后，才按 `completed_at + interval` 重算下次时间。适合分支清理、设备备份、文档复盘。 |
| `schedule_mode` | `flexible` | 弹性周期桶（`daily`、`weekly`、`biweekly`、`monthly`、`quarterly`）。不绑定具体时刻，进入新周期桶且无活跃实例时派生。 |
| `miss_policy` | `catch_up_once`（默认）/ `skip` | `fixed` 模式错过多次触发时，默认只补派最新 1 次，防止出差/关机回来产生大量重复单。 |
| `schedule_target` | `todo`（默认）/ `task` | 派生人手勾销的 `TODO-*`，或交给 AI 执行交付的 `TASK-*`（默认 `backlog`，显式开启 `--auto-ready` 才直接进 `ready`）。 |
| `dispatch_mode` | `materialize_only`（默认）/ `auto_run` | 默认仅派生标准任务单交由人或任意在线 AI 认领，安全无副作用。 |
| `host_tag` | `any`（默认）/ 自定义主机标签 | 跨机防双跑过滤：只有匹配当前主机标签的机器才会触发该规则。 |

## 3. 文件协议与防重机制

- 文件路径：`schedules/SCHED-<16-hex>.md`
- 有效状态：`active`、`paused`、`archived`
- 派生溯源：生成的 `TODO-*` / `TASK-*` 携带 `schedule_id` 与 `period_key` 字段。
- 完成后自动联动：通过 `todo.set --state completed|canceled` 或 `accept` 关闭带 `schedule_id` 的实例时，存储层在同一原子事务中回写父 `SCHED-*`（清空 `active_instance_id`；若为 `after_completion`，立即按完成时间推进 `next_run_at`）。
- 幂等防重：
  - `after_completion` / `flexible`：只要 `active_instance_id` 对应实例仍未关闭，绝不重复派生。
  - `fixed`：基于 `period_key` 幂等去重，并借助 WorkDeck 现有的 `flock` + `.workdeck-pending.json` 事务日志与 `revision` 乐观锁保护。

## 4. macOS `launchd` 单 Tick 守护

通过 `workdeck schedule install-daemon` 在 `~/Library/LaunchAgents/com.aimake.workdeck.tick.plist` 注册唯一守护进程：

- `RunAtLoad: true`：登录或加载时立即检查一次到期任务。
- `StartInterval: 900`（默认 15 分钟，可自定义）：定期调用 `workdeck --dir <data-dir> schedule tick --actor launchd`。
- 换新电脑只需同步 `.workdeck` 后重新运行一次 `workdeck schedule install-daemon`，所有周期任务立即生效。
