# WorkDeck 文档索引

本目录持续维护 WorkDeck 的使用指南、核心架构、子系统规范与版本发布记录。仅极少数已被新架构彻底取代的早期构想稿移入 [`archive/`](./archive/)。

## 顶层文档（仓库根目录）

- [`../README.md`](../README.md) / [`../README.en.md`](../README.en.md)：产品定位、安装方式与快速上手。
- [`../BLUEPRINT.md`](../BLUEPRINT.md)：产品定位与核心形态蓝图。
- [`../DESIGN.md`](../DESIGN.md)：协议状态机、Markdown/YAML 文件格式与安全边界设计。
- [`../AGENTS.md`](../AGENTS.md)：仓库分支、提交、跨端契约与本地验证门禁规范。
- [`../INSTALL_BY_AI.md`](../INSTALL_BY_AI.md)：零门槛 AI 一键安装与配置指南。
- [`../CONTRIBUTING_FOR_AI.md`](../CONTRIBUTING_FOR_AI.md)：AI 协作贡献指南与提交门禁。
- [`../CHANGELOG.md`](../CHANGELOG.md)：版本变更记录。

## 快速上手与日常使用

- [`guide.md`](./guide.md)：面向日常用户的 1 页纸使用指南（IDEA/TODO/TASK 分流、v1.9 核心视图、实时时间线与验收闭环）。
- [`agent-workflow.md`](./agent-workflow.md)：主 Agent 与执行 Agent 的标准协作、CLI+Skills 优先与 MCP Profile（`core`/`admin`/`full`）规范。
- [`remote-and-agents-guide.md`](./remote-and-agents-guide.md)：用手机、iPad、电脑与云端 AI 给 WorkDeck 记待办。
- [`catalog.md`](./catalog.md)：`catalog.json` 多仓工作区目录来源配置说明。

## 核心架构与协议规范

- [`workspace-architecture-and-blueprint.md`](./workspace-architecture-and-blueprint.md)：引擎层 / 蓝图层 / 工作区数据层三层解耦架构与模板方案。
- [`github-backed-workspace.md`](./github-backed-workspace.md)：本地 MCP + GitHub 模板仓库双层互补与自动同步架构。
- [`desktop-web-parity.md`](./desktop-web-parity.md)：macOS 原生主力工作台与 Web 只读/应急面板的定位与分层边界。
- [`ship-log-and-commit-protocol-rfc.md`](./ship-log-and-commit-protocol-rfc.md)：0-token 结构化同步提交协议、`workdeck://` 深度链接与今日交付日志规范（v1.5 已落地）。
- [`cross-device-remote-collab-plan.md`](./cross-device-remote-collab-plan.md)：多机同步验收清单、冲突恢复与远程协作边界。
- [`extension-architecture.md`](./extension-architecture.md)：AI 原生三层声明式扩展架构蓝图。

## 子系统设计规范（已落地 · 持续维护）

- [`read-first-dashboard-design.md`](./read-first-dashboard-design.md)：只读优先「全局大盘」与新鲜度设计规范。
- [`recurring-schedules-rfc.md`](./recurring-schedules-rfc.md)：周期性任务引擎（`SCHED-*`）与单心跳守护进程规范（v1.2+）。
- [`notice-and-notifiers-rfc.md`](./notice-and-notifiers-rfc.md)：轻量信号与多通道通知层（`Notice & Notifier`）规范（v1.3+）。
- [`agent-handoff-and-acp-rfc.md`](./agent-handoff-and-acp-rfc.md)：Agent 对话跳转（DeepLink）与 ACP Registry 宿主统一架构（v1.4+）。
- [`triage-engine-byoa-rfc.md`](./triage-engine-byoa-rfc.md)：macOS「助手 · 巡检与 AI 参谋简报」（`TriageEngine`）纯 BYOA 架构设计（v1.5+）。

## 多 Agent 与编排集成

- [`dual-session-multi-agent-architecture.md`](./dual-session-multi-agent-architecture.md)：双会话多 Agent 架构、配额治理与合规设计。
- [`codex-worker.md`](./codex-worker.md)：Codex 后台定时接单、授权范围与冷却恢复指南。
- [`orchestrator-integration.md`](./orchestrator-integration.md)：T3 Code、Orca 与 MCP 编排器集成指南。

## 版本发布与历史归档

- [`releases/v1.9.3.md`](./releases/v1.9.3.md)：WorkDeck v1.9.3 正式发布说明（性能优化、ID/正文搜索修复与原生截图刷新）。
- [`releases/v1.9.2.md`](./releases/v1.9.2.md)：WorkDeck v1.9.2 正式发布说明（汇总 v1.7.0–v1.9.2）。
- [`releases/v1.6.0.md`](./releases/v1.6.0.md)：WorkDeck v1.6.0 正式发布说明。
- [`releases/v1.5.0.md`](./releases/v1.5.0.md)：WorkDeck v1.5.0 正式发布说明。
- [`archive/product-roadmap-v2.md`](./archive/product-roadmap-v2.md)：历史归档——早期 V2 演进规划（已全部落地）。
- [`archive/architecture-v3.md`](./archive/architecture-v3.md)：历史归档——早期 V3 WorkDeck Bot 构想（已被新架构替代）。

