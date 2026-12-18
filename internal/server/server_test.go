package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestBriefCacheInvalidatesWhenNoticeSnoozeExpires(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_DISABLE_NOTIFIERS", "1")
	repAny, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action:    "notice.report",
		NoticeKey: "probe:snooze-cache",
		Status:    "fail",
		Severity:  "warn",
		Proposal:  workspace.Proposal{Title: "Snooze cache test", Body: "body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	notice := repAny.(map[string]any)["notice"].(workspace.Record)
	// Snooze for 2s from now (RFC3339 second precision).
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{
		Action:    "notice.snooze",
		ID:        notice.ID,
		SnoozeFor: "2s",
		Actor:     "human",
	}); err != nil {
		t.Fatal(err)
	}
	cache := new(briefCache)
	firstAny, err := cache.read(dir, workspace.Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	first := firstAny.(map[string]any)
	snap := first["snapshot"].(string)
	if len(first["open_notices"].([]workspace.Record)) != 0 {
		t.Fatal("expected 0 open_notices while snoozed")
	}
	// Immediate poll with since should still hit cache.
	sameAny, err := cache.read(dir, workspace.Input{Action: "brief", Since: snap})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sameAny.(map[string]string); !ok {
		t.Fatalf("expected cache hit while snoozed, got %T", sameAny)
	}
	// Wait until snooze expires without modifying any file on disk.
	time.Sleep(2200 * time.Millisecond)
	afterAny, err := cache.read(dir, workspace.Input{Action: "brief", Since: snap})
	if err != nil {
		t.Fatal(err)
	}
	after, ok := afterAny.(map[string]any)
	if !ok {
		t.Fatalf("expected briefCache invalidation after snooze expiry, got %T", afterAny)
	}
	if after["snapshot"].(string) == snap {
		t.Fatal("expected new snapshot id after snooze expiry")
	}
	open := after["open_notices"].([]workspace.Record)
	if len(open) != 1 || open[0].ID != notice.ID {
		t.Fatalf("expected expired snoozed notice to reappear, got %+v", open)
	}
}

func TestBriefCacheInvalidatesOnMemoriesChange(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	cache := new(briefCache)
	firstAny, err := cache.read(dir, workspace.Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	first := firstAny.(map[string]any)
	snap := first["snapshot"].(string)
	firstMemStamp, _ := first["memoriesStamp"].(string)

	memDir := filepath.Join(dir, "memories")
	if err := os.MkdirAll(memDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(memDir, "links.yaml"), []byte("links:\n  - id: m1\n    title: Test\n"), 0600); err != nil {
		t.Fatal(err)
	}

	afterAny, err := cache.read(dir, workspace.Input{Action: "brief", Since: snap})
	if err != nil {
		t.Fatal(err)
	}
	after, ok := afterAny.(map[string]any)
	if !ok {
		t.Fatalf("expected briefCache invalidation after memories/links.yaml edit, got %T", afterAny)
	}
	if after["snapshot"].(string) == snap {
		t.Fatal("expected new snapshot id after memories change")
	}
	if after["memoriesStamp"].(string) == firstMemStamp {
		t.Fatalf("expected updated memoriesStamp, still %q", firstMemStamp)
	}
}

func TestServeAttachmentSecurityAndImage(t *testing.T) {
	dir := t.TempDir()
	attDir := filepath.Join(dir, "attachments")
	if err := os.MkdirAll(attDir, 0755); err != nil {
		t.Fatal(err)
	}
	pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if err := os.WriteFile(filepath.Join(attDir, "preview.png"), pngHeader, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attDir, "notes.txt"), []byte("plain"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "outside.png"), pngHeader, 0600); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/attachments/preview.png", nil)
	rec := httptest.NewRecorder()
	serveAttachment(rec, req, dir)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid png, got %d", rec.Code)
	}

	for _, bad := range []string{
		"/attachments/notes.txt",
		"/attachments/..%2Foutside.png",
		"/attachments/../outside.png",
		"/attachments/sub/preview.png",
		"/attachments/.hidden.png",
		"/attachments/missing.png",
	} {
		r := httptest.NewRequest(http.MethodGet, bad, nil)
		w := httptest.NewRecorder()
		serveAttachment(w, r, dir)
		if w.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", bad, w.Code)
		}
	}
}

func TestMemoryPreviewConcurrentAndEmbeddedAssets(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	longDoc := filepath.Join(root, "long-note.md")
	shortDoc := filepath.Join(root, "short-note.md")
	if err := os.WriteFile(longDoc, []byte("# Long Note\n"+string(make([]byte, 400))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shortDoc, []byte("# Short Note\nHello preview\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, add := range []workspace.Input{
		{Action: "memory.add", Proposal: workspace.Proposal{Title: "Long Doc"}, Path: longDoc, Target: "global"},
		{Action: "memory.add", Proposal: workspace.Proposal{Title: "Short Doc"}, Path: shortDoc, Target: "global"},
	} {
		if _, err := workspace.Dispatch(dir, root, add); err != nil {
			t.Fatal(err)
		}
	}

	errCh := make(chan error, 18)
	for i := 0; i < 6; i++ {
		for _, act := range []workspace.Input{
			{Action: "memory.show", ID: "long-doc"},
			{Action: "memory.show", ID: "short-doc"},
			{Action: "memory.inbox"},
		} {
			act := act
			go func() {
				_, err := workspace.Dispatch(dir, root, act)
				errCh <- err
			}()
		}
	}
	for i := 0; i < 18; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("concurrent memory preview failed: %v", err)
		}
	}

	styleBytes, err := os.ReadFile(filepath.Join("..", "..", "ui", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	jsBytes, err := os.ReadFile(filepath.Join("..", "..", "ui", "workspace.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(string(styleBytes), ".memory-preview-body", ".memory-check-label") {
		t.Fatal("ui/style.css missing CSP-safe memory preview classes")
	}
	if !containsAll(string(jsBytes), "memoryPreviewEpoch", "updateMemoryPreview", "mempreviewclose") {
		t.Fatal("ui/workspace.js missing in-place memory preview state/guard")
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
