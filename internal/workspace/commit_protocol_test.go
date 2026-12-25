package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildSyncCommitMessageSingleShippedTask(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tasks"), 0700); err != nil {
		t.Fatal(err)
	}
	rec := Record{
		ID:       "TASK-1111222233334444",
		Title:    "[P1][workdeck] 升级助手简报与温和按钮风格",
		State:    "done",
		Created:  "2026-12-25T08:00:00Z",
		Updated:  "2026-12-25T09:00:00Z",
		Revision: 3,
		Product:  "workdeck",
		Priority: "P1",
		Assignee: "grok-bot",
		Reviewer: "gemini",
		ReportBy: "grok-bot",
		Body:     "升级助手交互与按钮视觉",
		Report:   "已完成 2 层简报与温和胶囊按钮，swift test 全通过",
		Evidence: "swift test 10/10 pass",
		Steps:    "打开助手页查看",
		Checks:   []Check{{Text: "通过单测", Done: true}},
		History: []Event{
			{At: "2026-12-25T08:00:00Z", Actor: "gemini", Action: "create", Note: "建立任务"},
			{At: "2026-12-25T09:00:00Z", Actor: "grok-bot", Action: "accept", Note: "已完成验收并合入 main"},
		},
	}
	b, err := encode(rec)
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("tasks", rec.ID+".md")
	if err := os.WriteFile(filepath.Join(dir, rel), b, 0600); err != nil {
		t.Fatal(err)
	}

	baseURL := "https://github.com/chicogong/workdeck-workspace-template"
	subject, msg := buildSyncCommitMessage(dir, "M\t"+rel, baseURL, "main")
	if !strings.HasPrefix(subject, "ship(workdeck): 升级助手简报与温和按钮风格 [TASK-1111222233334444]") {
		t.Fatalf("unexpected subject: %q", subject)
	}
	for _, want := range []string{
		"Summary: sync: 1 updated",
		"[✓ ship] [TASK-1111222233334444] (workdeck)",
		"— @grok-bot",
		"> 已完成验收并合入 main",
		"Open: workdeck://record/TASK-1111222233334444",
		"Web:  " + baseURL + "/blob/main/tasks/TASK-1111222233334444.md",
		"WorkDeck-Records: TASK-1111222233334444",
		"WorkDeck-Products: workdeck",
		"WorkDeck-Actors: grok-bot",
		"WorkDeck-Reviewers: gemini",
		"WorkDeck-Link: workdeck://record/TASK-1111222233334444",
		"Co-Authored-By: Grok Bot <grok-bot@agents.workdeck.local>",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("expected commit message to contain %q, got:\n%s", want, msg)
		}
	}
}

func TestBuildSyncCommitMessageVerifyDeepLinkAndMultiRecordPriority(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"tasks", "todos"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	verifyTask := Record{
		ID:       "TASK-aaaa1111bbbb2222",
		Title:    "修复侧边栏徽章显示",
		State:    "verify",
		Created:  "2026-12-25T08:00:00Z",
		Updated:  "2026-12-25T09:10:00Z",
		Revision: 2,
		Product:  "aimake-studio",
		Priority: "P1",
		ReportBy: "codex-dev",
		Body:     "修复徽章截断",
		Report:   "已完成修复并附截图",
		Evidence: "npm test pass",
		Steps:    "打开侧边栏核验",
		Checks:   []Check{{Text: "视觉核验", Done: true}},
		History: []Event{
			{At: "2026-12-25T09:10:00Z", Actor: "codex-dev", Action: "report", Note: "已提交交付等待验收"},
		},
	}
	todo := Record{
		ID:       "TODO-cccc3333dddd4444",
		Title:    "补充用户文档",
		State:    "todo",
		Created:  "2026-12-25T09:12:00Z",
		Updated:  "2026-12-25T09:12:00Z",
		Revision: 1,
		Product:  "workdeck",
		Reporter: "human",
		Body:     "补充文档",
		History: []Event{
			{At: "2026-12-25T09:12:00Z", Actor: "human", Action: "capture"},
		},
	}
	for _, r := range []Record{verifyTask, todo} {
		b, err := encode(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filename(r)), b, 0600); err != nil {
			t.Fatal(err)
		}
	}

	nameStatus := "A\ttodos/TODO-cccc3333dddd4444.md\nM\ttasks/TASK-aaaa1111bbbb2222.md"
	subject, msg := buildSyncCommitMessage(dir, nameStatus, "", "main")
	if !strings.HasPrefix(subject, "verify(aimake-studio): 修复侧边栏徽章显示 (+1 more)") {
		t.Fatalf("expected verify task to win subject priority, got: %q", subject)
	}
	if !strings.Contains(msg, "WorkDeck-Link: workdeck://verify/TASK-aaaa1111bbbb2222") {
		t.Fatalf("expected verify deep link, got:\n%s", msg)
	}
	if !strings.Contains(msg, "Co-Authored-By: Codex Dev <codex-dev@agents.workdeck.local>") {
		t.Fatalf("expected Codex Dev co-author, got:\n%s", msg)
	}
	if strings.Contains(msg, "Co-Authored-By: Human") {
		t.Fatalf("human actor must not be emitted as agent Co-Authored-By:\n%s", msg)
	}
}

