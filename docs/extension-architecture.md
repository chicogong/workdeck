# WorkDeck 扩展架构蓝图（AI-Native Extensibility）

WorkDeck 不要求用户学习复杂的插件 SDK、写胶水代码或维护二进制兼容。因为工作区本身就是**本地优先的 Markdown + YAML 目录**，扩展 WorkDeck 的核心理念是：**把结构声明化，把开发交给你的 AI。**

无论你想新增一套产品分类（例如「开源 / 商业 / 博客 / 图书 / 视频」），还是想搭建一个「今年做什么、明年做什么」的年度目标与项目汇报系统，都不需要改动主程序。

## 三层扩展模型

### 第一层：工作区声明式配置（零代码，覆盖 80% 定制需求）

在你的工作区目录（`.workdeck/`）下预留两类声明文件：

1. **自定义分类体系（`catalog/taxonomy.yaml`）**
   自由定义产品分组、时间维度标签（如 `year: 2026 / 2027`、`quarter: Q1-Q4`）和自定义属性，桌面端与 Web 端自动按配置生成侧边栏分组与筛选器。
2. **自定义侧边栏视图（`views/*.yaml`）**
   只需十几行声明式 YAML，即可在左侧边栏的「自定义」分组中热加载出专属页面。支持 `board`（分栏看板）、`timeline`（时间线）、`table`（汇总表）和 `doc-list`（文档列表）四种展示形态。

示例：按年区分「今年 / 明年」目标与项目汇报（`.workdeck/views/annual-plan.yaml`）：

```yaml
id: annual-plan
title: 年度规划与汇报
icon: calendar.badge.clock
layout: board
group_by: meta.year
columns: ["2026", "2027"]
filter:
  kind: [goal, review, report]
```

### 第二层：轻量扩展包（`extensions/<name>/`）

当你需要把「视图 + 文档模板 + AI 执行套路」整合成一套可复用玩法时，可以将它们放入单个自包含文件夹：

```text
.workdeck/extensions/annual-review/
├── manifest.yaml      # 名称、简介、图标、版本
├── views/             # 声明式自定义视图
├── templates/         # 年度目标、季度复盘、项目汇报 Markdown 模板
├── SKILL.md           # 给任意 AI Agent 读的操作指南（如何汇总、归档、汇报）
└── scripts/           # 可选脚本：仅通过 workdeck CLI 读写数据，与主程序解耦
```

用户不需要懂任何编程语言，只需对自己的 AI 助手说一句：「按 WorkDeck 扩展规范，帮我生成一个『年度目标与项目汇报』扩展包」，AI 即可直接生成并生效。

### 第三层：开源社区回流

- **玩法级贡献（零 Go/Swift 门槛）**：因为扩展包完全由 YAML、Markdown 与 `SKILL.md` 组成，无编译风险也无二进制依赖，任何好用且经过验证的工作流都可以直接通过 PR 分享给社区。
- **底座级贡献**：如需为 WorkDeck 新增原生视图引擎或底层协议能力，请参阅仓库根目录的 [`CONTRIBUTING_FOR_AI.md`](../CONTRIBUTING_FOR_AI.md)。

## 演进路线

- **v1.0**：确立本地优先架构、全局大盘、工作台、零命令行 AI 接入与本扩展规范蓝图。
- **v1.1（当前）**：已落地 `catalog/taxonomy.yaml`、`views/*.yaml` 与 `extensions/<name>/` 声明式解析引擎（`workdeck extensions init` / `extensions list` / `views list` / `views show` / `taxonomy`），并内置首个官方示例扩展包「年度规划与项目汇报（今年/明年）」。
