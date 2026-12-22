package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"workdeck.local/workdeck/internal/workspace"
)

type outputFormat string

const (
	formatAuto  outputFormat = "auto"
	formatTable outputFormat = "table"
	formatMD    outputFormat = "md"
	formatJSON  outputFormat = "json"
)

type formatOptions struct {
	Format   outputFormat
	Compact  bool
	Limit    int // -1 = default, 0 = unlimited, >0 = explicit cap
	UseColor bool
	Action   string
}

func isStdoutTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func colorEnabled(isTTY bool) bool {
	if !isTTY {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return true
}

func parseOutputFormat(raw string) (outputFormat, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return formatAuto, nil
	case "table", "text", "human":
		return formatTable, nil
	case "md", "markdown":
		return formatMD, nil
	case "json":
		return formatJSON, nil
	default:
		return "", fmt.Errorf("无效的输出格式 %q，可选值：auto / table / md / json", raw)
	}
}

func resolveOutputFormat(flagVal string, explicitJSON bool, isTTY bool) (outputFormat, error) {
	parsed, err := parseOutputFormat(flagVal)
	if err != nil {
		return "", err
	}
	if explicitJSON {
		if flagVal != "" && parsed != formatJSON && parsed != formatAuto {
			return "", errors.New("--json 与 --format 不能同时指定不同格式")
		}
		return formatJSON, nil
	}
	if flagVal == "" {
		if env := strings.TrimSpace(os.Getenv("WORKDECK_FORMAT")); env != "" {
			parsed, err = parseOutputFormat(env)
			if err != nil {
				return "", err
			}
		}
	}
	if parsed == formatAuto {
		if isTTY {
			return formatTable, nil
		}
		return formatJSON, nil
	}
	return parsed, nil
}

