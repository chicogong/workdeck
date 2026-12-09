package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
)

func TestMCPStdioLifecycleAndTodoTools(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	m := &mcpServer{dir: dir, root: dir}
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
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil || len(listResp.Result.Tools) != 7 {
		t.Fatalf("unexpected tools/list response: %s", lines[1])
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
	m := &mcpServer{dir: dir, root: dir}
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
