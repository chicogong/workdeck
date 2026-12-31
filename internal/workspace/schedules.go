package workspace

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ScheduleDueSummary is surfaced in brief() so any AI or human sees overdue/due
// recurring schedules immediately upon inspecting the workspace.
type ScheduleDueSummary struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Mode             string `json:"schedule_mode"`
	Spec             string `json:"schedule_spec"`
	Target           string `json:"schedule_target"`
	Product          string `json:"product,omitempty"`
	Priority         string `json:"priority,omitempty"`
	HostTag          string `json:"host_tag,omitempty"`
	NextRunAt        string `json:"next_run_at,omitempty"`
	ActiveInstanceID string `json:"active_instance_id,omitempty"`
	Overdue          bool   `json:"overdue"`
}

// TickReport summarizes a schedule.tick execution.
type TickReport struct {
	HostSkipped []string             `json:"host_skipped,omitempty"`
	Now         string               `json:"now"`
	Host        string               `json:"host,omitempty"`
	DryRun      bool                 `json:"dry_run"`
	Checked     int                  `json:"checked"`
	Triggered   int                  `json:"triggered"`
	Skipped     int                  `json:"skipped"`
	Created     []Record             `json:"created"`
	Due         []ScheduleDueSummary `json:"due"`
	Sync        any                  `json:"sync,omitempty"`
	SyncError   string               `json:"sync_error,omitempty"`
}

var weekdayNames = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday, "0": time.Sunday, "7": time.Sunday,
	"mon": time.Monday, "monday": time.Monday, "1": time.Monday,
	"tue": time.Tuesday, "tuesday": time.Tuesday, "2": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday, "3": time.Wednesday,
	"thu": time.Thursday, "thursday": time.Thursday, "4": time.Thursday,
	"fri": time.Friday, "friday": time.Friday, "5": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday, "6": time.Saturday,
}

func cleanScheduleMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return "fixed", nil
	}
	if !slices.Contains([]string{"fixed", "after_completion", "flexible"}, m) {
		return "", errors.New("周期模式须为 fixed、after_completion 或 flexible")
	}
	return m, nil
}

func cleanMissPolicy(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return "catch_up_once", nil
	}
	if !slices.Contains([]string{"catch_up_once", "skip"}, p) {
		return "", errors.New("错过策略须为 catch_up_once 或 skip")
	}
	return p, nil
}

func cleanScheduleTarget(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return "todo", nil
	}
	if !slices.Contains([]string{"todo", "task"}, t) {
		return "", errors.New("周期派生目标须为 todo 或 task")
	}
	return t, nil
}

func cleanDispatchMode(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if d == "" {
		return "materialize_only", nil
	}
	if !slices.Contains([]string{"materialize_only", "auto_run"}, d) {
		return "", errors.New("调度执行方式须为 materialize_only 或 auto_run")
	}
	return d, nil
}

func cleanTimezone(raw string) (string, *time.Location, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" || strings.EqualFold(tz, "local") {
		return "Local", time.Local, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", nil, fmt.Errorf("无效时区 %q: %w", tz, err)
	}
	return tz, loc, nil
}

func parseHHMM(raw string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("时间格式须为 HH:MM：%q", raw)
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("时间超出范围：%q", raw)
	}
	return h, m, nil
}

