package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"workdeck.local/workdeck/internal/workspace"
)

func TestResolveOutputFormat(t *testing.T) {
	t.Setenv("WORKDECK_FORMAT", "")

	// auto resolves to table on TTY and json on non-TTY
	if got, err := resolveOutputFormat("", false, true); err != nil || got != formatTable {
		t.Fatalf("TTY auto = (%q, %v), want table", got, err)
	}
	if got, err := resolveOutputFormat("", false, false); err != nil || got != formatJSON {
		t.Fatalf("non-TTY auto = (%q, %v), want json", got, err)
	}

	// explicit --format overrides TTY detection
	for _, tc := range []struct {
		flag string
		want outputFormat
	}{
		{"table", formatTable},
		{"text", formatTable},
		{"md", formatMD},
		{"markdown", formatMD},
		{"json", formatJSON},
	} {
		if got, err := resolveOutputFormat(tc.flag, false, false); err != nil || got != tc.want {
			t.Fatalf("resolveOutputFormat(%q) = (%q, %v), want %q", tc.flag, got, err, tc.want)
		}
	}

	// WORKDECK_FORMAT env var applies when --format is omitted
	t.Setenv("WORKDECK_FORMAT", "md")
	if got, err := resolveOutputFormat("", false, false); err != nil || got != formatMD {
		t.Fatalf("WORKDECK_FORMAT=md = (%q, %v), want md", got, err)
	}
	// --json overrides WORKDECK_FORMAT
	if got, err := resolveOutputFormat("", true, true); err != nil || got != formatJSON {
		t.Fatalf("--json with WORKDECK_FORMAT=md = (%q, %v), want json", got, err)
	}

	// Conflicting --json and --format table fails cleanly
	if _, err := resolveOutputFormat("table", true, true); err == nil || !strings.Contains(err.Error(), "不能同时指定") {
		t.Fatalf("expected conflict error, got %v", err)
	}

	// Invalid format fails cleanly
	if _, err := resolveOutputFormat("xml", false, false); err == nil || !strings.Contains(err.Error(), "无效的输出格式") {
		t.Fatalf("expected invalid format error, got %v", err)
	}
}

func TestDisplayWidthAndTruncation(t *testing.T) {
	if w := displayWidth("hello"); w != 5 {
		t.Fatalf("displayWidth(hello) = %d, want 5", w)
	}
	if w := displayWidth("中文AB"); w != 6 {
		t.Fatalf("displayWidth(中文AB) = %d, want 6", w)
	}
	colored := paint("doing", ansiCyan, true)
	if w := displayWidth(colored); w != 5 {
		t.Fatalf("displayWidth(ANSI doing) = %d, want 5", w)
	}
	if got := truncateDisplay("中文标题很长需要截断", 9); displayWidth(got) > 9 || !strings.HasSuffix(got, "…") {
		t.Fatalf("truncateDisplay got %q (width=%d)", got, displayWidth(got))
	}
}

