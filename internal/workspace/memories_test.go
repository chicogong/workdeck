package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillsInstallUpdateUninstallRootAndData(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// 1. All 4 bundled skills appear in status
	raw, err := Dispatch(dir, root, Input{Action: "skills.status"})
	if err != nil {
		t.Fatal(err)
	}
	states, ok := raw.([]SkillState)
	if !ok {
		t.Fatalf("expected []SkillState, got %T", raw)
	}
	if len(states) != 4 {
		t.Fatalf("expected 4 bundled skills, got %d", len(states))
	}
	if states[3].Name != "workspace-onboarding" {
		t.Fatalf("expected 4th skill workspace-onboarding, got %s", states[3].Name)
	}
	if states[2].Name != "workspace-memory" {
		t.Fatalf("expected 3rd skill workspace-memory, got %s", states[2].Name)
	}

	// 2. Install workspace-memory into workspace root (.agents/skills/)
	raw, err = Dispatch(dir, root, Input{Action: "skills.install", Proposal: Proposal{Title: "workspace-memory"}, State: "root"})
	if err != nil {
		t.Fatal(err)
	}
	states = raw.([]SkillState)
	if states[2].Scope != "工作区根目录" || !states[2].Matches || !states[2].CanUninstall {
		t.Fatalf("unexpected root skill state: %+v", states[2])
	}
	rootSkillPath := filepath.Join(root, ".agents", "skills", "workspace-memory", "SKILL.md")
	if _, err := os.Stat(rootSkillPath); err != nil {
		t.Fatalf("expected skill installed at %s: %v", rootSkillPath, err)
	}

	// 3. Simulate local drift -> matches becomes false -> update restores matches
	if err := os.WriteFile(rootSkillPath, []byte("# outdated\n"), 0644); err != nil {
		t.Fatal(err)
	}
	states = skillStatusWithRoot(dir, root)
	if states[2].Matches {
		t.Fatal("expected matches=false after local edit")
	}
	if _, err := Dispatch(dir, root, Input{Action: "skills.install", Proposal: Proposal{Title: "workspace-memory"}, State: "root"}); err == nil {
		t.Fatal("expected non-force install to refuse overwriting modified skill")
	}
	raw, err = Dispatch(dir, root, Input{Action: "skills.install", Proposal: Proposal{Title: "workspace-memory"}, State: "root:update"})
	if err != nil {
		t.Fatalf("expected root:update to succeed: %v", err)
	}
	states = raw.([]SkillState)
	if !states[2].Matches {
		t.Fatal("expected matches=true after root:update")
	}

	// 4. Uninstall workspace-memory cleanly
	raw, err = Dispatch(dir, root, Input{Action: "skills.uninstall", Proposal: Proposal{Title: "workspace-memory"}})
	if err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	states = raw.([]SkillState)
	if states[2].Scope != "" || states[2].CanUninstall {
		t.Fatalf("expected uninstalled state, got %+v", states[2])
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "workspace-memory")); !os.IsNotExist(err) {
		t.Fatalf("expected skill directory removed, err=%v", err)
	}

	// 5. Symlink uninstall only removes the symlink and cleans workspace data copy
	targetDir := filepath.Join(dir, ".agents", "skills", "workspace-worker")
	if _, err := Dispatch(dir, root, Input{Action: "skills.install", Proposal: Proposal{Title: "workspace-worker"}, State: "data"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".agents", "skills"), 0755); err != nil {
		t.Fatal(err)
	}
	symlinkPath := filepath.Join(root, ".agents", "skills", "workspace-worker")
	if err := os.Symlink(targetDir, symlinkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, root, Input{Action: "skills.uninstall", Proposal: Proposal{Title: "workspace-worker"}}); err != nil {
		t.Fatalf("uninstall symlink failed: %v", err)
	}
	if _, err := os.Lstat(symlinkPath); !os.IsNotExist(err) {
		t.Fatalf("expected root symlink removed")
	}
	if _, err := os.Stat(filepath.Join(targetDir, "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("expected data dir skill also cleaned on uninstall")
	}
}

