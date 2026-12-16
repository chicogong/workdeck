package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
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
	for _, want := range []string{"[查看]", "[记录与编辑]", "[任务流转]", "[工作区与服务]", "reclaim", "version", "只查看可领队列，不领取", "直接领取下一条任务", "verify TASK", "--ready", "--id-only"} {
		if !strings.Contains(usage, want) {
			t.Fatalf("usage missing expected guidance %q", want)
		}
	}
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	runErr := fn()
	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}

func TestRunTaskAddReadyAndIDOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	out, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "一步直出 ready 任务",
			"--body", "验证 --ready 与 --id-only",
			"--criterion", "直接处于 ready 状态",
			"--priority", "P1",
			"--actor", "gemini",
			"--ready",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("task add --ready --id-only failed: %v", err)
	}
	taskID := strings.TrimSpace(out)
	if !strings.HasPrefix(taskID, "TASK-") || strings.Contains(taskID, "\n") || strings.Contains(taskID, "{") {
		t.Fatalf("expected single TASK ID line, got %q", out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "tasks", taskID+".md"))
	if err != nil {
		t.Fatalf("read task file failed: %v", err)
	}
	if !strings.Contains(string(raw), "state: ready") {
		t.Fatalf("expected task state ready, got:\n%s", string(raw))
	}

	// Suggestion adopt --target task --ready --id-only should also create a ready task.
	ideaOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "add", "--body", "建议转 ready 任务", "--product", "workdeck", "--id-only"})
	})
	if err != nil {
		t.Fatalf("suggestion add --id-only failed: %v", err)
	}
	ideaID := strings.TrimSpace(ideaOut)
	if !strings.HasPrefix(ideaID, "IDEA-") {
		t.Fatalf("expected IDEA ID, got %q", ideaOut)
	}
	adoptedOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "adopt", ideaID, "--target", "task", "--ready", "--id-only", "--actor", "gemini"})
	})
	if err != nil {
		t.Fatalf("suggestion adopt --ready --id-only failed: %v", err)
	}
	adoptedID := strings.TrimSpace(adoptedOut)
	if !strings.HasPrefix(adoptedID, "TASK-") {
		t.Fatalf("expected adopted TASK ID, got %q", adoptedOut)
	}
	adoptedRaw, err := os.ReadFile(filepath.Join(dir, "tasks", adoptedID+".md"))
	if err != nil {
		t.Fatalf("read adopted task failed: %v", err)
	}
	if !strings.Contains(string(adoptedRaw), "state: ready") {
		t.Fatalf("expected adopted task state ready, got:\n%s", string(adoptedRaw))
	}

	// --id-only on a list output must fail cleanly.
	if err := Run([]string{"--dir", dir, "task", "list", "--id-only"}); err == nil || !strings.Contains(err.Error(), "单一记录编号") {
		t.Fatalf("expected error for list --id-only, got %v", err)
	}
}

func TestRunDocAbsolutePathNormalization(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--catalog-root", root, "--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// 1. Absolute path inside catalog root normalizes to catalog-relative path.
	catalogDoc := filepath.Join(root, "products", "demo", "README.md")
	out1, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "todo", "add", "--body", "目录内绝对路径", "--doc", catalogDoc, "--id-only"})
	})
	if err != nil {
		t.Fatalf("todo add with catalog abs doc failed: %v", err)
	}
	raw1, err := os.ReadFile(filepath.Join(dir, "todos", strings.TrimSpace(out1)+".md"))
	if err != nil {
		t.Fatalf("read todo1 failed: %v", err)
	}
	if !strings.Contains(string(raw1), "doc: products/demo/README.md") {
		t.Fatalf("expected normalized catalog-relative doc, got:\n%s", string(raw1))
	}

	// 2. Absolute path inside <root>/.workdeck normalizes relative to workspace root so doc reads resolve correctly.
	dataDoc := filepath.Join(dir, "docs", "spec.md")
	out2, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "todo", "add", "--body", "数据目录内绝对路径", "--doc", dataDoc, "--id-only"})
	})
	if err != nil {
		t.Fatalf("todo add with data-dir abs doc failed: %v", err)
	}
	raw2, err := os.ReadFile(filepath.Join(dir, "todos", strings.TrimSpace(out2)+".md"))
	if err != nil {
		t.Fatalf("read todo2 failed: %v", err)
	}
	if !strings.Contains(string(raw2), "doc: .workdeck/docs/spec.md") {
		t.Fatalf("expected normalized workspace-root-relative doc, got:\n%s", string(raw2))
	}

	// 3. Absolute path outside both catalog root and data dir must still be rejected.
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := Run([]string{"--catalog-root", root, "--dir", dir, "todo", "add", "--body", "越界路径", "--doc", outside}); err == nil || !strings.Contains(err.Error(), "工作区内的相对路径") {
		t.Fatalf("expected outside abs path to be rejected, got %v", err)
	}
}

