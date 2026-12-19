package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtensionsInitAndViews(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}

	// Seed two todos across 2026 and 2027.
	if _, err := Dispatch(dir, root, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:   "[2026][goal] WorkDeck v1.1 扩展引擎发布",
			Body:    "完成声明式视图与年度规划扩展包",
			Product: "workdeck",
		},
	}); err != nil {
		t.Fatalf("todo.add 2026: %v", err)
	}
	if _, err := Dispatch(dir, root, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:   "[2027][goal] 多端协同编排网络",
			Body:    "推进跨端编排",
			Product: "workdeck",
		},
	}); err != nil {
		t.Fatalf("todo.add 2027: %v", err)
	}

	// Initialize built-in annual-review extension pack.
	res, err := Dispatch(dir, root, Input{Action: "extensions.init"})
	if err != nil {
		t.Fatalf("extensions.init: %v", err)
	}
	m := res.(map[string]any)
	if m["extension"] != "annual-review" {
		t.Fatalf("unexpected extension: %v", m["extension"])
	}
	if len(m["created"].([]string)) != 6 {
		t.Fatalf("expected 6 created files, got %v", m["created"])
	}

	// Idempotent second call skips existing files without overwriting.
	res2, err := Dispatch(dir, root, Input{Action: "extensions.init", Proposal: Proposal{Title: "annual-review"}})
	if err != nil {
		t.Fatalf("extensions.init repeat: %v", err)
	}
	m2 := res2.(map[string]any)
	if len(m2["created"].([]string)) != 0 || len(m2["skipped"].([]string)) != 6 {
		t.Fatalf("expected 0 created / 6 skipped, got %+v", m2)
	}

	// Check extensions.list snapshot.
	snapAny, err := Dispatch(dir, root, Input{Action: "extensions.list"})
	if err != nil {
		t.Fatalf("extensions.list: %v", err)
	}
	snap := snapAny.(ExtensionsSnapshot)
	if len(snap.Taxonomy.Categories) < 2 {
		t.Fatalf("expected taxonomy categories, got %+v", snap.Taxonomy)
	}
	if len(snap.Extensions) != 1 || snap.Extensions[0].ID != "annual-review" || !snap.Extensions[0].HasSkill {
		t.Fatalf("unexpected extensions: %+v", snap.Extensions)
	}
	if len(snap.Views) != 1 || snap.Views[0].ID != "annual-plan" {
		t.Fatalf("unexpected views: %+v", snap.Views)
	}

	// Verify views.show groups 2026 and 2027 records into their columns.
	vAny, err := Dispatch(dir, root, Input{Action: "views.show", ID: "annual-plan"})
	if err != nil {
		t.Fatalf("views.show: %v", err)
	}
	v := vAny.(EvaluatedView)
	if v.Total != 2 || len(v.Columns) < 2 {
		t.Fatalf("expected 2 records across 2 columns, got total=%d cols=%d", v.Total, len(v.Columns))
	}
	if v.Columns[0].Name != "2026" || len(v.Columns[0].Records) != 1 {
		t.Fatalf("expected 1 record in 2026 column, got %+v", v.Columns[0])
	}
	if v.Columns[1].Name != "2027" || len(v.Columns[1].Records) != 1 {
		t.Fatalf("expected 1 record in 2027 column, got %+v", v.Columns[1])
	}

	// Verify top-level custom view hot-loading.
	customDir := filepath.Join(dir, "views")
	if err := os.MkdirAll(customDir, 0700); err != nil {
		t.Fatal(err)
	}
	customYAML := "id: by-product\ntitle: 按产品分栏\nlayout: board\ngroup_by: product\nfilter:\n  kind: [todo]\n"
	if err := os.WriteFile(filepath.Join(customDir, "by-product.yaml"), []byte(customYAML), 0600); err != nil {
		t.Fatal(err)
	}
	byProdAny, err := Dispatch(dir, root, Input{Action: "views.show", ID: "by-product"})
	if err != nil {
		t.Fatalf("views.show by-product: %v", err)
	}
	byProd := byProdAny.(EvaluatedView)
	if byProd.Total != 2 || len(byProd.Columns) != 1 || byProd.Columns[0].Name != "workdeck" {
		t.Fatalf("unexpected by-product view: %+v", byProd)
	}
}

