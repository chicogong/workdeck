## 变更摘要

<!-- 用 2-3 句话说明本次改动解决了什么问题、关联哪份方案或任务 -->

## 变更类型

- [ ] `feat` 新功能
- [ ] `fix` 缺陷修复
- [ ] `chore` 工程规范 / 构建 / CI
- [ ] `docs` 文档 / RFC 方案

## 验证清单

- [ ] `make check` 通过（`go vet` + `go test -race` + `scripts/test_flow.py`）
- [ ] 若改动 `ui/`：已跑 `make test-ui` 或手工验证亮/暗色与 Markdown/Mermaid 渲染
- [ ] 若改动 `macos/`：已跑 `make build` 与 `swift test --disable-automatic-resolution`
- [ ] 若改动 `internal/workspace/store.go` 的 `Record` 字段：已同步更新 `macos/WorkspaceModel.swift` 的 `WorkRecord`
- [ ] 已更新 `CHANGELOG.md`（`[Unreleased]`）及必要文档
