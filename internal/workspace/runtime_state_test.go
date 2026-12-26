package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIdlePollDoesNotDirtyAgentMarkdownAndUpdatesRuntimeLastPoll(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test")
	runGit("config", "user.email", "test@example.com")

	if _, err := Dispatch(dir, dir, Input{
		Action:           "roster.set",
		ID:               "codex-dev",
		Actor:            "human",
		AgentHarness:     "codex",
		AgentSessionMode: "headless",
		Proposal:         Proposal{Body: "codex-dev headless worker"},
	}); err != nil {
		t.Fatalf("roster.set failed: %v", err)
	}
	runGit("add", "-A")
	runGit("commit", "-m", "init workspace")

	agentFiles, err := filepath.Glob(filepath.Join(dir, "catalog", "AGENT-*.md"))
	if err != nil || len(agentFiles) != 1 {
		t.Fatalf("expected 1 AGENT-*.md, got %v (err=%v)", agentFiles, err)
	}
	origBytes, err := os.ReadFile(agentFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(origBytes), "lastPoll:") {
		t.Fatalf("expected AGENT-*.md not to serialize lastPoll, got:\n%s", string(origBytes))
	}

	for i := 0; i < 2; i++ {
		if _, err := Dispatch(dir, dir, Input{Action: "poll", Actor: "codex-dev"}); err != nil {
			t.Fatalf("poll #%d failed: %v", i+1, err)
		}
	}

	afterBytes, err := os.ReadFile(agentFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(afterBytes) != string(origBytes) {
		t.Fatalf("idle poll mutated AGENT-*.md!\nbefore:\n%s\nafter:\n%s", origBytes, afterBytes)
	}
	if st := runGit("status", "--short"); st != "" {
		t.Fatalf("expected clean git status after idle polls, got:\n%s", st)
	}

	if _, err := os.Stat(filepath.Join(dir, ".runtime", agentPollCacheFileName)); err != nil {
		t.Fatalf("expected .runtime/%s to exist: %v", agentPollCacheFileName, err)
	}
	rosterRes, err := Dispatch(dir, dir, Input{Action: "roster.list"})
	if err != nil {
		t.Fatalf("roster.list failed: %v", err)
	}
	list := rosterRes.(RosterListResult)
	if len(list.Agents) != 1 || list.Agents[0].LastPoll == "" {
		t.Fatalf("expected roster.list to merge runtime LastPoll, got %+v", list.Agents)
	}
}

func TestGitSyncAutoSkipsPushWhenAheadZero(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)

	var pushCalls int
	baseGit := func(args ...string) (string, error) {
		if len(args) > 0 && args[0] == "push" {
			pushCalls++
		}
		cmd := exec.Command("git", append([]string{"-C", localA}, args...)...)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}

	raw, err := gitSyncAuto(localA, baseGit)
	if err != nil {
		t.Fatalf("gitSyncAuto failed: %v", err)
	}
	res := raw.(map[string]any)
	if res["committed"] != false || res["pulled"] != true || res["pushed"] != false {
		t.Fatalf("expected committed=false pulled=true pushed=false on clean ahead=0 repo, got %+v", res)
	}
	if pushCalls != 0 {
		t.Fatalf("expected 0 git push calls when ahead==0, got %d", pushCalls)
	}
}

func TestGitSyncAutoRateLimit429BackoffAndRecovery(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)
	origNow := syncNow
	defer func() { syncNow = origNow }()

	baseTime := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	syncNow = func() time.Time { return baseTime }

	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "gemini",
		Proposal: Proposal{Title: "rate limit test", Body: "body"},
	}); err != nil {
		t.Fatal(err)
	}

	fail429 := true
	var remoteCalls int
	mockGit := func(args ...string) (string, error) {
		if len(args) > 0 && (args[0] == "pull" || args[0] == "push") {
			remoteCalls++
			if args[0] == "push" && fail429 {
				return "", errors.New("fatal: unable to access remote origin: The requested URL returned error: 429")
			}
		}
		cmd := exec.Command("git", append([]string{"-C", localA}, args...)...)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}

	_, err := gitSyncAuto(localA, mockGit)
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected 429 backoff error, got: %v", err)
	}
	st := loadSyncRateLimitState(localA)
	if st.Consecutive429 != 1 || st.RetryAfter != baseTime.Add(2*time.Minute).Format(time.RFC3339) {
		t.Fatalf("unexpected sync rate limit state: %+v", st)
	}

	syncNow = func() time.Time { return baseTime.Add(30 * time.Second) }
	beforeCalls := remoteCalls
	raw, err := gitSyncAuto(localA, mockGit)
	if err != nil {
		t.Fatalf("expected cooldown response without error, got: %v", err)
	}
	res := raw.(map[string]any)
	if res["rate_limited"] != true || res["pushed"] != false || res["pulled"] != false {
		t.Fatalf("expected rate_limited=true pulled=false pushed=false, got %+v", res)
	}
	if remoteCalls != beforeCalls {
		t.Fatalf("expected 0 remote git calls during cooldown, got +%d", remoteCalls-beforeCalls)
	}

	syncNow = func() time.Time { return baseTime.Add(3 * time.Minute) }
	fail429 = false
	raw, err = gitSyncAuto(localA, mockGit)
	if err != nil {
		t.Fatalf("expected recovery sync to succeed, got: %v", err)
	}
	res = raw.(map[string]any)
	if res["pushed"] != true || res["pulled"] != true {
		t.Fatalf("expected pushed=true pulled=true on recovery, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(localA, ".runtime", syncStateFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected .runtime/%s to be cleared after successful sync", syncStateFileName)
	}
}

