package workspace

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInboxSuggestionLifecycle(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatalf("initDir failed: %v", err)
	}

	// Add a regular idea and a collaborator suggestion.
	ideaAny, err := Dispatch(dir, dir, Input{
		Action:   "inbox.add",
		Proposal: Proposal{Title: "个人想法", Body: "随手记下的个人构想"},
		Actor:    "human",
	})
	if err != nil {
		t.Fatalf("inbox.add idea failed: %v", err)
	}
	idea := ideaAny.(Record)
	if idea.Kind != "" || idea.SuggestionState != "" {
		t.Fatalf("regular idea should not have suggestion fields: kind=%q state=%q", idea.Kind, idea.SuggestionState)
	}

	sugAny, err := Dispatch(dir, dir, Input{
		Action: "inbox.add",
		Proposal: Proposal{
			Title:            "增加建议清单过滤",
			Body:             "希望把外部建议与个人想法在收集箱里区分开",
			Kind:             "suggestion",
			Reporter:         "alice",
			Product:          "workdeck",
			SuggestedHarness: "codex",
			SuggestedModel:   "gpt-5.4",
			SuggestedBot:     "全栈开发",
			SuggestReason:    "涉及 Go 后端与 UI 改动",
		},
		Actor:     "codex",
		SourceURL: "https://example.com/thread/42",
	})
	if err != nil {
		t.Fatalf("inbox.add suggestion failed: %v", err)
	}
	sug := sugAny.(Record)
	if sug.Kind != "suggestion" || sug.SuggestionState != "pending" {
		t.Fatalf("unexpected suggestion kind/state: kind=%q sugState=%q", sug.Kind, sug.SuggestionState)
	}
	if sug.Reporter != "alice" || sug.URL != "https://example.com/thread/42" {
		t.Fatalf("unexpected reporter/url: reporter=%q url=%q", sug.Reporter, sug.URL)
	}
	if len(sug.History) == 0 || sug.History[0].Actor != "codex" {
		t.Fatalf("expected actor codex recorded separately from reporter, got %+v", sug.History)
	}
	if sug.State != "inbox" {
		t.Fatalf("suggestion must stay in inbox state, got %q", sug.State)
	}

	// Filter inbox by kind=idea vs kind=suggestion and suggestion_state=pending.
	ideasOnly, err := Dispatch(dir, dir, Input{Action: "inbox.list", Proposal: Proposal{Kind: "idea"}})
	if err != nil {
		t.Fatalf("inbox.list kind=idea failed: %v", err)
	}
	if got := ideasOnly.([]Record); len(got) != 1 || got[0].ID != idea.ID {
		t.Fatalf("expected only regular idea, got %+v", got)
	}
	sugsPending, err := Dispatch(dir, dir, Input{Action: "inbox.list", Proposal: Proposal{Kind: "suggestion"}, SuggestionState: "pending"})
	if err != nil {
		t.Fatalf("inbox.list kind=suggestion failed: %v", err)
	}
	if got := sugsPending.([]Record); len(got) != 1 || got[0].ID != sug.ID {
		t.Fatalf("expected 1 pending suggestion, got %+v", got)
	}

	// Adopt suggestion into TODO: original text preserved, converted_to recorded, state=adopted.
	todoAny, err := Dispatch(dir, dir, Input{
		Action: "inbox.adopt",
		ID:     sug.ID,
		Target: "todo",
		Actor:  "human",
	})
	if err != nil {
		t.Fatalf("inbox.adopt todo failed: %v", err)
	}
	todo := todoAny.(Record)
	if !strings.HasPrefix(todo.ID, "TODO-") || todo.State != "todo" {
		t.Fatalf("expected TODO record, got %+v", todo)
	}

	// Adopt same suggestion into backlog TASK (must never auto-start / become ready or doing).
	taskAny, err := Dispatch(dir, dir, Input{
		Action: "inbox.adopt",
		ID:     sug.ID,
		Target: "task",
		Actor:  "human",
	})
	if err != nil {
		t.Fatalf("inbox.adopt task failed: %v", err)
	}
	task := taskAny.(Record)
	if !strings.HasPrefix(task.ID, "TASK-") || task.State != "backlog" {
		t.Fatalf("expected backlog TASK, got id=%q state=%q", task.ID, task.State)
	}
	if task.SuggestedHarness != "codex" || task.SuggestedModel != "gpt-5.4" || task.SuggestedBot != "全栈开发" {
		t.Fatalf("expected suggested fields carried to adopted task, got %+v", task)
	}

	reloadedAny, err := Dispatch(dir, dir, Input{Action: "show", ID: sug.ID})
	if err != nil {
		t.Fatalf("show suggestion failed: %v", err)
	}
	reloaded := reloadedAny.(Record)
	if reloaded.SuggestionState != "adopted" {
		t.Fatalf("expected adopted suggestion state, got %q", reloaded.SuggestionState)
	}
	if reloaded.Body != sug.Body {
		t.Fatalf("original suggestion body must be preserved, got %q", reloaded.Body)
	}
	if len(reloaded.ConvertedTo) != 2 || reloaded.ConvertedTo[0] != todo.ID || reloaded.ConvertedTo[1] != task.ID {
		t.Fatalf("expected converted_to [%s %s], got %+v", todo.ID, task.ID, reloaded.ConvertedTo)
	}

	// Decline a second suggestion: must require note, preserve body, never create tasks.
	sug2Any, err := Dispatch(dir, dir, Input{
		Action: "inbox.add",
		Proposal: Proposal{
			Title:    "重做全部架构",
			Body:     "建议彻底重写存储层",
			Kind:     "suggestion",
			Reporter: "bob",
		},
		Actor: "gemini",
	})
	if err != nil {
		t.Fatalf("inbox.add sug2 failed: %v", err)
	}
	sug2 := sug2Any.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "inbox.decline", ID: sug2.ID, Actor: "human"}); err == nil {
		t.Fatalf("expected error when declining without decision_reason note")
	}
	declinedAny, err := Dispatch(dir, dir, Input{
		Action: "inbox.decline",
		ID:     sug2.ID,
		Note:   "当前阶段优先稳态迭代，不做底层重写",
		Actor:  "human",
	})
	if err != nil {
		t.Fatalf("inbox.decline failed: %v", err)
	}
	declined := declinedAny.(Record)
	if declined.SuggestionState != "declined" || declined.DecisionReason != "当前阶段优先稳态迭代，不做底层重写" {
		t.Fatalf("unexpected declined record: %+v", declined)
	}
	if declined.Body != sug2.Body {
		t.Fatalf("declined suggestion must preserve original body")
	}
}

