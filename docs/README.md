# WorkDeck 文档索引

本目录用于维护 WorkDeck 的架构说明、协作工作流与演进方案（RFC）。

## 顶层文档（仓库根目录）

- [`../README.md`](../README.md) / [`../README.en.md`](../README.en.md)：产品介绍、安装方式与快速上手。
- [`../BLUEPRINT.md`](../BLUEPRINT.md)：产品定位与核心形态蓝图。
- [`../DESIGN.md`](../DESIGN.md)：协议状态机、文件格式与安全边界设计。
- [`../AGENTS.md`](../AGENTS.md)：仓库分支、提交、跨端契约与本地验证门禁规范。
- [`../CHANGELOG.md`](../CHANGELOG.md)：版本变更记录。

## 使用与工作流文档（`docs/`）

- [`agent-workflow.md`](./agent-workflow.md)：主 Agent 与执行 Agent 的标准协作与验收协议。
- [`catalog.md`](./catalog.md)：`catalog.json` 产品档案、仓库清单与文档指南配置说明。

## 演进方案与 RFC（`docs/`）

- [`github-backed-workspace.md`](./github-backed-workspace.md)：GitHub 驱动工作区、自动同步与多端闭环方案（Phase 1–3 已合入 `develop`）。
- [`product-roadmap-v2.md`](./product-roadmap-v2.md)：V2 演进方案——10 秒验收闭环、多 Agent MCP 底座与 UI/架构/性能深度审计（当前评审中）。
