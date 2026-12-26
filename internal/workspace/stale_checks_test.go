package workspace

import (
	"strings"
	"testing"
	"time"
)

func TestStaleCheckedTasksOpenEscalateDedupAndAutoResolve(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Add(-30 * time.Hour).Truncate(time.Second)

	addedAny, err := Dispatch(dir, dir, Input{
		Action:   "add",
		Actor:    "agy",
		Proposal: Proposal{Title: "stale check task", Body: "body", Product: "workdeck", Priority: "P2", Criteria: []string{"done one", "done two"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := addedAny.(Record).ID
	if _, err := Dispatch(dir, dir, Input{Action: "ready", ID: taskID, Actor: "agy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: taskID, Actor: "gemini"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "check", ID: taskID, Index: 1, Actor: "gemini"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "check", ID: taskID, Index: 2, Actor: "gemini"}); err != nil {
		t.Fatal(err)
	}

	// Backdate Updated timestamp cleanly through the store to test deterministic age windows.
	if _, err := withStore(dir, func(s *Store) (any, error) {
		rec := s.Records[taskID]
		rec.Updated = base.Format(time.RFC3339)
		return nil, s.save(rec)
	}); err != nil {
		t.Fatal(err)
	}

	getActive := func() (Record, bool) {
		t.Helper()
		var got Record
		var ok bool
		if _, err := readOnlyStore(dir, func(s *Store) (any, error) {
			got, ok = s.findActiveNoticeByKey(staleCheckedNoticePrefix + taskID)
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		return got, ok
	}

	// At +1h: below 2h threshold -> zero notices.
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "scheduler", Now: base.Add(1 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := getActive(); ok {
		t.Fatalf("expected no notice before 2h threshold")
	}

	// At +3h: opens 1 info notice.
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "scheduler", Now: base.Add(3 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	n1, ok := getActive()
	if !ok || n1.Severity != "info" || n1.Occurrences != 1 {
		t.Fatalf("expected 1 open info notice at +3h, got ok=%v notice=%+v", ok, n1)
	}

	// Repeat tick at +5h (still <24h): MUST NOT rewrite or bump Occurrences (zero churn).
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "scheduler", Now: base.Add(5 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	n2, ok := getActive()
	if !ok || n2.Revision != n1.Revision || n2.Occurrences != 1 {
		t.Fatalf("expected unchanged notice on repeat tick at +5h: before rev=%d occ=%d, after rev=%d occ=%d", n1.Revision, n1.Occurrences, n2.Revision, n2.Occurrences)
	}

	// At +25h: escalates same notice to warn.
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "scheduler", Now: base.Add(25 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	n3, ok := getActive()
	if !ok || n3.ID != n1.ID || n3.Severity != "warn" {
		t.Fatalf("expected same notice escalated to warn at +25h, got ok=%v notice=%+v", ok, n3)
	}

	// Check read-only doctor & status surface it.
	doc, err := runDoctor(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	foundDoc := false
	for _, w := range doc.Warnings {
		if strings.Contains(w, taskID) {
			foundDoc = true
		}
	}
	if !foundDoc {
		t.Fatalf("expected doctor warning mentioning %s, got %+v", taskID, doc.Warnings)
	}

	// Report task -> leaves doing -> next tick auto-resolves notice.
	if _, err := Dispatch(dir, dir, Input{Action: "report", ID: taskID, Actor: "gemini", Note: "done", Evidence: "ev", Steps: "st"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "scheduler", Now: base.Add(26 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := getActive(); ok {
		t.Fatalf("expected notice to be auto-resolved after report")
	}
	var resolvedState string
	if _, err := readOnlyStore(dir, func(s *Store) (any, error) {
		resolvedState = s.Records[n1.ID].State
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if resolvedState != "resolved" {
		t.Fatalf("expected notice state=resolved, got %q", resolvedState)
	}
}
