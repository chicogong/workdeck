package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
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
	if err := Run([]string{"--dir", dir, "todo", "append", todoID, "--body", "追加验收说明", "--actor", "gemini", "--note", "补充验收"}); err != nil {
		t.Fatalf("todo append failed: %v", err)
	}
	rawTodo, err := os.ReadFile(dir + "/todos/" + todoEntries[0].Name())
	if err != nil {
		t.Fatalf("read todo file failed: %v", err)
	}
	if !strings.Contains(string(rawTodo), "初始待办正文\n\n追加验收说明") {
		t.Fatalf("todo body did not append as expected:\n%s", string(rawTodo))
	}
	if !strings.Contains(string(rawTodo), "gemini") || !strings.Contains(string(rawTodo), "补充验收") {
		t.Fatalf("todo append history did not record actor/note:\n%s", string(rawTodo))
	}

	// Verify grouped usage text documents reclaim, version, next vs poll, verify alias, and --actor on edit/append commands.
	for _, want := range []string{
		"[查看]", "[记录与编辑]", "[任务流转]", "[工作区与服务]",
		"reclaim", "version", "只查看可领队列，不领取", "直接领取下一条任务", "verify TASK", "--ready", "--id-only",
		"todo append TODO --body 追加内容 [--note 说明] [--actor 来源]",
		"todo set TODO --state completed|todo|canceled [--note 说明] [--actor 来源]",
		"todo update TODO [--title 标题] [--body 正文] [--priority P1] [--product 产品] [--tags a,b | --add-tag x | --remove-tag y] [--note 说明] [--actor 来源]",
		"task update TASK [--priority P1] [--assignee NAME] [--tags a,b | --add-tag x | --remove-tag y] [--verify|--no-verify] [--suggested-harness H] --actor human",
		"[--tag TAG]",
		"idea append IDEA --body 追加内容 [--note 说明] [--actor 来源]",
	} {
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
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()
	runErr := fn()
	_ = w.Close()
	<-done
	_ = r.Close()
	return buf.String(), runErr
}

func captureStderr(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe stderr: %v", err)
	}
	os.Stderr = w
	defer func() { os.Stderr = orig }()
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()
	runErr := fn()
	_ = w.Close()
	<-done
	_ = r.Close()
	return buf.String(), runErr
}

func TestMetadataWarningsToStderr(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// 1. task add with [P1] in title but omitted --priority and --product should warn on stderr without polluting --id-only stdout.
	var stderr string
	stdout, err := captureStdout(t, func() error {
		var runErr error
		stderr, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "task", "add",
				"--title", "[P1][demo] 测试预警",
				"--body", "验证 stderr warning",
				"--criterion", "返回单行 ID",
				"--id-only",
			})
		})
		return runErr
	})
	if err != nil {
		t.Fatalf("task add failed: %v", err)
	}
	if id := strings.TrimSpace(stdout); !strings.HasPrefix(id, "TASK-") || strings.Contains(id, "\n") {
		t.Fatalf("stdout polluted: %q", stdout)
	}
	if !strings.Contains(stderr, "[P1]") || !strings.Contains(stderr, "未指定 --product") {
		t.Fatalf("expected priority and product warnings on stderr, got %q", stderr)
	}

	// 2. todo add with explicit --priority disagreeing with title prefix should warn.
	_, err = captureStdout(t, func() error {
		var runErr error
		stderr, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "todo", "add",
				"--title", "[P1][demo] 优先级不一致",
				"--priority", "P2",
				"--product", "demo",
				"--body", "验证不一致提示",
				"--json",
			})
		})
		return runErr
	})
	if err != nil {
		t.Fatalf("todo add failed: %v", err)
	}
	if !strings.Contains(stderr, "[P1]") || !strings.Contains(stderr, "P2") {
		t.Fatalf("expected mismatch warning on stderr, got %q", stderr)
	}

	// 3. Clean todo add with matching priority and product should emit no warnings.
	_, err = captureStdout(t, func() error {
		var runErr error
		stderr, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "todo", "add",
				"--title", "[P2][demo] 正常待办",
				"--priority", "P2",
				"--product", "demo",
				"--body", "正常无警告",
			})
		})
		return runErr
	})
	if err != nil {
		t.Fatalf("clean todo add failed: %v", err)
	}
	if strings.TrimSpace(stderr) != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
}

func TestLogsAndStatsCLI(t *testing.T) {
	dir := t.TempDir()
	logsDir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	t.Setenv("WORKDECK_LOGS_DIR", logsDir)
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "com.aimake.workdeck.tick.log"), []byte("tick ok\n"), 0600); err != nil {
		t.Fatal(err)
	}
	logsOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "logs", "--source", "tick", "--tail", "5", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("logs md failed: %v", err)
	}
	if !strings.Contains(logsOut, "tick ok") {
		t.Fatalf("expected tick ok in logs output, got %q", logsOut)
	}
	statsOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "stats", "--days", "7", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("stats md failed: %v", err)
	}
	if !strings.Contains(statsOut, "# WorkDeck Stats (7d") {
		t.Fatalf("unexpected stats output: %q", statsOut)
	}
}

func TestTaskTagsAndProductCaseWarningCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// Create canonical lowercase product task.
	taskOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "Task tags smoke",
			"--body", "verify tags on task",
			"--criterion", "tags persist",
			"--product", "workdeck",
			"--priority", "P2",
			"--actor", "agy",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("task add failed: %v", err)
	}
	taskID := strings.TrimSpace(taskOut)

	// Add/remove tags via task update, then filter via task list --tag.
	if err := Run([]string{"--dir", dir, "task", "update", taskID, "--add-tag", "defer", "--add-tag", "needs-review", "--actor", "agy"}); err != nil {
		t.Fatalf("task update --add-tag failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "task", "update", taskID, "--remove-tag", "defer", "--actor", "agy"}); err != nil {
		t.Fatalf("task update --remove-tag failed: %v", err)
	}
	listOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--tag", "needs-review", "--json"})
	})
	if err != nil {
		t.Fatalf("task list --tag failed: %v", err)
	}
	if !strings.Contains(listOut, taskID) {
		t.Fatalf("expected %s in filtered list, got %s", taskID, listOut)
	}
	emptyOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--tag", "defer", "--json"})
	})
	if err != nil {
		t.Fatalf("task list --tag defer failed: %v", err)
	}
	if strings.Contains(emptyOut, taskID) {
		t.Fatalf("expected %s removed from tag=defer list, got %s", taskID, emptyOut)
	}

	// Adding a case-variant product ("WorkDeck") should warn on stderr without polluting stdout.
	var stderr string
	stdout, err := captureStdout(t, func() error {
		var runErr error
		stderr, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "todo", "add",
				"--title", "[P2][WorkDeck] 大小写漂移测试",
				"--product", "WorkDeck",
				"--priority", "P2",
				"--body", "verify case warning",
				"--actor", "agy",
				"--id-only",
			})
		})
		return runErr
	})
	if err != nil {
		t.Fatalf("todo add case variant failed: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), "TODO-") {
		t.Fatalf("stdout polluted: %q", stdout)
	}
	if !strings.Contains(stderr, "WorkDeck") || !strings.Contains(stderr, "workdeck") {
		t.Fatalf("expected product case warning on stderr, got %q", stderr)
	}

	// Adding a second canonical "workdeck" makes it the majority spelling (2 vs 1 "WorkDeck");
	// adding a third canonical "workdeck" must NOT falsely warn to switch to the minority typo.
	if _, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "todo", "add",
			"--title", "[P2][workdeck] 规范拼写",
			"--product", "workdeck",
			"--priority", "P2",
			"--body", "canonical majority",
			"--actor", "agy",
			"--id-only",
		})
	}); err != nil {
		t.Fatalf("todo add canonical failed: %v", err)
	}
	var stderrCanon string
	if _, err := captureStdout(t, func() error {
		var runErr error
		stderrCanon, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "todo", "add",
				"--title", "[P2][workdeck] 再加规范拼写",
				"--product", "workdeck",
				"--priority", "P2",
				"--body", "should not warn",
				"--actor", "agy",
				"--id-only",
			})
		})
		return runErr
	}); err != nil {
		t.Fatalf("todo add third canonical failed: %v", err)
	}
	if strings.Contains(stderrCanon, "仅大小写不同") {
		t.Fatalf("unexpected case warning for majority spelling: %q", stderrCanon)
	}
	var stderrTypo string
	if _, err := captureStdout(t, func() error {
		var runErr error
		stderrTypo, runErr = captureStderr(t, func() error {
			return Run([]string{
				"--dir", dir, "todo", "add",
				"--title", "[P2][WORKDECK] 全大写漂移",
				"--product", "WORKDECK",
				"--priority", "P2",
				"--body", "should warn toward workdeck",
				"--actor", "agy",
				"--id-only",
			})
		})
		return runErr
	}); err != nil {
		t.Fatalf("todo add WORKDECK failed: %v", err)
	}
	if !strings.Contains(stderrTypo, `建议统一为 "workdeck"`) {
		t.Fatalf("expected warning toward canonical workdeck, got %q", stderrTypo)
	}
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
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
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

func assertCompactRecordMap(t *testing.T, rec map[string]any) {
	t.Helper()
	allowed := map[string]bool{
		"id": true, "title": true, "state": true, "priority": true, "product": true,
		"owner": true, "kind": true, "suggestion_state": true, "created": true,
		"updated": true, "revision": true, "actor": true, "checks_done": true, "checks_total": true,
	}
	forbidden := []string{"body", "history", "report", "evidence", "steps", "plan", "issues", "checks", "upstream", "source"}
	for _, k := range forbidden {
		if _, exists := rec[k]; exists {
			t.Fatalf("compact record must not contain %q: %v", k, rec)
		}
	}
	for k := range rec {
		if !allowed[k] {
			t.Fatalf("compact record contains unexpected key %q: %v", k, rec)
		}
	}
	for _, req := range []string{"id", "title", "state", "created", "updated", "revision", "checks_done", "checks_total"} {
		if _, exists := rec[req]; !exists {
			t.Fatalf("compact record missing required key %q: %v", req, rec)
		}
	}
}

