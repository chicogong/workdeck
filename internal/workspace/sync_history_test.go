package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitSyncHistoryParsesStructuredAndLegacyCommits(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Chico Gong",
			"GIT_AUTHOR_EMAIL=chico@example.com",
			"GIT_COMMITTER_NAME=Chico Gong",
			"GIT_COMMITTER_EMAIL=chico@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("remote", "add", "origin", "https://github.com/chicogong/workdeck-workspace-template")

	// 1) Legacy commit touching a task file.
	taskDir := filepath.Join(dir, "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	taskBody := "---\nid: TASK-legacy123\ntitle: 修复导出超时问题\nproduct: aimake-studio\nassignee: agy\n---\n"
	if err := os.WriteFile(filepath.Join(taskDir, "TASK-legacy123.md"), []byte(taskBody), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "sync: update 1 task")

	// 2) Structured commit with WorkDeck-* trailers.
	todoDir := filepath.Join(dir, "todos")
	if err := os.MkdirAll(todoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(todoDir, "TODO-struct456.md"), []byte("---\nid: TODO-struct456\ntitle: 上线独立提交历史\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	structuredMsg := "feat(workdeck): accept TODO-struct456 - 上线独立提交历史\n\nOutcome:\n- 完成三栏独立提交历史视图与防误触 Split Pill\n\nOpen: workdeck://record/TODO-struct456\n\nWorkDeck-Record: TODO-struct456\nWorkDeck-Product: workdeck\nWorkDeck-Action: accept\nWorkDeck-Actor: gemini\nCo-Authored-By: Gemini <gemini@agents.workdeck.local>"
	runGit("commit", "-m", structuredMsg)

	git := newGitRunner(context.Background(), dir)
	resp, err := gitSyncHistory(dir, git)
	if err != nil {
		t.Fatalf("gitSyncHistory failed: %v", err)
	}
	if resp.GitHubOwner != "chicogong" {
		t.Fatalf("expected github_owner=chicogong, got %q", resp.GitHubOwner)
	}
	if resp.TotalCommits != 2 || resp.StructuredCount != 1 || resp.LegacyCount != 1 {
		t.Fatalf("unexpected counts: total=%d structured=%d legacy=%d", resp.TotalCommits, resp.StructuredCount, resp.LegacyCount)
	}
	newest := resp.Commits[0]
	if !newest.Structured || newest.Actor != "gemini" || newest.Product != "workdeck" || len(newest.Outcome) != 1 {
		t.Fatalf("unexpected structured commit: %#v", newest)
	}
	legacy := resp.Commits[1]
	if legacy.Structured || legacy.Actor != "agy" || legacy.Product != "aimake-studio" || legacy.DisplayTitle != "修复导出超时问题" {
		t.Fatalf("expected enriched legacy commit, got %#v", legacy)
	}
}

func TestGitSyncHistoryBulkLegacyCommitSummary(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Chico Gong",
			"GIT_AUTHOR_EMAIL=chico@example.com",
			"GIT_COMMITTER_NAME=Chico Gong",
			"GIT_COMMITTER_EMAIL=chico@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")

	for _, rel := range []string{
		"inbox/IDEA-a1.md",
		"inbox/IDEA-a2.md",
		"inbox/IDEA-a3.md",
		"tasks/TASK-b1.md",
		"tasks/TASK-b2.md",
	} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("---\ntitle: item\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", ".")
	runGit("commit", "-m", "sync: bulk import")

	git := newGitRunner(context.Background(), dir)
	resp, err := gitSyncHistory(dir, git)
	if err != nil {
		t.Fatalf("gitSyncHistory failed: %v", err)
	}
	if len(resp.Commits) != 1 {
		t.Fatalf("expected 1 commit, got %d", len(resp.Commits))
	}
	want := "批量同步 5 条记录（inbox 3 · tasks 2）"
	if resp.Commits[0].DisplayTitle != want {
		t.Fatalf("expected %q, got %q", want, resp.Commits[0].DisplayTitle)
	}
}
