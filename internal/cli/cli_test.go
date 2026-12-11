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

func TestRunUnifiedAliasesAndIdeaTodoEdit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	// Space-separated object + verb commands must work seamlessly alongside legacy names.
	if err := Run([]string{"--dir", dir, "todo", "add", "--title", "统一命令测试", "--body", "初始待办正文", "--priority", "P1"}); err != nil {
		t.Fatalf("todo add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "todo", "list", "--priority", "P1"}); err != nil {
		t.Fatalf("todo list failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "idea", "add", "--title", "灵感测试", "--body", "原始灵感内容"}); err != nil {
		t.Fatalf("idea add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "idea", "list"}); err != nil {
		t.Fatalf("idea list failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "task", "add", "--title", "正式任务测试", "--body", "验证别名", "--criterion", "测试通过", "--priority", "P2"}); err != nil {
		t.Fatalf("task add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "task", "list"}); err != nil {
		t.Fatalf("task list failed: %v", err)
	}

	// Verify idea update/append and todo append via workspace store.
	entries, err := os.ReadDir(dir + "/inbox")
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 idea in inbox, got %v (err=%v)", len(entries), err)
	}
	ideaID := strings.TrimSuffix(entries[0].Name(), ".md")
	if err := Run([]string{"--dir", dir, "idea", "update", ideaID, "--title", "灵感已改名", "--body", "修改后的灵感正文"}); err != nil {
		t.Fatalf("idea update failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "idea", "append", ideaID, "--body", "补充段落"}); err != nil {
		t.Fatalf("idea append failed: %v", err)
	}
	rawIdea, err := os.ReadFile(dir + "/inbox/" + entries[0].Name())
	if err != nil {
		t.Fatalf("read idea file failed: %v", err)
	}
	if !strings.Contains(string(rawIdea), "修改后的灵感正文\n\n补充段落") {
		t.Fatalf("idea body did not update/append as expected:\n%s", string(rawIdea))
	}

	todoEntries, err := os.ReadDir(dir + "/todos")
	if err != nil || len(todoEntries) != 1 {
		t.Fatalf("expected 1 todo in todos, got %v (err=%v)", len(todoEntries), err)
	}
	todoID := strings.TrimSuffix(todoEntries[0].Name(), ".md")
	if err := Run([]string{"--dir", dir, "todo", "append", todoID, "--body", "追加验收说明"}); err != nil {
		t.Fatalf("todo append failed: %v", err)
	}
	rawTodo, err := os.ReadFile(dir + "/todos/" + todoEntries[0].Name())
	if err != nil {
		t.Fatalf("read todo file failed: %v", err)
	}
	if !strings.Contains(string(rawTodo), "初始待办正文\n\n追加验收说明") {
		t.Fatalf("todo body did not append as expected:\n%s", string(rawTodo))
	}

	// Verify grouped usage text documents reclaim, version, next vs poll, and verify alias.
	for _, want := range []string{"[查看]", "[记录与编辑]", "[任务流转]", "[工作区与服务]", "reclaim", "version", "只查看可领队列，不领取", "直接领取下一条任务", "verify TASK"} {
		if !strings.Contains(usage, want) {
			t.Fatalf("usage missing expected guidance %q", want)
		}
	}
}