func TestRunCompactListsBriefAndBackwardCompat(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	longBody := strings.Repeat("这是一段用于模拟真实工程上下文与详细方案说明的长正文内容。", 80)
	longPlan := strings.Repeat("详细实施方案步骤与架构约束说明。", 60)
	longReport := strings.Repeat("交付总结与变更清单详情。", 60)
	longEvidence := strings.Repeat("单元测试与回归验证证据日志。", 60)
	longSteps := strings.Repeat("逐步体验验收说明指南。", 60)

	// 1. Task in verify state (has plan, report, evidence, steps, 2/2 checks done, history)
	verifyIDOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "可验证交付任务",
			"--body", longBody,
			"--criterion", "验收项一",
			"--criterion", "验收项二",
			"--priority", "P0",
			"--product", "workdeck",
			"--review",
			"--ready",
			"--actor", "gemini",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("add verify task failed: %v", err)
	}
	verifyID := strings.TrimSpace(verifyIDOut)
	for _, cmd := range [][]string{
		{"--dir", dir, "claim", verifyID, "--actor", "cursor"},
		{"--dir", dir, "plan", verifyID, "--actor", "cursor", "--note", longPlan},
		{"--dir", dir, "approve", verifyID, "--actor", "human"},
		{"--dir", dir, "claim", verifyID, "--actor", "cursor"},
		{"--dir", dir, "check", verifyID, "--index", "1", "--actor", "cursor"},
		{"--dir", dir, "check", verifyID, "--index", "2", "--actor", "cursor"},
		{"--dir", dir, "report", verifyID, "--actor", "cursor", "--note", longReport, "--evidence", longEvidence, "--steps", longSteps},
	} {
		if err := Run(cmd); err != nil {
			t.Fatalf("command %v failed: %v", cmd, err)
		}
	}

	// 2. Task in doing state with 1/2 checks done
	doingIDOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "进行中任务",
			"--body", longBody,
			"--criterion", "步骤A",
			"--criterion", "步骤B",
			"--priority", "P1",
			"--product", "workdeck",
			"--ready",
			"--actor", "codex",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("add doing task failed: %v", err)
	}
	doingID := strings.TrimSpace(doingIDOut)
	if err := Run([]string{"--dir", dir, "claim", doingID, "--actor", "cursor"}); err != nil {
		t.Fatalf("claim doing task failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "check", doingID, "--index", "1", "--actor", "cursor"}); err != nil {
		t.Fatalf("check doing task failed: %v", err)
	}

	// 3. Ready task (0/2 checks)
	readyIDOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "待领取任务",
			"--body", longBody,
			"--criterion", "条件1",
			"--criterion", "条件2",
			"--priority", "P2",
			"--product", "workdeck",
			"--ready",
			"--actor", "gemini",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("add ready task failed: %v", err)
	}
	readyID := strings.TrimSpace(readyIDOut)

	// 4. Active TODO with long body
	todoIDOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "todo", "add",
			"--title", "精简待办测试",
			"--body", longBody,
			"--priority", "P1",
			"--product", "workdeck",
			"--actor", "cursor",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("add todo failed: %v", err)
	}
	todoID := strings.TrimSpace(todoIDOut)

	// 5. Idea and suggestion with long body
	if err := Run([]string{"--dir", dir, "idea", "add", "--title", "普通灵感", "--body", longBody, "--product", "workdeck", "--actor", "human"}); err != nil {
		t.Fatalf("add idea failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "suggestion", "add", "--title", "待审建议", "--body", longBody, "--product", "workdeck", "--actor", "gemini"}); err != nil {
		t.Fatalf("add suggestion failed: %v", err)
	}

	// Check list commands: task list, list, todo list, idea list, suggestion list, ready
	listCmds := []struct {
		name      string
		fullArgs  []string
		shortArgs []string
		wantMin   int
	}{
		{"task list", []string{"--dir", dir, "task", "list"}, []string{"--dir", dir, "task", "list", "--compact"}, 3},
		{"list alias", []string{"--dir", dir, "list"}, []string{"--dir", dir, "list", "--compact"}, 3},
		{"todo list", []string{"--dir", dir, "todo", "list"}, []string{"--dir", dir, "todo", "list", "--compact"}, 1},
		{"idea list", []string{"--dir", dir, "idea", "list"}, []string{"--dir", dir, "idea", "list", "--compact"}, 2},
		{"suggestion list", []string{"--dir", dir, "suggestion", "list"}, []string{"--dir", dir, "suggestion", "list", "--compact"}, 1},
		{"ready", []string{"--dir", dir, "ready"}, []string{"--dir", dir, "ready", "--compact"}, 2},
	}

	for _, tc := range listCmds {
		t.Run(tc.name, func(t *testing.T) {
			fullOut, err := captureStdout(t, func() error { return Run(tc.fullArgs) })
			if err != nil {
				t.Fatalf("%s full failed: %v", tc.name, err)
			}
			compactOut, err := captureStdout(t, func() error { return Run(tc.shortArgs) })
			if err != nil {
				t.Fatalf("%s compact failed: %v", tc.name, err)
			}
			if len(compactOut) >= len(fullOut)/2 {
				t.Fatalf("%s expected compact (%d bytes) to be <50%% of full (%d bytes)", tc.name, len(compactOut), len(fullOut))
			}

			var fullRecs []map[string]any
			if err := json.Unmarshal([]byte(fullOut), &fullRecs); err != nil {
				t.Fatalf("%s full unmarshal failed: %v", tc.name, err)
			}
			var compactRecs []map[string]any
			if err := json.Unmarshal([]byte(compactOut), &compactRecs); err != nil {
				t.Fatalf("%s compact unmarshal failed: %v", tc.name, err)
			}
			if len(compactRecs) < tc.wantMin || len(compactRecs) != len(fullRecs) {
				t.Fatalf("%s record count mismatch: full=%d compact=%d wantMin=%d", tc.name, len(fullRecs), len(compactRecs), tc.wantMin)
			}
			// Verify backward compatibility on full output: body & history remain present
			for _, rec := range fullRecs {
				if body, _ := rec["body"].(string); body == "" {
					t.Fatalf("%s full output lost body: %v", tc.name, rec)
				}
				if _, hasHist := rec["history"]; !hasHist {
					t.Fatalf("%s full output lost history: %v", tc.name, rec)
				}
			}
			// Verify exact compact schema
			for _, rec := range compactRecs {
				assertCompactRecordMap(t, rec)
			}
		})
	}

	// Verify exact field values on task list --compact (actor, owner, checks_done, checks_total)
	taskCompactRaw, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--compact"})
	})
	if err != nil {
		t.Fatalf("task list --compact failed: %v", err)
	}
	var taskCompact []workspace.CompactRecord
	if err := json.Unmarshal([]byte(taskCompactRaw), &taskCompact); err != nil {
		t.Fatalf("unmarshal compact tasks failed: %v", err)
	}
	byID := map[string]workspace.CompactRecord{}
	for _, r := range taskCompact {
		byID[r.ID] = r
	}
	if r := byID[verifyID]; r.Actor != "gemini" || r.ChecksDone != 2 || r.ChecksTotal != 2 || r.State != "verify" || r.Priority != "P0" {
		t.Fatalf("unexpected compact verify task: %+v", r)
	}
	if r := byID[doingID]; r.Actor != "codex" || r.Owner != "cursor" || r.ChecksDone != 1 || r.ChecksTotal != 2 || r.State != "doing" {
		t.Fatalf("unexpected compact doing task: %+v", r)
	}
	if r := byID[readyID]; r.Actor != "gemini" || r.ChecksDone != 0 || r.ChecksTotal != 2 || r.State != "ready" {
		t.Fatalf("unexpected compact ready task: %+v", r)
	}

	// Verify ready --compact includes both ready task and active todo
	readyCompactRaw, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "ready", "--compact"})
	})
	if err != nil {
		t.Fatalf("ready --compact failed: %v", err)
	}
	var readyCompact []workspace.CompactRecord
	if err := json.Unmarshal([]byte(readyCompactRaw), &readyCompact); err != nil {
		t.Fatalf("unmarshal ready --compact failed: %v", err)
	}
	readyIDs := map[string]bool{}
	for _, r := range readyCompact {
		readyIDs[r.ID] = true
	}
	if !readyIDs[readyID] || !readyIDs[todoID] {
		t.Fatalf("ready --compact missing expected IDs (%s, %s): %+v", readyID, todoID, readyCompact)
	}

	// Verify brief vs brief --compact
	briefFullOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "brief"}) })
	if err != nil {
		t.Fatalf("brief failed: %v", err)
	}
	briefCompactOut, err := captureStdout(t, func() error { return Run([]string{"--dir", dir, "brief", "--compact"}) })
	if err != nil {
		t.Fatalf("brief --compact failed: %v", err)
	}
	if len(briefCompactOut) >= len(briefFullOut)/3 {
		t.Fatalf("expected brief --compact (%d bytes) to be <33%% of full brief (%d bytes)", len(briefCompactOut), len(briefFullOut))
	}

	var briefFull map[string]any
	if err := json.Unmarshal([]byte(briefFullOut), &briefFull); err != nil {
		t.Fatalf("unmarshal full brief failed: %v", err)
	}
	if _, hasCompactFlag := briefFull["compact"]; hasCompactFlag {
		t.Fatalf("default brief must remain backward compatible and omit compact field")
	}
	fullBriefRecs, _ := briefFull["records"].([]any)
	if len(fullBriefRecs) != 6 {
		t.Fatalf("expected 6 records in full brief, got %d", len(fullBriefRecs))
	}
	if firstFull, ok := fullBriefRecs[0].(map[string]any); !ok || firstFull["body"] == "" {
		t.Fatalf("default brief record should retain body: %v", fullBriefRecs[0])
	}

	var briefCompact map[string]any
	if err := json.Unmarshal([]byte(briefCompactOut), &briefCompact); err != nil {
		t.Fatalf("unmarshal compact brief failed: %v", err)
	}
	if compactFlag, _ := briefCompact["compact"].(bool); !compactFlag {
		t.Fatalf("expected brief --compact to set compact=true")
	}
	if total, _ := briefCompact["total"].(float64); int(total) != 6 {
		t.Fatalf("expected total=6 in compact brief, got %v", briefCompact["total"])
	}
	byType, _ := briefCompact["by_type"].(map[string]any)
	if int(byType["task"].(float64)) != 3 || int(byType["todo"].(float64)) != 1 || int(byType["idea"].(float64)) != 1 || int(byType["suggestion"].(float64)) != 1 {
		t.Fatalf("unexpected by_type counts in compact brief: %v", byType)
	}
	byPriority, _ := briefCompact["by_priority"].(map[string]any)
	if int(byPriority["P0"].(float64)) != 1 || int(byPriority["P1"].(float64)) != 2 || int(byPriority["P2"].(float64)) != 1 || int(byPriority["none"].(float64)) != 2 {
		t.Fatalf("unexpected by_priority counts in compact brief: %v", byPriority)
	}
	byState, _ := briefCompact["by_state"].(map[string]any)
	if int(byState["verify"].(float64)) != 1 || int(byState["doing"].(float64)) != 1 || int(byState["ready"].(float64)) != 1 || int(byState["todo"].(float64)) != 1 || int(byState["inbox"].(float64)) != 2 {
		t.Fatalf("unexpected by_state counts in compact brief: %v", byState)
	}
	compactBriefRecs, _ := briefCompact["records"].([]any)
	if len(compactBriefRecs) != 6 {
		t.Fatalf("expected 6 compact records, got %d", len(compactBriefRecs))
	}
	for _, raw := range compactBriefRecs {
		rec, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("expected object record in compact brief, got %T", raw)
		}
		assertCompactRecordMap(t, rec)
	}
}

func runGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func TestRunStatusNonGitAndGitCleanDirty(t *testing.T) {
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")

	t.Run("non-git workspace", func(t *testing.T) {
		dir := t.TempDir()
		if err := Run([]string{"--dir", dir, "init"}); err != nil {
			t.Fatalf("init failed: %v", err)
		}

		// Doing P0 task
		doingOut, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "task", "add", "--title", "P0 进行中", "--body", "正文", "--criterion", "完成", "--priority", "P0", "--ready", "--actor", "gemini", "--id-only"})
		})
		if err != nil {
			t.Fatalf("add doing task failed: %v", err)
		}
		doingID := strings.TrimSpace(doingOut)
		if err := Run([]string{"--dir", dir, "claim", doingID, "--actor", "cursor"}); err != nil {
			t.Fatalf("claim failed: %v", err)
		}

		// Verify P1 task
		verifyOut, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "task", "add", "--title", "P1 待验收", "--body", "正文", "--criterion", "验收", "--priority", "P1", "--verify", "--ready", "--actor", "gemini", "--id-only"})
		})
		if err != nil {
			t.Fatalf("add verify task failed: %v", err)
		}
		verifyID := strings.TrimSpace(verifyOut)
		for _, cmd := range [][]string{
			{"--dir", dir, "claim", verifyID, "--actor", "codex"},
			{"--dir", dir, "check", verifyID, "--index", "1", "--actor", "codex"},
			{"--dir", dir, "report", verifyID, "--actor", "codex", "--note", "完成", "--evidence", "测试通过", "--steps", "打开验证"},
		} {
			if err := Run(cmd); err != nil {
				t.Fatalf("cmd %v failed: %v", cmd, err)
			}
		}

		// Completed P0 TODO (must be excluded from high_priority highlights)
		doneTodoOut, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "todo", "add", "--title", "已完成 P0", "--body", "旧待办", "--priority", "P0", "--id-only"})
		})
		if err != nil {
			t.Fatalf("add done todo failed: %v", err)
		}
		doneTodoID := strings.TrimSpace(doneTodoOut)
		if err := Run([]string{"--dir", dir, "todo", "set", doneTodoID, "--state", "completed"}); err != nil {
			t.Fatalf("complete todo failed: %v", err)
		}

		// Claimed P1 TODO (should appear in both doing and high_priority)
		claimedTodoOut, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "todo", "add", "--title", "已认领 P1 待办", "--body", "正文", "--priority", "P1", "--id-only"})
		})
		if err != nil {
			t.Fatalf("add claimed todo failed: %v", err)
		}
		claimedTodoID := strings.TrimSpace(claimedTodoOut)
		if err := Run([]string{"--dir", dir, "todo", "claim", claimedTodoID, "--actor", "cursor"}); err != nil {
			t.Fatalf("claim todo failed: %v", err)
		}

		// Pending suggestion
		if err := Run([]string{"--dir", dir, "suggestion", "add", "--body", "待评估建议"}); err != nil {
			t.Fatalf("add suggestion failed: %v", err)
		}

		raw, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "status"})
		})
		if err != nil {
			t.Fatalf("status failed: %v", err)
		}

		var st workspace.WorkspaceStatus
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			t.Fatalf("unmarshal status failed: %v\n%s", err, raw)
		}
		if st.Counts.Total != 5 || st.Counts.PendingSuggestions != 1 {
			t.Fatalf("unexpected status counts: %+v", st.Counts)
		}
		if len(st.Highlights.Doing) != 2 {
			t.Fatalf("expected 2 doing highlights (task + claimed todo), got %+v", st.Highlights.Doing)
		}
		if len(st.Highlights.Verify) != 1 || st.Highlights.Verify[0].ID != verifyID {
			t.Fatalf("expected verify highlight %s, got %+v", verifyID, st.Highlights.Verify)
		}
		if len(st.Highlights.HighPriority) != 3 {
			t.Fatalf("expected 3 active P0/P1 highlights (excluding completed todo), got %+v", st.Highlights.HighPriority)
		}
		for _, item := range st.Highlights.HighPriority {
			if item.ID == doneTodoID {
				t.Fatalf("completed P0 todo %s should not appear in high_priority highlights", doneTodoID)
			}
		}
		if st.Sync.Git || st.Sync.Dirty != 0 || st.Sync.Modified != 0 || st.Sync.Untracked != 0 || st.Sync.RecommendSync {
			t.Fatalf("expected non-git sync summary, got %+v", st.Sync)
		}
	})

	t.Run("git-backed clean and dirty workspace", func(t *testing.T) {
		dir := t.TempDir()
		if err := Run([]string{"--dir", dir, "init"}); err != nil {
			t.Fatalf("init failed: %v", err)
		}
		trackedTodoOut, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "todo", "add", "--title", "初始待办", "--body", "已提交待办", "--priority", "P1", "--id-only"})
		})
		if err != nil {
			t.Fatalf("add tracked todo failed: %v", err)
		}
		trackedTodoID := strings.TrimSpace(trackedTodoOut)

		runGitCmd(t, dir, "init")
		runGitCmd(t, dir, "config", "user.name", "Test User")
		runGitCmd(t, dir, "config", "user.email", "test@example.com")
		runGitCmd(t, dir, "add", "-A")
		runGitCmd(t, dir, "commit", "-m", "init workdeck")

		cleanRaw, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "status"})
		})
		if err != nil {
			t.Fatalf("clean status failed: %v", err)
		}
		var cleanSt workspace.WorkspaceStatus
		if err := json.Unmarshal([]byte(cleanRaw), &cleanSt); err != nil {
			t.Fatalf("unmarshal clean status failed: %v", err)
		}
		if !cleanSt.Sync.Git || cleanSt.Sync.Branch == "" || cleanSt.Sync.Dirty != 0 || cleanSt.Sync.Modified != 0 || cleanSt.Sync.Untracked != 0 || cleanSt.Sync.RecommendSync || cleanSt.Sync.Recommendation != "" {
			t.Fatalf("unexpected clean git sync summary: %+v", cleanSt.Sync)
		}

		// Modify tracked todo + add new untracked todo
		if err := Run([]string{"--dir", dir, "todo", "append", trackedTodoID, "--body", "追加修改"}); err != nil {
			t.Fatalf("append tracked todo failed: %v", err)
		}
		if err := Run([]string{"--dir", dir, "todo", "add", "--title", "新增未跟踪待办", "--body", "未提交内容", "--priority", "P2"}); err != nil {
			t.Fatalf("add untracked todo failed: %v", err)
		}

		dirtyRaw, err := captureStdout(t, func() error {
			return Run([]string{"--dir", dir, "status"})
		})
		if err != nil {
			t.Fatalf("dirty status failed: %v", err)
		}
		var dirtySt workspace.WorkspaceStatus
		if err := json.Unmarshal([]byte(dirtyRaw), &dirtySt); err != nil {
			t.Fatalf("unmarshal dirty status failed: %v", err)
		}
		if !dirtySt.Sync.Git || dirtySt.Sync.Modified != 1 || dirtySt.Sync.Untracked != 1 || dirtySt.Sync.Dirty != 2 || !dirtySt.Sync.RecommendSync || dirtySt.Sync.Recommendation != "workdeck sync preview" {
			t.Fatalf("unexpected dirty git sync summary: %+v", dirtySt.Sync)
		}
	})
}

