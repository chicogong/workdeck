package workspace

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkerQuotaGatesCustomHarnessAndDaemonPlist(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	t.Setenv("WORKDECK_WORKER_STATE_DIR", stateDir)

	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// Register a headless custom agent (defaults to paused + max_daily=2) and an interactive coder.
	DispatchOrFatal(t, dir, dir, Input{
		Action:           "roster.set",
		ID:               "lite-bot",
		Actor:            "human",
		AgentHarness:     "custom",
		AgentSessionMode: "headless",
		AgentReadOnly:    true,
		AgentReadOnlySet: true,
		AgentMaxDaily:    1,
		AgentMaxDailySet: true,
		AgentCommandRaw:  `/bin/sh -c "printf 'ran {task_id} for {agent}\n'"`,
	})
	DispatchOrFatal(t, dir, dir, Input{
		Action:           "roster.set",
		ID:               "coder-tui",
		Actor:            "human",
		AgentHarness:     "codex",
		AgentSessionMode: "interactive",
	})

	// Add and open a ready task assigned to lite-bot.
	task := DispatchOrFatal(t, dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "只读体检任务",
			Body:     "执行巡检",
			Priority: "P2",
			Criteria: []string{"完成"},
		},
	}).(Record)
	DispatchOrFatal(t, dir, dir, Input{Action: "update", ID: task.ID, Proposal: Proposal{Assignee: "lite-bot"}, AssignSet: true, Actor: "human"})
	DispatchOrFatal(t, dir, dir, Input{Action: "ready", ID: task.ID, Actor: "human"})

	// 1. Default status is paused -> worker.run must skip with 0 tokens.
	pausedRes := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "lite-bot"}).(WorkerRunResult)
	if pausedRes.Status != "paused" || pausedRes.RunsToday != 0 {
		t.Fatalf("expected paused with 0 runs, got %+v", pausedRes)
	}

	// 2. Dry-run previews task without claiming or incrementing budget.
	dryRes := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "lite-bot", DryRun: true}).(WorkerRunResult)
	if dryRes.Status != "dry_run" || dryRes.TaskID != task.ID || dryRes.RunsToday != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}

	// 3. Resume lite-bot, then test global pause-all override.
	DispatchOrFatal(t, dir, dir, Input{Action: "roster.resume", ID: "lite-bot", Actor: "human"})
	DispatchOrFatal(t, dir, dir, Input{Action: "worker.pause-all"})
	gpRes := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "lite-bot"}).(WorkerRunResult)
	if gpRes.Status != "paused" {
		t.Fatalf("expected global pause override, got %+v", gpRes)
	}
	DispatchOrFatal(t, dir, dir, Input{Action: "worker.resume-all"})

	// 4. Sweep executes ONLY headless lite-bot (skips interactive coder-tui) and writes log.
	sweepRes := DispatchOrFatal(t, dir, dir, Input{Action: "worker.sweep"}).(WorkerSweepResult)
	if len(sweepRes.Results) != 1 || sweepRes.Results[0].Agent != "lite-bot" || sweepRes.Results[0].Status != "missing_report" {
		t.Fatalf("unexpected sweep result: %+v", sweepRes)
	}
	logRaw, err := os.ReadFile(sweepRes.Results[0].LogPath)
	if err != nil || !strings.Contains(string(logRaw), task.ID) {
		t.Fatalf("expected log to contain %s, got %q err=%v", task.ID, string(logRaw), err)
	}

	// 5. Daily budget cap (1/1) blocks any further run with 0 tokens.
	capRes := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "lite-bot"}).(WorkerRunResult)
	if capRes.Status != "budget_reached" || capRes.RunsToday != 1 {
		t.Fatalf("expected budget_reached (1/1), got %+v", capRes)
	}

	// 6. worker.status reports both agents accurately.
	st := DispatchOrFatal(t, dir, dir, Input{Action: "worker.status"}).(WorkerStatusResult)
	if len(st.Agents) != 2 || st.GlobalPaused {
		t.Fatalf("unexpected worker.status: %+v", st)
	}

	// 7. LaunchAgent plist renders valid XML targeting `worker sweep`.
	plistPath := filepath.Join(t.TempDir(), WorkerLaunchdLabel+".plist")
	dSt := DispatchOrFatal(t, dir, dir, Input{
		Action:   "worker.install-daemon",
		Path:     plistPath,
		Interval: 1800,
	}).(DaemonStatus)
	if !dSt.Installed {
		t.Fatalf("expected installed=true, got %+v", dSt)
	}
	plistRaw, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed any
	if err := xml.Unmarshal(plistRaw, &parsed); err != nil {
		t.Fatalf("invalid worker plist XML: %v\n%s", err, string(plistRaw))
	}
	if !strings.Contains(string(plistRaw), "<string>worker</string>") || !strings.Contains(string(plistRaw), "<string>sweep</string>") {
		t.Fatalf("plist missing worker sweep args:\n%s", string(plistRaw))
	}
	DispatchOrFatal(t, dir, dir, Input{Action: "worker.uninstall-daemon", Path: plistPath})
}

