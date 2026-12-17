# RFC: WorkDeck Notice & Notifier（轻量通用信号与通知层）

> 状态：Implemented（v1.3 / `feat/notice-and-notifiers`）
> 目标：为 WorkDeck 引入轻量级、零 Git 心跳噪音的信号层（`Notice`）与本机多通道通知层（`Notifier`），承接站点巡检、CI/Webhook 告警以及 WorkDeck 内部任务状态变更（`verify` / `blocked`），避免把高频巡检与瞬时告警直接塞进 `TODO` / `TASK` 污染工作区。

## 1. 背景与要解决的问题

在「人 + AI Agent 共享工作区」的日常运行中，存在一类介于 **纯日志** 与 **可执行任务（TODO / TASK）** 之间的高价值信号：

1. **外部健康巡检与自动化探针**：例如个人站点定时巡检、SSL 证书到期预警、定时构建失败。如果每次巡检都写 TODO，工作区和 Git 历史会被噪音淹没；如果完全不落盘，AI 与人又无法在统一视图里感知异常。
2. **内部任务流转提醒**：当后台 Agent 提交交付（进入 `verify`）或遇到阻塞需要人工拍板（进入 `blocked` / `need_decision`）时，用户希望在手机（如 Bark）或桌面端第一时间收到一次干净的提醒，而不是频繁手动刷新工作台。

参考业界成熟模式（Upptime 瞬态防抖、Gatus `failure-threshold` 连续失败阈值、Healthchecks.io 心跳静默、OpenClaw `HEARTBEAT_OK` 状态指示灯），WorkDeck 将**信号（Notice）**与**行动（TODO / TASK）**分层解耦：

- **正常心跳（`ok`）零 Git 噪音**：只更新本地 `.runtime/probes.json`（被 `.gitignore` 忽略），不写任何 Markdown 文件。
- **异常信号（`fail`）去重与防抖**：按唯一 `key` 聚合；连续失败达到 `failure_threshold` 后才创建或更新 `notices/NOTICE-<16-hex>.md`。
- **边沿触发通知（Edge-Triggered）**：只在「首次打开 / 级别升级 / 恢复正常」三个边沿触发外部通知，绝不在持续故障期间反复轰炸。
- **一键升级为行动项**：确认需要人工跟进的 Notice，可一键 `promote` 升级为 `TODO` 或 `TASK`，原 Notice 自动标记为 `promoted` 并记录 `converted_to`。

## 2. 数据模型与存储边界

### 2.1 存储路径
- **持久化信号记录**：`<workspace>/notices/NOTICE-<16-hex>.md`（随 Git 同步，仅在发生真实异常/状态变更时写入）。
- **本地探针心跳缓存**：`<workspace>/.runtime/probes.json`（永不入 Git，记录每个 `key` 的 `last_ok_at`、`consecutive_failures`、`last_status`、`last_message`）。
- **本机通知通道配置**：`~/.config/workdeck/notifiers.yaml`（支持 `WORKDECK_NOTIFIERS_CONFIG` 环境变量覆盖）。**所有 Bark Device Key、Webhook Token 严禁进入 `.workdeck/` Git 仓库**。

### 2.2 Notice 状态机（4 态）
- `open`：当前活跃异常/提醒，出现在 `brief.open_notices` 与 Web/桌面端顶部状态条。
- `snoozed`：用户暂缓处理（如 `--for 24h`）；到期后若再次收到 `fail` 或到期自动恢复为 `open`。
- `resolved`：已恢复（探针上报 `ok` 自动恢复，或用户手动 `resolve`/`dismiss`）。
- `promoted`：已升级为 `TODO` 或 `TASK`（记录 `converted_to`），不再出现在活跃告警栏。

### 2.3 Frontmatter 扩展字段（全部 `omitempty` 向前兼容）

```yaml
id: NOTICE-xxxxxxxxxxxxxxxx
title: "example-site 巡检异常 (HTTP 502)"
state: open                 # open | snoozed | resolved | promoted
notice_key: "site:example"
severity: critical          # info | warn | critical
source_kind: probe          # probe | task | schedule | ci | agent | manual
occurrences: 3
failure_threshold: 2
first_seen_at: "2026-12-16T10:00:00Z"
last_seen_at: "2026-12-16T10:30:00Z"
resolved_at: ""
snoozed_until: ""
notified_at: "2026-12-16T10:05:00Z"
converted_to: []
```

