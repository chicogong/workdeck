package workspace

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillInstallIsScopedAndLeavesExistingFilesIntact(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	if _, e := installSkill(dir, roles[0]); e != nil {
		t.Fatal(e)
	}
	status := skillStatus(dir)
	if status[0].Scope != "当前工作区" || !status[0].Matches || status[1].Scope != "" {
		t.Fatal(status)
	}
	if _, e := installSkill(dir, roles[0]); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(status[0].Path, []byte("existing local version"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := installSkill(dir, roles[0]); e == nil {
		t.Fatal("overwrote existing skill")
	}
	if b, _ := os.ReadFile(status[0].Path); string(b) != "existing local version" {
		t.Fatal(string(b))
	}
	files, _ := os.ReadDir(home)
	if len(files) != 0 {
		t.Fatal("installer changed user scope")
	}
}

func TestHandoffAndPortableTodo(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	run := func(in Input) Record {
		t.Helper()
		out, e := Dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return out.(Record)
	}
	todo := run(Input{Action: "todo.add", Proposal: Proposal{Body: "验收工作台"}})
	run(Input{Action: "todo.set", ID: todo.ID, State: "completed", Revision: todo.Revision})
	if _, e := Dispatch(dir, dir, Input{Action: "claim", ID: todo.ID, Actor: "worker"}); e == nil {
		t.Fatal("personal todo used as agent task")
	}
	target := "https://claude.ai/chat/12345-abc"
	run(Input{Action: "agent.bind", Actor: "designer", Path: target})
	h, e := handoff(dir, dir, Input{Actor: "designer", State: "linked", ID: todo.ID})
	if e != nil || h.URL != target || !h.Copy || !strings.Contains(h.Prompt, todo.Title) {
		t.Fatal(h, e)
	}
	h, e = handoff(dir, dir, Input{Actor: "coordinator", ID: todo.ID, Note: "a&b ? 你好"})
	if e != nil {
		t.Fatal(e)
	}
	u, e := url.Parse(h.URL)
	if e != nil || u.Scheme != "codex" || u.Host != "threads" || u.Path != "/new" || u.Query().Get("path") != dir || !strings.Contains(u.Query().Get("prompt"), "a&b ? 你好") {
		t.Fatal(h, e)
	}
	if _, e = Dispatch(dir, dir, Input{Action: "agent.bind", Actor: "bad", Path: "https://claude.ai.example/chat/id"}); e == nil {
		t.Fatal("accepted unknown chat host")
	}
	zip := filepath.Join(t.TempDir(), "data.zip")
	_, e = withStore(dir, func(s *Store) (any, error) { return s.export(zip) })
	if e != nil {
		t.Fatal(e)
	}
	restored := t.TempDir()
	if e = initDir(restored); e != nil {
		t.Fatal(e)
	}
	_, e = withStore(restored, func(s *Store) (any, error) { return s.restore(zip) })
	if e != nil {
		t.Fatal(e)
	}
	out, e := Dispatch(restored, dir, Input{Action: "show", ID: todo.ID})
	if e != nil || out.(Record).State != "completed" {
		t.Fatal(out, e)
	}
}

func TestProductDocsJoinSnapshotWithoutReplacingPositioning(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		p := filepath.Join(root, path)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(".workdeck/catalog.json", `{"manifest":"catalog/repos.tsv","productsDir":"products","portfolio":"catalog/strategy.md"}`)
	write("catalog/repos.tsv", "products/desk\thttps://github.com/example/desk.git\tmanaged\tproducts\n")
	write("products/README.md", "| `desk/` | Desk（桌面） | 本地桌面工作区 |\n")
	write("catalog/strategy.md", "> 当前快照 2026-09-12\n## 当前组合\n| Desk | 录入 | Jane | 验证 | 完成体验 |\n")
	write("products/desk/ROADMAP.md", "# 路线图\n")
	c := testCatalogLocation(root).catalog()
	for _, p := range c.Products {
		if p.Repo == "products/desk" {
			if p.Summary != "本地桌面工作区" || p.Stage != "验证" || p.AsOf != "2026-09-12" || p.Guide != "products/desk/ROADMAP.md" {
				t.Fatal(p)
			}
			if _, e := testCatalogLocation(root).resource(p.Guide); e != nil {
				t.Fatal(e)
			}
			return
		}
	}
	t.Fatal("missing product")
}

func TestPortableWorkerPromptAndBundledSkill(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "workdeck"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := filepath.Join(t.TempDir(), "team's desk")
	p, err := pollPrompt(dir, filepath.Dir(dir), "worker one")
	if err != nil || !strings.Contains(p, "workdeck --dir "+shellArg(dir)+" poll --actor 'worker one'") || !strings.Contains(p, "workdeck skills.show --title workspace-worker") {
		t.Fatal(p, err)
	}
	for _, role := range roles {
		v, err := Dispatch(dir, dir, Input{Action: "skills.show", Proposal: Proposal{Title: role}})
		if err != nil || !strings.Contains(v.(string), "name: "+role) {
			t.Fatal(role, err)
		}
		guide, err := testCatalogLocation(dir).resource("WorkDeck/skills/" + role + "/SKILL.md")
		if err != nil || !strings.Contains(v.(string), guide.(map[string]any)["body"].(string)) {
			t.Fatal(guide, err)
		}
	}
	if _, err := skillText("../unrelated"); err == nil {
		t.Fatal("unexpected skill name accepted")
	}
}

func TestCatalogIsOptInAndKeepsSourcesInsideRoot(t *testing.T) {
	root := t.TempDir()
	if c := testCatalogLocation(root).catalog(); len(c.Resources) != 1 || len(c.Products) != 1 || len(c.Notices) != 0 {
		t.Fatal("unexpected first-run catalog", c)
	}
	dir := filepath.Join(root, ".workdeck")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), []byte(`{"guides":[{"path":"link.md","title":"wrong"},{"path":"../outside.md","title":"wrong"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(outside, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	if c := testCatalogLocation(root).catalog(); len(c.Resources) != 1 {
		t.Fatal("redirected source listed", c)
	}
}

func testCatalogLocation(root string) Location {
	return Location{root, filepath.Join(root, ".workdeck")}
}

func TestCursorHandoffAndInferHost(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	out, e := Dispatch(dir, dir, Input{Action: "todo.add", Proposal: Proposal{Body: "排查 Cursor 对话跳转"}})
	if e != nil {
		t.Fatal(e)
	}
	todo := out.(Record)

	h, e := handoff(dir, dir, Input{Actor: "cursor", ID: todo.ID, Note: "check spacing & encoding"})
	if e != nil {
		t.Fatal(e)
	}
	if h.Host != "cursor" || !h.Copy || !strings.HasPrefix(h.URL, "cursor://anysphere.cursor-deeplink/prompt?text=") || strings.Contains(h.URL, "+") || !strings.Contains(h.Command, "open -a Cursor") {
		t.Fatalf("unexpected cursor handoff: %+v", h)
	}

	hLong, e := handoff(dir, dir, Input{Actor: "cursor", State: "cursor", ID: todo.ID, Note: strings.Repeat("a", 12000)})
	if e != nil {
		t.Fatal(e)
	}
	if hLong.Host != "cursor" || hLong.URL != "" || !hLong.Copy {
		t.Fatalf("expected oversized cursor deeplink fallback, got: %+v", hLong)
	}

	for actor, want := range map[string]string{
		"cursor":       "cursor",
		"Cursor-Agent": "cursor",
		"claude-code":  "claude",
		"gemini":       "gemini",
		"chatgpt":      "chatgpt",
		"orca-worker":  "orca",
		"t3-code":      "t3code",
		"coordinator":  "codex",
	} {
		if got := inferHost(actor); got != want {
			t.Fatalf("inferHost(%q) = %q, want %q", actor, got, want)
		}
	}
}

func TestSessionRefLifecycleAndResumeHandoff(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	run := func(in Input) Record {
		t.Helper()
		out, e := Dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return out.(Record)
	}

	// 1. Personal TODO supports session_ref on todo.claim and resumes via handoff.
	todo := run(Input{Action: "todo.add", Proposal: Proposal{Body: "测试 TODO session_ref 恢复"}})
	claimedTodo := run(Input{Action: "todo.claim", ID: todo.ID, Actor: "cursor", Revision: todo.Revision, SessionRef: "cursor:ag-42"})
	if claimedTodo.SessionRef != "cursor:ag-42" {
		t.Fatalf("expected session_ref persisted on todo.claim, got %q", claimedTodo.SessionRef)
	}

	h, e := handoff(dir, dir, Input{Actor: "cursor", ID: claimedTodo.ID})
	if e != nil {
		t.Fatal(e)
	}
	wantCursorURL := (&url.URL{Scheme: "https", Host: "cursor.com", Path: "/agents/ag-42"}).String()
	if !h.Resumed || h.Host != "cursor" || h.SessionRef != "cursor:ag-42" || h.URL != wantCursorURL || !h.Copy {
		t.Fatalf("expected resumed cursor handoff, got %+v", h)
	}

	hSession, e := handoff(dir, dir, Input{Actor: "cursor", State: "session", ID: claimedTodo.ID})
	if e != nil || !hSession.Resumed || hSession.URL != wantCursorURL {
		t.Fatalf("expected explicit state=session to resume, got %+v, err=%v", hSession, e)
	}

	// Explicit non-session host overrides session_ref when user chooses another host.
	hOverride, e := handoff(dir, dir, Input{Actor: "cursor", State: "codex", ID: claimedTodo.ID})
	if e != nil || hOverride.Resumed || hOverride.Host != "codex" {
		t.Fatalf("expected explicit host override to bypass resume, got %+v, err=%v", hOverride, e)
	}

	// 2. Agent TASK supports session_ref across claim -> progress -> report.
	task := run(Input{Action: "add", Actor: "gemini", AutoReady: true, Proposal: Proposal{Title: "测试任务 session_ref", Body: "验证 claim/progress/report 透传", Criteria: []string{"session_ref 可持久化并精准恢复"}}})
	claimed := run(Input{Action: "claim", ID: task.ID, Actor: "cursor", Revision: task.Revision, SessionRef: "cursor:ag-100"})
	if claimed.SessionRef != "cursor:ag-100" {
		t.Fatalf("expected session_ref on task claim, got %q", claimed.SessionRef)
	}

	codexUUID := "12345678-1234-1234-1234-1234567890ab"
	prog := run(Input{Action: "progress", ID: claimed.ID, Actor: "cursor", Revision: claimed.Revision, Note: "switched thread", SessionRef: "codex:" + codexUUID})
	if prog.SessionRef != "codex:"+codexUUID {
		t.Fatalf("expected updated session_ref on progress, got %q", prog.SessionRef)
	}
	hCodex, e := handoff(dir, dir, Input{Actor: "cursor", ID: prog.ID})
	if e != nil || !hCodex.Resumed || hCodex.Host != "codex" || hCodex.URL != "codex://threads/"+codexUUID {
		t.Fatalf("expected resumed codex thread handoff, got %+v, err=%v", hCodex, e)
	}

	// 3. Reject dangerous or malformed session_ref values while task is doing.
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "cursor:has space", "not-a-ref"} {
		if _, e := Dispatch(dir, dir, Input{Action: "progress", ID: prog.ID, Actor: "cursor", Revision: prog.Revision, Note: "bad ref", SessionRef: bad}); e == nil {
			t.Fatalf("expected invalid session_ref %q to fail", bad)
		}
	}

	checked := run(Input{Action: "check", ID: prog.ID, Actor: "cursor", Revision: prog.Revision, Index: 1})
	claudeURL := (&url.URL{Scheme: "https", Host: "claude.ai", Path: "/chat/abc-99"}).String()
	reported := run(Input{Action: "report", ID: checked.ID, Actor: "cursor", Revision: checked.Revision, Note: "done", Evidence: "unit tests passed", Steps: "run go test", SessionRef: claudeURL})
	if reported.SessionRef != claudeURL {
		t.Fatalf("expected full URL session_ref on report, got %q", reported.SessionRef)
	}
	hClaude, e := handoff(dir, dir, Input{Actor: "cursor", ID: reported.ID})
	if e != nil || !hClaude.Resumed || hClaude.Host != "claude" || hClaude.URL != claudeURL {
		t.Fatalf("expected resumed claude handoff, got %+v, err=%v", hClaude, e)
	}
}
