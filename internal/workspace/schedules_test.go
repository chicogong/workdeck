package workspace

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduleFixedCatchUpAndIdempotency(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// Create a weekly fixed schedule on Monday 09:00 UTC starting from Sunday.
	sun := "2026-12-13T08:00:00Z"
	out, err := Dispatch(dir, dir, Input{
		Action:       "schedule.add",
		Actor:        "gemini",
		Proposal:     Proposal{Title: "每周站点与 GSC 巡检", Body: "核对站点状态与索引健康", Product: "aimake", Priority: "P1"},
		ScheduleMode: "fixed",
		ScheduleSpec: "weekly@mon 09:00",
		Timezone:     "UTC",
		MissPolicy:   "catch_up_once",
		Target:       "todo",
		Now:          sun,
	})
	if err != nil {
		t.Fatalf("schedule.add failed: %v", err)
	}
	sched := out.(Record)
	if !strings.HasPrefix(sched.ID, "SCHED-") {
		t.Fatalf("expected SCHED-* ID, got %s", sched.ID)
	}
	if sched.NextRunAt != "2026-12-14T09:00:00Z" {
		t.Fatalf("expected next run 2026-12-14T09:00:00Z, got %s", sched.NextRunAt)
	}

	// Tick before Monday 09:00 -> skipped.
	r1, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Now: "2026-12-14T08:59:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	rep1 := r1.(TickReport)
	if rep1.Triggered != 0 || rep1.Skipped != 1 {
		t.Fatalf("expected 0 triggered before due time, got %+v", rep1)
	}

	// Simulate laptop being off for 2 weeks (missed Dec 14 and Dec 21) -> catch_up_once creates ONLY 1 TODO for Dec 21!
	r2, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Now: "2026-12-22T10:00:00Z", Actor: "launchd"})
	if err != nil {
		t.Fatal(err)
	}
	rep2 := r2.(TickReport)
	if rep2.Triggered != 1 || len(rep2.Created) != 1 {
		t.Fatalf("expected 1 catch-up instance, got %+v", rep2)
	}
	inst := rep2.Created[0]
	if !strings.HasPrefix(inst.ID, "TODO-") || inst.ScheduleID != sched.ID || inst.PeriodKey != "2026-12-21T09:00" {
		t.Fatalf("unexpected materialized instance: %+v", inst)
	}

	// Second tick immediately after -> idempotent, 0 created!
	r3, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Now: "2026-12-22T10:05:00Z", Actor: "launchd"})
	if err != nil {
		t.Fatal(err)
	}
	if r3.(TickReport).Triggered != 0 {
		t.Fatalf("expected idempotent second tick, got %+v", r3)
	}

	// Verify next_run_at advanced to Dec 28 09:00 UTC.
	updated, err := Dispatch(dir, dir, Input{Action: "show", ID: sched.ID})
	if err != nil {
		t.Fatal(err)
	}
	if updated.(Record).NextRunAt != "2026-12-28T09:00:00Z" {
		t.Fatalf("expected next_run_at 2026-12-28T09:00:00Z, got %s", updated.(Record).NextRunAt)
	}
}

