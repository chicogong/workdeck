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

	// 1. All 3 bundled skills appear in status
	raw, err := Dispatch(dir, root, Input{Action: "skills.status"})
	if err != nil {
		t.Fatal(err)
	}
	states, ok := raw.([]SkillState)
	if !ok {
		t.Fatalf("expected []SkillState, got %T", raw)
	}
	if len(states) != 3 {
		t.Fatalf("expected 3 bundled skills, got %d", len(states))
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
