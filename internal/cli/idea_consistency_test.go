package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
)

func TestIdeaShowCaptureActorAndReporterFilter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")

	if out, err := captureIdeaRun(t, dir, "init"); err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}

	// 1. idea add with --reporter only should set capture actor = reporter
	out, err := captureIdeaRun(t, dir, "idea", "add", "--body", "CLI consistency test idea", "--reporter", "grok-bot", "--product", "workdeck", "--json")
	if err != nil {
		t.Fatalf("idea add failed: %v\n%s", err, out)
	}
	var added workspace.Record
	if err := json.Unmarshal([]byte(out), &added); err != nil {
		t.Fatalf("unmarshal added: %v\n%s", err, out)
	}
	if added.Reporter != "grok-bot" {
		t.Fatalf("expected reporter=grok-bot, got %q", added.Reporter)
	}
	if len(added.History) == 0 || added.History[0].Actor != "grok-bot" {
		t.Fatalf("expected capture actor=grok-bot, got %+v", added.History)
	}

	// 2. idea show / inbox show / suggestion show should all resolve to show
	for _, cmd := range [][]string{
		{"idea", "show", added.ID, "--json"},
		{"inbox", "show", added.ID, "--json"},
		{"suggestion", "show", added.ID, "--json"},
	} {
		showOut, err := captureIdeaRun(t, dir, cmd...)
		if err != nil {
			t.Fatalf("%v failed: %v\n%s", cmd, err, showOut)
		}
		if !strings.Contains(showOut, added.ID) {
			t.Fatalf("%v missing ID %s: %s", cmd, added.ID, showOut)
		}
	}

	// 3. idea list --reporter should filter accurately
	if _, err := captureIdeaRun(t, dir, "idea", "add", "--body", "Second idea by alice", "--reporter", "alice", "--json"); err != nil {
		t.Fatalf("second idea add failed: %v", err)
	}
	matchOut, err := captureIdeaRun(t, dir, "idea", "list", "--reporter", "grok-bot", "--json")
	if err != nil {
		t.Fatalf("idea list --reporter grok-bot failed: %v", err)
	}
	var matched []workspace.Record
	if err := json.Unmarshal([]byte(matchOut), &matched); err != nil {
		t.Fatalf("unmarshal matched: %v\n%s", err, matchOut)
	}
	if len(matched) != 1 || matched[0].ID != added.ID {
		t.Fatalf("expected 1 match for grok-bot, got %d", len(matched))
	}

	noneOut, err := captureIdeaRun(t, dir, "idea", "list", "--reporter", "nobody", "--json")
	if err != nil {
		t.Fatalf("idea list --reporter nobody failed: %v", err)
	}
	var none []workspace.Record
	if err := json.Unmarshal([]byte(noneOut), &none); err != nil {
		t.Fatalf("unmarshal none: %v\n%s", err, noneOut)
	}
	if len(none) != 0 {
		t.Fatalf("expected 0 matches for nobody, got %d", len(none))
	}
}

func captureIdeaRun(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	full := append([]string{"--dir", dir}, args...)
	runErr := Run(full)
	_ = w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}
