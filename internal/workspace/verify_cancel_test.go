package workspace

import (
	"encoding/json"
	"testing"
)

func TestOnDemandVerifyDefaultsAndAutoDone(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	run := func(in Input) Record {
		t.Helper()
		out, err := Dispatch(dir, dir, in)
		if err != nil {
			t.Fatalf("%s failed: %v", in.Action, err)
		}
		return out.(Record)
	}

	// 1. Ordinary task defaults to verify=false -> report auto-completes to done with report + auto-done history.
	chore := run(Input{
		Action:    "add",
		Actor:     "human",
		AutoReady: true,
		Proposal: Proposal{
			Title:    "日常清理任务",
			Body:     "清理过期分支",
			Product:  "workdeck",
			Priority: "P2",
			Kind:     "chore",
			Criteria: []string{"分支已清理"},
		},
	})
	if chore.NeedsVerify {
		t.Fatalf("expected default NeedsVerify=false, got true")
	}
	run(Input{Action: "claim", ID: chore.ID, Actor: "gemini"})
	run(Input{Action: "check", ID: chore.ID, Index: 1, Actor: "gemini"})
	done := run(Input{
		Action:   "report",
		ID:       chore.ID,
		Actor:    "gemini",
		Note:     "已完成清理",
		Evidence: "git branch -a 仅保留 main",
		Steps:    "运行 git branch -a 复核",
	})
	if done.State != "done" {
		t.Fatalf("expected auto-done state=done, got %s", done.State)
	}
	if len(done.History) < 2 {
		t.Fatalf("expected report + auto-done history, got %+v", done.History)
	}
	last := done.History[len(done.History)-1]
	prev := done.History[len(done.History)-2]
	if prev.Action != "report" || last.Action != "auto-done" {
		t.Fatalf("expected trailing actions [report, auto-done], got [%s, %s]", prev.Action, last.Action)
	}

	// 2. --review or --verifier automatically enables verify=true.
	reviewed := run(Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "慢车道架构任务",
			Body:     "需要评审",
			Product:  "workdeck",
			Priority: "P1",
			Review:   true,
			Criteria: []string{"通过测试"},
		},
	})
	if !reviewed.NeedsVerify {
		t.Fatalf("expected review=true task to default NeedsVerify=true")
	}

	withVerifier := run(Input{
		Action: "add",
		Actor:  "human",
		Proposal: Proposal{
			Title:    "指定验收人任务",
			Body:     "需独立验收",
			Product:  "workdeck",
			Priority: "P2",
			Verifier: "human",
			Criteria: []string{"验收通过"},
		},
	})
	if !withVerifier.NeedsVerify {
		t.Fatalf("expected verifier!=empty task to default NeedsVerify=true")
	}

	// 3. Explicit --no-verify overrides --review default.
	overrideNoVerify := run(Input{
		Action:    "add",
		Actor:     "human",
		VerifySet: true,
		Proposal: Proposal{
			Title:    "评审后免验任务",
			Body:     "方案过审即可直达完成",
			Product:  "workdeck",
			Priority: "P2",
			Review:   true,
			Verify:   false,
			Criteria: []string{"完成执行"},
		},
	})
	if overrideNoVerify.NeedsVerify {
		t.Fatalf("expected explicit --no-verify to override review default")
	}

	// 4. report --request-verify escalates verify=false task into verify state.
	esc := run(Input{
		Action:    "add",
		Actor:     "human",
		AutoReady: true,
		Proposal: Proposal{
			Title:    "临门升级验收任务",
			Body:     "执行中发现风险需人工复核",
			Product:  "workdeck",
			Priority: "P2",
			Criteria: []string{"改动完成"},
		},
	})
	run(Input{Action: "claim", ID: esc.ID, Actor: "gemini"})
	run(Input{Action: "check", ID: esc.ID, Index: 1, Actor: "gemini"})
	inVerify := run(Input{
		Action:        "report",
		ID:            esc.ID,
		Actor:         "gemini",
		Note:          "改动涉及核心状态机，申请独立验收",
		Evidence:      "go test 通过",
		Steps:         "查看 diff",
		RequestVerify: true,
	})
	if inVerify.State != "verify" || !inVerify.NeedsVerify {
		t.Fatalf("expected escalated state=verify and NeedsVerify=true, got state=%s verify=%v", inVerify.State, inVerify.NeedsVerify)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "accept", ID: esc.ID, Actor: "gemini"}); err == nil {
		t.Fatal("expected self-accept to fail on escalated verify task")
	}
	accepted := run(Input{Action: "accept", ID: esc.ID, Actor: "human"})
	if accepted.State != "done" {
		t.Fatalf("expected accepted state=done, got %s", accepted.State)
	}
}

