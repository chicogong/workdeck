package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
)

func TestMCPStdioLifecycleAndTodoTools(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"workdeck_add_todo","arguments":{"title":"[P1][aimake] 接入 MCP","body":"实现 stdio 和 HTTP 两种模式","priority":"P1","product":"aimake","actor":"chatgpt"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"workdeck_list_todos","arguments":{"priority":"P1","product":"aimake"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"workdeck_add_idea","arguments":{"body":"支持浏览器划词入箱","priority":"P2","actor":"gemini"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := m.serveStdio(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 responses (notification skipped), got %d: %s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil || len(listResp.Result.Tools) != 56 {
		t.Fatalf("unexpected tools/list response (want 56 tools, got %d): %s", len(listResp.Result.Tools), lines[1])
	}

	var addResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &addResp); err != nil || addResp.Result.IsError {
		t.Fatalf("unexpected add_todo response: %s", lines[2])
	}
	var created workspace.Record
	if err := json.Unmarshal([]byte(addResp.Result.Content[0].Text), &created); err != nil {
		t.Fatal(err)
	}
	if created.Priority != "P1" || created.Product != "aimake" || len(created.History) == 0 || created.History[0].Actor != "chatgpt" {
		t.Fatalf("unexpected created todo: %+v", created)
	}

	var todosResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[3]), &todosResp); err != nil || todosResp.Result.IsError {
		t.Fatalf("unexpected list_todos response: %s", lines[3])
	}
	var listed []workspace.Record
	if err := json.Unmarshal([]byte(todosResp.Result.Content[0].Text), &listed); err != nil || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("unexpected listed todos: %s", todosResp.Result.Content[0].Text)
	}
}

func TestMCPHTTPBearerAuthAndNonLoopbackGuard(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	if err := m.serveHTTP("0.0.0.0:8787", ""); err == nil {
		t.Fatal("expected non-loopback HTTP server without token to be rejected")
	}

	srv := httptest.NewServer(m.httpHandler("secret-token"))
	defer srv.Close()

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	resp, err := http.Post(srv.URL+"/mcp", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", resp.StatusCode)
	}

	// Without token, cross-origin browser requests must be rejected with 403.
	noAuthSrv := httptest.NewServer(m.httpHandler(""))
	defer noAuthSrv.Close()
	evilReq, _ := http.NewRequest(http.MethodPost, noAuthSrv.URL+"/mcp", strings.NewReader(reqBody))
	evilReq.Header.Set("Content-Type", "application/json")
	evilReq.Header.Set("Origin", "https://evil.example")
	evilResp, err := http.DefaultClient.Do(evilReq)
	if err != nil {
		t.Fatal(err)
	}
	evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin request without token, got %d", evilResp.StatusCode)
	}
}

func TestTodoDocFieldAndSingleLineTitle(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	recAny, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: workspace.Proposal{
			Title:    "第一行标题\n第二行补充",
			Body:     "详细内容",
			Priority: "P1",
			Product:  "workdeck",
			Doc:      "experiments/workdeck/docs/github-backed-workspace.md",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := recAny.(workspace.Record)
	if strings.ContainsAny(rec.Title, "\r\n") || rec.Title != "第一行标题 第二行补充" {
		t.Fatalf("expected single-line title, got %q", rec.Title)
	}
	if rec.Doc != "experiments/workdeck/docs/github-backed-workspace.md" {
		t.Fatalf("expected doc path persisted, got %q", rec.Doc)
	}
	// Traversal path must be rejected.
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action:   "todo.add",
		Proposal: workspace.Proposal{Body: "bad doc", Doc: "../secret.md"},
	}); err == nil {
		t.Fatal("expected parent traversal doc path to be rejected")
	}
}

