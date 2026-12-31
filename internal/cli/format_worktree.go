package cli

import (
	"fmt"
	"io"
	"strings"

	"workdeck.local/workdeck/internal/workspace"
)

func renderWorktreeStatusTable(w io.Writer, res workspace.WorktreeStatusReport, useColor bool) error {
	fmt.Fprintf(w, "%s · total=%d · behind=%d · overlap=%d · prunable=%d\n",
		paint("WorkDeck Worktrees", ansiBold, useColor),
		res.Total, res.BehindCount, res.OverlapCount, res.PrunableCount)
	if len(res.Worktrees) == 0 {
		fmt.Fprintln(w, "当前无活跃链接 worktree。")
		return nil
	}
	headers := []string{"REPO", "BRANCH", "TASK", "STATE", "SYNC", "FILES", "WARN/PRUNE"}
	rows := make([][]string, 0, len(res.Worktrees))
	for _, wt := range res.Worktrees {
		syncStr := fmt.Sprintf("+%d/-%d", wt.AheadMain, wt.BehindMain)
		if wt.BehindMain > 0 {
			syncStr = paint(syncStr, ansiYellow, useColor)
		}
		filesStr := fmt.Sprintf("%d", len(wt.ChangedFiles))
		if wt.Dirty {
			filesStr += "*"
		}
		var flags []string
		if len(wt.FileOverlaps) > 0 {
			flags = append(flags, paint(fmt.Sprintf("overlap:%d", len(wt.FileOverlaps)), ansiRed, useColor))
		}
		if wt.Prunable {
			flags = append(flags, paint("prune:"+wt.PruneReason, ansiGreen, useColor))
		} else if wt.Stale {
			flags = append(flags, paint("stale", ansiYellow, useColor))
		}
		rows = append(rows, []string{
			wt.Repo,
			truncateDisplay(dashIfEmpty(wt.Branch), 30),
			dashIfEmpty(wt.TaskID),
			dashIfEmpty(wt.TaskState),
			syncStr,
			filesStr,
			dashIfEmpty(strings.Join(flags, ",")),
		})
	}
	return writeTable(w, headers, rows, useColor)
}

func renderWorktreeStatusMD(w io.Writer, res workspace.WorktreeStatusReport) error {
	fmt.Fprintf(w, "# Worktrees (%d) · behind:%d · overlap:%d · prunable:%d\n",
		res.Total, res.BehindCount, res.OverlapCount, res.PrunableCount)
	for _, wt := range res.Worktrees {
		dirty := ""
		if wt.Dirty {
			dirty = " dirty"
		}
		extra := ""
		if len(wt.FileOverlaps) > 0 {
			extra += fmt.Sprintf(" overlaps=%d", len(wt.FileOverlaps))
		}
		if wt.Prunable {
			extra += fmt.Sprintf(" prunable=%s", wt.PruneReason)
		}
		fmt.Fprintf(w, "- `%s` `%s` [%s|%s] +%d/-%d files=%d%s%s (%s)\n",
			wt.Repo, dashIfEmpty(wt.Branch), dashIfEmpty(wt.TaskID), dashIfEmpty(wt.TaskState),
			wt.AheadMain, wt.BehindMain, len(wt.ChangedFiles), dirty, extra, wt.Path)
	}
	return nil
}

func renderWorktreePruneTable(w io.Writer, res workspace.WorktreePruneReport, useColor bool) error {
	mode := "已清理"
	if res.DryRun {
		mode = "预演（dry-run）"
	}
	fmt.Fprintf(w, "%s · %s · removed=%d · skipped=%d\n",
		paint("WorkDeck Worktree Prune", ansiBold, useColor), mode, len(res.Removed), len(res.Skipped))
	for _, item := range res.Removed {
		fmt.Fprintf(w, "  %s [%s] %s (%s) — %s\n",
			paint("✓", ansiGreen, useColor), item.Repo, item.Path, dashIfEmpty(item.Branch), item.Reason)
	}
	for _, item := range res.Skipped {
		fmt.Fprintf(w, "  %s [%s] %s (%s) — %s\n",
			paint("-", ansiDim, useColor), item.Repo, item.Path, dashIfEmpty(item.Branch), item.Reason)
	}
	return nil
}

func renderWorktreePruneMD(w io.Writer, res workspace.WorktreePruneReport) error {
	fmt.Fprintf(w, "# Worktree Prune (dry_run:%v) · removed:%d · skipped:%d\n",
		res.DryRun, len(res.Removed), len(res.Skipped))
	for _, item := range res.Removed {
		fmt.Fprintf(w, "- removed `%s` `%s` (%s): %s\n", item.Repo, item.Path, dashIfEmpty(item.Branch), item.Reason)
	}
	for _, item := range res.Skipped {
		fmt.Fprintf(w, "- skipped `%s` `%s` (%s): %s\n", item.Repo, item.Path, dashIfEmpty(item.Branch), item.Reason)
	}
	return nil
}