func TestTaskCancelSchedulesAndDependsOn(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	run := func(in Input) Record {
		t.Helper()
		out, err := Dispatch(dir, dir, in)
		if err != nil {
			t.Fatalf("%s failed: %v", in.Action, err)
		}
		return out.(Record)
	}

	// 1. Cancel requires --note and clears owner + need_decision; reopen from canceled works.
	pre := run(Input{
		Action:    "add",
		Actor:     "human",
		AutoReady: true,
		Proposal: Proposal{
			Title:        "被放弃的前置任务",
			Body:         "原计划接入某渠道",
			Product:      "workdeck",
			Priority:     "P2",
			NeedDecision: true,
			Criteria:     []string{"完成对接"},
		},
	})
	child := run(Input{
		Action:    "add",
		Actor:     "human",
		AutoReady: true,
		Proposal: Proposal{
			Title:     "依赖前置的下游任务",
			Body:      "基于前置产出继续开发",
			Product:   "workdeck",
			Priority:  "P2",
			DependsOn: []string{pre.ID},
			Criteria:  []string{"完成下游"},
		},
	})
	run(Input{Action: "claim", ID: pre.ID, Actor: "gemini"})
	if _, err := Dispatch(dir, dir, Input{Action: "cancel", ID: pre.ID, Actor: "human"}); err == nil {
		t.Fatal("expected cancel without --note to fail")
	}
	canceled := run(Input{Action: "cancel", ID: pre.ID, Actor: "human", Note: "业务方向调整，放弃该渠道"})
	if canceled.State != "canceled" || canceled.Owner != "" || canceled.NeedDecision {
		t.Fatalf("unexpected canceled record: state=%s owner=%q needDecision=%v", canceled.State, canceled.Owner, canceled.NeedDecision)
	}

	// Downstream depending on canceled task must remain blocked (not auto-unblocked).
	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: child.ID, Actor: "gemini"}); err == nil {
		t.Fatal("expected downstream task depending on canceled prerequisite to stay blocked")
	}

	// task list --state canceled must return the canceled task.
	listAny, err := Dispatch(dir, dir, Input{Action: "list", State: "canceled"})
	if err != nil {
		t.Fatalf("list --state canceled failed: %v", err)
	}
	list := listAny.([]Record)
	if len(list) != 1 || list[0].ID != pre.ID {
		t.Fatalf("expected 1 canceled task %s, got %+v", pre.ID, list)
	}

	// Reopen from canceled restores ready.
	reopened := run(Input{Action: "reopen", ID: pre.ID, Actor: "human", Note: "重新启用"})
	if reopened.State != "ready" {
		t.Fatalf("expected reopened state=ready, got %s", reopened.State)
	}

	// 2. Canceling a scheduled task instance unblocks parent schedule via onInstanceClosed + isInstanceClosed.
	sched := run(Input{
		Action:       "schedule.add",
		Actor:        "human",
		ScheduleMode: "after_completion",
		ScheduleSpec: "7d",
		Target:       "task",
		AutoReady:    true,
		Proposal: Proposal{
			Title:    "周度巡检任务",
			Body:     "检查仓库卫生",
			Product:  "workdeck",
			Priority: "P2",
			Criteria: []string{"巡检完成"},
		},
	})
	tickAny, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "human"})
	if err != nil {
		t.Fatalf("schedule.tick failed: %v", err)
	}
	_ = tickAny
	schedAfterTick := run(Input{Action: "show", ID: sched.ID})
	if schedAfterTick.ActiveInstanceID == "" {
		t.Fatal("expected active instance materialized on schedule.tick")
	}
	instID := schedAfterTick.ActiveInstanceID
	run(Input{Action: "cancel", ID: instID, Actor: "human", Note: "本周跳过"})
	schedAfterCancel := run(Input{Action: "show", ID: sched.ID})
	if schedAfterCancel.ActiveInstanceID != "" {
		t.Fatalf("expected parent schedule ActiveInstanceID cleared after cancel, got %s", schedAfterCancel.ActiveInstanceID)
	}

	// 3. Auto-done report on scheduled task also clears ActiveInstanceID via onInstanceClosed.
	sched2 := run(Input{
		Action:       "schedule.add",
		Actor:        "human",
		ScheduleMode: "after_completion",
		ScheduleSpec: "7d",
		Target:       "task",
		AutoReady:    true,
		Proposal: Proposal{
			Title:    "免验周度巡检",
			Body:     "免验直达 done",
			Product:  "workdeck",
			Priority: "P2",
			Criteria: []string{"巡检完成"},
		},
	})
	if _, err := Dispatch(dir, dir, Input{Action: "schedule.tick", Actor: "human"}); err != nil {
		t.Fatalf("schedule.tick 2 failed: %v", err)
	}
	s2 := run(Input{Action: "show", ID: sched2.ID})
	run(Input{Action: "claim", ID: s2.ActiveInstanceID, Actor: "gemini"})
	run(Input{Action: "check", ID: s2.ActiveInstanceID, Index: 1, Actor: "gemini"})
	instDone := run(Input{
		Action:   "report",
		ID:       s2.ActiveInstanceID,
		Actor:    "gemini",
		Note:     "巡检全部正常",
		Evidence: "0 异常",
		Steps:    "查看巡检日志",
	})
	if instDone.State != "done" {
		t.Fatalf("expected auto-done on scheduled task, got %s", instDone.State)
	}
	s2After := run(Input{Action: "show", ID: sched2.ID})
	if s2After.ActiveInstanceID != "" {
		t.Fatalf("expected parent schedule ActiveInstanceID cleared after auto-done report, got %s", s2After.ActiveInstanceID)
	}
}

