package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func setupWorktreeTestWorkspace(t *testing.T) (root, dataDir, repoDir string) {
	t.Helper()
	root = t.TempDir()
	dataDir = filepath.Join(root, ".workdeck")
	if err := initDir(dataDir); err != nil {
		t.Fatalf("initDir failed: %v", err)
	}
	repoDir = filepath.Join(root, "products", "demo-app")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatalf("mkdir repo failed: %v", err)
	}
	runTestGit(t, repoDir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo-app\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "shared.go"), []byte("package demo\n\nvar V = 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repoDir, "add", ".")
	runTestGit(t, repoDir, "commit", "-m", "init")

	loc := Location{Root: root, Data: dataDir}
	if err := loc.initializeCatalog(); err != nil {
		t.Fatalf("initializeCatalog failed: %v", err)
	}
	return root, dataDir, repoDir
}

func addReadyTask(t *testing.T, dataDir, root, product, title string) Record {
	t.Helper()
	out, err := Dispatch(dataDir, root, Input{
		Action: "add",
		Proposal: Proposal{
			Title:    title,
			Body:     "implement " + title,
			Product:  product,
			Priority: "P1",
			Criteria: []string{"tests pass"},
		},
		AutoReadySet: true,
		AutoReady:    true,
		Actor:        "human",
	})
	if err != nil {
		t.Fatalf("add task failed: %v", err)
	}
	rec, ok := out.(Record)
	if !ok {
		t.Fatalf("expected Record, got %T", out)
	}
	return rec
}