func TestFullWorkflowReadableFormats(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	t.Setenv("WORKDECK_FORMAT", "")

	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// 1. Create TODO with --format table (mutation confirmation card)
	todoOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "todo", "add",
			"--title", "梳理 CLI 输出格式",
			"--body", "第一行说明\n第二行补充",
			"--priority", "P1",
			"--product", "workdeck",
			"--actor", "gemini",
			"--format", "table",
		})
	})
	if err != nil {
		t.Fatalf("todo add --format table failed: %v", err)
	}
	if !strings.Contains(todoOut, "✓") || !strings.Contains(todoOut, "TODO-") || !strings.Contains(todoOut, "梳理 CLI 输出格式") {
		t.Fatalf("unexpected todo add table output:\n%s", todoOut)
	}

	// 2. Create ready TASK with --format md (compact single-line confirmation)
	taskIDOut, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "task", "add",
			"--title", "实现多格式输出",
			"--body", "支持 table、md 和 json --compact",
			"--criterion", "终端默认表格",
			"--criterion", "Agent 支持 md",
			"--priority", "P1",
			"--product", "workdeck",
			"--actor", "gemini",
			"--ready",
			"--id-only",
		})
	})
	if err != nil {
		t.Fatalf("task add failed: %v", err)
	}
	taskID := strings.TrimSpace(taskIDOut)

	// 3. Create an idea and an adopted suggestion to verify brief Pending Inbox filtering
	if err := Run([]string{"--dir", dir, "idea", "add", "--title", "新灵感", "--body", "待整理想法", "--product", "workdeck"}); err != nil {
		t.Fatalf("idea add failed: %v", err)
	}
	sugOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "suggestion", "add", "--title", "已采纳建议", "--body", "建议正文", "--product", "workdeck", "--id-only"})
	})
	if err != nil {
		t.Fatalf("suggestion add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "suggestion", "adopt", strings.TrimSpace(sugOut), "--target", "todo", "--actor", "gemini"}); err != nil {
		t.Fatalf("suggestion adopt failed: %v", err)
	}

	// 4. Claim task with --format md
	claimOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "claim", taskID, "--actor", "gemini", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("claim --format md failed: %v", err)
	}
	if !strings.Contains(claimOut, "OK `claim`") || !strings.Contains(claimOut, taskID) || !strings.Contains(claimOut, "@gemini") {
		t.Fatalf("unexpected claim md output:\n%s", claimOut)
	}

	// 5. task list in table, md, and json --compact
	listTable, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--format", "table"})
	})
	if err != nil {
		t.Fatalf("task list --format table failed: %v", err)
	}
	for _, want := range []string{"ID", "STATE", "PRIO", "PRODUCT", "OWNER", "CHK", taskID, "doing", "@gemini", "0/2", "共 1 条任务"} {
		if !strings.Contains(listTable, want) {
			t.Fatalf("task list table missing %q:\n%s", want, listTable)
		}
	}

	listMD, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("task list --format md failed: %v", err)
	}
	for _, want := range []string{"# 任务 (1)", "`" + taskID + "`", "doing", "P1", "workdeck", "@gemini", "chk:0/2"} {
		if !strings.Contains(listMD, want) {
			t.Fatalf("task list md missing %q:\n%s", want, listMD)
		}
	}

	listCompactJSON, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "task", "list", "--json", "--compact"})
	})
	if err != nil {
		t.Fatalf("task list --json --compact failed: %v", err)
	}
	var compactRows []map[string]any
	if err := json.Unmarshal([]byte(listCompactJSON), &compactRows); err != nil {
		t.Fatalf("invalid compact JSON: %v\n%s", err, listCompactJSON)
	}
	if len(compactRows) != 1 {
		t.Fatalf("expected 1 compact row, got %d", len(compactRows))
	}
	if _, hasBody := compactRows[0]["body"]; hasBody {
		t.Fatalf("compact JSON should omit body:\n%s", listCompactJSON)
	}
	if _, hasHistory := compactRows[0]["history"]; hasHistory {
		t.Fatalf("compact JSON should omit history:\n%s", listCompactJSON)
	}
	if compactRows[0]["checks_total"] != float64(2) {
		t.Fatalf("expected checks_total=2, got %v", compactRows[0]["checks_total"])
	}

	// 6. show <ID> in table and md
	showTable, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "show", taskID, "--format", "table"})
	})
	if err != nil {
		t.Fatalf("show --format table failed: %v", err)
	}
	for _, want := range []string{taskID, "状态: doing", "[正文]", "支持 table、md 和 json --compact", "[验收清单] (0/2)", "[最近流转]"} {
		if !strings.Contains(showTable, want) {
			t.Fatalf("show table missing %q:\n%s", want, showTable)
		}
	}

	showMD, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "show", taskID, "--format", "md"})
	})
	if err != nil {
		t.Fatalf("show --format md failed: %v", err)
	}
	for _, want := range []string{"# `" + taskID + "`", "## Body", "## Checks (0/2)", "## Recent History"} {
		if !strings.Contains(showMD, want) {
			t.Fatalf("show md missing %q:\n%s", want, showMD)
		}
	}

	// 7. brief in table and md (adopted suggestion must not clutter Pending Inbox)
	briefMD, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "brief", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("brief --format md failed: %v", err)
	}
	if !strings.Contains(briefMD, "# WorkDeck Brief") || !strings.Contains(briefMD, "## Active Tasks (1)") || !strings.Contains(briefMD, "## Pending Inbox (1)") {
		t.Fatalf("unexpected brief md output:\n%s", briefMD)
	}
	_, inboxSection, _ := strings.Cut(briefMD, "## Pending Inbox")
	if strings.Contains(inboxSection, "已采纳建议") {
		t.Fatalf("adopted suggestion should not appear in Pending Inbox:\n%s", inboxSection)
	}

	briefTable, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "brief", "--format", "table"})
	})
	if err != nil {
		t.Fatalf("brief --format table failed: %v", err)
	}
	if !strings.Contains(briefTable, "[活跃任务] (1)") || !strings.Contains(briefTable, "[进行中待办]") {
		t.Fatalf("unexpected brief table output:\n%s", briefTable)
	}

	// 8. --limit caps list output cleanly
	limitedOut, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "todo", "list", "--format", "md", "--limit", "1"})
	})
	if err != nil {
		t.Fatalf("todo list --limit 1 failed: %v", err)
	}
	if !strings.Contains(limitedOut, "已显示 1/2 条") {
		t.Fatalf("expected limit truncation notice, got:\n%s", limitedOut)
	}

	// 9. Negative --limit fails cleanly
	if err := Run([]string{"--dir", dir, "task", "list", "--limit", "-1"}); err == nil || !strings.Contains(err.Error(), "非负整数") {
		t.Fatalf("expected non-negative integer error for --limit -1, got %v", err)
	}
}

