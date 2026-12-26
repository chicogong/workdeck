package workspace

import (
	"testing"
	"time"
)

func TestComputeStats(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	nowTime := time.Now().UTC()
	// 1. Add a TODO with case-variant product "WorkDeck" and no priority.
	DispatchOrFatal(t, dir, dir, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "Case variant TODO", Body: "check case", Product: "WorkDeck"},
	})
	// 2. Add a task with missing product and run it through ready -> claim -> report.
	tRec := DispatchOrFatal(t, dir, dir, Input{
		Action:    "add",
		Actor:     "agy",
		AutoReady: true,
		Proposal: Proposal{
			Title:    "No product task",
			Body:     "body",
			Priority: "P2",
			Criteria: []string{"done"},
		},
	}).(Record)
	// 3. Add a workdeck task that stays ready.
	DispatchOrFatal(t, dir, dir, Input{
		Action:    "add",
		Actor:     "agy",
		AutoReady: true,
		Proposal: Proposal{
			Title:    "Open workdeck task",
			Body:     "body",
			Product:  "workdeck",
			Priority: "P1",
			Criteria: []string{"ok"},
		},
	})
	DispatchOrFatal(t, dir, dir, Input{Action: "claim", ID: tRec.ID, Actor: "codex"})
	DispatchOrFatal(t, dir, dir, Input{Action: "check", ID: tRec.ID, Actor: "codex", Index: 1})
	DispatchOrFatal(t, dir, dir, Input{Action: "report", ID: tRec.ID, Actor: "codex", Note: "ok", Evidence: "ev", Steps: "st"})

	// Wait a tick isn't needed; RFC3339 --now in future guarantees all events are within window.
	resAny, err := Dispatch(dir, dir, Input{
		Action: "stats",
		Days:   7,
		Now:    nowTime.Add(2 * time.Minute).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("stats failed: %v", err)
	}
	st := resAny.(WorkspaceStats)
	if st.Totals.Todos != 1 || st.Totals.Tasks != 2 {
		t.Fatalf("unexpected totals: %+v", st.Totals)
	}
	if sum := st.Totals.Ideas + st.Totals.Todos + st.Totals.Tasks + st.Totals.Schedules + st.Totals.Notices + st.Totals.Other; sum != st.Totals.All {
		t.Fatalf("totals mismatch: sum=%d all=%d (%+v)", sum, st.Totals.All, st.Totals)
	}
	if st.Throughput.CreatedTodos != 1 || st.Throughput.CreatedTasks != 2 || st.Throughput.DoneTasks != 1 {
		t.Fatalf("unexpected throughput: %+v", st.Throughput)
	}
	if st.Metadata.MissingTodoPriority != 1 {
		t.Fatalf("expected MissingTodoPriority=1, got %+v", st.Metadata)
	}
	if len(st.Metadata.ProductCaseVariants) != 1 || st.Metadata.ProductCaseVariants[0] != "WorkDeck / workdeck" {
		t.Fatalf("expected WorkDeck / workdeck case variant, got %+v", st.Metadata.ProductCaseVariants)
	}
	if st.CycleTime.ReadyToDoingSamples != 1 || st.CycleTime.DoingToDoneSamples != 1 {
		t.Fatalf("expected cycle samples 1/1, got %+v", st.CycleTime)
	}

	// Product filter narrows scope cleanly (case-insensitive).
	filteredAny, err := Dispatch(dir, dir, Input{Action: "stats", Days: 7, Proposal: Proposal{Product: "workdeck"}})
	if err != nil {
		t.Fatalf("filtered stats failed: %v", err)
	}
	fst := filteredAny.(WorkspaceStats)
	if fst.Totals.Todos != 1 || fst.Totals.Tasks != 1 {
		t.Fatalf("unexpected filtered totals: %+v", fst.Totals)
	}
}
