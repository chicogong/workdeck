package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	workdeck "workdeck.local/workdeck"
)

// CompactRecord is a lean projection of Record that strips long markdown body,
// history, report, evidence, steps, and plan text for token-efficient reads.
type CompactRecord struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	State           string `json:"state"`
	Priority        string `json:"priority,omitempty"`
	Product         string `json:"product,omitempty"`
	Owner           string `json:"owner,omitempty"`
	Kind            string `json:"kind,omitempty"`
	SuggestionState string `json:"suggestion_state,omitempty"`
	Created         string `json:"created"`
	Updated         string `json:"updated"`
	Revision        int    `json:"revision"`
	Actor           string `json:"actor,omitempty"`
	ChecksDone      int    `json:"checks_done"`
	ChecksTotal     int    `json:"checks_total"`
	Severity        string `json:"severity,omitempty"`
	NoticeKey       string `json:"notice_key,omitempty"`
	Occurrences     int    `json:"occurrences,omitempty"`
	LastSeenAt      string `json:"last_seen_at,omitempty"`
}

// StatusCounts aggregates workspace counts across state, priority, type, and queues.
type StatusCounts struct {
	Total              int            `json:"total"`
	ByState            map[string]int `json:"by_state"`
	ByPriority         map[string]int `json:"by_priority"`
	ByType             map[string]int `json:"by_type"`
	PendingSuggestions int            `json:"pending_suggestions"`
	SchedulesDue       int            `json:"schedules_due"`
	OpenNotices        int            `json:"open_notices"`
}

// StatusHighlights lists active in-progress, awaiting-verification, and P0/P1 items.
type StatusHighlights struct {
	Doing        []CompactRecord `json:"doing"`
	Verify       []CompactRecord `json:"verify"`
	HighPriority []CompactRecord `json:"high_priority"`
}

// GitSyncStatus summarizes local Git cleanliness for a .workdeck data repository.
type GitSyncStatus struct {
	Behind                  int    `json:"behind"`
	LastChecked             string `json:"last_checked,omitempty"`
	CheckFailed             bool   `json:"check_failed,omitempty"`
	Git                     bool   `json:"git"`
	Branch                  string `json:"branch,omitempty"`
	HasUpstream             bool   `json:"has_upstream,omitempty"`
	Dirty                   int    `json:"dirty"`
	Modified                int    `json:"modified"`
	Untracked               int    `json:"untracked"`
	Ahead                   int    `json:"ahead,omitempty"`
	RecommendSync           bool   `json:"recommend_sync"`
	Recommendation          string `json:"recommendation,omitempty"`
	ConsecutivePushFailures int    `json:"consecutive_push_failures,omitempty"`
	LastPushError           string `json:"last_push_error,omitempty"`
	LastPushFailAt          string `json:"last_push_fail_at,omitempty"`
}

// WorkspaceStatus is returned by `workdeck status`.
type WorkspaceStatus struct {
	PriorityWarnings []string             `json:"priority_warnings,omitempty"`
	Workspace        string               `json:"workspace"`
	Version          string               `json:"version"`
	Counts           StatusCounts         `json:"counts"`
	Highlights       StatusHighlights     `json:"highlights"`
	SchedulesDue     []ScheduleDueSummary `json:"schedules_due"`
	OpenNotices      []CompactRecord      `json:"open_notices"`
	StaleChecked     []StaleCheckedTask   `json:"stale_checked,omitempty"`
	Sync             GitSyncStatus        `json:"sync"`
}

func compactRecord(r Record) CompactRecord {
	actor := ""
	if len(r.History) > 0 {
		actor = strings.TrimSpace(r.History[0].Actor)
	}
	checksDone := 0
	for _, c := range r.Checks {
		if c.Done {
			checksDone++
		}
	}
	return CompactRecord{
		ID:              r.ID,
		Title:           r.Title,
		State:           r.State,
		Priority:        r.Priority,
		Product:         r.Product,
		Owner:           r.Owner,
		Kind:            r.Kind,
		SuggestionState: r.SuggestionState,
		Created:         r.Created,
		Updated:         r.Updated,
		Revision:        r.Revision,
		Actor:           actor,
		ChecksDone:      checksDone,
		ChecksTotal:     len(r.Checks),
		Severity:        r.Severity,
		NoticeKey:       r.NoticeKey,
		Occurrences:     r.Occurrences,
		LastSeenAt:      r.LastSeenAt,
	}
}