func TestRenderPollAndAuxViews(t *testing.T) {
	var buf bytes.Buffer
	pollIdle := map[string]any{"status": "idle"}
	if err := renderOutput(&buf, pollIdle, formatOptions{Format: formatMD, Action: "poll"}); err != nil {
		t.Fatalf("renderOutput poll idle md failed: %v", err)
	}
	if strings.TrimSpace(buf.String()) != "poll: idle" {
		t.Fatalf("got %q, want poll: idle", buf.String())
	}

	buf.Reset()
	mem := workspace.MemoryListResult{
		Links: []workspace.MemoryLinkView{
			{
				MemoryLink: workspace.MemoryLink{ID: "mem-1", Title: "架构笔记", Domain: "workdeck", InjectMode: "always", Path: "docs/arch.md"},
				Exists:     true,
			},
		},
		InboxCount: 2,
	}
	if err := renderOutput(&buf, mem, formatOptions{Format: formatTable, Action: "memory.list"}); err != nil {
		t.Fatalf("renderOutput memory list table failed: %v", err)
	}
	if !strings.Contains(buf.String(), "mem-1") || !strings.Contains(buf.String(), "暂存箱待审 2 条") {
		t.Fatalf("unexpected memory list table:\n%s", buf.String())
	}
}

func TestStatusAndPendingReadableFormats(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	t.Setenv("WORKDECK_FORMAT", "")

	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "todo", "add", "--title", "高优待办", "--body", "处理 P1", "--priority", "P1", "--product", "workdeck"}); err != nil {
		t.Fatalf("todo add failed: %v", err)
	}
	if err := Run([]string{"--dir", dir, "suggestion", "add", "--title", "待审建议", "--body", "建议详情", "--product", "workdeck"}); err != nil {
		t.Fatalf("suggestion add failed: %v", err)
	}

	stTable, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "status", "--format", "table"})
	})
	if err != nil {
		t.Fatalf("status --format table failed: %v", err)
	}
	for _, want := range []string{"WorkDeck Status", "[高优 P0/P1]", "高优待办", "待审建议 1"} {
		if !strings.Contains(stTable, want) {
			t.Fatalf("status table missing %q:\n%s", want, stTable)
		}
	}

	stMD, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "status", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("status --format md failed: %v", err)
	}
	for _, want := range []string{"# WorkDeck Status", "pending_suggestions=1", "## High Priority P0/P1", "高优待办"} {
		if !strings.Contains(stMD, want) {
			t.Fatalf("status md missing %q:\n%s", want, stMD)
		}
	}

	pendMD, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "idea", "list", "--pending", "--format", "md"})
	})
	if err != nil {
		t.Fatalf("idea list --pending --format md failed: %v", err)
	}
	if !strings.Contains(pendMD, "待审建议") || !strings.Contains(pendMD, "sug:pending") {
		t.Fatalf("unexpected pending md:\n%s", pendMD)
	}
}

func TestNoticeReportAndStatusNoticeFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKDECK_HOME", "")
	t.Setenv("WORKDECK_CATALOG", "")
	t.Setenv("WORKDECK_FORMAT", "")

	if err := Run([]string{"--dir", dir, "init"}); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	repTable, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "notice", "report",
			"--key", "ci-lint",
			"--severity", "warn",
			"--title", "Lint warning on main",
			"--body", "2 unused vars",
			"--format", "table",
		})
	})
	if err != nil {
		t.Fatalf("notice report --format table failed: %v", err)
	}
	for _, want := range []string{"✓", "ci-lint", "warn", "Lint warning on main"} {
		if !strings.Contains(repTable, want) {
			t.Fatalf("notice report table missing %q:\n%s", want, repTable)
		}
	}

	repMD, err := captureStdout(t, func() error {
		return Run([]string{
			"--dir", dir, "notice", "report",
			"--key", "ci-lint",
			"--severity", "warn",
			"--title", "Lint warning on main",
			"--body", "2 unused vars",
			"--format", "md",
		})
	})
	if err != nil {
		t.Fatalf("notice report --format md failed: %v", err)
	}
	for _, want := range []string{"OK `notice.report`", "key:ci-lint(2)", "warn", "Lint warning on main"} {
		if !strings.Contains(repMD, want) {
			t.Fatalf("notice report md missing %q:\n%s", want, repMD)
		}
	}

	stTable, err := captureStdout(t, func() error {
		return Run([]string{"--dir", dir, "status", "--format", "table"})
	})
	if err != nil {
		t.Fatalf("status --format table failed: %v", err)
	}
	for _, want := range []string{"[未关闭信号]", "ci-lint", "warn", "2", "Lint warning on main"} {
		if !strings.Contains(stTable, want) {
			t.Fatalf("status table missing notice detail %q:\n%s", want, stTable)
		}
	}
}

