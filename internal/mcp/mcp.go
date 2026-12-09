package mcp

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	workdeck "workdeck.local/workdeck"
	"workdeck.local/workdeck/internal/workspace"
)

const mcpProtocolVersion = "2025-03-26"

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type mcpServer struct {
	dir  string
	root string
}

func mcpTools() []mcpTool {
	prioritySchema := map[string]any{
		"type":        "string",
		"enum":        []string{"P0", "P1", "P2", "P3", "P4"},
		"description": "Priority level: P0 urgent, P1 high, P2 normal, P3 optimization, P4 backlog.",
	}
	return []mcpTool{
		{
			Name:        "workdeck_brief",
			Description: "Get a WorkDeck workspace overview including state counts and recent records.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_list_todos",
			Description: "List personal development TODOs in WorkDeck, optionally filtered by state, product, or priority.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state": map[string]any{
						"type":        "string",
						"enum":        []string{"todo", "completed"},
						"description": "Filter by TODO state. Omit to return both open and completed TODOs.",
					},
					"product":  map[string]any{"type": "string", "description": "Filter by product name."},
					"priority": prioritySchema,
				},
			},
		},
		{
			Name:        "workdeck_list_inbox",
			Description: "List captured ideas in WorkDeck inbox, optionally filtered by state, product, or priority.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state": map[string]any{
						"type":        "string",
						"enum":        []string{"inbox", "organized"},
						"description": "Filter by idea state.",
					},
					"product":  map[string]any{"type": "string", "description": "Filter by product name."},
					"priority": prioritySchema,
				},
			},
		},
		{
			Name:        "workdeck_search",
			Description: "Search across all WorkDeck records (todos, inbox ideas, tasks, products).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "Case-insensitive search query."},
					"product":  map[string]any{"type": "string", "description": "Optional product filter."},
					"priority": prioritySchema,
				},
			},
		},
		{
			Name:        "workdeck_add_todo",
			Description: "Create a new daily development TODO in WorkDeck with optional title, priority, product, linked workspace doc, and source actor.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"body"},
				"properties": map[string]any{
					"body":     map[string]any{"type": "string", "description": "Detailed TODO description and next action."},
					"title":    map[string]any{"type": "string", "description": "Short single-line title. Defaults to first line of body."},
					"priority": prioritySchema,
					"product":  map[string]any{"type": "string", "description": "Related product or repository name."},
					"doc":      map[string]any{"type": "string", "description": "Optional workspace-relative Markdown doc path for one-click jump."},
					"actor":    map[string]any{"type": "string", "description": "Source tool or agent identifier (e.g. chatgpt, cursor, agy, gemini, qingzhou)."},
				},
			},
		},
		{
			Name:        "workdeck_add_idea",
			Description: "Capture a quick idea into WorkDeck inbox with optional title, priority, product, and source actor.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"body"},
				"properties": map[string]any{
					"body":     map[string]any{"type": "string", "description": "Raw idea content."},
					"title":    map[string]any{"type": "string", "description": "Short single-line title."},
					"priority": prioritySchema,
					"product":  map[string]any{"type": "string", "description": "Related product or repository name."},
					"actor":    map[string]any{"type": "string", "description": "Source tool or agent identifier (e.g. chatgpt, cursor, agy, gemini, qingzhou)."},
				},
			},
		},
		{
			Name:        "workdeck_set_todo",
			Description: "Mark an existing WorkDeck TODO as completed or reopen it as todo.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "state"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Record ID (e.g. TODO-c64a3730406385ca)."},
					"state":    map[string]any{"type": "string", "enum": []string{"completed", "todo"}, "description": "Target state."},
					"actor":    map[string]any{"type": "string", "description": "Source tool or agent identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
	}
}