func TestBuildSyncCommitMessageFallbackWhenNoRecords(t *testing.T) {
	dir := t.TempDir()
	subject, msg := buildSyncCommitMessage(dir, "A\tmemories/links.yaml\nA\tattachments/shot.png", "", "main")
	if subject != "sync: +1 memory, +1 attachment" || msg != subject {
		t.Fatalf("expected fallback compact summary, got subject=%q msg=%q", subject, msg)
	}
}

func TestGitSyncAutoWritesStructuredCommitAndTrailers(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)
	recAny, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "验证结构化提交消息", Body: "测试自动提交正文与链接", Priority: "P1", Product: "workdeck"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := recAny.(Record)

	resAny, err := gitSync(localA, "auto")
	if err != nil {
		t.Fatalf("gitSync auto failed: %v", err)
	}
	res := resAny.(map[string]any)
	if subj, _ := res["commit_subject"].(string); !strings.Contains(subj, "todo(workdeck): 验证结构化提交消息 ["+rec.ID+"]") {
		t.Fatalf("unexpected commit_subject: %q", subj)
	}
	fullCommit := runGitTest(t, localA, "show", "-s", "--format=%B", "HEAD")
	for _, want := range []string{
		"todo(workdeck): 验证结构化提交消息 [" + rec.ID + "]",
		"Open: workdeck://record/" + rec.ID,
		"WorkDeck-Records: " + rec.ID,
		"WorkDeck-Actors: gemini",
		"Co-Authored-By: Gemini <gemini@agents.workdeck.local>",
	} {
		if !strings.Contains(fullCommit, want) {
			t.Errorf("expected git HEAD commit message to contain %q, got:\n%s", want, fullCommit)
		}
	}
}

func TestGitSyncCommitLocalOnlyDoesNotPush(t *testing.T) {
	_, localA, localB := setupGitSyncPair(t)
	remoteHeadBefore := runGitTest(t, localB, "rev-parse", "HEAD")

	recAny, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "grok-bot",
		Proposal: Proposal{Title: "本地原子里程碑提交", Body: "只写本地不触发远端推送", Priority: "P1", Product: "workdeck"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := recAny.(Record)

	resAny, err := gitSync(localA, "commit")
	if err != nil {
		t.Fatalf("gitSync commit failed: %v", err)
	}
	res := resAny.(map[string]any)
	if !res["committed"].(bool) || res["pushed"].(bool) || res["pulled"].(bool) {
		t.Fatalf("expected committed=true pushed=false pulled=false, got: %+v", res)
	}
	if subj, _ := res["commit_subject"].(string); !strings.Contains(subj, rec.ID) {
		t.Fatalf("expected commit_subject to include %s, got %q", rec.ID, subj)
	}

	// Verify remote did not receive the local-only commit yet.
	runGitTest(t, localB, "fetch", "--quiet")
	if got := runGitTest(t, localB, "rev-parse", "origin/main"); got != remoteHeadBefore {
		t.Fatalf("local-only sync commit must not push to remote: before=%s after=%s", remoteHeadBefore, got)
	}
}
