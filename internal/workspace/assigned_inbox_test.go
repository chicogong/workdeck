package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func setupIsolatedAssignedWorkspace(t *testing.T) (string, *[]NotifyEvent, func()) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".workdeck")
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}
	var events []NotifyEvent
	orig := assignedDispatchNotifier
	assignedDispatchNotifier = func(ev NotifyEvent, _ time.Time, _ string) []NotifyDelivery {
		events = append(events, ev)
		return []NotifyDelivery{{Channel: "mock-test", Type: "mock", Status: "sent"}}
	}
	return dir, &events, func() {
		assignedDispatchNotifier = orig
	}
}

func TestAssignedInboxIncrementalArrivalAndDedup(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	// Create one ready task assigned to dot and one assigned to someone else.
	out, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "只读 QA 检查文档链接",
			Body:     "核查 README 相对路径，不修改代码",
			Product:  "workdeck",
			Priority: "P2",
			Assignee: "dot",
			Criteria: []string{"输出核查结果与证据"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add dot task: %v", err)
	}
	task := out.(Record)

	if _, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "其他执行者任务",
			Body:     "不应出现在 dot 的分给我列表",
			Product:  "workdeck",
			Priority: "P1",
			Assignee: "codex",
			Criteria: []string{"完成检查"},
		},
		AutoReady: true,
	}); err != nil {
		t.Fatalf("add other task: %v", err)
	}

	// 1. First check: new arrival notified once.
	r1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T03:00:00Z"})
	if err != nil {
		t.Fatalf("assigned #1: %v", err)
	}
	r1 := r1Out.(AssignedArrivalResult)
	if r1.Status != "arrivals" || r1.TotalClaimable != 1 || r1.NewCount != 1 || len(r1.Arrivals) != 1 {
		t.Fatalf("unexpected r1: %+v", r1)
	}
	if r1.Arrivals[0].ID != task.ID || r1.Arrivals[0].Revision != task.Revision || r1.Arrivals[0].ArrivalStatus != "new" {
		t.Fatalf("unexpected arrival card: %+v", r1.Arrivals[0])
	}
	if len(*events) != 1 {
		t.Fatalf("expected 1 mock notification, got %d", len(*events))
	}

	// 2. Second check without changes: deduplicated, zero notifications.
	r2Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T03:05:00Z"})
	if err != nil {
		t.Fatalf("assigned #2: %v", err)
	}
	r2 := r2Out.(AssignedArrivalResult)
	if r2.Status != "idle" || r2.TotalClaimable != 1 || len(r2.Arrivals) != 0 || r2.Cards[0].ArrivalStatus != "already_notified" {
		t.Fatalf("expected dedup idle on r2, got: %+v", r2)
	}
	if len(*events) != 1 {
		t.Fatalf("expected still 1 notification after dedup, got %d", len(*events))
	}

	// 3. Task updated (new revision & priority): triggers exactly one updated arrival notification.
	if _, err := Dispatch(dir, "", Input{
		Action: "update",
		ID:     task.ID,
		Actor:  "human",
		Proposal: Proposal{
			Priority: "P1",
			Body:     "核查 README 与 docs 全部相对路径，补充截图证据",
		},
	}); err != nil {
		t.Fatalf("update task: %v", err)
	}
	r3Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T03:10:00Z"})
	if err != nil {
		t.Fatalf("assigned #3: %v", err)
	}
	r3 := r3Out.(AssignedArrivalResult)
	if r3.Status != "arrivals" || r3.UpdatedCount != 1 || len(r3.Arrivals) != 1 || r3.Arrivals[0].ArrivalStatus != "updated" {
		t.Fatalf("expected 1 updated arrival on r3, got: %+v", r3)
	}
	if len(*events) != 2 {
		t.Fatalf("expected 2 total notifications after update, got %d", len(*events))
	}

	// 4. Fourth check without changes: deduplicated again.
	r4Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T03:15:00Z"})
	if err != nil {
		t.Fatalf("assigned #4: %v", err)
	}
	r4 := r4Out.(AssignedArrivalResult)
	if r4.Status != "idle" || len(r4.Arrivals) != 0 || len(*events) != 2 {
		t.Fatalf("expected dedup on r4, got %+v (events=%d)", r4, len(*events))
	}
}

