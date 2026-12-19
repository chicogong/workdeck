package workspace

import (
	"strings"
	"testing"
)

func TestDoctorAndSetupIdempotentBootstrap(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	t.Setenv("WORKDECK_WORKER_STATE_DIR", stateDir)
	t.Setenv("WORKDECK_NOTIFIERS_CONFIG", dir+"/missing-notifiers.yaml")

	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// 1. Doctor runs strictly read-only and returns structured report.
	docAny, err := Dispatch(dir, dir, Input{Action: "doctor"})
	if err != nil {
		t.Fatalf("doctor failed: %v", err)
	}
	doc := docAny.(DoctorReport)
	if doc.Workspace != dir || len(doc.Harnesses) < 6 {
		t.Fatalf("unexpected doctor report: %+v", doc)
	}
	var geminiProbe *HarnessProbe
	for i := range doc.Harnesses {
		if doc.Harnesses[i].Harness == "gemini" {
			geminiProbe = &doc.Harnesses[i]
			break
		}
	}
	if geminiProbe == nil || !geminiProbe.Optional || !strings.Contains(geminiProbe.RoleHint, "agy") {
		t.Fatalf("expected gemini probe to be marked optional with agy guidance, got %+v", geminiProbe)
	}

	// 2. Setup dry-run does not mutate roster or install skills.
	dryAny, err := Dispatch(dir, dir, Input{Action: "setup"})
	if err != nil {
		t.Fatalf("setup dry-run failed: %v", err)
	}
	dry := dryAny.(SetupReport)
	if dry.Applied {
		t.Fatal("default setup must be dry-run")
	}

	// 3. Setup --apply installs bundled skills and preserves pre-existing custom roster agents.
	DispatchOrFatal(t, dir, dir, Input{
		Action:           "roster.set",
		ID:               "codex",
		Actor:            "human",
		AgentHarness:     "codex",
		AgentSessionMode: "interactive",
		Proposal:         Proposal{Body: "用户自定义说明"},
	})
	appAny, err := Dispatch(dir, dir, Input{Action: "setup", Apply: true, Actor: "human"})
	if err != nil {
		t.Fatalf("setup --apply failed: %v", err)
	}
	app := appAny.(SetupReport)
	if !app.Applied {
		t.Fatal("expected applied=true")
	}
	// Verify custom codex profile was NOT overwritten.
	roster := DispatchOrFatal(t, dir, dir, Input{Action: "roster.list"}).(RosterListResult)
	foundCustom := false
	for _, a := range roster.Agents {
		if a.Name == "codex" && a.Description == "用户自定义说明" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected setup --apply to preserve custom codex profile, got %+v", roster.Agents)
	}
	// Verify all 3 bundled skills are synced after setup --apply.
	for _, sk := range skillStatusWithRoot(dir, dir) {
		if !sk.Matches {
			t.Fatalf("expected skill %s synced after setup --apply, got %+v", sk.Name, sk)
		}
	}
}
