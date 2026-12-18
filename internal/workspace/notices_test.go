package workspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNoticeHeartbeatDebounceDedupEscalateAndRecover(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatal(err)
	}
	// Disable external notifiers for pure state machine test.
	t.Setenv("WORKDECK_DISABLE_NOTIFIERS", "1")

	// 1. Healthy heartbeat writes .runtime/probes.json only, zero NOTICE-*.md files.
	resAny, err := Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:demo",
		Status:    "ok",
		Now:       "2026-12-16T10:00:00Z",
		Actor:     "probe",
	})
	if err != nil {
		t.Fatal(err)
	}
	res := resAny.(map[string]any)
	if res["action"] != "heartbeat_ok" || res["changed"] != false {
		t.Fatalf("expected heartbeat_ok unchanged, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, ".runtime", "probes.json")); err != nil {
		t.Fatalf("expected .runtime/probes.json to exist: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "notices"))
	if len(entries) != 0 {
		t.Fatalf("expected 0 notice files after ok heartbeat, got %d", len(entries))
	}

	// 2. First failure below threshold=2 is debounced (still 0 NOTICE-*.md files).
	resAny, err = Dispatch(dir, dir, Input{
		Action:           "notice.report",
		NoticeKey:        "site:demo",
		Status:           "fail",
		Severity:         "warn",
		FailureThreshold: 2,
		Now:              "2026-12-16T10:05:00Z",
		Actor:            "probe",
		Proposal:         Proposal{Title: "demo HTTP 502", Body: "Bad Gateway", Product: "infra"},
	})
	if err != nil {
		t.Fatal(err)
	}
	res = resAny.(map[string]any)
	if res["action"] != "debounced" || res["consecutive_failures"] != 1 {
		t.Fatalf("expected debounced with 1 failure, got %+v", res)
	}

	// 3. Second consecutive failure hits threshold=2 -> opens NOTICE-*.md.
	resAny, err = Dispatch(dir, dir, Input{
		Action:           "notice.report",
		NoticeKey:        "site:demo",
		Status:           "fail",
		Severity:         "warn",
		FailureThreshold: 2,
		Now:              "2026-12-16T10:10:00Z",
		Actor:            "probe",
		Proposal:         Proposal{Title: "demo HTTP 502", Body: "Bad Gateway x2", Product: "infra"},
	})
	if err != nil {
		t.Fatal(err)
	}
	res = resAny.(map[string]any)
	if res["action"] != "opened" {
		t.Fatalf("expected opened, got %+v", res)
	}
	opened := res["notice"].(Record)
	if !strings.HasPrefix(opened.ID, "NOTICE-") || opened.State != "open" || opened.Occurrences != 2 || opened.Severity != "warn" {
		t.Fatalf("unexpected opened notice: %+v", opened)
	}

	// 4. Repeated identical failure deduplicates by key (increments occurrences, no new file).
	resAny, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:demo",
		Status:    "fail",
		Severity:  "warn",
		Now:       "2026-12-16T10:15:00Z",
		Actor:     "probe",
		Proposal:  Proposal{Body: "Still 502"},
	})
	if err != nil {
		t.Fatal(err)
	}
	res = resAny.(map[string]any)
	if res["action"] != "updated" {
		t.Fatalf("expected updated, got %+v", res)
	}
	updated := res["notice"].(Record)
	if updated.ID != opened.ID || updated.Occurrences != 3 {
		t.Fatalf("expected same notice with occurrences=3, got %+v", updated)
	}

	// 5. Severity escalation warn -> critical triggers escalated action.
	resAny, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:demo",
		Status:    "fail",
		Severity:  "critical",
		Now:       "2026-12-16T10:20:00Z",
		Actor:     "probe",
		Proposal:  Proposal{Title: "demo TLS expired", Body: "Certificate expired"},
	})
	if err != nil {
		t.Fatal(err)
	}
	res = resAny.(map[string]any)
	if res["action"] != "escalated" {
		t.Fatalf("expected escalated, got %+v", res)
	}
	escalated := res["notice"].(Record)
	if escalated.Severity != "critical" || escalated.Occurrences != 4 {
		t.Fatalf("unexpected escalated notice: %+v", escalated)
	}

	// 6. Brief includes open_notices.
	briefAny, err := Dispatch(dir, dir, Input{Action: "brief"})
	if err != nil {
		t.Fatal(err)
	}
	openNotices := briefAny.(map[string]any)["open_notices"].([]Record)
	if len(openNotices) != 1 || openNotices[0].ID != opened.ID {
		t.Fatalf("expected 1 open notice in brief, got %+v", openNotices)
	}

	// 7. Recovery ok auto-resolves the notice and clears open_notices.
	resAny, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:demo",
		Status:    "ok",
		Now:       "2026-12-16T10:25:00Z",
		Actor:     "probe",
	})
	if err != nil {
		t.Fatal(err)
	}
	res = resAny.(map[string]any)
	if res["action"] != "resolved" {
		t.Fatalf("expected resolved, got %+v", res)
	}
	resolved := res["notice"].(Record)
	if resolved.State != "resolved" || resolved.ResolvedAt != "2026-12-16T10:25:00Z" {
		t.Fatalf("unexpected resolved notice: %+v", resolved)
	}
	briefAny, _ = Dispatch(dir, dir, Input{Action: "brief"})
	if len(briefAny.(map[string]any)["open_notices"].([]Record)) != 0 {
		t.Fatalf("expected 0 open notices after recovery")
	}
}