func TestAssignedInboxHostOfflineWaitingAndRecovery(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	out, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "离线时分配的 QA 任务",
			Body:     "宿主机离线时应标记等待，不得发送提醒或重复建卡",
			Product:  "workdeck",
			Priority: "P2",
			Assignee: "dot",
			Criteria: []string{"验证离线等待与上线补发"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add task: %v", err)
	}
	task := out.(Record)

	// Host offline #1 -> waiting_host_offline, 0 notifications.
	off1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, HostOffline: true, Now: "2026-12-30T04:00:00Z"})
	if err != nil {
		t.Fatalf("assigned offline #1: %v", err)
	}
	off1 := off1Out.(AssignedArrivalResult)
	if off1.HostOnline || off1.Status != "waiting_host_offline" || off1.WaitingCount != 1 || len(off1.Arrivals) != 0 {
		t.Fatalf("expected waiting_host_offline on off1, got: %+v", off1)
	}
	if off1.Cards[0].ArrivalStatus != "waiting_host_offline" || len(*events) != 0 {
		t.Fatalf("expected 0 notifications when offline, got events=%d card=%+v", len(*events), off1.Cards[0])
	}

	// Host offline #2 -> still waiting, still 0 notifications, no duplicate cards.
	off2Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, HostOffline: true, Now: "2026-12-30T04:05:00Z"})
	if err != nil {
		t.Fatalf("assigned offline #2: %v", err)
	}
	off2 := off2Out.(AssignedArrivalResult)
	if off2.TotalClaimable != 1 || off2.WaitingCount != 1 || len(*events) != 0 {
		t.Fatalf("expected stable waiting state on off2, got: %+v (events=%d)", off2, len(*events))
	}

	// Host comes back online -> delivers 1 arrival notification, then deduplicates.
	on1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, HostOffline: false, Now: "2026-12-30T04:10:00Z"})
	if err != nil {
		t.Fatalf("assigned online #1: %v", err)
	}
	on1 := on1Out.(AssignedArrivalResult)
	if !on1.HostOnline || on1.Status != "arrivals" || on1.NewCount != 1 || len(on1.Arrivals) != 1 || on1.Arrivals[0].ID != task.ID {
		t.Fatalf("expected 1 arrival on host recovery, got: %+v", on1)
	}
	if len(*events) != 1 {
		t.Fatalf("expected 1 notification upon recovery, got %d", len(*events))
	}

	on2Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, HostOffline: false, Now: "2026-12-30T04:15:00Z"})
	if err != nil {
		t.Fatalf("assigned online #2: %v", err)
	}
	on2 := on2Out.(AssignedArrivalResult)
	if on2.Status != "idle" || len(on2.Arrivals) != 0 || len(*events) != 1 {
		t.Fatalf("expected dedup after recovery, got: %+v (events=%d)", on2, len(*events))
	}
}

