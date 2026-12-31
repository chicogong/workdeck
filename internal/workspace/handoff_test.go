package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloudMissingCheckoutDoesNotInit(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, ".workdeck")
	t.Setenv("WORKDECK_CLOUD", "1")
	if err := (Location{root, data}).prepare(); err == nil {
		t.Fatal("cloud prepare initialized a missing checkout")
	}
	for _, in := range []Input{{Action: "sync", State: "init"}, {Action: "setup"}, {Action: "brief"}} {
		if _, err := Dispatch(data, root, in); err == nil || !strings.Contains(err.Error(), "workspace.paths") {
			t.Fatal(in.Action, err)
		}
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatal("missing checkout was created")
	}
}

func TestHandoffReadyAndEarlyClaim(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	run := func(in Input) any {
		t.Helper()
		v, e := Dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	todo := run(Input{Action: "todo.add", Proposal: Proposal{Title: "[P0] label", Priority: "P3", Body: "draft"}}).(Record)
	run(Input{Action: "todo.claim", ID: todo.ID, Actor: "owner"})
	if len(run(Input{Action: "status"}).(WorkspaceStatus).PriorityWarnings) != 1 {
		t.Fatal("missing priority conflict")
	}
	task := run(Input{Action: "add", Actor: "human", Proposal: Proposal{Title: "deferred", Body: "body", Assignee: "runner", Criteria: []string{"tested"}}}).(Record)
	run(Input{Action: "ready", ID: task.ID, Actor: "human", After: "5h"})
	for _, action := range []string{"ready", "next"} {
		if q := run(Input{Action: action, Actor: "runner"}).([]Record); len(q) != 0 {
			t.Fatal(action, q)
		}
	}
	if poll := run(Input{Action: "poll", Actor: "runner"}).(pollResult); poll.Status != "idle" {
		t.Fatal(poll)
	}
	for _, in := range []Input{
		{Action: "claim", ID: task.ID, Actor: "runner", Now: "2099-01-01T00:00:00Z"},
		{Action: "claim", ID: task.ID, Actor: "runner", ForceEarly: true},
		{Action: "claim", ID: task.ID, Actor: "other", ForceEarly: true, Note: "reason"},
	} {
		if _, err := Dispatch(dir, dir, in); err == nil {
			t.Fatal(in)
		}
	}
	r := run(Input{Action: "claim", ID: task.ID, Actor: "runner", ForceEarly: true, Note: "urgent"}).(Record)
	if !strings.Contains(r.History[len(r.History)-1].Note, "urgent") || r.Owner != "runner" {
		t.Fatal("missing early claim evidence")
	}
}
