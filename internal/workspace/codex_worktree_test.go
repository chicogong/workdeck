package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCodexWorktreeIsolation(t *testing.T) {
	state := t.TempDir()
	t.Setenv("WORKDECK_WORKER_STATE_DIR", state)
	repo := t.TempDir()
	git := newGitRunner(context.Background(), repo)
	for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.email=test@example.com", "-c", "user.name=Test", "commit", "--allow-empty", "-m", "base"}, {"remote", "add", "origin", repo}} {
		if _, err := git(args...); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := json.Marshal(map[string]map[string]string{"dev": {"workdeck": repo}})
	if err := os.WriteFile(filepath.Join(state, "codex-repos.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	task := Record{ID: "TASK-0123456789abcdef", Product: "workdeck"}
	if _, err := codexWorktree("other", task); err == nil {
		t.Fatal("unregistered actor allowed")
	}
	if _, err := codexWorktree("dev", Record{ID: task.ID, Product: repo}); err == nil {
		t.Fatal("arbitrary path allowed")
	}
	tree, err := codexWorktree("dev", task)
	if err != nil {
		t.Fatal(err)
	}
	defer git("worktree", "remove", tree)
	if tree == repo {
		t.Fatal("primary checkout reused")
	}
	branch, err := newGitRunner(context.Background(), tree)("branch", "--show-current")
	if err != nil || branch != "fix/"+filepath.Base(tree) {
		t.Fatal(branch, err)
	}
}