## 3. CLI 与 MCP 接口

### 3.1 CLI 命令
```bash
# 上报外部探针/信号（status: ok | fail）
workdeck notice report --key site:example --status fail \
  --severity critical --title "example HTTP 502" \
  --body "Upstream 502 Bad Gateway" --threshold 2 --product infra

# 巡检正常时上报心跳（仅写 .runtime/probes.json；若此前有 open notice 则自动 resolve 并发送恢复通知）
workdeck notice report --key site:example --status ok

# 查看、暂缓、关闭、升级
workdeck notice list [--state open|snoozed|resolved|promoted] [--severity critical|warn|info] [--product P]
workdeck notice show NOTICE-xxx
workdeck notice snooze NOTICE-xxx --for 24h [--note 原因]
workdeck notice resolve NOTICE-xxx [--note 原因]
workdeck notice dismiss NOTICE-xxx [--note 原因]
workdeck notice promote NOTICE-xxx [--target todo|task] [--priority P1]

# 通知通道状态检查（脱敏展示）与连通性测试
workdeck notifier status
workdeck notifier test [--channel bark] [--severity info]
```

### 3.2 MCP 工具
- `workdeck_report_notice`
- `workdeck_list_notices`
- `workdeck_resolve_notice`
- `workdeck_snooze_notice`
- `workdeck_promote_notice`
- `workdeck_notifier_status`

`workdeck_brief` 返回中新增 `open_notices` 数组（按严重级别与更新时间排序，自动过滤未到期的 `snoozed`）。

## 4. Notifier 配置与推送策略

`~/.config/workdeck/notifiers.yaml` 示例：

```yaml
quiet_hours:
  enabled: true
  start: "23:00"
  end: "08:00"
  timezone: "Asia/Shanghai"
  bypass_on_critical: true

channels:
  - name: bark
    type: bark
    enabled: true
    url: "<bark-server-url>/<device-key>"
    group: "WorkDeck"
    sound: "minuet"
    min_severity: warn       # info | warn | critical
    notify_on_recovery: true

  - name: ops-webhook
    type: webhook
    enabled: false
    url: "<webhook-endpoint-url>"
    headers:
      Authorization: "Bearer <token>"
    min_severity: warn
    notify_on_recovery: true

  - name: mac-banner
    type: macos
    enabled: true
    min_severity: info
```

### 推送触发规则
1. **Opened**：Notice 首次创建并进入 `open`（达到 `failure_threshold`）。
2. **Escalated**：同一 `key` 的 `open` Notice 级别升高（如 `warn` -> `critical`）。
3. **Recovered**：`open` / `snoozed` Notice 收到 `status=ok` 自动恢复为 `resolved`（需通道开启 `notify_on_recovery: true`）。
4. **静默时段**：处于 `quiet_hours` 窗口内时，非 `critical` 通知自动抑制；若 `bypass_on_critical: true`，`critical` 级别仍会穿透推送。

## 5. WorkDeck 内部事件联动

无需额外配置，WorkDeck 在核心任务流转时自动产生轻量信号（可通过 `WORKDECK_DISABLE_INTERNAL_NOTICES=1` 关闭）：

- `report`（任务进入 `verify`）：发射 `key=task:<ID>:verify`、`severity=info`、`source_kind=task`。
- `block`（任务进入 `blocked`）：发射 `key=task:<ID>:blocked`、`severity=warn`（若 `need_decision=true` 则为 `critical`）、`source_kind=task`。
- `accept` / `ready` / `reopen`：自动将对应的 `task:<ID>:verify` 或 `task:<ID>:blocked` Notice 静默标记为 `resolved`。

## 6. UI 呈现原则

遵循「无事静默，有事克制」原则：
- 当 `open_notices` 为空时，不新增侧边栏 Tab，不打扰主视图。
- 当存在活跃 `open_notices` 时，在「大盘」和「工作台」顶部展示紧凑的单行/折叠信号条，支持一键 **升级待办（Promote）**、**暂缓 24h（Snooze）**、**关闭（Dismiss）** 以及点击查看详情。