func TestGitSyncAutoPushFailureAlertThrottleAndRecovery(t *testing.T) {
	_, localA, _ := setupGitSyncPair(t)
	origNow := syncNow
	origNotify := syncDispatchNotifier
	defer func() {
		syncNow = origNow
		syncDispatchNotifier = origNotify
	}()

	baseTime := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	syncNow = func() time.Time { return baseTime }

	var events []NotifyEvent
	syncDispatchNotifier = func(ev NotifyEvent, _ time.Time, _ string) []NotifyDelivery {
		events = append(events, ev)
		return nil
	}

	if _, err := Dispatch(localA, localA, Input{
		Action:   "todo.add",
		Actor:    "agy",
		Proposal: Proposal{Title: "push failure alert test", Body: "body"},
	}); err != nil {
		t.Fatal(err)
	}

	failPush := true
	mockGit := func(args ...string) (string, error) {
		if len(args) > 0 && args[0] == "push" && failPush {
			return "", errors.New("pre-push hook rejected attachment >1 MiB")
		}
		cmd := exec.Command("git", append([]string{"-C", localA}, args...)...)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}

	// Capture commit count after first auto-commit so we assert zero extra commits during repeated failures.
	if _, err := gitSyncAuto(localA, mockGit); err == nil {
		t.Fatalf("expected push failure #1")
	}
	countOut, err := exec.Command("git", "-C", localA, "rev-list", "--count", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	commitsAfterFirst := strings.TrimSpace(string(countOut))

	// Failure #2: still below threshold (3), zero notifications.
	if _, err := gitSyncAuto(localA, mockGit); err == nil || !strings.Contains(err.Error(), "连续 2 次") {
		t.Fatalf("expected consecutive=2 error, got: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("expected 0 notifications before threshold 3, got %+v", events)
	}

	// Failure #3: triggers "opened" warn notification.
	if _, err := gitSyncAuto(localA, mockGit); err == nil || !strings.Contains(err.Error(), "连续 3 次") {
		t.Fatalf("expected consecutive=3 error, got: %v", err)
	}
	if len(events) != 1 || events[0].Transition != "opened" || events[0].Severity != "warn" || events[0].Key != "sync:push:main" {
		t.Fatalf("unexpected opened alert: %+v", events)
	}

	// Failure #4 within 6h cooldown: throttled (no duplicate notification).
	syncNow = func() time.Time { return baseTime.Add(1 * time.Hour) }
	if _, err := gitSyncAuto(localA, mockGit); err == nil {
		t.Fatalf("expected push failure #4")
	}
	if len(events) != 1 {
		t.Fatalf("expected cooldown to suppress duplicate notification, got %+v", events)
	}

	// Failure #5 after 6h cooldown: sends escalated reminder.
	syncNow = func() time.Time { return baseTime.Add(7 * time.Hour) }
	if _, err := gitSyncAuto(localA, mockGit); err == nil {
		t.Fatalf("expected push failure #5")
	}
	if len(events) != 2 || events[1].Transition != "escalated" || events[1].Severity != "warn" {
		t.Fatalf("expected post-cooldown escalated warn alert, got %+v", events)
	}

	// Failure #6 within new cooldown: reaches critical threshold (6), escalates immediately.
	syncNow = func() time.Time { return baseTime.Add(8 * time.Hour) }
	if _, err := gitSyncAuto(localA, mockGit); err == nil {
		t.Fatalf("expected push failure #6")
	}
	if len(events) != 3 || events[2].Transition != "escalated" || events[2].Severity != "critical" {
		t.Fatalf("expected critical escalation at failure #6, got %+v", events)
	}

	// Assert zero extra commits were created in the stuck repo during repeated failures.
	countOutAfter, err := exec.Command("git", "-C", localA, "rev-list", "--count", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(countOutAfter)) != commitsAfterFirst {
		t.Fatalf("expected zero extra commits on push failures (before=%s after=%s)", commitsAfterFirst, strings.TrimSpace(string(countOutAfter)))
	}

	// Assert status & doctor surface the alert cleanly without writing to git.
	gs := gitSyncStatus(localA)
	if gs.ConsecutivePushFailures != 6 || !gs.RecommendSync {
		t.Fatalf("unexpected gitSyncStatus: %+v", gs)
	}
	doc, err := runDoctor(localA, localA)
	if err != nil {
		t.Fatal(err)
	}
	foundWarn := false
	for _, w := range doc.Warnings {
		if strings.Contains(w, "连续推送失败 6 次") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected doctor warning for consecutive push failures, got %+v", doc.Warnings)
	}

	// Recovery: push succeeds -> sends "recovered" and removes sync-state.json.
	failPush = false
	syncNow = func() time.Time { return baseTime.Add(9 * time.Hour) }
	if _, err := gitSyncAuto(localA, mockGit); err != nil {
		t.Fatalf("expected recovery sync to succeed, got: %v", err)
	}
	if len(events) != 4 || events[3].Transition != "recovered" || events[3].Key != "sync:push:main" {
		t.Fatalf("expected recovered notification, got %+v", events)
	}
	if _, err := os.Stat(filepath.Join(localA, ".runtime", syncStateFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected .runtime/%s cleared after recovery", syncStateFileName)
	}
}
