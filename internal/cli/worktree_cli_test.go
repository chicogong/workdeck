package cli

import (
	"strings"
	"testing"
)

func TestWorktreeCLISubcommandGuard(t *testing.T) {
	err := Run([]string{"worktree", "create"})
	if err == nil {
		t.Fatalf("expected error for unsupported worktree subcommand")
	}
	if !strings.Contains(err.Error(), "仅支持 status 与 prune") {
		t.Fatalf("unexpected error message: %v", err)
	}
}
