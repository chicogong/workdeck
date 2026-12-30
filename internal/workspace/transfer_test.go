package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=WorkDeck Test",
		"GIT_AUTHOR_EMAIL=test@workdeck.local",
		"GIT_COMMITTER_NAME=WorkDeck Test",
		"GIT_COMMITTER_EMAIL=test@workdeck.local",
		"GIT_TERMINAL_PROMPT=0",
	)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(b))
	}
	return strings.TrimSpace(string(b))
}

func setupGitSyncPair(t *testing.T) (bare, localA, localB string) {
	t.Helper()
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	localA = filepath.Join(root, "ws-a")
	localB = filepath.Join(root, "ws-b")

	if err := os.MkdirAll(bare, 0700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, bare, "init", "--bare", "-b", "main")

	if err := initDir(localA); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, localA, "init", "-b", "main")
	runGitTest(t, localA, "config", "user.name", "WorkDeck Test")
	runGitTest(t, localA, "config", "user.email", "test@workdeck.local")
	runGitTest(t, localA, "remote", "add", "origin", bare)
	runGitTest(t, localA, "add", "workdeck.version")
	runGitTest(t, localA, "commit", "-m", "init workspace")
	runGitTest(t, localA, "push", "-u", "origin", "main")

	runGitTest(t, root, "clone", bare, localB)
	runGitTest(t, localB, "config", "user.name", "WorkDeck Test")
	runGitTest(t, localB, "config", "user.email", "test@workdeck.local")
	return bare, localA, localB
}

func TestGitSyncAutoProtocolOnlyAndRebasePush(t *testing.T) {
	_, localA, localB := setupGitSyncPair(t)

	// Add a non-protocol scratch file in localA; sync auto must NOT stage or commit it.
	scratch := filepath.Join(localA, "scratch.tmp")
	if err := os.WriteFile(scratch, []byte("ignore me"), 0600); err != nil {
		t.Fatal(err)
	}

	// Add a TODO in localA and an IDEA in localB concurrently.
	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "A-side todo", Body: "test auto sync", Priority: "P1", Product: "workdeck"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(localB, localB, Input{
		Action:   "inbox.add",
		Actor:    "github-issue",
		Proposal: Proposal{Title: "B-side idea", Body: "remote concurrent idea"},
	}); err != nil {
		t.Fatal(err)
	}

	// Push localB first so remote moves ahead of localA.
	resB, err := gitSync(localB, "auto")
	if err != nil {
		t.Fatalf("localB sync auto failed: %v", err)
	}
	mapB := resB.(map[string]any)
	if !mapB["committed"].(bool) || !strings.Contains(mapB["summary"].(string), "+1 idea") {
		t.Fatalf("unexpected localB summary: %+v", mapB)
	}

	// Now sync localA: should commit only todos/, rebase over localB's commit, push, and leave scratch.tmp untracked.
	resA, err := gitSync(localA, "auto")
	if err != nil {
		t.Fatalf("localA sync auto failed: %v", err)
	}
	mapA := resA.(map[string]any)
	if !mapA["committed"].(bool) || !mapA["pulled"].(bool) || !mapA["pushed"].(bool) {
		t.Fatalf("unexpected localA result: %+v", mapA)
	}
	if !strings.Contains(mapA["summary"].(string), "+1 todo") {
		t.Fatalf("unexpected localA summary: %q", mapA["summary"])
	}

	// Verify scratch.tmp was NOT committed.
	tracked := runGitTest(t, localA, "ls-files")
	if strings.Contains(tracked, "scratch.tmp") {
		t.Fatalf("non-protocol file scratch.tmp should not be tracked: %s", tracked)
	}

	// Verify idempotent sync when nothing changed.
	resA2, err := gitSync(localA, "auto")
	if err != nil {
		t.Fatalf("idempotent sync auto failed: %v", err)
	}
	if resA2.(map[string]any)["committed"].(bool) {
		t.Fatalf("expected committed=false on clean second sync: %+v", resA2)
	}
}

