package workspace

import (
	"path/filepath"
	"testing"
)

func TestTrayMovesAndSourcesSurviveRestore(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	run := func(in Input) Record {
		t.Helper()
		v, e := Dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return v.(Record)
	}
	idea := run(Input{Action: "inbox.add", Proposal: Proposal{Body: "保留原话并列为待办"}})
	fromIdea := run(Input{Action: "inbox.todo", ID: idea.ID})
	retry := run(Input{Action: "inbox.todo", ID: idea.ID})
	if retry.ID != fromIdea.ID || len(retry.Source) != 1 || retry.Source[0] != idea.ID || retry.Body != idea.Body {
		t.Fatal(retry)
	}
	other := run(Input{Action: "todo.add", Proposal: Proposal{Body: "优先体验"}})
	moved := run(Input{Action: "todo.move", ID: other.ID, Before: fromIdea.ID, Revision: other.Revision})
	target := run(Input{Action: "show", ID: fromIdea.ID})
	if moved.Order != 1 || target.Order != 2 {
		t.Fatal(moved.Order, target.Order)
	}
	if _, e := Dispatch(dir, dir, Input{Action: "todo.move", ID: other.ID, Revision: other.Revision}); e == nil {
		t.Fatal("stale move succeeded")
	}
	if _, e := Dispatch(dir, dir, Input{Action: "todo.move", ID: other.ID, Before: idea.ID}); e == nil {
		t.Fatal("accepted non-todo target")
	}
	archive := filepath.Join(t.TempDir(), "copy.zip")
	_, e := withStore(dir, func(s *Store) (any, error) { return s.export(archive) })
	if e != nil {
		t.Fatal(e)
	}
	copyDir := t.TempDir()
	if e = initDir(copyDir); e != nil {
		t.Fatal(e)
	}
	_, e = withStore(copyDir, func(s *Store) (any, error) { return s.restore(archive) })
	if e != nil {
		t.Fatal(e)
	}
	v, e := Dispatch(copyDir, copyDir, Input{Action: "show", ID: fromIdea.ID})
	if e != nil || v.(Record).Order != 2 || v.(Record).Source[0] != idea.ID {
		t.Fatal(v, e)
	}
}

func TestTodoUpdateAndCancel(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	run := func(in Input) Record {
		t.Helper()
		v, e := Dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return v.(Record)
	}
	item := run(Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:    "[P1][blog] 推送最新 10 个提交",
			Body:     "旧正文",
			Priority: "P1",
			Product:  "blog",
		},
	})
	updated := run(Input{
		Action:   "todo.update",
		ID:       item.ID,
		Actor:    "gemini",
		Revision: item.Revision,
		Note:     "滚动更新至 12 个提交",
		Proposal: Proposal{
			Title: "[P1][blog] 推送最新 12 个提交",
			Body:  "新正文：领先 origin/master 12 个提交",
		},
	})
	if updated.Title != "[P1][blog] 推送最新 12 个提交" || updated.Body != "新正文：领先 origin/master 12 个提交" {
		t.Fatalf("unexpected updated todo: %+v", updated)
	}
	if updated.Revision != item.Revision+1 {
		t.Fatalf("expected revision %d, got %d", item.Revision+1, updated.Revision)
	}
	if _, e := Dispatch(dir, dir, Input{Action: "todo.update", ID: item.ID, Revision: item.Revision, Proposal: Proposal{Title: "stale"}}); e == nil {
		t.Fatal("stale todo.update should fail")
	}
	canceled := run(Input{
		Action:   "todo.set",
		ID:       item.ID,
		State:    "canceled",
		Actor:    "human",
		Note:     "superseded",
		Revision: updated.Revision,
	})
	if canceled.State != "canceled" {
		t.Fatalf("expected canceled state, got %s", canceled.State)
	}
	last := canceled.History[len(canceled.History)-1]
	if last.Actor != "human" || last.Action != "todo.set" || last.Note != "canceled · superseded" {
		t.Fatalf("unexpected cancel history entry: %+v", last)
	}
}