func TestWorktreeLifecycleClaimProgressReportOverlapAndPrune(t *testing.T) {
	root, dataDir, repoDir := setupWorktreeTestWorkspace(t)

	task1 := addReadyTask(t, dataDir, root, "demo-app", "Feature Alpha")
	task2 := addReadyTask(t, dataDir, root, "demo-app", "Feature Beta")

	// 1. claim --worktree creates worktree under <root>/.worktrees/demo-app/<actor>-task-<shortID>
	claimed1Any, err := Dispatch(dataDir, root, Input{
		Action:       "claim",
		ID:           task1.ID,
		Actor:        "gemini",
		WithWorktree: true,
	})
	if err != nil {
		t.Fatalf("claim --worktree task1 failed: %v", err)
	}
	claimed1 := claimed1Any.(Record)
	if claimed1.Worktree == nil {
		t.Fatalf("expected non-nil WorktreeContext on claim --worktree")
	}
	if !claimed1.Worktree.Created {
		t.Fatalf("expected Created=true on first claim --worktree")
	}
	if !strings.Contains(claimed1.Worktree.Path, filepath.Join(".worktrees", "demo-app")) {
		t.Fatalf("unexpected worktree path: %s", claimed1.Worktree.Path)
	}
	if _, err := os.Stat(claimed1.Worktree.Path); err != nil {
		t.Fatalf("expected worktree directory to exist: %v", err)
	}
	// Verify YAML frontmatter on disk does NOT contain "worktree:"
	rawTask1, err := os.ReadFile(filepath.Join(dataDir, filename(claimed1)))
	if err != nil {
		t.Fatalf("read task1 file failed: %v", err)
	}
	if strings.Contains(string(rawTask1), "\nworktree:") {
		t.Fatalf("worktree context must not be serialized into YAML frontmatter")
	}

	// 2. Second task claims its own worktree in the same repo
	claimed2Any, err := Dispatch(dataDir, root, Input{
		Action:       "claim",
		ID:           task2.ID,
		Actor:        "codex",
		WithWorktree: true,
	})
	if err != nil {
		t.Fatalf("claim --worktree task2 failed: %v", err)
	}
	claimed2 := claimed2Any.(Record)
	if claimed2.Worktree == nil || !claimed2.Worktree.Created {
		t.Fatalf("expected task2 worktree to be created")
	}

	// 3. Advance main by 1 commit to test behind_main detection
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo-app v2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repoDir, "add", "README.md")
	runTestGit(t, repoDir, "commit", "-m", "main update")

	// 4. Both worktrees modify shared.go -> cross-worktree file_overlaps
	if err := os.WriteFile(filepath.Join(claimed1.Worktree.Path, "shared.go"), []byte("package demo\n\nvar V = 2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, claimed1.Worktree.Path, "add", "shared.go")
	runTestGit(t, claimed1.Worktree.Path, "commit", "-m", "task1 change shared")

	if err := os.WriteFile(filepath.Join(claimed2.Worktree.Path, "shared.go"), []byte("package demo\n\nvar V = 3\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Leave task2 uncommitted (dirty) to verify dirty + overlap detection

	// 5. progress passively returns behind_main=1 and file_overlaps on shared.go
	progAny, err := Dispatch(dataDir, root, Input{
		Action: "progress",
		ID:     task1.ID,
		Actor:  "gemini",
		Note:   "edited shared.go",
	})
	if err != nil {
		t.Fatalf("progress task1 failed: %v", err)
	}
	prog := progAny.(Record)
	if prog.Worktree == nil {
		t.Fatalf("expected passive WorktreeContext on progress")
	}
	if prog.Worktree.BehindMain != 1 || prog.Worktree.AheadMain != 1 {
		t.Fatalf("expected ahead=1 behind=1, got ahead=%d behind=%d", prog.Worktree.AheadMain, prog.Worktree.BehindMain)
	}
	if len(prog.Worktree.FileOverlaps) != 1 || prog.Worktree.FileOverlaps[0].File != "shared.go" {
		t.Fatalf("expected overlap on shared.go, got %+v", prog.Worktree.FileOverlaps)
	}
	if len(prog.Worktree.Warnings) < 2 {
		t.Fatalf("expected behind_main and overlap warnings, got %+v", prog.Worktree.Warnings)
	}

	// 6. report on dirty task2 passively warns about uncommitted changes
	if _, err := Dispatch(dataDir, root, Input{Action: "check", ID: task2.ID, Index: 1, Actor: "codex"}); err != nil {
		t.Fatalf("check task2 failed: %v", err)
	}
	repAny, err := Dispatch(dataDir, root, Input{
		Action:   "report",
		ID:       task2.ID,
		Actor:    "codex",
		Note:     "wip report",
		Evidence: "local check",
		Steps:    "run test",
	})
	if err != nil {
		t.Fatalf("report task2 failed: %v", err)
	}
	rep := repAny.(Record)
	if rep.Worktree == nil || !rep.Worktree.Dirty {
		t.Fatalf("expected dirty WorktreeContext on report, got %+v", rep.Worktree)
	}
	hasDirtyWarn := false
	for _, w := range rep.Worktree.Warnings {
		if strings.Contains(w, "uncommitted") {
			hasDirtyWarn = true
		}
	}
	if !hasDirtyWarn {
		t.Fatalf("expected uncommitted changes warning on report, got %+v", rep.Worktree.Warnings)
	}

	// 7. worktree status aggregates both worktrees
	statusAny, err := Dispatch(dataDir, root, Input{Action: "worktree.status"})
	if err != nil {
		t.Fatalf("worktree.status failed: %v", err)
	}
	status := statusAny.(WorktreeStatusReport)
	if status.Total != 2 || status.BehindCount != 2 || status.OverlapCount != 2 {
		t.Fatalf("unexpected status summary: %+v", status)
	}

	// 8. Complete task1 -> task1 becomes prunable, task2 stays skipped (dirty + unmerged)
	if _, err := Dispatch(dataDir, root, Input{Action: "check", ID: task1.ID, Index: 1, Actor: "gemini"}); err != nil {
		t.Fatalf("check task1 failed: %v", err)
	}
	if _, err := Dispatch(dataDir, root, Input{
		Action:   "report",
		ID:       task1.ID,
		Actor:    "gemini",
		Note:     "done",
		Evidence: "go test pass",
		Steps:    "verify",
	}); err != nil {
		t.Fatalf("report task1 failed: %v", err)
	}

	// Dry-run prune should identify task1 as removable without deleting it
	dryAny, err := Dispatch(dataDir, root, Input{Action: "worktree.prune", DryRun: true})
	if err != nil {
		t.Fatalf("worktree.prune --dry-run failed: %v", err)
	}
	dry := dryAny.(WorktreePruneReport)
	if !dry.DryRun || len(dry.Removed) != 1 || dry.Removed[0].TaskID != task1.ID {
		t.Fatalf("expected dry-run to mark task1 removable, got %+v", dry)
	}
	if len(dry.Skipped) != 1 || dry.Skipped[0].TaskID != task2.ID {
		t.Fatalf("expected dry-run to skip dirty task2, got %+v", dry)
	}
	if _, err := os.Stat(claimed1.Worktree.Path); err != nil {
		t.Fatalf("dry-run must not delete worktree directory")
	}

	// Real prune removes task1 and keeps task2
	pruneAny, err := Dispatch(dataDir, root, Input{Action: "worktree.prune"})
	if err != nil {
		t.Fatalf("worktree.prune failed: %v", err)
	}
	pruned := pruneAny.(WorktreePruneReport)
	if len(pruned.Removed) != 1 || pruned.Removed[0].TaskID != task1.ID {
		t.Fatalf("expected task1 to be pruned, got %+v", pruned)
	}
	if _, err := os.Stat(claimed1.Worktree.Path); !os.IsNotExist(err) {
		t.Fatalf("expected task1 worktree directory to be removed")
	}
	if _, err := os.Stat(claimed2.Worktree.Path); err != nil {
		t.Fatalf("expected dirty task2 worktree to remain untouched")
	}
}
