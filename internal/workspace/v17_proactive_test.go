package workspace

import (
	"testing"
)

func TestV17DiscoveryModeAndProactiveRouting(t *testing.T) {
	dir := t.TempDir()
	if _, err := Dispatch(dir, "", Input{Action: "init"}); err != nil {
		t.Fatalf("init: %v", err)
	}

	// 1. Add proactive idea via ProactiveOnly shorthand + SuggestedBot.
	rawIdea, err := Dispatch(dir, "", Input{
		Action:        "inbox.add",
		Actor:         "claude",
		ProactiveOnly: true,
		Proposal: Proposal{
			Title:        "巡检发现未清理的旧分支",
			Body:         "建议定期清理超过 30 天未合并的旧分支。",
			Product:      "workdeck",
			Priority:     "P1",
			Kind:         "suggestion",
			SuggestedBot: "grok-bot",
		},
	})
	if err != nil {
		t.Fatalf("inbox.add proactive: %v", err)
	}
	idea := rawIdea.(Record)
	if idea.DiscoveryMode != "proactive" {
		t.Fatalf("expected discovery_mode=proactive, got %q", idea.DiscoveryMode)
	}
	if idea.SuggestedBot != "grok-bot" {
		t.Fatalf("expected suggested_bot=grok-bot, got %q", idea.SuggestedBot)
	}

	// 2. Add a user-originated idea (default empty or explicit user).
	if _, err := Dispatch(dir, "", Input{
		Action: "inbox.add",
		Actor:  "owner",
		Proposal: Proposal{
			Title:         "用户提出的常规想法",
			Body:          "常规优化点",
			Product:       "workdeck",
			DiscoveryMode: "user",
		},
	}); err != nil {
		t.Fatalf("inbox.add user: %v", err)
	}

	// 3. Invalid discovery_mode rejected.
	if _, err := Dispatch(dir, "", Input{
		Action: "inbox.add",
		Actor:  "owner",
		Proposal: Proposal{
			Title:         "非法模式",
			Body:          "内容",
			DiscoveryMode: "invalid-mode",
		},
	}); err == nil {
		t.Fatal("expected error for invalid discovery_mode")
	}

	// 4. Filter inbox by ProactiveOnly and by SuggestedBot.
	proListRaw, err := Dispatch(dir, "", Input{
		Action:        "inbox.list",
		ProactiveOnly: true,
	})
	if err != nil {
		t.Fatalf("inbox.list proactive: %v", err)
	}
	proList := proListRaw.([]Record)
	if len(proList) != 1 || proList[0].ID != idea.ID {
		t.Fatalf("expected 1 proactive idea (%s), got %d", idea.ID, len(proList))
	}

	botListRaw, err := Dispatch(dir, "", Input{
		Action:   "inbox.list",
		Proposal: Proposal{SuggestedBot: "grok-bot"},
	})
	if err != nil {
		t.Fatalf("inbox.list suggested_bot: %v", err)
	}
	botList := botListRaw.([]Record)
	if len(botList) != 1 || botList[0].ID != idea.ID {
		t.Fatalf("expected 1 grok-bot idea, got %d", len(botList))
	}

	// 5. Adopt idea -> TASK inherits DiscoveryMode and SuggestedBot.
	taskRaw, err := Dispatch(dir, "", Input{
		Action:    "inbox.adopt",
		ID:        idea.ID,
		Target:    "task",
		AutoReady: true,
		Actor:     "owner",
		Proposal: Proposal{
			Criteria: []string{"分支清理脚本通过测试"},
		},
	})
	if err != nil {
		t.Fatalf("inbox.adopt task: %v", err)
	}
	taskRec := taskRaw.(Record)
	if taskRec.DiscoveryMode != "proactive" || taskRec.SuggestedBot != "grok-bot" {
		t.Fatalf("adopted task should inherit proactive + grok-bot, got mode=%q bot=%q", taskRec.DiscoveryMode, taskRec.SuggestedBot)
	}

	// 6. Ready queue filters by ProactiveOnly and SuggestedBot.
	readyRaw, err := Dispatch(dir, "", Input{
		Action:        "ready.queue",
		ProactiveOnly: true,
		Proposal:      Proposal{SuggestedBot: "grok-bot"},
	})
	if err != nil {
		t.Fatalf("ready.queue: %v", err)
	}
	readyList := readyRaw.([]Record)
	if len(readyList) != 1 || readyList[0].ID != taskRec.ID {
		t.Fatalf("expected 1 ready proactive grok-bot task, got %d", len(readyList))
	}

	// 7. Idea -> TODO inherits DiscoveryMode and todo.update can update suggested_bot + discovery_mode.
	rawIdea2, err := Dispatch(dir, "", Input{
		Action: "inbox.add",
		Actor:  "gemini",
		Proposal: Proposal{
			Title:         "主动发现的待办候选",
			Body:          "需要跟进",
			DiscoveryMode: "proactive",
			SuggestedBot:  "codex",
		},
	})
	if err != nil {
		t.Fatalf("inbox.add idea2: %v", err)
	}
	idea2 := rawIdea2.(Record)
	todoRaw, err := Dispatch(dir, "", Input{
		Action: "inbox.todo",
		ID:     idea2.ID,
		Actor:  "owner",
	})
	if err != nil {
		t.Fatalf("inbox.todo: %v", err)
	}
	todoRec := todoRaw.(Record)
	if todoRec.DiscoveryMode != "proactive" || todoRec.SuggestedBot != "codex" {
		t.Fatalf("ideaTodo should inherit proactive + codex, got mode=%q bot=%q", todoRec.DiscoveryMode, todoRec.SuggestedBot)
	}

	updatedTodoRaw, err := Dispatch(dir, "", Input{
		Action:           "todo.update",
		ID:               todoRec.ID,
		Actor:            "owner",
		SuggestedBotSet:  true,
		DiscoveryModeSet: true,
		Proposal: Proposal{
			SuggestedBot:  "grok-bot",
			DiscoveryMode: "reactive",
		},
	})
	if err != nil {
		t.Fatalf("todo.update: %v", err)
	}
	updatedTodo := updatedTodoRaw.(Record)
	if updatedTodo.SuggestedBot != "grok-bot" || updatedTodo.DiscoveryMode != "reactive" {
		t.Fatalf("todo.update failed, got bot=%q mode=%q", updatedTodo.SuggestedBot, updatedTodo.DiscoveryMode)
	}

	// 8. Clear discovery_mode and suggested_bot via inbox.update / update.
	clearedRaw, err := Dispatch(dir, "", Input{
		Action:           "update",
		ID:               taskRec.ID,
		Actor:            "owner",
		SuggestedBotSet:  true,
		DiscoveryModeSet: true,
		Proposal: Proposal{
			SuggestedBot:  "",
			DiscoveryMode: "",
		},
	})
	if err != nil {
		t.Fatalf("task update clear: %v", err)
	}
	cleared := clearedRaw.(Record)
	if cleared.SuggestedBot != "" || cleared.DiscoveryMode != "" {
		t.Fatalf("expected cleared bot & mode, got bot=%q mode=%q", cleared.SuggestedBot, cleared.DiscoveryMode)
	}
}
