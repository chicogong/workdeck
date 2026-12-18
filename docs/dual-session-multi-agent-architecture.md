# WorkDeck 双会话多 Agent 架构与合规设计（RFC · v1.4）

> 核心主旨：**AI 管流转，人看水位、下指令、做验收。** WorkDeck 不是另一个重型 IDE，也不是给人类手填表单的工单系统，而是让任意多款 AI 工具共享同一份本地真相源、记忆与验收门禁的开源编排内核。

## 1. 双会话模型：任意主会话（Home） + 通用执行者（Generic Worker）

在多 Agent 实战中，把「战略讨论、需求拆解」与「写代码、跑单测、做巡检」塞进同一个长对话，会迅速导致上下文污染、Token 暴涨与状态失控。WorkDeck 推荐标准的**双会话分离范式**：

1. **会话 A · 指挥会话（Home / Super Agent）**：
   - **零工具绑定**：你平时最顺手的任何 AI 宿主（Codex、Cursor / Grok Build、Antigravity `agy`、Claude Code、OpenCode 或 WorkDeck 桌面内嵌 Bot）都可以担任 Home 主会话。
   - **职责**：通过 `workdeck mcp`（52 个工具）与随包 `workspace-coordinator` Skill，听懂你的自然语言指令，负责收集灵感、拆单、登记与排班 N 个 Agent（`workdeck_roster_plan`，先预演后落盘）、查看全局水位与额度（`workdeck_doctor` / `workdeck_worker_status`）、紧急暂停与验收汇总。
   - **为什么省额度**：主会话几乎不读大段源码或终端报错，上下文极清爽，只做高价值调度。

2. **会话 B · 执行会话（Generic Worker）**：
   - **按任务轻重分三轨，物理隔离**：
     - **`interactive`（Orca 风格原生终端 TUI，推荐用于写代码/重构）**：执行 `workdeck worker run <agent> --interactive`，原子领单后直接在终端拉起官方原生 CLI（保留原生审批、随时可打断与续聊），在独立 `git worktree` 中交付并回写 `workdeck report`。
     - **`acp` / `app-server`（T3 Code / WorkDeck 桌面内嵌流）**：直接在 WorkDeck 桌面端通过 `codex app-server` 或 ACP Registry 连接官方 Agent，保留结构化审批与一键回跳原会话（`session_ref`）。
     - **`headless`（4 道 0 Token 闸门轻量巡检）**：仅用于只读巡检、记忆体检、文档整理或免费模型（如 OpenCode Free、Gemini 4 Hydrogen Low）任务；由单一 `com.aimake.workdeck.workers` 守护定期 `workdeck worker sweep`，绝不后台偷跑 `interactive` 编码 Agent。

## 2. 四层解耦与 0 Token 省额度闸门

| 层级 | 载体 | 是否产生 Markdown 噪音 | 关键机制 |
| --- | --- | --- | --- |
| **L1 · 系统静默心跳** | `com.aimake.workdeck.tick` (`schedule tick --with-sync`) + `WorkDeck.app` 切前台秒刷 | **否** | 每 15 分钟统一触发到期周期与静默 `sync auto`（含 `memories/`），不生成任何垃圾待办；桌面端 `didBecomeActive` 秒刷 + `memoriesStamp` 自动重载 |
| **L2 · 业务周期规则** | `.workdeck/schedules/SCHED-*.md` | **是（按需）** | 支持 `fixed`、`after_completion`、`flexible` 三模式，验收关闭后自动推进下次周期 |
| **L3 · N-Agent 名册与 4 闸门** | `catalog/AGENT-*.md` + `workdeck roster` / `workdeck worker` | **否** | 唤醒时依次经过 ① 全局/单 Agent 暂停开关 → ② 每日硬上限 `max_daily` → ③ 非阻塞 `flock` 锁 → ④ 纯 Go 15ms 原子 `poll`（含 `start_after` 与 `agent_resume_at` 校验），**前四步全为 0 Token** |
| **L4 · 独立验收与原生提醒** | `WorkDeck.app` `UNUserNotificationCenter` + `verify` / `need-decision` | **是（留痕）** | 原生应用图标通知直达对应记录，强制独立验收人门禁 |

## 3. 定时启动与 5 小时滚动额度窗口轮换

针对主流订阅常见的 5 小时滚动额度窗口（如 ChatGPT Plus/Pro Codex、Claude 订阅）：

- **任务级延迟启动**：`workdeck ready <TASK> --after 5h`（或 `--at 03:00`），写入 `start_after`，到期前 `poll` 自动跳过（0 Token）。
- **Agent 级定时冷却**：`workdeck roster pause codex --for 5h`（或 `--until 03:00`），写入 `agent_resume_at`，窗口重置后下一次心跳自动翻回 `active` 并清空冷却时间。

## 4. 2026 多厂商条款合规底线

WorkDeck 所有内置适配器均严格遵循三条红线：

1. **只调用官方未修改原生 CLI / 协议**（`codex` / `codex app-server`、`agy` / `agy acp`、`agent`/`cursor-agent`、`claude`、`opencode`、`gemini` 或用户自定义命令），**绝不提取、复制或代理任何个人订阅 OAuth Token**；
2. **个人订阅仅限本人单机本地环境**：不用于多人共享、转售或公开开源仓库 CI/CD（CI/CD 一律走 API Key）；
3. **默认不绕过权限审批**：`headless` 模式默认不传 `--dangerously-skip-permissions`，写代码任务默认 `interactive` 或结构化审批流。

## 5. 新用户 60 秒零门槛上手

```bash
# 1. 全局健康体检（自动探测本机已安装 AI CLI、记忆、Skill 与守护状态）
workdeck doctor

# 2. 预演并应用双会话起步配置（保留已有自定义画像，不覆盖）
workdeck setup
workdeck setup --apply

# 3. 之后直接对任意主会话 AI 说自然语言，无需背 CLI 参数
```