func TestAssignedInboxDependencyEnforcement(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	// Upstream task A (unfinished).
	aOut, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "前置依赖任务 A",
			Body:     "必须先完成 A",
			Product:  "workdeck",
			Priority: "P1",
			Criteria: []string{"完成 A"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add A: %v", err)
	}
	taskA := aOut.(Record)

	// Downstream task B assigned to dot, depends on A.
	bOut, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:     "依赖 A 的任务 B",
			Body:      "A 未完成前不可领取也不提醒",
			Product:   "workdeck",
			Priority:  "P2",
			Assignee:  "dot",
			DependsOn: []string{taskA.ID},
			Criteria:  []string{"完成 B"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add B: %v", err)
	}
	taskB := bOut.(Record)

	// Unmet dependency: excluded from cards & arrivals, counted in blocked_by_deps_count, claim rejected.
	r1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true})
	if err != nil {
		t.Fatalf("assigned with unmet dep: %v", err)
	}
	r1 := r1Out.(AssignedArrivalResult)
	if r1.TotalClaimable != 0 || r1.BlockedByDepsCount != 1 || len(*events) != 0 {
		t.Fatalf("expected blocked_by_deps=1 and 0 claimable/events, got: %+v (events=%d)", r1, len(*events))
	}
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: taskB.ID, Actor: "dot"}); err == nil {
		t.Fatalf("expected claim on task with unmet dependency to fail")
	}

	// Complete A -> B becomes claimable and triggers 1 arrival.
	for _, act := range []Input{
		{Action: "claim", ID: taskA.ID, Actor: "codex"},
		{Action: "check", ID: taskA.ID, Index: 1, Actor: "codex"},
		{Action: "report", ID: taskA.ID, Actor: "codex", Note: "done", Evidence: "test pass", Steps: "verified"},
	} {
		if _, err := Dispatch(dir, "", act); err != nil {
			t.Fatalf("complete A step %s: %v", act.Action, err)
		}
	}

	r2Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true})
	if err != nil {
		t.Fatalf("assigned after dep done: %v", err)
	}
	r2 := r2Out.(AssignedArrivalResult)
	if r2.TotalClaimable != 1 || r2.BlockedByDepsCount != 0 || r2.NewCount != 1 || len(*events) != 1 {
		t.Fatalf("expected B claimable after A done, got: %+v (events=%d)", r2, len(*events))
	}
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: taskB.ID, Actor: "dot"}); err != nil {
		t.Fatalf("claim B after A done should succeed: %v", err)
	}
}

func TestAssignedInboxApprovalGatesAndAtomicClaim(t *testing.T) {
	dir, _, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	// Register read-only roster profile for dot.
	if _, err := Dispatch(dir, "", Input{
		Action:           "roster.set",
		Actor:            "dot",
		AgentHarness:     "custom",
		AgentCommand:     []string{"dot", "--prompt", "{prompt}"},
		AgentSessionMode: "interactive",
		AgentReadOnly:    true,
		AgentReadOnlySet: true,
		AgentProducts:    []string{"workdeck"},
		AgentProductsSet: true,
	}); err != nil {
		t.Fatalf("roster.set dot: %v", err)
	}

	out, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:        "只读核验并需人工拍板",
			Body:         "核验发布前检查清单，禁止推送",
			Product:      "workdeck",
			Priority:     "P2",
			Assignee:     "dot",
			Review:       true,
			NeedDecision: true,
			Verify:       true,
			Criteria:     []string{"输出核验报告"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add gated task: %v", err)
	}
	task := out.(Record)

	resOut, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot"})
	if err != nil {
		t.Fatalf("assigned: %v", err)
	}
	res := resOut.(AssignedArrivalResult)
	if len(res.Cards) != 1 {
		t.Fatalf("expected 1 card, got %d", len(res.Cards))
	}
	pb := res.Cards[0].PermissionBoundary
	if !pb.ReadOnly || !pb.RequiresPlanReview || !pb.RequiresHumanDecision || !pb.RequiresIndependentVerify {
		t.Fatalf("expected all permission boundary flags true, got: %+v", pb)
	}
	for _, gate := range []string{"push_release_confirm", "plan_approval", "human_decision", "independent_verify", "read_only_agent"} {
		if !slices.Contains(pb.HumanGates, gate) {
			t.Fatalf("missing gate %q in %v", gate, pb.HumanGates)
		}
	}

	// Atomic claim: first actor succeeds, second actor is rejected.
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: task.ID, Actor: "dot"}); err != nil {
		t.Fatalf("dot claim failed: %v", err)
	}
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: task.ID, Actor: "codex"}); err == nil {
		t.Fatalf("duplicate claim by second actor must be rejected")
	}

	// After claim, task is no longer in claimable queue.
	afterOut, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot"})
	if err != nil {
		t.Fatalf("assigned after claim: %v", err)
	}
	after := afterOut.(AssignedArrivalResult)
	if after.TotalClaimable != 0 || after.Status != "idle" {
		t.Fatalf("expected empty idle queue after claim, got: %+v", after)
	}
}

