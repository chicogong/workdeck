package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitSyncHooksInstallStatusRemove(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")

	git := newGitRunner(context.Background(), dir)

	// Initially not installed.
	st, err := gitSyncHooksStatus(dir, git)
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}
	if st["installed"] != false {
		t.Fatalf("expected installed=false, got %v", st["installed"])
	}

	// Install managed post-commit hook.
	res, err := gitSyncHooksInstall(dir, git)
	if err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if res["installed"] != true || res["managed"] != true {
		t.Fatalf("expected installed=true managed=true, got %#v", res)
	}
	hookPath := res["hook_path"].(string)
	info, err := os.Stat(hookPath)
	if err != nil {
		t.Fatalf("hook file missing: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable hook, got mode %v", info.Mode())
	}
	content, _ := os.ReadFile(hookPath)
	if !strings.Contains(string(content), "WORKDECK_SKIP_POST_COMMIT") {
		t.Fatalf("hook missing anti-recursion guard")
	}

	// Remove managed hook.
	rem, err := gitSyncHooksRemove(dir, git)
	if err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if rem["removed"] != true {
		t.Fatalf("expected removed=true, got %#v", rem)
	}

	// Refuse to overwrite or remove unmanaged custom hook.
	customHook := filepath.Join(dir, ".git", "hooks", "post-commit")
	if err := os.WriteFile(customHook, []byte("#!/bin/sh\necho custom\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitSyncHooksInstall(dir, git); err == nil {
		t.Fatalf("expected error refusing to overwrite custom hook")
	}
	if _, err := gitSyncHooksRemove(dir, git); err == nil {
		t.Fatalf("expected error refusing to remove custom hook")
	}
}