func TestDeferredStartAndAgentCooldownAutoResume(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	t.Setenv("WORKDECK_WORKER_STATE_DIR", stateDir)
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	DispatchOrFatal(t, dir, dir, Input{
		Action:           "roster.set",
		ID:               "win-bot",
		Actor:            "human",
		AgentHarness:     "custom",
		AgentSessionMode: "headless",
		AgentMaxDaily:    5,
		AgentMaxDailySet: true,
		Status:           "active",
		AgentCommandRaw:  `/bin/sh -c "printf 'ran {task_id}\n'"`,
	})
	task := DispatchOrFatal(t, dir, dir, Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "5小时后延迟启动任务",
			Body:     "等待额度窗口重置后执行",
			Priority: "P1",
			Criteria: []string{"完成"},
		},
	}).(Record)

	t0 := "2026-12-18T14:00:00Z"
	t4h := "2026-12-18T18:00:00Z"
	t5h := "2026-12-18T19:01:00Z"

	// 1. Open task with --after 5h and assign to win-bot.
	readyTask := DispatchOrFatal(t, dir, dir, Input{
		Action:    "ready",
		ID:        task.ID,
		Proposal:  Proposal{Assignee: "win-bot"},
		AssignSet: true,
		After:     "5h",
		Now:       t0,
		Actor:     "human",
	}).(Record)
	if readyTask.State != "ready" || readyTask.Assignee != "win-bot" || readyTask.StartAfter != "2026-12-18T19:00:00Z" {
		t.Fatalf("unexpected deferred ready task: %+v", readyTask)
	}

	// At +4h, task is still deferred (idle, 0 tokens) and visible in worker.status deferred_count.
	st4h := DispatchOrFatal(t, dir, dir, Input{Action: "worker.status", Now: t4h}).(WorkerStatusResult)
	if len(st4h.Agents) != 1 || st4h.Agents[0].ReadyCount != 0 || st4h.Agents[0].DeferredCount != 1 {
		t.Fatalf("expected 0 ready & 1 deferred at +4h, got %+v", st4h)
	}
	earlyRun := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "win-bot", Now: t4h}).(WorkerRunResult)
	if earlyRun.Status != "idle" || earlyRun.RunsToday != 0 {
		t.Fatalf("expected idle before start_after, got %+v", earlyRun)
	}

	// 2. Pause win-bot for a 5h cooldown window (from t0 -> 19:00Z).
	paused := DispatchOrFatal(t, dir, dir, Input{
		Action:    "roster.pause",
		ID:        "win-bot",
		SnoozeFor: "5h",
		Now:       t0,
		Actor:     "human",
	}).(RosterAgentView)
	if paused.Status != "paused" || paused.ResumeAt != "2026-12-18T19:00:00Z" {
		t.Fatalf("unexpected timed pause: %+v", paused)
	}
	stillPaused := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "win-bot", Now: t4h}).(WorkerRunResult)
	if stillPaused.Status != "paused" {
		t.Fatalf("expected paused at +4h, got %+v", stillPaused)
	}

	// 3. At +5h01m, BOTH cooldown auto-resumes AND deferred start_after unlocks -> task executes!
	after5h := DispatchOrFatal(t, dir, dir, Input{Action: "worker.run", ID: "win-bot", Now: t5h}).(WorkerRunResult)
	if after5h.Status != "missing_report" || after5h.TaskID != task.ID || after5h.RunsToday != 1 {
		t.Fatalf("expected auto-resume & deferred task execution at +5h01m, got %+v", after5h)
	}
	// Verify agent_resume_at was cleared on disk after auto-resume.
	listAfter := DispatchOrFatal(t, dir, dir, Input{Action: "roster.list"}).(RosterListResult)
	if listAfter.Agents[0].Status != "active" || listAfter.Agents[0].ResumeAt != "" {
		t.Fatalf("expected agent persisted as active with cleared resume_at, got %+v", listAfter.Agents[0])
	}
}

