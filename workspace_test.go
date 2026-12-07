package main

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
		out, e := dispatch(dir, dir, in)
		if e != nil {
			t.Fatal(e)
		}
		return out.(Record)
	}
	todo := run(Input{Action: "todo.add", Proposal: Proposal{Body: "验收工作台"}})
	run(Input{Action: "todo.set", ID: todo.ID, State: "completed", Revision: todo.Revision})
	if _, e := dispatch(dir, dir, Input{Action: "claim", ID: todo.ID, Actor: "worker"}); e == nil {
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
	if _, e = dispatch(dir, dir, Input{Action: "agent.bind", Actor: "bad", Path: "https://claude.ai.example/chat/id"}); e == nil {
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
	out, e := dispatch(restored, dir, Input{Action: "show", ID: todo.ID})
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

func TestBriefCacheReflectsExternalEditsAndDeletion(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	v, err := dispatch(dir, dir, Input{Action: "inbox.add", Proposal: Proposal{Body: "before"}})
	if err != nil {
		t.Fatal(err)
	}
	r := v.(Record)
	path := filepath.Join(dir, filename(r))
	cache := new(briefCache)
	var since string
	query := func() []Record {
		t.Helper()
		out, err := cache.read(dir, Input{Action: "brief", Since: since})
		if err != nil {
			t.Fatal(err)
		}
		response := out.(map[string]any)
		since = response["snapshot"].(string)
		return response["records"].([]Record)
	}
	if query()[0].Body != "before" {
		t.Fatal("missing original")
	}
	same, err := cache.read(dir, Input{Action: "brief", Since: since})
	if err != nil || same.(map[string]string)["snapshot"] != since {
		t.Fatal("unchanged brief not acknowledged", err)
	}
	r.Body = "after"
	data, err := encode(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if query()[0].Body != "after" {
		t.Fatal("stale manual edit")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if len(query()) != 0 || len(cache.previous) != 0 {
		t.Fatal("deleted item retained")
	}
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
		v, err := dispatch(dir, dir, Input{Action: "skills.show", Proposal: Proposal{Title: role}})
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
