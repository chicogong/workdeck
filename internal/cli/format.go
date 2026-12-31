package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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
	case workspace.WorktreeStatusReport:
		if opts.Format == formatMD {
			return renderWorktreeStatusMD(w, v)
		}
		return renderWorktreeStatusTable(w, v, opts.UseColor)
	case workspace.WorktreePruneReport:
		if opts.Format == formatMD {
			return renderWorktreePruneMD(w, v)
		}
		return renderWorktreePruneTable(w, v, opts.UseColor)
	case workspace.DoctorReport:
		if opts.Format == formatMD {
			return renderDoctorMD(w, v)
		}
		return renderDoctorTable(w, v, opts.UseColor)
	case workspace.LogsReport:
		if opts.Format == formatMD {
			return renderLogsMD(w, v)
		}
		return renderLogsTable(w, v, opts.UseColor)
	case workspace.WorkspaceStats:
		if opts.Format == formatMD {
			return renderStatsMD(w, v)
		}
		return renderStatsTable(w, v, opts.UseColor)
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
	ID              string                     `json:"id"`
	Title           string                     `json:"title"`
	State           string                     `json:"state"`
	Priority        string                     `json:"priority,omitempty"`
	Product         string                     `json:"product,omitempty"`
	Kind            string                     `json:"kind,omitempty"`
	SuggestionState string                     `json:"suggestion_state,omitempty"`
	Owner           string                     `json:"owner,omitempty"`
	Assignee        string                     `json:"assignee,omitempty"`
	Reporter        string                     `json:"reporter,omitempty"`
	NeedDecision    bool                       `json:"need_decision,omitempty"`
	DependsOn       []string                   `json:"depends_on,omitempty"`
	ChecksDone      int                        `json:"checks_done,omitempty"`
	ChecksTotal     int                        `json:"checks_total,omitempty"`
	Updated         string                     `json:"updated"`
	Revision        int                        `json:"revision"`
	Severity        string                     `json:"severity,omitempty"`
	NoticeKey       string                     `json:"notice_key,omitempty"`
	ScheduleMode    string                     `json:"schedule_mode,omitempty"`
	ScheduleSpec    string                     `json:"schedule_spec,omitempty"`
	NextRunAt       string                     `json:"next_run_at,omitempty"`
	Worktree        *workspace.WorktreeContext `json:"worktree,omitempty"`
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
		Worktree:        r.Worktree,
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
