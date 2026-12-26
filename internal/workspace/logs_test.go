package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRotateLogIfNeeded(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "tick.log")
	if err := os.WriteFile(logPath, []byte("small"), 0600); err != nil {
		t.Fatal(err)
	}
	rotated, err := RotateLogIfNeeded(logPath, 100, 2)
	if err != nil || rotated {
		t.Fatalf("expected no rotation, got rotated=%v err=%v", rotated, err)
	}

	if err := os.WriteFile(logPath, []byte(strings.Repeat("A", 150)), 0600); err != nil {
		t.Fatal(err)
	}
	rotated, err = RotateLogIfNeeded(logPath, 100, 2)
	if err != nil || !rotated {
		t.Fatalf("expected rotation, got rotated=%v err=%v", rotated, err)
	}
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("expected .1 backup: %v", err)
	}
	if err := os.WriteFile(logPath, []byte(strings.Repeat("B", 150)), 0600); err != nil {
		t.Fatal(err)
	}
	rotated, err = RotateLogIfNeeded(logPath, 100, 2)
	if err != nil || !rotated {
		t.Fatalf("expected second rotation, got rotated=%v err=%v", rotated, err)
	}
	b1, _ := os.ReadFile(logPath + ".1")
	b2, _ := os.ReadFile(logPath + ".2")
	if !strings.HasPrefix(string(b1), "B") || !strings.HasPrefix(string(b2), "A") {
		t.Fatalf("unexpected backup chain: b1=%q b2=%q", string(b1[:min(3, len(b1))]), string(b2[:min(3, len(b2))]))
	}
}

func TestPruneOldWorkerBudgetFiles(t *testing.T) {
	dir := t.TempDir()
	ref := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	files := map[string]bool{
		"worker-budget-agy-2026-12-01.count":   true,  // 25d old -> remove
		"worker-budget-codex-2026-12-11.count": true,  // 15d old -> remove
		"worker-budget-codex-2026-12-12.count": false, // 14d old -> keep
		"worker-budget-agy-2026-12-26.count":   false, // today -> keep
		"notifiers.yaml":                       false, // unrelated -> keep
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("1\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := PruneOldWorkerBudgetFiles(dir, ref, 14)
	if err != nil {
		t.Fatalf("prune failed: %v", err)
	}
	if removed != 2 {
		t.Fatalf("expected removed=2, got %d", removed)
	}
	for name, wantGone := range files {
		_, statErr := os.Stat(filepath.Join(dir, name))
		isGone := os.IsNotExist(statErr)
		if isGone != wantGone {
			t.Fatalf("%s: got gone=%v want %v", name, isGone, wantGone)
		}
	}
}

func TestReadDaemonLogsAndDryRunPaths(t *testing.T) {
	logsDir := t.TempDir()
	t.Setenv("WORKDECK_LOGS_DIR", logsDir)

	tickPath, err := DaemonLogPath("tick")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tickPath, []byte("line1\nline2\nline3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rep, err := ReadDaemonLogs("tick", 2)
	if err != nil {
		t.Fatalf("ReadDaemonLogs failed: %v", err)
	}
	if len(rep.Files) != 1 || !rep.Files[0].Exists || rep.Files[0].Legacy {
		t.Fatalf("unexpected log summary: %+v", rep)
	}
	if strings.Join(rep.Files[0].Lines, ",") != "line2,line3" {
		t.Fatalf("unexpected tail lines: %+v", rep.Files[0].Lines)
	}
	if _, err := ReadDaemonLogs("invalid", 5); err == nil {
		t.Fatal("expected error for invalid log source")
	}

	// Verify daemon install-daemon dry-run uses persistent logs dir instead of os.TempDir().
	plistPath := filepath.Join(t.TempDir(), "tick.plist")
	stAny, err := Dispatch(t.TempDir(), "", Input{Action: "schedule.install-daemon", Path: plistPath, DryRun: true})
	if err != nil {
		t.Fatalf("schedule.install-daemon dry-run failed: %v", err)
	}
	st := stAny.(DaemonStatus)
	if !strings.HasPrefix(st.LogPath, logsDir) {
		t.Fatalf("expected tick LogPath under %s, got %s", logsDir, st.LogPath)
	}
}
