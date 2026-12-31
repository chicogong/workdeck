---
name: workspace-onboarding
description: Onboard any local multi-repo workspace into WorkDeck by inspecting directory layout via workdeck init --plan --json, generating .workdeck/workspace.yaml and per-repo .workdeck.yaml metadata, organizing active vs snapshot/archive docs, and verifying with workdeck doctor --repos --json.
---

帮助任意开源用户把本地多仓库目录快速、标准化地接入 WorkDeck，实现产品目录零手工维护、基础设施自动次级折叠、资料库按主线/快照/归档三层降噪。

本 Skill 兼容 **Claude Code / Codex / Cursor / Gemini CLI / OpenCode**：
- 安装到工作区根目录（`.agents/skills/workspace-onboarding/SKILL.md`）：`workdeck skills.install --title workspace-onboarding --state root`
- 任意 Agent 直接读取原文：`workdeck skills.show --title workspace-onboarding`

## 1. 接入工作流（4 步完成）

1. **只读扫描工作区结构**
   ```bash
   workdeck init --plan --json
   ```
   检查返回的分组（`groups`）、候选仓库（`repos`）、建议的 `kind`（`product` / `infra` / `ops` / `experiment` / `archive`）与文档层级分布。不要跳过这一步直接猜路径。

2. **生成或更新工作区级配置 `.workdeck/workspace.yaml`**
   只在确实需要自定义分组角色、忽略目录或覆盖个别仓库元数据时写入：
   ```yaml
   version: 1
   groups:
     - match:
         - products/**
       kind: product
       tier: active
     - match:
         - infra/**
       kind: infra
       tier: active
     - match:
         - experiments/**
       kind: experiment
       tier: archive
   ignore:
     - "**/node_modules/**"
     - "**/dist/**"
   overrides:
     # 仅对不方便在仓库内放 .workdeck.yaml 的仓库做轻量覆盖
     my-infra-repo:
       kind: infra
       shape: Infra
       summary: Shared deployment scripts and environment config.
   ```

3. **按需补充单仓 `.workdeck.yaml`（可选，最小化原则）**
   WorkDeck 默认零配置从 `README.md` 的 H1 与首段提取标题与简介；仅当目录名不够直观、需要把仓库归类为 `infra`/`ops`、或需要显式指定主线文档（`docs.primary`）与忽略目录（`docs.ignore`）时，在对应仓库根目录新增极简 `.workdeck.yaml`：
   ```yaml
   name: My Product
   kind: product          # product | infra | ops | experiment | archive
   shape: Web App         # 简短形态标签，如 CLI / Desktop App / SDK / Infra
   summary: One-sentence product positioning shown in the catalog.
   docs:
     primary:
       - README.md
       - docs/architecture.md
     ignore:
       - docs/generated/**
   ```

4. **刷新目录并运行健康巡检**
   ```bash
   workdeck catalog --json
   workdeck docs list --tier active --json
   workdeck doctor --repos --json
   ```
   确认：
   - 核心产品均有清晰 `name`、`shape` 与 `summary`（无空白简介）；
   - 基础设施/运维仓库标记为 `infra` 或 `ops`，在 UI 中自动折叠到次级分组；
   - 资料库默认 `active`（主线）视图不被历史日期快照（`YYYY-MM-DD`）或 `archive/`/`experiments/` 文档淹没；
   - `workdeck doctor --repos --json` 无高危告警或断链。

## 2. 文档分层约定

- **主线（`active`）**：仓库根 `README.md`、`docs/` 下的架构/指南/规范文档，以及 `.workdeck.yaml` 中显式声明的 `docs.primary`。
- **快照（`snapshot`）**：带日期前缀（如 `2026-03-10-*.md`）的阶段复盘、评审记录或 `docs/snapshots/`、`experiments/` 下的文档。
- **归档（`archive`）**：位于 `archive/`、`legacy/`、`deprecated/` 或 frontmatter 声明 `status: archived` 的历史文档。

## 3. 安全边界

- 不要在 `.workdeck/workspace.yaml` 或 `.workdeck.yaml` 中写入密钥、Token 或私有凭证。
- 不要擅自重命名已有 Git 仓库目录或改动 CI/部署路径；优先通过配置字段表达分组与语义。
- 修改配置前先展示 `workdeck init --plan --json` 摘要，向用户确认哪些仓库归入核心产品、哪些归入基础设施。