func renderOutput(w io.Writer, out any, opts formatOptions) error {
	if opts.Format == formatJSON {
		payload := out
		if opts.Limit > 0 {
			switch recs := payload.(type) {
			case []workspace.Record:
				if len(recs) > opts.Limit {
					payload = recs[:opts.Limit]
				}
			case []workspace.CompactRecord:
				if len(recs) > opts.Limit {
					payload = recs[:opts.Limit]
				}
			}
		}
		if opts.Compact {
			payload = compactPayload(payload, opts.Limit)
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}

	switch v := out.(type) {
	case workspace.Record:
		if opts.Action == "show" {
			if opts.Format == formatMD {
				return renderRecordDetailMD(w, v)
			}
			return renderRecordDetailTable(w, v, opts.UseColor)
		}
		if opts.Format == formatMD {
			return renderRecordMutationMD(w, opts.Action, v)
		}
		return renderRecordMutationTable(w, opts.Action, v, opts.UseColor)
	case *workspace.Record:
		if v == nil {
			_, err := fmt.Fprintln(w, "无记录。")
			return err
		}
		return renderOutput(w, *v, opts)
	case []workspace.Record:
		if opts.Format == formatMD {
			return renderRecordListMD(w, v, opts)
		}
		return renderRecordListTable(w, v, opts)
	case []workspace.CompactRecord:
		recs := compactToRecords(v)
		if opts.Format == formatMD {
			return renderRecordListMD(w, recs, opts)
		}
		return renderRecordListTable(w, recs, opts)
	case workspace.WorkspaceStatus:
		if opts.Format == formatMD {
			return renderStatusMD(w, v)
		}
		return renderStatusTable(w, v, opts.UseColor)
	case workspace.MemoryListResult:
		if opts.Format == formatMD {
			return renderMemoryListMD(w, v)
		}
		return renderMemoryListTable(w, v, opts.UseColor)
	case workspace.RosterListResult:
		if opts.Format == formatMD {
			return renderRosterListMD(w, v)
		}
		return renderRosterListTable(w, v, opts.UseColor)
	case workspace.RosterPlanResult:
		if opts.Format == formatMD {
			return renderRosterPlanMD(w, v)
		}
		return renderRosterPlanTable(w, v, opts.UseColor)
	case workspace.WorkerStatusResult:
		if opts.Format == formatMD {
			return renderWorkerStatusMD(w, v)
		}
		return renderWorkerStatusTable(w, v, opts.UseColor)
	case workspace.WorkerRunResult:
		if opts.Format == formatMD {
			return renderWorkerRunMD(w, v)
		}
		return renderWorkerRunTable(w, v, opts.UseColor)
	case workspace.WorkerSweepResult:
		if opts.Format == formatMD {
			return renderWorkerSweepMD(w, v)
		}
		return renderWorkerSweepTable(w, v, opts.UseColor)
	case workspace.DoctorReport:
		if opts.Format == formatMD {
			return renderDoctorMD(w, v)
		}
		return renderDoctorTable(w, v, opts.UseColor)
	case workspace.SetupReport:
		if opts.Format == formatMD {
			return renderSetupMD(w, v)
		}
		return renderSetupTable(w, v, opts.UseColor)
	case workspace.Catalog:
		if opts.Format == formatMD {
			return renderCatalogMD(w, v)
		}
		return renderCatalogTable(w, v, opts.UseColor)
	case []workspace.SkillState:
		if opts.Format == formatMD {
			return renderSkillsMD(w, v)
		}
		return renderSkillsTable(w, v, opts.UseColor)
	case map[string]any:
		if opts.Action == "brief" {
			if opts.Format == formatMD {
				return renderBriefMD(w, v, opts)
			}
			return renderBriefTable(w, v, opts)
		}
		if opts.Action == "sync" {
			if opts.Format == formatMD {
				return renderSyncMD(w, v)
			}
			return renderSyncTable(w, v, opts.UseColor)
		}
		if opts.Action == "notice.report" {
			if opts.Format == formatMD {
				return renderNoticeReportMD(w, v)
			}
			return renderNoticeReportTable(w, v, opts.UseColor)
		}
	}

	if opts.Action == "poll" {
		if rendered, err := renderPoll(w, out, opts); rendered {
			return err
		}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// --- Compact JSON projection ---

type compactRecord struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	State           string   `json:"state"`
	Priority        string   `json:"priority,omitempty"`
	Product         string   `json:"product,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	SuggestionState string   `json:"suggestion_state,omitempty"`
	Owner           string   `json:"owner,omitempty"`
	Assignee        string   `json:"assignee,omitempty"`
	Reporter        string   `json:"reporter,omitempty"`
	NeedDecision    bool     `json:"need_decision,omitempty"`
	DependsOn       []string `json:"depends_on,omitempty"`
	ChecksDone      int      `json:"checks_done,omitempty"`
	ChecksTotal     int      `json:"checks_total,omitempty"`
	Updated         string   `json:"updated"`
	Revision        int      `json:"revision"`
	Severity        string   `json:"severity,omitempty"`
	NoticeKey       string   `json:"notice_key,omitempty"`
	ScheduleMode    string   `json:"schedule_mode,omitempty"`
	ScheduleSpec    string   `json:"schedule_spec,omitempty"`
	NextRunAt       string   `json:"next_run_at,omitempty"`
}

func toCompactRecord(r workspace.Record) compactRecord {
	done := 0
	for _, c := range r.Checks {
		if c.Done {
			done++
		}
	}
	return compactRecord{
		ID:              r.ID,
		Title:           r.Title,
		State:           r.State,
		Priority:        r.Priority,
		Product:         r.Product,
		Kind:            r.Kind,
		SuggestionState: r.SuggestionState,
		Owner:           r.Owner,
		Assignee:        r.Assignee,
		Reporter:        r.Reporter,
		NeedDecision:    r.NeedDecision,
		DependsOn:       r.DependsOn,
		ChecksDone:      done,
		ChecksTotal:     len(r.Checks),
		Updated:         r.Updated,
		Revision:        r.Revision,
		Severity:        r.Severity,
		NoticeKey:       r.NoticeKey,
		ScheduleMode:    r.ScheduleMode,
		ScheduleSpec:    r.ScheduleSpec,
		NextRunAt:       r.NextRunAt,
	}
}

func compactPayload(out any, limit int) any {
	switch v := out.(type) {
	case workspace.Record:
		return toCompactRecord(v)
	case *workspace.Record:
		if v == nil {
			return nil
		}
		return toCompactRecord(*v)
	case []workspace.Record:
		n := len(v)
		if limit > 0 && n > limit {
			n = limit
		}
		res := make([]compactRecord, 0, n)
		for i := 0; i < n; i++ {
			res = append(res, toCompactRecord(v[i]))
		}
		return res
	case map[string]any:
		cp := make(map[string]any, len(v))
		for k, val := range v {
			if k == "records" {
				if recs, ok := val.([]workspace.Record); ok {
					cp[k] = compactPayload(recs, limit)
					continue
				}
			}
			cp[k] = val
		}
		return cp
	default:
		return out
	}
}

// --- ANSI & Display Width Helpers ---

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiBlue   = "\x1b[34m"
	ansiCyan   = "\x1b[36m"
	ansiGray   = "\x1b[90m"
)

func paint(s, code string, useColor bool) string {
	if !useColor || code == "" || s == "" {
		return s
	}
	return code + s + ansiReset
}

func stateColor(state string) string {
	switch state {
	case "doing", "active":
		return ansiCyan
	case "ready", "todo":
		return ansiGreen
	case "blocked", "critical", "open":
		return ansiRed
	case "verify", "review", "warn", "snoozed", "inbox":
		return ansiYellow
	case "done", "completed", "canceled", "archived", "resolved", "organized", "paused":
		return ansiGray
	default:
		return ""
	}
}

func priorityColor(prio string) string {
	switch prio {
	case "P0":
		return ansiBold + ansiRed
	case "P1":
		return ansiYellow
	case "P2":
		return ansiCyan
	case "P3", "P4":
		return ansiGray
	default:
		return ""
	}
}

func stripANSI(s string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !((s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= 'a' && s[j] <= 'z')) {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func runeDisplayWidth(r rune) int {
	if r < 0x20 || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0xA4CF && r != 0x303F) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1FAFF) ||
		(r >= 0x20000 && r <= 0x2FFFD) ||
		(r >= 0x30000 && r <= 0x3FFFD) {
		return 2
	}
	return 1
}

func displayWidth(s string) int {
	clean := stripANSI(s)
	w := 0
	for _, r := range clean {
		w += runeDisplayWidth(r)
	}
	return w
}

func padRight(s string, width int) string {
	w := displayWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func truncateDisplay(s string, maxWidth int) string {
	s = oneLine(s)
	if maxWidth <= 0 || displayWidth(s) <= maxWidth {
		return s
	}
	if maxWidth <= 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if w+rw > maxWidth-1 {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

func shortTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	if len(raw) >= 16 {
		return raw[5:16]
	}
	return raw
}

func shortDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Local().Format("2006-01-02")
	}
	if len(raw) >= 10 {
		return raw[:10]
	}
	return raw
}

func checksBadge(r workspace.Record) string {
	if len(r.Checks) == 0 {
		return "-"
	}
	done := 0
	for _, c := range r.Checks {
		if c.Done {
			done++
		}
	}
	return fmt.Sprintf("%d/%d", done, len(r.Checks))
}

func ownerBadge(r workspace.Record) string {
	if r.Owner != "" {
		return "@" + r.Owner
	}
	if r.Assignee != "" {
		return "->" + r.Assignee
	}
	return "-"
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func writeTable(w io.Writer, headers []string, rows [][]string, useColor bool) error {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = displayWidth(h)
	}
	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			if cw := displayWidth(row[i]); cw > widths[i] {
				widths[i] = cw
			}
		}
	}
	// Header
	var hb strings.Builder
	var sep strings.Builder
	for i, h := range headers {
		if i > 0 {
			hb.WriteString("  ")
			sep.WriteString("  ")
		}
		if i == len(headers)-1 {
			hb.WriteString(paint(h, ansiBold, useColor))
			sep.WriteString(paint(strings.Repeat("─", max(displayWidth(h), 4)), ansiDim, useColor))
		} else {
			hb.WriteString(paint(padRight(h, widths[i]), ansiBold, useColor))
			sep.WriteString(paint(strings.Repeat("─", widths[i]), ansiDim, useColor))
		}
	}
	if _, err := fmt.Fprintln(w, hb.String()); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, sep.String()); err != nil {
		return err
	}
	for _, row := range rows {
		var rb strings.Builder
		for i := 0; i < len(headers); i++ {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			if i > 0 {
				rb.WriteString("  ")
			}
			if i == len(headers)-1 {
				rb.WriteString(val)
			} else {
				rb.WriteString(padRight(val, widths[i]))
			}
		}
		if _, err := fmt.Fprintln(w, rb.String()); err != nil {
			return err
		}
	}
	return nil
}

func stateBreakdown(recs []workspace.Record) string {
	counts := map[string]int{}
	for _, r := range recs {
		counts[r.State]++
	}
	order := []string{"doing", "blocked", "review", "verify", "ready", "backlog", "done", "todo", "completed", "canceled", "inbox", "organized", "open", "snoozed", "resolved", "promoted", "active", "paused", "archived"}
	seen := map[string]bool{}
	var parts []string
	for _, k := range order {
		if n := counts[k]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, n))
			seen[k] = true
		}
	}
	var extra []string
	for k, n := range counts {
		if !seen[k] && n > 0 {
			extra = append(extra, fmt.Sprintf("%s %d", k, n))
		}
	}
	sort.Strings(extra)
	parts = append(parts, extra...)
	return strings.Join(parts, " · ")
}

func detectListKind(action string, recs []workspace.Record) string {
	switch action {
	case "schedule.list":
		return "schedule"
	case "notice.list":
		return "notice"
	case "inbox.list":
		return "idea"
	case "todo.list":
		return "todo"
	case "list", "next":
		return "task"
	}
	if len(recs) > 0 {
		id := recs[0].ID
		switch {
		case strings.HasPrefix(id, "SCHED-"):
			return "schedule"
		case strings.HasPrefix(id, "NOTICE-"):
			return "notice"
		case strings.HasPrefix(id, "IDEA-"):
			return "idea"
		case strings.HasPrefix(id, "TODO-"):
			return "todo"
		case strings.HasPrefix(id, "TASK-"):
			return "task"
		}
	}
	return "mixed"
}

func listLabel(action string, kind string) string {
	switch action {
	case "ready":
		return "Ready 队列"
	case "next":
		return "可领取队列"
	case "search":
		return "搜索结果"
	}
	switch kind {
	case "task":
		return "任务"
	case "todo":
		return "待办"
	case "idea":
		return "灵感/建议"
	case "schedule":
		return "周期任务"
	case "notice":
		return "信号通知"
	default:
		return "记录"
	}
}

// --- Record List Renderers ---

func renderRecordListTable(w io.Writer, recs []workspace.Record, opts formatOptions) error {
	kind := detectListKind(opts.Action, recs)
	label := listLabel(opts.Action, kind)
	if len(recs) == 0 {
		_, err := fmt.Fprintf(w, "暂无%s。\n", label)
		return err
	}

	total := len(recs)
	shown := recs
	if opts.Limit > 0 && len(shown) > opts.Limit {
		shown = shown[:opts.Limit]
	}

	var headers []string
	rows := make([][]string, 0, len(shown))
	switch kind {
	case "schedule":
		headers = []string{"ID", "STATE", "MODE", "SPEC", "NEXT RUN", "TITLE"}
		for _, r := range shown {
			rows = append(rows, []string{
				paint(r.ID, ansiDim, opts.UseColor),
				paint(r.State, stateColor(r.State), opts.UseColor),
				dashIfEmpty(r.ScheduleMode),
				truncateDisplay(dashIfEmpty(r.ScheduleSpec), 20),
				shortTime(r.NextRunAt),
				truncateDisplay(r.Title, 52),
			})
		}
	case "notice":
		headers = []string{"ID", "STATE", "SEV", "KEY", "CNT", "LAST SEEN", "TITLE"}
		for _, r := range shown {
			sev := dashIfEmpty(r.Severity)
			rows = append(rows, []string{
				paint(r.ID, ansiDim, opts.UseColor),
				paint(r.State, stateColor(r.State), opts.UseColor),
				paint(sev, stateColor(r.Severity), opts.UseColor),
				truncateDisplay(dashIfEmpty(r.NoticeKey), 24),
				fmt.Sprintf("%d", r.Occurrences),
				shortTime(r.LastSeenAt),
				truncateDisplay(r.Title, 44),
			})
		}
	case "idea":
		headers = []string{"ID", "STATE", "KIND", "PRIO", "PRODUCT", "UPDATED", "TITLE"}
		for _, r := range shown {
			k := dashIfEmpty(r.Kind)
			if r.Kind == "suggestion" && r.SuggestionState != "" {
				k = "sug:" + r.SuggestionState
			}
			rows = append(rows, []string{
				paint(r.ID, ansiDim, opts.UseColor),
				paint(r.State, stateColor(r.State), opts.UseColor),
				k,
				paint(dashIfEmpty(r.Priority), priorityColor(r.Priority), opts.UseColor),
				truncateDisplay(dashIfEmpty(r.Product), 16),
				shortTime(r.Updated),
				truncateDisplay(r.Title, 56),
			})
		}
	case "todo":
		headers = []string{"ID", "STATE", "PRIO", "PRODUCT", "OWNER", "UPDATED", "TITLE"}
		for _, r := range shown {
			rows = append(rows, []string{
				paint(r.ID, ansiDim, opts.UseColor),
				paint(r.State, stateColor(r.State), opts.UseColor),
				paint(dashIfEmpty(r.Priority), priorityColor(r.Priority), opts.UseColor),
				truncateDisplay(dashIfEmpty(r.Product), 16),
				ownerBadge(r),
				shortTime(r.Updated),
				truncateDisplay(r.Title, 58),
			})
		}
	default: // task, ready, search, mixed
		headers = []string{"ID", "STATE", "PRIO", "PRODUCT", "OWNER", "CHK", "UPDATED", "TITLE"}
		for _, r := range shown {
			title := truncateDisplay(r.Title, 54)
			if r.NeedDecision {
				title = paint("[待决策] ", ansiRed, opts.UseColor) + title
			}
			rows = append(rows, []string{
				paint(r.ID, ansiDim, opts.UseColor),
				paint(r.State, stateColor(r.State), opts.UseColor),
				paint(dashIfEmpty(r.Priority), priorityColor(r.Priority), opts.UseColor),
				truncateDisplay(dashIfEmpty(r.Product), 16),
				ownerBadge(r),
				checksBadge(r),
				shortTime(r.Updated),
				title,
			})
		}
	}

	if err := writeTable(w, headers, rows, opts.UseColor); err != nil {
		return err
	}
	summary := fmt.Sprintf("\n共 %d 条%s", total, label)
	if bd := stateBreakdown(recs); bd != "" {
		summary += "（" + bd + "）"
	}
	if len(shown) < total {
		summary += fmt.Sprintf("，当前显示前 %d 条（传 --limit 0 查看全部）", len(shown))
	}
	_, err := fmt.Fprintln(w, paint(summary, ansiDim, opts.UseColor))
	return err
}

func formatRecordBulletMD(r workspace.Record) string {
	var meta []string
	meta = append(meta, r.State)
	if r.Priority != "" {
		meta = append(meta, r.Priority)
	}
	if r.Product != "" {
		meta = append(meta, r.Product)
	}
	if r.Kind == "suggestion" && r.SuggestionState != "" {
		meta = append(meta, "sug:"+r.SuggestionState)
	} else if r.Kind != "" {
		meta = append(meta, r.Kind)
	}
	if r.Owner != "" {
		meta = append(meta, "@"+r.Owner)
	} else if r.Assignee != "" {
		meta = append(meta, "->@"+r.Assignee)
	}
	if len(r.Checks) > 0 {
		meta = append(meta, "chk:"+checksBadge(r))
	}
	if r.NeedDecision {
		meta = append(meta, "need_decision")
	}
	if len(r.DependsOn) > 0 {
		meta = append(meta, "deps:"+strings.Join(r.DependsOn, ","))
	}
	if r.ScheduleMode != "" {
		meta = append(meta, r.ScheduleMode+":"+r.ScheduleSpec)
		if r.NextRunAt != "" {
			meta = append(meta, "next:"+shortTime(r.NextRunAt))
		}
	}
	if r.NoticeKey != "" {
		if r.Severity != "" {
			meta = append(meta, r.Severity)
		}
		meta = append(meta, fmt.Sprintf("key:%s(%d)", r.NoticeKey, r.Occurrences))
	}
	if r.Updated != "" {
		meta = append(meta, shortDate(r.Updated))
	}
	return fmt.Sprintf("- `%s` [%s] %s", r.ID, strings.Join(meta, " | "), oneLine(r.Title))
}

func renderRecordListMD(w io.Writer, recs []workspace.Record, opts formatOptions) error {
	kind := detectListKind(opts.Action, recs)
	label := listLabel(opts.Action, kind)
	if len(recs) == 0 {
		_, err := fmt.Fprintf(w, "# %s (0)\n\n暂无记录。\n", label)
		return err
	}
	total := len(recs)
	shown := recs
	if opts.Limit > 0 && len(shown) > opts.Limit {
		shown = shown[:opts.Limit]
	}
	header := fmt.Sprintf("# %s (%d)", label, total)
	if bd := stateBreakdown(recs); bd != "" {
		header += " · " + bd
	}
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}
	for _, r := range shown {
		if _, err := fmt.Fprintln(w, formatRecordBulletMD(r)); err != nil {
			return err
		}
	}
	if len(shown) < total {
		if _, err := fmt.Fprintf(w, "\n> 已显示 %d/%d 条；传 `--limit 0` 查看全部，或用 `workdeck show <ID> --format md` 查看详情。\n", len(shown), total); err != nil {
			return err
		}
	}
	return nil
}

// --- Single Record Detail & Mutation Renderers ---

func renderRecordDetailTable(w io.Writer, r workspace.Record, useColor bool) error {
	fmt.Fprintf(w, "%s  %s\n", paint(r.ID, ansiBold+ansiCyan, useColor), paint(r.Title, ansiBold, useColor))

	var meta1 []string
	meta1 = append(meta1, "状态: "+paint(r.State, stateColor(r.State), useColor))
	if r.Priority != "" {
		meta1 = append(meta1, "优先级: "+paint(r.Priority, priorityColor(r.Priority), useColor))
	}
	if r.Product != "" {
		meta1 = append(meta1, "产品: "+r.Product)
	}
	if r.Owner != "" {
		meta1 = append(meta1, "执行人: @"+r.Owner)
	} else if r.Assignee != "" {
		meta1 = append(meta1, "指派: @"+r.Assignee)
	}
	meta1 = append(meta1, fmt.Sprintf("修订: r%d", r.Revision))
	fmt.Fprintln(w, strings.Join(meta1, "  |  "))

	var meta2 []string
	if r.Reporter != "" {
		meta2 = append(meta2, "提出人: "+r.Reporter)
	}
	if r.Kind != "" {
		k := r.Kind
		if r.SuggestionState != "" {
			k += " (" + r.SuggestionState + ")"
		}
		meta2 = append(meta2, "类型: "+k)
	}
	if r.Created != "" {
		meta2 = append(meta2, "创建: "+shortTime(r.Created))
	}
	if r.Updated != "" {
		meta2 = append(meta2, "更新: "+shortTime(r.Updated))
	}
	if len(meta2) > 0 {
		fmt.Fprintln(w, paint(strings.Join(meta2, "  |  "), ansiDim, useColor))
	}

	var extras []string
	if r.NeedDecision {
		extras = append(extras, paint("需要决策", ansiBold+ansiRed, useColor))
	}
	if r.Doc != "" {
		extras = append(extras, "文档: "+r.Doc)
	}
	if r.URL != "" {
		extras = append(extras, "链接: "+r.URL)
	}
	if r.IssueURL != "" {
		extras = append(extras, "Issue: "+r.IssueURL)
	}
	if len(r.DependsOn) > 0 {
		extras = append(extras, "前置依赖: "+strings.Join(r.DependsOn, ", "))
	}
	if len(r.Source) > 0 {
		extras = append(extras, "来源: "+strings.Join(r.Source, ", "))
	}
	if len(r.ConvertedTo) > 0 {
		extras = append(extras, "已转出: "+strings.Join(r.ConvertedTo, ", "))
	}
	if r.SupersededBy != "" {
		extras = append(extras, "已由替代: "+r.SupersededBy)
	}
	if r.ScheduleMode != "" {
		extras = append(extras, fmt.Sprintf("周期: %s (%s) 下次: %s", r.ScheduleMode, r.ScheduleSpec, shortTime(r.NextRunAt)))
	}
	if r.NoticeKey != "" {
		extras = append(extras, fmt.Sprintf("信号: %s [%s] 次数:%d", r.NoticeKey, dashIfEmpty(r.Severity), r.Occurrences))
	}
	if r.SuggestedHarness != "" || r.SuggestedModel != "" || r.SuggestedBot != "" {
		var sug []string
		if r.SuggestedHarness != "" {
			sug = append(sug, "harness="+r.SuggestedHarness)
		}
		if r.SuggestedModel != "" {
			sug = append(sug, "model="+r.SuggestedModel)
		}
		if r.SuggestedBot != "" {
			sug = append(sug, "bot="+r.SuggestedBot)
		}
		extras = append(extras, "建议路由: "+strings.Join(sug, " "))
	}
	if len(extras) > 0 {
		fmt.Fprintln(w, strings.Join(extras, "  |  "))
	}

	if strings.TrimSpace(r.Body) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[正文]", ansiBold, useColor), strings.TrimSpace(r.Body))
	}
	if len(r.Checks) > 0 {
		fmt.Fprintf(w, "\n%s (%s)\n", paint("[验收清单]", ansiBold, useColor), checksBadge(r))
		for i, c := range r.Checks {
			mark := "[ ]"
			if c.Done {
				mark = paint("[x]", ansiGreen, useColor)
			}
			fmt.Fprintf(w, "  %s %d. %s\n", mark, i+1, c.Text)
		}
	}
	if strings.TrimSpace(r.Plan) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[实施方案]", ansiBold, useColor), strings.TrimSpace(r.Plan))
	}
	if strings.TrimSpace(r.Report) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[交付结果]", ansiBold, useColor), strings.TrimSpace(r.Report))
	}
	if strings.TrimSpace(r.Evidence) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[验证证据]", ansiBold, useColor), strings.TrimSpace(r.Evidence))
	}
	if strings.TrimSpace(r.Steps) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[如何体验]", ansiBold, useColor), strings.TrimSpace(r.Steps))
	}
	if strings.TrimSpace(r.Issues) != "" {
		fmt.Fprintf(w, "\n%s\n%s\n", paint("[遗留问题]", ansiBold, useColor), strings.TrimSpace(r.Issues))
	}
	if len(r.Upstream) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint("[前置交付摘要]", ansiBold, useColor))
		for _, u := range r.Upstream {
			fmt.Fprintf(w, "  - %s (%s) %s\n", u.ID, u.State, u.Title)
			if u.Report != "" {
				fmt.Fprintf(w, "    结果: %s\n", oneLine(u.Report))
			}
		}
	}
	if len(r.History) > 0 {
		start := 0
		if len(r.History) > 8 {
			start = len(r.History) - 5
		}
		fmt.Fprintf(w, "\n%s (共 %d 条)\n", paint("[最近流转]", ansiBold, useColor), len(r.History))
		if start > 0 {
			fmt.Fprintf(w, "  %s\n", paint(fmt.Sprintf("... 省略更早的 %d 条记录（--json 查看完整历史）", start), ansiDim, useColor))
		}
		for _, h := range r.History[start:] {
			line := fmt.Sprintf("  %s  @%-10s  %-12s", shortTime(h.At), h.Actor, h.Action)
			if h.Note != "" {
				line += "  " + truncateDisplay(h.Note, 88)
			}
			fmt.Fprintln(w, line)
		}
	}
	return nil
}

func renderRecordDetailMD(w io.Writer, r workspace.Record) error {
	fmt.Fprintf(w, "# `%s` %s\n", r.ID, r.Title)
	var meta []string
	meta = append(meta, "state:"+r.State)
	if r.Priority != "" {
		meta = append(meta, "priority:"+r.Priority)
	}
	if r.Product != "" {
		meta = append(meta, "product:"+r.Product)
	}
	if r.Owner != "" {
		meta = append(meta, "owner:@"+r.Owner)
	} else if r.Assignee != "" {
		meta = append(meta, "assignee:@"+r.Assignee)
	}
	if r.Reporter != "" {
		meta = append(meta, "reporter:"+r.Reporter)
	}
	meta = append(meta, fmt.Sprintf("rev:%d", r.Revision))
	if r.Updated != "" {
		meta = append(meta, "updated:"+shortTime(r.Updated))
	}
	if r.NeedsPlan {
		meta = append(meta, "review:true")
	}
	if r.NeedsVerify {
		meta = append(meta, "verify:true")
	}
	if r.NeedDecision {
		meta = append(meta, "need_decision:true")
	}
	if r.Doc != "" {
		meta = append(meta, "doc:"+r.Doc)
	}
	if len(r.DependsOn) > 0 {
		meta = append(meta, "depends_on:"+strings.Join(r.DependsOn, ","))
	}
	if r.SupersededBy != "" {
		meta = append(meta, "superseded_by:"+r.SupersededBy)
	}
	fmt.Fprintln(w, strings.Join(meta, " | "))

	if strings.TrimSpace(r.Body) != "" {
		fmt.Fprintf(w, "\n## Body\n%s\n", strings.TrimSpace(r.Body))
	}
	if len(r.Checks) > 0 {
		fmt.Fprintf(w, "\n## Checks (%s)\n", checksBadge(r))
		for i, c := range r.Checks {
			mark := " "
			if c.Done {
				mark = "x"
			}
			fmt.Fprintf(w, "- [%s] %d. %s\n", mark, i+1, c.Text)
		}
	}
	if strings.TrimSpace(r.Plan) != "" {
		fmt.Fprintf(w, "\n## Plan\n%s\n", strings.TrimSpace(r.Plan))
	}
	if strings.TrimSpace(r.Report) != "" {
		fmt.Fprintf(w, "\n## Report\n%s\n", strings.TrimSpace(r.Report))
	}
	if strings.TrimSpace(r.Evidence) != "" {
		fmt.Fprintf(w, "\n## Evidence\n%s\n", strings.TrimSpace(r.Evidence))
	}
	if strings.TrimSpace(r.Steps) != "" {
		fmt.Fprintf(w, "\n## Steps\n%s\n", strings.TrimSpace(r.Steps))
	}
	if strings.TrimSpace(r.Issues) != "" {
		fmt.Fprintf(w, "\n## Issues\n%s\n", strings.TrimSpace(r.Issues))
	}
	if len(r.Upstream) > 0 {
		fmt.Fprintln(w, "\n## Upstream")
		for _, u := range r.Upstream {
			fmt.Fprintf(w, "- `%s` (%s) %s", u.ID, u.State, u.Title)
			if u.Report != "" {
				fmt.Fprintf(w, " — %s", oneLine(u.Report))
			}
			fmt.Fprintln(w)
		}
	}
	if len(r.History) > 0 {
		start := 0
		if len(r.History) > 5 {
			start = len(r.History) - 5
		}
		fmt.Fprintf(w, "\n## Recent History (%d/%d)\n", len(r.History)-start, len(r.History))
		for _, h := range r.History[start:] {
			line := fmt.Sprintf("- %s @%s `%s`", shortTime(h.At), h.Actor, h.Action)
			if h.Note != "" {
				line += ": " + truncateDisplay(h.Note, 160)
			}
			fmt.Fprintln(w, line)
		}
	}
	return nil
}

func renderRecordMutationTable(w io.Writer, action string, r workspace.Record, useColor bool) error {
	var tags []string
	tags = append(tags, paint(r.State, stateColor(r.State), useColor))
	if r.Priority != "" {
		tags = append(tags, paint(r.Priority, priorityColor(r.Priority), useColor))
	}
	if r.Product != "" {
		tags = append(tags, r.Product)
	}
	fmt.Fprintf(w, "%s %s  %s  [%s]  %s\n",
		paint("✓", ansiGreen, useColor),
		paint(action, ansiBold, useColor),
		paint(r.ID, ansiCyan, useColor),
		strings.Join(tags, "|"),
		oneLine(r.Title),
	)
	var sub []string
	if r.Owner != "" {
		sub = append(sub, "执行人: @"+r.Owner)
	}
	if len(r.Checks) > 0 {
		sub = append(sub, "验收: "+checksBadge(r))
	}
	sub = append(sub, fmt.Sprintf("修订: r%d", r.Revision))
	if r.SupersededBy != "" {
		sub = append(sub, "替代任务: "+r.SupersededBy)
	}
	fmt.Fprintln(w, "  "+paint(strings.Join(sub, " · "), ansiDim, useColor))
	if len(r.Upstream) > 0 {
		fmt.Fprintln(w, "  前置交付:")
		for _, u := range r.Upstream {
			fmt.Fprintf(w, "    - %s (%s) %s\n", u.ID, u.State, u.Title)
		}
	}
	return nil
}

func renderRecordMutationMD(w io.Writer, action string, r workspace.Record) error {
	fmt.Fprintf(w, "OK `%s` -> %s\n", action, formatRecordBulletMD(r)[2:])
	for _, u := range r.Upstream {
		fmt.Fprintf(w, "  - upstream `%s` (%s) %s", u.ID, u.State, u.Title)
		if u.Report != "" {
			fmt.Fprintf(w, ": %s", oneLine(u.Report))
		}
		fmt.Fprintln(w)
	}
	return nil
}

// --- Brief Renderers ---

func extractBriefData(m map[string]any) (wsPath, ver string, counts map[string]int, records []workspace.Record, notices []workspace.Record, due []workspace.ScheduleDueSummary) {
	if s, ok := m["workspace"].(string); ok {
		wsPath = s
	}
	if s, ok := m["version"].(string); ok {
		ver = s
	}
	if c, ok := m["counts"].(map[string]int); ok {
		counts = c
	} else if sc, ok := m["counts"].(map[string]any); ok {
		if bs, ok := sc["by_state"].(map[string]int); ok {
			counts = bs
		}
	}
	if r, ok := m["records"].([]workspace.Record); ok {
		records = r
	} else if cr, ok := m["records"].([]workspace.CompactRecord); ok {
		records = compactToRecords(cr)
	}
	if n, ok := m["open_notices"].([]workspace.Record); ok {
		notices = n
	}
	if d, ok := m["schedules_due"].([]workspace.ScheduleDueSummary); ok {
		due = d
	}
	return
}

func splitBriefActive(records []workspace.Record) (activeTasks, activeTodos, pendingInbox []workspace.Record) {
	for _, r := range records {
		switch {
		case strings.HasPrefix(r.ID, "TASK-"):
			if r.State != "done" && r.State != "backlog" {
				activeTasks = append(activeTasks, r)
			}
		case strings.HasPrefix(r.ID, "TODO-"):
			if r.State == "todo" {
				activeTodos = append(activeTodos, r)
			}
		case strings.HasPrefix(r.ID, "IDEA-"):
			if r.Kind == "suggestion" {
				if r.SuggestionState == "" || r.SuggestionState == "pending" {
					pendingInbox = append(pendingInbox, r)
				}
			} else if r.State == "inbox" {
				pendingInbox = append(pendingInbox, r)
			}
		}
	}
	return
}

func renderBriefTable(w io.Writer, m map[string]any, opts formatOptions) error {
	wsPath, ver, counts, records, notices, due := extractBriefData(m)
	header := "WorkDeck"
	if ver != "" {
		header += " v" + ver
	}
	if wsPath != "" {
		header += " · " + wsPath
	}
	fmt.Fprintln(w, paint(header, ansiBold, opts.UseColor))
	fmt.Fprintf(w, "任务: doing %d · blocked %d · review %d · verify %d · ready %d · backlog %d · done %d\n",
		counts["doing"], counts["blocked"], counts["review"], counts["verify"], counts["ready"], counts["backlog"], counts["done"])
	fmt.Fprintf(w, "待办: todo %d · completed %d · canceled %d  |  收集箱: inbox %d · organized %d\n",
		counts["todo"], counts["completed"], counts["canceled"], counts["inbox"], counts["organized"])

	if len(notices) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[未关闭信号]", ansiBold+ansiRed, opts.UseColor), len(notices))
		_ = renderRecordListTable(w, notices, formatOptions{Format: formatTable, UseColor: opts.UseColor, Action: "notice.list", Limit: 10})
	}
	if len(due) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[到期周期任务]", ansiBold+ansiYellow, opts.UseColor), len(due))
		for _, d := range due {
			fmt.Fprintf(w, "  - %s  %s  (%s · %s)\n", d.ID, d.Title, d.Mode, shortTime(d.NextRunAt))
		}
	}

	activeTasks, activeTodos, pendingInbox := splitBriefActive(records)
	capN := 15
	if opts.Limit == 0 {
		capN = 0
	} else if opts.Limit > 0 {
		capN = opts.Limit
	}

	if len(activeTasks) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[活跃任务]", ansiBold, opts.UseColor), len(activeTasks))
		_ = renderRecordListTable(w, activeTasks, formatOptions{Format: formatTable, UseColor: opts.UseColor, Action: "list", Limit: capN})
	}
	if len(activeTodos) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[进行中待办]", ansiBold, opts.UseColor), len(activeTodos))
		_ = renderRecordListTable(w, activeTodos, formatOptions{Format: formatTable, UseColor: opts.UseColor, Action: "todo.list", Limit: capN})
	}
	if len(pendingInbox) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint(fmt.Sprintf("收集箱待整理 %d 条（运行 workdeck idea list --state inbox 查看）", len(pendingInbox)), ansiDim, opts.UseColor))
	}
	return nil
}

func renderBriefMD(w io.Writer, m map[string]any, opts formatOptions) error {
	wsPath, ver, counts, records, notices, due := extractBriefData(m)
	fmt.Fprintf(w, "# WorkDeck Brief (v%s)\n", ver)
	if wsPath != "" {
		fmt.Fprintf(w, "workspace: `%s`\n", wsPath)
	}
	fmt.Fprintf(w, "counts: doing=%d blocked=%d review=%d verify=%d ready=%d backlog=%d done=%d | todo=%d completed=%d | inbox=%d\n",
		counts["doing"], counts["blocked"], counts["review"], counts["verify"], counts["ready"], counts["backlog"], counts["done"],
		counts["todo"], counts["completed"], counts["inbox"])

	if len(notices) > 0 {
		fmt.Fprintf(w, "\n## Open Notices (%d)\n", len(notices))
		for _, n := range notices {
			fmt.Fprintln(w, formatRecordBulletMD(n))
		}
	}
	if len(due) > 0 {
		fmt.Fprintf(w, "\n## Due Schedules (%d)\n", len(due))
		for _, d := range due {
			fmt.Fprintf(w, "- `%s` [%s | next:%s] %s\n", d.ID, d.Mode, shortTime(d.NextRunAt), d.Title)
		}
	}

	activeTasks, activeTodos, pendingInbox := splitBriefActive(records)
	capN := 20
	if opts.Limit == 0 {
		capN = 0
	} else if opts.Limit > 0 {
		capN = opts.Limit
	}

	fmt.Fprintf(w, "\n## Active Tasks (%d)\n", len(activeTasks))
	if len(activeTasks) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		shown := activeTasks
		if capN > 0 && len(shown) > capN {
			shown = shown[:capN]
		}
		for _, r := range shown {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
	}

	fmt.Fprintf(w, "\n## Active TODOs (%d)\n", len(activeTodos))
	if len(activeTodos) == 0 {
		fmt.Fprintln(w, "(none)")
	} else {
		shown := activeTodos
		if capN > 0 && len(shown) > capN {
			shown = shown[:capN]
		}
		for _, r := range shown {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
		if len(shown) < len(activeTodos) {
			fmt.Fprintf(w, "> 仅显示前 %d/%d 条活跃待办；传 `--limit 0` 或运行 `workdeck todo list --state todo --format md` 查看全部。\n", len(shown), len(activeTodos))
		}
	}

	if len(pendingInbox) > 0 {
		fmt.Fprintf(w, "\n## Pending Inbox (%d)\n", len(pendingInbox))
		shown := pendingInbox
		if len(shown) > 10 && opts.Limit != 0 {
			shown = shown[:10]
		}
		for _, r := range shown {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
		if len(shown) < len(pendingInbox) {
			fmt.Fprintf(w, "> 仅显示前 %d/%d 条待整理灵感；运行 `workdeck idea list --state inbox --format md` 查看全部。\n", len(shown), len(pendingInbox))
		}
	}
	return nil
}

// --- Other Workflow Commands (poll, memory, catalog, sync, skills) ---

func renderPoll(w io.Writer, out any, opts formatOptions) (bool, error) {
	b, err := json.Marshal(out)
	if err != nil {
		return false, nil
	}
	var res struct {
		Status string            `json:"status"`
		Task   *workspace.Record `json:"task,omitempty"`
	}
	if err := json.Unmarshal(b, &res); err != nil || res.Status == "" {
		return false, nil
	}
	if opts.Format == formatMD {
		if res.Task == nil {
			_, err = fmt.Fprintf(w, "poll: %s\n", res.Status)
			return true, err
		}
		fmt.Fprintf(w, "poll: %s\n", res.Status)
		return true, renderRecordDetailMD(w, *res.Task)
	}
	switch res.Status {
	case "claimed":
		fmt.Fprintf(w, "%s 已自动领取任务：\n", paint("✓", ansiGreen, opts.UseColor))
		if res.Task != nil {
			return true, renderRecordDetailTable(w, *res.Task, opts.UseColor)
		}
	case "busy":
		fmt.Fprintf(w, "%s 当前已有进行中的任务：\n", paint("!", ansiYellow, opts.UseColor))
		if res.Task != nil {
			return true, renderRecordMutationTable(w, "doing", *res.Task, opts.UseColor)
		}
	default:
		_, err = fmt.Fprintf(w, "%s\n", paint("空闲：当前没有可领取的 ready 任务。", ansiDim, opts.UseColor))
		return true, err
	}
	return true, nil
}

func renderMemoryListTable(w io.Writer, res workspace.MemoryListResult, useColor bool) error {
	if len(res.Links) == 0 {
		fmt.Fprintf(w, "暂无已登记记忆指针（暂存箱待审 %d 条）。\n", res.InboxCount)
		return nil
	}
	headers := []string{"ID", "MODE", "TARGET", "OK", "TITLE", "PATH/URL"}
	rows := make([][]string, 0, len(res.Links))
	for _, m := range res.Links {
		okStr := paint("yes", ansiGreen, useColor)
		if !m.Exists {
			okStr = paint("missing", ansiRed, useColor)
		}
		loc := m.Path
		if loc == "" {
			loc = m.URL
		}
		rows = append(rows, []string{
			paint(m.ID, ansiDim, useColor),
			m.InjectMode,
			dashIfEmpty(m.Domain),
			okStr,
			truncateDisplay(m.Title, 32),
			truncateDisplay(dashIfEmpty(loc), 44),
		})
	}
	if err := writeTable(w, headers, rows, useColor); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\n%s\n", paint(fmt.Sprintf("共 %d 条记忆指针 · 暂存箱待审 %d 条", len(res.Links), res.InboxCount), ansiDim, useColor))
	return err
}

func renderMemoryListMD(w io.Writer, res workspace.MemoryListResult) error {
	fmt.Fprintf(w, "# Memories (%d) · inbox:%d\n", len(res.Links), res.InboxCount)
	for _, m := range res.Links {
		loc := m.Path
		if loc == "" {
			loc = m.URL
		}
		status := "ok"
		if !m.Exists {
			status = "missing"
		}
		fmt.Fprintf(w, "- `%s` [%s | %s | %s] %s (%s)\n", m.ID, m.InjectMode, dashIfEmpty(m.Domain), status, m.Title, dashIfEmpty(loc))
	}
	return nil
}

func renderRosterListTable(w io.Writer, res workspace.RosterListResult, useColor bool) error {
	if len(res.Agents) == 0 {
		fmt.Fprintln(w, "暂无已登记 Agent。运行 `workdeck roster set <NAME> --harness agy|codex|claude|opencode|gemini|cursor|custom` 登记。")
		return nil
	}
	headers := []string{"AGENT", "STATUS", "HARNESS", "MODE", "MODEL", "ROLES", "LOAD", "CAP/DAY"}
	rows := make([][]string, 0, len(res.Agents))
	for _, a := range res.Agents {
		st := paint("active", ansiGreen, useColor)
		if a.Status == "paused" {
			st = paint("paused", ansiYellow, useColor)
		}
		mode := a.SessionMode
		if a.ReadOnly {
			mode += "/ro"
		}
		roles := strings.Join(a.Roles, ",")
		if roles == "" {
			roles = "-"
		}
		capStr := "-"
		if a.MaxDaily > 0 {
			capStr = fmt.Sprintf("%d", a.MaxDaily)
		}
		loadStr := fmt.Sprintf("%d doing / %d ready", a.ActiveTasks, a.ReadyTasks)
		rows = append(rows, []string{
			a.Name,
			st,
			dashIfEmpty(a.Harness),
			dashIfEmpty(mode),
			truncateDisplay(dashIfEmpty(a.Model), 24),
			truncateDisplay(roles, 24),
			loadStr,
			capStr,
		})
	}
	if err := writeTable(w, headers, rows, useColor); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\n%s\n", paint(fmt.Sprintf("共 %d 个 Agent", len(res.Agents)), ansiDim, useColor))
	return err
}

func renderRosterListMD(w io.Writer, res workspace.RosterListResult) error {
	fmt.Fprintf(w, "# Agent Roster (%d)\n", len(res.Agents))
	for _, a := range res.Agents {
		roles := strings.Join(a.Roles, ",")
		if roles == "" {
			roles = "-"
		}
		ro := ""
		if a.ReadOnly {
			ro = " | read_only"
		}
		fmt.Fprintf(w, "- `%s` [%s | %s/%s%s] model=%s roles=%s load=%d/%d\n",
			a.Name, a.Status, dashIfEmpty(a.Harness), dashIfEmpty(a.SessionMode), ro,
			dashIfEmpty(a.Model), roles, a.ActiveTasks, a.ReadyTasks)
	}
	return nil
}

func renderRosterPlanTable(w io.Writer, res workspace.RosterPlanResult, useColor bool) error {
	modeLabel := "预演（未落盘，加 --apply 生效）"
	if res.Applied {
		modeLabel = "已应用"
		if res.OpenReady {
			modeLabel += " + 已开放 ready"
		}
	}
	fmt.Fprintf(w, "参与排班 Agent (%d)：%s · %s\n\n", len(res.SelectedAgents), strings.Join(res.SelectedAgents, ", "), modeLabel)
	if len(res.Assignments) == 0 {
		fmt.Fprintln(w, "暂无可分配任务。")
	} else {
		headers := []string{"TASK", "PRIO", "AGENT", "MODE", "TITLE", "REASON"}
		rows := make([][]string, 0, len(res.Assignments))
		for _, asgn := range res.Assignments {
			rows = append(rows, []string{
				paint(asgn.TaskID, ansiDim, useColor),
				asgn.Priority,
				paint(asgn.Agent, ansiGreen, useColor),
				dashIfEmpty(asgn.SessionMode),
				truncateDisplay(asgn.Title, 32),
				truncateDisplay(asgn.Reason, 38),
			})
		}
		if err := writeTable(w, headers, rows, useColor); err != nil {
			return err
		}
	}
	if len(res.Unassigned) > 0 {
		fmt.Fprintf(w, "\n未自动分配 (%d)：\n", len(res.Unassigned))
		for _, u := range res.Unassigned {
			fmt.Fprintf(w, "  - %s [%s] %s（%s）\n", u.TaskID, u.Priority, truncateDisplay(u.Title, 36), u.Reason)
		}
	}
	return nil
}

func renderRosterPlanMD(w io.Writer, res workspace.RosterPlanResult) error {
	status := "dry-run"
	if res.Applied {
		status = "applied"
	}
	fmt.Fprintf(w, "# Roster Plan (%s) · agents: %s\n", status, strings.Join(res.SelectedAgents, ", "))
	for _, asgn := range res.Assignments {
		fmt.Fprintf(w, "- `%s` [%s] -> `@%s` (%s): %s — %s\n", asgn.TaskID, asgn.Priority, asgn.Agent, dashIfEmpty(asgn.SessionMode), asgn.Title, asgn.Reason)
	}
	for _, u := range res.Unassigned {
		fmt.Fprintf(w, "- `%s` [%s] -> unassigned: %s (%s)\n", u.TaskID, u.Priority, u.Title, u.Reason)
	}
	return nil
}

func renderWorkerStatusTable(w io.Writer, res workspace.WorkerStatusResult, useColor bool) error {
	gState := paint("active", ansiGreen, useColor)
	if res.GlobalPaused {
		gState = paint("PAUSED(global)", ansiYellow, useColor)
	}
	dState := "off"
	if res.Daemon.Loaded {
		dState = paint("loaded", ansiGreen, useColor)
	} else if res.Daemon.Installed {
		dState = "installed"
	}
	fmt.Fprintf(w, "WorkDeck Workers (%s) · global=%s · daemon=%s\n\n", res.Date, gState, dState)
	if len(res.Agents) == 0 {
		fmt.Fprintln(w, "暂无已登记 Agent。运行 `workdeck roster set <NAME> --harness ...` 或让主 Agent 帮你配置。")
		return nil
	}
	headers := []string{"AGENT", "HARNESS", "MODE", "STATUS", "MODEL", "RUNS", "QUEUE"}
	rows := make([][]string, 0, len(res.Agents))
	for _, a := range res.Agents {
		st := paint(a.EffectiveStatus, ansiGreen, useColor)
		if strings.HasPrefix(a.EffectiveStatus, "paused") {
			lbl := a.EffectiveStatus
			if a.ResumeAt != "" {
				lbl = "paused→" + shortTime(a.ResumeAt)
			}
			st = paint(lbl, ansiYellow, useColor)
		}
		mode := a.SessionMode
		if a.ReadOnly {
			mode += "/ro"
		}
		runs := fmt.Sprintf("%d/∞", a.RunsToday)
		if a.MaxDaily > 0 {
			runs = fmt.Sprintf("%d/%d", a.RunsToday, a.MaxDaily)
		}
		q := "0 ready"
		if a.ReadyCount > 0 {
			q = fmt.Sprintf("%d ready (%s %s)", a.ReadyCount, a.NextTaskPriority, truncateDisplay(a.NextTaskTitle, 24))
		}
		if a.DeferredCount > 0 {
			defNote := fmt.Sprintf("%d deferred (@%s)", a.DeferredCount, shortTime(a.NextDeferredAt))
			if a.ReadyCount > 0 {
				q += " · " + defNote
			} else {
				q = defNote
			}
		}
		rows = append(rows, []string{
			a.Name,
			dashIfEmpty(a.Harness),
			mode,
			st,
			truncateDisplay(dashIfEmpty(a.Model), 22),
			runs,
			q,
		})
	}
	return writeTable(w, headers, rows, useColor)
}

func renderWorkerStatusMD(w io.Writer, res workspace.WorkerStatusResult) error {
	fmt.Fprintf(w, "# Workers (%s) · global_paused:%v · daemon_loaded:%v\n", res.Date, res.GlobalPaused, res.Daemon.Loaded)
	for _, a := range res.Agents {
		runs := fmt.Sprintf("%d/∞", a.RunsToday)
		if a.MaxDaily > 0 {
			runs = fmt.Sprintf("%d/%d", a.RunsToday, a.MaxDaily)
		}
		next := "-"
		if a.NextTaskID != "" {
			next = fmt.Sprintf("%s [%s] %s", a.NextTaskID, a.NextTaskPriority, a.NextTaskTitle)
		}
		extra := ""
		if a.ResumeAt != "" {
			extra += fmt.Sprintf(" resume_at:%s", a.ResumeAt)
		}
		if a.DeferredCount > 0 {
			extra += fmt.Sprintf(" deferred:%d(%s@%s)", a.DeferredCount, a.NextDeferredID, a.NextDeferredAt)
		}
		fmt.Fprintf(w, "- `%s` [%s | %s/%s | runs:%s%s] ready:%d next:%s\n",
			a.Name, a.EffectiveStatus, dashIfEmpty(a.Harness), a.SessionMode, runs, extra, a.ReadyCount, next)
	}
	return nil
}

func renderWorkerRunTable(w io.Writer, res workspace.WorkerRunResult, useColor bool) error {
	st := res.Status
	switch st {
	case "completed":
		st = paint(st, ansiGreen, useColor)
	case "failed":
		st = paint(st, ansiRed, useColor)
	case "paused", "budget_reached", "locked":
		st = paint(st, ansiYellow, useColor)
	}
	fmt.Fprintf(w, "worker %s [%s/%s] -> %s", res.Agent, dashIfEmpty(res.Harness), dashIfEmpty(res.SessionMode), st)
	if res.TaskID != "" {
		fmt.Fprintf(w, " · %s [%s] %s", res.TaskID, res.TaskPriority, res.TaskTitle)
	}
	if res.Note != "" {
		fmt.Fprintf(w, " (%s)", res.Note)
	}
	fmt.Fprintln(w)
	return nil
}

func renderWorkerRunMD(w io.Writer, res workspace.WorkerRunResult) error {
	fmt.Fprintf(w, "- `%s` [%s/%s] status=`%s` runs=%d/%d", res.Agent, dashIfEmpty(res.Harness), dashIfEmpty(res.SessionMode), res.Status, res.RunsToday, res.MaxDaily)
	if res.TaskID != "" {
		fmt.Fprintf(w, " task=`%s`", res.TaskID)
	}
	if res.Note != "" {
		fmt.Fprintf(w, " — %s", res.Note)
	}
	fmt.Fprintln(w)
	return nil
}

func renderWorkerSweepTable(w io.Writer, res workspace.WorkerSweepResult, useColor bool) error {
	if res.GlobalPaused && !res.DryRun {
		fmt.Fprintln(w, paint("已跳过：全局暂停生效（0 Token）。", ansiYellow, useColor))
		return nil
	}
	if len(res.Results) == 0 {
		fmt.Fprintln(w, "名册中暂无 headless 模式 Agent（0 Token）。")
		return nil
	}
	for _, r := range res.Results {
		if err := renderWorkerRunTable(w, r, useColor); err != nil {
			return err
		}
	}
	return nil
}

func renderWorkerSweepMD(w io.Writer, res workspace.WorkerSweepResult) error {
	fmt.Fprintf(w, "# Worker Sweep (%s) · dry_run:%v · global_paused:%v\n", res.Date, res.DryRun, res.GlobalPaused)
	for _, r := range res.Results {
		_ = renderWorkerRunMD(w, r)
	}
	return nil
}

func renderDoctorTable(w io.Writer, res workspace.DoctorReport, useColor bool) error {
	badge := paint("HEALTHY", ansiGreen, useColor)
	if !res.Healthy {
		badge = paint(fmt.Sprintf("%d 项待优化", len(res.Warnings)), ansiYellow, useColor)
	}
	fmt.Fprintf(w, "WorkDeck Doctor v%s · %s\n", res.Version, badge)
	fmt.Fprintf(w, "工作区：%s（根目录：%s）\n\n", res.Workspace, res.Root)

	headers := []string{"HARNESS", "STATUS", "BINARY", "ROLE HINT"}
	rows := make([][]string, 0, len(res.Harnesses))
	for _, h := range res.Harnesses {
		st := paint("installed", ansiGreen, useColor)
		if !h.Installed {
			if h.Optional {
				st = paint("optional", ansiDim, useColor)
			} else {
				st = paint("missing", ansiDim, useColor)
			}
		}
		rows = append(rows, []string{h.Harness, st, truncateDisplay(dashIfEmpty(h.Binary), 36), truncateDisplay(h.RoleHint, 38)})
	}
	if err := writeTable(w, headers, rows, useColor); err != nil {
		return err
	}

	syncedSkills := 0
	for _, sk := range res.Skills {
		if sk.Matches {
			syncedSkills++
		}
	}
	fmt.Fprintf(w, "\n核心子系统：名册 %d 个 Agent · 记忆 %d/%d 健康 (inbox=%d) · Skills %d/%d 同步 · Tick守护=%v · Worker守护=%v\n",
		res.RosterCount, res.Memory.Summary.HealthyLinks, res.Memory.Summary.TotalLinks, res.Memory.Summary.InboxCount,
		syncedSkills, len(res.Skills), res.TickDaemon.Loaded, res.WorkerStatus.Daemon.Loaded)

	if len(res.Warnings) > 0 {
		fmt.Fprintln(w, "\n提醒与建议：")
		for i, warn := range res.Warnings {
			fmt.Fprintf(w, "  %d. %s\n", i+1, warn)
			if i < len(res.Recommendations) {
				fmt.Fprintf(w, "     -> %s\n", res.Recommendations[i])
			}
		}
	}
	return nil
}

func renderDoctorMD(w io.Writer, res workspace.DoctorReport) error {
	fmt.Fprintf(w, "# WorkDeck Doctor v%s · healthy:%v · installed_cli:%d · roster:%d\n", res.Version, res.Healthy, res.InstalledCount, res.RosterCount)
	for _, h := range res.Harnesses {
		st := "missing"
		if h.Installed {
			st = "ok"
		}
		fmt.Fprintf(w, "- cli `%s`: %s (%s)\n", h.Harness, st, dashIfEmpty(h.Binary))
	}
	fmt.Fprintf(w, "- memory: healthy=%v links=%d/%d inbox=%d | tick_daemon=%v | worker_daemon=%v | legacy_osascript=%v\n",
		res.Memory.Healthy, res.Memory.Summary.HealthyLinks, res.Memory.Summary.TotalLinks, res.Memory.Summary.InboxCount,
		res.TickDaemon.Loaded, res.WorkerStatus.Daemon.Loaded, res.LegacyMacNotify)
	for _, warn := range res.Warnings {
		fmt.Fprintf(w, "- warn: %s\n", warn)
	}
	for _, rec := range res.Recommendations {
		fmt.Fprintf(w, "- next: %s\n", rec)
	}
	return nil
}

func renderSetupTable(w io.Writer, res workspace.SetupReport, useColor bool) error {
	mode := "预演（未落盘，加 --apply 生效）"
	if res.Applied {
		mode = "已应用"
	}
	fmt.Fprintf(w, "WorkDeck 双会话一键起步（%s）\n\n", mode)
	headers := []string{"KIND", "TARGET", "STATUS", "SUMMARY"}
	rows := make([][]string, 0, len(res.Actions))
	for _, a := range res.Actions {
		st := a.Status
		switch st {
		case "applied":
			st = paint(st, ansiGreen, useColor)
		case "failed":
			st = paint(st, ansiRed, useColor)
		case "planned":
			st = paint(st, ansiYellow, useColor)
		default:
			st = paint(st, ansiDim, useColor)
		}
		rows = append(rows, []string{a.Kind, a.Target, st, a.Summary})
	}
	if err := writeTable(w, headers, rows, useColor); err != nil {
		return err
	}
	fmt.Fprintf(w, "\n%s\n", res.StarterPrompt)
	return nil
}

func renderSetupMD(w io.Writer, res workspace.SetupReport) error {
	fmt.Fprintf(w, "# WorkDeck Setup · applied:%v · with_daemons:%v\n", res.Applied, res.WithDaemons)
	for _, a := range res.Actions {
		fmt.Fprintf(w, "- [%s] `%s/%s`: %s\n", a.Status, a.Kind, a.Target, a.Summary)
	}
	return nil
}

func renderCatalogTable(w io.Writer, c workspace.Catalog, useColor bool) error {
	fmt.Fprintln(w, paint("WorkDeck Catalog", ansiBold, useColor))
	fmt.Fprintf(w, "仓库: %d  |  产品: %d  |  资料: %d\n", len(c.Repos), len(c.Products), len(c.Resources))
	if len(c.Repos) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint("[仓库]", ansiBold, useColor))
		rows := make([][]string, 0, len(c.Repos))
		for _, r := range c.Repos {
			rows = append(rows, []string{r.Name, dashIfEmpty(r.Group), truncateDisplay(r.Path, 48)})
		}
		_ = writeTable(w, []string{"NAME", "GROUP", "PATH"}, rows, useColor)
	}
	if len(c.Products) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint("[产品]", ansiBold, useColor))
		rows := make([][]string, 0, len(c.Products))
		for _, p := range c.Products {
			rows = append(rows, []string{p.Name, dashIfEmpty(p.Shape), truncateDisplay(p.Summary, 52)})
		}
		_ = writeTable(w, []string{"PRODUCT", "SHAPE", "SUMMARY"}, rows, useColor)
	}
	return nil
}

func renderCatalogMD(w io.Writer, c workspace.Catalog) error {
	fmt.Fprintf(w, "# Catalog\nrepos:%d | products:%d | resources:%d\n", len(c.Repos), len(c.Products), len(c.Resources))
	if len(c.Repos) > 0 {
		fmt.Fprintln(w, "\n## Repos")
		for _, r := range c.Repos {
			fmt.Fprintf(w, "- **%s** (`%s`, group:%s)\n", r.Name, r.Path, dashIfEmpty(r.Group))
		}
	}
	if len(c.Products) > 0 {
		fmt.Fprintln(w, "\n## Products")
		for _, p := range c.Products {
			fmt.Fprintf(w, "- **%s**: %s\n", p.Name, oneLine(p.Summary))
		}
	}
	return nil
}

func renderSkillsTable(w io.Writer, skills []workspace.SkillState, useColor bool) error {
	headers := []string{"SKILL", "MATCHES", "SCOPE", "PATH"}
	rows := make([][]string, 0, len(skills))
	for _, s := range skills {
		inst := paint("outdated/no", ansiGray, useColor)
		if s.Matches {
			inst = paint("synced", ansiGreen, useColor)
		}
		rows = append(rows, []string{s.Name, inst, dashIfEmpty(s.Scope), truncateDisplay(dashIfEmpty(s.Path), 48)})
	}
	return writeTable(w, headers, rows, useColor)
}

func renderSkillsMD(w io.Writer, skills []workspace.SkillState) error {
	fmt.Fprintf(w, "# Skills (%d)\n", len(skills))
	for _, s := range skills {
		fmt.Fprintf(w, "- `%s` [synced:%v | scope:%s] `%s`\n", s.Name, s.Matches, dashIfEmpty(s.Scope), dashIfEmpty(s.Path))
	}
	return nil
}

func renderSyncTable(w io.Writer, m map[string]any, useColor bool) error {
	fmt.Fprintln(w, paint("WorkDeck Git Sync", ansiBold, useColor))
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "  %-16s %v\n", k+":", m[k])
	}
	return nil
}

func renderSyncMD(w io.Writer, m map[string]any) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, m[k]))
	}
	_, err := fmt.Fprintf(w, "sync: %s\n", strings.Join(parts, " | "))
	return err
}

func compactToRecords(items []workspace.CompactRecord) []workspace.Record {
	out := make([]workspace.Record, 0, len(items))
	for _, c := range items {
		checks := make([]workspace.Check, c.ChecksTotal)
		for i := 0; i < c.ChecksDone && i < c.ChecksTotal; i++ {
			checks[i].Done = true
		}
		out = append(out, workspace.Record{
			ID:              c.ID,
			Title:           c.Title,
			State:           c.State,
			Priority:        c.Priority,
			Product:         c.Product,
			Owner:           c.Owner,
			Kind:            c.Kind,
			SuggestionState: c.SuggestionState,
			Created:         c.Created,
			Updated:         c.Updated,
			Revision:        c.Revision,
			Checks:          checks,
			Severity:        c.Severity,
			NoticeKey:       c.NoticeKey,
			Occurrences:     c.Occurrences,
			LastSeenAt:      c.LastSeenAt,
		})
	}
	return out
}

func renderStatusTable(w io.Writer, st workspace.WorkspaceStatus, useColor bool) error {
	header := "WorkDeck Status"
	if st.Version != "" {
		header += " v" + st.Version
	}
	if st.Workspace != "" {
		header += " · " + st.Workspace
	}
	fmt.Fprintln(w, paint(header, ansiBold, useColor))

	if st.Sync.Git {
		syncLine := fmt.Sprintf("Git 同步: branch=%s · dirty=%d (mod %d / untracked %d)",
			dashIfEmpty(st.Sync.Branch), st.Sync.Dirty, st.Sync.Modified, st.Sync.Untracked)
		if st.Sync.Ahead > 0 {
			syncLine += fmt.Sprintf(" · ahead=%d", st.Sync.Ahead)
		}
		if st.Sync.RecommendSync {
			fmt.Fprintln(w, paint("⚠ "+syncLine, ansiYellow, useColor))
			if st.Sync.Recommendation != "" {
				fmt.Fprintln(w, paint("  建议: "+st.Sync.Recommendation, ansiYellow, useColor))
			}
		} else {
			fmt.Fprintln(w, paint("✓ "+syncLine, ansiGreen, useColor))
		}
	}

	bs := st.Counts.ByState
	fmt.Fprintf(w, "总计 %d 条  |  任务: doing %d · verify %d · blocked %d · ready %d · backlog %d · done %d\n",
		st.Counts.Total, bs["doing"], bs["verify"], bs["blocked"], bs["ready"], bs["backlog"], bs["done"])
	fmt.Fprintf(w, "待办: todo %d · completed %d  |  收集箱: inbox %d (待审建议 %d)  |  到期周期: %d  |  信号: %d\n",
		bs["todo"], bs["completed"], bs["inbox"], st.Counts.PendingSuggestions, st.Counts.SchedulesDue, st.Counts.OpenNotices)

	if len(st.OpenNotices) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[未关闭信号]", ansiBold+ansiRed, useColor), len(st.OpenNotices))
		_ = renderRecordListTable(w, compactToRecords(st.OpenNotices), formatOptions{Format: formatTable, UseColor: useColor, Action: "notice.list"})
	}
	if len(st.SchedulesDue) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[到期周期任务]", ansiBold+ansiYellow, useColor), len(st.SchedulesDue))
		for _, d := range st.SchedulesDue {
			fmt.Fprintf(w, "  - %s  %s  (%s · %s)\n", d.ID, d.Title, d.Mode, shortTime(d.NextRunAt))
		}
	}
	if len(st.Highlights.Doing) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[进行中 Doing]", ansiBold+ansiCyan, useColor), len(st.Highlights.Doing))
		_ = renderRecordListTable(w, compactToRecords(st.Highlights.Doing), formatOptions{Format: formatTable, UseColor: useColor, Action: "list"})
	}
	if len(st.Highlights.Verify) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[待验收 Verify]", ansiBold+ansiYellow, useColor), len(st.Highlights.Verify))
		_ = renderRecordListTable(w, compactToRecords(st.Highlights.Verify), formatOptions{Format: formatTable, UseColor: useColor, Action: "list"})
	}
	if len(st.Highlights.HighPriority) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[高优 P0/P1]", ansiBold, useColor), len(st.Highlights.HighPriority))
		_ = renderRecordListTable(w, compactToRecords(st.Highlights.HighPriority), formatOptions{Format: formatTable, UseColor: useColor, Action: "ready"})
	}
	return nil
}

func renderStatusMD(w io.Writer, st workspace.WorkspaceStatus) error {
	fmt.Fprintf(w, "# WorkDeck Status (v%s)\n", st.Version)
	if st.Workspace != "" {
		fmt.Fprintf(w, "workspace: `%s`\n", st.Workspace)
	}
	bs := st.Counts.ByState
	fmt.Fprintf(w, "counts: total=%d | doing=%d verify=%d blocked=%d ready=%d backlog=%d done=%d | todo=%d | inbox=%d pending_suggestions=%d | due=%d notices=%d\n",
		st.Counts.Total, bs["doing"], bs["verify"], bs["blocked"], bs["ready"], bs["backlog"], bs["done"],
		bs["todo"], bs["inbox"], st.Counts.PendingSuggestions, st.Counts.SchedulesDue, st.Counts.OpenNotices)
	if st.Sync.Git {
		line := fmt.Sprintf("sync: branch=%s dirty=%d (mod=%d untracked=%d) ahead=%d",
			dashIfEmpty(st.Sync.Branch), st.Sync.Dirty, st.Sync.Modified, st.Sync.Untracked, st.Sync.Ahead)
		if st.Sync.RecommendSync && st.Sync.Recommendation != "" {
			line += " | ⚠ " + st.Sync.Recommendation
		}
		fmt.Fprintln(w, line)
	}
	if len(st.OpenNotices) > 0 {
		fmt.Fprintf(w, "\n## Open Notices (%d)\n", len(st.OpenNotices))
		for _, r := range compactToRecords(st.OpenNotices) {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
	}
	if len(st.SchedulesDue) > 0 {
		fmt.Fprintf(w, "\n## Due Schedules (%d)\n", len(st.SchedulesDue))
		for _, d := range st.SchedulesDue {
			fmt.Fprintf(w, "- `%s` [%s | next:%s] %s\n", d.ID, d.Mode, shortTime(d.NextRunAt), d.Title)
		}
	}
	if len(st.Highlights.Doing) > 0 {
		fmt.Fprintf(w, "\n## Doing (%d)\n", len(st.Highlights.Doing))
		for _, r := range compactToRecords(st.Highlights.Doing) {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
	}
	if len(st.Highlights.Verify) > 0 {
		fmt.Fprintf(w, "\n## Verify (%d)\n", len(st.Highlights.Verify))
		for _, r := range compactToRecords(st.Highlights.Verify) {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
	}
	if len(st.Highlights.HighPriority) > 0 {
		fmt.Fprintf(w, "\n## High Priority P0/P1 (%d)\n", len(st.Highlights.HighPriority))
		for _, r := range compactToRecords(st.Highlights.HighPriority) {
			fmt.Fprintln(w, formatRecordBulletMD(r))
		}
	}
	return nil
}

func renderNoticeReportTable(w io.Writer, m map[string]any, useColor bool) error {
	act, _ := m["action"].(string)
	key, _ := m["key"].(string)
	if rec, ok := m["notice"].(workspace.Record); ok && rec.ID != "" {
		fmt.Fprintf(w, "%s notice.report (%s)  %s  [%s|%s|key:%s]  %s\n",
			paint("✓", ansiGreen, useColor),
			dashIfEmpty(act),
			paint(rec.ID, ansiCyan, useColor),
			paint(rec.State, stateColor(rec.State), useColor),
			paint(dashIfEmpty(rec.Severity), stateColor(rec.Severity), useColor),
			dashIfEmpty(rec.NoticeKey),
			oneLine(rec.Title),
		)
		return nil
	}
	_, err := fmt.Fprintf(w, "%s notice.report (%s)  key=%s\n", paint("✓", ansiGreen, useColor), dashIfEmpty(act), dashIfEmpty(key))
	return err
}

func renderNoticeReportMD(w io.Writer, m map[string]any) error {
	act, _ := m["action"].(string)
	key, _ := m["key"].(string)
	if rec, ok := m["notice"].(workspace.Record); ok && rec.ID != "" {
		_, err := fmt.Fprintf(w, "OK `notice.report` (%s) -> %s\n", dashIfEmpty(act), formatRecordBulletMD(rec)[2:])
		return err
	}
	_, err := fmt.Fprintf(w, "OK `notice.report` (%s) key=%s\n", dashIfEmpty(act), dashIfEmpty(key))
	return err
}
