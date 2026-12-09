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
