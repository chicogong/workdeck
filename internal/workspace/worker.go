package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const WorkerLaunchdLabel = "com.aimake.workdeck.workers"

// WorkerAgentStatus summarizes one roster agent's runtime switch, daily budget, and queue.
type WorkerAgentStatus struct {
	Name             string `json:"name"`
	Harness          string `json:"harness,omitempty"`
	SessionMode      string `json:"session_mode"`
	Model            string `json:"model,omitempty"`
	ReadOnly         bool   `json:"read_only,omitempty"`
	RosterStatus     string `json:"roster_status"`
	EffectiveStatus  string `json:"effective_status"`
	ResumeAt         string `json:"resume_at,omitempty"`
	RunsToday        int    `json:"runs_today"`
	MaxDaily         int    `json:"max_daily"`
	TimeoutSec       int    `json:"timeout_sec"`
	ActiveTasks      int    `json:"active_tasks"`
	ReadyCount       int    `json:"ready_count"`
	DeferredCount    int    `json:"deferred_count,omitempty"`
	NextTaskID       string `json:"next_task_id,omitempty"`
	NextTaskPriority string `json:"next_task_priority,omitempty"`
	NextTaskTitle    string `json:"next_task_title,omitempty"`
	NextDeferredID   string `json:"next_deferred_id,omitempty"`
	NextDeferredAt   string `json:"next_deferred_at,omitempty"`
}

// WorkerStatusResult provides a complete quota & dispatch overview for humans and Super Agents.
type WorkerStatusResult struct {
	Date         string              `json:"date"`
	GlobalPaused bool                `json:"global_paused"`
	StateDir     string              `json:"state_dir"`
	Daemon       DaemonStatus        `json:"daemon"`
	Agents       []WorkerAgentStatus `json:"agents"`
}

// WorkerRunResult records the outcome of one quota-guarded agent poll/run attempt.
type WorkerRunResult struct {
	Pending        *PendingClaim `json:"pending,omitempty"`
	Agent          string        `json:"agent"`
	Harness        string        `json:"harness,omitempty"`
	SessionMode    string        `json:"session_mode,omitempty"`
	Model          string        `json:"model,omitempty"`
	Status         string        `json:"status"` // paused | budget_reached | locked | idle | busy | dry_run | completed | failed | skipped
	TaskID         string        `json:"task_id,omitempty"`
	TaskTitle      string        `json:"task_title,omitempty"`
	TaskPriority   string        `json:"task_priority,omitempty"`
	RunsToday      int           `json:"runs_today"`
	MaxDaily       int           `json:"max_daily"`
	LogPath        string        `json:"log_path,omitempty"`
	CommandPreview []string      `json:"command_preview,omitempty"`
	ExitCode       int           `json:"exit_code,omitempty"`
	Note           string        `json:"note,omitempty"`
}

// WorkerSweepResult summarizes one sweep across all headless roster agents.
type WorkerSweepResult struct {
	Date         string            `json:"date"`
	GlobalPaused bool              `json:"global_paused"`
	DryRun       bool              `json:"dry_run"`
	Results      []WorkerRunResult `json:"results"`
}

func workerStateDir() string {
	if env := strings.TrimSpace(os.Getenv("WORKDECK_WORKER_STATE_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "workdeck-worker-state")
	}
	return filepath.Join(home, ".config", "workdeck")
}

func workerGlobalPausePath() string {
	return filepath.Join(workerStateDir(), "workers.paused")
}

func workerLocalPausePath(name string) string {
	return filepath.Join(workerStateDir(), "worker-"+safeSlug(name)+".paused")
}

func workerBudgetPath(name, dateStr string) string {
	return filepath.Join(workerStateDir(), fmt.Sprintf("worker-budget-%s-%s.count", safeSlug(name), dateStr))
}

func safeSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "agent"
	}
	return out
}

func isWorkerGlobalPaused() bool {
	_, err := os.Stat(workerGlobalPausePath())
	return err == nil
}

func isWorkerLocalPaused(name string) bool {
	_, err := os.Stat(workerLocalPausePath(name))
	return err == nil
}

