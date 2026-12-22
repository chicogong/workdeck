package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ProbeState tracks local heartbeat & consecutive-failure counts under
// <workspace>/.runtime/probes.json (gitignored, zero Git noise on healthy ticks).
type ProbeState struct {
	Key                 string `json:"key"`
	LastStatus          string `json:"last_status"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LastOKAt            string `json:"last_ok_at,omitempty"`
	LastFailAt          string `json:"last_fail_at,omitempty"`
	LastMessage         string `json:"last_message,omitempty"`
	UpdatedAt           string `json:"updated_at"`
}

type probeCacheFile struct {
	Probes map[string]ProbeState `json:"probes"`
}

func loadProbeCache(dir string) probeCacheFile {
	p := filepath.Join(dir, ".runtime", "probes.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return probeCacheFile{Probes: map[string]ProbeState{}}
	}
	var cache probeCacheFile
	if err := json.Unmarshal(b, &cache); err != nil || cache.Probes == nil {
		return probeCacheFile{Probes: map[string]ProbeState{}}
	}
	return cache
}

func saveProbeCache(dir string, cache probeCacheFile) error {
	ensureRuntimeGitExclude(dir)
	rtDir := filepath.Join(dir, ".runtime")
	if err := os.MkdirAll(rtDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(rtDir, "probes.json", append(b, '\n'))
}

func cleanNoticeKey(raw string) (string, error) {
	k := strings.TrimSpace(raw)
	if k == "" || strings.ContainsAny(k, "\r\n") || utf8.RuneCountInString(k) > 120 {
		return "", errors.New("信号标识 --key 须为 1–120 个字符的单行文字")
	}
	return k, nil
}

func cleanNoticeSourceKind(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "probe"
	}
	if utf8.RuneCountInString(v) > 40 {
		rs := []rune(v)
		return string(rs[:40])
	}
	return v
}

func parseNoticeDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || n < 1 {
			return 0, fmt.Errorf("无效的暂缓时长 %q（示例：2h、24h、7d）", raw)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("无效的暂缓时长 %q（示例：30m、2h、24h、7d）", raw)
	}
	return d, nil
}

func parseNoticeNow(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Now().UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("无效的时间戳 %q，须为 RFC3339 格式", raw)
	}
	return t.UTC(), nil
}

func (s *Store) findActiveNoticeByKey(noticeKey string) (Record, bool) {
	var best Record
	found := false
	for _, r := range s.Records {
		if folder(r.ID) != "notices" {
			continue
		}
		if r.NoticeKey != noticeKey {
			continue
		}
		if r.State != "open" && r.State != "snoozed" {
			continue
		}
		if !found || r.Updated > best.Updated {
			best = r
			found = true
		}
	}
	return best, found
}

func isSnoozeExpired(r Record, ref time.Time) bool {
	if r.State != "snoozed" || r.SnoozedUntil == "" {
		return false
	}
	until, err := time.Parse(time.RFC3339, r.SnoozedUntil)
	if err != nil {
		return true
	}
	return !ref.Before(until)
}

func (s *Store) openNotices(ref time.Time) []Record {
	out := []Record{}
	for _, r := range s.Records {
		if folder(r.ID) != "notices" {
			continue
		}
		if r.State == "open" || isSnoozeExpired(r, ref) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri > rj
		}
		if out[i].Updated != out[j].Updated {
			return out[i].Updated > out[j].Updated
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) noticeList(in Input) ([]Record, error) {
	if in.State != "" && !slices.Contains([]string{"open", "snoozed", "resolved", "promoted"}, in.State) {
		return nil, fmt.Errorf("信号状态 %q 无效，可选值：open / snoozed / resolved / promoted", in.State)
	}
	sevFilter := ""
	if in.Severity != "" {
		var err error
		sevFilter, err = normalizeSeverity(in.Severity)
		if err != nil {
			return nil, err
		}
	}
	out := []Record{}
	for _, r := range s.list() {
		if folder(r.ID) != "notices" {
			continue
		}
		if in.State != "" && r.State != in.State {
			continue
		}
		if sevFilter != "" && !strings.EqualFold(r.Severity, sevFilter) {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
			continue
		}
		if in.NoticeKey != "" && !strings.EqualFold(r.NoticeKey, in.NoticeKey) {
			continue
		}
		if in.SourceKind != "" && !strings.EqualFold(r.SourceKind, in.SourceKind) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		// Open notices first, then by severity, then recency.
		oi := 1
		if out[i].State == "open" {
			oi = 0
		}
		oj := 1
		if out[j].State == "open" {
			oj = 0
		}
		if oi != oj {
			return oi < oj
		}
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri > rj
		}
		return out[i].Updated > out[j].Updated
	})
	return out, nil
}

func (s *Store) noticeReport(in Input) (any, error) {
	noticeKey, err := cleanNoticeKey(in.NoticeKey)
	if err != nil {
		return nil, err
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "fail"
	}
	if status != "ok" && status != "fail" {
		return nil, errors.New("上报状态 --status 须为 ok 或 fail")
	}
	ref, err := parseNoticeNow(in.Now)
	if err != nil {
		return nil, err
	}
	ts := ref.Format(time.RFC3339)
	actor := who(in.Actor)

	cache := loadProbeCache(s.Dir)
	ps := cache.Probes[noticeKey]
	ps.Key = noticeKey
	ps.UpdatedAt = ts

	if status == "ok" {
		ps.LastStatus = "ok"
		ps.ConsecutiveFailures = 0
		ps.LastOKAt = ts
		if strings.TrimSpace(in.Note) != "" {
			ps.LastMessage = singleLine(in.Note)
		}
		cache.Probes[noticeKey] = ps
		if err := saveProbeCache(s.Dir, cache); err != nil {
			return nil, err
		}
		existing, ok := s.findActiveNoticeByKey(noticeKey)
		if !ok {
			return map[string]any{
				"action":  "heartbeat_ok",
				"key":     noticeKey,
				"changed": false,
			}, nil
		}
		existing.State = "resolved"
		existing.ResolvedAt = ts
		existing.SnoozedUntil = ""
		note := "auto-resolved by ok"
		if in.Note != "" {
			note = in.Note
		}
		existing.log(actor, "notice.resolve", note)
		if err := s.save(existing); err != nil {
			return nil, err
		}
		deliveries := dispatchNotifiers(NotifyEvent{
			Transition: "recovered",
			NoticeID:   existing.ID,
			Key:        existing.NoticeKey,
			Title:      existing.Title,
			Body:       existing.Body,
			Severity:   existing.Severity,
			SourceKind: existing.SourceKind,
			Product:    existing.Product,
			URL:        existing.URL,
			At:         ts,
		}, ref, "")
		return map[string]any{
			"action":        "resolved",
			"key":           noticeKey,
			"changed":       true,
			"notice":        existing,
			"notifications": deliveries,
		}, nil
	}

	// status == "fail"
	sev, err := normalizeSeverity(in.Severity)
	if err != nil {
		return nil, err
	}
	threshold := in.FailureThreshold
	if threshold < 1 {
		threshold = 1
	}
	sourceURL, err := cleanOptionalURL(in.SourceURL)
	if err != nil {
		return nil, err
	}
	ps.LastStatus = "fail"
	ps.ConsecutiveFailures++
	ps.LastFailAt = ts
	if msg := singleLine(in.Title); msg != "" {
		ps.LastMessage = msg
	} else if msg := singleLine(in.Body); msg != "" {
		ps.LastMessage = msg
	}
	cache.Probes[noticeKey] = ps
	if err := saveProbeCache(s.Dir, cache); err != nil {
		return nil, err
	}

	existing, hasActive := s.findActiveNoticeByKey(noticeKey)
	if !hasActive && ps.ConsecutiveFailures < threshold {
		return map[string]any{
			"action":               "debounced",
			"key":                  noticeKey,
			"changed":              false,
			"consecutive_failures": ps.ConsecutiveFailures,
			"threshold":            threshold,
		}, nil
	}

	title := singleLine(in.Title)
	body := strings.TrimSpace(in.Body)
	if title == "" {
		if body != "" {
			rs := []rune(singleLine(strings.Split(body, "\n")[0]))
			title = string(rs[:min(64, len(rs))])
		} else {
			title = noticeKey + " 异常"
		}
	}
	if body == "" {
		body = title
	}
	sourceKind := cleanNoticeSourceKind(in.SourceKind)

	if hasActive {
		transition := ""
		if isSnoozeExpired(existing, ref) {
			existing.State = "open"
			existing.SnoozedUntil = ""
			transition = "opened"
		}
		if severityRank(sev) > severityRank(existing.Severity) {
			existing.Severity = sev
			if existing.State == "open" && transition == "" {
				transition = "escalated"
			}
		}
		existing.Occurrences++
		existing.LastSeenAt = ts
		if in.Title != "" {
			existing.Title = title
		}
		if in.Body != "" {
			existing.Body = body
		}
		if in.Product != "" {
			existing.Product = strings.TrimSpace(in.Product)
		}
		if sourceURL != "" {
			existing.URL = sourceURL
		}
		existing.log(actor, "notice.seen", fmt.Sprintf("occurrence=%d severity=%s", existing.Occurrences, existing.Severity))
		var deliveries []NotifyDelivery
		if transition != "" {
			deliveries = dispatchNotifiers(NotifyEvent{
				Transition: transition,
				NoticeID:   existing.ID,
				Key:        existing.NoticeKey,
				Title:      existing.Title,
				Body:       existing.Body,
				Severity:   existing.Severity,
				SourceKind: existing.SourceKind,
				Product:    existing.Product,
				URL:        existing.URL,
				At:         ts,
			}, ref, "")
			for _, d := range deliveries {
				if d.Status == "sent" {
					existing.NotifiedAt = ts
					break
				}
			}
		}
		if err := s.save(existing); err != nil {
			return nil, err
		}
		act := "updated"
		if transition != "" {
			act = transition
		}
		return map[string]any{
			"action":        act,
			"key":           noticeKey,
			"changed":       true,
			"notice":        existing,
			"notifications": deliveries,
		}, nil
	}

	// Open a brand-new notice.
	r := Record{
		ID:               id("NOTICE"),
		Title:            title,
		Body:             body,
		State:            "open",
		Product:          strings.TrimSpace(in.Product),
		URL:              sourceURL,
		Reporter:         actor,
		NoticeKey:        noticeKey,
		Severity:         sev,
		SourceKind:       sourceKind,
		Occurrences:      ps.ConsecutiveFailures,
		FailureThreshold: threshold,
		FirstSeenAt:      ts,
		LastSeenAt:       ts,
	}
	r.log(actor, "notice.open", fmt.Sprintf("key=%s severity=%s", noticeKey, sev))
	deliveries := dispatchNotifiers(NotifyEvent{
		Transition: "opened",
		NoticeID:   r.ID,
		Key:        r.NoticeKey,
		Title:      r.Title,
		Body:       r.Body,
		Severity:   r.Severity,
		SourceKind: r.SourceKind,
		Product:    r.Product,
		URL:        r.URL,
		At:         ts,
	}, ref, "")
	for _, d := range deliveries {
		if d.Status == "sent" {
			r.NotifiedAt = ts
			break
		}
	}
	if err := s.save(r); err != nil {
		return nil, err
	}
	return map[string]any{
		"action":        "opened",
		"key":           noticeKey,
		"changed":       true,
		"notice":        r,
		"notifications": deliveries,
	}, nil
}

func (s *Store) noticeSnooze(in Input, r Record) (any, error) {
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("信号已修改，请刷新")
	}
	if r.State == "resolved" || r.State == "promoted" {
		return nil, fmt.Errorf("当前状态 %s 无法暂缓", r.State)
	}
	dur, err := parseNoticeDuration(in.SnoozeFor)
	if err != nil {
		return nil, err
	}
	ref, err := parseNoticeNow(in.Now)
	if err != nil {
		return nil, err
	}
	until := ref.Add(dur).Format(time.RFC3339)
	r.State = "snoozed"
	r.SnoozedUntil = until
	note := "until " + until
	if in.Note != "" {
		note += " · " + in.Note
	}
	r.log(who(in.Actor), "notice.snooze", note)
	return r, s.save(r)
}

func (s *Store) noticeResolve(in Input, r Record) (any, error) {
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("信号已修改，请刷新")
	}
	ref, err := parseNoticeNow(in.Now)
	if err != nil {
		return nil, err
	}
	r.State = "resolved"
	r.ResolvedAt = ref.Format(time.RFC3339)
	r.SnoozedUntil = ""
	actionName := "notice.resolve"
	if in.Action == "notice.dismiss" {
		actionName = "notice.dismiss"
	}
	r.log(who(in.Actor), actionName, in.Note)
	return r, s.save(r)
}

func (s *Store) noticePromote(in Input, r Record) (any, error) {
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("信号已修改，请刷新")
	}
	target := strings.ToLower(strings.TrimSpace(in.Target))
	if target == "" {
		target = "todo"
	}
	if target != "todo" && target != "task" {
		return nil, errors.New("升级目标 --target 须为 todo 或 task")
	}
	actor := who(in.Actor)
	priority := strings.ToUpper(strings.TrimSpace(in.Priority))
	if priority == "" {
		switch r.Severity {
		case "critical":
			priority = "P1"
		case "warn":
			priority = "P2"
		default:
			priority = "P3"
		}
	}
	if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, priority) {
		return nil, errors.New("优先级须为 P0–P4")
	}
	product := strings.TrimSpace(in.Product)
	if product == "" {
		product = r.Product
	}
	body := r.Body
	if in.Note != "" {
		body = strings.TrimRight(body, "\n") + "\n\n备注：" + in.Note
	}
	var created Record
	if target == "todo" {
		created = Record{
			ID:       id("TODO"),
			Title:    r.Title,
			Body:     body,
			State:    "todo",
			Product:  product,
			Priority: priority,
			URL:      r.URL,
			Reporter: actor,
			Source:   []string{r.ID},
		}
		created.log(actor, "capture", "promoted from "+r.ID)
	} else {
		criteria := in.Criteria
		if len(criteria) == 0 {
			criteria = []string{"定位并修复告警根因，确认信号恢复正常"}
		}
		p, err := normalize(Proposal{
			Title:    r.Title,
			Body:     body,
			Product:  product,
			Priority: priority,
			Kind:     "bug",
			Reporter: actor,
			Reviewer: in.Reviewer,
			Verifier: in.Verifier,
			Criteria: criteria,
			Review:   in.Review,
			Assignee: in.Assignee,
		})
		if err != nil {
			return nil, err
		}
		p.Verify = resolveNeedsVerify(p.Review, p.Verifier, in.Verify, in.VerifySet)
		created = task(p, actor)
		created.Source = []string{r.ID}
		if in.AutoReady {
			created.State = "ready"
			created.log(actor, "ready", in.Note)
		}
	}
	r.State = "promoted"
	r.SnoozedUntil = ""
	if !slices.Contains(r.ConvertedTo, created.ID) {
		r.ConvertedTo = append(r.ConvertedTo, created.ID)
	}
	note := created.ID
	if in.Note != "" {
		note += " · " + in.Note
	}
	r.log(actor, "notice.promote", note)
	return created, s.save(r, created)
}

// emitTaskHookNotice dispatches a lightweight edge notification when a task enters
// verify or blocked, without mutating unrelated records unless internal notices are enabled.
func emitTaskHookNotification(r Record, action string) {
	if strings.TrimSpace(os.Getenv("WORKDECK_DISABLE_INTERNAL_NOTICES")) == "1" {
		return
	}
	ref := time.Now().UTC()
	switch action {
	case "report":
		dispatchNotifiers(NotifyEvent{
			Transition: "opened",
			Key:        "task:" + r.ID + ":verify",
			Title:      "待验收：" + r.Title,
			Body:       r.Report,
			Severity:   "info",
			SourceKind: "task",
			Product:    r.Product,
			At:         ref.Format(time.RFC3339),
		}, ref, "")
	case "block":
		sev := "warn"
		title := "任务受阻：" + r.Title
		if r.NeedDecision {
			sev = "critical"
			title = "急需拍板：" + r.Title
		}
		body := r.Issues
		if body == "" && len(r.History) > 0 {
			body = r.History[len(r.History)-1].Note
		}
		if body == "" {
			body = r.Body
		}
		dispatchNotifiers(NotifyEvent{
			Transition: "opened",
			Key:        "task:" + r.ID + ":blocked",
			Title:      title,
			Body:       body,
			Severity:   sev,
			SourceKind: "task",
			Product:    r.Product,
			At:         ref.Format(time.RFC3339),
		}, ref, "")
	}
}