func TestScheduleAfterCompletionRollsFromCompletion(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	out, err := Dispatch(dir, dir, Input{
		Action: "schedule.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:        "清理历史未合并分支",
			Body:         "扫描并归档已合并分支",
			Product:      "workspace",
			Priority:     "P2",
			Criteria:     []string{"确认无 0-diff 冗余分支"},
			SuggestedBot: "gemini",
		},
		ScheduleMode: "after_completion",
		ScheduleSpec: "14d",
		Timezone:     "UTC",
		Target:       "task",
		AutoReady:    true,
		Now:          "2026-12-01T09:00:00Z",
	})
	if err != nil {
		t.Fatalf("schedule.add failed: %v", err)
	}
	sched := out.(Record)

	// First tick materializes a ready TASK-*.
	r1, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Now: "2026-12-01T09:05:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	rep1 := r1.(TickReport)
	if rep1.Triggered != 1 || len(rep1.Created) != 1 {
		t.Fatalf("expected 1 task materialized, got %+v", rep1)
	}
	taskRec := rep1.Created[0]
	if !strings.HasPrefix(taskRec.ID, "TASK-") || taskRec.State != "ready" {
		t.Fatalf("expected ready TASK-*, got id=%s state=%s", taskRec.ID, taskRec.State)
	}

	// Even 30 days later, while the task is still open, tick must NOT create a duplicate.
	r2, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Now: "2027-01-01T09:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.(TickReport).Triggered != 0 {
		t.Fatalf("expected 0 triggered while active instance is open, got %+v", r2)
	}

	// Complete the task via standard workflow: claim -> check -> report -> accept.
	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: taskRec.ID, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "check", ID: taskRec.ID, Index: 1, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{
		Action: "report", ID: taskRec.ID, Actor: "worker",
		Note: "清理完毕", Evidence: "git branch 核验通过", Steps: "查看日志", RequestVerify: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "accept", ID: taskRec.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}

	// Parent schedule should immediately clear ActiveInstanceID and schedule NextRunAt ~14d from now.
	afterAccept, err := Dispatch(dir, dir, Input{Action: "show", ID: sched.ID})
	if err != nil {
		t.Fatal(err)
	}
	sRec := afterAccept.(Record)
	if sRec.ActiveInstanceID != "" {
		t.Fatalf("expected ActiveInstanceID cleared after accept, got %s", sRec.ActiveInstanceID)
	}
	nextT, err := time.Parse(time.RFC3339, sRec.NextRunAt)
	if err != nil {
		t.Fatalf("expected valid NextRunAt after accept, got %q (%v)", sRec.NextRunAt, err)
	}
	if time.Until(nextT) < 13*24*time.Hour {
		t.Fatalf("expected NextRunAt ~14d in future, got %s", sRec.NextRunAt)
	}
}

func TestScheduleFlexibleHostTagAndLaunchdPlist(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}

	// Add a flexible monthly schedule bound to host_tag=mac-main.
	out, err := Dispatch(dir, dir, Input{
		Action:       "schedule.add",
		Actor:        "human",
		Proposal:     Proposal{Title: "月度冷备与域名核查", Body: "核对备份与域名续费", Priority: "P2"},
		ScheduleMode: "flexible",
		ScheduleSpec: "monthly",
		Timezone:     "UTC",
		HostTag:      "mac-main",
		Target:       "todo",
		Now:          "2026-12-02T10:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	sched := out.(Record)

	// Tick from a different host -> skipped.
	rOther, err := Dispatch(dir, dir, Input{Action: "schedule.tick", HostTag: "mac-air", Now: "2026-12-03T10:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if rOther.(TickReport).Triggered != 0 {
		t.Fatalf("expected different host to skip, got %+v", rOther)
	}

	// Dry-run from mac-main -> reports due without creating.
	rDry, err := Dispatch(dir, dir, Input{Action: "schedule.tick", HostTag: "mac-main", DryRun: true, Now: "2026-12-03T10:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if rDry.(TickReport).Triggered != 1 || len(rDry.(TickReport).Created) != 0 {
		t.Fatalf("expected dry-run triggered=1 created=0, got %+v", rDry)
	}

	// Real tick from mac-main -> creates 1 TODO for 2026-12.
	rReal, err := Dispatch(dir, dir, Input{Action: "schedule.tick", HostTag: "mac-main", Now: "2026-12-03T10:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	rep := rReal.(TickReport)
	if rep.Triggered != 1 || rep.Created[0].PeriodKey != "2026-12" {
		t.Fatalf("expected 2026-12 instance, got %+v", rep)
	}

	// Complete the TODO -> still within 2026-12 so another tick in Dec must NOT re-trigger.
	if _, err := Dispatch(dir, dir, Input{Action: "todo.set", ID: rep.Created[0].ID, State: "completed", Actor: "human"}); err != nil {
		t.Fatal(err)
	}
	rSameMonth, err := Dispatch(dir, dir, Input{Action: "schedule.tick", HostTag: "mac-main", Now: "2026-12-20T10:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if rSameMonth.(TickReport).Triggered != 0 {
		t.Fatalf("expected no re-trigger in same flexible bucket 2026-12, got %+v", rSameMonth)
	}

	// Pause -> resume -> archive check.
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.pause", ID: sched.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.resume", ID: sched.ID, Actor: "human"}); err != nil {
		t.Fatal(err)
	}

	// Test launchd plist rendering & custom-path install/uninstall.
	plistPath := filepath.Join(t.TempDir(), LaunchdLabel+".plist")
	stOut, err := Dispatch(dir, dir, Input{
		Action:   "schedule.install-daemon",
		Path:     plistPath,
		HostTag:  "mac-main",
		Interval: 600,
	})
	if err != nil {
		t.Fatalf("install-daemon failed: %v", err)
	}
	st := stOut.(DaemonStatus)
	if !st.Installed {
		t.Fatalf("expected installed=true, got %+v", st)
	}
	raw, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed any
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("generated plist is not valid XML: %v\n%s", err, string(raw))
	}
	if !strings.Contains(string(raw), "<integer>600</integer>") || !strings.Contains(string(raw), "mac-main") {
		t.Fatalf("plist missing expected interval/host_tag:\n%s", string(raw))
	}
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.uninstall-daemon", Path: plistPath}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plistPath); !os.IsNotExist(err) {
		t.Fatalf("expected plist removed after uninstall")
	}

	// Verify --with-sync renders into plist and tick --with-sync gracefully records sync_error in non-git dir.
	stSyncOut, err := Dispatch(dir, dir, Input{
		Action:   "schedule.install-daemon",
		Path:     plistPath,
		Interval: 900,
		WithSync: true,
	})
	if err != nil {
		t.Fatalf("install-daemon --with-sync failed: %v", err)
	}
	if !stSyncOut.(DaemonStatus).WithSync {
		t.Fatalf("expected DaemonStatus.WithSync=true, got %+v", stSyncOut)
	}
	rawSync, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawSync), "<string>--with-sync</string>") {
		t.Fatalf("expected --with-sync in plist:\n%s", string(rawSync))
	}
	tickSyncOut, err := Dispatch(dir, dir, Input{
		Action:   "schedule.tick",
		WithSync: true,
		Actor:    "launchd",
	})
	if err != nil {
		t.Fatalf("schedule.tick --with-sync should not fail on non-git dir: %v", err)
	}
	if tickSyncOut.(TickReport).SyncError == "" {
		t.Fatalf("expected non-empty SyncError in non-git temp dir, got %+v", tickSyncOut)
	}
}

