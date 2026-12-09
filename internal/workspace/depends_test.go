package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDependsOnGatingCycleDetectionAndDanglingTolerance(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	run := func(in Input) Record {
		t.Helper()
		out, err := Dispatch(dir, dir, in)
		if err != nil {
			t.Fatalf("Dispatch(%s) failed: %v", in.Action, err)
		}
		return out.(Record)
	}

	taskA := run(Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "前置任务 A",
			Body:     "完成基础协议",
			Priority: "P1",
			Criteria: []string{"单测通过"},
		},
	})
	taskB := run(Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:     "后置任务 B",
			Body:      "依赖 A 完成后执行",
			Priority:  "P1",
			DependsOn: []string{taskA.ID, taskA.ID}, // duplicate should be deduplicated
			Criteria:  []string{"集成验证通过"},
		},
	})
	if len(taskB.DependsOn) != 1 || taskB.DependsOn[0] != taskA.ID {
		t.Fatalf("expected deduplicated depends_on [%s], got %v", taskA.ID, taskB.DependsOn)
	}

	// Self-dependency must be rejected.
	if _, err := Dispatch(dir, dir, Input{
		Action:       "update",
		ID:           taskA.ID,
		Actor:        "human",
		DependsOnSet: true,
		Proposal:     Proposal{DependsOn: []string{taskA.ID}},
	}); err == nil || !strings.Contains(err.Error(), "自身") {
		t.Fatalf("expected self-dependency error, got %v", err)
	}

	// Cycle A -> B -> A must be rejected.
	if _, err := Dispatch(dir, dir, Input{
		Action:       "update",
		ID:           taskA.ID,
		Actor:        "human",
		DependsOnSet: true,
		Proposal:     Proposal{DependsOn: []string{taskB.ID}},
	}); err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("expected cycle error, got %v", err)
	}

	// Non-TASK ID must be rejected.
	if _, err := Dispatch(dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:     "非法依赖",
			Body:      "依赖非 TASK 编号",
			Criteria:  []string{"ok"},
			DependsOn: []string{"TODO-0123456789abcdef"},
		},
	}); err == nil {
		t.Fatal("expected non-TASK depends_on to be rejected")
	}

	// Mark both ready; next & claim must gate taskB until taskA is done.
	taskA = run(Input{Action: "ready", ID: taskA.ID, Actor: "human"})
	taskB = run(Input{Action: "ready", ID: taskB.ID, Actor: "human"})

	nextAny, err := Dispatch(dir, dir, Input{Action: "next", Actor: "worker-1"})
	if err != nil {
		t.Fatal(err)
	}
	nextList := nextAny.([]Record)
	if len(nextList) != 1 || nextList[0].ID != taskA.ID {
		t.Fatalf("expected only taskA in next queue, got %+v", nextList)
	}

	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: taskB.ID, Actor: "worker-1"}); err == nil {
		t.Fatal("expected direct claim of taskB while taskA is not done to fail")
	}

	// Complete taskA: claim -> check -> report -> accept.
	taskA = run(Input{Action: "claim", ID: taskA.ID, Actor: "worker-1"})
	taskA = run(Input{Action: "check", ID: taskA.ID, Actor: "worker-1", Index: 1})
	taskA = run(Input{Action: "report", ID: taskA.ID, Actor: "worker-1", Note: "done", Evidence: "go test ok", Steps: "run test"})
	taskA = run(Input{Action: "accept", ID: taskA.ID, Actor: "human"})
	if taskA.State != "done" {
		t.Fatalf("expected taskA done, got %s", taskA.State)
	}

	// Now taskB must appear in next and be claimable.
	nextAny, err = Dispatch(dir, dir, Input{Action: "next", Actor: "worker-1"})
	if err != nil {
		t.Fatal(err)
	}
	nextList = nextAny.([]Record)
	if len(nextList) != 1 || nextList[0].ID != taskB.ID {
		t.Fatalf("expected taskB unlocked in next queue, got %+v", nextList)
	}
	taskB = run(Input{Action: "claim", ID: taskB.ID, Actor: "worker-1"})
	if taskB.State != "doing" {
		t.Fatalf("expected taskB doing, got %s", taskB.State)
	}

	// Dangling dependency tolerance: delete taskA file directly and verify store still loads cleanly.
	if err := os.Remove(filepath.Join(dir, filename(taskA))); err != nil {
		t.Fatal(err)
	}
	briefAny, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatalf("expected dangling dependency to load cleanly, got error: %v", err)
	}
	recs := briefAny.(map[string]any)["records"].([]Record)
	if len(recs) != 1 || recs[0].ID != taskB.ID {
		t.Fatalf("unexpected records after deleting taskA: %+v", recs)
	}
}

func TestConcurrentSharedReadsAndCatalogStamp(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "todo.add", Proposal: Proposal{Body: "并发读测试"}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			action := "brief"
			if idx%3 == 1 {
				action = "todo.list"
			} else if idx%3 == 2 {
				action = "search"
			}
			if _, err := Dispatch(dir, dir, Input{Action: action, Query: "并发"}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent read failed: %v", err)
	}

	// Verify catalogStamp reflects catalog.json changes.
	b1, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	if b1.(map[string]any)["catalogStamp"].(string) != "" {
		t.Fatal("expected empty catalogStamp without catalog.json")
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), []byte(`{"guides":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	b2, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	if b2.(map[string]any)["catalogStamp"].(string) == "" {
		t.Fatal("expected non-empty catalogStamp after writing catalog.json")
	}
}