func compactRecords(records []Record) []CompactRecord {
	out := make([]CompactRecord, 0, len(records))
	for _, r := range records {
		out = append(out, compactRecord(r))
	}
	return out
}

func recordType(r Record) string {
	switch {
	case strings.HasPrefix(r.ID, "TODO-"):
		return "todo"
	case strings.HasPrefix(r.ID, "TASK-"):
		return "task"
	case strings.HasPrefix(r.ID, "IDEA-"):
		if strings.EqualFold(r.Kind, "suggestion") {
			return "suggestion"
		}
		return "idea"
	case strings.HasPrefix(r.ID, "SCHED-"):
		return "schedule"
	case strings.HasPrefix(r.ID, "NOTICE-"):
		return "notice"
	case strings.HasPrefix(r.ID, "AGENT-"):
		return "agent"
	case strings.HasPrefix(r.ID, "CARD-"):
		return "product"
	case strings.HasPrefix(r.ID, "LINK-"):
		return "resource"
	default:
		return "other"
	}
}

func summarizeRecords(records []Record) (byState, byPriority, byType map[string]int) {
	byState = map[string]int{}
	byPriority = map[string]int{}
	byType = map[string]int{}
	for _, r := range records {
		byState[r.State]++
		p := strings.ToUpper(strings.TrimSpace(r.Priority))
		if p == "" {
			p = "none"
		}
		byPriority[p]++
		byType[recordType(r)]++
	}
	return byState, byPriority, byType
}

func (s *Store) compactBrief() map[string]any {
	records := s.list()
	byState, byPriority, byType := summarizeRecords(records)
	nowTime := time.Now()
	return map[string]any{
		"compact":       true,
		"total":         len(records),
		"counts":        byState,
		"by_state":      byState,
		"by_priority":   byPriority,
		"by_type":       byType,
		"records":       compactRecords(records),
		"schedules_due": s.dueSchedules(nowTime),
		"open_notices":  compactRecords(s.openNotices(nowTime)),
		"workspace":     s.Dir,
		"version":       strings.TrimSpace(workdeck.Version),
		"catalogStamp":  catalogStamp(s.Dir),
	}
}

func isActiveForHighlight(r Record) bool {
	switch r.State {
	case "done", "completed", "canceled", "organized", "archived", "resolved", "promoted":
		return false
	}
	if folder(r.ID) == "inbox" && strings.EqualFold(r.Kind, "suggestion") {
		if strings.EqualFold(r.SuggestionState, "adopted") || strings.EqualFold(r.SuggestionState, "declined") {
			return false
		}
	}
	return true
}

func sortHighlights(items []CompactRecord) {
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		ra, rb := priorityRank(a.Priority), priorityRank(b.Priority)
		if ra != rb {
			return ra < rb
		}
		if a.Updated != b.Updated {
			return a.Updated > b.Updated
		}
		return a.ID < b.ID
	})
}

var priorityLabel = regexp.MustCompile(`(?i)^(?:\[[^\]]{1,24}\]|【[^】]{1,24}】)?\s*[\[【](P[0-4])[\]】]`)

