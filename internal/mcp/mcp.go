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

const (
	mcpProtocolVersion = "2025-03-26"

	// ProfileCore exposes only high-frequency everyday primitives (default) to keep context lean.
	ProfileCore = "core"
	// ProfileAdmin extends core with triage, scheduling, roster, worker, and notice controls.
	ProfileAdmin = "admin"
	// ProfileFull exposes every WorkDeck MCP tool for backward compatibility.
	ProfileFull = "full"
)

// ParseProfile validates and normalizes an MCP tool profile name.
func ParseProfile(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ProfileCore:
		return ProfileCore, nil
	case ProfileAdmin:
		return ProfileAdmin, nil
	case ProfileFull:
		return ProfileFull, nil
	default:
		return "", fmt.Errorf("无效的 MCP profile %q，可选值：core / admin / full", raw)
	}
}

var coreToolSet = map[string]bool{
	"workdeck_brief":        true,
	"workdeck_search":       true,
	"workdeck_list_todos":   true,
	"workdeck_list_tasks":   true,
	"workdeck_add_idea":     true,
	"workdeck_add_todo":     true,
	"workdeck_add_task":     true,
	"workdeck_set_todo":     true,
	"workdeck_todo_claim":   true,
	"workdeck_todo_release": true,
	"workdeck_claim":        true,
	"workdeck_check":        true,
	"workdeck_report":       true,
	"workdeck_accept":       true,
}

var coreAllowedProps = map[string]map[string]bool{
	"workdeck_search": {
		"query": true, "product": true, "priority": true, "state": true,
	},
	"workdeck_list_todos": {
		"state": true, "product": true, "priority": true,
	},
	"workdeck_list_tasks": {
		"state": true, "product": true, "priority": true,
	},
	"workdeck_add_idea": {
		"body": true, "title": true, "priority": true, "product": true, "kind": true, "actor": true,
	},
	"workdeck_add_todo": {
		"body": true, "title": true, "priority": true, "product": true, "actor": true,
	},
	"workdeck_add_task": {
		"title": true, "body": true, "criteria": true, "priority": true, "product": true, "verify": true, "review": true, "actor": true,
	},
	"workdeck_set_todo": {
		"id": true, "state": true, "note": true, "actor": true,
	},
	"workdeck_todo_claim": {
		"id": true, "actor": true, "note": true,
	},
	"workdeck_todo_release": {
		"id": true, "actor": true, "note": true,
	},
	"workdeck_claim": {
		"id": true, "actor": true,
	},
	"workdeck_check": {
		"id": true, "index": true, "actor": true,
	},
	"workdeck_report": {
		"id": true, "actor": true, "note": true, "evidence": true, "steps": true, "request_verify": true,
	},
	"workdeck_accept": {
		"id": true, "actor": true, "note": true,
	},
}

func slimCoreTool(t mcpTool) mcpTool {
	// Keep tool descriptions concise and strip verbose property prose in the core profile
	// so shell-less hosts pay minimal standing token overhead. admin/full remain verbatim.
	desc := t.Description
	if i := strings.IndexAny(desc, "(.。"); i > 18 {
		desc = strings.TrimSpace(desc[:i]) + "."
	}
	allowed := coreAllowedProps[t.Name]
	props := map[string]any{}
	if origProps, ok := t.InputSchema["properties"].(map[string]any); ok {
		for k, v := range origProps {
			if allowed != nil && !allowed[k] {
				continue
			}
			if pm, ok := v.(map[string]any); ok {
				cp := map[string]any{}
				for pk, pv := range pm {
					if pk == "description" {
						continue
					}
					cp[pk] = pv
				}
				props[k] = cp
			} else {
				props[k] = v
			}
		}
	}
	schema := map[string]any{"type": "object", "properties": props}
	if req, ok := t.InputSchema["required"]; ok {
		schema["required"] = req
	}
	return mcpTool{Name: t.Name, Description: desc, InputSchema: schema}
}

var adminExtraToolSet = map[string]bool{
	"workdeck_list_inbox":         true,
	"workdeck_update_todo":        true,
	"workdeck_adopt_suggestion":   true,
	"workdeck_decline_suggestion": true,
	"workdeck_next":               true,
	"workdeck_plan":               true,
	"workdeck_block":              true,
	"workdeck_cancel":             true,
	"workdeck_doctor":             true,
	"workdeck_roster_list":        true,
	"workdeck_roster_pause":       true,
	"workdeck_roster_resume":      true,
	"workdeck_roster_plan":        true,
	"workdeck_worker_status":      true,
	"workdeck_worker_sweep":       true,
	"workdeck_worker_pause_all":   true,
	"workdeck_worker_resume_all":  true,
	"workdeck_list_notices":       true,
	"workdeck_resolve_notice":     true,
	"workdeck_list_schedules":     true,
	"workdeck_run_schedule":       true,
}

func mcpToolsForProfile(profile string) []mcpTool {
	p, err := ParseProfile(profile)
	if err != nil {
		p = ProfileCore
	}
	all := mcpTools()
	if p == ProfileFull {
		return all
	}
	out := make([]mcpTool, 0, len(coreToolSet)+len(adminExtraToolSet))
	for _, t := range all {
		if coreToolSet[t.Name] {
			if p == ProfileCore {
				out = append(out, slimCoreTool(t))
			} else {
				out = append(out, t)
			}
		} else if p == ProfileAdmin && adminExtraToolSet[t.Name] {
			out = append(out, t)
		}
	}
	return out
}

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
	dir     string
	root    string
	profile string
}