func readWorkerBudget(name, dateStr string) int {
	b, err := os.ReadFile(workerBudgetPath(name, dateStr))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func incrementWorkerBudget(name, dateStr string) int {
	stDir := workerStateDir()
	_ = os.MkdirAll(stDir, 0700)
	cur := readWorkerBudget(name, dateStr) + 1
	_ = os.WriteFile(workerBudgetPath(name, dateStr), []byte(fmt.Sprintf("%d\n", cur)), 0600)
	return cur
}

func workerPauseAll() (map[string]any, error) {
	stDir := workerStateDir()
	if err := os.MkdirAll(stDir, 0700); err != nil {
		return nil, err
	}
	p := workerGlobalPausePath()
	if err := os.WriteFile(p, []byte(now()+"\n"), 0600); err != nil {
		return nil, err
	}
	return map[string]any{
		"global_paused": true,
		"path":          p,
		"message":       "已全局暂停所有 WorkDeck Worker（后续唤醒 0 Token 直接跳过）",
	}, nil
}

func workerResumeAll() (map[string]any, error) {
	p := workerGlobalPausePath()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return map[string]any{
		"global_paused": false,
		"path":          p,
		"message":       "已解除 WorkDeck Worker 全局暂停",
	}, nil
}

func workerDaemonPlistPath(custom string) (string, error) {
	if strings.TrimSpace(custom) != "" {
		return strings.TrimSpace(custom), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", WorkerLaunchdLabel+".plist"), nil
}

func workerLaunchctlLoaded() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	uid := strconv.Itoa(os.Getuid())
	return exec.Command("launchctl", "print", fmt.Sprintf("gui/%s/%s", uid, WorkerLaunchdLabel)).Run() == nil
}

// RenderWorkerLaunchdPlist renders a single unified macOS LaunchAgent running
// `workdeck worker sweep` across all active headless roster agents.
func RenderWorkerLaunchdPlist(binaryPath, dataDir, rootDir, logPath string, intervalSeconds int) string {
	if intervalSeconds < 120 {
		intervalSeconds = 1800
	}
	args := []string{
		binaryPath,
		"--dir", dataDir,
	}
	if strings.TrimSpace(rootDir) != "" {
		args = append(args, "--catalog-root", rootDir)
	}
	args = append(args, "worker", "sweep")

	home, _ := os.UserHomeDir()
	pathEnv := "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
	if home != "" {
		pathEnv += ":" + filepath.Join(home, ".local", "bin")
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n")
	b.WriteString("<dict>\n")
	fmt.Fprintf(&b, "  <key>Label</key>\n  <string>%s</string>\n", xmlEscape(WorkerLaunchdLabel))
	b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	for _, a := range args {
		fmt.Fprintf(&b, "    <string>%s</string>\n", xmlEscape(a))
	}
	b.WriteString("  </array>\n")
	b.WriteString("  <key>EnvironmentVariables</key>\n  <dict>\n")
	fmt.Fprintf(&b, "    <key>PATH</key>\n    <string>%s</string>\n", xmlEscape(pathEnv))
	b.WriteString("  </dict>\n")
	b.WriteString("  <key>RunAtLoad</key>\n  <false/>\n")
	fmt.Fprintf(&b, "  <key>StartInterval</key>\n  <integer>%d</integer>\n", intervalSeconds)
	if logPath != "" {
		fmt.Fprintf(&b, "  <key>StandardOutPath</key>\n  <string>%s</string>\n", xmlEscape(logPath))
		fmt.Fprintf(&b, "  <key>StandardErrorPath</key>\n  <string>%s</string>\n", xmlEscape(logPath))
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func workerInstallDaemon(dir, root string, in Input) (DaemonStatus, error) {
	interval := in.Interval
	if interval == 0 {
		interval = 1800
	}
	if interval < 120 {
		return DaemonStatus{}, errors.New("Worker 守护轮询间隔 --interval 不能小于 120 秒")
	}
	customPath := strings.TrimSpace(in.Path) != ""
	plistPath, err := workerDaemonPlistPath(in.Path)
	if err != nil {
		return DaemonStatus{}, err
	}
	binPath := resolveWorkdeckBinary()
	logDir := DefaultLogsDir()
	_ = os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, WorkerLaunchdLabel+".log")
	content := RenderWorkerLaunchdPlist(binPath, dir, root, logPath, interval)

	st := DaemonStatus{
		Platform:   runtime.GOOS,
		Label:      WorkerLaunchdLabel,
		PlistPath:  plistPath,
		Interval:   interval,
		BinaryPath: binPath,
		DataDir:    dir,
		LogPath:    logPath,
		DryRun:     in.DryRun,
	}
	if in.DryRun {
		st.PlistXML = content
		return st, nil
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
		return st, err
	}
	if err := atomicWrite(filepath.Dir(plistPath), filepath.Base(plistPath), []byte(content)); err != nil {
		return st, err
	}
	// Pre-create the persistent log file so `workdeck doctor` immediately recognizes
	// the migrated path even though RunAtLoad=false defers the first sweep.
	if f, ferr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY, 0600); ferr == nil {
		_ = f.Close()
	}
	st.Installed = true
	if runtime.GOOS == "darwin" && !customPath {
		uid := strconv.Itoa(os.Getuid())
		domain := "gui/" + uid
		_ = exec.Command("launchctl", "bootout", domain, plistPath).Run()
		if out, err := exec.Command("launchctl", "bootstrap", domain, plistPath).CombinedOutput(); err != nil {
			return st, fmt.Errorf("已写入 plist，但 launchctl bootstrap 失败: %s (%w)", strings.TrimSpace(string(out)), err)
		}
		st.Loaded = workerLaunchctlLoaded()
	}
	return st, nil
}

func workerUninstallDaemon(in Input) (DaemonStatus, error) {
	customPath := strings.TrimSpace(in.Path) != ""
	plistPath, err := workerDaemonPlistPath(in.Path)
	if err != nil {
		return DaemonStatus{}, err
	}
	if runtime.GOOS == "darwin" && !customPath {
		uid := strconv.Itoa(os.Getuid())
		_ = exec.Command("launchctl", "bootout", "gui/"+uid, plistPath).Run()
	}
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return DaemonStatus{}, err
	}
	return DaemonStatus{
		Platform:  runtime.GOOS,
		Label:     WorkerLaunchdLabel,
		PlistPath: plistPath,
		Installed: false,
		Loaded:    false,
	}, nil
}

func workerDaemonStatus(in Input) (DaemonStatus, error) {
	plistPath, err := workerDaemonPlistPath(in.Path)
	if err != nil {
		return DaemonStatus{}, err
	}
	_, statErr := os.Stat(plistPath)
	installed := statErr == nil
	logPath := ""
	if installed {
		logPath = plistConfiguredLogPath(plistPath)
	}
	return DaemonStatus{
		Platform:  runtime.GOOS,
		Label:     WorkerLaunchdLabel,
		PlistPath: plistPath,
		Installed: installed,
		Loaded:    installed && workerLaunchctlLoaded(),
		LogPath:   logPath,
	}, nil
}

func workerStatus(dir string, in Input) (WorkerStatusResult, error) {
	dateStr := time.Now().Format("2006-01-02")
	globalPaused := isWorkerGlobalPaused()
	daemonSt, _ := workerDaemonStatus(Input{})
	filterName := strings.TrimSpace(in.ID)
	if filterName == "" {
		filterName = strings.TrimSpace(in.Actor)
	}

	out, err := readOnlyStore(dir, func(s *Store) (any, error) {
		roster := s.rosterList(Input{Now: in.Now})
		items := make([]WorkerAgentStatus, 0, len(roster.Agents))
		for _, a := range roster.Agents {
			if filterName != "" && !strings.EqualFold(a.Name, filterName) {
				continue
			}
			eff := a.Status
			if globalPaused {
				eff = "paused(global)"
			} else if isWorkerLocalPaused(a.Name) {
				eff = "paused(local)"
			} else if a.Status == "paused" {
				eff = "paused(roster)"
			}
			q := s.queue(Input{Actor: a.Name, Idle: in.Idle, Now: in.Now, workerProfile: &a})
			dq := s.deferredQueue(Input{Actor: a.Name, Idle: in.Idle, Now: in.Now, workerProfile: &a})
			row := WorkerAgentStatus{
				Name:            a.Name,
				Harness:         a.Harness,
				SessionMode:     a.SessionMode,
				Model:           a.Model,
				ReadOnly:        a.ReadOnly,
				RosterStatus:    a.Status,
				EffectiveStatus: eff,
				ResumeAt:        a.ResumeAt,
				RunsToday:       readWorkerBudget(a.Name, dateStr),
				MaxDaily:        a.MaxDaily,
				TimeoutSec:      a.TimeoutSec,
				ActiveTasks:     a.ActiveTasks,
				ReadyCount:      len(q),
				DeferredCount:   len(dq),
			}
			if len(q) > 0 {
				row.NextTaskID = q[0].ID
				row.NextTaskPriority = q[0].Priority
				row.NextTaskTitle = q[0].Title
			}
			if len(dq) > 0 {
				row.NextDeferredID = dq[0].ID
				row.NextDeferredAt = dq[0].StartAfter
			}
			items = append(items, row)
		}
		return WorkerStatusResult{
			Date:         dateStr,
			GlobalPaused: globalPaused,
			StateDir:     workerStateDir(),
			Daemon:       daemonSt,
			Agents:       items,
		}, nil
	})
	if err != nil {
		return WorkerStatusResult{}, err
	}
	return out.(WorkerStatusResult), nil
}

func buildWorkerPrompt(actor, dataDir, root string, readOnly bool, task Record, upstream []UpstreamSummary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are worker `%s` executing a task claimed from WorkDeck (`%s`).\n", actor, dataDir)
	b.WriteString("Be token-efficient and direct: execute the exact requested scope cleanly without unnecessary exploration.\n\n")
	fmt.Fprintf(&b, "## Claimed Task: %s\n", task.ID)
	fmt.Fprintf(&b, "- Title: %s\n", task.Title)
	fmt.Fprintf(&b, "- Priority: %s\n", task.Priority)
	if task.Product != "" {
		fmt.Fprintf(&b, "- Product: %s\n", task.Product)
	}
	b.WriteString("\n## Description\n")
	b.WriteString(strings.TrimSpace(task.Body) + "\n\n## Acceptance Criteria\n")
	for i, c := range task.Checks {
		mark := " "
		if c.Done {
			mark = "x"
		}
		fmt.Fprintf(&b, "%d. [%s] %s\n", i+1, mark, c.Text)
	}
	if len(upstream) > 0 {
		b.WriteString("\n## Upstream Completed Dependencies\n")
		for _, u := range upstream {
			fmt.Fprintf(&b, "- %s: %s — %s\n", u.ID, u.Title, u.Report)
		}
	}
	b.WriteString("\n## Mandatory Engineering & Compliance Rules\n")
	if readOnly {
		b.WriteString("1. Keep product repositories read-only. You may run tests using temporary caches and MUST update only your claimed task via WorkDeck CLI. Never accept your own delivery.\n")
	} else {
		fmt.Fprintf(&b, "1. Follow `%s/AGENTS.md`. Always work in a clean isolated `git worktree` under `/tmp/<repo>-<slug>` branched from latest `origin/main` (NEVER edit dirty main checkouts; NEVER force-push main).\n", root)
	}
	fmt.Fprintf(&b, "2. After verifying each criterion, run: `workdeck --dir %s check %s --index <N> --actor %s`.\n", dataDir, task.ID, actor)
	fmt.Fprintf(&b, "3. Submit final delivery via: `workdeck --dir %s report %s --actor %s --note \"<summary>\" --evidence \"<commands/outputs>\" --steps \"<how to verify>\"`.\n", dataDir, task.ID, actor)
	fmt.Fprintf(&b, "4. If blocked on credentials, 2FA/Passkey, external account publishing, or a human product decision, immediately run: `workdeck --dir %s block %s --actor %s --need-decision --note \"<decision & options>\"` and stop.\n", dataDir, task.ID, actor)
	return b.String()
}

func resolveHarnessCommand(agent RosterAgentView, interactive bool, root, dataDir, taskID, prompt string, timeoutSec int) (bin string, args []string, useStdin bool, err error) {
	switch agent.Harness {
	case "agy":
		bin = lookupBinary("agy", filepath.Join(userHomeOrEmpty(), ".local/bin/agy"))
		if interactive {
			if agent.Effort != "" {
				args = append(args, "--effort", agent.Effort)
			}
			if agent.Model != "" {
				args = append(args, "--model", agent.Model)
			}
			args = append(args, "-i", prompt)
		} else {
			args = append(args, "--mode", "auto", "--output-format", "text", "--print-timeout", fmt.Sprintf("%ds", timeoutSec))
			if agent.Effort != "" {
				args = append(args, "--effort", agent.Effort)
			}
			if agent.Model != "" {
				args = append(args, "--model", agent.Model)
			}
			args = append(args, "-p", prompt)
		}
		return bin, args, false, nil
	case "codex":
		bin = lookupBinary("codex", "/opt/homebrew/bin/codex")
		if interactive {
			args = append(args, "-C", root)
			if agent.Model != "" {
				args = append(args, "-m", agent.Model)
			}
			args = append(args, prompt)
			return bin, args, false, nil
		}
		args = append(args, "exec", "--ephemeral", "--skip-git-repo-check", "-s", "workspace-write", "--add-dir", dataDir, "-C", root)
		if agent.Model != "" {
			args = append(args, "-m", agent.Model)
		}
		args = append(args, "-")
		return bin, args, true, nil
	case "claude":
		bin = lookupBinary("claude", "")
		if !interactive {
			args = append(args, "-p", prompt)
			if agent.Model != "" {
				args = append(args, "--model", agent.Model)
			}
		} else {
			if agent.Model != "" {
				args = append(args, "--model", agent.Model)
			}
			args = append(args, prompt)
		}
		return bin, args, false, nil
	case "opencode":
		bin = lookupBinary("opencode", "/opt/homebrew/bin/opencode")
		if interactive {
			if agent.Model != "" {
				args = append(args, "-m", agent.Model)
			}
			args = append(args, "--prompt", prompt, root)
		} else {
			args = append(args, "run")
			if agent.Model != "" {
				args = append(args, "-m", agent.Model)
			}
			args = append(args, prompt)
		}
		return bin, args, false, nil
	case "gemini":
		bin = lookupBinary("gemini", "")
		if agent.Model != "" {
			args = append(args, "-m", agent.Model)
		}
		if interactive {
			args = append(args, "-i", prompt)
		} else {
			args = append(args, "-p", prompt)
		}
		return bin, args, false, nil
	case "cursor", "grok-build":
		bin = lookupBinary("agent", filepath.Join(userHomeOrEmpty(), ".local/bin/agent"))
		if bin == "agent" {
			if _, e := exec.LookPath("agent"); e != nil {
				bin = lookupBinary("cursor-agent", filepath.Join(userHomeOrEmpty(), ".local/bin/cursor-agent"))
			}
		}
		if agent.ReadOnly {
			args = append(args, "--mode", "plan")
		}
		if agent.Model != "" {
			args = append(args, "--model", agent.Model)
		}
		if interactive {
			args = append(args, prompt)
		} else {
			args = append(args, "-p", prompt)
		}
		return bin, args, false, nil
	case "custom":
		if len(agent.Command) == 0 {
			return "", nil, false, errors.New("harness=custom 缺少 command 模板")
		}
		rep := strings.NewReplacer(
			"{prompt}", prompt,
			"{root}", root,
			"{dir}", dataDir,
			"{task_id}", taskID,
			"{agent}", agent.Name,
		)
		bin = rep.Replace(agent.Command[0])
		for _, tok := range agent.Command[1:] {
			args = append(args, rep.Replace(tok))
		}
		return bin, args, false, nil
	default:
		return "", nil, false, fmt.Errorf("未配置受支持的 harness：%q", agent.Harness)
	}
}

func userHomeOrEmpty() string {
	h, _ := os.UserHomeDir()
	return h
}

func lookupBinary(name, fallback string) string {
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}
	if fallback != "" {
		if _, err := os.Stat(fallback); err == nil {
			return fallback
		}
	}
	return name
}