func TestInboxApplyAdoptAndNoticePromoteVerifyResolution(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	runRec := func(in Input) Record {
		t.Helper()
		out, err := Dispatch(dir, dir, in)
		if err != nil {
			t.Fatalf("%s failed: %v", in.Action, err)
		}
		return out.(Record)
	}

	// 1. inbox.apply via JSON Pack: mirrors direct task add defaults & explicit overrides.
	idea := runRec(Input{
		Action: "inbox.add",
		Actor:  "dot",
		Proposal: Proposal{
			Title:   "收集箱整理测试灵感",
			Body:    "拆成多个不同 verify 策略的任务",
			Product: "workdeck",
		},
	})
	rawPack := []byte(`{
		"idea": "` + idea.ID + `",
		"tasks": [
			{"title": "收集箱-评审默认验收", "body": "需评审", "product": "workdeck", "priority": "P1", "criteria": ["完成"], "review": true},
			{"title": "收集箱-指定验收人默认验收", "body": "需独立验收", "product": "workdeck", "priority": "P2", "criteria": ["完成"], "verifier": "human"},
			{"title": "收集箱-显式免验覆盖评审", "body": "评审后直达完成", "product": "workdeck", "priority": "P2", "criteria": ["完成"], "review": true, "verify": false},
			{"title": "收集箱-普通任务显式验收", "body": "强制独立验收", "product": "workdeck", "priority": "P2", "criteria": ["完成"], "verify": true},
			{"title": "收集箱-普通任务默认免验", "body": "日常杂项", "product": "workdeck", "priority": "P3", "criteria": ["完成"]}
		]
	}`)
	var pack Pack
	if err := json.Unmarshal(rawPack, &pack); err != nil {
		t.Fatalf("unmarshal pack failed: %v", err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "inbox.apply", ID: idea.ID, Actor: "human", Pack: &pack}); err != nil {
		t.Fatalf("inbox.apply failed: %v", err)
	}
	listAny, err := Dispatch(dir, dir, Input{Action: "list"})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	byTitle := map[string]Record{}
	for _, r := range listAny.([]Record) {
		byTitle[r.Title] = r
	}
	expectVerify := map[string]bool{
		"收集箱-评审默认验收":    true,
		"收集箱-指定验收人默认验收": true,
		"收集箱-显式免验覆盖评审":  false,
		"收集箱-普通任务显式验收":  true,
		"收集箱-普通任务默认免验":  false,
	}
	for title, want := range expectVerify {
		r, ok := byTitle[title]
		if !ok {
			t.Fatalf("missing task %q from inbox.apply", title)
		}
		if r.NeedsVerify != want {
			t.Fatalf("inbox.apply %q: NeedsVerify=%v, want %v", title, r.NeedsVerify, want)
		}
	}

	// End-to-end check on review=true task from inbox.apply: report must stop at verify and reject self-accept.
	revTask := byTitle["收集箱-评审默认验收"]
	runRec(Input{Action: "ready", ID: revTask.ID, Actor: "human"})
	runRec(Input{Action: "claim", ID: revTask.ID, Actor: "gemini"})
	runRec(Input{Action: "plan", ID: revTask.ID, Actor: "gemini", Note: "方案已写"})
	runRec(Input{Action: "approve", ID: revTask.ID, Actor: "human"})
	runRec(Input{Action: "claim", ID: revTask.ID, Actor: "gemini"})
	runRec(Input{Action: "check", ID: revTask.ID, Index: 1, Actor: "gemini"})
	reported := runRec(Input{Action: "report", ID: revTask.ID, Actor: "gemini", Note: "完成", Evidence: "go test ok", Steps: "复核"})
	if reported.State != "verify" {
		t.Fatalf("expected inbox.apply review=true task report state=verify, got %s", reported.State)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "accept", ID: revTask.ID, Actor: "gemini"}); err == nil {
		t.Fatal("expected self-accept to be rejected on verify task")
	}

	// Ordinary task from inbox.apply still auto-completes to done.
	ordTask := byTitle["收集箱-普通任务默认免验"]
	runRec(Input{Action: "ready", ID: ordTask.ID, Actor: "human"})
	runRec(Input{Action: "claim", ID: ordTask.ID, Actor: "gemini"})
	runRec(Input{Action: "check", ID: ordTask.ID, Index: 1, Actor: "gemini"})
	ordDone := runRec(Input{Action: "report", ID: ordTask.ID, Actor: "gemini", Note: "完成", Evidence: "ok", Steps: "ok"})
	if ordDone.State != "done" {
		t.Fatalf("expected ordinary inbox.apply task to auto-done, got %s", ordDone.State)
	}

	// 2. inbox.adopt --target task: mirrors task add defaults & explicit overrides.
	newSug := func(title string) Record {
		return runRec(Input{
			Action: "inbox.add",
			Actor:  "dot",
			Proposal: Proposal{
				Title:   title,
				Body:    "建议正文",
				Product: "workdeck",
				Kind:    "suggestion",
			},
		})
	}
	adoptRev := runRec(Input{
		Action: "inbox.adopt", ID: newSug("采纳-评审默认验收").ID, Target: "task", Actor: "human",
		Proposal: Proposal{Review: true},
	})
	if !adoptRev.NeedsVerify {
		t.Fatal("inbox.adopt review=true: expected NeedsVerify=true")
	}
	adoptVerifier := runRec(Input{
		Action: "inbox.adopt", ID: newSug("采纳-指定验收人").ID, Target: "task", Actor: "human",
		Proposal: Proposal{Verifier: "human"},
	})
	if !adoptVerifier.NeedsVerify || adoptVerifier.Verifier != "human" {
		t.Fatalf("inbox.adopt verifier=human: expected NeedsVerify=true and Verifier=human, got verify=%v verifier=%q", adoptVerifier.NeedsVerify, adoptVerifier.Verifier)
	}
	adoptOverride := runRec(Input{
		Action: "inbox.adopt", ID: newSug("采纳-显式免验").ID, Target: "task", Actor: "human", VerifySet: true,
		Proposal: Proposal{Review: true, Verify: false},
	})
	if adoptOverride.NeedsVerify {
		t.Fatal("inbox.adopt review=true + verify=false: expected NeedsVerify=false")
	}
	adoptOrd := runRec(Input{
		Action: "inbox.adopt", ID: newSug("采纳-普通任务").ID, Target: "task", Actor: "human",
	})
	if adoptOrd.NeedsVerify {
		t.Fatal("inbox.adopt ordinary task: expected NeedsVerify=false")
	}

	// 3. notice.promote --target task: also uses resolveNeedsVerify.
	repOut, err := Dispatch(dir, dir, Input{
		Action: "notice.report", Actor: "probe", NoticeKey: "ci:verify-test", Status: "fail", Severity: "warn",
		Proposal: Proposal{Title: "告警测试", Body: "详情", Product: "workdeck"},
	})
	if err != nil {
		t.Fatalf("notice.report failed: %v", err)
	}
	noticeRec := repOut.(map[string]any)["notice"].(Record)
	promoted := runRec(Input{
		Action: "notice.promote", ID: noticeRec.ID, Target: "task", Actor: "human",
		Proposal: Proposal{Review: true},
	})
	if !promoted.NeedsVerify {
		t.Fatal("notice.promote review=true: expected NeedsVerify=true")
	}
}
