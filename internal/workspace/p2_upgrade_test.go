package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTitleTagAutoParsing(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatalf("init: %v", err)
	}

	// 1. todo.add auto-parses [P1][promo-studio] when flags are omitted
	out, err := Dispatch(dir, dir, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title: "[P1][promo-studio] 核验 EP08 CDN",
			Body:  "检查英文双版回执",
		},
	})
	if err != nil {
		t.Fatalf("todo.add: %v", err)
	}
	rec := out.(Record)
	if rec.Priority != "P1" || rec.Product != "promo-studio" {
		t.Fatalf("expected P1/promo-studio, got %q/%q", rec.Priority, rec.Product)
	}

	// 2. Explicit flags override title tags
	out2, err := Dispatch(dir, dir, Input{
		Action: "inbox.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:    "[P3][old-prod] 想法测试",
			Body:     "正文",
			Priority: "P0",
			Product:  "workdeck",
		},
	})
	if err != nil {
		t.Fatalf("inbox.add: %v", err)
	}
	rec2 := out2.(Record)
	if rec2.Priority != "P0" || rec2.Product != "workdeck" {
		t.Fatalf("expected explicit P0/workdeck, got %q/%q", rec2.Priority, rec2.Product)
	}
}

func TestReadyQueueAndDependsOn(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatalf("init: %v", err)
	}

	// Create P2 todo A
	aAny, err := Dispatch(dir, dir, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title: "[P2][workdeck] 基础任务 A",
			Body:  "先做 A",
		},
	})
	if err != nil {
		t.Fatalf("todo A: %v", err)
	}
	todoA := aAny.(Record)

	// Create P0 todo B depending on todo A (blocked!)
	bAny, err := Dispatch(dir, dir, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:     "[P0][workdeck] 依赖任务 B",
			Body:      "等 A 完成",
			DependsOn: []string{todoA.ID},
		},
	})
	if err != nil {
		t.Fatalf("todo B: %v", err)
	}
	todoB := bAny.(Record)

	// Create formal P1 task C and mark it ready via existing `ready TASK` action
	cAny, err := Dispatch(dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "正式任务 C",
			Body:     "要求",
			Product:  "workdeck",
			Priority: "P1",
			Criteria: []string{"通过测试"},
		},
	})
	if err != nil {
		t.Fatalf("task C: %v", err)
	}
	taskC := cAny.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "ready", ID: taskC.ID, Actor: "human"}); err != nil {
		t.Fatalf("ready task C: %v", err)
	}

	// `workdeck ready` (no ID) should return [taskC (P1), todoA (P2)] and exclude blocked todoB
	qAny, err := Dispatch(dir, dir, Input{Action: "ready"})
	if err != nil {
		t.Fatalf("ready queue: %v", err)
	}
	q := qAny.([]Record)
	if len(q) != 2 || q[0].ID != taskC.ID || q[1].ID != todoA.ID {
		t.Fatalf("unexpected ready queue before completing A: %+v", q)
	}

	// Complete todo A -> todo B (P0) becomes unblocked and jumps to #1
	if _, err := Dispatch(dir, dir, Input{Action: "todo.set", ID: todoA.ID, State: "completed", Actor: "gemini"}); err != nil {
		t.Fatalf("complete A: %v", err)
	}
	qAny2, err := Dispatch(dir, dir, Input{Action: "ready"})
	if err != nil {
		t.Fatalf("ready queue 2: %v", err)
	}
	q2 := qAny2.([]Record)
	if len(q2) != 2 || q2[0].ID != todoB.ID || q2[1].ID != taskC.ID {
		t.Fatalf("unexpected ready queue after completing A: %+v", q2)
	}
}

func TestTodoArchiveAndIncludeArchived(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatalf("init: %v", err)
	}

	// Create 2 todos: one completed, one active
	doneAny, err := Dispatch(dir, dir, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "[P2][workdeck] 旧待办", Body: "历史内容关键字 ARCHIVE_NEEDLE"},
	})
	if err != nil {
		t.Fatalf("add done todo: %v", err)
	}
	doneTodo := doneAny.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "todo.set", ID: doneTodo.ID, State: "completed", Actor: "gemini"}); err != nil {
		t.Fatalf("complete todo: %v", err)
	}

	openAny, err := Dispatch(dir, dir, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "[P1][workdeck] 活跃待办", Body: "依赖旧待办", DependsOn: []string{doneTodo.ID}},
	})
	if err != nil {
		t.Fatalf("add open todo: %v", err)
	}
	openTodo := openAny.(Record)

	// Dry-run with --older-than 0d should preview 1 move without moving
	dryAny, err := Dispatch(dir, dir, Input{Action: "todo.archive", OlderThan: "0d", DryRun: true})
	if err != nil {
		t.Fatalf("dry archive: %v", err)
	}
	if dryAny.(map[string]any)["count"].(int) != 1 {
		t.Fatalf("expected dry count 1, got %+v", dryAny)
	}
	if _, err := os.Stat(filepath.Join(dir, "todos", doneTodo.ID+".md")); err != nil {
		t.Fatalf("dry-run should not move file: %v", err)
	}

	// Actual archive
	resAny, err := Dispatch(dir, dir, Input{Action: "todo.archive", OlderThan: "0d"})
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	res := resAny.(map[string]any)
	if res["count"].(int) != 1 {
		t.Fatalf("expected archived count 1, got %+v", res)
	}

	// Active todo.list skips archived
	listAny, err := Dispatch(dir, dir, Input{Action: "todo.list"})
	if err != nil {
		t.Fatalf("todo.list: %v", err)
	}
	if len(listAny.([]Record)) != 1 || listAny.([]Record)[0].ID != openTodo.ID {
		t.Fatalf("active todo.list should only contain openTodo: %+v", listAny)
	}

	// --include-archived returns both
	allAny, err := Dispatch(dir, dir, Input{Action: "todo.list", IncludeArchived: true})
	if err != nil {
		t.Fatalf("todo.list include archived: %v", err)
	}
	if len(allAny.([]Record)) != 2 {
		t.Fatalf("expected 2 todos with --include-archived, got %d", len(allAny.([]Record)))
	}

	// search with --include-archived finds archived body
	sAny, err := Dispatch(dir, dir, Input{Action: "search", Query: "ARCHIVE_NEEDLE", IncludeArchived: true})
	if err != nil {
		t.Fatalf("search archived: %v", err)
	}
	if len(sAny.([]Record)) != 1 || sAny.([]Record)[0].ID != doneTodo.ID {
		t.Fatalf("search --include-archived failed: %+v", sAny)
	}

	// show still finds archived todo directly
	showAny, err := Dispatch(dir, dir, Input{Action: "show", ID: doneTodo.ID})
	if err != nil {
		t.Fatalf("show archived: %v", err)
	}
	if showAny.(Record).ID != doneTodo.ID {
		t.Fatalf("unexpected show result: %+v", showAny)
	}

	// ready queue still treats archived completed TODO dependency as satisfied
	qAny, err := Dispatch(dir, dir, Input{Action: "ready"})
	if err != nil {
		t.Fatalf("ready after archive: %v", err)
	}
	if len(qAny.([]Record)) != 1 || qAny.([]Record)[0].ID != openTodo.ID {
		t.Fatalf("openTodo depending on archived completed todo should remain ready: %+v", qAny)
	}
}