func TestRunIdeaAndSuggestionPendingFilter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// Plain idea (not a suggestion)
	if err := Run([]string{"--dir", dir, "idea", "add", "--title", "普通灵感", "--body", "随便记一下"}); err != nil {
		t.Fatalf("add plain idea failed: %v", err)
	}

	// Pending suggestion
	pendingOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "add", "--title", "待审建议", "--body", "保留为 pending", "--product", "workdeck", "--id-only"})
	})
	if err != nil {
		t.Fatalf("add pending suggestion failed: %v", err)
	}
	pendingID := strings.TrimSpace(pendingOut)

	// Adopted suggestion
	adoptedOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "add", "--title", "已采纳建议", "--body", "将被采纳", "--product", "workdeck", "--id-only"})
	})
	if err != nil {
		t.Fatalf("add adopted suggestion failed: %v", err)
	}
	adoptedID := strings.TrimSpace(adoptedOut)
	if err := Run([]string{"--dir", dir, "suggestion", "adopt", adoptedID, "--target", "todo"}); err != nil {
		t.Fatalf("adopt suggestion failed: %v", err)
	}

	// Declined suggestion
	declinedOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "add", "--title", "已拒绝建议", "--body", "将被拒绝", "--product", "workdeck", "--id-only"})
	})
	if err != nil {
		t.Fatalf("add declined suggestion failed: %v", err)
	}
	declinedID := strings.TrimSpace(declinedOut)
	if err := Run([]string{"--dir", dir, "suggestion", "decline", declinedID, "--note", "暂不处理"}); err != nil {
		t.Fatalf("decline suggestion failed: %v", err)
	}

	// 1. idea list --pending returns ONLY pending suggestion
	ideaPendingRaw, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "idea", "list", "--pending"})
	})
	if err != nil {
		t.Fatalf("idea list --pending failed: %v", err)
	}
	var ideaPending []workspace.Record
	if err := json.Unmarshal([]byte(ideaPendingRaw), &ideaPending); err != nil {
		t.Fatalf("unmarshal idea list --pending failed: %v", err)
	}
	if len(ideaPending) != 1 || ideaPending[0].ID != pendingID || ideaPending[0].Kind != "suggestion" || ideaPending[0].SuggestionState != "pending" {
		t.Fatalf("expected only pending suggestion %s, got %+v", pendingID, ideaPending)
	}

	// 2. suggestion list --pending --compact returns ONLY pending suggestion in compact form
	sugPendingRaw, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "list", "--pending", "--compact"})
	})
	if err != nil {
		t.Fatalf("suggestion list --pending --compact failed: %v", err)
	}
	var sugPendingMaps []map[string]any
	if err := json.Unmarshal([]byte(sugPendingRaw), &sugPendingMaps); err != nil {
		t.Fatalf("unmarshal suggestion list --pending --compact failed: %v", err)
	}
	if len(sugPendingMaps) != 1 || sugPendingMaps[0]["id"] != pendingID || sugPendingMaps[0]["kind"] != "suggestion" || sugPendingMaps[0]["suggestion_state"] != "pending" {
		t.Fatalf("unexpected suggestion list --pending --compact: %+v", sugPendingMaps)
	}
	assertCompactRecordMap(t, sugPendingMaps[0])

	// 3. idea list without --pending keeps all 4 records (backward compatible)
	allIdeasRaw, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "idea", "list"})
	})
	if err != nil {
		t.Fatalf("idea list failed: %v", err)
	}
	var allIdeas []workspace.Record
	if err := json.Unmarshal([]byte(allIdeasRaw), &allIdeas); err != nil {
		t.Fatalf("unmarshal idea list failed: %v", err)
	}
	if len(allIdeas) != 4 {
		t.Fatalf("expected all 4 inbox records without --pending, got %d", len(allIdeas))
	}

	// 4. --pending on unsupported command fails fast
	if err := Run([]string{"--dir", dir, "todo", "list", "--pending"}); err == nil || !strings.Contains(err.Error(), "--pending") {
		t.Fatalf("expected error for todo list --pending, got %v", err)
	}

	// 5. Help text clearly documents status, --compact, and --pending
	helpOut, err := captureStdout(t, func() error { return Run([]string{"help"}) })
	if err != nil {
		t.Fatalf("help failed: %v", err)
	}
	for _, want := range []string{"workdeck status", "--compact", "--pending"} {
		if !strings.Contains(helpOut, want) {
			t.Fatalf("help output missing %q", want)
		}
	}
	statusHelp, err := captureStdout(t, func() error { return Run([]string{"status", "--help"}) })
	if err != nil || !strings.Contains(statusHelp, "workdeck status") {
		t.Fatalf("status --help unexpected: %q (err=%v)", statusHelp, err)
	}
}

