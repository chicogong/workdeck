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
