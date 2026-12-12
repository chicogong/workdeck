# 桌面端（SwiftUI）与网页端（Web UI）代码统一与对齐方案

## 背景与问题

当前 WorkDeck 同时维护两套前端实现：

- **网页端（`ui/`）**：零依赖原生 HTML/CSS/JS，通过本地 Go HTTP 服务（`internal/server`）暴露的 `/api` 读写数据。
- **macOS 桌面端（`macos/`）**：原生 SwiftUI + AppKit（`NSTableView`），同样调用本地 Go 服务的 `/api`，但在部分详情/编辑面板复用 `EmbeddedPanel.swift`（内嵌 `WKWebView`）。

两套前端独立演进导致两个核心痛点：
1. **业务聚合逻辑重复**：列表过滤、优先级解析、产品进度统计、「新」新鲜度判定、相对时间格式化、同步反馈状态等在 JS 与 Swift 里各写一遍，容易出现口径漂移。
2. **新视图双倍维护**：例如刚落地的「只读全局大盘（Mission Board）」，Web 端上线后，桌面端如果完全用 SwiftUI 重写一遍，维护成本高且样式难以保持一致。

## 推荐方案：Go 单一读模型 + 混合原生壳（Hybrid Thin-Client）

不建议彻底放弃原生 macOS 壳（否则会丢失 3 栏原生分栏、Dock 红点、系统通知、全局快捷键、原生 Coordinator 对话体验），也不建议继续双端手写重复聚合逻辑。推荐分两层收敛：

### 1. 数据与状态收敛到 Go 后端（单一事实来源）

将所有「衍生计算」从 `ui/workspace.js` 和 `macos/WorkspaceModel.swift` 下沉到 `internal/workspace`：

- **`brief` / `board.summary` 读模型**：由 Go 统一返回 KPI 计数（运行中、待拍板/验收、活跃待办、24h 新接入）、产品进度聚合、记录 `fresh_level`（`0` / `1` / `2`）与解析后的 `display_title` / `display_product` / `display_priority`。双端只做纯渲染，不再各自用正则解析 `[P0][产品]`。
- **同步状态与步骤协议**：后续可将 `sync` 扩展为结构化步骤回执（甚至 SSE/流式进度），返回 `steps`、`committed`、`pulled`、`pushed`、`skipped_attachments`，双端共用同一套进度条与明细文案规则。

### 2. 桌面端采用「原生壳 + Web 富视图」分层边界

| 能力域 | 推荐承载方式 | 原因 |
| :--- | :--- | :--- |
| 窗口三栏框架、快捷键、Dock 角标、系统通知 | **SwiftUI / AppKit 原生** | macOS 原生手感与系统集成不可替代 |
| 快速记录、待办勾选、拖拽排序、高频列表浏览 | **SwiftUI + `NSTableView`** | 响应极快，支持原生键盘导航与系统拖拽 |
| Coordinator 多引擎 ACP 对话 | **SwiftUI 原生** | 已与 `CoordinatorChat` 深度绑定 |
| **全局大盘（只读观测）**、复杂 Markdown/Mermaid/图文阅读、编辑表单 | **复用 `EmbeddedPanel.swift` (`WKWebView`) 加载 `ui/`** | 一份代码双端一致，新增观测卡片零重复开发 |

## 本轮已落地的对齐项

- **双端同步进度交互对齐**：Web 端与 macOS 侧栏底部均已升级为「分步进度条（`1/3` → `2/3` → `3/3`）+ 操作明细（提交/拉取/推送/跳过附件）+ 错误重试」，不再出现“一点就静默提示已同步”的断层体验。
- **双端新鲜度与时间对齐**：macOS 托盘列表已补齐与 Web 端一致的「新」徽章（6h 橙色 / 24h 青色）与相对时间（`刚刚` / `N分钟前` / `昨天`）。
- **Web 端分栏体验对齐桌面端**：Web 端 `#main` 与 `#rail` 之间已补齐可拖拽分隔条（支持普通/阅读双模式记忆与双击恢复默认），消除此前网页端无法调整侧栏宽度的短板。

## 后续演进步骤

1. **Step 1**：在 `internal/server` 新增 `board.summary` API，将 `missionBoard()` 的统计逻辑迁入 Go 并补齐单测。
2. **Step 2**：在 macOS 侧栏增加「大盘」入口，通过 `EmbeddedPanel.swift` 以只读模式挂载 Web 端大盘视图，实现大盘零重复维护。
3. **Step 3**：将 `parseBracketMeta` 与 `fresh_level` 移入 Go `Record` 序列化输出，删掉 JS 与 Swift 两端的重复解析代码。
