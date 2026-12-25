# WorkDeck 文档索引

本目录用于维护 WorkDeck 的架构说明、协作工作流与演进方案（RFC）。

## 顶层文档（仓库根目录）

- [`../README.md`](../README.md) / [`../README.en.md`](../README.en.md)：产品介绍、安装方式与快速上手。
- [`../BLUEPRINT.md`](../BLUEPRINT.md)：产品定位与核心形态蓝图。
- [`../DESIGN.md`](../DESIGN.md)：协议状态机、文件格式与安全边界设计。
- [`../AGENTS.md`](../AGENTS.md)：仓库分支、提交、跨端契约与本地验证门禁规范。
- [`../INSTALL_BY_AI.md`](../INSTALL_BY_AI.md)：零门槛 AI 一键安装与配置指南（直接复制给任意 AI 执行）。
- [`../CONTRIBUTING_FOR_AI.md`](../CONTRIBUTING_FOR_AI.md)：AI 协作贡献指南与提交门禁。
- [`../CHANGELOG.md`](../CHANGELOG.md)：版本变更记录。

## 使用与工作流文档（`docs/`）

- [Codex 后台接单与验收](./codex-worker.md)说明定时扫描、授权范围、冷却恢复和漏报处理。

- [用 AI 远程记待办](./remote-and-agents-guide.md)按电脑、iPhone、iPad、Android 与云环境列出各工具的连接步骤，说明本机刷新和跨机同步的区别。
- [`agent-workflow.md`](./agent-workflow.md)：主 Agent 与执行 Agent 的标准协作与验收协议。
- [`guide.md`](./guide.md)：面向日常用户的 1 页纸使用指南（远程 AI 记入、自动领取、大盘盯盘与闭环验收）。
- [`orchestrator-integration.md`](./orchestrator-integration.md)：T3 Code、Orca 与 MCP 编排器集成方案（Pull 模式 + v1.1 Push 模式一键派工）。
- [`extension-architecture.md`](./extension-architecture.md)：AI 原生三层声明式扩展架构蓝图（v1.1 已落地）。
- [`catalog.md`](./catalog.md)：`catalog.json` 产品档案、仓库清单与文档指南配置说明。

## 演进方案与 RFC（`docs/`）

- [`github-backed-workspace.md`](./github-backed-workspace.md)：GitHub 驱动工作区、自动同步与多端闭环方案（Phase 1–3 已合入 `develop`）。
- [`workspace-architecture-and-blueprint.md`](./workspace-architecture-and-blueprint.md)：开源三层解耦架构（引擎层 / 蓝图层 / 工作区数据层）、蓝图分层与双形态分发、Solo/Team/Open 多场景与 `sync init` / `doctor` 完整设计方案。
- [多机同步验收清单](./cross-device-remote-collab-plan.md)说明同步范围、冲突恢复、协作者权限与本地校验。
- [`read-first-dashboard-design.md`](./read-first-dashboard-design.md)：只读优先「全局大盘」与新接入动态流设计方案。
- [`desktop-web-parity.md`](./desktop-web-parity.md)：macOS 桌面端（SwiftUI）与网页端（Web UI）代码统一与混合分层架构方案。
- [`product-roadmap-v2.md`](./product-roadmap-v2.md)：V2 演进方案——10 秒验收闭环、多 Agent MCP 底座与 UI/架构/性能深度审计（Phase A、Go 分层重构与 Phase B 已合入 `develop`）。
- [`architecture-v3.md`](./architecture-v3.md)：V3 演进方案——`WorkDeck Bot`（可自定义）多引擎 ACP 底座、三概念边界、精简需求单与 Workflow 流水线、远程 GitHub Issue 单向协作。
- [`recurring-schedules-rfc.md`](./recurring-schedules-rfc.md)：可移植多设备周期性任务引擎（`SCHED-*`）设计方案——固定日历、完成后顺延与弹性窗口模式、跨设备幂等实例化与单心跳 `launchd`。
- [`notice-and-notifiers-rfc.md`](./notice-and-notifiers-rfc.md)：轻量通用信号与通知层（`Notice & Notifier`）设计方案——零 Git 心跳噪音的 `.runtime/probes.json`、去重防抖状态机、Bark / Webhook / macOS 多通道边沿推送与一键升级 TODO/TASK。
- [`triage-engine-byoa-rfc.md`](./triage-engine-byoa-rfc.md)：macOS「助手 · 巡检与 AI 参谋简报」（`TriageEngine`）纯 BYOA 架构设计——0ms 本地卡点雷达、异步 OpenCode 参谋简报（重点关注 / 风险预警 / 交 Agent 交叉代审）与轻量化交互。
