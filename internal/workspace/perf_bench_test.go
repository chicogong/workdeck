package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirectYAMLEncodeDecodeRoundTrip(t *testing.T) {
	nowTS := "2026-12-22T05:06:20.123456Z"
	rec := Record{
		ID:               "TASK-0123456789abcdef",
		Title:            "Direct YAML round-trip",
		State:            "verify",
		Created:          nowTS,
		Updated:          nowTS,
		Revision:         3,
		Product:          "workdeck",
		Priority:         "P1",
		Kind:             "feature",
		NeedsPlan:        true,
		NeedsVerify:      true,
		Approved:         true,
		PlanBy:           "gemini",
		ReportBy:         "grok-build",
		DeliveryRevision: 3,
		DependsOn:        []string{"TODO-0123456789abcdef"},
		Upstream:         []UpstreamSummary{{ID: "TODO-0123456789abcdef", Title: "Should not persist", State: "completed"}},
		History: []Event{
			{At: nowTS, Actor: "gemini", Action: "create"},
			{At: nowTS, Actor: "grok-build", Action: "report", Note: "done"},
		},
		Body:     "Task body text",
		Checks:   []Check{{Text: "check 1", Done: true}},
		Plan:     "Plan text",
		Report:   "Report text",
		Evidence: "Evidence text",
		Steps:    "Steps text",
		Issues:   "None",
	}

	raw, err := encode(rec)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	header, _, _ := strings.Cut(string(raw), "\n---\n")
	for _, forbidden := range []string{"upstream:", "body:", "checks:", "plan:", "report:", "evidence:", "steps:", "issues:"} {
		if strings.Contains(header, forbidden) {
			t.Fatalf("frontmatter should not contain %q:\n%s", forbidden, header)
		}
	}

	got, err := decode(raw)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if got.ID != rec.ID || got.Title != rec.Title || got.State != rec.State || !got.NeedsVerify || !got.NeedsPlan || !got.Approved {
		t.Fatalf("decoded metadata mismatch: %+v", got)
	}
	if got.Body != rec.Body || got.Plan != rec.Plan || got.Report != rec.Report || got.Evidence != rec.Evidence || got.Steps != rec.Steps || got.Issues != rec.Issues {
		t.Fatalf("decoded sections mismatch: %+v", got)
	}
	if len(got.Checks) != 1 || !got.Checks[0].Done || len(got.History) != 2 || got.History[1].Note != "done" {
		t.Fatalf("decoded checks/history mismatch: %+v", got)
	}
	if len(got.Upstream) != 0 {
		t.Fatalf("expected Upstream omitted on disk, got %+v", got.Upstream)
	}

	// Agent records must strip LastPoll on encode (stored in .runtime/agent-polls.json).
	agent := Record{
		ID:       "AGENT-0123456789abcdef",
		Title:    "gemini",
		State:    "agent",
		Created:  nowTS,
		Updated:  nowTS,
		Revision: 1,
		LastPoll: nowTS,
		Body:     "Agent bio",
	}
	agentRaw, err := encode(agent)
	if err != nil {
		t.Fatalf("encode agent failed: %v", err)
	}
	if strings.Contains(string(agentRaw), "lastPoll:") {
		t.Fatalf("agent record should strip lastPoll from frontmatter:\n%s", string(agentRaw))
	}
}

func TestStoreFingerprintAndParallelScopedLoad(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	// Create 20 todos + 5 tasks so parallel decode (>=16 files) is exercised.
	for i := 0; i < 20; i++ {
		if _, err := Dispatch(dir, dir, Input{
			Action:   "todo.add",
			Actor:    "human",
			Proposal: Proposal{Title: fmt.Sprintf("Todo %d", i), Body: fmt.Sprintf("Body %d", i), Priority: "P2"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := Dispatch(dir, dir, Input{
			Action:   "add",
			Actor:    "human",
			Proposal: Proposal{Title: fmt.Sprintf("Task %d", i), Body: fmt.Sprintf("Body %d", i), Criteria: []string{"done"}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Full parallel load sees all 25 records.
	allAny, err := readOnlyStore(dir, func(s *Store) (any, error) { return len(s.Records), nil })
	if err != nil || allAny.(int) != 25 {
		t.Fatalf("expected 25 records from parallel load, got %v (err=%v)", allAny, err)
	}

	// Scoped load sees only tasks (5 records).
	scopedAny, err := readOnlySubdirs(dir, []string{"tasks"}, func(s *Store) (any, error) { return len(s.Records), nil })
	if err != nil || scopedAny.(int) != 5 {
		t.Fatalf("expected 5 records from scoped tasks load, got %v (err=%v)", scopedAny, err)
	}

	// Fresh files should mark racy=true.
	fp1, racy1, err := StoreFingerprint(dir)
	if err != nil || fp1 == "" || !racy1 {
		t.Fatalf("expected non-empty racy fingerprint for fresh files, got fp=%q racy=%v err=%v", fp1, racy1, err)
	}

	// Backdate all .md files by 10s so racy becomes false.
	oldTime := time.Now().Add(-10 * time.Second)
	for _, sub := range allStoreSubdirs {
		entries, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, e := range entries {
			_ = os.Chtimes(filepath.Join(dir, sub, e.Name()), oldTime, oldTime)
		}
	}
	fp2, racy2, err := StoreFingerprint(dir)
	if err != nil || fp2 == "" || racy2 {
		t.Fatalf("expected non-racy fingerprint after backdating, got fp=%q racy=%v err=%v", fp2, racy2, err)
	}
	fp3, racy3, err := StoreFingerprint(dir)
	if err != nil || fp3 != fp2 || racy3 {
		t.Fatalf("expected stable fingerprint, got fp2=%q fp3=%q racy=%v", fp2, fp3, racy3)
	}
}

func BenchmarkDecodeRecord(b *testing.B) {
	nowTS := "2026-12-22T05:06:20.123456Z"
	raw, err := encode(Record{
		ID:       "TASK-0123456789abcdef",
		Title:    "Benchmark task",
		State:    "ready",
		Created:  nowTS,
		Updated:  nowTS,
		Revision: 2,
		Product:  "workdeck",
		Priority: "P1",
		History:  []Event{{At: nowTS, Actor: "gemini", Action: "create"}},
		Body:     "Benchmark task body",
		Checks:   []Check{{Text: "c1", Done: false}},
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := decode(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStoreFingerprint100(b *testing.B) {
	dir := b.TempDir()
	if err := initDir(dir); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if _, err := Dispatch(dir, dir, Input{
			Action:   "todo.add",
			Actor:    "human",
			Proposal: Proposal{Title: fmt.Sprintf("Todo %d", i), Body: fmt.Sprintf("Body %d", i)},
		}); err != nil {
			b.Fatal(err)
		}
	}
	oldTime := time.Now().Add(-10 * time.Second)
	entries, _ := os.ReadDir(filepath.Join(dir, "todos"))
	for _, e := range entries {
		_ = os.Chtimes(filepath.Join(dir, "todos", e.Name()), oldTime, oldTime)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := StoreFingerprint(dir); err != nil {
			b.Fatal(err)
		}
	}
}