func TestAssignedInboxDryRunDoesNotMutateOrSend(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	if _, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "DryRun 验证任务",
			Body:     "dry-run 不落盘也不发通知",
			Product:  "workdeck",
			Priority: "P2",
			Assignee: "dot",
			Criteria: []string{"验证 dry-run"},
		},
		AutoReady: true,
	}); err != nil {
		t.Fatalf("add task: %v", err)
	}

	out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, DryRun: true})
	if err != nil {
		t.Fatalf("assigned dry-run: %v", err)
	}
	res := out.(AssignedArrivalResult)
	if !res.DryRun || res.NewCount != 1 || len(*events) != 0 {
		t.Fatalf("expected dry-run arrival with 0 notifications, got: %+v (events=%d)", res, len(*events))
	}
	statePath := filepath.Join(dir, ".runtime", assignedNotifyStateFileName)
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("expected no runtime state file written in dry-run mode, got err=%v", err)
	}
}

func TestAssignedInboxCrossProductFilterPreservesDedup(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	for _, item := range []struct{ title, product string }{
		{"产品 A 任务", "alpha"},
		{"产品 B 任务", "beta"},
	} {
		if _, err := Dispatch(dir, "", Input{
			Action: "add",
			Actor:  "human",
			Proposal: Proposal{
				Title:    item.title,
				Body:     "跨产品切换筛选不得清空去重记录",
				Product:  item.product,
				Priority: "P2",
				Assignee: "dot",
				Criteria: []string{"核查去重"},
			},
			AutoReady: true,
		}); err != nil {
			t.Fatalf("add %s: %v", item.product, err)
		}
	}

	// First full poll notifies both alpha and beta once (2 total).
	r1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T05:00:00Z"})
	if err != nil {
		t.Fatalf("assigned full #1: %v", err)
	}
	if r1Out.(AssignedArrivalResult).NewCount != 2 || len(*events) != 2 {
		t.Fatalf("expected 2 arrivals on full #1, got events=%d", len(*events))
	}

	// Narrow query filtered to alpha must NOT prune beta's dedup record.
	if _, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Proposal: Proposal{Product: "alpha"}, Notify: true, Now: "2026-12-30T05:05:00Z"}); err != nil {
		t.Fatalf("assigned alpha only: %v", err)
	}
	if len(*events) != 2 {
		t.Fatalf("expected 0 new notifications on alpha query, got events=%d", len(*events))
	}

	// Subsequent query for beta (and full query) must stay deduplicated.
	r3Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Proposal: Proposal{Product: "beta"}, Notify: true, Now: "2026-12-30T05:10:00Z"})
	if err != nil {
		t.Fatalf("assigned beta only: %v", err)
	}
	r3 := r3Out.(AssignedArrivalResult)
	if r3.Status != "idle" || len(r3.Arrivals) != 0 || len(*events) != 2 {
		t.Fatalf("expected beta to stay deduplicated after alpha query, got %+v (events=%d)", r3, len(*events))
	}
}

