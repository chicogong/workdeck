package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	workdeck "workdeck.local/workdeck"
)

// HarnessProbe describes whether an official native agent CLI is installed locally.
type HarnessProbe struct {
	Harness   string `json:"harness"`
	Binary    string `json:"binary,omitempty"`
	Installed bool   `json:"installed"`
	Optional  bool   `json:"optional,omitempty"`
	RoleHint  string `json:"role_hint"`
}

// DoctorReport is a strictly read-only multi-pillar health check for WorkDeck users & Super Agents.
type DoctorReport struct {
	Healthy         bool               `json:"healthy"`
	Workspace       string             `json:"workspace"`
	Root            string             `json:"root"`
	Version         string             `json:"version"`
	Git             GitSyncStatus      `json:"git"`
	Harnesses       []HarnessProbe     `json:"harnesses"`
	InstalledCount  int                `json:"installed_harnesses"`
	RosterCount     int                `json:"roster_count"`
	WorkerStatus    WorkerStatusResult `json:"workers"`
	TickDaemon      DaemonStatus       `json:"tick_daemon"`
	Memory          MemoryDoctorResult `json:"memory"`
	Skills          []SkillState       `json:"skills"`
	Logs            []LogFileSummary   `json:"logs,omitempty"`
	LegacyMacNotify bool               `json:"legacy_macos_notifier_enabled"`
	Warnings        []string           `json:"warnings"`
	Recommendations []string           `json:"recommendations"`
}

// SetupActionItem records one planned or executed Dual-Session onboarding step.
type SetupActionItem struct {
	Kind    string `json:"kind"` // roster | skill | daemon
	Target  string `json:"target"`
	Status  string `json:"status"` // planned | applied | skipped | failed
	Summary string `json:"summary"`
}

// SetupReport summarizes a `workdeck setup` dry-run or applied Dual-Session bootstrap.
type SetupReport struct {
	Applied       bool              `json:"applied"`
	WithDaemons   bool              `json:"with_daemons"`
	Workspace     string            `json:"workspace"`
	Root          string            `json:"root"`
	Harnesses     []HarnessProbe    `json:"harnesses"`
	Actions       []SetupActionItem `json:"actions"`
	StarterPrompt string            `json:"starter_prompt"`
}

func probeLocalHarnesses() []HarnessProbe {
	home := userHomeOrEmpty()
	type spec struct {
		harness   string
		bins      []string
		fallbacks []string
		optional  bool
		hint      string
	}
	specs := []spec{
		{
			harness:   "codex",
			bins:      []string{"codex"},
			fallbacks: []string{"/opt/homebrew/bin/codex"},
			hint:      "Browser / Computer Use / E2E / 交互式开发（支持 5h 额度窗口轮换）",
		},
		{
			harness:   "grok-build",
			bins:      []string{"agent", "cursor-agent"},
			fallbacks: []string{filepath.Join(home, ".local/bin/agent"), filepath.Join(home, ".local/bin/cursor-agent")},
			hint:      "主力代码开发与跨文件重构（Cursor / Grok Build）",
		},
		{
			harness:   "agy",
			bins:      []string{"agy"},
			fallbacks: []string{filepath.Join(home, ".local/bin/agy")},
			hint:      "轻量低额只读巡检与记忆体检（推荐 gemini-4-hydrogen-low）",
		},
		{
			harness:   "opencode",
			bins:      []string{"opencode"},
			fallbacks: []string{"/opt/homebrew/bin/opencode"},
			hint:      "开源免费模型通用 Worker（零订阅消耗）",
		},
		{
			harness: "claude",
			bins:    []string{"claude"},
			hint:    "架构评审与代码开发（推荐自有 API Key / 兼容端点）",
		},
		{
			harness:  "gemini",
			bins:     []string{"gemini"},
			optional: true,
			hint:     "可选兼容（推荐 agy 或 API Key）",
		},
	}

	out := make([]HarnessProbe, 0, len(specs))
	for _, sp := range specs {
		found := ""
		for _, b := range sp.bins {
			if p, err := exec.LookPath(b); err == nil && p != "" {
				found = p
				break
			}
		}
		if found == "" {
			for _, fb := range sp.fallbacks {
				if fb != "" {
					if st, err := os.Stat(fb); err == nil && !st.IsDir() {
						found = fb
						break
					}
				}
			}
		}
		out = append(out, HarnessProbe{
			Harness:   sp.harness,
			Binary:    found,
			Installed: found != "",
			Optional:  sp.optional,
			RoleHint:  sp.hint,
		})
	}
	return out
}