func TestCodexWorkerScope(t *testing.T) {
	a := RosterAgentView{Name: "qa", Harness: "codex", SessionMode: "headless", Products: []string{"workdeck"}, Priorities: []string{"P2", "P3"}}
	r := Record{ID: "ok", State: "ready", Assignee: "qa", Product: "workdeck", Priority: "P2"}
	s := Store{Records: map[string]Record{"ok": r}}
	for id, change := range map[string]func(*Record){
		"unassigned": func(r *Record) { r.Assignee = "" },
		"other":      func(r *Record) { r.Assignee = "another" },
		"product":    func(r *Record) { r.Product = "another" },
		"priority":   func(r *Record) { r.Priority = "P1" },
		"review":     func(r *Record) { r.NeedsPlan = true },
	} {
		x := r
		x.ID = id
		change(&x)
		s.Records[id] = x
	}
	q := s.queue(Input{Actor: a.Name, workerProfile: &a})
	if len(q) != 1 || q[0].ID != "ok" {
		t.Fatalf("unexpected queue %v", q)
	}
	_, args, stdin, err := resolveHarnessCommand(a, false, "/scratch", "/data", "task", "prompt", 300)
	if err != nil || !stdin || !strings.Contains(strings.Join(args, " "), "-s workspace-write --add-dir /data -C /scratch") {
		t.Fatal(args, err)
	}
}

func TestWorkerDeliveryRequiresFreshReport(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	task := DispatchOrFatal(t, dir, dir, Input{Action: "add", Actor: "human", Proposal: Proposal{Title: "delivery", Body: "verify", Criteria: []string{"checked"}, Priority: "P2"}}).(Record)
	run := func(in Input) Record { in.ID = task.ID; return DispatchOrFatal(t, dir, dir, in).(Record) }
	run(Input{Action: "ready", Actor: "human"})
	claim := run(Input{Action: "claim", Actor: "qa"})
	verify := func(r Record, actor, want string) {
		t.Helper()
		got, err := verifyWorkerDelivery(dir, r, WorkerRunResult{Agent: actor})
		if err != nil || got.Status != want {
			t.Fatalf("want %s got %+v err %v", want, got, err)
		}
	}
	verify(claim, "qa", "missing_report")
	run(Input{Action: "check", Actor: "qa", Index: 1})
	report := run(Input{Action: "report", Actor: "qa", Note: "tested", Evidence: "PASS", Steps: "run tests", RequestVerify: true})
	verify(claim, "qa", "completed")
	verify(claim, "other", "missing_report")
	verify(report, "qa", "missing_report")
	run(Input{Action: "accept", Actor: "reviewer"})
	verify(claim, "qa", "completed")
}
