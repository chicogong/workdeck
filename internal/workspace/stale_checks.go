package workspace

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	staleCheckedNoticePrefix = "task:unreported:"
	staleCheckedInfoAfter    = 2 * time.Hour
	staleCheckedWarnAfter    = 24 * time.Hour
)

// StaleCheckedTask summarizes a doing task whose checklist is 100% done but has
// gone unreported past staleCheckedInfoAfter.
type StaleCheckedTask struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Owner      string `json:"owner,omitempty"`
	Product    string `json:"product,omitempty"`
	ChecksDone int    `json:"checks_done"`
	Updated    string `json:"updated"`
	AgeHours   int    `json:"age_hours"`
	Severity   string `json:"severity"` // info | warn
}

func allChecksDone(checks []Check) bool {
	if len(checks) == 0 {
		return false
	}
	for _, c := range checks {
		if !c.Done {
			return false
		}
	}
	return true
}

func parseRecordTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func findStaleCheckedTasks(records map[string]Record, now time.Time) []StaleCheckedTask {
	out := []StaleCheckedTask{}
	ref := now.UTC()
	for _, r := range records {
		if folder(r.ID) != "tasks" || r.State != "doing" || !allChecksDone(r.Checks) {
			continue
		}
		updatedAt, ok := parseRecordTime(r.Updated)
		if !ok {
			continue
		}
		age := ref.Sub(updatedAt)
		if age < staleCheckedInfoAfter {
			continue
		}
		sev := "info"
		if age >= staleCheckedWarnAfter {
			sev = "warn"
		}
		out = append(out, StaleCheckedTask{
			ID:         r.ID,
			Title:      r.Title,
			Owner:      r.Owner,
			Product:    r.Product,
			ChecksDone: len(r.Checks),
			Updated:    r.Updated,
			AgeHours:   int(age / time.Hour),
			Severity:   sev,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AgeHours != out[j].AgeHours {
			return out[i].AgeHours > out[j].AgeHours
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// reconcileStaleCheckedTasks opens/escalates at most one deduplicated NOTICE per
// stale 100%-checked doing task and auto-resolves notices once tasks move on.
// Already-open notices at the same or higher severity are NOT rewritten, avoiding
// recurring commit churn on healthy/idle ticks.
func (s *Store) reconcileStaleCheckedTasks(now time.Time, actor string) {
	ref := now.UTC()
	nowRFC3339 := ref.Format(time.RFC3339)
	stale := findStaleCheckedTasks(s.Records, ref)
	staleKeys := make(map[string]StaleCheckedTask, len(stale))
	for _, st := range stale {
		key := staleCheckedNoticePrefix + st.ID
		staleKeys[key] = st
		existing, hasActive := s.findActiveNoticeByKey(key)
		if hasActive && severityRank(st.Severity) <= severityRank(existing.Severity) {
			continue
		}
		owner := st.Owner
		if owner == "" {
			owner = "unassigned"
		}
		_, _ = s.noticeReport(Input{
			Action:           "notice.report",
			Actor:            actor,
			NoticeKey:        key,
			Status:           "fail",
			Severity:         st.Severity,
			SourceKind:       "workflow",
			FailureThreshold: 1,
			Now:              nowRFC3339,
			Proposal: Proposal{
				Product: st.Product,
				Title:   fmt.Sprintf("任务 %s 已全勾 (%d/%d) 但 %dh 未 report", st.ID, st.ChecksDone, st.ChecksDone, st.AgeHours),
				Body:    fmt.Sprintf("执行人 @%s · %s\n任务处于 doing 且验收项已全部勾选，但已滞留 %d 小时未调用 report。请确认是否已完工并提交交付报告，或取消勾选继续推进。", owner, st.Title, st.AgeHours),
			},
		})
	}

	// Auto-resolve any open/snoozed task:unreported:* notice whose task is no longer stale.
	var toResolve []string
	for _, r := range s.Records {
		if folder(r.ID) != "notices" || (r.State != "open" && r.State != "snoozed") {
			continue
		}
		if !strings.HasPrefix(r.NoticeKey, staleCheckedNoticePrefix) {
			continue
		}
		if _, stillStale := staleKeys[r.NoticeKey]; !stillStale {
			toResolve = append(toResolve, r.NoticeKey)
		}
	}
	sort.Strings(toResolve)
	for _, key := range toResolve {
		_, _ = s.noticeReport(Input{
			Action:    "notice.report",
			Actor:     actor,
			NoticeKey: key,
			Status:    "ok",
			Now:       nowRFC3339,
			Note:      "任务已离开 doing 或存在未勾选项，自动关闭提醒",
		})
	}
}
