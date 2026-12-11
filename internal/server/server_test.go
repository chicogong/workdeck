package server

import (
	"net/http"
	"net/http/httptest"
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