func TestNoticeSnoozeDismissAndPromote(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_DISABLE_NOTIFIERS", "1")

	repAny, err := Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "ci:build",
		Status:    "fail",
		Severity:  "critical",
		Now:       "2026-12-16T10:00:00Z",
		Proposal:  Proposal{Title: "CI build failed", Body: "go test failed on main", Product: "workdeck"},
	})
	if err != nil {
		t.Fatal(err)
	}
	notice := repAny.(map[string]any)["notice"].(Record)

	// Snooze for 2h.
	snAny, err := Dispatch(dir, dir, Input{
		Action:    "notice.snooze",
		ID:        notice.ID,
		SnoozeFor: "2h",
		Now:       "2026-12-16T10:05:00Z",
		Note:      "等上游恢复",
		Actor:     "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	snoozed := snAny.(Record)
	if snoozed.State != "snoozed" || snoozed.SnoozedUntil != "2026-12-16T12:05:00Z" {
		t.Fatalf("unexpected snoozed notice: %+v", snoozed)
	}

	// Promote to TODO -> creates TODO with P1 (mapped from critical) and marks notice promoted.
	todoAny, err := Dispatch(dir, dir, Input{
		Action: "notice.promote",
		ID:     notice.ID,
		Target: "todo",
		Note:   "安排今天排查",
		Actor:  "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	createdTodo := todoAny.(Record)
	if !strings.HasPrefix(createdTodo.ID, "TODO-") || createdTodo.Priority != "P1" || createdTodo.Product != "workdeck" {
		t.Fatalf("unexpected promoted TODO: %+v", createdTodo)
	}
	shownAny, err := Dispatch(dir, dir, Input{Action: "show", ID: notice.ID})
	if err != nil {
		t.Fatal(err)
	}
	promoted := shownAny.(Record)
	if promoted.State != "promoted" || len(promoted.ConvertedTo) != 1 || promoted.ConvertedTo[0] != createdTodo.ID {
		t.Fatalf("unexpected promoted notice: %+v", promoted)
	}

	// Open another notice and promote to TASK.
	rep2Any, err := Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "ssl:expiry",
		Status:    "fail",
		Severity:  "warn",
		Proposal:  Proposal{Title: "TLS 即将到期", Body: "剩余 5 天", Product: "infra"},
	})
	if err != nil {
		t.Fatal(err)
	}
	n2 := rep2Any.(map[string]any)["notice"].(Record)
	taskAny, err := Dispatch(dir, dir, Input{
		Action: "notice.promote",
		ID:     n2.ID,
		Target: "task",
		Actor:  "human",
	})
	if err != nil {
		t.Fatal(err)
	}
	createdTask := taskAny.(Record)
	if !strings.HasPrefix(createdTask.ID, "TASK-") || createdTask.State != "backlog" || len(createdTask.Checks) == 0 {
		t.Fatalf("unexpected promoted TASK: %+v", createdTask)
	}
}

func TestNotifiersBarkWebhookQuietHoursAndEdgeTriggers(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var barkCalls []map[string]any
	var webhookCalls []map[string]any
	var webhookAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/bark-key-secret":
			barkCalls = append(barkCalls, payload)
		case "/webhook":
			webhookAuth = r.Header.Get("Authorization")
			webhookCalls = append(webhookCalls, payload)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "notifiers.yaml")
	t.Setenv("WORKDECK_NOTIFIERS_CONFIG", cfgPath)
	t.Setenv("TEST_WEBHOOK_TOKEN", "tok-12345")
	cfgYAML := `
quiet_hours:
  enabled: true
  start: "23:00"
  end: "08:00"
  timezone: "UTC"
  bypass_on_critical: true
channels:
  - name: bark
    type: bark
    enabled: true
    url: "` + srv.URL + `/bark-key-secret"
    group: "WorkDeck"
    sound: "minuet"
    min_severity: warn
    notify_on_recovery: true
  - name: ops
    type: webhook
    enabled: true
    url: "` + srv.URL + `/webhook"
    headers:
      Authorization: "Bearer ${TEST_WEBHOOK_TOKEN}"
    min_severity: warn
    notify_on_recovery: false
`
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. notifier.status masks endpoint paths and never exposes secrets.
	stAny, err := Dispatch(dir, dir, Input{Action: "notifier.status"})
	if err != nil {
		t.Fatal(err)
	}
	stBytes, _ := json.Marshal(stAny)
	if strings.Contains(string(stBytes), "bark-key-secret") || strings.Contains(string(stBytes), "tok-12345") {
		t.Fatalf("notifier.status leaked secret: %s", string(stBytes))
	}

	// 2. During quiet hours (02:00 UTC), warn is suppressed.
	_, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:quiet",
		Status:    "fail",
		Severity:  "warn",
		Now:       "2026-12-16T02:00:00Z",
		Proposal:  Proposal{Title: "Quiet warn", Body: "Should be suppressed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(barkCalls) != 0 || len(webhookCalls) != 0 {
		t.Fatalf("expected quiet hours to suppress warn, got bark=%d webhook=%d", len(barkCalls), len(webhookCalls))
	}
	mu.Unlock()

	// 3. During quiet hours (02:05 UTC), critical bypasses quiet hours!
	_, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:quiet",
		Status:    "fail",
		Severity:  "critical",
		Now:       "2026-12-16T02:05:00Z",
		Proposal:  Proposal{Title: "Critical outage", Body: "Server down"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(barkCalls) != 1 || len(webhookCalls) != 1 {
		t.Fatalf("expected critical to bypass quiet hours, got bark=%d webhook=%d", len(barkCalls), len(webhookCalls))
	}
	if barkCalls[0]["level"] != "timeSensitive" || barkCalls[0]["group"] != "WorkDeck" {
		t.Fatalf("unexpected bark payload: %+v", barkCalls[0])
	}
	if webhookAuth != "Bearer tok-12345" || webhookCalls[0]["transition"] != "escalated" {
		t.Fatalf("unexpected webhook delivery: auth=%q payload=%+v", webhookAuth, webhookCalls[0])
	}
	mu.Unlock()

	// 4. Repeated critical failure does NOT re-notify (edge-triggered).
	_, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:quiet",
		Status:    "fail",
		Severity:  "critical",
		Now:       "2026-12-16T10:00:00Z",
		Proposal:  Proposal{Title: "Critical outage", Body: "Still down"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(barkCalls) != 1 || len(webhookCalls) != 1 {
		t.Fatalf("expected edge-triggered dedup (no repeat push), got bark=%d webhook=%d", len(barkCalls), len(webhookCalls))
	}
	mu.Unlock()

	// 5. Recovery outside quiet hours (10:15 UTC) notifies Bark (notify_on_recovery=true) but skips webhook (false).
	_, err = Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "site:quiet",
		Status:    "ok",
		Now:       "2026-12-16T10:15:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(barkCalls) != 2 || len(webhookCalls) != 1 {
		t.Fatalf("expected recovery push on bark only, got bark=%d webhook=%d", len(barkCalls), len(webhookCalls))
	}
	if barkCalls[1]["level"] != "passive" {
		t.Fatalf("expected passive level on recovery, got %+v", barkCalls[1])
	}
	mu.Unlock()

	// 6. notifier.test sends to requested channel.
	testResAny, err := Dispatch(dir, dir, Input{
		Action:   "notifier.test",
		Channel:  "bark",
		Severity: "info",
		Now:      time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	testRes := testResAny.(map[string]any)["results"].([]NotifyDelivery)
	if len(testRes) != 1 || testRes[0].Status != "sent" {
		t.Fatalf("unexpected notifier.test result: %+v", testRes)
	}
}

func TestExistingWorkspaceIgnoresRuntimeOnNoticeReportAndSyncInit(t *testing.T) {
	dir := t.TempDir()
	if err := InitDir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_DISABLE_NOTIFIERS", "1")
	oldGitignore := ".DS_Store\n*.tmp\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(oldGitignore), 0644); err != nil {
		t.Fatal(err)
	}
	git := newGitRunner(t.Context(), dir)
	if _, err := git("init", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := git("config", "user.email", "test@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := git("config", "user.name", "Test User"); err != nil {
		t.Fatal(err)
	}
	if _, err := git("add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := git("commit", "-m", "init old workspace"); err != nil {
		t.Fatal(err)
	}

	// Reporting a healthy probe writes .runtime/probes.json and must NOT dirty git status.
	if _, err := Dispatch(dir, dir, Input{
		Action:    "notice.report",
		NoticeKey: "legacy:probe",
		Status:    "ok",
		Actor:     "probe",
	}); err != nil {
		t.Fatal(err)
	}
	dirty, err := countGitDirty(git)
	if err != nil {
		t.Fatal(err)
	}
	if dirty != 0 {
		status, _ := git("status", "--porcelain")
		t.Fatalf("expected 0 dirty files after notice.report in legacy workspace, got %d:\n%s", dirty, status)
	}

	// Running syncInit on an existing workspace should append .runtime/ to .gitignore.
	if _, err := syncInit(dir); err != nil {
		t.Fatal(err)
	}
	updatedIgnore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasGitignoreRule(string(updatedIgnore), ".runtime/") {
		t.Fatalf("expected syncInit to append .runtime/ to existing .gitignore, got:\n%s", string(updatedIgnore))
	}
}

func TestMacOSNotifierDelegatesToRunningNativeAppAndIsolatesTests(t *testing.T) {
	// 1. Without WORKDECK_NOTIFIERS_CONFIG set, go test must never dispatch to real user config.
	t.Setenv("WORKDECK_DISABLE_NOTIFIERS", "")
	t.Setenv("WORKDECK_NOTIFIERS_CONFIG", "")
	if got := dispatchNotifiers(NotifyEvent{Transition: "opened", Title: "test", Body: "body", Severity: "warn"}, time.Now(), ""); got != nil {
		t.Fatalf("expected nil deliveries when WORKDECK_NOTIFIERS_CONFIG is unset during go test, got %+v", got)
	}

	// 2. When WorkDeck.app is running, macos channel delegates to native UNUserNotificationCenter instead of osascript.
	cfgPath := filepath.Join(t.TempDir(), "notifiers.yaml")
	if err := os.WriteFile(cfgPath, []byte("channels:\n  - name: mac\n    type: macos\n    enabled: true\n    min_severity: info\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKDECK_NOTIFIERS_CONFIG", cfgPath)
	prev := workDeckDesktopRunning
	workDeckDesktopRunning = func() bool { return true }
	defer func() { workDeckDesktopRunning = prev }()

	deliveries := dispatchNotifiers(NotifyEvent{
		Transition: "opened",
		Title:      "待验收：任务",
		Body:       "交付完成",
		Severity:   "info",
	}, time.Now(), "")
	if len(deliveries) != 1 || deliveries[0].Status != "skipped" || deliveries[0].Reason != "delegated_to_native_app" {
		t.Fatalf("expected macos channel skipped as delegated_to_native_app, got %+v", deliveries)
	}
}