func TestAssignedInboxAllChannelsFailedRetries(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".workdeck")
	if err := InitDir(dir); err != nil {
		t.Fatalf("InitDir: %v", err)
	}

	if _, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "失败重试任务",
			Body:     "所有渠道失败时不能记为已通知",
			Product:  "workdeck",
			Priority: "P2",
			Assignee: "dot",
			Criteria: []string{"验证失败重试"},
		},
		AutoReady: true,
	}); err != nil {
		t.Fatalf("add task: %v", err)
	}

	orig := assignedDispatchNotifier
	defer func() { assignedDispatchNotifier = orig }()

	// Attempt 1: all channels fail -> must NOT record notified.
	attempts := 0
	assignedDispatchNotifier = func(ev NotifyEvent, _ time.Time, _ string) []NotifyDelivery {
		attempts++
		return []NotifyDelivery{
			{Channel: "bark", Type: "bark", Status: "failed", Reason: "timeout"},
			{Channel: "webhook", Type: "webhook", Status: "failed", Reason: "502"},
		}
	}
	r1Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T06:00:00Z"})
	if err != nil {
		t.Fatalf("assigned attempt #1: %v", err)
	}
	if r1Out.(AssignedArrivalResult).NewCount != 1 || attempts != 1 {
		t.Fatalf("expected 1 failed attempt, got attempts=%d", attempts)
	}

	// Attempt 2: at least one channel succeeds -> retries and records notified.
	assignedDispatchNotifier = func(ev NotifyEvent, _ time.Time, _ string) []NotifyDelivery {
		attempts++
		return []NotifyDelivery{
			{Channel: "bark", Type: "bark", Status: "failed", Reason: "timeout"},
			{Channel: "webhook", Type: "webhook", Status: "sent"},
		}
	}
	r2Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T06:05:00Z"})
	if err != nil {
		t.Fatalf("assigned attempt #2: %v", err)
	}
	if r2Out.(AssignedArrivalResult).NewCount != 1 || attempts != 2 {
		t.Fatalf("expected retry on attempt #2, got attempts=%d", attempts)
	}

	// Attempt 3: now deduplicated, zero new dispatches.
	r3Out, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true, Now: "2026-12-30T06:10:00Z"})
	if err != nil {
		t.Fatalf("assigned attempt #3: %v", err)
	}
	r3 := r3Out.(AssignedArrivalResult)
	if r3.Status != "idle" || len(r3.Arrivals) != 0 || attempts != 2 {
		t.Fatalf("expected dedup after successful delivery, got %+v (attempts=%d)", r3, attempts)
	}
}

func TestAssignedInboxCaseSensitiveAssigneeMatch(t *testing.T) {
	dir, events, cleanup := setupIsolatedAssignedWorkspace(t)
	defer cleanup()

	out, err := Dispatch(dir, "", Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "区分大小写负责人任务",
			Body:     "通知匹配规则必须与 claim 一致区分大小写",
			Product:  "workdeck",
			Priority: "P2",
			Assignee: "Dot",
			Criteria: []string{"验证大小写一致"},
		},
		AutoReady: true,
	})
	if err != nil {
		t.Fatalf("add task: %v", err)
	}
	task := out.(Record)

	// Lowercase "dot" must NOT see or be notified for task assigned to "Dot", matching claim().
	rLowOut, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "dot", Notify: true})
	if err != nil {
		t.Fatalf("assigned dot: %v", err)
	}
	rLow := rLowOut.(AssignedArrivalResult)
	if rLow.TotalClaimable != 0 || len(rLow.Arrivals) != 0 || len(*events) != 0 {
		t.Fatalf("expected dot not to match Dot, got %+v (events=%d)", rLow, len(*events))
	}
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: task.ID, Actor: "dot"}); err == nil {
		t.Fatalf("expected claim by dot on Dot task to fail")
	}

	// Exact case "Dot" matches and can claim.
	rExactOut, err := Dispatch(dir, "", Input{Action: "assigned", Actor: "Dot", Notify: true})
	if err != nil {
		t.Fatalf("assigned Dot: %v", err)
	}
	rExact := rExactOut.(AssignedArrivalResult)
	if rExact.TotalClaimable != 1 || rExact.NewCount != 1 || len(*events) != 1 {
		t.Fatalf("expected exact match for Dot, got %+v (events=%d)", rExact, len(*events))
	}
	if _, err := Dispatch(dir, "", Input{Action: "claim", ID: task.ID, Actor: "Dot"}); err != nil {
		t.Fatalf("expected claim by Dot to succeed: %v", err)
	}
}
