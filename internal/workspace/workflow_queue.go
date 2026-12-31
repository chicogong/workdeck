package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	workdeck "workdeck.local/workdeck"
)

func who(s string) string {
	if s == "" {
		return "human"
	}
	return s
}
func eligible(r Record, actor string) bool {
	return (r.Assignee == "" || r.Assignee == actor) && (r.Exclude == "" || r.Exclude != actor)
}

func (r *Record) take(actor string) {
	r.Owner = actor
	r.State = "doing"
}

func refTimeOrNow(raw string) time.Time {
	if strings.TrimSpace(raw) != "" {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw)); err == nil {
			return t
		}
	}
	return time.Now()
}

func resolveDeferredTime(afterRaw, atRaw string, ref time.Time) (string, bool, error) {
	after := strings.TrimSpace(afterRaw)
	at := strings.TrimSpace(atRaw)
	if after == "" && at == "" {
		return "", false, nil
	}
	if strings.EqualFold(after, "0") || strings.EqualFold(after, "clear") || strings.EqualFold(at, "clear") || strings.EqualFold(at, "now") {
		return "", true, nil
	}
	if after != "" {
		d, err := parseNoticeDuration(after)
		if err != nil {
			return "", false, fmt.Errorf("无效延迟时长 %q（示例：30m、5h、1d）", after)
		}
		return ref.Add(d).UTC().Format(time.RFC3339), true, nil
	}
	// Parse --at / --until: RFC3339, "YYYY-MM-DD HH:MM", or local "HH:MM".
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	loc := ref.Location()
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", at, loc); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", at, loc); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	if mins, ok := parseClockMinutes(at); ok {
		localRef := ref.In(loc)
		cand := time.Date(localRef.Year(), localRef.Month(), localRef.Day(), mins/60, mins%60, 0, 0, loc)
		if !cand.After(localRef) {
			cand = cand.Add(24 * time.Hour)
		}
		return cand.UTC().Format(time.RFC3339), true, nil
	}
	return "", false, fmt.Errorf("无效时间格式 %q（支持 5h、03:00、2026-12-19 03:00 或 RFC3339）", at)
}

func isTaskDeferred(r Record, ref time.Time) bool {
	if strings.TrimSpace(r.StartAfter) == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(r.StartAfter))
	if err != nil {
		return false
	}
	return t.After(ref)
}

func (s *Store) queue(in Input) []Record {
	ref := refTimeOrNow(in.Now)
	out := []Record{}
	for _, r := range s.Records {
		if r.State == "ready" && r.Owner == "" && eligible(r, in.Actor) && workerAllows(in.workerProfile, r) && s.depsSatisfied(r) && !isTaskDeferred(r, ref) && (in.Idle || r.Priority != "P4") &&
			(in.Product == "" || strings.EqualFold(r.Product, in.Product)) && (in.State == "" || in.State == r.State) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})
	return out
}

func (s *Store) deferredQueue(in Input) []Record {
	ref := refTimeOrNow(in.Now)
	out := []Record{}
	for _, r := range s.Records {
		if r.State == "ready" && r.Owner == "" && eligible(r, in.Actor) && workerAllows(in.workerProfile, r) && s.depsSatisfied(r) && isTaskDeferred(r, ref) && (in.Idle || r.Priority != "P4") &&
			(in.Product == "" || strings.EqualFold(r.Product, in.Product)) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartAfter != out[j].StartAfter {
			return out[i].StartAfter < out[j].StartAfter
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}

func catalogStamp(dir string) string {
	st, err := os.Stat(filepath.Join(dir, "catalog.json"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func memoriesStamp(dir string) string {
	var parts []string
	for _, name := range []string{"links.yaml", "_inbox.md"} {
		st, err := os.Stat(filepath.Join(dir, "memories", name))
		if err != nil {
			parts = append(parts, name+":missing")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", name, st.ModTime().UnixNano(), st.Size()))
	}
	return strings.Join(parts, "|")
}

func isRecordAction(action string) bool {
	switch action {
	case "show",
		"todo.move", "todo.claim", "todo.release", "todo.append", "todo.update", "todo.set",
		"schedule.set", "schedule.pause", "schedule.resume", "schedule.archive", "schedule.update", "schedule.run",
		"notice.snooze", "notice.resolve", "notice.dismiss", "notice.promote",
		"inbox.todo", "inbox.adopt", "inbox.decline", "inbox.archive", "inbox.update", "inbox.append", "inbox.prompt", "inbox.preview", "inbox.apply",
		"comment",
		"update", "ready", "claim", "reclaim", "supersede", "cancel", "progress", "release", "block", "plan", "approve", "check", "report", "accept", "reopen", "delegate":
		return true
	}
	return false
}

func (s *Store) brief() map[string]any {
	records := s.list()
	counts := map[string]int{}
	for _, r := range records {
		counts[r.State]++
	}
	nowTime := time.Now()
	return map[string]any{
		"counts":        counts,
		"records":       records,
		"schedules_due": s.dueSchedules(nowTime),
		"open_notices":  s.openNotices(nowTime),
		"workspace":     s.Dir,
		"version":       strings.TrimSpace(workdeck.Version),
		"catalogStamp":  catalogStamp(s.Dir),
		"memoriesStamp": memoriesStamp(s.Dir),
	}
}