func TestMCPFullTaskLifecycleAndDependsOn(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}

	// 1. workdeck_add_task requires >= 1 criterion and defaults to backlog.
	if _, err := call("workdeck_add_task", map[string]any{"title": "缺标准", "body": "无验收项"}); err == nil {
		t.Fatal("expected add_task without criteria to fail")
	}
	taskAAny, err := call("workdeck_add_task", map[string]any{
		"title":    "基础协议",
		"body":     "实现协议与测试",
		"criteria": []string{"单测通过"},
		"priority": "P1",
		"review":   true,
		"actor":    "coordinator",
	})
	if err != nil {
		t.Fatal(err)
	}
	taskA := taskAAny.(workspace.Record)
	if taskA.State != "backlog" {
		t.Fatalf("expected backlog default state, got %s", taskA.State)
	}

	// 2. Dependent taskB must stay blocked in workdeck_next & workdeck_claim until taskA is done.
	taskBAny, err := call("workdeck_add_task", map[string]any{
		"title":      "下游任务",
		"body":       "依赖基础协议",
		"criteria":   []string{"集成通过"},
		"depends_on": []string{taskA.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskB := taskBAny.(workspace.Record)

	// Human marks both ready.
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "ready", ID: taskA.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "ready", ID: taskB.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}

	nextAny, err := call("workdeck_next", map[string]any{"actor": "codex"})
	if err != nil {
		t.Fatal(err)
	}
	next := nextAny.([]workspace.Record)
	if len(next) != 1 || next[0].ID != taskA.ID {
		t.Fatalf("expected only taskA claimable via MCP next, got %+v", next)
	}
	if _, err := call("workdeck_claim", map[string]any{"id": taskB.ID, "actor": "codex"}); err == nil {
		t.Fatal("expected MCP claim of taskB before taskA done to fail")
	}

	// 3. Full lifecycle via MCP: claim -> plan -> (human approve) -> claim -> check -> report -> (human accept).
	if _, err := call("workdeck_claim", map[string]any{"id": taskA.ID, "actor": "codex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("workdeck_plan", map[string]any{"id": taskA.ID, "actor": "codex", "note": "分两步实施"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "approve", ID: taskA.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("workdeck_claim", map[string]any{"id": taskA.ID, "actor": "codex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("workdeck_check", map[string]any{"id": taskA.ID, "index": 1, "actor": "codex"}); err != nil {
		t.Fatal(err)
	}
	repAny, err := call("workdeck_report", map[string]any{
		"id":       taskA.ID,
		"actor":    "codex",
		"note":     "已完成",
		"evidence": "go test -race ./... OK",
		"steps":    "运行 make check",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repAny.(workspace.Record).State != "verify" {
		t.Fatalf("expected verify state, got %s", repAny.(workspace.Record).State)
	}
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "accept", ID: taskA.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}

	// 4. taskB is now unlocked; test workdeck_claim + workdeck_block.
	if _, err := call("workdeck_claim", map[string]any{"id": taskB.ID, "actor": "codex"}); err != nil {
		t.Fatalf("expected taskB claimable after taskA done, got %v", err)
	}
	blkAny, err := call("workdeck_block", map[string]any{"id": taskB.ID, "actor": "codex", "note": "等待外部 API Key"})
	if err != nil {
		t.Fatal(err)
	}
	if blkAny.(workspace.Record).State != "blocked" {
		t.Fatalf("expected blocked state, got %s", blkAny.(workspace.Record).State)
	}
}

func TestMCPUpdateAndCancelTodo(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}
	addedAny, err := call("workdeck_add_todo", map[string]any{
		"title":    "[P1][blog] 推送最新 10 个提交",
		"body":     "旧正文",
		"priority": "P1",
		"product":  "blog",
		"actor":    "gemini",
	})
	if err != nil {
		t.Fatal(err)
	}
	added := addedAny.(workspace.Record)

	updatedAny, err := call("workdeck_update_todo", map[string]any{
		"id":       added.ID,
		"title":    "[P1][blog] 推送最新 12 个提交",
		"body":     "新正文",
		"note":     "滚动更新",
		"actor":    "gemini",
		"revision": added.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	updated := updatedAny.(workspace.Record)
	if updated.Title != "[P1][blog] 推送最新 12 个提交" || updated.Body != "新正文" || updated.Revision != added.Revision+1 {
		t.Fatalf("unexpected updated todo: %+v", updated)
	}

	canceledAny, err := call("workdeck_set_todo", map[string]any{
		"id":       added.ID,
		"state":    "canceled",
		"note":     "已被新提交覆盖",
		"actor":    "human",
		"revision": updated.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	canceled := canceledAny.(workspace.Record)
	if canceled.State != "canceled" {
		t.Fatalf("expected canceled state, got %s", canceled.State)
	}
	last := canceled.History[len(canceled.History)-1]
	if last.Actor != "human" || last.Action != "todo.set" || last.Note != "canceled · 已被新提交覆盖" {
		t.Fatalf("unexpected cancel history: %+v", last)
	}
}

func TestMCPScheduleTools(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}

	addedAny, err := call("workdeck_add_schedule", map[string]any{
		"title":         "每周依赖安全巡检",
		"body":          "运行 go vet 与漏洞检查",
		"schedule_mode": "fixed",
		"schedule_spec": "weekly@mon 09:00",
		"timezone":      "UTC",
		"target":        "todo",
		"priority":      "P1",
		"product":       "workdeck",
		"actor":         "gemini",
	})
	if err != nil {
		t.Fatal(err)
	}
	sched := addedAny.(workspace.Record)
	if !strings.HasPrefix(sched.ID, "SCHED-") || sched.ScheduleMode != "fixed" || sched.State != "active" {
		t.Fatalf("unexpected schedule: %+v", sched)
	}

	listedAny, err := call("workdeck_list_schedules", map[string]any{"product": "workdeck"})
	if err != nil {
		t.Fatal(err)
	}
	listed := listedAny.([]workspace.Record)
	if len(listed) != 1 || listed[0].ID != sched.ID {
		t.Fatalf("unexpected listed schedules: %+v", listed)
	}

	dryAny, err := call("workdeck_tick_schedules", map[string]any{
		"dry_run": true,
		"now":     "2099-01-05T10:00:00Z",
		"actor":   "gemini",
	})
	if err != nil {
		t.Fatal(err)
	}
	dryRes := dryAny.(workspace.TickReport)
	if len(dryRes.Due) != 1 || len(dryRes.Created) != 0 {
		t.Fatalf("expected 1 due and 0 created on dry_run: %+v", dryRes)
	}

	tickAny, err := call("workdeck_tick_schedules", map[string]any{
		"now":   "2099-01-05T10:00:00Z",
		"actor": "gemini",
	})
	if err != nil {
		t.Fatal(err)
	}
	tickRes := tickAny.(workspace.TickReport)
	if len(tickRes.Created) != 1 || !strings.HasPrefix(tickRes.Created[0].ID, "TODO-") {
		t.Fatalf("expected 1 materialized TODO: %+v", tickRes)
	}

	pausedAny, err := call("workdeck_set_schedule", map[string]any{
		"id":    sched.ID,
		"state": "paused",
		"note":  "假期暂停",
		"actor": "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pausedAny.(workspace.Record).State != "paused" {
		t.Fatalf("expected paused schedule, got %+v", pausedAny)
	}
}

func TestMCPNoticeTools(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_NOTIFIERS_CONFIG", dir+"/missing-notifiers.yaml")
	m := &mcpServer{dir: dir, root: dir, profile: ProfileFull}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}

	repAny, err := call("workdeck_report_notice", map[string]any{
		"key":         "site:blog.aimake.cc",
		"status":      "fail",
		"severity":    "warning",
		"title":       "blog.aimake.cc HTTP 502",
		"body":        "Edge timeout",
		"product":     "blog",
		"source_kind": "probe",
		"threshold":   1,
		"actor":       "site-monitor",
	})
	if err != nil {
		t.Fatal(err)
	}
	rep := repAny.(map[string]any)
	noticeRec, ok := rep["notice"].(workspace.Record)
	if !ok || !strings.HasPrefix(noticeRec.ID, "NOTICE-") || noticeRec.State != "open" {
		t.Fatalf("unexpected notice report: %+v", rep)
	}

	listAny, err := call("workdeck_list_notices", map[string]any{"state": "open"})
	if err != nil {
		t.Fatal(err)
	}
	listed := listAny.([]workspace.Record)
	if len(listed) != 1 || listed[0].ID != noticeRec.ID {
		t.Fatalf("unexpected listed notices: %+v", listed)
	}

	snoozedAny, err := call("workdeck_snooze_notice", map[string]any{
		"id":    noticeRec.ID,
		"for":   "24h",
		"note":  "等待维护窗口",
		"actor": "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	if snoozedAny.(workspace.Record).State != "snoozed" {
		t.Fatalf("expected snoozed state, got %+v", snoozedAny)
	}

	promAny, err := call("workdeck_promote_notice", map[string]any{
		"id":       noticeRec.ID,
		"target":   "todo",
		"priority": "P1",
		"actor":    "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	prom := promAny.(workspace.Record)
	if !strings.HasPrefix(prom.ID, "TODO-") {
		t.Fatalf("expected promoted TODO, got %+v", prom)
	}

	statusAny, err := call("workdeck_notifier_status", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	st := statusAny.(map[string]any)
	if st["configured"] != false {
		t.Fatalf("expected missing notifiers config, got %+v", st)
	}
}

func TestMCPMemoryToolsLifecycleAndIsolation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	wsFile := filepath.Join(root, "GLOBAL_RULES.md")
	wsOriginal := "# Global Rules\nAlways run go test -race ./...\n"
	if err := os.WriteFile(wsFile, []byte(wsOriginal), 0644); err != nil {
		t.Fatal(err)
	}
	homeFile := filepath.Join(fakeHome, "private-notes.md")
	homeOriginal := "# Private Notes\nTop secret personal checklist.\n"
	if err := os.WriteFile(homeFile, []byte(homeOriginal), 0644); err != nil {
		t.Fatal(err)
	}

	m := &mcpServer{dir: dir, root: root}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}

	// 1. Register $WORKSPACE_ROOT, ~/, and web_url links via workdeck_add_memory.
	add1Any, err := call("workdeck_add_memory", map[string]any{
		"id":          "global-rules",
		"title":       "Global Rules",
		"domain":      "global",
		"inject_mode": "always",
		"path":        "$WORKSPACE_ROOT/GLOBAL_RULES.md",
		"body":        "Core workspace rules",
	})
	if err != nil {
		t.Fatalf("workdeck_add_memory ($WORKSPACE_ROOT) failed: %v", err)
	}
	add1 := add1Any.(workspace.MemoryListResult)
	if len(add1.Links) != 1 || !add1.Links[0].Exists || add1.Links[0].ResolvedPath != wsFile {
		t.Fatalf("unexpected $WORKSPACE_ROOT link: %+v", add1.Links)
	}

	add2Any, err := call("workdeck_add_memory", map[string]any{
		"id":          "home-private",
		"title":       "Home Private Notes",
		"domain":      "personal",
		"inject_mode": "on_demand",
		"path":        "~/private-notes.md",
		"body":        "Personal notes under home",
	})
	if err != nil {
		t.Fatalf("workdeck_add_memory (~/) failed: %v", err)
	}
	add2 := add2Any.(workspace.MemoryListResult)
	if len(add2.Links) != 2 || !add2.Links[1].Exists || add2.Links[1].ResolvedPath != homeFile {
		t.Fatalf("unexpected ~/ link: %+v", add2.Links)
	}

	if _, err := call("workdeck_add_memory", map[string]any{
		"id":          "external-rfc",
		"title":       "External RFC",
		"domain":      "open-source",
		"inject_mode": "manual",
		"source_type": "web_url",
		"source_url":  "https://example.com/rfc",
		"body":        "Design reference",
	}); err != nil {
		t.Fatalf("workdeck_add_memory (web_url) failed: %v", err)
	}

	// 2. workdeck_list_memories enforces domain filter and rejects invalid domain.
	if _, err := call("workdeck_list_memories", map[string]any{"domain": "invalid-domain"}); err == nil {
		t.Fatal("expected error for invalid domain filter")
	}
	osListAny, err := call("workdeck_list_memories", map[string]any{"domain": "open-source"})
	if err != nil {
		t.Fatal(err)
	}
	osList := osListAny.(workspace.MemoryListResult)
	if len(osList.Links) != 2 { // global-rules + external-rfc
		t.Fatalf("expected 2 links in open-source domain, got %d", len(osList.Links))
	}

	// 3. workdeck_show_memory reads original file read-only and does not fetch web_url.
	shownHomeAny, err := call("workdeck_show_memory", map[string]any{"id": "home-private"})
	if err != nil {
		t.Fatal(err)
	}
	shownHome := shownHomeAny.(map[string]any)
	if !strings.Contains(shownHome["body"].(string), "Top secret personal checklist.") || shownHome["resolved_path"] != homeFile {
		t.Fatalf("unexpected show home-private result: %+v", shownHome)
	}
	shownURLAny, err := call("workdeck_show_memory", map[string]any{"id": "external-rfc"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shownURLAny.(map[string]any)["body"].(string), "URL: https://example.com/rfc") {
		t.Fatalf("unexpected web_url show result: %+v", shownURLAny)
	}

	// 4. workdeck_set_memory validates inject_mode enum and updates links.yaml.
	if _, err := call("workdeck_set_memory", map[string]any{"id": "home-private", "inject_mode": "bogus"}); err == nil {
		t.Fatal("expected invalid inject_mode error")
	}
	if _, err := call("workdeck_set_memory", map[string]any{"id": "home-private", "inject_mode": "always"}); err != nil {
		t.Fatal(err)
	}

	// 5. workdeck_assemble_memories enforces domain isolation and supports explicit IDs.
	asmOSAny, err := call("workdeck_assemble_memories", map[string]any{"domain": "open-source"})
	if err != nil {
		t.Fatal(err)
	}
	asmOS := asmOSAny.(map[string]any)
	if !strings.Contains(asmOS["text"].(string), "Always run go test -race ./...") {
		t.Fatalf("expected global-rules in open-source assembly, got %q", asmOS["text"])
	}
	if strings.Contains(asmOS["text"].(string), "Top secret personal checklist.") {
		t.Fatal("domain isolation violated: personal memory leaked into open-source assembly")
	}
	asmIDsAny, err := call("workdeck_assemble_memories", map[string]any{"ids": []string{"external-rfc"}})
	if err != nil {
		t.Fatal(err)
	}
	if asmIDsAny.(map[string]any)["count"] != 1 {
		t.Fatalf("expected 1 assembled explicit ID, got %+v", asmIDsAny)
	}

	// 6. workdeck_propose_memory stages into _inbox.md and workdeck_memory_inbox reads it.
	if _, err := call("workdeck_propose_memory", map[string]any{
		"title":  "Verify MCP parity",
		"note":   "Always expose new workspace actions in mcp.go.",
		"domain": "open-source",
		"source": "TODO-test",
		"actor":  "cursor",
	}); err != nil {
		t.Fatalf("workdeck_propose_memory failed: %v", err)
	}
	inboxAny, err := call("workdeck_memory_inbox", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	inbox := inboxAny.(map[string]any)
	if inbox["inbox_count"] != 1 || !strings.Contains(inbox["body"].(string), "Always expose new workspace actions in mcp.go.") || !strings.Contains(inbox["body"].(string), "source: TODO-test") {
		t.Fatalf("unexpected inbox result: %+v", inbox)
	}

	// 7. workdeck_remove_memory removes pointer only; original files remain strictly untouched.
	remAny, err := call("workdeck_remove_memory", map[string]any{"id": "home-private"})
	if err != nil {
		t.Fatalf("workdeck_remove_memory failed: %v", err)
	}
	if len(remAny.(workspace.MemoryListResult).Links) != 2 {
		t.Fatalf("expected 2 remaining links after remove, got %d", len(remAny.(workspace.MemoryListResult).Links))
	}
	wsAfter, err := os.ReadFile(wsFile)
	if err != nil || string(wsAfter) != wsOriginal {
		t.Fatalf("original $WORKSPACE_ROOT file was modified or unreadable: err=%v", err)
	}
	homeAfter, err := os.ReadFile(homeFile)
	if err != nil || string(homeAfter) != homeOriginal {
		t.Fatalf("original ~/ file was modified or unreadable: err=%v", err)
	}

	// 8. Verify JSON-RPC stdio round-trip for workdeck_list_memories & workdeck_memory_inbox.
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"workdeck_list_memories","arguments":{"domain":"open-source"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"workdeck_memory_inbox","arguments":{}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := m.serveStdio(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON-RPC responses, got %d: %s", len(lines), out.String())
	}
	for i, line := range lines {
		var resp struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &resp); err != nil || resp.Result.IsError {
			t.Fatalf("JSON-RPC response %d failed: %s", i, line)
		}
	}
}

func TestMCPMemoryWorkbenchV2Tools(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	docFile := filepath.Join(root, "PLAYBOOK.md")
	docOrig := "# Playbook\nKeep read-only.\n"
	if err := os.WriteFile(docFile, []byte(docOrig), 0644); err != nil {
		t.Fatal(err)
	}

	m := &mcpServer{dir: dir, root: root}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}

	// 1. Add links with tags, including one broken local_file.
	if _, err := call("workdeck_add_memory", map[string]any{
		"id":          "playbook",
		"title":       "Engineering Playbook",
		"domain":      "open-source",
		"inject_mode": "always",
		"path":        "$WORKSPACE_ROOT/PLAYBOOK.md",
		"tags":        []string{"go", "workflow"},
		"body":        "Core release checklist",
	}); err != nil {
		t.Fatalf("workdeck_add_memory playbook failed: %v", err)
	}
	if _, err := call("workdeck_add_memory", map[string]any{
		"id":          "stale-file",
		"title":       "Stale Pointer",
		"domain":      "open-source",
		"inject_mode": "on_demand",
		"path":        "$WORKSPACE_ROOT/GONE.md",
		"tags":        []string{"legacy"},
	}); err != nil {
		t.Fatalf("workdeck_add_memory stale failed: %v", err)
	}

	// 2. Filter workdeck_list_memories by tag, q, and broken.
	byTag := mustCallMCP(t, call, "workdeck_list_memories", map[string]any{"tag": "workflow"}).(workspace.MemoryListResult)
	if len(byTag.Links) != 1 || byTag.Links[0].ID != "playbook" {
		t.Fatalf("unexpected tag filter result: %+v", byTag.Links)
	}
	byQ := mustCallMCP(t, call, "workdeck_list_memories", map[string]any{"q": "checklist"}).(workspace.MemoryListResult)
	if len(byQ.Links) != 1 || byQ.Links[0].ID != "playbook" {
		t.Fatalf("unexpected q filter result: %+v", byQ.Links)
	}
	byBroken := mustCallMCP(t, call, "workdeck_list_memories", map[string]any{"broken": true}).(workspace.MemoryListResult)
	if len(byBroken.Links) != 1 || byBroken.Links[0].ID != "stale-file" {
		t.Fatalf("unexpected broken filter result: %+v", byBroken.Links)
	}

	// 3. Propose two inbox entries, inspect structured items, promote one, drop one, clear cleanly.
	p1 := mustCallMCP(t, call, "workdeck_propose_memory", map[string]any{
		"title":  "Always use atomicWrite",
		"note":   "Prevent partial file writes on crashes.",
		"domain": "open-source",
		"actor":  "cursor",
	}).(map[string]any)
	p2 := mustCallMCP(t, call, "workdeck_propose_memory", map[string]any{
		"title":  "Temporary note",
		"note":   "Will be dropped",
		"domain": "global",
		"actor":  "gemini",
	}).(map[string]any)

	inbox := mustCallMCP(t, call, "workdeck_memory_inbox", map[string]any{}).(map[string]any)
	items := inbox["items"].([]workspace.MemoryInboxItem)
	if len(items) != 2 || items[0].ID != p1["inbox_id"] || items[1].ID != p2["inbox_id"] {
		t.Fatalf("unexpected structured inbox items: %+v", items)
	}

	prom := mustCallMCP(t, call, "workdeck_promote_memory", map[string]any{
		"inbox_id":    items[0].ID,
		"id":          "atomic-write-tip",
		"inject_mode": "on_demand",
		"tags":        []string{"storage", "go"},
	}).(map[string]any)
	if prom["id"] != "atomic-write-tip" || prom["inbox_count"] != 1 {
		t.Fatalf("unexpected promote result: %+v", prom)
	}

	drop := mustCallMCP(t, call, "workdeck_drop_memory_inbox", map[string]any{
		"id": items[1].ID,
	}).(map[string]any)
	if drop["inbox_count"] != 0 {
		t.Fatalf("expected 0 inbox items after drop, got %+v", drop)
	}

	// Re-stage and clear via workdeck_clear_memory_inbox.
	mustCallMCP(t, call, "workdeck_propose_memory", map[string]any{"note": "Another note"})
	cleared := mustCallMCP(t, call, "workdeck_clear_memory_inbox", map[string]any{}).(map[string]any)
	if cleared["cleared"] != 1 || cleared["inbox_count"] != 0 {
		t.Fatalf("unexpected clear result: %+v", cleared)
	}

	// 4. workdeck_memory_doctor catches the stale-file broken pointer.
	docRes := mustCallMCP(t, call, "workdeck_memory_doctor", map[string]any{}).(workspace.MemoryDoctorResult)
	if docRes.Healthy || docRes.Summary.MissingFiles != 1 || docRes.Summary.TotalLinks != 3 {
		t.Fatalf("unexpected doctor result: %+v", docRes)
	}

	// 5. Stdio JSON-RPC round-trip for doctor + filtered list.
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"workdeck_memory_doctor","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"workdeck_list_memories","arguments":{"tag":"go","broken":false}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := m.serveStdio(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var resp struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &resp); err != nil || resp.Result.IsError {
			t.Fatalf("JSON-RPC response %d failed: %s", i, line)
		}
	}

	// Original file strictly untouched.
	after, err := os.ReadFile(docFile)
	if err != nil || string(after) != docOrig {
		t.Fatalf("original file was modified: err=%v", err)
	}
}

func TestMCPRosterTools(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	srv := &mcpServer{dir: dir, root: dir}
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return srv.callTool(name, raw)
	}

	ro := true
	mustCallMCP(t, call, "workdeck_roster_set", map[string]any{
		"name":         "agy-audit",
		"harness":      "agy",
		"session_mode": "headless",
		"model":        "gemini-4-hydrogen-low",
		"roles":        []string{"audit", "memory"},
		"read_only":    ro,
	})
	mustCallMCP(t, call, "workdeck_roster_set", map[string]any{
		"name":         "codex-dev",
		"harness":      "codex",
		"session_mode": "interactive",
		"roles":        []string{"refactor", "backend"},
	})
	listed := mustCallMCP(t, call, "workdeck_roster_list", map[string]any{}).(workspace.RosterListResult)
	if listed.Total != 2 {
		t.Fatalf("expected 2 roster agents, got %+v", listed)
	}
	mustCallMCP(t, call, "workdeck_add_task", map[string]any{
		"title":    "后端模块重构",
		"body":     "重构 Go CLI",
		"priority": "P1",
		"criteria": []string{"单测通过"},
	})
	planned := mustCallMCP(t, call, "workdeck_roster_plan", map[string]any{
		"agents": []string{"agy-audit", "codex-dev"},
		"apply":  true,
	}).(workspace.RosterPlanResult)
	if !planned.Applied || len(planned.Assignments) != 1 || planned.Assignments[0].Agent != "codex-dev" {
		t.Fatalf("expected refactor task routed to codex-dev, got %+v", planned)
	}

	// Verify Super Agent pause/resume + worker status + safe default dry-run sweep via MCP.
	t.Setenv("WORKDECK_WORKER_STATE_DIR", t.TempDir())
	mustCallMCP(t, call, "workdeck_roster_resume", map[string]any{"name": "agy-audit"})
	mustCallMCP(t, call, "workdeck_roster_pause", map[string]any{"name": "agy-audit"})
	mustCallMCP(t, call, "workdeck_worker_pause_all", map[string]any{})
	stPaused := mustCallMCP(t, call, "workdeck_worker_status", map[string]any{}).(workspace.WorkerStatusResult)
	if !stPaused.GlobalPaused || len(stPaused.Agents) != 2 {
		t.Fatalf("expected global_paused=true and 2 agents, got %+v", stPaused)
	}
	mustCallMCP(t, call, "workdeck_worker_resume_all", map[string]any{})
	sweepDry := mustCallMCP(t, call, "workdeck_worker_sweep", map[string]any{}).(workspace.WorkerSweepResult)
	if !sweepDry.DryRun {
		t.Fatalf("expected MCP workdeck_worker_sweep to default to dry_run=true, got %+v", sweepDry)
	}
}

func mustCallMCP(t *testing.T, call func(string, map[string]any) (any, error), name string, args map[string]any) any {
	t.Helper()
	out, err := call(name, args)
	if err != nil {
		t.Fatalf("MCP %s failed: %v", name, err)
	}
	return out
}

func TestMCPProfilesAndSizeReduction(t *testing.T) {
	if _, err := ParseProfile("bogus"); err == nil {
		t.Fatal("expected invalid profile to return an error")
	}
	coreTools := mcpToolsForProfile(ProfileCore)
	adminTools := mcpToolsForProfile(ProfileAdmin)
	fullTools := mcpToolsForProfile(ProfileFull)

	coreJSON, _ := json.Marshal(coreTools)
	adminJSON, _ := json.Marshal(adminTools)
	fullJSON, _ := json.Marshal(fullTools)
	reduction := 100.0 * float64(len(fullJSON)-len(coreJSON)) / float64(len(fullJSON))
	t.Logf("tools/list bytes: core=%d (%d tools), admin=%d (%d tools), full=%d (%d tools), core reduction=%.1f%%",
		len(coreJSON), len(coreTools), len(adminJSON), len(adminTools), len(fullJSON), len(fullTools), reduction)

	if len(coreTools) != len(coreToolSet) {
		t.Fatalf("expected %d core tools, got %d", len(coreToolSet), len(coreTools))
	}
	if len(fullTools) != 56 {
		t.Fatalf("expected 56 full tools, got %d", len(fullTools))
	}
	if !(len(coreTools) < len(adminTools) && len(adminTools) < len(fullTools)) {
		t.Fatalf("expected strict profile sizing core < admin < full, got %d / %d / %d", len(coreTools), len(adminTools), len(fullTools))
	}
	if reduction < 80.0 || len(coreJSON) > 10000 {
		t.Fatalf("expected core schema reduction >=80%% and <=10KB, got %.1f%% (%d bytes)", reduction, len(coreJSON))
	}

	// Default server advertises core profile + initialize instructions.
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir}
	initResp := m.handle(mcpRequest{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "initialize"})
	resMap := initResp.Result.(map[string]any)
	info := resMap["serverInfo"].(map[string]any)
	if info["profile"] != ProfileCore {
		t.Fatalf("expected default profile=core, got %v", info["profile"])
	}
	listResp := m.handle(mcpRequest{JSONRPC: "2.0", ID: json.RawMessage("2"), Method: "tools/list"})
	listed := listResp.Result.(map[string]any)["tools"].([]mcpTool)
	if len(listed) != len(coreToolSet) {
		t.Fatalf("expected default tools/list=%d, got %d", len(coreToolSet), len(listed))
	}

	// Exercise the 3 newly added core lifecycle tools: todo_claim, todo_release, accept.
	call := func(name string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		return m.callTool(name, raw)
	}
	todo := mustCallMCP(t, call, "workdeck_add_todo", map[string]any{
		"title": "MCP claim/release smoke", "body": "verify lifecycle", "actor": "chatgpt",
	}).(workspace.Record)
	claimedTodo := mustCallMCP(t, call, "workdeck_todo_claim", map[string]any{
		"id": todo.ID, "actor": "agy", "note": "checking",
	}).(workspace.Record)
	if claimedTodo.Owner != "agy" {
		t.Fatalf("expected todo owner agy, got %q", claimedTodo.Owner)
	}
	releasedTodo := mustCallMCP(t, call, "workdeck_todo_release", map[string]any{
		"id": todo.ID, "actor": "agy",
	}).(workspace.Record)
	if releasedTodo.Owner != "" {
		t.Fatalf("expected todo released, got owner %q", releasedTodo.Owner)
	}

	task := mustCallMCP(t, call, "workdeck_add_task", map[string]any{
		"title": "MCP accept smoke", "body": "body", "product": "workdeck", "verify": true, "criteria": []string{"pass"},
	}).(workspace.Record)
	_, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "ready", ID: task.ID, Actor: "human"})
	if err != nil {
		t.Fatal(err)
	}
	mustCallMCP(t, call, "workdeck_claim", map[string]any{"id": task.ID, "actor": "codex"})
	mustCallMCP(t, call, "workdeck_check", map[string]any{"id": task.ID, "actor": "codex", "index": 1})
	rep := mustCallMCP(t, call, "workdeck_report", map[string]any{
		"id": task.ID, "actor": "codex", "note": "done", "evidence": "ok", "steps": "check",
	}).(workspace.Record)
	if rep.State != "verify" {
		t.Fatalf("expected verify state, got %s", rep.State)
	}
	accepted := mustCallMCP(t, call, "workdeck_accept", map[string]any{
		"id": task.ID, "actor": "human", "note": "verified",
	}).(workspace.Record)
	if accepted.State != "done" {
		t.Fatalf("expected accepted task state=done, got %s", accepted.State)
	}
}