func (s *Store) status() WorkspaceStatus {
	records := s.list()
	byState, byPriority, byType := summarizeRecords(records)
	nowTime := time.Now()
	schedulesDue := s.dueSchedules(nowTime)
	openNotices := compactRecords(s.openNotices(nowTime))

	doing := []CompactRecord{}
	verify := []CompactRecord{}
	highPriority := []CompactRecord{}
	pendingSuggestions := 0
	var warnings []string

	for _, r := range records {
		if folder(r.ID) == "todos" && r.State == "todo" {
			label := priorityLabel.FindStringSubmatch(strings.TrimSpace(r.Title))
			if r.Priority == "" {
				warnings = append(warnings, r.ID+" 缺少优先级")
			} else if len(label) > 1 && !strings.EqualFold(label[1], r.Priority) {
				warnings = append(warnings, r.ID+" 标题与字段不一致，按 "+r.Priority+" 展示")
			}
		}
		if folder(r.ID) == "inbox" && strings.EqualFold(r.Kind, "suggestion") && strings.EqualFold(r.SuggestionState, "pending") {
			pendingSuggestions++
		}
		if r.State == "doing" || (folder(r.ID) == "todos" && r.State == "todo" && r.Owner != "") {
			doing = append(doing, compactRecord(r))
		}
		if r.State == "verify" {
			verify = append(verify, compactRecord(r))
		}
		if (strings.EqualFold(r.Priority, "P0") || strings.EqualFold(r.Priority, "P1")) && isActiveForHighlight(r) {
			highPriority = append(highPriority, compactRecord(r))
		}
	}

	sortHighlights(doing)
	sortHighlights(verify)
	sortHighlights(highPriority)

	sort.Strings(warnings)
	return WorkspaceStatus{PriorityWarnings: warnings,
		Workspace: s.Dir,
		Version:   strings.TrimSpace(workdeck.Version),
		Counts: StatusCounts{
			Total:              len(records),
			ByState:            byState,
			ByPriority:         byPriority,
			ByType:             byType,
			PendingSuggestions: pendingSuggestions,
			SchedulesDue:       len(schedulesDue),
			OpenNotices:        len(openNotices),
		},
		Highlights: StatusHighlights{
			Doing:        doing,
			Verify:       verify,
			HighPriority: highPriority,
		},
		SchedulesDue: schedulesDue,
		OpenNotices:  openNotices,
		StaleChecked: findStaleCheckedTasks(s.Records, nowTime),
		Sync:         gitSyncStatus(s.Dir),
	}
}

func gitSyncStatus(dir string) GitSyncStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	gitRaw := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		b, e := cmd.CombinedOutput()
		if e != nil {
			return "", e
		}
		return string(b), nil
	}
	git := func(args ...string) (string, error) {
		out, err := gitRaw(args...)
		return strings.TrimSpace(out), err
	}
	top, e := git("rev-parse", "--show-toplevel")
	if e != nil {
		return GitSyncStatus{Git: false}
	}
	top, _ = filepath.EvalSymlinks(top)
	real, e := filepath.EvalSymlinks(dir)
	if e != nil || real != top {
		return GitSyncStatus{Git: false}
	}
	branch, err := git("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || branch == "" {
		branch, _ = git("symbolic-ref", "--short", "HEAD")
	}
	_, upErr := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	hasUpstream := upErr == nil
	ahead, behind := 0, 0
	if hasUpstream {
		if raw, aerr := git("rev-list", "--left-right", "--count", "HEAD...@{u}"); aerr == nil {
			_, _ = fmt.Sscan(raw, &ahead, &behind)
		}
	}
	porcelain, _ := gitRaw("status", "--porcelain", "-uall")
	modified, untracked := 0, 0
	for _, line := range strings.Split(strings.TrimRight(porcelain, "\r\n"), "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "?? ") {
			untracked++
		} else {
			modified++
		}
	}
	dirty := modified + untracked
	syncSt := loadSyncRateLimitState(dir)
	o := observation(dir, git)
	recommend := dirty > 0 || ahead > 0 || behind > 0 || o.CheckFailed || syncSt.ConsecutivePushFailures > 0
	recText := ""
	if recommend {
		recText = "workdeck sync preview"
		if dirty == 0 && ahead == 0 && hasUpstream {
			recText = "workdeck sync auto-pull"
		}
	}
	res := GitSyncStatus{
		Git:         true,
		Branch:      branch,
		HasUpstream: hasUpstream,
		Dirty:       dirty,
		Modified:    modified,
		Untracked:   untracked,
		Ahead:       ahead, Behind: behind, LastChecked: o.LastChecked, CheckFailed: o.CheckFailed,
		RecommendSync:  recommend,
		Recommendation: recText,
	}
	if syncSt.ConsecutivePushFailures > 0 {
		res.ConsecutivePushFailures = syncSt.ConsecutivePushFailures
		res.LastPushError = syncSt.LastPushError
		res.LastPushFailAt = syncSt.LastPushFailAt
	}
	return res
}
