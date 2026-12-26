package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"workdeck.local/workdeck/internal/workspace"
)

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
	if len(res.Logs) > 0 {
		var parts []string
		for _, lf := range res.Logs {
			tag := "missing"
			if lf.Exists {
				tag = fmt.Sprintf("%.1fKB", float64(lf.SizeBytes)/1024.0)
				if lf.Legacy {
					tag += ",legacy-tmp"
				}
			}
			parts = append(parts, fmt.Sprintf("%s=%s(%s)", lf.Source, tag, lf.Path))
		}
		fmt.Fprintf(w, "日志：%s\n", strings.Join(parts, " · "))
	}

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

func renderLogsTable(w io.Writer, res workspace.LogsReport, useColor bool) error {
	fmt.Fprintf(w, "%s (source=%s · tail=%d · dir=%s)\n", paint("WorkDeck Daemon Logs", ansiBold, useColor), res.Source, res.Tail, res.LogsDir)
	for _, f := range res.Files {
		status := paint("missing", ansiDim, useColor)
		if f.Exists {
			status = fmt.Sprintf("%.1f KB · %s", float64(f.SizeBytes)/1024.0, f.ModifiedAt)
			if f.Legacy {
				status += " · " + paint("legacy-tmp", ansiYellow, useColor)
			}
		}
		fmt.Fprintf(w, "\n[%s] %s (%s)\n", f.Source, f.Path, status)
		if !f.Exists || len(f.Lines) == 0 {
			fmt.Fprintln(w, "  (暂无日志行)")
			continue
		}
		for _, ln := range f.Lines {
			fmt.Fprintf(w, "  %s\n", ln)
		}
	}
	return nil
}

func renderLogsMD(w io.Writer, res workspace.LogsReport) error {
	fmt.Fprintf(w, "# WorkDeck Logs (source:%s · tail:%d)\n- logs_dir: `%s`\n", res.Source, res.Tail, res.LogsDir)
	for _, f := range res.Files {
		fmt.Fprintf(w, "\n## %s (`%s` | exists:%v | legacy:%v | bytes:%d)\n", f.Source, f.Path, f.Exists, f.Legacy, f.SizeBytes)
		if !f.Exists || len(f.Lines) == 0 {
			fmt.Fprintln(w, "_no lines_")
			continue
		}
		fmt.Fprintln(w, "```text")
		for _, ln := range f.Lines {
			fmt.Fprintln(w, ln)
		}
		fmt.Fprintln(w, "```")
	}
	return nil
}