func TestRunValidationHelpVersionAndSupersede(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// version --json
	vOut, err := captureStdout(t, func() error { return Run([]string{"version", "--json"}) })
	if err != nil || !strings.Contains(vOut, `"version"`) {
		t.Fatalf("version --json = %q, err=%v", vOut, err)
	}

	// subcommand --help and help <subcommand>
	hOut, err := captureStdout(t, func() error { return Run([]string{"suggestion", "--help"}) })
	if err != nil || !strings.Contains(hOut, "workdeck suggestion") {
		t.Fatalf("suggestion --help = %q, err=%v", hOut, err)
	}
	hOut2, err := captureStdout(t, func() error { return Run([]string{"help", "suggestion"}) })
	if err != nil || !strings.Contains(hOut2, "workdeck suggestion") {
		t.Fatalf("help suggestion = %q, err=%v", hOut2, err)
	}

	// unknown command must report 未知操作 instead of 找不到记录
	if err := Run([]string{"--dir", dir, "boguscmd"}); err == nil || !strings.Contains(err.Error(), "未知操作") {
		t.Fatalf("expected 未知操作 for boguscmd, got %v", err)
	}

	// empty --body messages are tailored per command
	if err := Run([]string{"--dir", dir, "todo", "add"}); err == nil || !strings.Contains(err.Error(), "待办内容") {
		t.Fatalf("expected 待办内容 error, got %v", err)
	}
	if err := Run([]string{"--dir", dir, "suggestion", "add"}); err == nil || !strings.Contains(err.Error(), "建议内容") {
		t.Fatalf("expected 建议内容 error, got %v", err)
	}

	// invalid enum filter fails fast
	if err := Run([]string{"--dir", dir, "todo", "list", "--state", "nope"}); err == nil || !strings.Contains(err.Error(), "无效") {
		t.Fatalf("expected invalid state error, got %v", err)
	}

	// search without query fails fast
	if err := Run([]string{"--dir", dir, "search"}); err == nil || !strings.Contains(err.Error(), "搜索关键词") {
		t.Fatalf("expected missing query error, got %v", err)
	}

	// ready on TODO gives a clear guidance error
	todoOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "todo", "add", "--body", "测试待办", "--id-only"})
	})
	if err != nil {
		t.Fatalf("todo add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "ready", strings.TrimSpace(todoOut), "--actor", "gemini"}); err == nil || !strings.Contains(err.Error(), "待办（TODO）不支持 ready 操作") {
		t.Fatalf("expected clear TODO ready error, got %v", err)
	}

	// Dispatch action alias parity (HTTP /api uses Dispatch directly)
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "suggestion.list"}); err != nil {
		t.Fatalf("Dispatch(suggestion.list) failed: %v", err)
	}
	if _, err := workspace.Dispatch(dir, dir, workspace.Input{Action: "idea.list"}); err != nil {
		t.Fatalf("Dispatch(idea.list) failed: %v", err)
	}

	// task supersede OLD --by NEW closes a doing task owned by another actor
	oldOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "add", "--title", "旧任务", "--body", "旧需求", "--criterion", "验收项", "--ready", "--id-only", "--actor", "gemini"})
	})
	if err != nil {
		t.Fatalf("add old task failed: %v", err)
	}
	oldID := strings.TrimSpace(oldOut)
	if err := Run([]string{"--dir", dir, "claim", oldID, "--actor", "qingzhou"}); err != nil {
		t.Fatalf("claim old task failed: %v", err)
	}
	newOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "add", "--title", "新替代任务", "--body", "新需求", "--criterion", "新验收项", "--ready", "--id-only", "--actor", "gemini"})
	})
	if err != nil {
		t.Fatalf("add new task failed: %v", err)
	}
	newID := strings.TrimSpace(newOut)
	if err := Run([]string{"--dir", dir, "task", "supersede", oldID, "--by", newID, "--actor", "gemini", "--note", "已由新卡接管"}); err != nil {
		t.Fatalf("task supersede failed: %v", err)
	}
	rawOld, err := os.ReadFile(filepath.Join(dir, "tasks", oldID+".md"))
	if err != nil {
		t.Fatalf("read superseded task failed: %v", err)
	}
	for _, want := range []string{"state: done", "superseded_by: " + newID, "action: supersede", "- [x] 验收项"} {
		if !strings.Contains(string(rawOld), want) {
			t.Fatalf("superseded task missing %q:\n%s", want, string(rawOld))
		}
	}
}

