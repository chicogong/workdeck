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
	if len(sweepRes.Results) != 1 || sweepRes.Results[0].Agent != "lite-bot" || sweepRes.Results[0].Status != "completed" {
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