func tryWorkerLock(name string) (*os.File, bool) {
	stDir := workerStateDir()
	_ = os.MkdirAll(stDir, 0700)
	lockPath := filepath.Join(stDir, "worker-"+safeSlug(name)+".lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return f, true
}

func workerRun(dir, root string, in Input, sweepMode bool) (WorkerRunResult, error) {
	target := strings.TrimSpace(in.ID)
	if target == "" {
		target = strings.TrimSpace(in.Actor)
	}
	if target == "" {
		return WorkerRunResult{}, errors.New("请指定要运行的 Agent 名称（如 workdeck worker run agy）")
	}
	dateStr := time.Now().Format("2006-01-02")

	// Load agent profile from roster; auto-resume if a timed cooldown has expired.
	ref := refTimeOrNow(in.Now)
	var needsAutoResume bool
	profAny, err := readOnlyStore(dir, func(s *Store) (any, error) {
		active, ready := s.agentLoads()
		if rec, ok := s.findAgentRecord(target); ok {
			if isAgentCooldownExpired(rec, ref) {
				needsAutoResume = true
			}
			return s.rosterViewFromRecord(rec, active, ready, ref), nil
		}
		lower := strings.ToLower(target)
		h := ""
		if strings.Contains("agy codex claude opencode gemini cursor grok-build", lower) {
			h = lower
		}
		return RosterAgentView{
			Name:        target,
			Harness:     h,
			SessionMode: "interactive",
			Status:      "active",
			MaxDaily:    2,
			TimeoutSec:  300,
		}, nil
	})
	if err != nil {
		return WorkerRunResult{}, err
	}
	if needsAutoResume && !in.DryRun {
		_, resumeErr := withStore(dir, func(s *Store) (any, error) {
			if rec, ok := s.findAgentRecord(target); ok && isAgentCooldownExpired(rec, ref) {
				rec.AgentStatus = "active"
				rec.AgentResumeAt = ""
				rec.log("scheduler", "roster.auto-resume", "冷却窗口到期自动恢复")
				return rec, s.save(rec)
			}
			return nil, errors.New("执行者冷却状态已变化，等待下一轮")
		})
		if resumeErr != nil {
			return WorkerRunResult{Status: "failed", Agent: target}, resumeErr
		}
	}
	agent := profAny.(RosterAgentView)
	if in.AgentModelSet || strings.TrimSpace(in.AgentModel) != "" {
		agent.Model = strings.TrimSpace(in.AgentModel)
	}
	if strings.TrimSpace(in.AgentEffort) != "" {
		agent.Effort = strings.TrimSpace(in.AgentEffort)
	}
	if in.AgentMaxDailySet {
		agent.MaxDaily = in.AgentMaxDaily
	}
	if in.AgentTimeoutSet {
		agent.TimeoutSec = in.AgentTimeoutSec
	}
	if agent.TimeoutSec < 30 {
		agent.TimeoutSec = 300
	}
	if in.Interactive {
		agent.SessionMode = "interactive"
	}

	used := readWorkerBudget(agent.Name, dateStr)
	res := WorkerRunResult{
		Agent:       agent.Name,
		Harness:     agent.Harness,
		SessionMode: agent.SessionMode,
		Model:       agent.Model,
		RunsToday:   used,
		MaxDaily:    agent.MaxDaily,
	}

	if agent.Harness == "" {
		return res, fmt.Errorf("Agent %q 未配置 harness；请先运行 `workdeck roster set %s --harness ...`", agent.Name, agent.Name)
	}
	if sweepMode && agent.SessionMode != "headless" {
		res.Status = "skipped"
		res.Note = "interactive/acp 会话不参与后台静默扫描"
		return res, nil
	}

	if in.DryRun {
		qAny, err := readOnlyStore(dir, func(s *Store) (any, error) {
			return s.queue(Input{Actor: agent.Name, Idle: in.Idle, Now: in.Now, workerProfile: &agent}), nil
		})
		if err != nil {
			return res, err
		}
		q := qAny.([]Record)
		res.Status = "dry_run"
		if len(q) == 0 {
			res.Note = "队列为空（0 Token）"
			return res, nil
		}
		res.TaskID = q[0].ID
		res.TaskTitle = q[0].Title
		res.TaskPriority = q[0].Priority
		previewRoot := root
		if agent.Harness == "codex" && agent.SessionMode == "headless" {
			previewRoot = "<temporary-scratch>"
			if !agent.ReadOnly {
				previewRoot = "<isolated-git-worktree>"
			}
		}
		bin, args, _, cerr := resolveHarnessCommand(agent, agent.SessionMode == "interactive", previewRoot, dir, q[0].ID, "<prompt>", agent.TimeoutSec)
		if cerr == nil {
			res.CommandPreview = append([]string{bin}, args...)
		}
		if isWorkerGlobalPaused() || isWorkerLocalPaused(agent.Name) || agent.Status == "paused" {
			res.Note = "当前处于 paused 暂停状态（实际运行将 0 Token 跳过）"
		} else if agent.MaxDaily > 0 && used >= agent.MaxDaily {
			res.Note = fmt.Sprintf("今日额度已达上限 %d/%d（实际运行将 0 Token 跳过）", used, agent.MaxDaily)
		} else {
			res.Note = fmt.Sprintf("可领取 %d 条 ready 任务", len(q))
		}
		return res, nil
	}

	// Gate 1: Pause check (<1ms, 0 tokens).
	if isWorkerGlobalPaused() {
		res.Status = "paused"
		res.Note = "全局暂停生效（0 Token）"
		return res, nil
	}
	if agent.Status == "paused" || isWorkerLocalPaused(agent.Name) {
		res.Status = "paused"
		res.Note = "该 Agent 已暂停（0 Token）"
		return res, nil
	}

	// Gate 2: Daily budget cap (<1ms, 0 tokens).
	if agent.MaxDaily > 0 && used >= agent.MaxDaily {
		res.Status = "budget_reached"
		res.Note = fmt.Sprintf("已达每日上限 %d/%d（0 Token）", used, agent.MaxDaily)
		return res, nil
	}

	// Gate 3: Non-blocking per-agent lock.
	lockFile, locked := tryWorkerLock(agent.Name)
	if !locked {
		res.Status = "locked"
		res.Note = "该 Agent 正在执行上一条任务，跳过本轮（0 Token）"
		return res, nil
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	// Gate 4: Atomic pure-Go `workdeck poll` (~15ms, 0 tokens when idle/busy).
	pollAny, err := coordinate(dir, Input{Action: "poll", workerProfile: &agent, Actor: agent.Name, Idle: in.Idle, Now: in.Now, HostTag: in.HostTag})
	if err != nil {
		return res, err
	}
	if pending, ok := pollAny.(PendingClaim); ok {
		res.Status = pending.Status
		res.Pending = &pending
		res.Note = pending.Message
		return res, nil
	}
	b, _ := json.Marshal(pollAny)
	var polled struct {
		Status   string            `json:"status"`
		Task     *Record           `json:"task,omitempty"`
		Upstream []UpstreamSummary `json:"upstream,omitempty"`
	}
	_ = json.Unmarshal(b, &polled)

	if polled.Status != "claimed" || polled.Task == nil {
		res.Status = polled.Status
		if res.Status == "" {
			res.Status = "idle"
		}
		res.Note = "无新领单（0 Token）"
		return res, nil
	}

	task := *polled.Task
	interactive := agent.SessionMode == "interactive"
	if !interactive && !agent.ReadOnly && !task.NeedsVerify {
		_, err := withStore(dir, func(s *Store) (any, error) {
			r, ok := s.Records[task.ID]
			if !ok {
				return nil, nil
			}
			if !r.NeedsVerify {
				r.NeedsVerify = true
				r.log("worker", "update", "后台写代码派工自动开启独立验收（verify）")
				if saveErr := s.save(r); saveErr != nil {
					return nil, saveErr
				}
				task = r
			}
			return r, nil
		})
		if err != nil {
			res.Status = "failed"
			res.Note = err.Error()
			return res, err
		}
	}
	res.TaskID = task.ID
	res.TaskTitle = task.Title
	res.TaskPriority = task.Priority
	res.RunsToday = incrementWorkerBudget(agent.Name, dateStr)

	workRoot := strings.TrimSpace(root)
	if workRoot == "" {
		workRoot = filepath.Dir(dir)
	}
	prompt := buildWorkerPrompt(agent.Name, dir, workRoot, agent.ReadOnly, task, polled.Upstream)
	if agent.Harness == "codex" && agent.SessionMode == "headless" {
		// Never grant workspace-write to the whole catalog. Use disposable scratch
		// for Go caches and use explicit absolute paths to inspect the product.
		scratch, err := os.MkdirTemp("", "workdeck-codex-")
		if err != nil {
			res.Status = "failed"
			return res, err
		}
		defer os.RemoveAll(scratch)
		prompt += fmt.Sprintf("\nCatalog root: %s. Use absolute paths. Scratch: %s. For Go tests set GOCACHE=%s/go-cache TMPDIR=%s. Use the installed workdeck CLI for check and report.\n", workRoot, scratch, scratch, scratch)
		workRoot = scratch
		if !agent.ReadOnly {
			tree, prepErr := prepareCodexCoding(dir, task, agent.Name)
			if prepErr != nil {
				res.Status = "failed"
				res.Note = "未启动编码，请检查本机仓库配置和任务记录"
				return res, fmt.Errorf("%s: %w", res.Note, prepErr)
			}
			workRoot = tree
			prompt += fmt.Sprintf("The scheduler already fetched origin/main and created your isolated git worktree at %s. Edit only this worktree. Do not create another worktree, stage, commit, push, merge, publish, install, or self-accept. Leave all changes here. Include path, branch, base SHA, changed files and test results in report.\n", tree)
		}
	}
	bin, args, useStdin, err := resolveHarnessCommand(agent, interactive, workRoot, dir, task.ID, prompt, agent.TimeoutSec)
	if err != nil {
		res.Status = "failed"
		res.Note = err.Error()
		return res, err
	}

	if interactive {
		cmd := exec.Command(bin, args...)
		cmd.Dir = workRoot
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		runErr := cmd.Run()
		if runErr != nil {
			res.Status = "failed"
			res.ExitCode = exitCodeFromErr(runErr)
			res.Note = fmt.Sprintf("交互式会话退出码 %d", res.ExitCode)
			return res, runErr
		}
		return verifyWorkerDelivery(dir, task, res)
	}

	logDir := filepath.Join(os.TempDir(), "workdeck-workers")
	_ = os.MkdirAll(logDir, 0700)
	logPath := filepath.Join(logDir, fmt.Sprintf("%s-%s-%s.log", safeSlug(agent.Name), task.ID, time.Now().Format("20060102-150405")))
	res.LogPath = logPath

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(agent.TimeoutSec)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = workRoot
	if useStdin {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf
	runErr := cmd.Run()
	_ = os.WriteFile(logPath, outBuf.Bytes(), 0600)

	if runErr != nil {
		res.Status = "failed"
		res.ExitCode = exitCodeFromErr(runErr)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			res.Note = fmt.Sprintf("执行超时（>%ds），日志：%s", agent.TimeoutSec, logPath)
		} else {
			res.Note = fmt.Sprintf("执行退出码 %d，日志：%s", res.ExitCode, logPath)
		}
		_, _ = withStore(dir, func(s *Store) (any, error) {
			return s.run(Input{Action: "progress", ID: task.ID, Actor: agent.Name, Note: res.Note})
		})
		return res, nil
	}
	return verifyWorkerDelivery(dir, task, res)
}

func exitCodeFromErr(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func workerSweep(dir, root string, in Input) (WorkerSweepResult, error) {
	dateStr := time.Now().Format("2006-01-02")
	globalPaused := isWorkerGlobalPaused()
	out := WorkerSweepResult{
		Date:         dateStr,
		GlobalPaused: globalPaused,
		DryRun:       in.DryRun,
		Results:      []WorkerRunResult{},
	}
	if globalPaused && !in.DryRun {
		return out, nil
	}

	rosterAny, err := readOnlyStore(dir, func(s *Store) (any, error) {
		return s.rosterList(Input{Now: in.Now}), nil
	})
	if err != nil {
		return out, err
	}
	roster := rosterAny.(RosterListResult)
	for _, a := range roster.Agents {
		if a.SessionMode != "headless" || a.Harness == "" {
			continue
		}
		sub := in
		sub.ID = a.Name
		sub.Actor = a.Name
		r, rerr := workerRun(dir, root, sub, true)
		if rerr != nil {
			r.Status = "failed"
			r.Note = rerr.Error()
		}
		out.Results = append(out.Results, r)
	}
	return out, nil
}

// Only explicitly assigned, approved work may enter unattended Codex runs.
// Filter inside the same store lock used for claiming, not just in dry-run.
func workerAllows(a *RosterAgentView, r Record) bool {
	if a == nil || a.Harness != "codex" || a.SessionMode != "headless" {
		return true
	}
	return r.Assignee == a.Name && (!r.NeedsPlan || r.Approved) &&
		(len(a.Products) == 0 || slices.ContainsFunc(a.Products, func(p string) bool { return strings.EqualFold(p, r.Product) })) &&
		(len(a.Priorities) == 0 || slices.Contains(a.Priorities, r.Priority))
}

func verifyWorkerDelivery(dir string, claimed Record, res WorkerRunResult) (WorkerRunResult, error) {
	res.Status = "missing_report"
	_, err := readOnlyStore(dir, func(s *Store) (any, error) {
		r, ok := s.Records[claimed.ID]
		if !ok {
			return nil, fmt.Errorf("找不到已领取任务 %s", claimed.ID)
		}
		switch {
		case (r.State == "verify" || r.State == "done") && r.SupersededBy == "" &&
			r.ReportBy == res.Agent && r.DeliveryRevision > claimed.Revision &&
			r.Report != "" && r.Evidence != "" && r.Steps != "":
			res.Status = "completed"
			res.Note = "已核实本轮交付，任务状态 " + r.State
		case r.State == "blocked" || r.State == "review":
			res.Status = r.State
			res.Note = "等待处理，任务状态 " + r.State
		default:
			res.Note = "进程已退出，未核实本轮交付，请检查任务 " + r.ID + "（" + r.State + "）"
		}
		return nil, nil
	})
	if err != nil {
		res.Status = "failed"
		res.Note = err.Error()
	}
	return res, err
}