func (m *mcpServer) handle(req mcpRequest) *mcpResponse {
	// Notifications omit "id" and must not receive a JSON-RPC response.
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		ver := mcpProtocolVersion
		if params.ProtocolVersion != "" {
			ver = params.ProtocolVersion
		}
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": ver,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "workdeck",
					"version": strings.TrimSpace(workdeck.Version),
				},
			},
		}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": mcpTools()},
		}
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil || call.Name == "" {
			return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32602, Message: "invalid tools/call params"}}
		}
		out, err := m.callTool(call.Name, call.Arguments)
		if err != nil {
			return &mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]string{{"type": "text", "text": err.Error()}},
					"isError": true,
				},
			}
		}
		raw, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32603, Message: err.Error()}}
		}
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]string{{"type": "text", "text": string(raw)}},
				"isError": false,
			},
		}
	default:
		if isNotification {
			return nil
		}
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func (m *mcpServer) callTool(name string, rawArgs json.RawMessage) (any, error) {
	var args struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Product  string `json:"product"`
		Priority string `json:"priority"`
		Doc      string `json:"doc"`
		Actor    string `json:"actor"`
		State    string `json:"state"`
		Query    string `json:"query"`
		Revision int    `json:"revision"`
	}
	if len(rawArgs) > 0 && string(rawArgs) != "null" {
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, fmt.Errorf("参数格式无效: %w", err)
		}
	}
	in := workspace.Input{
		ID:       args.ID,
		Actor:    args.Actor,
		State:    args.State,
		Query:    args.Query,
		Revision: args.Revision,
		Proposal: workspace.Proposal{
			Title:    args.Title,
			Body:     args.Body,
			Product:  args.Product,
			Priority: args.Priority,
			Doc:      args.Doc,
		},
	}
	switch name {
	case "workdeck_brief":
		in.Action = "brief"
	case "workdeck_list_todos":
		in.Action = "todo.list"
	case "workdeck_list_inbox":
		in.Action = "inbox.list"
	case "workdeck_search":
		in.Action = "search"
	case "workdeck_add_todo":
		in.Action = "todo.add"
	case "workdeck_add_idea":
		in.Action = "inbox.add"
	case "workdeck_set_todo":
		in.Action = "todo.set"
	default:
		return nil, fmt.Errorf("未知工具 %s", name)
	}
	return workspace.Dispatch(m.dir, m.root, in)
}

// Serve runs the WorkDeck MCP server over stdio or Streamable HTTP.
func Serve(dir, root, httpAddr, token string) error {
	m := &mcpServer{dir: dir, root: root}
	if httpAddr != "" {
		return m.serveHTTP(httpAddr, token)
	}
	return m.serveStdio(os.Stdin, os.Stdout)
}

func (m *mcpServer) serveStdio(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req mcpRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcpResponse{JSONRPC: "2.0", Error: &mcpError{Code: -32700, Message: "parse error"}})
			continue
		}
		if resp := m.handle(req); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (m *mcpServer) httpHandler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
			return
		}
		if r.URL.Path != "/mcp" {
			http.NotFound(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && token == "" && !isLoopbackOrigin(origin) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if token != "" {
			want := "Bearer " + token
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="workdeck-mcp"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		var req mcpRequest
		if err := json.Unmarshal(body, &req); err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(mcpResponse{JSONRPC: "2.0", Error: &mcpError{Code: -32700, Message: "parse error"}})
			return
		}
		resp := m.handle(req)
		if resp == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})
}

func (m *mcpServer) serveHTTP(addr, token string) error {
	if !isLoopbackAddr(addr) && strings.TrimSpace(token) == "" {
		return errors.New("非本机回环地址监听 MCP HTTP 服务时必须通过 --token 或 WORKDECK_MCP_TOKEN 设置鉴权令牌")
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer l.Close()
	fmt.Fprintf(os.Stderr, "WorkDeck MCP HTTP listening on http://%s/mcp\n", l.Addr().String())
	srv := &http.Server{
		Handler:           m.httpHandler(token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	err = srv.Serve(l)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