func mcpTools() []mcpTool {
	prioritySchema := map[string]any{
		"type":        "string",
		"enum":        []string{"P0", "P1", "P2", "P3", "P4"},
		"description": "Priority level: P0 urgent, P1 high, P2 normal, P3 optimization, P4 backlog.",
	}
	memoryDomainSchema := map[string]any{
		"type":        "string",
		"enum":        []string{"global", "open-source", "personal", "work"},
		"description": "Memory isolation domain: global, open-source, personal, or work.",
	}
	memoryDomainFilterSchema := map[string]any{
		"type":        "string",
		"enum":        []string{"all", "global", "open-source", "personal", "work"},
		"description": "Optional domain filter (all, global, open-source, personal, work). Non-all filters return matching domain plus global links.",
	}
	memoryInjectModeSchema := map[string]any{
		"type":        "string",
		"enum":        []string{"always", "on_demand", "manual", "off"},
		"description": "Context injection mode: always, on_demand, manual, or off.",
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
						"enum":        []string{"todo", "completed", "canceled"},
						"description": "Filter by TODO state. Omit to return all TODOs.",
					},
					"product":  map[string]any{"type": "string", "description": "Filter by product name."},
					"priority": prioritySchema,
				},
			},
		},
		{
			Name:        "workdeck_list_inbox",
			Description: "List captured ideas and collaborator suggestions in WorkDeck inbox, optionally filtered by state, kind, suggestion_state, product, priority, or suggested assignment.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state": map[string]any{
						"type":        "string",
						"enum":        []string{"inbox", "organized"},
						"description": "Filter by idea state.",
					},
					"kind": map[string]any{
						"type":        "string",
						"enum":        []string{"idea", "suggestion", "feature", "bug", "chore", "decision"},
						"description": "Filter by inbox kind (use 'suggestion' for collaborator suggestions, 'idea' for personal ideas).",
					},
					"suggestion_state": map[string]any{
						"type":        "string",
						"enum":        []string{"pending", "adopted", "declined"},
						"description": "Filter collaborator suggestions by decision state.",
					},
					"product":           map[string]any{"type": "string", "description": "Filter by product name."},
					"priority":          prioritySchema,
					"suggested_harness": map[string]any{"type": "string", "description": "Filter by suggested harness."},
					"suggested_model":   map[string]any{"type": "string", "description": "Filter by suggested model."},
					"suggested_bot":     map[string]any{"type": "string", "description": "Filter by suggested bot."},
					"discovery_mode":    map[string]any{"type": "string", "enum": []string{"user", "reactive", "proactive"}, "description": "Filter by discovery mode."},
					"proactive":         map[string]any{"type": "boolean", "description": "Filter to proactively discovered items only."},
				},
			},
		},
		{
			Name:        "workdeck_list_tasks",
			Description: "List WorkDeck agent tasks, optionally filtered by state, product, priority, or suggested assignment fields.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state":             map[string]any{"type": "string", "enum": []string{"backlog", "ready", "doing", "review", "verify", "done", "blocked", "canceled"}, "description": "Filter by task state."},
					"product":           map[string]any{"type": "string", "description": "Filter by product name."},
					"priority":          prioritySchema,
					"suggested_harness": map[string]any{"type": "string", "description": "Filter by suggested harness."},
					"suggested_model":   map[string]any{"type": "string", "description": "Filter by suggested model."},
					"suggested_bot":     map[string]any{"type": "string", "description": "Filter by suggested bot."},
					"discovery_mode":    map[string]any{"type": "string", "enum": []string{"user", "reactive", "proactive"}, "description": "Filter by discovery mode."},
					"proactive":         map[string]any{"type": "boolean", "description": "Filter to proactively discovered items only."},
				},
			},
		},
		{
			Name:        "workdeck_search",
			Description: "Search across all WorkDeck records (todos, inbox ideas/suggestions, tasks, products).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query":             map[string]any{"type": "string", "description": "Case-insensitive search query."},
					"product":           map[string]any{"type": "string", "description": "Optional product filter."},
					"priority":          prioritySchema,
					"kind":              map[string]any{"type": "string", "description": "Optional kind filter."},
					"suggestion_state":  map[string]any{"type": "string", "enum": []string{"pending", "adopted", "declined"}, "description": "Optional suggestion state filter."},
					"suggested_harness": map[string]any{"type": "string", "description": "Optional suggested harness filter."},
					"suggested_model":   map[string]any{"type": "string", "description": "Optional suggested model filter."},
					"suggested_bot":     map[string]any{"type": "string", "description": "Optional suggested bot filter."},
					"discovery_mode":    map[string]any{"type": "string", "enum": []string{"user", "reactive", "proactive"}, "description": "Optional discovery mode filter."},
					"proactive":         map[string]any{"type": "boolean", "description": "Optional proactive-only filter."},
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
					"body":           map[string]any{"type": "string", "description": "Detailed TODO description and next action."},
					"title":          map[string]any{"type": "string", "description": "Short single-line title. Defaults to first line of body."},
					"priority":       prioritySchema,
					"product":        map[string]any{"type": "string", "description": "Related product or repository name."},
					"doc":            map[string]any{"type": "string", "description": "Optional workspace-relative Markdown doc path for one-click jump."},
					"reporter":       map[string]any{"type": "string", "description": "Optional reporter identifier."},
					"source_channel": map[string]any{"type": "string", "description": "Optional capture channel (e.g. voice, desktop, github-issue, mcp)."},
					"issue_url":      map[string]any{"type": "string", "description": "Optional remote GitHub Issue HTTPS URL."},
					"suggested_bot":  map[string]any{"type": "string", "description": "Optional suggested bot/agent (advisory only)."},
					"discovery_mode": map[string]any{"type": "string", "enum": []string{"user", "reactive", "proactive"}, "description": "How this item was discovered (user, reactive, or proactive)."},
					"proactive":      map[string]any{"type": "boolean", "description": "Shorthand for discovery_mode=proactive."},
					"actor":          map[string]any{"type": "string", "description": "Source tool or agent identifier (e.g. chatgpt, cursor, agy, gemini, qingzhou)."},
				},
			},
		},
		{
			Name:        "workdeck_add_idea",
			Description: "Capture a quick personal idea or collaborator suggestion (kind=suggestion) into WorkDeck inbox.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"body"},
				"properties": map[string]any{
					"body":              map[string]any{"type": "string", "description": "Raw idea or suggestion content."},
					"title":             map[string]any{"type": "string", "description": "Short single-line title."},
					"priority":          prioritySchema,
					"product":           map[string]any{"type": "string", "description": "Related product or repository name."},
					"kind":              map[string]any{"type": "string", "enum": []string{"suggestion", "feature", "bug", "chore", "decision"}, "description": "Use 'suggestion' for collaborator/agent proposals."},
					"reporter":          map[string]any{"type": "string", "description": "Proposer / reporter identifier."},
					"source_url":        map[string]any{"type": "string", "description": "Optional source link (HTTP/HTTPS)."},
					"source_channel":    map[string]any{"type": "string", "description": "Optional capture channel (e.g. voice, desktop, github-issue, mcp)."},
					"issue_url":         map[string]any{"type": "string", "description": "Optional remote GitHub Issue HTTPS URL."},
					"suggested_harness": map[string]any{"type": "string", "description": "Optional suggested harness (advisory only)."},
					"suggested_model":   map[string]any{"type": "string", "description": "Optional suggested model (advisory only)."},
					"suggested_bot":     map[string]any{"type": "string", "description": "Optional suggested bot/agent (advisory only)."},
					"suggest_reason":    map[string]any{"type": "string", "description": "Optional rationale for suggested assignment."},
					"discovery_mode":    map[string]any{"type": "string", "enum": []string{"user", "reactive", "proactive"}, "description": "How this item was discovered (user, reactive, or proactive)."},
					"proactive":         map[string]any{"type": "boolean", "description": "Shorthand for discovery_mode=proactive."},
					"actor":             map[string]any{"type": "string", "description": "Source tool or agent identifier (e.g. chatgpt, cursor, agy, gemini, qingzhou)."},
				},
			},
		},
		{
			Name:        "workdeck_adopt_suggestion",
			Description: "Adopt an inbox suggestion/idea into a TODO (default) or backlog TASK while preserving the original suggestion and recording converted_to.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":         map[string]any{"type": "string", "description": "Inbox record ID (IDEA-*)."},
					"target":     map[string]any{"type": "string", "enum": []string{"todo", "task"}, "description": "Conversion target: todo (default) or task (backlog)."},
					"criteria":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional acceptance criteria when target=task."},
					"priority":   prioritySchema,
					"product":    map[string]any{"type": "string", "description": "Optional product override when target=task."},
					"review":     map[string]any{"type": "boolean", "description": "Require plan review when target=task."},
					"verify":     map[string]any{"type": "boolean", "description": "Require independent verification (verify state) after report when target=task. Defaults to true when review=true or verifier is set, otherwise false."},
					"reviewer":   map[string]any{"type": "string", "description": "Optional independent reviewer identifier when target=task."},
					"verifier":   map[string]any{"type": "string", "description": "Optional independent verifier identifier when target=task."},
					"assignee":   map[string]any{"type": "string", "description": "Optional hard worker actor restriction when target=task."},
					"auto_ready": map[string]any{"type": "boolean", "description": "Move created task directly to ready when target=task."},
					"note":       map[string]any{"type": "string", "description": "Optional adoption note."},
					"actor":      map[string]any{"type": "string", "description": "Actor identifier."},
					"revision":   map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_decline_suggestion",
			Description: "Decline a collaborator suggestion (kind=suggestion) with a required reason while preserving its original text.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "note"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Suggestion record ID (IDEA-*)."},
					"note":     map[string]any{"type": "string", "description": "Required reason for declining."},
					"actor":    map[string]any{"type": "string", "description": "Actor identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_set_todo",
			Description: "Mark an existing WorkDeck TODO as completed, canceled, or reopen it as todo.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "state"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Record ID (e.g. TODO-c64a3730406385ca)."},
					"state":    map[string]any{"type": "string", "enum": []string{"completed", "todo", "canceled"}, "description": "Target state."},
					"note":     map[string]any{"type": "string", "description": "Optional note (e.g. reason for completion or cancellation)."},
					"actor":    map[string]any{"type": "string", "description": "Source tool or agent identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_todo_claim",
			Description: "Claim a TODO for an actor before working on it to prevent duplicate effort.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor"},
				"properties": map[string]any{
					"force_early": map[string]any{"type": "boolean", "description": "Explicit early claim with a required reason in note."},
					"host_tag":    map[string]any{"type": "string", "description": "Executing host tag."},
					"request_id":  map[string]any{"type": "string", "description": "Recheck a pending claim after merge."},
					"id":          map[string]any{"type": "string", "description": "TODO ID (TODO-*)."},
					"actor":       map[string]any{"type": "string", "description": "Agent or human identifier."},
					"note":        map[string]any{"type": "string", "description": "Optional scope note."},
					"revision":    map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_todo_release",
			Description: "Release a claimed TODO back to the open pool.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "TODO ID (TODO-*)."},
					"actor":    map[string]any{"type": "string", "description": "Source tool or agent identifier."},
					"note":     map[string]any{"type": "string", "description": "Optional handoff note."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_update_todo",
			Description: "Update an existing WorkDeck TODO title, body, priority, product, or doc in place instead of creating duplicates.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":        map[string]any{"type": "string", "description": "Record ID (TODO-*)."},
					"title":     map[string]any{"type": "string", "description": "Updated single-line title."},
					"body":      map[string]any{"type": "string", "description": "Updated TODO body."},
					"priority":  prioritySchema,
					"product":   map[string]any{"type": "string", "description": "Updated product name."},
					"doc":       map[string]any{"type": "string", "description": "Updated workspace-relative Markdown doc path."},
					"issue_url": map[string]any{"type": "string", "description": "Updated GitHub Issue HTTPS URL."},
					"note":      map[string]any{"type": "string", "description": "Optional changelog note for history."},
					"actor":     map[string]any{"type": "string", "description": "Source tool or agent identifier."},
					"revision":  map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_add_task",
			Description: "Create a new WorkDeck agent task in backlog state (never auto-ready) with at least one verifiable criterion and optional depends_on task IDs.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"title", "body", "criteria"},
				"properties": map[string]any{
					"title":             map[string]any{"type": "string", "description": "Single-line task title (1-200 chars)."},
					"body":              map[string]any{"type": "string", "description": "Task requirements, scope, and constraints."},
					"criteria":          map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string"}, "description": "At least one verifiable acceptance criterion."},
					"priority":          prioritySchema,
					"kind":              map[string]any{"type": "string", "enum": []string{"feature", "bug", "chore", "decision"}, "description": "Optional task kind (feature, bug, chore, decision)."},
					"product":           map[string]any{"type": "string", "description": "Related product or repository name."},
					"doc":               map[string]any{"type": "string", "description": "Optional workspace-relative Markdown doc path."},
					"review":            map[string]any{"type": "boolean", "description": "Require plan review before implementation."},
					"verify":            map[string]any{"type": "boolean", "description": "Require independent verification (verify state) after report. Defaults to true when review=true or verifier is set, otherwise false."},
					"assignee":          map[string]any{"type": "string", "description": "Optional hard worker actor restriction."},
					"suggested_harness": map[string]any{"type": "string", "description": "Optional suggested harness (advisory only, never blocks claiming)."},
					"suggested_model":   map[string]any{"type": "string", "description": "Optional suggested model (advisory only, never blocks claiming)."},
					"suggested_bot":     map[string]any{"type": "string", "description": "Optional suggested bot/agent (advisory only, never blocks claiming)."},
					"suggest_reason":    map[string]any{"type": "string", "description": "Optional rationale for suggested assignment."},
					"reviewer":          map[string]any{"type": "string", "description": "Optional independent reviewer identifier."},
					"verifier":          map[string]any{"type": "string", "description": "Optional final experience verifier identifier."},
					"reporter":          map[string]any{"type": "string", "description": "Optional reporter identifier."},
					"source_channel":    map[string]any{"type": "string", "description": "Optional capture channel (e.g. voice, desktop, github-issue, mcp)."},
					"issue_url":         map[string]any{"type": "string", "description": "Optional remote GitHub Issue HTTPS URL."},
					"need_decision":     map[string]any{"type": "boolean", "description": "Mark this task as requiring human decision or resource coordination."},
					"depends_on":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional prerequisite TASK-* IDs that must reach done before this task can be claimed."},
					"actor":             map[string]any{"type": "string", "description": "Creator actor identifier (defaults to human)."},
				},
			},
		},
		{
			Name:        "workdeck_next",
			Description: "List claimable ready tasks for an agent actor, automatically excluding tasks whose depends_on prerequisites are not yet done.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"actor"},
				"properties": map[string]any{
					"actor":   map[string]any{"type": "string", "description": "Worker agent identifier."},
					"idle":    map[string]any{"type": "boolean", "description": "Include P4 backlog-priority ready tasks when idle."},
					"product": map[string]any{"type": "string", "description": "Optional product filter."},
				},
			},
		},
		{
			Name:        "workdeck_claim",
			Description: "Claim a ready task. Never execute pending_claim or confirmed=false. In Git workspaces wait for confirmed=true before execution (enforcing depends_on completion and assignee/exclude rules, returning upstream delivery summaries for depends_on prerequisites).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor"},
				"properties": map[string]any{
					"force_early": map[string]any{"type": "boolean", "description": "Explicit early claim with a required reason in note."},
					"note":        map[string]any{"type": "string", "description": "Reason for this claim."},
					"host_tag":    map[string]any{"type": "string", "description": "Executing host tag."},
					"request_id":  map[string]any{"type": "string", "description": "Recheck a pending claim after merge."},
					"id":          map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":       map[string]any{"type": "string", "description": "Worker agent identifier."},
					"session_ref": map[string]any{"type": "string", "description": "Optional session reference (conversation URL or host:session_id) for one-click resume."},
					"revision":    map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_plan",
			Description: "Submit an implementation plan for a claimed task requiring plan review, moving it to review state.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor", "note"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":    map[string]any{"type": "string", "description": "Current owner agent identifier."},
					"note":     map[string]any{"type": "string", "description": "Detailed implementation plan."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_check",
			Description: "Mark a 1-based acceptance criterion item as verified on a claimed task before calling workdeck_report.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "index", "actor"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"index":    map[string]any{"type": "integer", "minimum": 1, "description": "1-based criterion index to mark checked."},
					"actor":    map[string]any{"type": "string", "description": "Current owner agent identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_report",
			Description: "Deliver a claimed task with result summary, verification evidence, and experience steps. Enters verify when task verify=true or request_verify=true; otherwise auto-completes to done.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor", "note", "evidence", "steps"},
				"properties": map[string]any{
					"id":             map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":          map[string]any{"type": "string", "description": "Current owner agent identifier."},
					"note":           map[string]any{"type": "string", "description": "Delivery result summary."},
					"evidence":       map[string]any{"type": "string", "description": "Concrete test/command verification evidence."},
					"steps":          map[string]any{"type": "string", "description": "Step-by-step experience/verification instructions (include PR/preview URLs or workspace paths)."},
					"issues":         map[string]any{"type": "string", "description": "Optional known limitations or follow-up issues."},
					"request_verify": map[string]any{"type": "boolean", "description": "Optional override to escalate this delivery into verify state for independent review."},
					"session_ref":    map[string]any{"type": "string", "description": "Optional session reference (conversation URL or host:session_id) for one-click resume."},
					"revision":       map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_accept",
			Description: "Independently accept a delivered task in verify state (actor must differ from reportBy).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":    map[string]any{"type": "string", "description": "Independent reviewer/verifier identifier."},
					"note":     map[string]any{"type": "string", "description": "Optional acceptance note."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_cancel",
			Description: "Cancel an unfinished WorkDeck task (backlog/ready/doing/blocked/review/verify) into canceled terminal state with a mandatory reason.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor", "note"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":    map[string]any{"type": "string", "description": "Actor identifier."},
					"note":     map[string]any{"type": "string", "description": "Mandatory reason for canceling the task."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_block",
			Description: "Mark a claimed task as blocked with a clear blocker reason and optional need_decision flag for immediate human attention.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "actor", "note"},
				"properties": map[string]any{
					"id":            map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"actor":         map[string]any{"type": "string", "description": "Current owner agent identifier."},
					"note":          map[string]any{"type": "string", "description": "Concrete reason the task is blocked."},
					"need_decision": map[string]any{"type": "boolean", "description": "Set true when human decision or external resource coordination is needed immediately."},
					"revision":      map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_list_schedules",
			Description: "List recurring schedule templates (SCHED-*) in WorkDeck so any AI can inspect fixed, after_completion, or flexible schedules and see what is due across devices.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state":         map[string]any{"type": "string", "enum": []string{"active", "paused", "archived"}, "description": "Filter by schedule state."},
					"schedule_mode": map[string]any{"type": "string", "enum": []string{"fixed", "after_completion", "flexible"}, "description": "Filter by recurrence mode."},
					"product":       map[string]any{"type": "string", "description": "Filter by product name."},
					"host_tag":      map[string]any{"type": "string", "description": "Filter by host tag."},
					"due":           map[string]any{"type": "boolean", "description": "Only return active schedules currently due/overdue."},
				},
			},
		},
		{
			Name:        "workdeck_add_schedule",
			Description: "Create a portable Git-synced recurring schedule (fixed calendar cron/shorthand, after_completion rolling interval, or flexible period bucket) that materializes TODO or TASK instances.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"title", "body", "schedule_spec"},
				"properties": map[string]any{
					"title":         map[string]any{"type": "string", "description": "Recurring schedule title."},
					"body":          map[string]any{"type": "string", "description": "Template body copied into each materialized instance."},
					"schedule_mode": map[string]any{"type": "string", "enum": []string{"fixed", "after_completion", "flexible"}, "description": "Recurrence mode (defaults to fixed)."},
					"schedule_spec": map[string]any{"type": "string", "description": "Cron or shorthand (daily@09:00, weekly@mon 09:00, 0 9 * * 1) for fixed; 12h/7d/2w/1m for after_completion; daily/weekly/monthly/quarterly for flexible."},
					"timezone":      map[string]any{"type": "string", "description": "IANA timezone (e.g. Asia/Shanghai) or Local."},
					"miss_policy":   map[string]any{"type": "string", "enum": []string{"catch_up_once", "skip"}, "description": "Policy for missed fixed slots (defaults to catch_up_once)."},
					"target":        map[string]any{"type": "string", "enum": []string{"todo", "task"}, "description": "Materialize as todo (default) or task."},
					"auto_ready":    map[string]any{"type": "boolean", "description": "When target=task, place materialized tasks directly in ready instead of backlog."},
					"host_tag":      map[string]any{"type": "string", "description": "Target host tag (default any)."},
					"product":       map[string]any{"type": "string", "description": "Related product name."},
					"priority":      prioritySchema,
					"criteria":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Acceptance criteria template when target=task."},
					"suggested_bot": map[string]any{"type": "string", "description": "Advisory suggested agent/bot."},
					"actor":         map[string]any{"type": "string", "description": "Creator actor identifier."},
				},
			},
		},
		{
			Name:        "workdeck_set_schedule",
			Description: "Pause, resume (active), or archive an existing recurring schedule (SCHED-*).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "state"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Schedule ID (SCHED-*)."},
					"state":    map[string]any{"type": "string", "enum": []string{"active", "paused", "archived"}, "description": "Target schedule state."},
					"note":     map[string]any{"type": "string", "description": "Optional changelog note."},
					"actor":    map[string]any{"type": "string", "description": "Actor identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_tick_schedules",
			Description: "Evaluate all active recurring schedules and materialize due TODO/TASK instances idempotently (or preview with dry_run=true).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host_tag":  map[string]any{"type": "string", "description": "Required explicit host for shared schedules."},
					"with_sync": map[string]any{"type": "boolean", "description": "Confirm generated records on the shared branch."},
					"dry_run":   map[string]any{"type": "boolean", "description": "Preview due schedules without writing records."},
					"now":       map[string]any{"type": "string", "description": "Optional RFC3339 reference timestamp."},
					"actor":     map[string]any{"type": "string", "description": "Actor identifier."},
				},
			},
		},
		{
			Name:        "workdeck_run_schedule",
			Description: "Immediately materialize a single idle recurring schedule (SCHED-*) on demand, guarding against duplicate active instances.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"host_tag": map[string]any{"type": "string", "description": "Executing host tag."},
					"id":       map[string]any{"type": "string", "description": "Schedule ID (SCHED-*)."},
					"actor":    map[string]any{"type": "string", "description": "Actor identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_report_notice",
			Description: "Report an external probe/healthcheck or signal to WorkDeck Notice layer. Healthy 'ok' reports update local .runtime/probes.json with zero Git noise and auto-resolve active notices; 'fail' reports deduplicate by key and respect failure_threshold before opening a NOTICE-* record and firing edge-triggered notifiers.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"key"},
				"properties": map[string]any{
					"key":               map[string]any{"type": "string", "description": "Stable deduplication key (e.g. site:example, ci:workdeck)."},
					"status":            map[string]any{"type": "string", "enum": []string{"ok", "fail"}, "description": "Probe status (defaults to fail)."},
					"severity":          map[string]any{"type": "string", "enum": []string{"info", "warn", "critical"}, "description": "Signal severity (defaults to warn)."},
					"title":             map[string]any{"type": "string", "description": "Short single-line notice title."},
					"body":              map[string]any{"type": "string", "description": "Detailed diagnostic context."},
					"source_kind":       map[string]any{"type": "string", "description": "Signal origin (e.g. probe, ci, agent, manual)."},
					"product":           map[string]any{"type": "string", "description": "Related product or repository name."},
					"source_url":        map[string]any{"type": "string", "description": "Optional related HTTP(S) URL."},
					"failure_threshold": map[string]any{"type": "integer", "minimum": 1, "description": "Consecutive failures required before opening a notice (default 1)."},
					"note":              map[string]any{"type": "string", "description": "Optional note (e.g. recovery message)."},
					"actor":             map[string]any{"type": "string", "description": "Reporter actor identifier."},
				},
			},
		},
		{
			Name:        "workdeck_list_notices",
			Description: "List WorkDeck notices (NOTICE-*), optionally filtered by state, severity, key, source_kind, or product.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state":       map[string]any{"type": "string", "enum": []string{"open", "snoozed", "resolved", "promoted"}, "description": "Filter by notice state."},
					"severity":    map[string]any{"type": "string", "enum": []string{"info", "warn", "critical"}, "description": "Filter by severity."},
					"key":         map[string]any{"type": "string", "description": "Filter by notice key."},
					"source_kind": map[string]any{"type": "string", "description": "Filter by source kind."},
					"product":     map[string]any{"type": "string", "description": "Filter by product name."},
				},
			},
		},
		{
			Name:        "workdeck_snooze_notice",
			Description: "Temporarily snooze an open notice for a duration (e.g. 2h, 24h, 7d).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":         map[string]any{"type": "string", "description": "Notice ID (NOTICE-*)."},
					"snooze_for": map[string]any{"type": "string", "description": "Snooze duration such as 2h, 24h, 7d (default 24h)."},
					"note":       map[string]any{"type": "string", "description": "Optional snooze reason."},
					"actor":      map[string]any{"type": "string", "description": "Actor identifier."},
					"revision":   map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_resolve_notice",
			Description: "Resolve or dismiss an active notice (NOTICE-*).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Notice ID (NOTICE-*)."},
					"note":     map[string]any{"type": "string", "description": "Optional resolution note."},
					"actor":    map[string]any{"type": "string", "description": "Actor identifier."},
					"revision": map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_promote_notice",
			Description: "Promote an active notice (NOTICE-*) into an actionable TODO (default) or TASK while marking the notice as promoted.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":         map[string]any{"type": "string", "description": "Notice ID (NOTICE-*)."},
					"target":     map[string]any{"type": "string", "enum": []string{"todo", "task"}, "description": "Target record type (defaults to todo)."},
					"criteria":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional acceptance criteria when target=task."},
					"priority":   prioritySchema,
					"product":    map[string]any{"type": "string", "description": "Optional product override."},
					"review":     map[string]any{"type": "boolean", "description": "Require plan review when target=task."},
					"verify":     map[string]any{"type": "boolean", "description": "Require independent verification (verify state) after report when target=task. Defaults to true when review=true or verifier is set, otherwise false."},
					"reviewer":   map[string]any{"type": "string", "description": "Optional independent reviewer identifier when target=task."},
					"verifier":   map[string]any{"type": "string", "description": "Optional independent verifier identifier when target=task."},
					"assignee":   map[string]any{"type": "string", "description": "Optional hard worker actor restriction when target=task."},
					"auto_ready": map[string]any{"type": "boolean", "description": "Move created task directly to ready when target=task."},
					"note":       map[string]any{"type": "string", "description": "Optional note appended to promoted record."},
					"actor":      map[string]any{"type": "string", "description": "Actor identifier."},
					"revision":   map[string]any{"type": "integer", "description": "Optional optimistic concurrency revision."},
				},
			},
		},
		{
			Name:        "workdeck_notifier_status",
			Description: "Inspect local notifier configuration status (Bark, Webhook, macOS) with masked endpoints and quiet hours.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_list_memories",
			Description: "List pointer-first memory links from .workdeck/memories/links.yaml with resolved path status and staging inbox count, optionally filtered by domain, tag, keyword query, or broken local_file status.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": memoryDomainFilterSchema,
					"tag":    map[string]any{"type": "string", "description": "Optional tag filter (case-insensitive exact match)."},
					"q":      map[string]any{"type": "string", "description": "Optional case-insensitive search query matching id, title, summary, path, url, or tags."},
					"broken": map[string]any{"type": "boolean", "description": "If true, return only local_file links whose target file does not exist."},
				},
			},
		},
		{
			Name:        "workdeck_show_memory",
			Description: "Read the original content of a single registered memory link by ID (strictly read-only; supports $WORKSPACE_ROOT/ and ~/ paths, truncated at 64KB; web_url returns summary and URL without auto-fetching).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Memory link ID from links.yaml."},
				},
			},
		},
		{
			Name:        "workdeck_add_memory",
			Description: "Register a new pointer-first memory link in .workdeck/memories/links.yaml (local_file, web_url, or inline) while keeping original files strictly read-only.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"title"},
				"properties": map[string]any{
					"title":       map[string]any{"type": "string", "description": "Single-line memory link title."},
					"id":          map[string]any{"type": "string", "description": "Optional explicit link ID (auto-slugged and deduplicated if omitted)."},
					"domain":      memoryDomainSchema,
					"inject_mode": memoryInjectModeSchema,
					"source_type": map[string]any{"type": "string", "enum": []string{"local_file", "web_url", "inline"}, "description": "Optional source type (auto-inferred from path, source_url, or body when omitted)."},
					"path":        map[string]any{"type": "string", "description": "Local file path for local_file links (supports $WORKSPACE_ROOT/... and ~/...)."},
					"source_url":  map[string]any{"type": "string", "description": "HTTP(S) URL for web_url links (never auto-fetched)."},
					"body":        map[string]any{"type": "string", "description": "Summary description or inline memory content."},
					"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional tags for progressive filtering."},
				},
			},
		},
		{
			Name:        "workdeck_remove_memory",
			Description: "Remove a memory link pointer from .workdeck/memories/links.yaml by ID without touching the original file.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Memory link ID to remove."},
				},
			},
		},
		{
			Name:        "workdeck_set_memory",
			Description: "Update the inject_mode of an existing memory link (always, on_demand, manual, or off).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "inject_mode"},
				"properties": map[string]any{
					"id":          map[string]any{"type": "string", "description": "Memory link ID."},
					"inject_mode": memoryInjectModeSchema,
				},
			},
		},
		{
			Name:        "workdeck_propose_memory",
			Description: "Stage a candidate memory or lesson into .workdeck/memories/_inbox.md for human review without modifying any original files.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"note"},
				"properties": map[string]any{
					"note":   map[string]any{"type": "string", "description": "Actionable lesson or candidate memory content."},
					"title":  map[string]any{"type": "string", "description": "Optional short title (defaults to first 48 chars of note)."},
					"domain": memoryDomainSchema,
					"source": map[string]any{"type": "string", "description": "Optional source reference such as task ID or session (defaults to session)."},
					"actor":  map[string]any{"type": "string", "description": "Source tool or agent identifier (e.g. cursor, claude-code, codex, gemini)."},
				},
			},
		},
		{
			Name:        "workdeck_assemble_memories",
			Description: "Assemble active memory context filtered by domain (all inject_mode=always links in that domain + global) or by explicit link IDs, enforcing strict domain isolation.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": memoryDomainFilterSchema,
					"ids":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional explicit link IDs to assemble (overrides inject_mode filter when provided)."},
				},
			},
		},
		{
			Name:        "workdeck_memory_inbox",
			Description: "Inspect the memory staging inbox (.workdeck/memories/_inbox.md) and return structured items (with deterministic 8-hex IDs), entry count, path, and raw Markdown body.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_promote_memory",
			Description: "Promote a staged entry from .workdeck/memories/_inbox.md into .workdeck/memories/links.yaml (inline by default, or local_file/web_url when path/source_url is given) and remove it from _inbox.md.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"inbox_id"},
				"properties": map[string]any{
					"inbox_id":    map[string]any{"type": "string", "description": "Inbox item ID returned by workdeck_memory_inbox."},
					"id":          map[string]any{"type": "string", "description": "Optional custom link ID in links.yaml (auto-slugged if omitted)."},
					"title":       map[string]any{"type": "string", "description": "Optional title override (defaults to inbox entry title)."},
					"domain":      memoryDomainSchema,
					"inject_mode": memoryInjectModeSchema,
					"source_type": map[string]any{"type": "string", "enum": []string{"local_file", "web_url", "inline"}, "description": "Optional source type (auto-inferred from path/source_url, defaulting to inline)."},
					"path":        map[string]any{"type": "string", "description": "Optional local file path (switches source_type to local_file)."},
					"source_url":  map[string]any{"type": "string", "description": "Optional HTTP(S) URL (switches source_type to web_url)."},
					"body":        map[string]any{"type": "string", "description": "Optional summary or inline body override (defaults to inbox entry body)."},
					"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional tags for the promoted memory link."},
				},
			},
		},
		{
			Name:        "workdeck_drop_memory_inbox",
			Description: "Drop a single reviewed or rejected entry from .workdeck/memories/_inbox.md by inbox item ID without touching links.yaml or original files.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Inbox item ID returned by workdeck_memory_inbox."},
				},
			},
		},
		{
			Name:        "workdeck_clear_memory_inbox",
			Description: "Clear all staged entries from .workdeck/memories/_inbox.md without touching links.yaml or original files.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_memory_doctor",
			Description: "Audit .workdeck/memories/links.yaml (strictly read-only) for missing files, empty paths/URLs, invalid domains or inject_modes, and duplicate IDs, returning structured diagnostics and summary counts.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_roster_list",
			Description: "List all registered agents in the workspace roster (harness, session_mode, model, roles, products, status, daily cap, live task load).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":  map[string]any{"type": "string", "enum": []string{"active", "paused"}, "description": "Optional status filter."},
					"harness": map[string]any{"type": "string", "description": "Optional harness filter (agy/codex/claude/opencode/gemini/cursor/custom)."},
				},
			},
		},
		{
			Name:        "workdeck_roster_set",
			Description: "Register or update any agent profile in the WorkDeck roster (supports arbitrary N agents with official CLI harnesses, session_mode, model, roles, products, priorities, read_only boundary, and daily cap).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":         map[string]any{"type": "string", "description": "Unique agent/actor name (e.g. agy-lite, codex-eng, claude-arch)."},
					"harness":      map[string]any{"type": "string", "enum": []string{"agy", "codex", "claude", "opencode", "gemini", "cursor", "grok-build", "custom"}},
					"session_mode": map[string]any{"type": "string", "enum": []string{"interactive", "headless", "acp"}, "description": "interactive (native TUI, default), headless (short read-only -p/exec), or acp."},
					"model":        map[string]any{"type": "string", "description": "Optional model slug (e.g. gemini-4-hydrogen-low)."},
					"effort":       map[string]any{"type": "string", "enum": []string{"none", "low", "medium", "high", "xhigh", "max"}},
					"roles":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Capability tags (e.g. audit, memory, docs, refactor, swift, frontend, backend, test, review, content)."},
					"products":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional focused product names (empty = generalist)."},
					"priorities":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional allowed priorities (e.g. P2, P3, P4)."},
					"read_only":    map[string]any{"type": "boolean", "description": "When true, restricts this agent to read-only inspection/audit tasks."},
					"status":       map[string]any{"type": "string", "enum": []string{"active", "paused"}},
					"max_daily":    map[string]any{"type": "integer", "description": "Hard daily execution cap (0 = unlimited)."},
					"timeout_sec":  map[string]any{"type": "integer", "description": "Hard per-run timeout in seconds (>=30)."},
					"command":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Custom argv template when harness=custom."},
					"body":         map[string]any{"type": "string", "description": "Optional description of this agent's persona."},
					"actor":        map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "workdeck_roster_plan",
			Description: "Preview (dry-run by default) or apply generic N-agent task routing across unassigned open tasks using roles, products, read_only safety boundaries, and load balancing.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"agents":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of N agent names to assign across (defaults to all configured roster agents)."},
					"state":      map[string]any{"type": "string", "enum": []string{"backlog", "ready", "all"}},
					"product":    map[string]any{"type": "string"},
					"reassign":   map[string]any{"type": "boolean", "description": "Include already-assigned backlog/ready tasks."},
					"apply":      map[string]any{"type": "boolean", "description": "Set true to commit assignments; false (default) previews only."},
					"open_ready": map[string]any{"type": "boolean", "description": "With apply=true, also promote assigned backlog tasks to ready."},
					"actor":      map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "workdeck_roster_pause",
			Description: "Pause a specific registered agent in the WorkDeck roster (optionally for a timed cooldown like '5h' or until '03:00' so it auto-resumes when quota resets).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":  map[string]any{"type": "string", "description": "Registered agent name to pause."},
					"for":   map[string]any{"type": "string", "description": "Optional auto-resume cooldown duration (e.g. '5h', '30m', '1d')."},
					"until": map[string]any{"type": "string", "description": "Optional auto-resume clock/timestamp (e.g. '03:00', '2026-12-19 03:00', or RFC3339)."},
					"note":  map[string]any{"type": "string"},
					"actor": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "workdeck_ready_task",
			Description: "Open a backlog/blocked task into the ready queue (or reschedule an existing ready task), optionally setting assignee and a deferred start time (after='5h' or at='03:00') so workers claim it only after the specified time.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id"},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "Task ID (TASK-*)."},
					"assignee": map[string]any{"type": "string", "description": "Optional target agent name."},
					"after":    map[string]any{"type": "string", "description": "Optional delay before claiming (e.g. '5h', '30m', '1d', or '0' to clear)."},
					"at":       map[string]any{"type": "string", "description": "Optional exact start time ('03:00', '2026-12-19 03:00', RFC3339, or 'clear')."},
					"note":     map[string]any{"type": "string"},
					"actor":    map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "workdeck_roster_resume",
			Description: "Resume a paused registered agent in the WorkDeck roster.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":  map[string]any{"type": "string", "description": "Registered agent name to resume."},
					"note":  map[string]any{"type": "string"},
					"actor": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "workdeck_worker_status",
			Description: "Inspect all roster agents' effective switches (global/roster/local pause), daily quota usage (runs_today/max_daily), LaunchAgent daemon state, and eligible ready queues in one read-only call.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "Optional agent name filter."},
					"idle": map[string]any{"type": "boolean", "description": "Include P4 idle tasks in queue preview."},
				},
			},
		},
		{
			Name:        "workdeck_worker_pause_all",
			Description: "Activate the global 1ms emergency stop for ALL WorkDeck workers (0 tokens on all future ticks).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_worker_resume_all",
			Description: "Clear the global emergency stop for WorkDeck workers (individual paused agents remain paused).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "workdeck_worker_sweep",
			Description: "Preview (dry_run=true by default) or run one quota-guarded sweep across active headless roster agents only (never touches paused or interactive/acp agents).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dry_run": map[string]any{"type": "boolean", "description": "Preview only without claiming or spending tokens (default: true)."},
					"idle":    map[string]any{"type": "boolean"},
				},
			},
		},
		{
			Name:        "workdeck_doctor",
			Description: "Run a read-only multi-pillar health check across workspace Git status, locally installed AI CLIs (codex/grok-build/agy/opencode/claude/gemini), agent roster, LaunchAgent daemons, memory links, bundled skills, and notification config.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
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
		activeProfile, err := ParseProfile(m.profile)
		if err != nil {
			activeProfile = ProfileCore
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
					"profile": activeProfile,
				},
				"instructions": "Prefer the workdeck CLI + Skills when shell access is available. Default MCP profile=core exposes high-frequency primitives only; pass --profile admin or --profile full for extended management tools.",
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
			Result:  map[string]any{"tools": mcpToolsForProfile(m.profile)},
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
		ID               string   `json:"id"`
		Title            string   `json:"title"`
		Body             string   `json:"body"`
		Product          string   `json:"product"`
		Priority         string   `json:"priority"`
		Kind             string   `json:"kind"`
		SuggestionState  string   `json:"suggestion_state"`
		SourceURL        string   `json:"source_url"`
		Target           string   `json:"target"`
		Doc              string   `json:"doc"`
		Reporter         string   `json:"reporter"`
		SourceChannel    string   `json:"source_channel"`
		Reviewer         string   `json:"reviewer"`
		Verifier         string   `json:"verifier"`
		IssueURL         string   `json:"issue_url"`
		NeedDecision     bool     `json:"need_decision"`
		Criteria         []string `json:"criteria"`
		Review           bool     `json:"review"`
		Verify           *bool    `json:"verify"`
		RequestVerify    bool     `json:"request_verify"`
		Assignee         string   `json:"assignee"`
		SuggestedHarness string   `json:"suggested_harness"`
		SuggestedModel   string   `json:"suggested_model"`
		SuggestedBot     string   `json:"suggested_bot"`
		SuggestedAgent   string   `json:"suggested_agent"`
		SuggestReason    string   `json:"suggest_reason"`
		DiscoveryMode    string   `json:"discovery_mode"`
		Proactive        bool     `json:"proactive"`
		DependsOn        []string `json:"depends_on"`
		Actor            string   `json:"actor"`
		State            string   `json:"state"`
		Query            string   `json:"query"`
		Note             string   `json:"note"`
		Evidence         string   `json:"evidence"`
		Steps            string   `json:"steps"`
		Issues           string   `json:"issues"`
		Idle             bool     `json:"idle"`
		Index            int      `json:"index"`
		Revision         int      `json:"revision"`
		ScheduleMode     string   `json:"schedule_mode"`
		ScheduleSpec     string   `json:"schedule_spec"`
		Timezone         string   `json:"timezone"`
		MissPolicy       string   `json:"miss_policy"`
		DispatchMode     string   `json:"dispatch_mode"`
		HostTag          string   `json:"host_tag"`
		WithSync         bool     `json:"with_sync"`
		ForceEarly       bool     `json:"force_early"`
		RequestID        string   `json:"request_id"`
		AutoReady        bool     `json:"auto_ready"`
		Due              bool     `json:"due"`
		DryRun           bool     `json:"dry_run"`
		Now              string   `json:"now"`
		Key              string   `json:"key"`
		NoticeKey        string   `json:"notice_key"`
		Status           string   `json:"status"`
		Severity         string   `json:"severity"`
		SourceKind       string   `json:"source_kind"`
		FailureThreshold int      `json:"failure_threshold"`
		SnoozeFor        string   `json:"snooze_for"`
		Channel          string   `json:"channel"`
		Path             string   `json:"path"`
		SessionRef       string   `json:"session_ref"`
		Domain           string   `json:"domain"`
		InjectMode       string   `json:"inject_mode"`
		Mode             string   `json:"mode"`
		SourceType       string   `json:"source_type"`
		URL              string   `json:"url"`
		Summary          string   `json:"summary"`
		Source           string   `json:"source"`
		IDs              []string `json:"ids"`
		InboxID          string   `json:"inbox_id"`
		LinkID           string   `json:"link_id"`
		Tag              string   `json:"tag"`
		Tags             []string `json:"tags"`
		Q                string   `json:"q"`
		Broken           bool     `json:"broken"`
		Name             string   `json:"name"`
		Harness          string   `json:"harness"`
		SessionMode      string   `json:"session_mode"`
		Model            string   `json:"model"`
		Effort           string   `json:"effort"`
		Roles            []string `json:"roles"`
		Products         []string `json:"products"`
		Priorities       []string `json:"priorities"`
		ReadOnly         *bool    `json:"read_only"`
		MaxDaily         *int     `json:"max_daily"`
		TimeoutSec       *int     `json:"timeout_sec"`
		Command          []string `json:"command"`
		Agents           []string `json:"agents"`
		Apply            bool     `json:"apply"`
		Reassign         bool     `json:"reassign"`
		OpenReady        bool     `json:"open_ready"`
		For              string   `json:"for"`
		After            string   `json:"after"`
		At               string   `json:"at"`
		Until            string   `json:"until"`
		DryRunPtr        *bool    `json:"-"`
	}
	if len(rawArgs) > 0 && string(rawArgs) != "null" {
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return nil, fmt.Errorf("参数格式无效: %w", err)
		}
	}
	in := workspace.Input{
		ID:              args.ID,
		Actor:           args.Actor,
		State:           args.State,
		Query:           args.Query,
		Note:            args.Note,
		Evidence:        args.Evidence,
		Steps:           args.Steps,
		Issues:          args.Issues,
		Idle:            args.Idle,
		Index:           args.Index,
		Revision:        args.Revision,
		SessionRef:      args.SessionRef,
		SourceURL:       args.SourceURL,
		SuggestionState: args.SuggestionState,
		Target:          args.Target,
		ScheduleMode:    args.ScheduleMode,
		ScheduleSpec:    args.ScheduleSpec,
		Timezone:        args.Timezone,
		MissPolicy:      args.MissPolicy,
		DispatchMode:    args.DispatchMode,
		HostTag:         args.HostTag, WithSync: args.WithSync, ForceEarly: args.ForceEarly, RequestID: args.RequestID,
		AutoReady:        args.AutoReady,
		DueOnly:          args.Due,
		DryRun:           args.DryRun,
		Now:              args.Now,
		NoticeKey:        firstNonEmpty(args.Key, args.NoticeKey),
		Status:           args.Status,
		Severity:         args.Severity,
		SourceKind:       args.SourceKind,
		FailureThreshold: args.FailureThreshold,
		SnoozeFor:        args.SnoozeFor,
		Channel:          args.Channel,
		Proposal: workspace.Proposal{
			Title:            args.Title,
			Body:             args.Body,
			Product:          args.Product,
			Priority:         args.Priority,
			Kind:             args.Kind,
			Doc:              args.Doc,
			Reporter:         args.Reporter,
			SourceChannel:    args.SourceChannel,
			Reviewer:         args.Reviewer,
			Verifier:         args.Verifier,
			IssueURL:         args.IssueURL,
			NeedDecision:     args.NeedDecision,
			Criteria:         args.Criteria,
			Review:           args.Review,
			Assignee:         args.Assignee,
			SuggestedHarness: args.SuggestedHarness,
			SuggestedModel:   args.SuggestedModel,
			SuggestedBot:     firstNonEmpty(args.SuggestedBot, args.SuggestedAgent),
			SuggestReason:    args.SuggestReason,
			DiscoveryMode:    args.DiscoveryMode,
			DependsOn:        args.DependsOn,
		},
		RequestVerify: args.RequestVerify,
		ProactiveOnly: args.Proactive,
	}
	if args.Verify != nil {
		in.Verify = *args.Verify
		in.VerifySet = true
	}
	switch name {
	case "workdeck_brief":
		in.Action = "brief"
	case "workdeck_list_todos":
		in.Action = "todo.list"
	case "workdeck_list_inbox":
		in.Action = "inbox.list"
	case "workdeck_list_tasks":
		in.Action = "list"
	case "workdeck_search":
		in.Action = "search"
	case "workdeck_add_todo":
		in.Action = "todo.add"
	case "workdeck_add_idea":
		in.Action = "inbox.add"
	case "workdeck_adopt_suggestion":
		in.Action = "inbox.adopt"
	case "workdeck_decline_suggestion":
		in.Action = "inbox.decline"
	case "workdeck_set_todo":
		in.Action = "todo.set"
	case "workdeck_todo_claim":
		in.Action = "todo.claim"
	case "workdeck_todo_release":
		in.Action = "todo.release"
	case "workdeck_update_todo":
		in.Action = "todo.update"
	case "workdeck_add_task":
		in.Action = "add"
	case "workdeck_next":
		in.Action = "next"
	case "workdeck_claim":
		in.Action = "claim"
	case "workdeck_plan":
		in.Action = "plan"
	case "workdeck_check":
		in.Action = "check"
	case "workdeck_report":
		in.Action = "report"
	case "workdeck_accept":
		in.Action = "accept"
	case "workdeck_cancel":
		in.Action = "cancel"
	case "workdeck_block":
		in.Action = "block"
	case "workdeck_list_schedules":
		in.Action = "schedule.list"
	case "workdeck_add_schedule":
		in.Action = "schedule.add"
	case "workdeck_set_schedule":
		in.Action = "schedule.set"
	case "workdeck_tick_schedules":
		in.Action = "schedule.tick"
	case "workdeck_run_schedule":
		in.Action = "schedule.run"
	case "workdeck_report_notice":
		in.Action = "notice.report"
	case "workdeck_list_notices":
		in.Action = "notice.list"
	case "workdeck_snooze_notice":
		in.Action = "notice.snooze"
	case "workdeck_resolve_notice":
		in.Action = "notice.resolve"
	case "workdeck_promote_notice":
		in.Action = "notice.promote"
	case "workdeck_notifier_status":
		in.Action = "notifier.status"
	case "workdeck_list_memories":
		in.Action = "memory.list"
		in.Target = firstNonEmpty(args.Domain, args.Target)
		in.Tag = args.Tag
		in.Query = firstNonEmpty(args.Q, args.Query)
		in.BrokenOnly = args.Broken
	case "workdeck_show_memory":
		in.Action = "memory.show"
	case "workdeck_add_memory":
		in.Action = "memory.add"
		in.Target = firstNonEmpty(args.Domain, args.Target)
		in.State = firstNonEmpty(args.InjectMode, args.Mode, args.State)
		in.Kind = firstNonEmpty(args.SourceType, args.Kind)
		in.Path = args.Path
		in.SourceURL = firstNonEmpty(args.SourceURL, args.URL)
		in.Body = firstNonEmpty(args.Body, args.Summary)
		in.Tags = args.Tags
	case "workdeck_remove_memory":
		in.Action = "memory.remove"
	case "workdeck_set_memory":
		in.Action = "memory.set"
		in.State = firstNonEmpty(args.InjectMode, args.Mode, args.State)
	case "workdeck_propose_memory":
		in.Action = "memory.propose"
		in.Target = firstNonEmpty(args.Domain, args.Target)
		in.ID = firstNonEmpty(args.Source, args.ID)
	case "workdeck_assemble_memories":
		in.Action = "memory.assemble"
		in.Target = firstNonEmpty(args.Domain, args.Target)
		if len(args.IDs) > 0 {
			in.Query = strings.Join(args.IDs, ",")
		}
	case "workdeck_memory_inbox":
		in.Action = "memory.inbox"
	case "workdeck_promote_memory":
		in.Action = "memory.promote"
		in.InboxID = args.InboxID
		if in.InboxID != "" {
			in.LinkID = firstNonEmpty(args.LinkID, args.ID)
			in.ID = ""
		} else {
			in.LinkID = args.LinkID
		}
		in.Target = firstNonEmpty(args.Domain, args.Target)
		in.State = firstNonEmpty(args.InjectMode, args.Mode, args.State)
		in.Kind = firstNonEmpty(args.SourceType, args.Kind)
		in.Path = args.Path
		in.SourceURL = firstNonEmpty(args.SourceURL, args.URL)
		in.Body = firstNonEmpty(args.Body, args.Summary)
		in.Tags = args.Tags
	case "workdeck_drop_memory_inbox":
		in.Action = "memory.inbox.drop"
		in.ID = firstNonEmpty(args.InboxID, args.ID)
	case "workdeck_clear_memory_inbox":
		in.Action = "memory.inbox.clear"
	case "workdeck_memory_doctor":
		in.Action = "memory.doctor"
	case "workdeck_roster_list":
		in.Action = "roster.list"
		in.Status = args.Status
		in.AgentHarness = args.Harness
	case "workdeck_roster_set":
		in.Action = "roster.set"
		in.ID = firstNonEmpty(args.Name, args.ID)
		in.AgentHarness = args.Harness
		in.AgentSessionMode = firstNonEmpty(args.SessionMode, args.Mode)
		if args.Model != "" {
			in.AgentModel = args.Model
			in.AgentModelSet = true
		}
		in.AgentEffort = args.Effort
		if len(args.Roles) > 0 {
			in.AgentRoles = args.Roles
			in.AgentRolesSet = true
		}
		if len(args.Products) > 0 {
			in.AgentProducts = args.Products
			in.AgentProductsSet = true
		}
		if len(args.Priorities) > 0 {
			in.AgentPriorities = args.Priorities
			in.AgentPrioritiesSet = true
		}
		if args.ReadOnly != nil {
			in.AgentReadOnly = *args.ReadOnly
			in.AgentReadOnlySet = true
		}
		in.Status = args.Status
		if args.MaxDaily != nil {
			in.AgentMaxDaily = *args.MaxDaily
			in.AgentMaxDailySet = true
		}
		if args.TimeoutSec != nil {
			in.AgentTimeoutSec = *args.TimeoutSec
			in.AgentTimeoutSet = true
		}
		if len(args.Command) > 0 {
			in.AgentCommand = args.Command
			in.AgentCommandSet = true
		}
		in.Body = args.Body
	case "workdeck_roster_plan":
		in.Action = "roster.plan"
		in.Agents = args.Agents
		in.State = args.State
		in.Product = args.Product
		in.Reassign = args.Reassign
		in.Apply = args.Apply
		in.AutoReady = args.OpenReady
	case "workdeck_roster_pause":
		in.Action = "roster.pause"
		in.ID = firstNonEmpty(args.Name, args.ID)
		in.SnoozeFor = firstNonEmpty(args.For, args.SnoozeFor)
		in.After = args.After
		in.StartAfter = firstNonEmpty(args.Until, args.At)
	case "workdeck_ready_task":
		in.Action = "ready"
		in.ID = args.ID
		if args.Assignee != "" {
			in.Assignee = args.Assignee
			in.AssignSet = true
		}
		in.After = args.After
		in.StartAfter = firstNonEmpty(args.At, args.Until)
	case "workdeck_roster_resume":
		in.Action = "roster.resume"
		in.ID = firstNonEmpty(args.Name, args.ID)
	case "workdeck_worker_status":
		in.Action = "worker.status"
		in.ID = firstNonEmpty(args.Name, args.ID)
	case "workdeck_worker_pause_all":
		in.Action = "worker.pause-all"
	case "workdeck_worker_resume_all":
		in.Action = "worker.resume-all"
	case "workdeck_worker_sweep":
		in.Action = "worker.sweep"
		// Default dry_run=true via MCP unless explicitly set to false.
		var rawMap map[string]json.RawMessage
		_ = json.Unmarshal(rawArgs, &rawMap)
		if _, explicit := rawMap["dry_run"]; !explicit {
			in.DryRun = true
		}
	case "workdeck_doctor":
		in.Action = "doctor"
	default:
		return nil, fmt.Errorf("未知工具 %s", name)
	}
	return workspace.Dispatch(m.dir, m.root, in)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// Serve runs the WorkDeck MCP server over stdio or Streamable HTTP using the default core profile.
func Serve(dir, root, httpAddr, token string) error {
	return ServeWithProfile(dir, root, httpAddr, token, ProfileCore)
}

// ServeWithProfile runs the WorkDeck MCP server scoped to core, admin, or full tool profiles.
func ServeWithProfile(dir, root, httpAddr, token, profile string) error {
	prof, err := ParseProfile(profile)
	if err != nil {
		return err
	}
	m := &mcpServer{dir: dir, root: root, profile: prof}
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