func TestRunMemoryWorkbenchV2CLI(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := workspace.InitDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	if err := Run([]string{"--catalog-root", root, "--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	docFile := filepath.Join(root, "NOTES.md")
	if err := os.WriteFile(docFile, []byte("# Notes\nRead only.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Add healthy + broken links with --id and --tags
	if _, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "add", "--id", "notes-ok", "--title", "Notes OK", "--path", "$WORKSPACE_ROOT/NOTES.md", "--domain", "open-source", "--mode", "always", "--tags", "go,cli"})
	}); err != nil {
		t.Fatalf("memory add ok failed: %v", err)
	}
	if _, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "add", "--id", "notes-broken", "--title", "Broken Link", "--path", "$WORKSPACE_ROOT/NOPE.md", "--domain", "open-source", "--tags", "stale"})
	}); err != nil {
		t.Fatalf("memory add broken failed: %v", err)
	}

	// Filter with --tag, --q, --broken
	tagOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "list", "--tag", "cli"})
	})
	if err != nil || !strings.Contains(tagOut, `"notes-ok"`) || strings.Contains(tagOut, `"notes-broken"`) {
		t.Fatalf("memory list --tag unexpected: err=%v out=%s", err, tagOut)
	}
	qOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "list", "--q", "NOPE.md"})
	})
	if err != nil || !strings.Contains(qOut, `"notes-broken"`) || strings.Contains(qOut, `"notes-ok"`) {
		t.Fatalf("memory list --q unexpected: err=%v out=%s", err, qOut)
	}
	brokenOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "list", "--broken"})
	})
	if err != nil || !strings.Contains(brokenOut, `"notes-broken"`) || strings.Contains(brokenOut, `"notes-ok"`) {
		t.Fatalf("memory list --broken unexpected: err=%v out=%s", err, brokenOut)
	}

	// Doctor
	docOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "doctor"})
	})
	if err != nil || !strings.Contains(docOut, `"missing_file"`) || !strings.Contains(docOut, `"healthy": false`) {
		t.Fatalf("memory doctor unexpected: err=%v out=%s", err, docOut)
	}

	// Propose -> inbox -> promote -> inbox.drop -> inbox.clear
	p1Out, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "propose", "--title", "Lesson 1", "--note", "Keep inbox clean", "--domain", "open-source", "--actor", "cursor"})
	})
	if err != nil {
		t.Fatalf("memory propose 1 failed: %v", err)
	}
	if _, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "propose", "--title", "Lesson 2", "--note", "Drop me", "--domain", "global", "--actor", "cursor"})
	}); err != nil {
		t.Fatalf("memory propose 2 failed: %v", err)
	}
	inboxOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "inbox"})
	})
	if err != nil || !strings.Contains(inboxOut, `"items"`) || !strings.Contains(inboxOut, `"Lesson 1"`) {
		t.Fatalf("memory inbox unexpected: err=%v out=%s", err, inboxOut)
	}
	// Extract inbox ID from p1Out
	var id1 string
	for _, line := range strings.Split(p1Out, "\n") {
		if strings.Contains(line, `"inbox_id"`) {
			parts := strings.Split(line, `"`)
			if len(parts) >= 4 {
				id1 = parts[3]
			}
		}
	}
	if len(id1) != 8 {
		t.Fatalf("failed to parse inbox_id from %s", p1Out)
	}
	promOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "promote", id1, "--id", "lesson-one", "--mode", "on_demand", "--domain", "open-source", "--tags", "lesson,ops"})
	})
	if err != nil || !strings.Contains(promOut, `"lesson-one"`) || !strings.Contains(promOut, `"inbox_count": 1`) {
		t.Fatalf("memory promote unexpected: err=%v out=%s", err, promOut)
	}

	// Clear remaining inbox entry via memory inbox.clear
	clearOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "memory", "inbox.clear"})
	})
	if err != nil || !strings.Contains(clearOut, `"cleared": 1`) {
		t.Fatalf("memory inbox.clear unexpected: err=%v out=%s", err, clearOut)
	}
}