func runDoctor(dir, root string) (DoctorReport, error) {
	if root == "" {
		root = filepath.Dir(dir)
	}
	harnesses := probeLocalHarnesses()
	installed := 0
	for _, h := range harnesses {
		if h.Installed {
			installed++
		}
	}
	workerSt, err := workerStatus(dir, Input{})
	if err != nil {
		return DoctorReport{}, err
	}
	tickSt, _ := scheduleDaemonStatus(Input{})
	memDoc, err := memoryDoctor(dir, root)
	if err != nil {
		return DoctorReport{}, err
	}
	skills := skillStatusWithRoot(dir, root)
	gitSt := gitSyncStatus(dir)

	legacyMac := false
	if cfg, _, exists, cerr := loadNotifierConfig(); cerr == nil && exists {
		for _, ch := range cfg.Channels {
			if ch.Enabled && strings.EqualFold(strings.TrimSpace(ch.Type), "macos") {
				legacyMac = true
				break
			}
		}
	}

	warnings := []string{}
	recs := []string{}
	if installed == 0 {
		warnings = append(warnings, "本机未检测到常见 AI CLI（codex / agent / agy / opencode / claude）")
		recs = append(recs, "安装至少 1 个本地 AI CLI，或使用 `workdeck roster set <name> --harness custom --command ...` 接入自定义工具")
	}
	if len(workerSt.Agents) == 0 {
		warnings = append(warnings, "尚未在 WorkDeck 名册中登记任何 Agent 角色画像")
		recs = append(recs, "运行 `workdeck setup --apply` 自动按本机已安装工具生成「主会话 + 通用 Worker」起步名册")
	}
	if !memDoc.Healthy {
		warnings = append(warnings, fmt.Sprintf("记忆工作台发现 %d 条异常指针（broken=%d）", memDoc.Summary.IssueCount, memDoc.Summary.BrokenLinks))
		recs = append(recs, "运行 `workdeck memory doctor` 查看失效指针并修正 links.yaml")
	}
	outdatedSkills := 0
	for _, sk := range skills {
		if !sk.Matches {
			outdatedSkills++
		}
	}
	if outdatedSkills > 0 {
		warnings = append(warnings, fmt.Sprintf("有 %d 个随包 Skill 未安装或版本落后于当前二进制", outdatedSkills))
		recs = append(recs, "运行 `workdeck setup --apply` 一键同步随包 Skills（workspace-coordinator / workspace-worker / workspace-memory）")
	}
	if runtime.GOOS == "darwin" && !tickSt.Loaded {
		warnings = append(warnings, "macOS 周期任务与静默同步守护（com.aimake.workdeck.tick）未加载")
		recs = append(recs, "运行 `workdeck schedule install-daemon --interval 900 --with-sync` 启用单一静默心跳")
	}
	if legacyMac {
		warnings = append(warnings, "notifiers.yaml 中仍启用了旧版 osascript macos 通道，建议改由 WorkDeck.app 原生通知接管")
		recs = append(recs, "将 ~/.config/workdeck/notifiers.yaml 中 type: macos 改为 enabled: false")
	}
	logs := []LogFileSummary{
		inspectDaemonLog("tick", 0, false),
		inspectDaemonLog("workers", 0, false),
	}
	for _, lf := range logs {
		if lf.Exists && lf.Legacy {
			warnings = append(warnings, fmt.Sprintf("守护进程 %s 日志仍在易失临时目录：%s", lf.Source, lf.Path))
			if lf.Source == "tick" {
				recs = append(recs, "重跑 `workdeck schedule install-daemon --interval 900 --with-sync` 迁移日志至 ~/Library/Logs/WorkDeck/")
			} else {
				recs = append(recs, "重跑 `workdeck worker install-daemon --interval 1800` 迁移日志至 ~/Library/Logs/WorkDeck/")
			}
		}
	}
	if staleAny, serr := readOnlyStore(dir, func(s *Store) (any, error) {
		return findStaleCheckedTasks(s.Records, time.Now()), nil
	}); serr == nil {
		if stale := staleAny.([]StaleCheckedTask); len(stale) > 0 {
			ids := make([]string, 0, min(len(stale), 5))
			for i := 0; i < len(stale) && i < 5; i++ {
				ids = append(ids, fmt.Sprintf("%s(%dh)", stale[i].ID, stale[i].AgeHours))
			}
			warnings = append(warnings, fmt.Sprintf("有 %d 个 doing 任务验收项已 100%% 勾选但超过 2h 未 report：%s", len(stale), strings.Join(ids, ", ")))
			recs = append(recs, "确认完工并提交 `workdeck report <ID> ...`，或取消勾选继续推进")
		}
	}
	if gitSt.ConsecutivePushFailures >= syncPushFailureThreshold {
		msg := fmt.Sprintf("Git 同步连续推送失败 %d 次（ahead=%d）", gitSt.ConsecutivePushFailures, gitSt.Ahead)
		if gitSt.LastPushError != "" {
			msg += "：" + gitSt.LastPushError
		}
		warnings = append(warnings, msg)
		recs = append(recs, "检查阻断原因（例如 >1 MiB 附件或远端冲突），修复后运行 `workdeck sync auto` 清零告警")
	}

	return DoctorReport{
		Healthy:         len(warnings) == 0,
		Workspace:       dir,
		Root:            root,
		Version:         strings.TrimSpace(workdeck.Version),
		Git:             gitSt,
		Harnesses:       harnesses,
		InstalledCount:  installed,
		RosterCount:     len(workerSt.Agents),
		WorkerStatus:    workerSt,
		TickDaemon:      tickSt,
		Memory:          memDoc,
		Skills:          skills,
		Logs:            logs,
		LegacyMacNotify: legacyMac,
		Warnings:        warnings,
		Recommendations: recs,
	}, nil
}

