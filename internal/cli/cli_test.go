package cli

import (
	"os"
	"strings"
	"testing"
)

func TestRunVersionAndHelp(t *testing.T) {
	if err := Run([]string{"--version"}); err != nil {
		t.Fatalf("unexpected error for --version: %v", err)
	}
	if err := Run([]string{"help"}); err != nil {
		t.Fatalf("unexpected error for help: %v", err)
	}
}

func TestRunFlagValidation(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "unknown flag", args: []string{"list", "--bogus", "1"}, want: "未知参数"},
		{name: "missing value", args: []string{"todo.add", "--body"}, want: "缺少值"},
		{name: "invalid index", args: []string{"check", "TASK-1", "--index", "0"}, want: "需要正整数"},
		{name: "invalid revision", args: []string{"todo.set", "TODO-1", "--revision", "abc"}, want: "需要正整数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run(%v) error = %v, want substring %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestRunInitAndTodoLifecycle(t *testing.T) {
	dir := t.TempDir()
	// Ensure Run uses isolated dir via --dir rather than user WORKDECK_HOME.
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "todo.add", "--body", "CLI smoke test", "--priority", "P1", "--product", "workdeck"}); err != nil {
		t.Fatalf("todo.add failed: %v", err)
	}
	if _, err := os.Stat(dir + "/todos"); err != nil {
		t.Fatalf("expected todos directory in %s: %v", dir, err)
	}
}
