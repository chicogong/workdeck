package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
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

// syncRateLimitState tracks GitHub HTTP 429 / rate-limit backoff and consecutive
// non-429 push failures under <workspace>/.runtime/sync-state.json so timers do
// not hammer a rate-limited remote or commit extra alert files into a stuck repo.
type syncRateLimitState struct {
	Consecutive429          int    `json:"consecutive_429"`
	RetryAfter              string `json:"retry_after,omitempty"`
	LastError               string `json:"last_error,omitempty"`
	UpdatedAt               string `json:"updated_at,omitempty"`
	ConsecutivePushFailures int    `json:"consecutive_push_failures,omitempty"`
	LastPushError           string `json:"last_push_error,omitempty"`
	LastPushFailAt          string `json:"last_push_fail_at,omitempty"`
	AheadCount              int    `json:"ahead_count,omitempty"`
	PushAlertNotifiedAt     string `json:"push_alert_notified_at,omitempty"`
	PushAlertSeverity       string `json:"push_alert_severity,omitempty"`
}

const (
	syncPushFailureThreshold = 3
	syncPushCriticalFailures = 6
	syncPushCriticalAhead    = 10
	syncPushAlertCooldown    = 6 * time.Hour
)

var (
	syncNow              = func() time.Time { return time.Now().UTC() }
	syncDispatchNotifier = dispatchNotifiers
)

func syncPushNoticeKey(branch string) string {
	b := strings.TrimSpace(branch)
	if b == "" {
		return "sync:push"
	}
	return "sync:push:" + b
}

func syncPushSeverity(failures, ahead int) string {
	if failures >= syncPushCriticalFailures || ahead >= syncPushCriticalAhead {
		return "critical"
	}
	return "warn"
}

func recordSyncPushFailure(dir, branch string, ahead int, err error) (syncRateLimitState, []NotifyDelivery) {
	st := loadSyncRateLimitState(dir)
	st.ConsecutivePushFailures++
	st.AheadCount = ahead
	nowTime := syncNow()
	ts := nowTime.Format(time.RFC3339)
	st.LastPushFailAt = ts
	st.UpdatedAt = ts
	if err != nil {
		st.LastPushError = singleLine(err.Error())
		st.LastError = st.LastPushError
	}
	var deliveries []NotifyDelivery
	if st.ConsecutivePushFailures >= syncPushFailureThreshold {
		sev := syncPushSeverity(st.ConsecutivePushFailures, ahead)
		shouldNotify := false
		transition := "opened"
		if st.PushAlertNotifiedAt == "" {
			shouldNotify = true
			transition = "opened"
		} else if sev == "critical" && st.PushAlertSeverity != "critical" {
			shouldNotify = true
			transition = "escalated"
		} else if lastAt, perr := time.Parse(time.RFC3339, st.PushAlertNotifiedAt); perr != nil || nowTime.Sub(lastAt) >= syncPushAlertCooldown {
			shouldNotify = true
			transition = "escalated"
		}
		if shouldNotify {
			st.PushAlertNotifiedAt = ts
			st.PushAlertSeverity = sev
			key := syncPushNoticeKey(branch)
			deliveries = syncDispatchNotifier(NotifyEvent{
				Transition: transition,
				Key:        key,
				Title:      fmt.Sprintf("WorkDeck 同步推送连续失败 %d 次（ahead=%d）", st.ConsecutivePushFailures, ahead),
				Body:       st.LastPushError,
				Severity:   sev,
				SourceKind: "sync",
				At:         ts,
			}, nowTime, "")
		}
	}
	_ = saveSyncRateLimitState(dir, st)
	return st, deliveries
}

func clearSyncPushFailuresOnSuccess(dir, branch string) []NotifyDelivery {
	st := loadSyncRateLimitState(dir)
	var deliveries []NotifyDelivery
	if st.PushAlertNotifiedAt != "" {
		nowTime := syncNow()
		ts := nowTime.Format(time.RFC3339)
		sev := st.PushAlertSeverity
		if sev == "" {
			sev = "warn"
		}
		deliveries = syncDispatchNotifier(NotifyEvent{
			Transition: "recovered",
			Key:        syncPushNoticeKey(branch),
			Title:      "WorkDeck 同步推送已恢复",
			Body:       "远端同步推送已成功，连续失败计数已清零。",
			Severity:   sev,
			SourceKind: "sync",
			At:         ts,
		}, nowTime, "")
	}
	clearSyncRateLimitState(dir)
	return deliveries
}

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
