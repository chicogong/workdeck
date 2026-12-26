package workspace

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRecordEmbeddedStructsFlatJSONAndYAMLRoundTrip(t *testing.T) {
	ts := "2026-12-27T04:00:00Z"
	orig := Record{
		ID:       "TASK-0123456789abcdef",
		Title:    "compat test",
		State:    "ready",
		Priority: "P2",
		Checks:   []Check{{Text: "flat format preserved"}},
		Created:  ts,
		Updated:  ts,
		Revision: 1,
		Body:     "verify flat wire and disk format",
		ScheduleFields: ScheduleFields{
			ScheduleMode: "fixed",
			ScheduleSpec: "daily 09:00",
			ScheduleID:   "SCHED-0123456789abcdef",
			PeriodKey:    "2026-12-27T09:00",
		},
		NoticeFields: NoticeFields{
			NoticeKey:   "site:demo",
			Severity:    "warn",
			Occurrences: 3,
		},
		AgentFields: AgentFields{
			AgentHarness:     "codex",
			AgentSessionMode: "headless",
			AgentReadOnly:    true,
		},
	}

	// JSON must stay completely flat (no nested ScheduleFields/NoticeFields/AgentFields wrapper keys).
	jb, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	js := string(jb)
	for _, banned := range []string{"ScheduleFields", "NoticeFields", "AgentFields"} {
		if strings.Contains(js, banned) {
			t.Fatalf("JSON unexpectedly nested %q: %s", banned, js)
		}
	}
	var m map[string]any
	if err := json.Unmarshal(jb, &m); err != nil {
		t.Fatalf("json.Unmarshal map failed: %v", err)
	}
	for k, want := range map[string]any{
		"schedule_mode":      "fixed",
		"schedule_spec":      "daily 09:00",
		"schedule_id":        "SCHED-0123456789abcdef",
		"period_key":         "2026-12-27T09:00",
		"notice_key":         "site:demo",
		"severity":           "warn",
		"occurrences":        float64(3),
		"agent_harness":      "codex",
		"agent_session_mode": "headless",
		"agent_read_only":    true,
	} {
		if m[k] != want {
			t.Fatalf("JSON key %q = %#v, want %#v", k, m[k], want)
		}
	}

	// YAML frontmatter encode/decode must stay flat and preserve all embedded fields.
	raw, err := encode(orig)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	rawStr := string(raw)
	for _, banned := range []string{"schedulefields:", "noticefields:", "agentfields:"} {
		if strings.Contains(strings.ToLower(rawStr), banned) {
			t.Fatalf("YAML unexpectedly nested %q:\n%s", banned, rawStr)
		}
	}
	for _, want := range []string{
		"schedule_mode: fixed",
		"notice_key: site:demo",
		"agent_harness: codex",
		"agent_read_only: true",
	} {
		if !strings.Contains(rawStr, want) {
			t.Fatalf("YAML missing %q:\n%s", want, rawStr)
		}
	}
	got, err := decode(raw)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if got.ScheduleMode != orig.ScheduleMode || got.NoticeKey != orig.NoticeKey || got.AgentHarness != orig.AgentHarness || !got.AgentReadOnly {
		t.Fatalf("decoded mismatch: got=%+v orig=%+v", got, orig)
	}

	// Empty embedded structs must omit all their keys on disk.
	plain := Record{ID: "TODO-0123456789abcdef", Title: "plain", State: "todo", Created: ts, Updated: ts, Revision: 1, Body: "b"}
	plainRaw, err := encode(plain)
	if err != nil {
		t.Fatalf("encode plain failed: %v", err)
	}
	for _, unwanted := range []string{"schedule_mode", "notice_key", "agent_harness", "schedulefields", "noticefields", "agentfields"} {
		if strings.Contains(strings.ToLower(string(plainRaw)), unwanted) {
			t.Fatalf("plain YAML leaked %q:\n%s", unwanted, plainRaw)
		}
	}
}