func TestGitSyncAutoIncludesMemories(t *testing.T) {
	_, localA, localB := setupGitSyncPair(t)

	memDir := filepath.Join(localA, "memories")
	if err := os.MkdirAll(memDir, 0755); err != nil {
		t.Fatal(err)
	}
	linksPath := filepath.Join(memDir, "links.yaml")
	if err := os.WriteFile(linksPath, []byte("links:\n  - id: m1\n    title: Memory pointer\n"), 0600); err != nil {
		t.Fatal(err)
	}

	resA, err := gitSync(localA, "auto")
	if err != nil {
		t.Fatalf("localA sync auto failed: %v", err)
	}
	mapA := resA.(map[string]any)
	if !mapA["committed"].(bool) || !mapA["pushed"].(bool) {
		t.Fatalf("expected memories/links.yaml committed and pushed: %+v", mapA)
	}
	if !strings.Contains(mapA["summary"].(string), "+1 memory") {
		t.Fatalf("expected +1 memory in summary, got: %q", mapA["summary"])
	}

	// Pull into localB and verify memories/links.yaml arrived cleanly.
	if _, err := gitSync(localB, "pull"); err != nil {
		t.Fatalf("localB sync pull failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(localB, "memories", "links.yaml"))
	if err != nil || !strings.Contains(string(got), "Memory pointer") {
		t.Fatalf("expected memories/links.yaml synced to localB, err=%v got=%q", err, string(got))
	}
}

func TestGitSyncAutoConflictAbortsCleanly(t *testing.T) {
	_, localA, localB := setupGitSyncPair(t)

	// Create a shared TODO on localA and push it, then pull into localB.
	recAny, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "human",
		Proposal: Proposal{Title: "Shared todo", Body: "original body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := recAny.(Record)
	if _, err := gitSync(localA, "auto"); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, localB, "pull", "--ff-only")

	// Diverge the exact same file in localA and localB.
	fileA := filepath.Join(localA, filename(rec))
	fileB := filepath.Join(localB, filename(rec))
	orig, err := os.ReadFile(fileA)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte(strings.Replace(string(orig), "original body", "edit from B", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(localB, "auto"); err != nil {
		t.Fatalf("localB push failed: %v", err)
	}

	if err := os.WriteFile(fileA, []byte(strings.Replace(string(orig), "original body", "edit from A", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(localA, "auto"); err == nil {
		t.Fatal("expected rebase conflict error on diverged same-file edit")
	}

	// Ensure rebase was cleanly aborted (no lingering rebase-merge or rebase-apply directory).
	if _, err := os.Stat(filepath.Join(localA, ".git", "rebase-merge")); !os.IsNotExist(err) {
		t.Fatal("expected .git/rebase-merge to be cleaned up by rebase --abort")
	}
	if _, err := os.Stat(filepath.Join(localA, ".git", "rebase-apply")); !os.IsNotExist(err) {
		t.Fatal("expected .git/rebase-apply to be cleaned up by rebase --abort")
	}
}

func TestGitSyncAutoRunsPrePushHookAndPreservesUnrelatedStagedFile(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)

	// Install a pre-push hook that fails if the client tries to suppress validation.
	hookDir := filepath.Join(localA, ".githooks")
	if err := os.MkdirAll(hookDir, 0700); err != nil {
		t.Fatal(err)
	}
	hookScript := "#!/bin/sh\nif [ \"${WORKDECK_SKIP_PRE_PUSH:-0}\" = \"1\" ]; then\n  echo 'hook must run inside sync auto' >&2\n  exit 1\nfi\n"
	if err := os.WriteFile(filepath.Join(hookDir, "pre-push"), []byte(hookScript), 0700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, localA, "config", "core.hooksPath", ".githooks")

	// Stage an unrelated non-protocol file before running sync auto.
	unrelated := filepath.Join(localA, "README.md")
	if err := os.WriteFile(unrelated, []byte("# local draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, localA, "add", "README.md")

	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "Hook-safe todo", Body: "verify no deadlock"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := Dispatch(localA, localA, Input{Action: "sync", State: "auto"}); err != nil {
		t.Fatalf("sync auto with pre-push hook failed: %v", err)
	}

	// Verify README.md was NOT committed by sync auto.
	committedFiles := runGitTest(t, localA, "show", "--name-only", "--pretty=format:", "HEAD")
	if strings.Contains(committedFiles, "README.md") {
		t.Fatalf("sync auto must not commit unrelated pre-staged README.md: %s", committedFiles)
	}
}

func TestGitSyncAutoAttachmentsGuardrailAndCatalogJSON(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)

	attDir := filepath.Join(localA, "attachments")
	if err := os.MkdirAll(attDir, 0700); err != nil {
		t.Fatal(err)
	}
	// Small image + catalog.json should be synced.
	if err := os.WriteFile(filepath.Join(attDir, "shot.png"), []byte("fake-png-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localA, "catalog.json"), []byte(`{"selfRepo":"products/open-source/workdeck"}`), 0600); err != nil {
		t.Fatal(err)
	}
	// A mixed batch is blocked before staging. Keep the local originals.
	if err := os.WriteFile(filepath.Join(attDir, "demo.mp4"), []byte("fake-mp4"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attDir, "borderline.png"), make([]byte, (1<<20)+1), 0600); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, maxSyncAttachmentBytes+1024)
	if err := os.WriteFile(filepath.Join(attDir, "huge.png"), big, 0600); err != nil {
		t.Fatal(err)
	}

	before := runGitTest(t, localA, "rev-parse", "HEAD")
	if _, err := gitSync(localA, "auto"); err == nil || !strings.Contains(err.Error(), "borderline.png") {
		t.Fatal("expected attachment list", err)
	}
	if before != runGitTest(t, localA, "rev-parse", "HEAD") || runGitTest(t, localA, "diff", "--cached", "--name-only") != "" {
		t.Fatal("mixed batch reached index")
	}
	for _, name := range []string{"demo.mp4", "huge.png", "borderline.png"} {
		if err := os.Rename(filepath.Join(attDir, name), filepath.Join(localA, name)); err != nil {
			t.Fatal(err)
		}
	}
	resAny, err := gitSync(localA, "auto")
	if err != nil {
		t.Fatalf("sync auto failed: %v", err)
	}
	res := resAny.(map[string]any)
	if !res["committed"].(bool) || !strings.Contains(res["summary"].(string), "+1 attachment") {
		t.Fatalf("expected +1 attachment in summary: %+v", res)
	}

	tracked := runGitTest(t, localA, "ls-files")
	if !strings.Contains(tracked, "attachments/shot.png") || !strings.Contains(tracked, "catalog.json") {
		t.Fatalf("expected shot.png and catalog.json to be tracked: %s", tracked)
	}
	if strings.Contains(tracked, "demo.mp4") || strings.Contains(tracked, "huge.png") || strings.Contains(tracked, "borderline.png") {
		t.Fatalf("oversized/video attachments must not be tracked: %s", tracked)
	}
}

func TestGitSyncAutoPullCleanDirtyDivergedAndNoUpstream(t *testing.T) {
	_, localA, localB := setupGitSyncPair(t)

	// 1. Clean fast-forward pull: localB creates and pushes a TODO, localA auto-pulls it cleanly.
	if _, err := Dispatch(localB, localB, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "Remote B todo", Body: "should fast-forward into A"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(localB, "auto"); err != nil {
		t.Fatalf("localB push failed: %v", err)
	}

	resAny, err := Dispatch(localA, localA, Input{Action: "sync", State: "auto-pull"})
	if err != nil {
		t.Fatalf("clean auto-pull failed: %v", err)
	}
	res := resAny.(map[string]any)
	if res["status"] != "pulled" || res["pulled"] != true {
		t.Fatalf("expected status=pulled pulled=true, got %+v", res)
	}
	// Verify second call is idempotent up_to_date.
	resUpToDateAny, err := Dispatch(localA, localA, Input{Action: "sync", State: "auto-pull"})
	if err != nil {
		t.Fatalf("second auto-pull failed: %v", err)
	}
	resUpToDate := resUpToDateAny.(map[string]any)
	if resUpToDate["status"] != "up_to_date" || resUpToDate["pulled"] != false {
		t.Fatalf("expected up_to_date, got %+v", resUpToDate)
	}

	// 2. Dirty working tree: localA has an uncommitted file; auto-pull must safely skip without committing/pushing.
	if _, err := Dispatch(localB, localB, Input{
		Action:   "inbox.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "Remote B idea", Body: "waiting behind dirty A"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(localB, "auto"); err != nil {
		t.Fatalf("localB second push failed: %v", err)
	}
	dirtyFile := filepath.Join(localA, "uncommitted.txt")
	if err := os.WriteFile(dirtyFile, []byte("keep me untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	headBeforeDirty := runGitTest(t, localA, "rev-parse", "HEAD")
	resDirtyAny, err := Dispatch(localA, localA, Input{Action: "sync", State: "auto-pull"})
	if err != nil {
		t.Fatalf("dirty auto-pull returned error instead of safe skip: %v", err)
	}
	resDirty := resDirtyAny.(map[string]any)
	if resDirty["status"] != "skipped_dirty" || resDirty["pulled"] != false || resDirty["dirty"].(int) < 1 {
		t.Fatalf("expected skipped_dirty, got %+v", resDirty)
	}
	if runGitTest(t, localA, "rev-parse", "HEAD") != headBeforeDirty {
		t.Fatal("dirty auto-pull must not change HEAD or auto-commit")
	}
	if raw, err := os.ReadFile(dirtyFile); err != nil || string(raw) != "keep me untouched" {
		t.Fatalf("dirty file must remain intact: err=%v content=%q", err, string(raw))
	}
	if err := os.Remove(dirtyFile); err != nil {
		t.Fatal(err)
	}

	// 3. Diverged branches: localA creates a local commit without pushing while remote already moved ahead.
	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "human",
		Proposal: Proposal{Title: "Local A diverged todo", Body: "local-only commit"},
	}); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, localA, "add", "todos")
	runGitTest(t, localA, "commit", "-m", "local diverged commit")
	headDiverged := runGitTest(t, localA, "rev-parse", "HEAD")

	resDivAny, err := Dispatch(localA, localA, Input{Action: "sync", State: "auto-pull"})
	if err != nil {
		t.Fatalf("diverged auto-pull returned error instead of safe skip: %v", err)
	}
	resDiv := resDivAny.(map[string]any)
	if resDiv["status"] != "skipped_diverged" || resDiv["pulled"] != false {
		t.Fatalf("expected skipped_diverged, got %+v", resDiv)
	}
	if runGitTest(t, localA, "rev-parse", "HEAD") != headDiverged {
		t.Fatal("diverged auto-pull must not modify HEAD")
	}

	// 4. Local-only repo with no upstream: safely skips.
	noUp := filepath.Join(t.TempDir(), "local-only")
	if err := initDir(noUp); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, noUp, "init", "-b", "main")
	runGitTest(t, noUp, "config", "user.name", "WorkDeck Test")
	runGitTest(t, noUp, "config", "user.email", "test@workdeck.local")
	runGitTest(t, noUp, "add", "workdeck.version")
	runGitTest(t, noUp, "commit", "-m", "init local only")
	resNoUpAny, err := Dispatch(noUp, noUp, Input{Action: "sync", State: "auto-pull"})
	if err != nil {
		t.Fatalf("no-upstream auto-pull failed: %v", err)
	}
	resNoUp := resNoUpAny.(map[string]any)
	if resNoUp["status"] != "skipped_no_upstream" || resNoUp["pulled"] != false {
		t.Fatalf("expected skipped_no_upstream, got %+v", resNoUp)
	}
}

func TestGitSyncCommitSkipsGitignoredAttachments(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)

	if err := os.WriteFile(filepath.Join(localA, ".gitignore"), []byte("aimake-preview/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ignoredDir := filepath.Join(localA, "attachments", "aimake-preview")
	if err := os.MkdirAll(ignoredDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ignoredDir, "index.html"), []byte("<html>preview</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localA, "attachments", "valid.png"), []byte("png"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "Gitignore-safe sync todo", Body: "must skip ignored attachment dirs"},
	}); err != nil {
		t.Fatal(err)
	}

	resAny, err := gitSync(localA, "commit")
	if err != nil {
		t.Fatalf("sync commit failed with gitignored attachment subdir: %v", err)
	}
	res := resAny.(map[string]any)
	if !res["committed"].(bool) {
		t.Fatalf("expected committed=true, got %+v", res)
	}
	tracked := runGitTest(t, localA, "ls-files")
	if !strings.Contains(tracked, "attachments/valid.png") {
		t.Fatalf("expected attachments/valid.png to be tracked: %s", tracked)
	}
	if strings.Contains(tracked, "aimake-preview") {
		t.Fatalf("gitignored attachments/aimake-preview must not be tracked: %s", tracked)
	}
}
