package workspace

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	agentPollCacheFileName = "agent-polls.json"
	syncStateFileName      = "sync-state.json"
)

// agentPollCacheFile stores high-frequency worker poll heartbeats under
// <workspace>/.runtime/agent-polls.json (gitignored, zero Git noise on idle polls).
type agentPollCacheFile struct {
	LastPoll map[string]string `json:"last_poll"`
}

func loadAgentPollCache(dir string) agentPollCacheFile {
	p := filepath.Join(dir, ".runtime", agentPollCacheFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		return agentPollCacheFile{LastPoll: map[string]string{}}
	}
	var cache agentPollCacheFile
	if err := json.Unmarshal(b, &cache); err != nil || cache.LastPoll == nil {
		return agentPollCacheFile{LastPoll: map[string]string{}}
	}
	return cache
}

func recordAgentPoll(dir, actor, ts string) error {
	key := strings.ToLower(strings.TrimSpace(actor))
	if key == "" || strings.TrimSpace(ts) == "" {
		return nil
	}
	ensureRuntimeGitExclude(dir)
	cache := loadAgentPollCache(dir)
	cache.LastPoll[key] = ts
	rtDir := filepath.Join(dir, ".runtime")
	if err := os.MkdirAll(rtDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(rtDir, agentPollCacheFileName, append(b, '\n'))
}

func mergeRuntimeAgentPolls(dir string, records map[string]Record) {
	polls := loadAgentPollCache(dir)
	if len(polls.LastPoll) == 0 {
		return
	}
	for id, r := range records {
		if r.State != "agent" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(r.Title))
		rtTS := strings.TrimSpace(polls.LastPoll[key])
		if rtTS != "" && (r.LastPoll == "" || rtTS > r.LastPoll) {
			r.LastPoll = rtTS
			records[id] = r
		}
	}
}

// syncRateLimitState tracks GitHub HTTP 429 / rate-limit backoff under
// <workspace>/.runtime/sync-state.json so timers do not hammer a rate-limited remote.
type syncRateLimitState struct {
	Consecutive429 int    `json:"consecutive_429"`
	RetryAfter     string `json:"retry_after,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

var syncNow = func() time.Time { return time.Now().UTC() }

func loadSyncRateLimitState(dir string) syncRateLimitState {
	p := filepath.Join(dir, ".runtime", syncStateFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		return syncRateLimitState{}
	}
	var st syncRateLimitState
	if err := json.Unmarshal(b, &st); err != nil {
		return syncRateLimitState{}
	}
	return st
}

func saveSyncRateLimitState(dir string, st syncRateLimitState) error {
	ensureRuntimeGitExclude(dir)
	rtDir := filepath.Join(dir, ".runtime")
	if err := os.MkdirAll(rtDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(rtDir, syncStateFileName, append(b, '\n'))
}

func clearSyncRateLimitState(dir string) {
	_ = os.Remove(filepath.Join(dir, ".runtime", syncStateFileName))
}

func isGitRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "error: 429") ||
		strings.Contains(msg, "status 429") ||
		strings.Contains(msg, "http 429") ||
		strings.Contains(msg, "too many requests") ||
		strings.Contains(msg, "rate limit")
}

func syncRateLimitBackoff(consecutive int) time.Duration {
	switch {
	case consecutive <= 1:
		return 2 * time.Minute
	case consecutive == 2:
		return 5 * time.Minute
	case consecutive == 3:
		return 15 * time.Minute
	default:
		return 30 * time.Minute
	}
}

func recordSyncRateLimit(dir string, err error) syncRateLimitState {
	st := loadSyncRateLimitState(dir)
	st.Consecutive429++
	nowTime := syncNow()
	backoff := syncRateLimitBackoff(st.Consecutive429)
	st.RetryAfter = nowTime.Add(backoff).Format(time.RFC3339)
	st.UpdatedAt = nowTime.Format(time.RFC3339)
	if err != nil {
		st.LastError = err.Error()
	}
	_ = saveSyncRateLimitState(dir, st)
	return st
}

func activeSyncCooldown(dir string) (syncRateLimitState, time.Time, bool) {
	st := loadSyncRateLimitState(dir)
	if st.RetryAfter == "" {
		return st, time.Time{}, false
	}
	until, err := time.Parse(time.RFC3339, st.RetryAfter)
	if err != nil {
		return st, time.Time{}, false
	}
	if syncNow().Before(until) {
		return st, until, true
	}
	return st, until, false
}

var errSyncRateLimited = errors.New("git sync rate limited")
