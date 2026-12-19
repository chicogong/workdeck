package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncInitNonDestructiveAndHooks(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}
	// Pre-populate a custom AGENTS.md and a real user TODO to verify non-destructive behavior.
	customAgents := "# My Custom Team Rules\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(customAgents), 0644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "todo.add", Proposal: Proposal{Title: "Real TODO", Body: "Keep me"}, Actor: "human"}); err != nil {
		t.Fatalf("todo.add: %v", err)
	}

	resAny, err := Dispatch(dir, dir, Input{Action: "sync", State: "init"})
	if err != nil {
		t.Fatalf("sync init: %v", err)
	}
	res := resAny.(map[string]any)
	if res["initialized"] != true {
		t.Fatalf("expected initialized=true, got %#v", res)
	}
	if res["hooks_configured"] != true {
		t.Fatalf("expected hooks_configured=true, got %#v", res)
	}

	// Custom AGENTS.md must remain untouched.
	gotAgents, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil || string(gotAgents) != customAgents {
		t.Fatalf("AGENTS.md was overwritten: got %q err %v", string(gotAgents), err)
	}
	// Governance files must exist and use workdeck@latest in validate workflow.
	for _, rel := range []string{".gitignore", ".githooks/pre-push", "attachments/.gitkeep", ".github/workflows/validate.yml"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
	}
	wfBytes, err := os.ReadFile(filepath.Join(dir, ".github/workflows/validate.yml"))
	if err != nil || !strings.Contains(string(wfBytes), "workdeck@latest") {
		t.Fatalf("expected validate.yml to reference workdeck@latest, got %q (%v)", string(wfBytes), err)
	}
	// core.hooksPath must be configured.
	out, err := exec.Command("git", "-C", dir, "config", "--get", "core.hooksPath").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != ".githooks" {
		t.Fatalf("expected core.hooksPath=.githooks, got %q (%v)", string(out), err)
	}
}

func TestExamplesSeedAndClearPreservesRealData(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}
	realAny, err := Dispatch(dir, dir, Input{Action: "todo.add", Proposal: Proposal{Title: "真实待办", Body: "绝不能被清空示例误删"}, Actor: "human"})
	if err != nil {
		t.Fatalf("todo.add: %v", err)
	}
	realID := realAny.(Record).ID

	// Seed examples first time.
	seed1Any, err := Dispatch(dir, dir, Input{Action: "examples.seed"})
	if err != nil {
		t.Fatalf("examples.seed: %v", err)
	}
	if seed1Any.(map[string]any)["seeded"].(int) != len(exampleRecordIDs) {
		t.Fatalf("unexpected seeded count: %#v", seed1Any)
	}

	// Idempotent second seed.
	seed2Any, err := Dispatch(dir, dir, Input{Action: "examples.seed"})
	if err != nil {
		t.Fatalf("examples.seed 2nd: %v", err)
	}
	if seed2Any.(map[string]any)["seeded"].(int) != 0 {
		t.Fatalf("expected 0 seeded on 2nd run, got %#v", seed2Any)
	}

	// Brief must succeed with all examples + real record.
	briefAny, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatalf("brief with examples: %v", err)
	}
	recs := briefAny.(map[string]any)["records"].([]Record)
	if len(recs) != len(exampleRecordIDs)+1 {
		t.Fatalf("expected %d records, got %d", len(exampleRecordIDs)+1, len(recs))
	}

	// Clear examples must remove ONLY examples and keep real TODO intact.
	clearAny, err := Dispatch(dir, dir, Input{Action: "examples.clear"})
	if err != nil {
		t.Fatalf("examples.clear: %v", err)
	}
	if clearAny.(map[string]any)["removed"].(int) != len(exampleRecordIDs) {
		t.Fatalf("unexpected removed count: %#v", clearAny)
	}
	briefAfter, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatalf("brief after clear: %v", err)
	}
	recsAfter := briefAfter.(map[string]any)["records"].([]Record)
	if len(recsAfter) != 1 || recsAfter[0].ID != realID {
		t.Fatalf("real record not preserved cleanly: %#v", recsAfter)
	}
}
