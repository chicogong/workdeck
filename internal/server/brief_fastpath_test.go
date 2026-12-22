package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"workdeck.local/workdeck/internal/workspace"
)

func TestBriefCacheStatFastPathAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	v, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action:   "inbox.add",
		Proposal: workspace.Proposal{Body: "steady"},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := v.(workspace.Record)
	recPath := filepath.Join(dir, workspace.Filename(r))
	oldTime := time.Now().Add(-10 * time.Second)
	if err := os.Chtimes(recPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	cache := new(briefCache)
	firstAny, err := cache.read(dir, workspace.Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	first := firstAny.(map[string]any)
	snap := first["snapshot"].(string)
	if cache.lastFingerprint == "" {
		t.Fatal("expected non-empty lastFingerprint for non-racy workspace")
	}

	// Unchanged poll should hit stat-only fast path and return snapshot-only map.
	hitAny, err := cache.read(dir, workspace.Input{Action: "brief", Since: snap})
	if err != nil {
		t.Fatal(err)
	}
	hit, ok := hitAny.(map[string]string)
	if !ok || hit["snapshot"] != snap {
		t.Fatalf("expected fast-path cache hit for snapshot %q, got %#v", snap, hitAny)
	}

	// External edit must invalidate the fast path immediately.
	r.Body = "modified"
	raw, err := workspace.Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	afterAny, err := cache.read(dir, workspace.Input{Action: "brief", Since: snap})
	if err != nil {
		t.Fatal(err)
	}
	after, ok := afterAny.(map[string]any)
	if !ok || after["snapshot"].(string) == snap {
		t.Fatalf("expected invalidation after external edit, got %#v", afterAny)
	}
	recs := after["records"].([]workspace.Record)
	if len(recs) != 1 || recs[0].Body != "modified" {
		t.Fatalf("expected updated body, got %+v", recs)
	}
}
