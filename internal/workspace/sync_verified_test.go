package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifiedSendConditions(t *testing.T) {
	bare, a, b := setupGitSyncPair(t)
	git := newGitRunner(context.Background(), a)
	newCommit := func() (string, string) {
		t.Helper()
		if _, err := Dispatch(a, a, Input{Action: "todo.add", Proposal: Proposal{Title: "test", Body: "data"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := gitSync(a, "commit"); err != nil {
			t.Fatal(err)
		}
		head := runGitTest(t, a, "rev-parse", "HEAD")
		target, err := upstreamTarget(git)
		if err != nil {
			t.Fatal(err)
		}
		return head, target.token(head)
	}
	sha, ticket := newCommit()
	if _, err := gitSync(a, "auto-pull"); err != nil {
		t.Fatal(err)
	}
	if st := gitSyncStatus(a); st.LastChecked == "" || st.Ahead != 1 {
		t.Fatal(st)
	}
	if _, err := sendAuthorized(a, git, sha, ticket); err != nil {
		t.Fatal(err)
	}
	if runGitTest(t, bare, "rev-parse", "main") != sha {
		t.Fatal("missing commit")
	}
	runGitTest(t, b, "fetch")
	if st := gitSyncStatus(b); st.Behind != 1 || !st.RecommendSync {
		t.Fatal(st)
	}
	if _, err := gitSyncAutoPullTwoPhase(b); err != nil {
		t.Fatal(err)
	}
	if runGitTest(t, b, "rev-parse", "HEAD") != sha {
		t.Fatal("peer did not receive")
	}
	base := sha
	sha, ticket = newCommit()
	path := filepath.Join(a, "scratch")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, a, "add", "scratch")
	if _, err := sendAuthorized(a, git, sha, ticket); err == nil {
		t.Fatal("staged scratch ignored")
	}
	runGitTest(t, a, "restore", "--staged", "scratch")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := sendAuthorized(a, git, sha, "old"); err == nil {
		t.Fatal("changed target")
	}
	other, next := newCommit()
	if _, err := sendAuthorized(a, git, sha, ticket); err == nil {
		t.Fatal("stale HEAD sent")
	}
	if _, err := sendAuthorized(a, git, other, next); err == nil {
		t.Fatal("unapproved ancestors sent")
	}
	if runGitTest(t, bare, "rev-parse", "main") != base {
		t.Fatal("unexpected push")
	}
}

func TestPreviewAndHookSelection(t *testing.T) {
	_, dir, _ := setupGitSyncPair(t)
	git := newGitRunner(context.Background(), dir)
	runGitTest(t, dir, "config", "core.hooksPath", ".github/hooks")
	st, err := gitSyncHooksStatus(dir, git)
	if err != nil || !strings.Contains(st["hook_path"].(string), ".github/hooks/") {
		t.Fatal(st, err)
	}
	if _, err := gitSyncHooksInstall(dir, git); err == nil {
		t.Fatal("shared hook path modified")
	}
	path := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := previewSync(dir, git)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSyncInput(dir, Input{State: "auto", Ticket: preview.Token}); err == nil {
		t.Fatal("same-file edit after preview sent")
	}
	if _, err := gitSync(dir, "auto"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.txt"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, dir, "add", "private.txt")
	runGitTest(t, dir, "commit", "-m", "local only")
	head := runGitTest(t, dir, "rev-parse", "HEAD")
	target, err := upstreamTarget(git)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sendAuthorized(dir, git, head, target.token(head)); err == nil {
		t.Fatal("non-protocol file sent")
	}
}

func TestLegacyPrePushAndConcurrentRemote(t *testing.T) {
	bare, a, b := setupGitSyncPair(t)
	git := newGitRunner(context.Background(), a)
	old := filepath.Join(a, ".git", "hooks", "pre-push")
	if err := os.WriteFile(old, []byte(`#!/bin/sh
workdeck --dir "$repo_root" brief >/dev/null
`), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(a, a, Input{Action: "todo.add", Proposal: Proposal{Body: "local"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(a, "auto"); err == nil || !strings.Contains(err.Error(), "pre-push") {
		t.Fatal("legacy push was not stopped", err)
	}
	if runGitTest(t, a, "diff", "--cached", "--name-only") != "" {
		t.Fatal("changed user's index")
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(a, "commit"); err != nil {
		t.Fatal(err)
	}
	head := runGitTest(t, a, "rev-parse", "HEAD")
	target, err := upstreamTarget(git)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(b, b, Input{Action: "todo.add", Proposal: Proposal{Body: "peer"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(b, "auto"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSyncInput(a, Input{State: "send", Commit: head, Ticket: target.token(head)}); err == nil {
		t.Fatal("remote changed during delay")
	}
	if runGitTest(t, bare, "rev-parse", "main") != runGitTest(t, b, "rev-parse", "HEAD") {
		t.Fatal("peer changed")
	}
	st := gitSyncStatus(a)
	if st.LastPushError == "" || !st.CheckFailed || st.Ahead != 1 {
		t.Fatal(st)
	}
}

func TestSyncAllowsRootWorkspaceYAML(t *testing.T) {
	if !syncDataPath("workspace.yaml") {
		t.Fatal("expected syncDataPath to allow root workspace.yaml")
	}
	if syncDataPath("workspace.yaml/nested") {
		t.Fatal("expected syncDataPath to reject nested path under workspace.yaml")
	}
	if !(workspacePolicy{Data: []string{"tasks", "workspace.yaml"}}).allows("workspace.yaml") {
		t.Fatal("expected policy including workspace.yaml to allow it")
	}
	if (workspacePolicy{Data: []string{"tasks"}}).allows("workspace.yaml") {
		t.Fatal("expected policy excluding workspace.yaml to reject it")
	}

	bare, a, b := setupGitSyncPair(t)
	if err := os.WriteFile(filepath.Join(a, "workspace.yaml"), []byte("version: 1\ngroups: []\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(a, "auto"); err != nil {
		t.Fatalf("gitSync auto failed for workspace.yaml: %v", err)
	}
	if _, err := gitSync(b, "auto"); err != nil {
		t.Fatalf("peer gitSync auto failed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(b, "workspace.yaml")); err != nil || !strings.Contains(string(got), "version: 1") {
		t.Fatalf("expected peer to receive workspace.yaml, err=%v content=%q", err, string(got))
	}
	if files := runGitTest(t, bare, "ls-tree", "-r", "--name-only", "main"); !strings.Contains(files, "workspace.yaml") {
		t.Fatalf("expected bare repo main to track workspace.yaml, got: %s", files)
	}
}
