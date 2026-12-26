package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"workdeck.local/workdeck/internal/workspace"
)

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
	if len(r.Tags) > 0 {
		extras = append(extras, "标签: "+strings.Join(r.Tags, ", "))
	}
	if r.Category != "" {
		extras = append(extras, "分类: "+r.Category)
	}
	if r.Score > 0 {
		extras = append(extras, fmt.Sprintf("评分: %d/5", r.Score))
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
	if r.DiscoveryMode != "" {
		extras = append(extras, "发现方式: "+r.DiscoveryMode)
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
	if len(r.Comments) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint(fmt.Sprintf("评论 (%d)", len(r.Comments)), ansiBold, useColor))
		for _, c := range r.Comments {
			kindBadge := ""
			if c.Kind != "" && c.Kind != "note" {
				kindBadge = " [" + c.Kind + "]"
			}
			stateBadge := ""
			if c.State != "" {
				stateBadge = " @" + c.State
			}
			fmt.Fprintf(w, "  %s %s%s%s: %s\n", shortTime(c.At), c.Actor, kindBadge, stateBadge, c.Body)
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