func TestMemoryWorkbenchLifecycle(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "memories"), 0755); err != nil {
		t.Fatal(err)
	}

	// Create two user original files inside workspace root
	globalDoc := filepath.Join(root, "AGENTS.md")
	personalDoc := filepath.Join(root, "personal-notes.md")
	if err := os.WriteFile(globalDoc, []byte("# Global Rules\nUse Go 1.25.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(personalDoc, []byte("# Personal Secret\nMy resume draft.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	linksYAML := `version: 1
links:
  - id: global-rules
    title: Workspace Rules
    source_type: local_file
    path: $WORKSPACE_ROOT/AGENTS.md
    domain: global
    inject_mode: always
    access: read_only
    summary: Core repo rules
  - id: personal-notes
    title: Personal Notes
    source_type: local_file
    path: $WORKSPACE_ROOT/personal-notes.md
    domain: personal
    inject_mode: on_demand
    access: read_only
    summary: Private notes
  - id: missing-doc
    title: Missing File
    source_type: local_file
    path: $WORKSPACE_ROOT/does-not-exist.md
    domain: open-source
    inject_mode: manual
    access: read_only
`
	if err := os.WriteFile(filepath.Join(dir, "memories", "links.yaml"), []byte(linksYAML), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. memory.list with and without domain filter
	raw, err := Dispatch(dir, root, Input{Action: "memory.list"})
	if err != nil {
		t.Fatal(err)
	}
	res := raw.(MemoryListResult)
	if len(res.Links) != 3 {
		t.Fatalf("expected 3 memory links, got %d", len(res.Links))
	}
	if !res.Links[0].Exists || !res.Links[1].Exists || res.Links[2].Exists {
		t.Fatalf("unexpected exists flags: %+v", res.Links)
	}

	raw, err = Dispatch(dir, root, Input{Action: "memory.list", Target: "open-source"})
	if err != nil {
		t.Fatal(err)
	}
	filtered := raw.(MemoryListResult)
	if len(filtered.Links) != 2 { // global + open-source
		t.Fatalf("expected 2 links for open-source domain (global+open-source), got %d", len(filtered.Links))
	}

	// 2. memory.show reads original file
	raw, err = Dispatch(dir, root, Input{Action: "memory.show", ID: "global-rules"})
	if err != nil {
		t.Fatal(err)
	}
	shown := raw.(map[string]any)
	if !strings.Contains(shown["body"].(string), "Use Go 1.25.") {
		t.Fatalf("unexpected shown content: %q", shown["body"])
	}

	// 3. memory.set switches inject_mode and validates invalid mode
	if _, err := Dispatch(dir, root, Input{Action: "memory.set", ID: "personal-notes", State: "bogus"}); err == nil {
		t.Fatal("expected error for invalid inject_mode")
	}
	raw, err = Dispatch(dir, root, Input{Action: "memory.set", ID: "personal-notes", State: "always"})
	if err != nil {
		t.Fatal(err)
	}
	updated := raw.(MemoryListResult)
	if updated.Links[1].InjectMode != "always" {
		t.Fatalf("expected always, got %s", updated.Links[1].InjectMode)
	}

	// 4. memory.assemble enforces domain isolation (open-source MUST NOT include personal-notes)
	raw, err = Dispatch(dir, root, Input{Action: "memory.assemble", Target: "open-source"})
	if err != nil {
		t.Fatal(err)
	}
	assembled := raw.(map[string]any)["text"].(string)
	if !strings.Contains(assembled, "Use Go 1.25.") {
		t.Fatalf("expected global-rules in open-source assembly, got %q", assembled)
	}
	if strings.Contains(assembled, "My resume draft.") {
		t.Fatalf("domain isolation violated: personal-notes leaked into open-source assembly")
	}

	// 5. memory.propose writes only to _inbox.md and leaves originals untouched
	if _, err := Dispatch(dir, root, Input{
		Action:   "memory.propose",
		Proposal: Proposal{Title: "Prefer table-driven Go tests", Body: "Keep unit tests concise and parallel-safe."},
		Target:   "open-source",
		Actor:    "gemini",
	}); err != nil {
		t.Fatal(err)
	}
	raw, err = Dispatch(dir, root, Input{Action: "memory.inbox"})
	if err != nil {
		t.Fatal(err)
	}
	inboxText := raw.(map[string]any)["body"].(string)
	if !strings.Contains(inboxText, "Prefer table-driven Go tests") || !strings.Contains(inboxText, "actor: gemini") {
		t.Fatalf("unexpected inbox content: %q", inboxText)
	}

	// 6. memory.add and memory.remove manage links.yaml atomically
	raw, err = Dispatch(dir, root, Input{
		Action:    "memory.add",
		ID:        "design-doc",
		Proposal:  Proposal{Title: "Design Doc", Body: "External architecture note"},
		SourceURL: "https://example.com/design",
		Target:    "open-source",
		State:     "manual",
	})
	if err != nil {
		t.Fatalf("memory.add failed: %v", err)
	}
	afterAdd := raw.(MemoryListResult)
	if len(afterAdd.Links) != 4 || afterAdd.Links[3].SourceType != "web_url" || !afterAdd.Links[3].Exists {
		t.Fatalf("unexpected links after add: %+v", afterAdd.Links)
	}
	if _, err := Dispatch(dir, root, Input{
		Action:    "memory.add",
		ID:        "design-doc",
		Proposal:  Proposal{Title: "Duplicate"},
		SourceURL: "https://example.com/dup",
	}); err == nil {
		t.Fatal("expected duplicate ID error")
	}
	raw, err = Dispatch(dir, root, Input{Action: "memory.remove", ID: "design-doc"})
	if err != nil {
		t.Fatalf("memory.remove failed: %v", err)
	}
	afterRemove := raw.(MemoryListResult)
	if len(afterRemove.Links) != 3 {
		t.Fatalf("expected 3 links after remove, got %d", len(afterRemove.Links))
	}

	// 7. Strict domain validation and ~/ path resolution
	if _, err := Dispatch(dir, root, Input{Action: "memory.list", Target: "bad-domain"}); err == nil {
		t.Fatal("expected invalid domain error on memory.list")
	}
	if _, err := Dispatch(dir, root, Input{Action: "memory.assemble", Target: "bad-domain"}); err == nil {
		t.Fatal("expected invalid domain error on memory.assemble")
	}
	if _, err := Dispatch(dir, root, Input{Action: "memory.propose", Proposal: Proposal{Body: "x"}, Target: "bad-domain"}); err == nil {
		t.Fatal("expected invalid domain error on memory.propose")
	}
	emptyAsm, err := Dispatch(dir, root, Input{Action: "memory.assemble", Query: "nonexistent-id"})
	if err != nil {
		t.Fatal(err)
	}
	if ids := emptyAsm.(map[string]any)["ids"].([]string); ids == nil || len(ids) != 0 {
		t.Fatalf("expected non-nil empty ids slice, got %#v", ids)
	}

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	homeDoc := filepath.Join(fakeHome, "memo.md")
	if err := os.WriteFile(homeDoc, []byte("Home pointer content"), 0644); err != nil {
		t.Fatal(err)
	}
	raw, err = Dispatch(dir, root, Input{
		Action:   "memory.add",
		ID:       "home-memo",
		Proposal: Proposal{Title: "Home Memo"},
		Path:     "~/memo.md",
		Target:   "personal",
	})
	if err != nil {
		t.Fatalf("memory.add ~/ failed: %v", err)
	}
	shownHome, err := Dispatch(dir, root, Input{Action: "memory.show", ID: "home-memo"})
	if err != nil {
		t.Fatal(err)
	}
	if shownHome.(map[string]any)["resolved_path"] != homeDoc || shownHome.(map[string]any)["body"] != "Home pointer content" {
		t.Fatalf("unexpected ~/ resolution: %+v", shownHome)
	}
}

func TestMemoryInboxStructuredLifecycleAndPromote(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	userFile := filepath.Join(root, "GUIDE.md")
	userOrig := "# Guide\nNever mutate me.\n"
	if err := os.WriteFile(userFile, []byte(userOrig), 0644); err != nil {
		t.Fatal(err)
	}

	// Stage 3 entries via memory.propose (including multiline note).
	p1Any, err := Dispatch(dir, root, Input{
		Action:   "memory.propose",
		ID:       "TASK-101",
		Proposal: Proposal{Title: "Table-driven Go tests", Body: "Prefer subtests with t.Parallel().\nAlways run go test -race."},
		Target:   "open-source",
		Actor:    "cursor",
	})
	if err != nil {
		t.Fatalf("propose 1 failed: %v", err)
	}
	p2Any, err := Dispatch(dir, root, Input{
		Action:   "memory.propose",
		ID:       "TASK-102",
		Proposal: Proposal{Title: "Guide pointer candidate", Body: "Link to GUIDE.md for onboarding"},
		Target:   "global",
		Actor:    "gemini",
	})
	if err != nil {
		t.Fatalf("propose 2 failed: %v", err)
	}
	p3Any, err := Dispatch(dir, root, Input{
		Action:   "memory.propose",
		Proposal: Proposal{Title: "Stale scratch note", Body: "Drop this entry later"},
		Target:   "personal",
		Actor:    "codex",
	})
	if err != nil {
		t.Fatalf("propose 3 failed: %v", err)
	}

	id1 := p1Any.(map[string]any)["inbox_id"].(string)
	id2 := p2Any.(map[string]any)["inbox_id"].(string)
	id3 := p3Any.(map[string]any)["inbox_id"].(string)
	if len(id1) != 8 || len(id2) != 8 || len(id3) != 8 || id1 == id2 || id2 == id3 {
		t.Fatalf("expected distinct 8-hex deterministic inbox IDs, got %q, %q, %q", id1, id2, id3)
	}

	// Inspect structured items alongside backward-compatible fields.
	inbox1 := DispatchOrFatal(t, dir, root, Input{Action: "memory.inbox"}).(map[string]any)
	if inbox1["inbox_count"] != 3 {
		t.Fatalf("expected inbox_count=3, got %v", inbox1["inbox_count"])
	}
	items := inbox1["items"].([]MemoryInboxItem)
	if len(items) != 3 {
		t.Fatalf("expected 3 structured items, got %d", len(items))
	}
	if items[0].ID != id1 || items[0].Title != "Table-driven Go tests" || items[0].Domain != "open-source" || items[0].Actor != "cursor" || items[0].Source != "TASK-101" || !strings.Contains(items[0].Body, "Always run go test -race.") {
		t.Fatalf("unexpected parsed item[0]: %+v", items[0])
	}
	// Deterministic parsing: second read yields exact same IDs.
	inboxAgain := DispatchOrFatal(t, dir, root, Input{Action: "memory.inbox"}).(map[string]any)
	itemsAgain := inboxAgain["items"].([]MemoryInboxItem)
	for i := range items {
		if items[i].ID != itemsAgain[i].ID {
			t.Fatalf("inbox ID not deterministic at index %d: %s vs %s", i, items[i].ID, itemsAgain[i].ID)
		}
	}

	// 1. Promote item 1 as default inline with custom ID, mode, domain override, and tags.
	prom1 := DispatchOrFatal(t, dir, root, Input{
		Action: "memory.promote",
		ID:     id1,
		LinkID: "go-test-rules",
		Target: "open-source",
		State:  "always",
		Tags:   []string{"go, testing", "Testing"},
	}).(map[string]any)
	if prom1["id"] != "go-test-rules" || prom1["inbox_count"] != 2 {
		t.Fatalf("unexpected promote 1 result: %+v", prom1)
	}
	promotedView := prom1["promoted"].(MemoryLinkView)
	if promotedView.SourceType != "inline" || promotedView.InjectMode != "always" || !promotedView.Exists || len(promotedView.Tags) != 2 {
		t.Fatalf("unexpected promoted inline link: %+v", promotedView)
	}
	// Remaining items keep their deterministic IDs unchanged.
	remItems := prom1["items"].([]MemoryInboxItem)
	if len(remItems) != 2 || remItems[0].ID != id2 || remItems[1].ID != id3 {
		t.Fatalf("remaining inbox items changed unexpectedly: %+v", remItems)
	}

	// 2. Promote item 2 as local_file pointer.
	prom2 := DispatchOrFatal(t, dir, root, Input{
		Action: "memory.promote",
		ID:     id2,
		Path:   "$WORKSPACE_ROOT/GUIDE.md",
		Tags:   []string{"docs", "onboarding"},
	}).(map[string]any)
	pv2 := prom2["promoted"].(MemoryLinkView)
	if pv2.SourceType != "local_file" || pv2.ResolvedPath != userFile || !pv2.Exists || pv2.InjectMode != "on_demand" {
		t.Fatalf("unexpected promoted local_file link: %+v", pv2)
	}

	// Promoting missing ID or duplicate custom ID fails cleanly without mutating inbox.
	if _, err := Dispatch(dir, root, Input{Action: "memory.promote", ID: "deadbeef"}); err == nil {
		t.Fatal("expected error promoting missing inbox ID")
	}
	if _, err := Dispatch(dir, root, Input{Action: "memory.promote", ID: id3, LinkID: "go-test-rules"}); err == nil {
		t.Fatal("expected duplicate link ID error on promote")
	}

	// 3. Drop item 3 cleanly.
	dropped := DispatchOrFatal(t, dir, root, Input{Action: "memory.inbox.drop", ID: id3}).(map[string]any)
	if dropped["inbox_count"] != 0 || len(dropped["items"].([]MemoryInboxItem)) != 0 {
		t.Fatalf("expected empty inbox after drop, got %+v", dropped)
	}
	if _, err := Dispatch(dir, root, Input{Action: "memory.inbox.drop", ID: id3}); err == nil {
		t.Fatal("expected error dropping already-removed inbox ID")
	}

	// 4. Add two more entries and clear all with memory.inbox.clear.
	DispatchOrFatal(t, dir, root, Input{Action: "memory.propose", Proposal: Proposal{Title: "Temp A", Body: "A"}})
	DispatchOrFatal(t, dir, root, Input{Action: "memory.propose", Proposal: Proposal{Title: "Temp B", Body: "B"}})
	cleared := DispatchOrFatal(t, dir, root, Input{Action: "memory.inbox.clear"}).(map[string]any)
	if cleared["cleared"] != 2 || cleared["inbox_count"] != 0 {
		t.Fatalf("unexpected inbox clear result: %+v", cleared)
	}
	// Links and original user file are untouched.
	afterClearList := DispatchOrFatal(t, dir, root, Input{Action: "memory.list"}).(MemoryListResult)
	if len(afterClearList.Links) != 2 {
		t.Fatalf("expected 2 promoted links preserved, got %d", len(afterClearList.Links))
	}
	gotUser, err := os.ReadFile(userFile)
	if err != nil || string(gotUser) != userOrig {
		t.Fatalf("original user file was modified: err=%v, got=%q", err, string(gotUser))
	}
}

func TestMemoryListFiltersAndDoctor(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".workdeck")
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	okFile := filepath.Join(root, "ARCH.md")
	okOrig := "# Architecture\nClean boundaries.\n"
	if err := os.WriteFile(okFile, []byte(okOrig), 0644); err != nil {
		t.Fatal(err)
	}

	DispatchOrFatal(t, dir, root, Input{
		Action:   "memory.add",
		ID:       "arch-doc",
		Proposal: Proposal{Title: "Architecture Notes", Body: "System design overview"},
		Path:     "$WORKSPACE_ROOT/ARCH.md",
		Target:   "open-source",
		State:    "always",
		Tags:     []string{"Go", "architecture"},
	})
	DispatchOrFatal(t, dir, root, Input{
		Action:   "memory.add",
		ID:       "broken-doc",
		Proposal: Proposal{Title: "Broken Spec", Body: "Old moved file"},
		Path:     "$WORKSPACE_ROOT/MISSING.md",
		Target:   "open-source",
		State:    "on_demand",
		Tags:     []string{"spec"},
	})
	DispatchOrFatal(t, dir, root, Input{
		Action:    "memory.add",
		ID:        "ext-ref",
		Proposal:  Proposal{Title: "External RFC", Body: "MCP protocol spec"},
		SourceURL: "https://example.com/mcp",
		Target:    "global",
		State:     "manual",
		Tags:      []string{"mcp", "go"},
	})
	DispatchOrFatal(t, dir, root, Input{
		Action:   "memory.add",
		ID:       "inline-tip",
		Proposal: Proposal{Title: "Quick Tip", Body: "Run make check before PR"},
		Target:   "work",
		State:    "on_demand",
		Tags:     []string{"ci"},
	})

	// 1. Tag filter (case-insensitive)
	byTag := DispatchOrFatal(t, dir, root, Input{Action: "memory.list", Tag: "GO"}).(MemoryListResult)
	if len(byTag.Links) != 2 {
		t.Fatalf("expected 2 links tagged Go/go, got %d: %+v", len(byTag.Links), byTag.Links)
	}

	// 2. Query filter (matches title/summary/id/path/url/tags case-insensitively)
	byQ := DispatchOrFatal(t, dir, root, Input{Action: "memory.list", Query: "protocol"}).(MemoryListResult)
	if len(byQ.Links) != 1 || byQ.Links[0].ID != "ext-ref" {
		t.Fatalf("expected ext-ref from query 'protocol', got %+v", byQ.Links)
	}
	byQPath := DispatchOrFatal(t, dir, root, Input{Action: "memory.list", Query: "ARCH.md"}).(MemoryListResult)
	if len(byQPath.Links) != 1 || byQPath.Links[0].ID != "arch-doc" {
		t.Fatalf("expected arch-doc from query 'ARCH.md', got %+v", byQPath.Links)
	}

	// 3. Broken filter returns ONLY local_file entries with exists == false
	byBroken := DispatchOrFatal(t, dir, root, Input{Action: "memory.list", BrokenOnly: true}).(MemoryListResult)
	if len(byBroken.Links) != 1 || byBroken.Links[0].ID != "broken-doc" {
		t.Fatalf("expected only broken-doc from --broken, got %+v", byBroken.Links)
	}

	// 4. Composed filters (domain + tag + query)
	composed := DispatchOrFatal(t, dir, root, Input{Action: "memory.list", Target: "open-source", Tag: "go", Query: "design"}).(MemoryListResult)
	if len(composed.Links) != 1 || composed.Links[0].ID != "arch-doc" {
		t.Fatalf("unexpected composed filter result: %+v", composed.Links)
	}

	// 5. Doctor on registry with 1 broken local_file
	doc1 := DispatchOrFatal(t, dir, root, Input{Action: "memory.doctor"}).(MemoryDoctorResult)
	if doc1.Healthy || doc1.Summary.TotalLinks != 4 || doc1.Summary.HealthyLinks != 3 || doc1.Summary.BrokenLinks != 1 || doc1.Summary.MissingFiles != 1 {
		t.Fatalf("unexpected doctor summary: %+v", doc1.Summary)
	}
	if len(doc1.Issues) != 1 || doc1.Issues[0].Code != "missing_file" || doc1.Issues[0].LinkID != "broken-doc" {
		t.Fatalf("unexpected doctor issues: %+v", doc1.Issues)
	}

	// 6. Doctor audits malformed/duplicate/invalid links.yaml read-only
	badYAML := `version: 1
links:
  - id: arch-doc
    title: Valid Doc
    domain: global
    source_type: local_file
    path: $WORKSPACE_ROOT/ARCH.md
    inject_mode: always
    access: read_only
  - id: arch-doc
    title: Duplicate ID
    domain: bad-domain
    source_type: local_file
    path: ""
    inject_mode: bogus-mode
    access: read_write
  - id: bad-url
    title: ""
    domain: open-source
    source_type: web_url
    url: ftp://invalid.example
    inject_mode: manual
  - id: empty-inline
    title: Empty Inline
    domain: work
    source_type: inline
    inject_mode: on_demand
`
	linksPath := filepath.Join(dir, "memories", "links.yaml")
	if err := os.WriteFile(linksPath, []byte(badYAML), 0644); err != nil {
		t.Fatal(err)
	}
	doc2 := DispatchOrFatal(t, dir, root, Input{Action: "memory.doctor"}).(MemoryDoctorResult)
	if doc2.Healthy {
		t.Fatal("expected unhealthy doctor result for broken links.yaml")
	}
	if doc2.Summary.DuplicateIDs != 1 || doc2.Summary.MissingFiles != 1 || doc2.Summary.ErrorCount < 5 || doc2.Summary.WarningCount < 3 {
		t.Fatalf("unexpected comprehensive doctor summary: %+v, issues=%+v", doc2.Summary, doc2.Issues)
	}
	codes := map[string]bool{}
	for _, iss := range doc2.Issues {
		codes[iss.Code] = true
	}
	for _, wantCode := range []string{"duplicate_id", "invalid_domain", "invalid_mode", "empty_path", "non_readonly_access", "empty_title", "invalid_url", "empty_inline"} {
		if !codes[wantCode] {
			t.Fatalf("expected diagnostic code %q in %+v", wantCode, doc2.Issues)
		}
	}
	// Verify doctor left both links.yaml and user original file untouched.
	afterLinks, err := os.ReadFile(linksPath)
	if err != nil || string(afterLinks) != badYAML {
		t.Fatal("memory.doctor must be strictly read-only on links.yaml")
	}
	afterOrig, err := os.ReadFile(okFile)
	if err != nil || string(afterOrig) != okOrig {
		t.Fatal("memory.doctor must never touch original user files")
	}
}

func TestParseInboxIgnoresFencedCodeBlocks(t *testing.T) {
	raw := `# WorkDeck Memory Staging Inbox

每条待审记录按以下格式追加：

` + "```markdown" + `
## [YYYY-MM-DD] <简短标题>
- domain: global
- note: <示例模板，不应被识别为真实待审项>
` + "```" + `

## [2026-12-18] 真实踩坑条目
- domain: workdeck
- source: TASK-123
- actor: agy
- note: 外层真实条目，包含代码块示例：

~~~markdown
## [2026-01-01] 代码块内的伪标题
~~~
`
	header, sections := parseInboxMarkdown(raw)
	if !strings.Contains(header, "## [YYYY-MM-DD] <简短标题>") {
		t.Fatalf("expected fenced template preserved in header, got:\n%s", header)
	}
	if len(sections) != 1 {
		t.Fatalf("expected exactly 1 real inbox entry, got %d: %+v", len(sections), sections)
	}
	if sections[0].item.Title != "真实踩坑条目" || sections[0].item.Domain != "workdeck" {
		t.Fatalf("unexpected parsed section: %+v", sections[0].item)
	}
	if !strings.Contains(sections[0].item.Body, "## [2026-01-01] 代码块内的伪标题") {
		t.Fatalf("expected inner fenced block kept inside body, got:\n%s", sections[0].item.Body)
	}

	// Header-only template file should yield 0 inbox entries.
	templateOnly := strings.Split(raw, "## [2026-12-18]")[0]
	_, empty := parseInboxMarkdown(templateOnly)
	if len(empty) != 0 {
		t.Fatalf("expected 0 entries for header-only template, got %d: %+v", len(empty), empty)
	}
}

func DispatchOrFatal(t *testing.T, dir, root string, in Input) any {
	t.Helper()
	out, err := Dispatch(dir, root, in)
	if err != nil {
		t.Fatalf("Dispatch(%s) failed: %v", in.Action, err)
	}
	return out
}