func TestSuggestedAssignmentDoesNotRestrictClaimAndSupportsClearAndFilter(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatalf("initDir failed: %v", err)
	}

	// 1. Backward compatibility: task without suggested fields works normally.
	oldTaskAny, err := Dispatch(dir, dir, Input{
		Action: "add",
		Proposal: Proposal{
			Title:    "旧格式兼容任务",
			Body:     "没有建议字段的普通任务",
			Criteria: []string{"正常完成"},
		},
		Actor: "human",
	})
	if err != nil {
		t.Fatalf("add oldTask failed: %v", err)
	}
	oldTask := oldTaskAny.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "ready", ID: oldTask.ID, Actor: "human"}); err != nil {
		t.Fatalf("ready oldTask failed: %v", err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: oldTask.ID, Actor: "worker-a"}); err != nil {
		t.Fatalf("claim oldTask failed: %v", err)
	}

	// 2. Task with suggested fields: next/poll/claim MUST ignore suggested_* fields.
	taskAny, err := Dispatch(dir, dir, Input{
		Action: "add",
		Proposal: Proposal{
			Title:            "带建议分工的任务",
			Body:             "建议字段只供参考，不限制领取",
			Criteria:         []string{"可由任意执行者领取"},
			SuggestedHarness: "claude-code",
			SuggestedModel:   "claude-opus-4-6",
			SuggestedBot:     "架构师",
			SuggestReason:    "需要跨模块重构",
		},
		Actor: "human",
	})
	if err != nil {
		t.Fatalf("add suggested task failed: %v", err)
	}
	task := taskAny.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "ready", ID: task.ID, Actor: "human"}); err != nil {
		t.Fatalf("ready task failed: %v", err)
	}

	// Filter list & search by suggested fields.
	filteredAny, err := Dispatch(dir, dir, Input{
		Action: "list",
		Proposal: Proposal{
			SuggestedHarness: "claude-code",
			SuggestedModel:   "claude-opus-4-6",
			SuggestedBot:     "架构师",
		},
	})
	if err != nil {
		t.Fatalf("list by suggested fields failed: %v", err)
	}
	if got := filteredAny.([]Record); len(got) != 1 || got[0].ID != task.ID {
		t.Fatalf("expected 1 filtered task, got %+v", got)
	}
	searchAny, err := Dispatch(dir, dir, Input{Action: "search", Query: "跨模块重构"})
	if err != nil {
		t.Fatalf("search by suggest_reason failed: %v", err)
	}
	if got := searchAny.([]Record); len(got) != 1 || got[0].ID != task.ID {
		t.Fatalf("expected search to match suggest_reason, got %+v", got)
	}

	// A different actor ("other-worker") sees it via next and claims it via poll.
	nextAny, err := Dispatch(dir, dir, Input{Action: "next", Actor: "other-worker"})
	if err != nil {
		t.Fatalf("next failed: %v", err)
	}
	if got := nextAny.([]Record); len(got) != 1 || got[0].ID != task.ID {
		t.Fatalf("next must ignore suggested_* and return ready task, got %+v", got)
	}
	pollAny, err := Dispatch(dir, dir, Input{Action: "poll", Actor: "other-worker"})
	if err != nil {
		t.Fatalf("poll failed: %v", err)
	}
	rawPoll, _ := json.Marshal(pollAny)
	var pollResp struct {
		Status string  `json:"status"`
		Task   *Record `json:"task"`
	}
	if err := json.Unmarshal(rawPoll, &pollResp); err != nil {
		t.Fatalf("unmarshal poll response failed: %v", err)
	}
	if pollResp.Task == nil || pollResp.Task.ID != task.ID || pollResp.Task.Owner != "other-worker" {
		t.Fatalf("other-worker should claim task via poll despite suggested_bot=架构师, got %s", string(rawPoll))
	}

	// 3. Explicit assignee STILL restricts claiming with exact error message.
	assignedAny, err := Dispatch(dir, dir, Input{
		Action: "add",
		Proposal: Proposal{
			Title:            "明确指派的任务",
			Body:             "只有 assignee 可以领取",
			Criteria:         []string{"限制领取人"},
			Assignee:         "worker-only",
			SuggestedHarness: "codex",
		},
		Actor: "human",
	})
	if err != nil {
		t.Fatalf("add assigned task failed: %v", err)
	}
	assigned := assignedAny.(Record)
	if _, err := Dispatch(dir, dir, Input{Action: "ready", ID: assigned.ID, Actor: "human"}); err != nil {
		t.Fatalf("ready assigned failed: %v", err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "claim", ID: assigned.ID, Actor: "other-worker"}); err == nil || !strings.Contains(err.Error(), "此任务与领取人不匹配") {
		t.Fatalf("expected mismatch error for assignee, got %v", err)
	}

	// 4. Explicit clearing via *Set flags on update.
	updatedAny, err := Dispatch(dir, dir, Input{
		Action: "update",
		ID:     assigned.ID,
		Proposal: Proposal{
			SuggestedHarness: "",
			SuggestedModel:   "gpt-5.4",
		},
		SuggestedHarnessSet: true,
		SuggestedModelSet:   true,
		Actor:               "human",
	})
	if err != nil {
		t.Fatalf("update suggested fields failed: %v", err)
	}
	updated := updatedAny.(Record)
	if updated.SuggestedHarness != "" || updated.SuggestedModel != "gpt-5.4" {
		t.Fatalf("expected harness cleared and model set, got harness=%q model=%q", updated.SuggestedHarness, updated.SuggestedModel)
	}

	// 5. inbox.prompt, inbox.preview, inbox.apply preserve suggested fields.
	ideaAny, err := Dispatch(dir, dir, Input{
		Action:   "inbox.add",
		Proposal: Proposal{Title: "整理来源", Body: "需要拆分任务"},
		Actor:    "human",
	})
	if err != nil {
		t.Fatalf("inbox.add failed: %v", err)
	}
	idea := ideaAny.(Record)
	promptAny, err := Dispatch(dir, dir, Input{Action: "inbox.prompt", ID: idea.ID})
	if err != nil {
		t.Fatalf("inbox.prompt failed: %v", err)
	}
	prompt := promptAny.(string)
	for _, want := range []string{"suggested_harness", "suggested_model", "suggested_bot", "suggest_reason"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("inbox.prompt missing %q", want)
		}
	}
	pack := &Pack{
		Idea: idea.ID,
		Tasks: []Proposal{{
			Title:            "拆出的带建议任务",
			Body:             "验证 inbox.apply 保留建议字段",
			Criteria:         []string{"字段完整"},
			SuggestedHarness: "gemini-cli",
			SuggestedModel:   "gemini-2.5-pro",
			SuggestedBot:     "文档整理",
			SuggestReason:    "擅长长上下文文档",
		}},
	}
	if _, err := Dispatch(dir, dir, Input{Action: "inbox.preview", ID: idea.ID, Pack: pack}); err != nil {
		t.Fatalf("inbox.preview failed: %v", err)
	}
	if _, err := Dispatch(dir, dir, Input{Action: "inbox.apply", ID: idea.ID, Pack: pack, Actor: "human"}); err != nil {
		t.Fatalf("inbox.apply failed: %v", err)
	}
	appliedListAny, err := Dispatch(dir, dir, Input{Action: "list", Proposal: Proposal{SuggestedHarness: "gemini-cli"}})
	if err != nil {
		t.Fatalf("list after inbox.apply failed: %v", err)
	}
	applied := appliedListAny.([]Record)
	if len(applied) != 1 || applied[0].SuggestedHarness != "gemini-cli" || applied[0].SuggestReason != "擅长长上下文文档" {
		t.Fatalf("inbox.apply did not preserve suggested fields: %+v", applied)
	}
}