// normalizeFixedToCron converts readable fixed shorthands into a standard 5-field cron expression.
func normalizeFixedToCron(spec string) (string, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return "", errors.New("fixed 模式必须提供周期表达式 --spec")
	}
	low := strings.ToLower(s)
	if low == "hourly" {
		return "0 * * * *", nil
	}
	if strings.HasPrefix(low, "daily@") {
		h, m, err := parseHHMM(strings.TrimPrefix(low, "daily@"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %d * * *", m, h), nil
	}
	if strings.HasPrefix(low, "weekdays@") {
		h, m, err := parseHHMM(strings.TrimPrefix(low, "weekdays@"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %d * * 1-5", m, h), nil
	}
	if strings.HasPrefix(low, "weekly@") {
		rest := strings.TrimSpace(strings.TrimPrefix(low, "weekly@"))
		fields := strings.Fields(rest)
		if len(fields) == 0 || len(fields) > 2 {
			return "", fmt.Errorf("weekly@ 格式应为 weekly@mon 09:00：%q", spec)
		}
		wd, ok := weekdayNames[fields[0]]
		if !ok {
			return "", fmt.Errorf("无效星期标识：%q", fields[0])
		}
		h, m := 9, 0
		if len(fields) == 2 {
			var err error
			h, m, err = parseHHMM(fields[1])
			if err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("%d %d * * %d", m, h, int(wd)), nil
	}
	if strings.HasPrefix(low, "monthly@") {
		rest := strings.TrimSpace(strings.TrimPrefix(low, "monthly@"))
		fields := strings.Fields(rest)
		if len(fields) == 0 || len(fields) > 2 {
			return "", fmt.Errorf("monthly@ 格式应为 monthly@1 09:00：%q", spec)
		}
		dom, err := strconv.Atoi(fields[0])
		if err != nil || dom < 1 || dom > 31 {
			return "", fmt.Errorf("每月日期须为 1–31：%q", fields[0])
		}
		h, m := 9, 0
		if len(fields) == 2 {
			h, m, err = parseHHMM(fields[1])
			if err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("%d %d %d * *", m, h, dom), nil
	}
	if len(strings.Fields(s)) != 5 {
		return "", fmt.Errorf("fixed 表达式须为 5 段 cron 或 daily@/weekdays@/weekly@/monthly@/hourly：%q", spec)
	}
	return s, nil
}

type cronSchedule struct {
	min   [60]bool
	hour  [24]bool
	dom   [32]bool
	month [13]bool
	dow   [7]bool
}

func parseCronField(field string, minVal, maxVal int, isDow bool) ([]int, error) {
	var out []int
	seen := map[int]bool{}
	add := func(v int) {
		if isDow && v == 7 {
			v = 0
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	parseVal := func(tok string) (int, error) {
		low := strings.ToLower(strings.TrimSpace(tok))
		if isDow {
			if wd, ok := weekdayNames[low]; ok {
				return int(wd), nil
			}
		}
		v, err := strconv.Atoi(low)
		if err != nil {
			return 0, fmt.Errorf("无效数值 %q", tok)
		}
		if v < minVal || v > maxVal {
			return 0, fmt.Errorf("数值 %d 超出 [%d,%d]", v, minVal, maxVal)
		}
		return v, nil
	}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("空 cron 片段 %q", field)
		}
		step := 1
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			var err error
			step, err = strconv.Atoi(stepStr)
			if err != nil || step < 1 {
				return nil, fmt.Errorf("无效步长 %q", part)
			}
			part = base
		}
		var start, end int
		if part == "*" {
			start, end = minVal, maxVal
			if isDow {
				end = 6
			}
		} else if a, b, isRange := strings.Cut(part, "-"); isRange {
			var err error
			start, err = parseVal(a)
			if err != nil {
				return nil, err
			}
			end, err = parseVal(b)
			if err != nil {
				return nil, err
			}
			if start > end {
				return nil, fmt.Errorf("范围起止倒置 %q", part)
			}
		} else {
			v, err := parseVal(part)
			if err != nil {
				return nil, err
			}
			if step == 1 {
				add(v)
				continue
			}
			start, end = v, maxVal
			if isDow {
				end = 6
			}
		}
		for v := start; v <= end; v += step {
			add(v)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("cron 字段无有效值 %q", field)
	}
	return out, nil
}

func parseCron(expr string) (cronSchedule, error) {
	var cs cronSchedule
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return cs, fmt.Errorf("cron 表达式须为 5 段：%q", expr)
	}
	mins, err := parseCronField(fields[0], 0, 59, false)
	if err != nil {
		return cs, err
	}
	hours, err := parseCronField(fields[1], 0, 23, false)
	if err != nil {
		return cs, err
	}
	doms, err := parseCronField(fields[2], 1, 31, false)
	if err != nil {
		return cs, err
	}
	months, err := parseCronField(fields[3], 1, 12, false)
	if err != nil {
		return cs, err
	}
	dows, err := parseCronField(fields[4], 0, 7, true)
	if err != nil {
		return cs, err
	}
	for _, v := range mins {
		cs.min[v] = true
	}
	for _, v := range hours {
		cs.hour[v] = true
	}
	for _, v := range doms {
		cs.dom[v] = true
	}
	for _, v := range months {
		cs.month[v] = true
	}
	for _, v := range dows {
		cs.dow[v] = true
	}
	return cs, nil
}

// nextAfter returns the first matching minute strictly after `after`.
func (cs cronSchedule) nextAfter(after time.Time) (time.Time, error) {
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for !t.After(limit) {
		if !cs.month[int(t.Month())] {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !cs.dom[t.Day()] || !cs.dow[int(t.Weekday())] {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !cs.hour[t.Hour()] {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if !cs.min[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, errors.New("5 年内未匹配到有效触发时间")
}

// parseAfterSpec parses intervals like 12h, 3d, 2w, 1m (months).
func parseAfterSpec(spec string) (hours, days, months int, err error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if len(s) < 2 {
		return 0, 0, 0, fmt.Errorf("after_completion 间隔格式应为 12h / 7d / 2w / 1m：%q", spec)
	}
	unit := s[len(s)-1]
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 1 {
		return 0, 0, 0, fmt.Errorf("间隔数值须为正整数：%q", spec)
	}
	switch unit {
	case 'h':
		return n, 0, 0, nil
	case 'd':
		return 0, n, 0, nil
	case 'w':
		return 0, n * 7, 0, nil
	case 'm':
		return 0, 0, n, nil
	default:
		return 0, 0, 0, fmt.Errorf("间隔单位须为 h/d/w/m：%q", spec)
	}
}

func addAfterSpec(base time.Time, spec string) (time.Time, error) {
	h, d, m, err := parseAfterSpec(spec)
	if err != nil {
		return time.Time{}, err
	}
	t := base.AddDate(0, m, d)
	if h > 0 {
		t = t.Add(time.Duration(h) * time.Hour)
	}
	return t, nil
}

func cleanFlexibleSpec(spec string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if !slices.Contains([]string{"daily", "weekly", "biweekly", "monthly", "quarterly"}, s) {
		return "", fmt.Errorf("flexible 周期桶须为 daily、weekly、biweekly、monthly 或 quarterly：%q", spec)
	}
	return s, nil
}

func flexiblePeriodKeyAndNext(t time.Time, spec string) (string, time.Time, error) {
	s, err := cleanFlexibleSpec(spec)
	if err != nil {
		return "", time.Time{}, err
	}
	loc := t.Location()
	switch s {
	case "daily":
		key := t.Format("2006-01-02")
		next := time.Date(t.Year(), t.Month(), t.Day()+1, 9, 0, 0, 0, loc)
		return key, next, nil
	case "weekly":
		yr, wk := t.ISOWeek()
		key := fmt.Sprintf("%04d-W%02d", yr, wk)
		daysUntilMon := (8 - int(t.Weekday())) % 7
		if daysUntilMon == 0 {
			daysUntilMon = 7
		}
		next := time.Date(t.Year(), t.Month(), t.Day()+daysUntilMon, 9, 0, 0, 0, loc)
		return key, next, nil
	case "biweekly":
		yr, wk := t.ISOWeek()
		bucket := (wk + 1) / 2
		key := fmt.Sprintf("%04d-BW%02d", yr, bucket)
		daysUntilMon := (8 - int(t.Weekday())) % 7
		if daysUntilMon == 0 {
			daysUntilMon = 7
		}
		if wk%2 == 1 {
			daysUntilMon += 7
		}
		next := time.Date(t.Year(), t.Month(), t.Day()+daysUntilMon, 9, 0, 0, 0, loc)
		return key, next, nil
	case "monthly":
		key := t.Format("2006-01")
		next := time.Date(t.Year(), t.Month()+1, 1, 9, 0, 0, 0, loc)
		return key, next, nil
	case "quarterly":
		q := (int(t.Month())-1)/3 + 1
		key := fmt.Sprintf("%04d-Q%d", t.Year(), q)
		nextMonth := time.Month(q*3 + 1)
		nextYear := t.Year()
		if nextMonth > 12 {
			nextMonth = 1
			nextYear++
		}
		next := time.Date(nextYear, nextMonth, 1, 9, 0, 0, 0, loc)
		return key, next, nil
	}
	return "", time.Time{}, errors.New("不支持的 flexible 周期桶")
}

func validateScheduleSpec(mode, spec, tz string) (string, *time.Location, error) {
	tzName, loc, err := cleanTimezone(tz)
	if err != nil {
		return "", nil, err
	}
	switch mode {
	case "fixed":
		cronExpr, err := normalizeFixedToCron(spec)
		if err != nil {
			return "", nil, err
		}
		if _, err := parseCron(cronExpr); err != nil {
			return "", nil, err
		}
		return tzName, loc, nil
	case "after_completion":
		if _, _, _, err := parseAfterSpec(spec); err != nil {
			return "", nil, err
		}
		return tzName, loc, nil
	case "flexible":
		if _, err := cleanFlexibleSpec(spec); err != nil {
			return "", nil, err
		}
		return tzName, loc, nil
	default:
		return "", nil, errors.New("不支持的周期模式")
	}
}

func computeInitialNextRun(mode, spec string, loc *time.Location, nowTime time.Time) (string, error) {
	ref := nowTime.In(loc)
	switch mode {
	case "fixed":
		cronExpr, err := normalizeFixedToCron(spec)
		if err != nil {
			return "", err
		}
		cs, err := parseCron(cronExpr)
		if err != nil {
			return "", err
		}
		next, err := cs.nextAfter(ref)
		if err != nil {
			return "", err
		}
		return next.Format(time.RFC3339), nil
	case "after_completion":
		// Ready to run immediately on first tick unless explicitly deferred.
		return ref.Format(time.RFC3339), nil
	case "flexible":
		return ref.Format(time.RFC3339), nil
	}
	return "", errors.New("不支持的周期模式")
}

func isInstanceClosed(r Record) bool {
	switch folder(r.ID) {
	case "todos":
		return r.State == "completed" || r.State == "canceled"
	case "tasks":
		return r.State == "done" || r.State == "canceled"
	default:
		return true
	}
}

// onInstanceClosed updates the parent schedule when a materialized TODO/TASK completes.
// Returns the updated schedule record and true if a parent schedule was modified.
func (s *Store) onInstanceClosed(inst Record, closedAt time.Time, actor string) (Record, bool) {
	if inst.ScheduleID == "" {
		return Record{}, false
	}
	sched, ok := s.Records[inst.ScheduleID]
	if !ok || folder(sched.ID) != "schedules" {
		return Record{}, false
	}
	changed := false
	if sched.ActiveInstanceID == inst.ID {
		sched.ActiveInstanceID = ""
		changed = true
	}
	if sched.ScheduleMode == "after_completion" && sched.State == "active" {
		_, loc, err := cleanTimezone(sched.Timezone)
		if err != nil {
			loc = time.Local
		}
		if next, err := addAfterSpec(closedAt.In(loc), sched.ScheduleSpec); err == nil {
			sched.NextRunAt = next.Format(time.RFC3339)
			changed = true
		}
	}
	if !changed {
		return Record{}, false
	}
	sched.log(who(actor), "schedule.complete", inst.ID)
	return sched, true
}

func (s *Store) dueSchedules(nowTime time.Time) []ScheduleDueSummary {
	out := []ScheduleDueSummary{}
	for _, r := range s.list() {
		if folder(r.ID) != "schedules" || r.State != "active" {
			continue
		}
		activeID := r.ActiveInstanceID
		if activeID != "" {
			if inst, ok := s.Records[activeID]; !ok || isInstanceClosed(inst) {
				activeID = ""
			}
		}
		overdue := false
		if r.NextRunAt != "" {
			if nextT, err := time.Parse(time.RFC3339, r.NextRunAt); err == nil && !nextT.After(nowTime) {
				if r.ScheduleMode == "fixed" || activeID == "" {
					overdue = true
				}
			}
		}
		if overdue {
			out = append(out, ScheduleDueSummary{
				ID:               r.ID,
				Title:            r.Title,
				Mode:             r.ScheduleMode,
				Spec:             r.ScheduleSpec,
				Target:           r.ScheduleTarget,
				Product:          r.Product,
				Priority:         r.Priority,
				HostTag:          r.HostTag,
				NextRunAt:        r.NextRunAt,
				ActiveInstanceID: activeID,
				Overdue:          true,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NextRunAt != out[j].NextRunAt {
			return out[i].NextRunAt < out[j].NextRunAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) scheduleAdd(in Input) (any, error) {
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return nil, errors.New("请填写周期任务说明 --body")
	}
	title := singleLine(in.Title)
	if title == "" {
		rs := []rune(singleLine(strings.Split(body, "\n")[0]))
		title = string(rs[:min(64, len(rs))])
	}
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return nil, errors.New("周期任务标题须为 1–200 个字符的单行文字")
	}
	mode, err := cleanScheduleMode(in.ScheduleMode)
	if err != nil {
		return nil, err
	}
	spec := strings.TrimSpace(in.ScheduleSpec)
	if spec == "" {
		return nil, errors.New("请提供周期表达式 --spec")
	}
	tzName, loc, err := validateScheduleSpec(mode, spec, in.Timezone)
	if err != nil {
		return nil, err
	}
	missPolicy, err := cleanMissPolicy(in.MissPolicy)
	if err != nil {
		return nil, err
	}
	target, err := cleanScheduleTarget(in.Target)
	if err != nil {
		return nil, err
	}
	dispatchMode, err := cleanDispatchMode(in.DispatchMode)
	if err != nil {
		return nil, err
	}
	priority := strings.ToUpper(strings.TrimSpace(in.Priority))
	if priority == "" {
		priority = "P2"
	}
	if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, priority) {
		return nil, errors.New("优先级须为 P0–P4")
	}
	kind, err := cleanKind(in.Kind)
	if err != nil {
		return nil, err
	}
	doc, err := cleanDocPath(in.Doc)
	if err != nil {
		return nil, err
	}
	hostTag := strings.TrimSpace(in.HostTag)
	if hostTag == "" {
		hostTag = "any"
	}
	sugHarness, err := cleanSuggestField(in.SuggestedHarness, 80, "建议工具")
	if err != nil {
		return nil, err
	}
	sugModel, err := cleanSuggestField(in.SuggestedModel, 80, "建议模型")
	if err != nil {
		return nil, err
	}
	sugBot, err := cleanSuggestField(in.SuggestedBot, 80, "建议执行人")
	if err != nil {
		return nil, err
	}
	sugReason, err := cleanSuggestField(in.SuggestReason, 240, "建议理由")
	if err != nil {
		return nil, err
	}
	nowTime := time.Now()
	if strings.TrimSpace(in.Now) != "" {
		parsed, perr := time.Parse(time.RFC3339, strings.TrimSpace(in.Now))
		if perr != nil {
			return nil, fmt.Errorf("无效 --now 时间格式（须为 RFC3339）: %w", perr)
		}
		nowTime = parsed
	}
	nextRunAt, err := computeInitialNextRun(mode, spec, loc, nowTime)
	if err != nil {
		return nil, err
	}
	var checks []Check
	for _, c := range in.Criteria {
		c = strings.TrimSpace(c)
		if c != "" {
			checks = append(checks, Check{Text: c})
		}
	}
	actor := who(in.Actor)
	r := Record{
		ID:               id("SCHED"),
		Title:            title,
		Body:             body,
		State:            "active",
		Product:          strings.TrimSpace(in.Product),
		Priority:         priority,
		Kind:             kind,
		Doc:              doc,
		Reporter:         actor,
		Assignee:         strings.TrimSpace(in.Assignee),
		SuggestedHarness: sugHarness,
		SuggestedModel:   sugModel,
		SuggestedBot:     sugBot,
		SuggestReason:    sugReason,
		NeedsPlan:        in.Review,
		NeedsVerify:      resolveNeedsVerify(in.Review, in.Verifier, in.Verify, in.VerifySet),
		Checks:           checks,
		ScheduleFields: ScheduleFields{
			ScheduleMode:   mode,
			ScheduleSpec:   spec,
			Timezone:       tzName,
			MissPolicy:     missPolicy,
			ScheduleTarget: target,
			DispatchMode:   dispatchMode,
			HostTag:        hostTag,
			AutoReady:      in.AutoReady,
			NextRunAt:      nextRunAt,
		},
	}
	r.log(actor, "schedule.add", mode+" · "+spec)
	return r, s.save(r)
}

func (s *Store) scheduleList(in Input) (any, error) {
	modeFilter := strings.ToLower(strings.TrimSpace(in.ScheduleMode))
	hostFilter := strings.TrimSpace(in.HostTag)
	nowTime := time.Now()
	if strings.TrimSpace(in.Now) != "" {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Now)); err == nil {
			nowTime = parsed
		}
	}
	out := []Record{}
	for _, r := range s.list() {
		if folder(r.ID) != "schedules" {
			continue
		}
		if in.State != "" && r.State != in.State {
			continue
		}
		if modeFilter != "" && !strings.EqualFold(r.ScheduleMode, modeFilter) {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
			continue
		}
		if in.Priority != "" && !strings.EqualFold(r.Priority, in.Priority) {
			continue
		}
		if hostFilter != "" && !strings.EqualFold(r.HostTag, hostFilter) {
			continue
		}
		if in.DueOnly {
			if r.State != "active" || r.NextRunAt == "" {
				continue
			}
			nextT, err := time.Parse(time.RFC3339, r.NextRunAt)
			if err != nil || nextT.After(nowTime) {
				continue
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) scheduleSet(in Input, r Record) (any, error) {
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("周期任务已修改，请刷新")
	}
	targetState := strings.ToLower(strings.TrimSpace(in.State))
	switch in.Action {
	case "schedule.pause":
		targetState = "paused"
	case "schedule.resume":
		targetState = "active"
	case "schedule.archive":
		targetState = "archived"
	}
	if !slices.Contains([]string{"active", "paused", "archived"}, targetState) {
		return nil, errors.New("周期状态须为 active、paused 或 archived")
	}
	if r.State == targetState && in.Note == "" {
		return r, nil
	}
	r.State = targetState
	if targetState == "active" && r.ScheduleMode == "fixed" {
		_, loc, err := cleanTimezone(r.Timezone)
		if err == nil {
			if next, err := computeInitialNextRun(r.ScheduleMode, r.ScheduleSpec, loc, time.Now()); err == nil {
				r.NextRunAt = next
			}
		}
	}
	note := targetState
	if in.Note != "" {
		note = targetState + " · " + in.Note
	}
	r.log(who(in.Actor), "schedule.set", note)
	return r, s.save(r)
}

func (s *Store) scheduleUpdate(in Input, r Record) (any, error) {
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("周期任务已修改，请刷新")
	}
	changed := false
	recomputeNext := false
	if in.Title != "" {
		title := singleLine(in.Title)
		if title == "" || utf8.RuneCountInString(title) > 200 {
			return nil, errors.New("周期任务标题须为 1–200 个字符的单行文字")
		}
		r.Title = title
		changed = true
	}
	if in.Body != "" {
		r.Body = strings.TrimSpace(in.Body)
		changed = true
	}
	if in.Priority != "" {
		p := strings.ToUpper(strings.TrimSpace(in.Priority))
		if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, p) {
			return nil, errors.New("优先级须为 P0–P4")
		}
		r.Priority = p
		changed = true
	}
	if in.Product != "" {
		r.Product = strings.TrimSpace(in.Product)
		changed = true
	}
	if in.ScheduleMode != "" {
		m, err := cleanScheduleMode(in.ScheduleMode)
		if err != nil {
			return nil, err
		}
		r.ScheduleMode = m
		changed = true
		recomputeNext = true
	}
	if in.ScheduleSpec != "" {
		r.ScheduleSpec = strings.TrimSpace(in.ScheduleSpec)
		changed = true
		recomputeNext = true
	}
	if in.Timezone != "" {
		r.Timezone = strings.TrimSpace(in.Timezone)
		changed = true
		recomputeNext = true
	}
	if in.MissPolicy != "" {
		mp, err := cleanMissPolicy(in.MissPolicy)
		if err != nil {
			return nil, err
		}
		r.MissPolicy = mp
		changed = true
	}
	if in.Target != "" {
		t, err := cleanScheduleTarget(in.Target)
		if err != nil {
			return nil, err
		}
		r.ScheduleTarget = t
		changed = true
	}
	if in.DispatchMode != "" {
		dm, err := cleanDispatchMode(in.DispatchMode)
		if err != nil {
			return nil, err
		}
		r.DispatchMode = dm
		changed = true
	}
	if in.HostTag != "" {
		r.HostTag = strings.TrimSpace(in.HostTag)
		changed = true
	}
	if in.AutoReadySet {
		r.AutoReady = in.AutoReady
		changed = true
	}
	if in.ReviewSet {
		r.NeedsPlan = in.Review
		changed = true
	}
	if in.VerifySet {
		r.NeedsVerify = in.Verify
		changed = true
	} else if in.ReviewSet && in.Review {
		r.NeedsVerify = true
		changed = true
	}
	if in.SuggestedBotSet || in.SuggestedBot != "" {
		v, err := cleanSuggestField(in.SuggestedBot, 80, "建议执行人")
		if err != nil {
			return nil, err
		}
		r.SuggestedBot = v
		changed = true
	}
	if len(in.Criteria) > 0 {
		var checks []Check
		for _, c := range in.Criteria {
			if c = strings.TrimSpace(c); c != "" {
				checks = append(checks, Check{Text: c})
			}
		}
		r.Checks = checks
		changed = true
	}
	if recomputeNext {
		tzName, loc, err := validateScheduleSpec(r.ScheduleMode, r.ScheduleSpec, r.Timezone)
		if err != nil {
			return nil, err
		}
		r.Timezone = tzName
		next, err := computeInitialNextRun(r.ScheduleMode, r.ScheduleSpec, loc, time.Now())
		if err != nil {
			return nil, err
		}
		r.NextRunAt = next
	}
	if !changed && in.Note == "" {
		return nil, errors.New("请至少提供一项要更新的内容")
	}
	r.log(who(in.Actor), "schedule.update", in.Note)
	return r, s.save(r)
}

func (s *Store) materializeInstance(sched Record, periodKey, actor string) Record {
	title := sched.Title
	if periodKey != "" {
		title = fmt.Sprintf("%s [%s]", sched.Title, periodKey)
	}
	if sched.ScheduleTarget == "task" {
		var criteria []string
		for _, c := range sched.Checks {
			criteria = append(criteria, c.Text)
		}
		if len(criteria) == 0 {
			criteria = []string{"完成本周期任务并记录验证结果"}
		}
		r := task(Proposal{
			Title:            title,
			Body:             sched.Body,
			Product:          sched.Product,
			Priority:         sched.Priority,
			Kind:             sched.Kind,
			Doc:              sched.Doc,
			Reporter:         actor,
			SourceChannel:    "schedule",
			Assignee:         sched.Assignee,
			SuggestedHarness: sched.SuggestedHarness,
			SuggestedModel:   sched.SuggestedModel,
			SuggestedBot:     sched.SuggestedBot,
			SuggestReason:    sched.SuggestReason,
			Review:           sched.NeedsPlan,
			Verify:           sched.NeedsVerify,
			Criteria:         criteria,
		}, actor)
		if sched.AutoReady {
			r.State = "ready"
		}
		r.ScheduleID = sched.ID
		r.PeriodKey = periodKey
		return r
	}
	r := Record{
		ID:               id("TODO"),
		Title:            title,
		Body:             sched.Body,
		State:            "todo",
		Product:          sched.Product,
		Priority:         sched.Priority,
		Kind:             sched.Kind,
		Doc:              sched.Doc,
		Reporter:         actor,
		SourceChannel:    "schedule",
		SuggestedHarness: sched.SuggestedHarness,
		SuggestedModel:   sched.SuggestedModel,
		SuggestedBot:     sched.SuggestedBot,
		SuggestReason:    sched.SuggestReason,
		ScheduleFields: ScheduleFields{
			ScheduleID: sched.ID,
			PeriodKey:  periodKey,
		},
	}
	r.log(actor, "capture", "schedule:"+sched.ID)
	return r
}

func explicitHost(host string) bool {
	return strings.TrimSpace(host) != "" && !strings.EqualFold(strings.TrimSpace(host), "any")
}

func (s *Store) matchesScheduleHost(in Input, r Record) bool {
	host := strings.TrimSpace(in.HostTag)
	if !explicitHost(r.HostTag) {
		return !in.shared
	}
	if !strings.EqualFold(host, r.HostTag) {
		return false
	}
	if !in.shared {
		return true
	}
	if in.schedulerHost != "" {
		return strings.EqualFold(in.schedulerHost, host)
	}
	// Without an explicit repository policy, exactly one active host tag is allowed.
	for _, other := range s.Records {
		if other.State == "active" && folder(other.ID) == "schedules" && explicitHost(other.HostTag) && !strings.EqualFold(other.HostTag, host) {
			return false
		}
	}
	return true
}

func (s *Store) periodExists(id, key string) bool {
	for _, inst := range s.Records {
		if inst.ScheduleID == id && inst.PeriodKey == key {
			return true
		}
	}
	return false
}

func (s *Store) scheduleTick(in Input) (any, error) {
	nowTime := time.Now()
	if strings.TrimSpace(in.Now) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Now))
		if err != nil {
			return nil, fmt.Errorf("无效 --now 时间格式（须为 RFC3339）: %w", err)
		}
		nowTime = parsed
	}
	hostFilter := strings.TrimSpace(in.HostTag)
	actor := who(in.Actor)
	if actor == "human" {
		actor = "scheduler"
	}

	report := TickReport{
		Now:     nowTime.Format(time.RFC3339),
		Host:    hostFilter,
		DryRun:  in.DryRun,
		Created: []Record{},
		Due:     []ScheduleDueSummary{},
	}
	var batch []Record

	for _, r := range s.list() {
		if folder(r.ID) != "schedules" || r.State != "active" {
			continue
		}
		report.Checked++
		if !s.matchesScheduleHost(in, r) {
			report.HostSkipped = append(report.HostSkipped, r.ID)
			report.Skipped++
			continue
		}
		_, loc, err := cleanTimezone(r.Timezone)
		if err != nil {
			loc = time.Local
		}
		localNow := nowTime.In(loc)

		// Reconcile active instance if it was already closed externally.
		schedChanged := false
		if r.ActiveInstanceID != "" {
			if inst, ok := s.Records[r.ActiveInstanceID]; !ok || isInstanceClosed(inst) {
				r.ActiveInstanceID = ""
				schedChanged = true
				if r.ScheduleMode == "after_completion" && ok {
					if closedT, perr := time.Parse(time.RFC3339Nano, inst.Updated); perr == nil {
						if next, nerr := addAfterSpec(closedT.In(loc), r.ScheduleSpec); nerr == nil {
							r.NextRunAt = next.Format(time.RFC3339)
						}
					}
				}
			}
		}

		shouldTrigger := false
		periodKey := ""
		nextRunAt := r.NextRunAt

		switch r.ScheduleMode {
		case "fixed":
			if r.NextRunAt == "" {
				if next, err := computeInitialNextRun("fixed", r.ScheduleSpec, loc, localNow); err == nil {
					r.NextRunAt = next
					schedChanged = true
				}
				report.Skipped++
				if schedChanged && !in.DryRun {
					r.log(actor, "schedule.reconcile", "")
					batch = append(batch, r)
				}
				continue
			}
			dueAt, err := time.Parse(time.RFC3339, r.NextRunAt)
			if err != nil || dueAt.After(nowTime) {
				report.Skipped++
				if schedChanged && !in.DryRun {
					r.log(actor, "schedule.reconcile", "")
					batch = append(batch, r)
				}
				continue
			}
			cronExpr, err := normalizeFixedToCron(r.ScheduleSpec)
			if err != nil {
				report.Skipped++
				continue
			}
			cs, err := parseCron(cronExpr)
			if err != nil {
				report.Skipped++
				continue
			}
			// Advance to the latest missed slot <= nowTime so catch_up_once never floods duplicates.
			latestSlot := dueAt.In(loc)
			for {
				candidate, err := cs.nextAfter(latestSlot)
				if err != nil || candidate.After(localNow) {
					break
				}
				latestSlot = candidate
			}
			futureNext, err := cs.nextAfter(latestSlot)
			if err != nil {
				report.Skipped++
				continue
			}
			nextRunAt = futureNext.Format(time.RFC3339)
			// If miss_policy == skip and even latestSlot is older than 15 minutes ago, skip without creating.
			if r.MissPolicy == "skip" && localNow.Sub(latestSlot) > 15*time.Minute {
				r.NextRunAt = nextRunAt
				r.log(actor, "schedule.skip", latestSlot.Format("2006-01-02T15:04"))
				if !in.DryRun {
					batch = append(batch, r)
				}
				report.Skipped++
				continue
			}
			periodKey = latestSlot.Format("2006-01-02T15:04")
			if periodKey == r.LastPeriodKey {
				report.Skipped++
				continue
			}
			shouldTrigger = true

		case "after_completion":
			if r.ActiveInstanceID != "" {
				report.Skipped++
				continue
			}
			var dueAt time.Time
			if r.NextRunAt != "" {
				parsedDue, err := time.Parse(time.RFC3339, r.NextRunAt)
				if err == nil {
					if parsedDue.After(nowTime) {
						report.Skipped++
						if schedChanged && !in.DryRun {
							r.log(actor, "schedule.reconcile", "")
							batch = append(batch, r)
						}
						continue
					}
					dueAt = parsedDue
				}
			}
			if !dueAt.IsZero() {
				periodKey = dueAt.In(loc).Format("2006-01-02T15:04:05")
			} else {
				periodKey = localNow.Format("2006-01-02T15:04:05")
			}
			nextRunAt = "" // Will be computed when this instance completes.
			shouldTrigger = true

		case "flexible":
			if r.ActiveInstanceID != "" {
				report.Skipped++
				continue
			}
			pKey, nextBucket, err := flexiblePeriodKeyAndNext(localNow, r.ScheduleSpec)
			if err != nil {
				report.Skipped++
				continue
			}
			if pKey == r.LastPeriodKey {
				report.Skipped++
				continue
			}
			periodKey = pKey
			nextRunAt = nextBucket.Format(time.RFC3339)
			shouldTrigger = true
		}

		if !shouldTrigger || (in.shared && (r.LastPeriodKey == periodKey || s.periodExists(r.ID, periodKey))) {
			report.Skipped++
			continue
		}

		report.Due = append(report.Due, ScheduleDueSummary{
			ID:        r.ID,
			Title:     r.Title,
			Mode:      r.ScheduleMode,
			Spec:      r.ScheduleSpec,
			Target:    r.ScheduleTarget,
			Product:   r.Product,
			Priority:  r.Priority,
			HostTag:   r.HostTag,
			NextRunAt: r.NextRunAt,
			Overdue:   true,
		})

		if in.DryRun {
			report.Triggered++
			continue
		}

		inst := s.materializeInstance(r, periodKey, actor)
		r.LastRunAt = nowTime.UTC().Format(time.RFC3339)
		r.LastPeriodKey = periodKey
		r.ActiveInstanceID = inst.ID
		r.NextRunAt = nextRunAt
		r.log(actor, "schedule.tick", inst.ID+" · "+periodKey)
		batch = append(batch, inst, r)
		report.Created = append(report.Created, inst)
		report.Triggered++
	}

	if !in.DryRun && len(batch) > 0 {
		if err := s.save(batch...); err != nil {
			return nil, err
		}
	}
	if !in.DryRun && !in.shared {
		s.reconcileStaleCheckedTasks(nowTime, actor)
	}
	return report, nil
}

// scheduleRun immediately materializes a single schedule on demand when no open instance is active.
func (s *Store) scheduleRun(in Input, r Record) (any, error) {
	if !s.matchesScheduleHost(in, r) {
		return nil, errors.New("请先绑定唯一调度主机并传入匹配的 --host TAG")
	}
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("周期任务已修改，请刷新")
	}
	if r.State == "archived" {
		return nil, errors.New("已归档的周期任务不能直接运行，请先恢复启用")
	}
	nowTime := time.Now()
	if strings.TrimSpace(in.Now) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Now))
		if err != nil {
			return nil, fmt.Errorf("无效 --now 时间格式（须为 RFC3339）: %w", err)
		}
		nowTime = parsed
	}
	_, loc, err := cleanTimezone(r.Timezone)
	if err != nil {
		loc = time.Local
	}
	localNow := nowTime.In(loc)

	if r.ActiveInstanceID != "" {
		if inst, ok := s.Records[r.ActiveInstanceID]; ok && !isInstanceClosed(inst) {
			return nil, fmt.Errorf("该周期任务当前已有活跃实例正在进行中（%s），请先完成或查看现有实例", inst.ID)
		}
		r.ActiveInstanceID = ""
	}

	var periodKey string
	switch r.ScheduleMode {
	case "fixed":
		periodKey = localNow.Format("2006-01-02T15:04")
		if r.NextRunAt == "" {
			if next, err := computeInitialNextRun("fixed", r.ScheduleSpec, loc, localNow); err == nil {
				r.NextRunAt = next
			}
		} else if dueAt, err := time.Parse(time.RFC3339, r.NextRunAt); err == nil && !dueAt.After(nowTime) {
			if next, err := computeInitialNextRun("fixed", r.ScheduleSpec, loc, localNow); err == nil {
				r.NextRunAt = next
			}
		}
	case "after_completion":
		periodKey = localNow.Format("2006-01-02T15:04:05")
		r.NextRunAt = ""
	case "flexible":
		pKey, nextBucket, err := flexiblePeriodKeyAndNext(localNow, r.ScheduleSpec)
		if err != nil {
			return nil, err
		}
		periodKey = pKey
		r.NextRunAt = nextBucket.Format(time.RFC3339)
	default:
		periodKey = localNow.Format("2006-01-02")
	}

	if in.shared && (r.LastPeriodKey == periodKey || s.periodExists(r.ID, periodKey)) {
		return nil, errors.New("本周期已有实例")
	}
	actor := who(in.Actor)
	inst := s.materializeInstance(r, periodKey, actor)
	r.LastRunAt = nowTime.UTC().Format(time.RFC3339)
	r.LastPeriodKey = periodKey
	r.ActiveInstanceID = inst.ID
	r.log(actor, "schedule.run", inst.ID+" · "+periodKey)
	if err := s.save(inst, r); err != nil {
		return nil, err
	}
	return inst, nil
}