func TestCLIDocsInitPlanAndDoctorRepos(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := os.MkdirAll(filepath.Join(root, "apps/demo/.git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apps/demo/README.md"), []byte("# Demo App\n\nConcise demo app.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "apps/demo/docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apps/demo/docs/guide.md"), []byte("# Architecture Guide\n\nMainline doc.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apps/demo/docs/audit-20261231.md"), []byte("# Audit 20261231\n\nSnapshot.\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. init --plan --json is strictly read-only
	planOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "--json", "init", "--plan"})
	})
	if err != nil {
		t.Fatalf("init --plan failed: %v", err)
	}
	if !strings.Contains(planOut, `"repo_count": 1`) || !strings.Contains(planOut, `"dated_doc_count": 1`) {
		t.Fatalf("unexpected init --plan output:\n%s", planOut)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("init --plan should not create data dir %s", dir)
	}

	// 2. Initialize and scan, then verify docs list --tier active --json and doctor --repos --json
	if err := Run([]string{"--catalog-root", root, "--dir", dir, "init"}); err != nil {
		t.Fatal(err)
	}
	docsOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "--json", "docs", "list", "--tier", "active"})
	})
	if err != nil {
		t.Fatalf("docs list failed: %v", err)
	}
	if !strings.Contains(docsOut, `"Architecture Guide"`) || strings.Contains(docsOut, `"Audit 20261231"`) {
		t.Fatalf("expected active docs only, got:\n%s", docsOut)
	}

	docRepOut, err := captureStdout(t, func() error {
		return Run([]string{"--catalog-root", root, "--dir", dir, "--json", "doctor", "--repos"})
	})
	if err != nil {
		t.Fatalf("doctor --repos failed: %v", err)
	}
	if !strings.Contains(docRepOut, `"unarchived_dated_docs"`) {
		t.Fatalf("expected unarchived_dated_docs issue, got:\n%s", docRepOut)
	}
}