func TestRunGlobalFlagsBeforeVersionHelpAndSupersedeGuards(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// 1. Global flags before version / --version / help / --help
	if vOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "version"}) }); err != nil || strings.TrimSpace(vOut) == "" {
		t.Fatalf("--dir version = %q, err=%v", vOut, err)
	}
	if vOut, err := captureStdout(t, func() error { return Run([]string{"--json", "version"}) }); err != nil || !strings.Contains(vOut, `"version"`) {
		t.Fatalf("--json version = %q, err=%v", vOut, err)
	}
	if vOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "--json", "version"}) }); err != nil || !strings.Contains(vOut, `"version"`) {
		t.Fatalf("--dir --json version = %q, err=%v", vOut, err)
	}
	if hOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "help"}) }); err != nil || !strings.Contains(hOut, "WorkDeck") {
		t.Fatalf("--dir help = %q, err=%v", hOut, err)
	}
	if hOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "suggestion", "--help"}) }); err != nil || !strings.Contains(hOut, "WorkDeck · suggestion 用法") {
		t.Fatalf("--dir suggestion --help = %q, err=%v", hOut, err)
	}
	if hOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "help", "suggestion"}) }); err != nil || !strings.Contains(hOut, "WorkDeck · suggestion 用法") {
		t.Fatalf("--dir help suggestion = %q, err=%v", hOut, err)
	}

	// 2. task supersede without old task ID gives clear guidance
	if err := Run([]string{"--dir", dir, "task", "supersede", "--by", "TASK-0000000000000001", "--actor", "gemini"}); err == nil || !strings.Contains(err.Error(), "旧任务编号") {
		t.Fatalf("expected clear missing old task ID error, got %v", err)
	}

	// 3. task supersede must reject a replacement task that is already done (prevents mutual supersede)
	aOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "add", "--title", "任务A", "--body", "A", "--criterion", "完成", "--ready", "--id-only", "--actor", "gemini"})
	})
	if err != nil {
		t.Fatalf("add task A failed: %v", err)
	}
	bOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "add", "--title", "任务B", "--body", "B", "--criterion", "完成", "--ready", "--id-only", "--actor", "gemini"})
	})
	if err != nil {
		t.Fatalf("add task B failed: %v", err)
	}
	aID, bID := strings.TrimSpace(aOut), strings.TrimSpace(bOut)
	if err := Run([]string{"--dir", dir, "task", "supersede", aID, "--by", bID, "--actor", "gemini"}); err != nil {
		t.Fatalf("supersede A by B failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "task", "supersede", bID, "--by", aID, "--actor", "gemini"}); err == nil || !strings.Contains(err.Error(), "已完结") {
		t.Fatalf("expected error superseding B by done task A, got %v", err)
	}
}