func TestScheduleRunAndAgentClaim(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	// Create an idle fixed schedule whose next run is in the future, targeting an auto-ready TASK.
	out, err := Dispatch(dir, dir, Input{
		Action: "schedule.add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "非定时巡检与认领验证",
			Body:     "手动运行后由 Agent 认领执行",
			Product:  "WorkDeck",
			Priority: "P1",
			Criteria: []string{"确认 Agent 认领并回写状态"},
		},
		ScheduleMode: "fixed",
		ScheduleSpec: "weekly@mon 09:00",
		Timezone:     "UTC",
		Target:       "task",
		AutoReady:    true,
		Now:          "2026-12-13T08:00:00Z",
	})
	if err != nil {
		t.Fatalf("schedule.add failed: %v", err)
	}
	sched := out.(Record)

	// Run immediately on demand even though next_run_at is in the future.
	runOut, err := Dispatch(dir, dir, Input{Action: "schedule.run", ID: sched.ID, Actor: "human", Now: "2026-12-13T09:00:00Z"})
	if err != nil {
		t.Fatalf("schedule.run failed: %v", err)
	}
	inst := runOut.(Record)
	if !strings.HasPrefix(inst.ID, "TASK-") || inst.ScheduleID != sched.ID || inst.State != "ready" {
		t.Fatalf("unexpected run instance: %+v", inst)
	}

	// Second schedule.run while active instance is still open must be rejected cleanly.
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.run", ID: sched.ID, Actor: "human"}); err == nil {
		t.Fatalf("expected duplicate schedule.run to fail while active instance is open")
	}

	// Agent claims the materialized task -> owner is tracked on the active instance.
	claimed, err := Dispatch(dir, dir, Input{Action: "claim", ID: inst.ID, Actor: "claude-code"})
	if err != nil {
		t.Fatalf("claim failed: %v", err)
	}
	if claimed.(Record).Owner != "claude-code" || claimed.(Record).State != "doing" {
		t.Fatalf("expected claude-code doing, got %+v", claimed)
	}
	schedAfter, err := Dispatch(dir, dir, Input{Action: "show", ID: sched.ID})
	if err != nil {
		t.Fatal(err)
	}
	if schedAfter.(Record).ActiveInstanceID != inst.ID {
		t.Fatalf("expected ActiveInstanceID=%s, got %s", inst.ID, schedAfter.(Record).ActiveInstanceID)
	}
}