func TestTodoClaimReleaseAndOrchestratorHandoff(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}

	recAny, err := Dispatch(dir, root, Input{
		Action: "todo.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title: "[P1][workdeck] 录制 v1.1 演示",
			Body:  "演示扩展引擎与 Orca 一键派工",
		},
	})
	if err != nil {
		t.Fatalf("todo.add: %v", err)
	}
	todo := recAny.(Record)

	// Claim by grok-bot.
	claimedAny, err := Dispatch(dir, root, Input{Action: "todo.claim", ID: todo.ID, Actor: "grok-bot"})
	if err != nil {
		t.Fatalf("todo.claim: %v", err)
	}
	claimed := claimedAny.(Record)
	if claimed.Owner != "grok-bot" {
		t.Fatalf("expected owner=grok-bot, got %q", claimed.Owner)
	}

	// Conflict when another actor tries to claim.
	if _, err := Dispatch(dir, root, Input{Action: "todo.claim", ID: todo.ID, Actor: "codex"}); err == nil {
		t.Fatalf("expected conflict error when claiming already-owned todo")
	}

	// Release and verify owner cleared.
	relAny, err := Dispatch(dir, root, Input{Action: "todo.release", ID: todo.ID, Actor: "grok-bot"})
	if err != nil {
		t.Fatalf("todo.release: %v", err)
	}
	if relAny.(Record).Owner != "" {
		t.Fatalf("expected empty owner after release")
	}

	// Verify Orca and T3 Code push-mode handoff drafts.
	orcaAny, err := Dispatch(dir, root, Input{Action: "agent.draft", ID: todo.ID, Actor: "orca", State: "orca"})
	if err != nil {
		t.Fatalf("agent.draft orca: %v", err)
	}
	orca := orcaAny.(Handoff)
	if !strings.Contains(orca.Command, "orca new") || !strings.Contains(orca.Command, strings.ToLower(todo.ID)) {
		t.Fatalf("unexpected orca command: %q", orca.Command)
	}

	t3Any, err := Dispatch(dir, root, Input{Action: "agent.draft", ID: todo.ID, Actor: "t3code", State: "t3code"})
	if err != nil {
		t.Fatalf("agent.draft t3code: %v", err)
	}
	t3 := t3Any.(Handoff)
	if !strings.Contains(t3.Prompt, "T3 Code") || !strings.Contains(t3.Prompt, todo.ID) {
		t.Fatalf("unexpected t3code prompt: %q", t3.Prompt)
	}
}

func TestTodoClaimRequiresCompletedDependency(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatal(err)
	}
	a := DispatchOrFatal(t, dir, dir, Input{Action: "todo.add", Actor: "human", Proposal: Proposal{Title: "A", Body: "upstream"}}).(Record)
	b := DispatchOrFatal(t, dir, dir, Input{Action: "todo.add", Actor: "human", Proposal: Proposal{
		Title: "B", Body: "downstream", DependsOn: []string{a.ID},
	}}).(Record)
	readTodo := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, filename(b)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	claim := Input{Action: "todo.claim", ID: b.ID, Actor: "codex"}
	before := readTodo()
	if _, err := Dispatch(dir, dir, claim); err == nil {
		t.Error("claim succeeded with incomplete dependency")
	}
	if readTodo() != before {
		t.Error("blocked claim modified the todo file")
	}

	DispatchOrFatal(t, dir, dir, Input{Action: "todo.set", ID: a.ID, State: "completed", Actor: "human"})
	DispatchOrFatal(t, dir, dir, claim)
	got := DispatchOrFatal(t, dir, dir, Input{Action: "show", ID: b.ID}).(Record)
	if got.Owner != claim.Actor {
		t.Fatalf("owner after claim = %q, want %q", got.Owner, claim.Actor)
	}
}
