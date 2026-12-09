package server

import (
	"os"
	"path/filepath"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
)

func TestBriefCacheReflectsExternalEditsAndDeletion(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	v, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action:   "inbox.add",
		Proposal: workspace.Proposal{Body: "before"},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := v.(workspace.Record)
	path := filepath.Join(dir, workspace.Filename(r))
	cache := new(briefCache)
	var since string
	query := func() []workspace.Record {
		t.Helper()
		out, err := cache.read(dir, workspace.Input{Action: "brief", Since: since})
		if err != nil {
			t.Fatal(err)
		}
		response := out.(map[string]any)
		since = response["snapshot"].(string)
		return response["records"].([]workspace.Record)
	}
	if query()[0].Body != "before" {
		t.Fatal("missing original")
	}
	same, err := cache.read(dir, workspace.Input{Action: "brief", Since: since})
	if err != nil || same.(map[string]string)["snapshot"] != since {
		t.Fatal("unchanged brief not acknowledged", err)
	}
	r.Body = "after"
	data, err := workspace.Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if query()[0].Body != "after" {
		t.Fatal("stale manual edit")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if len(query()) != 0 || len(cache.previous) != 0 {
		t.Fatal("deleted item retained")
	}
}
