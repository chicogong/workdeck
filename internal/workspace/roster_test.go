package workspace

import (
	"testing"
)

func TestRosterLifecycleAndGenericMultiAgentPlan(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// 1. Register 3 diverse agents (headless read-only audit, interactive coder, custom agent).
	a1Any, err := Dispatch(dir, dir, Input{
		Action:           "roster.set",
		ID:               "agy-lite",
		Actor:            "human",
		AgentHarness:     "agy",
		AgentSessionMode: "headless",
		AgentModel:       "gemini-4-hydrogen-low",
		AgentEffort:      "low",
		AgentRoles:       []string{"audit,memory,docs"},
		AgentPriorities:  []string{"P2,P3"},
		AgentReadOnly:    true,
		AgentReadOnlySet: true,
		Proposal:         Proposal{Body: "低额度轻量只读巡检官"},
	})
	if err != nil {
		t.Fatalf("roster.set agy-lite: %v", err)
	}
	a1 := a1Any.(RosterAgentView)
	// Headless agents default to paused + max_daily=2 for quota safety.
	if a1.Status != "paused" || a1.MaxDaily != 2 || !a1.ReadOnly || a1.Model != "gemini-4-hydrogen-low" {
		t.Fatalf("unexpected headless defaults: %+v", a1)
	}

	a2Any, err := Dispatch(dir, dir, Input{
		Action:           "roster.set",
		ID:               "codex-eng",
		Actor:            "human",
		AgentHarness:     "codex",
		AgentSessionMode: "interactive",
		AgentRoles:       []string{"refactor,backend,swift,test"},
		AgentProducts:    []string{"workdeck,aimake-studio"},
		Proposal:         Proposal{Body: "交互式工程重构主力"},
	})
	if err != nil {
		t.Fatalf("roster.set codex-eng: %v", err)
	}
	if a2Any.(RosterAgentView).Status != "active" {
		t.Fatalf("expected interactive agent active by default, got %+v", a2Any)
	}

	if _, err := Dispatch(dir, dir, Input{
		Action:           "roster.set",
		ID:               "custom-writer",
		Actor:            "human",
		AgentHarness:     "custom",
		AgentSessionMode: "interactive",
		AgentRoles:       []string{"content,research"},
		AgentCommandRaw:  `my-agent --prompt "{prompt}"`,
	}); err != nil {
		t.Fatalf("roster.set custom-writer: %v", err)
	}

	// Custom harness without --command must fail cleanly.
	if _, err := Dispatch(dir, dir, Input{
		Action:       "roster.set",
		ID:           "broken-custom",
		AgentHarness: "custom",
	}); err == nil {
		t.Fatal("expected error for custom harness without command")
	}

	// Pause / resume round-trip.
	resumedAny, err := Dispatch(dir, dir, Input{Action: "roster.resume", ID: "agy-lite", Actor: "human"})
	if err != nil || resumedAny.(RosterAgentView).Status != "active" {
		t.Fatalf("roster.resume failed: %+v %v", resumedAny, err)
	}
	pausedAny, err := Dispatch(dir, dir, Input{Action: "roster.pause", ID: "agy-lite", Actor: "human"})
	if err != nil || pausedAny.(RosterAgentView).Status != "paused" {
		t.Fatalf("roster.pause failed: %+v %v", pausedAny, err)
	}

	// 2. Create 3 distinct tasks: a read-only audit, a Swift/Go refactor, and a content research task.
	tAudit := DispatchOrFatal(t, dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "记忆库体检与断链只读巡检",
			Body:     "只读运行 memory doctor 并输出审计报告",
			Product:  "workdeck",
			Priority: "P3",
			Criteria: []string{"输出体检报告"},
		},
	}).(Record)
	tCode := DispatchOrFatal(t, dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "WorkDeck 桌面端侧栏 Swift 重构与单测补齐",
			Body:     "修改 macOS 侧栏并补充 Go 后端单测",
			Product:  "workdeck",
			Priority: "P1",
			Criteria: []string{"make check 全绿"},
		},
	}).(Record)
	tContent := DispatchOrFatal(t, dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "Aimake Seller 发布内容竞品调研报告",
			Body:     "只读对比三个平台的博客与发布转化",
			Product:  "aimake-studio",
			Priority: "P2",
			Criteria: []string{"提交调研对比表"},
		},
	}).(Record)

	// 3. Read-only safety check: if ONLY agy-lite (read_only) is selected, coding task stays unassigned!
	roPlan := DispatchOrFatal(t, dir, dir, Input{
		Action: "roster.plan",
		Agents: []string{"agy-lite"},
	}).(RosterPlanResult)
	if roPlan.Applied {
		t.Fatal("default roster.plan must be dry-run")
	}
	foundUnassignedCode := false
	for _, u := range roPlan.Unassigned {
		if u.TaskID == tCode.ID {
			foundUnassignedCode = true
		}
	}
	if !foundUnassignedCode {
		t.Fatalf("expected coding task %s refused by read-only agent, got plan: %+v", tCode.ID, roPlan)
	}

	// 4. Full 3-agent plan + apply + open-ready.
	applied := DispatchOrFatal(t, dir, dir, Input{
		Action:    "roster.plan",
		Agents:    []string{"agy-lite,codex-eng,custom-writer"},
		Apply:     true,
		AutoReady: true,
		Actor:     "human",
	}).(RosterPlanResult)
	if !applied.Applied || len(applied.Assignments) != 3 || len(applied.Unassigned) != 0 {
		t.Fatalf("unexpected 3-agent applied plan: %+v", applied)
	}
	gotByTask := map[string]string{}
	for _, asgn := range applied.Assignments {
		gotByTask[asgn.TaskID] = asgn.Agent
	}
	if gotByTask[tAudit.ID] != "agy-lite" {
		t.Fatalf("expected audit task -> agy-lite, got %q (%+v)", gotByTask[tAudit.ID], applied.Assignments)
	}
	if gotByTask[tCode.ID] != "codex-eng" {
		t.Fatalf("expected code task -> codex-eng, got %q (%+v)", gotByTask[tCode.ID], applied.Assignments)
	}
	if gotByTask[tContent.ID] != "custom-writer" {
		t.Fatalf("expected content task -> custom-writer, got %q (%+v)", gotByTask[tContent.ID], applied.Assignments)
	}

	// Verify persistence & ready promotion.
	codeAfter := DispatchOrFatal(t, dir, dir, Input{Action: "show", ID: tCode.ID}).(Record)
	if codeAfter.Assignee != "codex-eng" || codeAfter.State != "ready" || codeAfter.SuggestedHarness != "codex" {
		t.Fatalf("expected applied assignment persisted, got %+v", codeAfter)
	}

	// 5. Ad-hoc arbitrary agents (--agents alpha,beta) work without pre-registration & load-balance evenly!
	DispatchOrFatal(t, dir, dir, Input{
		Action:   "add",
		Actor:    "human",
		Proposal: Proposal{Title: "任务 A", Body: "实现功能 A", Priority: "P2", Criteria: []string{"ok"}},
	})
	DispatchOrFatal(t, dir, dir, Input{
		Action:   "add",
		Actor:    "human",
		Proposal: Proposal{Title: "任务 B", Body: "实现功能 B", Priority: "P2", Criteria: []string{"ok"}},
	})
	adhoc := DispatchOrFatal(t, dir, dir, Input{
		Action: "roster.plan",
		Agents: []string{"alpha", "beta"},
	}).(RosterPlanResult)
	if len(adhoc.Assignments) != 2 || adhoc.LoadSummary["alpha"] != 1 || adhoc.LoadSummary["beta"] != 1 {
		t.Fatalf("expected balanced 1/1 load across ad-hoc agents, got %+v", adhoc)
	}

	// 6. Remove agent cleanly.
	if _, err := Dispatch(dir, dir, Input{Action: "roster.remove", ID: "custom-writer", Actor: "human"}); err != nil {
		t.Fatalf("roster.remove failed: %v", err)
	}
	listAfter := DispatchOrFatal(t, dir, dir, Input{Action: "roster.list"}).(RosterListResult)
	if listAfter.Total != 2 {
		t.Fatalf("expected 2 agents after remove, got %d", listAfter.Total)
	}
}