func renderStatsTable(w io.Writer, res workspace.WorkspaceStats, useColor bool) error {
	scope := "全部产品"
	if res.ProductFilter != "" {
		scope = res.ProductFilter
	}
	fmt.Fprintf(w, "%s · 近 %d 天 · %s\n", paint("WorkDeck Stats", ansiBold, useColor), res.WindowDays, scope)
	fmt.Fprintf(w, "存量：%d 条 (idea %d · todo %d · task %d · sched %d · notice %d · other %d)\n",
		res.Totals.All, res.Totals.Ideas, res.Totals.Todos, res.Totals.Tasks, res.Totals.Schedules, res.Totals.Notices, res.Totals.Other)
	fmt.Fprintf(w, "吞吐：新增 idea %d / todo %d / task %d · 完成 todo %d / task %d · 取消 %d\n",
		res.Throughput.CreatedIdeas, res.Throughput.CreatedTodos, res.Throughput.CreatedTasks,
		res.Throughput.CompletedTodos, res.Throughput.DoneTasks, res.Throughput.CanceledItems)
	fmt.Fprintf(w, "积压年龄：<7d %d · 7-13d %d · 14-29d %d · >=30d %d\n",
		res.BacklogAge.LT7d, res.BacklogAge.D7_13, res.BacklogAge.D14_29, res.BacklogAge.GE30d)
	fmt.Fprintf(w, "流转 P50：ready->doing %.2fh (n=%d) · doing->done %.2fh (n=%d)\n",
		res.CycleTime.ReadyToDoingP50Hours, res.CycleTime.ReadyToDoingSamples,
		res.CycleTime.DoingToDoneP50Hours, res.CycleTime.DoingToDoneSamples)
	fmt.Fprintf(w, "元数据卫生：开放 task 缺 product=%d · 开放 todo 缺 priority=%d",
		res.Metadata.MissingTaskProduct, res.Metadata.MissingTodoPriority)
	if len(res.Metadata.ProductCaseVariants) > 0 {
		fmt.Fprintf(w, " · 产品名大小写不一致=%s", strings.Join(res.Metadata.ProductCaseVariants, ", "))
	}
	fmt.Fprintln(w)
	if len(res.ByActor) > 0 {
		fmt.Fprintf(w, "\n%s\n", paint("[按 Agent 活跃统计]", ansiBold, useColor))
		rows := make([][]string, 0, len(res.ByActor))
		for _, a := range res.ByActor {
			rows = append(rows, []string{
				a.Actor,
				fmt.Sprintf("%d", a.Total),
				fmt.Sprintf("%d", a.Captures),
				fmt.Sprintf("%d", a.Claims),
				fmt.Sprintf("%d", a.Reports),
				fmt.Sprintf("%d", a.Accepts),
				fmt.Sprintf("%d", a.Updates),
			})
		}
		_ = writeTable(w, []string{"ACTOR", "TOTAL", "CAP", "CLAIM", "REPORT", "ACCEPT", "UPD"}, rows, useColor)
	}
	return nil
}

func renderStatsMD(w io.Writer, res workspace.WorkspaceStats) error {
	scope := "all"
	if res.ProductFilter != "" {
		scope = res.ProductFilter
	}
	fmt.Fprintf(w, "# WorkDeck Stats (%dd · product:%s)\n", res.WindowDays, scope)
	fmt.Fprintf(w, "- totals: all=%d (idea=%d, todo=%d, task=%d, sched=%d, notice=%d, other=%d)\n",
		res.Totals.All, res.Totals.Ideas, res.Totals.Todos, res.Totals.Tasks, res.Totals.Schedules, res.Totals.Notices, res.Totals.Other)
	fmt.Fprintf(w, "- throughput: +idea=%d +todo=%d +task=%d | done_todo=%d done_task=%d canceled=%d\n",
		res.Throughput.CreatedIdeas, res.Throughput.CreatedTodos, res.Throughput.CreatedTasks,
		res.Throughput.CompletedTodos, res.Throughput.DoneTasks, res.Throughput.CanceledItems)
	fmt.Fprintf(w, "- backlog_age: <7d=%d 7-13d=%d 14-29d=%d >=30d=%d\n",
		res.BacklogAge.LT7d, res.BacklogAge.D7_13, res.BacklogAge.D14_29, res.BacklogAge.GE30d)
	fmt.Fprintf(w, "- cycle_p50: ready->doing=%.2fh(n=%d) doing->done=%.2fh(n=%d)\n",
		res.CycleTime.ReadyToDoingP50Hours, res.CycleTime.ReadyToDoingSamples,
		res.CycleTime.DoingToDoneP50Hours, res.CycleTime.DoingToDoneSamples)
	fmt.Fprintf(w, "- metadata: missing_task_product=%d missing_todo_priority=%d case_variants=%s\n",
		res.Metadata.MissingTaskProduct, res.Metadata.MissingTodoPriority, dashIfEmpty(strings.Join(res.Metadata.ProductCaseVariants, ", ")))
	if len(res.ByActor) > 0 {
		fmt.Fprintln(w, "\n## By Actor")
		for _, a := range res.ByActor {
			fmt.Fprintf(w, "- `%s`: total=%d (cap=%d claim=%d report=%d accept=%d upd=%d)\n",
				a.Actor, a.Total, a.Captures, a.Claims, a.Reports, a.Accepts, a.Updates)
		}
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