func runSetup(dir, root string, in Input) (SetupReport, error) {
	if root == "" {
		root = filepath.Dir(dir)
	}
	harnesses := probeLocalHarnesses()
	actions := []SetupActionItem{}

	// Load existing roster so we NEVER overwrite user-customized profiles.
	existing := map[string]bool{}
	if listAny, err := readOnlyStore(dir, func(s *Store) (any, error) { return s.rosterList(Input{}), nil }); err == nil {
		for _, a := range listAny.(RosterListResult).Agents {
			if a.Configured {
				existing[strings.ToLower(a.Name)] = true
			}
		}
	}

	starterTemplates := map[string]Input{
		"codex": {
			ID:               "codex",
			AgentHarness:     "codex",
			AgentSessionMode: "interactive",
			AgentRoles:       []string{"browser,computer-use,test,infra,review"},
			AgentMaxDaily:    3,
			AgentMaxDailySet: true,
			Status:           "active",
			Proposal:         Proposal{Body: "浏览器自动化、Computer Use、E2E 实测与交互式开发"},
		},
		"grok-build": {
			ID:               "grok-build",
			AgentHarness:     "grok-build",
			AgentSessionMode: "interactive",
			AgentRoles:       []string{"refactor,backend,frontend,swift,cli,fix,test"},
			AgentMaxDaily:    5,
			AgentMaxDailySet: true,
			Status:           "active",
			Proposal:         Proposal{Body: "主力代码开发与跨文件重构（Cursor / Grok Build）"},
		},
		"agy": {
			ID:               "agy",
			AgentHarness:     "agy",
			AgentSessionMode: "headless",
			AgentModel:       "gemini-4-hydrogen-low",
			AgentModelSet:    true,
			AgentEffort:      "low",
			AgentRoles:       []string{"audit,memory,docs"},
			AgentPriorities:  []string{"P2,P3,P4"},
			AgentReadOnly:    true,
			AgentReadOnlySet: true,
			AgentMaxDaily:    2,
			AgentMaxDailySet: true,
			Status:           "paused",
			Proposal:         Proposal{Body: "低额度轻量只读巡检与记忆体检（默认暂停防误耗）"},
		},
		"opencode": {
			ID:               "opencode",
			AgentHarness:     "opencode",
			AgentSessionMode: "headless",
			AgentRoles:       []string{"docs,triage,fix,test,research"},
			AgentPriorities:  []string{"P2,P3,P4"},
			AgentMaxDaily:    5,
			AgentMaxDailySet: true,
			Status:           "paused",
			Proposal:         Proposal{Body: "开源免费/低价模型通用执行者（默认暂停）"},
		},
		"claude": {
			ID:               "claude",
			AgentHarness:     "claude",
			AgentSessionMode: "interactive",
			AgentRoles:       []string{"architecture,review,spec,refactor"},
			AgentMaxDaily:    3,
			AgentMaxDailySet: true,
			Status:           "active",
			Proposal:         Proposal{Body: "架构评审与交互式开发（支持 API Key / 兼容端点）"},
		},
		"gemini": {
			ID:               "gemini",
			AgentHarness:     "gemini",
			AgentSessionMode: "interactive",
			AgentRoles:       []string{"docs,research,content"},
			AgentMaxDaily:    3,
			AgentMaxDailySet: true,
			Status:           "active",
			Proposal:         Proposal{Body: "可选兼容：长上下文文档整理与调研（推荐 agy 或 API Key）"},
		},
	}

	for _, h := range harnesses {
		if !h.Installed {
			continue
		}
		tpl, ok := starterTemplates[h.Harness]
		if !ok {
			continue
		}
		if existing[strings.ToLower(tpl.ID)] {
			actions = append(actions, SetupActionItem{
				Kind:    "roster",
				Target:  tpl.ID,
				Status:  "skipped",
				Summary: "已有自定义画像，保留原配置不覆盖",
			})
			continue
		}
		if !in.Apply {
			actions = append(actions, SetupActionItem{
				Kind:    "roster",
				Target:  tpl.ID,
				Status:  "planned",
				Summary: fmt.Sprintf("将登记 %s（%s/%s，状态 %s）", tpl.ID, tpl.AgentHarness, tpl.AgentSessionMode, tpl.Status),
			})
			continue
		}
		tpl.Action = "roster.set"
		tpl.Actor = who(in.Actor)
		if _, err := withStore(dir, func(s *Store) (any, error) { return s.rosterSet(tpl) }); err != nil {
			actions = append(actions, SetupActionItem{Kind: "roster", Target: tpl.ID, Status: "failed", Summary: err.Error()})
		} else {
			actions = append(actions, SetupActionItem{
				Kind:    "roster",
				Target:  tpl.ID,
				Status:  "applied",
				Summary: fmt.Sprintf("已登记 %s（%s/%s，状态 %s）", tpl.ID, tpl.AgentHarness, tpl.AgentSessionMode, tpl.Status),
			})
		}
	}

	// Sync bundled skills.
	for _, sk := range skillStatusWithRoot(dir, root) {
		if sk.Matches {
			actions = append(actions, SetupActionItem{Kind: "skill", Target: sk.Name, Status: "skipped", Summary: "已是最新版"})
			continue
		}
		if !in.Apply {
			actions = append(actions, SetupActionItem{Kind: "skill", Target: sk.Name, Status: "planned", Summary: "将安装或更新随包 Skill"})
			continue
		}
		scope := "data"
		force := false
		if sk.Path != "" {
			force = true
			if strings.HasPrefix(sk.Path, filepath.Join(root, ".agents")) {
				scope = "root"
			}
		}
		if _, err := installSkillWithOptions(dir, root, sk.Name, scope, force); err != nil {
			actions = append(actions, SetupActionItem{Kind: "skill", Target: sk.Name, Status: "failed", Summary: err.Error()})
		} else {
			actions = append(actions, SetupActionItem{Kind: "skill", Target: sk.Name, Status: "applied", Summary: "已同步最新随包 Skill"})
		}
	}

	// Optional macOS LaunchAgents when explicitly requested via --with-daemons.
	if in.WithSync && runtime.GOOS == "darwin" {
		if !in.Apply {
			actions = append(actions,
				SetupActionItem{Kind: "daemon", Target: LaunchdLabel, Status: "planned", Summary: "将安装 15m 周期与静默同步守护（--with-sync）"},
				SetupActionItem{Kind: "daemon", Target: WorkerLaunchdLabel, Status: "planned", Summary: "将安装 30m 轻量 headless 扫描守护"},
			)
		} else {
			if _, err := scheduleInstallDaemon(dir, Input{Interval: 900, WithSync: true}); err != nil {
				actions = append(actions, SetupActionItem{Kind: "daemon", Target: LaunchdLabel, Status: "failed", Summary: err.Error()})
			} else {
				actions = append(actions, SetupActionItem{Kind: "daemon", Target: LaunchdLabel, Status: "applied", Summary: "已安装并加载 15m 静默心跳"})
			}
			if _, err := workerInstallDaemon(dir, root, Input{Interval: 1800}); err != nil {
				actions = append(actions, SetupActionItem{Kind: "daemon", Target: WorkerLaunchdLabel, Status: "failed", Summary: err.Error()})
			} else {
				actions = append(actions, SetupActionItem{Kind: "daemon", Target: WorkerLaunchdLabel, Status: "applied", Summary: "已安装并加载 30m Worker 扫描守护"})
			}
		}
	}

	starter := "直接对你的主会话 AI（WorkDeck Bot / Codex / Grok Build / Claude / OpenCode）说：\n" +
		"「帮我用 WorkDeck 检查一下当前水位（workdeck_doctor），并把待安排任务先预演排班给我看（workdeck_roster_plan）。」"

	return SetupReport{
		Applied:       in.Apply,
		WithDaemons:   in.WithSync,
		Workspace:     dir,
		Root:          root,
		Harnesses:     harnesses,
		Actions:       actions,
		StarterPrompt: starter,
	}, nil
}
