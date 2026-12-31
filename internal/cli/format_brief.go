package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"workdeck.local/workdeck/internal/workspace"
)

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
			NoticeFields: workspace.NoticeFields{
				Severity:    c.Severity,
				NoticeKey:   c.NoticeKey,
				Occurrences: c.Occurrences,
				LastSeenAt:  c.LastSeenAt,
			},
		})
	}
	return out
}

func renderSyncContext(st workspace.GitSyncStatus) string {
	if !st.HasUpstream {
		return " · 无上游"
	}
	s := fmt.Sprintf(" · behind=%d", st.Behind)
	if st.Behind > 0 && st.Ahead > 0 {
		s += " · 已分叉"
	}
	if st.CheckFailed {
		s += " · 远端未知"
	}
	if st.LastChecked != "" {
		s += " · 上次联网 " + st.LastChecked
	} else {
		s += " · 仅本地缓存"
	}
	return s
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
		syncLine += renderSyncContext(st.Sync)
		if st.Sync.Ahead > 0 {
			syncLine += fmt.Sprintf(" · ahead=%d", st.Sync.Ahead)
		}
		if st.Sync.ConsecutivePushFailures > 0 {
			syncLine += fmt.Sprintf(" · push_fail=%d", st.Sync.ConsecutivePushFailures)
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

	for _, warning := range st.PriorityWarnings {
		fmt.Fprintln(w, "⚠ "+warning)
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
	if len(st.StaleChecked) > 0 {
		fmt.Fprintf(w, "\n%s (%d)\n", paint("[全勾未 Report]", ansiBold+ansiYellow, useColor), len(st.StaleChecked))
		for _, sc := range st.StaleChecked {
			owner := sc.Owner
			if owner == "" {
				owner = "unassigned"
			}
			fmt.Fprintf(w, "  - %s  [%s · @%s · %d/%d · %dh]  %s\n", sc.ID, sc.Severity, owner, sc.ChecksDone, sc.ChecksDone, sc.AgeHours, sc.Title)
		}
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
	for _, warning := range st.PriorityWarnings {
		fmt.Fprintln(w, "⚠ "+warning)
	}
	bs := st.Counts.ByState
	fmt.Fprintf(w, "counts: total=%d | doing=%d verify=%d blocked=%d ready=%d backlog=%d done=%d | todo=%d | inbox=%d pending_suggestions=%d | due=%d notices=%d\n",
		st.Counts.Total, bs["doing"], bs["verify"], bs["blocked"], bs["ready"], bs["backlog"], bs["done"],
		bs["todo"], bs["inbox"], st.Counts.PendingSuggestions, st.Counts.SchedulesDue, st.Counts.OpenNotices)
	if st.Sync.Git {
		line := fmt.Sprintf("sync: branch=%s dirty=%d (mod=%d untracked=%d) ahead=%d",
			dashIfEmpty(st.Sync.Branch), st.Sync.Dirty, st.Sync.Modified, st.Sync.Untracked, st.Sync.Ahead)
		if st.Sync.ConsecutivePushFailures > 0 {
			line += fmt.Sprintf(" push_fail=%d", st.Sync.ConsecutivePushFailures)
		}
		line += renderSyncContext(st.Sync)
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
	if len(st.StaleChecked) > 0 {
		fmt.Fprintf(w, "\n## Stale Checked Unreported (%d)\n", len(st.StaleChecked))
		for _, sc := range st.StaleChecked {
			owner := sc.Owner
			if owner == "" {
				owner = "unassigned"
			}
			fmt.Fprintf(w, "- `%s` [%s | @%s | %d/%d | %dh] %s\n", sc.ID, sc.Severity, owner, sc.ChecksDone, sc.ChecksDone, sc.AgeHours, sc.Title)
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
