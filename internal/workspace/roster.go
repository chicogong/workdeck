package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

var validHarnesses = []string{"agy", "codex", "claude", "opencode", "gemini", "cursor", "grok-build", "custom"}
var validSessionModes = []string{"interactive", "headless", "acp"}
var validAgentStatuses = []string{"active", "paused"}
var validEfforts = []string{"none", "low", "medium", "high", "xhigh", "max"}

// RosterAgentView enriches an AGENT-* profile with live queue & load counters.
type RosterAgentView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Harness     string   `json:"harness,omitempty"`
	SessionMode string   `json:"session_mode,omitempty"`
	Model       string   `json:"model,omitempty"`
	Effort      string   `json:"effort,omitempty"`
	Roles       []string `json:"roles,omitempty"`
	Products    []string `json:"products,omitempty"`
	Priorities  []string `json:"priorities,omitempty"`
	ReadOnly    bool     `json:"read_only,omitempty"`
	Status      string   `json:"status"`
	ResumeAt    string   `json:"resume_at,omitempty"`
	MaxDaily    int      `json:"max_daily,omitempty"`
	TimeoutSec  int      `json:"timeout_sec,omitempty"`
	Command     []string `json:"command,omitempty"`
	LastPoll    string   `json:"last_poll,omitempty"`
	ActiveTasks int      `json:"active_tasks"`
	ReadyTasks  int      `json:"ready_tasks"`
	Configured  bool     `json:"configured"`
}

// RosterListResult summarizes all registered agents in the workspace.
type RosterListResult struct {
	Agents []RosterAgentView `json:"agents"`
	Total  int               `json:"total"`
}

// RosterAssignment represents one planned (or applied) task -> agent match.
type RosterAssignment struct {
	TaskID           string `json:"task_id"`
	Title            string `json:"title"`
	Priority         string `json:"priority"`
	Product          string `json:"product,omitempty"`
	PreviousState    string `json:"previous_state"`
	NewState         string `json:"new_state"`
	PreviousAssignee string `json:"previous_assignee,omitempty"`
	Agent            string `json:"agent"`
	Harness          string `json:"harness,omitempty"`
	SessionMode      string `json:"session_mode,omitempty"`
	Model            string `json:"model,omitempty"`
	Score            int    `json:"score"`
	Reason           string `json:"reason"`
}

// RosterUnassigned records a task that no selected agent could safely accept.
type RosterUnassigned struct {
	TaskID   string `json:"task_id"`
	Title    string `json:"title"`
	Priority string `json:"priority"`
	Product  string `json:"product,omitempty"`
	Reason   string `json:"reason"`
}

// RosterPlanResult is the preview or applied output of generic N-agent task routing.
type RosterPlanResult struct {
	Applied        bool               `json:"applied"`
	OpenReady      bool               `json:"open_ready,omitempty"`
	SelectedAgents []string           `json:"selected_agents"`
	Assignments    []RosterAssignment `json:"assignments"`
	Unassigned     []RosterUnassigned `json:"unassigned"`
	LoadSummary    map[string]int     `json:"load_summary"`
}

func splitCSVTokens(values []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			tok := strings.TrimSpace(part)
			if tok == "" {
				continue
			}
			key := strings.ToLower(tok)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, tok)
		}
	}
	return out
}

func splitCommandTokens(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == ' ' || c == '\t' {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func isConfiguredRosterAgent(r Record) bool {
	return r.AgentHarness != "" || r.AgentSessionMode != "" || r.AgentModel != "" ||
		len(r.AgentRoles) > 0 || len(r.AgentProducts) > 0 || len(r.AgentPriorities) > 0 ||
		r.AgentReadOnly || r.AgentStatus != "" || r.AgentMaxDaily > 0 || len(r.AgentCommand) > 0
}

func isAgentCooldownExpired(r Record, ref time.Time) bool {
	if r.AgentStatus != "paused" || strings.TrimSpace(r.AgentResumeAt) == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(r.AgentResumeAt))
	if err != nil {
		return false
	}
	return !t.After(ref)
}

func effectiveAgentStatusAt(r Record, ref time.Time) string {
	if r.AgentStatus == "paused" {
		if isAgentCooldownExpired(r, ref) {
			return "active"
		}
		return "paused"
	}
	if r.AgentStatus == "active" {
		return "active"
	}
	if r.AgentSessionMode == "headless" {
		return "paused"
	}
	return "active"
}

func effectiveAgentStatus(r Record) string {
	return effectiveAgentStatusAt(r, time.Now())
}

func effectiveSessionMode(r Record) string {
	if r.AgentSessionMode != "" {
		return r.AgentSessionMode
	}
	return "interactive"
}

func (s *Store) findAgentRecord(name string) (Record, bool) {
	target := strings.TrimSpace(name)
	if target == "" {
		return Record{}, false
	}
	for _, r := range s.Records {
		if r.State == "agent" && strings.EqualFold(r.ID, target) {
			return r, true
		}
	}
	for _, r := range s.Records {
		if r.State == "agent" && strings.EqualFold(strings.TrimSpace(r.Title), target) {
			return r, true
		}
	}
	return Record{}, false
}

func (s *Store) agentLoads() (active map[string]int, ready map[string]int) {
	active = map[string]int{}
	ready = map[string]int{}
	for _, r := range s.Records {
		if folder(r.ID) != "tasks" {
			continue
		}
		if r.State == "doing" && r.Owner != "" {
			active[strings.ToLower(r.Owner)]++
		}
		if r.State == "ready" && r.Assignee != "" {
			ready[strings.ToLower(r.Assignee)]++
		}
	}
	return active, ready
}

func (s *Store) rosterViewFromRecord(r Record, active, ready map[string]int, ref time.Time) RosterAgentView {
	key := strings.ToLower(strings.TrimSpace(r.Title))
	desc := strings.TrimSpace(r.Body)
	if desc == r.Title {
		desc = ""
	}
	resumeAt := r.AgentResumeAt
	effStatus := effectiveAgentStatusAt(r, ref)
	if effStatus == "active" {
		resumeAt = ""
	}
	return RosterAgentView{
		ID:          r.ID,
		Name:        r.Title,
		Description: desc,
		Harness:     r.AgentHarness,
		SessionMode: effectiveSessionMode(r),
		Model:       r.AgentModel,
		Effort:      r.AgentEffort,
		Roles:       r.AgentRoles,
		Products:    r.AgentProducts,
		Priorities:  r.AgentPriorities,
		ReadOnly:    r.AgentReadOnly,
		Status:      effStatus,
		ResumeAt:    resumeAt,
		MaxDaily:    r.AgentMaxDaily,
		TimeoutSec:  r.AgentTimeoutSec,
		Command:     r.AgentCommand,
		LastPoll:    r.LastPoll,
		ActiveTasks: active[key],
		ReadyTasks:  ready[key],
		Configured:  isConfiguredRosterAgent(r),
	}
}

func (s *Store) rosterList(in Input) RosterListResult {
	active, ready := s.agentLoads()
	statusFilter := strings.ToLower(strings.TrimSpace(in.State))
	if statusFilter == "" {
		statusFilter = strings.ToLower(strings.TrimSpace(in.Status))
	}
	harnessFilter := strings.ToLower(strings.TrimSpace(in.AgentHarness))
	if harnessFilter == "" {
		harnessFilter = strings.ToLower(strings.TrimSpace(in.SuggestedHarness))
	}

	out := []RosterAgentView{}
	for _, r := range s.list() {
		if r.State != "agent" {
			continue
		}
		v := s.rosterViewFromRecord(r, active, ready, refTimeOrNow(in.Now))
		if statusFilter != "" && v.Status != statusFilter {
			continue
		}
		if harnessFilter != "" && !strings.EqualFold(v.Harness, harnessFilter) {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Configured != out[j].Configured {
			return out[i].Configured
		}
		if out[i].Status != out[j].Status {
			return out[i].Status == "active"
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return RosterListResult{Agents: out, Total: len(out)}
}

func (s *Store) rosterSet(in Input) (RosterAgentView, error) {
	name := strings.TrimSpace(in.ID)
	if name == "" {
		name = strings.TrimSpace(in.Title)
	}
	if name == "" {
		name = strings.TrimSpace(in.Actor)
	}
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return RosterAgentView{}, errors.New("请指定有效的 Agent 名称（如 workdeck roster set agy-lite --harness agy）")
	}

	r, exists := s.findAgentRecord(name)
	wasConfigured := exists && isConfiguredRosterAgent(r)
	if !exists {
		r = Record{
			ID:    id("AGENT"),
			State: "agent",
			Title: name,
			Body:  name,
		}
	}

	if strings.TrimSpace(in.Body) != "" {
		r.Body = strings.TrimSpace(in.Body)
	} else if strings.TrimSpace(in.Note) != "" && r.Body == r.Title {
		r.Body = strings.TrimSpace(in.Note)
	}

	if h := strings.ToLower(strings.TrimSpace(in.AgentHarness)); h != "" {
		if !slices.Contains(validHarnesses, h) {
			return RosterAgentView{}, fmt.Errorf("harness 须为 %s 之一：%q", strings.Join(validHarnesses, "/"), h)
		}
		r.AgentHarness = h
	}
	if m := strings.ToLower(strings.TrimSpace(in.AgentSessionMode)); m != "" {
		if !slices.Contains(validSessionModes, m) {
			return RosterAgentView{}, fmt.Errorf("会话模式 --mode 须为 %s 之一：%q", strings.Join(validSessionModes, "/"), m)
		}
		r.AgentSessionMode = m
	}
	if in.AgentModelSet || strings.TrimSpace(in.AgentModel) != "" {
		r.AgentModel = strings.TrimSpace(in.AgentModel)
	}
	if e := strings.ToLower(strings.TrimSpace(in.AgentEffort)); e != "" {
		if !slices.Contains(validEfforts, e) {
			return RosterAgentView{}, fmt.Errorf("推理强度 --effort 须为 %s 之一：%q", strings.Join(validEfforts, "/"), e)
		}
		r.AgentEffort = e
	}
	if in.AgentRolesSet || len(in.AgentRoles) > 0 {
		r.AgentRoles = splitCSVTokens(in.AgentRoles)
	}
	if in.AgentProductsSet || len(in.AgentProducts) > 0 {
		r.AgentProducts = splitCSVTokens(in.AgentProducts)
	}
	if in.AgentPrioritiesSet || len(in.AgentPriorities) > 0 {
		rawPrios := splitCSVTokens(in.AgentPriorities)
		cleanPrios := make([]string, 0, len(rawPrios))
		for _, p := range rawPrios {
			up := strings.ToUpper(p)
			if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, up) {
				return RosterAgentView{}, fmt.Errorf("无效优先级 %q（可选 P0..P4）", p)
			}
			cleanPrios = append(cleanPrios, up)
		}
		r.AgentPriorities = cleanPrios
	}
	if in.AgentReadOnlySet {
		r.AgentReadOnly = in.AgentReadOnly
	}
	if in.AgentMaxDailySet {
		if in.AgentMaxDaily < 0 {
			return RosterAgentView{}, errors.New("--max-daily 不能为负数")
		}
		r.AgentMaxDaily = in.AgentMaxDaily
	}
	if in.AgentTimeoutSet {
		if in.AgentTimeoutSec < 30 {
			return RosterAgentView{}, errors.New("--timeout 不能小于 30 秒")
		}
		r.AgentTimeoutSec = in.AgentTimeoutSec
	}
	if in.AgentCommandSet || strings.TrimSpace(in.AgentCommandRaw) != "" {
		r.AgentCommand = splitCommandTokens(in.AgentCommandRaw)
	}
	if len(in.AgentCommand) > 0 {
		r.AgentCommand = in.AgentCommand
	}

	statusArg := strings.ToLower(strings.TrimSpace(in.Status))
	if statusArg == "" {
		statusArg = strings.ToLower(strings.TrimSpace(in.State))
	}
	if statusArg != "" {
		if !slices.Contains(validAgentStatuses, statusArg) {
			return RosterAgentView{}, fmt.Errorf("状态须为 active 或 paused：%q", statusArg)
		}
		r.AgentStatus = statusArg
		r.AgentResumeAt = ""
	}

	// Safe defaults on initial roster configuration.
	if r.AgentSessionMode == "" {
		r.AgentSessionMode = "interactive"
	}
	if !wasConfigured && r.AgentStatus == "" {
		if r.AgentSessionMode == "headless" {
			r.AgentStatus = "paused"
		} else {
			r.AgentStatus = "active"
		}
	}
	if r.AgentSessionMode == "headless" && r.AgentMaxDaily == 0 && !in.AgentMaxDailySet {
		r.AgentMaxDaily = 2
	}
	if r.AgentTimeoutSec == 0 {
		r.AgentTimeoutSec = 300
	}
	if r.AgentHarness == "custom" && len(r.AgentCommand) == 0 {
		return RosterAgentView{}, errors.New("harness=custom 必须提供 --command 命令模板（如 \"my-cli --prompt {prompt}\"）")
	}

	r.log(who(in.Actor), "roster.set", fmt.Sprintf("%s · %s · %s", r.AgentHarness, r.AgentSessionMode, effectiveAgentStatus(r)))
	if err := s.save(r); err != nil {
		return RosterAgentView{}, err
	}
	active, ready := s.agentLoads()
	return s.rosterViewFromRecord(r, active, ready, refTimeOrNow(in.Now)), nil
}

func (s *Store) rosterSetStatus(in Input, status string) (RosterAgentView, error) {
	name := strings.TrimSpace(in.ID)
	if name == "" {
		name = strings.TrimSpace(in.Actor)
	}
	r, ok := s.findAgentRecord(name)
	if !ok {
		return RosterAgentView{}, fmt.Errorf("找不到 Agent %q（请先通过 workdeck roster set 登记）", name)
	}
	r.AgentStatus = status
	note := in.Note
	if status == "paused" {
		after := firstNonEmptyStr(in.SnoozeFor, in.After)
		if ts, changed, err := resolveDeferredTime(after, in.StartAfter, refTimeOrNow(in.Now)); err != nil {
			return RosterAgentView{}, err
		} else if changed {
			r.AgentResumeAt = ts
			if ts != "" {
				if note != "" {
					note += " · "
				}
				note += "auto-resume " + ts
			}
		} else {
			r.AgentResumeAt = ""
		}
	} else {
		r.AgentResumeAt = ""
	}
	r.log(who(in.Actor), "roster."+status, note)
	if err := s.save(r); err != nil {
		return RosterAgentView{}, err
	}
	active, ready := s.agentLoads()
	return s.rosterViewFromRecord(r, active, ready, refTimeOrNow(in.Now)), nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (s *Store) rosterRemove(in Input) (map[string]any, error) {
	name := strings.TrimSpace(in.ID)
	if name == "" {
		name = strings.TrimSpace(in.Actor)
	}
	r, ok := s.findAgentRecord(name)
	if !ok {
		return nil, fmt.Errorf("找不到 Agent %q", name)
	}
	fullPath := filepath.Join(s.Dir, filename(r))
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	delete(s.Records, r.ID)
	recordCacheMu.Lock()
	delete(recordCache, fullPath)
	recordCacheMu.Unlock()
	return map[string]any{
		"removed": true,
		"id":      r.ID,
		"name":    r.Title,
	}, nil
}

var roleKeywords = map[string][]string{
	"audit":        {"audit", "inspect", "health", "doctor", "check", "巡检", "体检", "卫生", "审计", "排查", "核查"},
	"memory":       {"memory", "memories", "links.yaml", "_inbox", "记忆", "知识"},
	"docs":         {"doc", "docs", "readme", "playbook", "note", "notes", "文档", "手册", "笔记", "梳理", "规范"},
	"triage":       {"triage", "inbox", "dedup", "整理", "分类", "去重", "分流"},
	"refactor":     {"refactor", "unify", "shared", "module", "architecture", "重构", "统一", "模块化", "架构"},
	"backend":      {"go", "server", "cli", "api", "sync", "daemon", "mcp", "后端", "协议", "守护"},
	"cli":          {"cli", "command", "flag", "terminal", "命令行"},
	"swift":        {"swift", "macos", "desktop", "app", "桌面", "托盘", "侧栏", "窗口", "看板"},
	"frontend":     {"frontend", "ui", "web", "playground", "css", "html", "svg", "react", "前端", "页面", "渲染", "体验馆", "样式"},
	"test":         {"test", "e2e", "playwright", "vitest", "unit", "单测", "测试", "验证"},
	"review":       {"review", "verify", "pr", "评审", "验收", "复核"},
	"content":      {"content", "blog", "book", "seller", "publish", "promo", "seo", "geo", "内容", "发布", "博客", "宣传", "视频"},
	"research":     {"research", "benchmark", "compare", "调研", "基准", "竞品", "对比", "评估"},
	"voice":        {"voice", "tts", "audio", "speech", "语音", "配音", "音色"},
	"infra":        {"infra", "ci", "workflow", "release", "npm", "homebrew", "vercel", "发版", "打包", "通道"},
	"architecture": {"architecture", "rfc", "design", "spec", "架构", "方案", "标准"},
	"fix":          {"fix", "bug", "error", "修复", "问题", "兜底"},
	"browser":      {"browser", "playwright", "cdp", "chrome", "web", "e2e", "浏览器", "截图", "网页", "小红书", "公众号"},
	"computer-use": {"computer-use", "gui", "desktop", "click", "账号", "演练", "桌面操作", "浏览器操作"},
	"chore":        {"chore", "cleanup", "sync", "ops", "杂活", "清理", "整理", "巡检", "汇总"},
}

var writeActionKeywords = []string{
	"重构", "实现", "新增", "补齐", "改造", "升级", "打包", "发布通道", "落地", "打通", "修复", "统一",
	"refactor", "implement", "build", "add ", "upgrade", "fix ", "rewrite", "migrate",
}

var readOnlyActionKeywords = []string{
	"巡检", "体检", "只读", "审计", "梳理", "调研", "盘点", "对比", "评估", "晋升梳理", "报告",
	"audit", "doctor", "inspect", "read-only", "readonly", "survey", "benchmark", "triage",
}

func looksReadOnlyTask(r Record) bool {
	text := strings.ToLower(r.Title + "\n" + r.Body)
	hasReadOnly := false
	for _, kw := range readOnlyActionKeywords {
		if strings.Contains(text, kw) {
			hasReadOnly = true
			break
		}
	}
	if !hasReadOnly {
		return false
	}
	for _, kw := range writeActionKeywords {
		if strings.Contains(text, kw) {
			return false
		}
	}
	return true
}

func matchesRole(role, text string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" {
		return false
	}
	if strings.Contains(text, r) {
		return true
	}
	for _, kw := range roleKeywords[r] {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

func (s *Store) rosterPlan(in Input) (RosterPlanResult, error) {
	active, ready := s.agentLoads()
	requested := splitCSVTokens(in.Agents)
	var candidates []RosterAgentView

	if len(requested) > 0 {
		for _, name := range requested {
			if rec, ok := s.findAgentRecord(name); ok {
				candidates = append(candidates, s.rosterViewFromRecord(rec, active, ready, refTimeOrNow(in.Now)))
			} else {
				// Allow ad-hoc agent names on the fly without prior registration.
				harness := ""
				if slices.Contains(validHarnesses, strings.ToLower(name)) {
					harness = strings.ToLower(name)
				}
				candidates = append(candidates, RosterAgentView{
					Name:        name,
					Harness:     harness,
					SessionMode: "interactive",
					Status:      "active",
					ActiveTasks: active[strings.ToLower(name)],
					ReadyTasks:  ready[strings.ToLower(name)],
					Configured:  false,
				})
			}
		}
	} else {
		list := s.rosterList(Input{})
		for _, a := range list.Agents {
			if a.Configured {
				candidates = append(candidates, a)
			}
		}
		if len(candidates) == 0 {
			return RosterPlanResult{}, errors.New("当前尚未登记任何 Agent 角色画像；请先用 `workdeck roster set <名称> --harness ...` 登记，或传入 `--agents a,b,c`")
		}
	}

	stateFilter := strings.ToLower(strings.TrimSpace(in.State))
	if stateFilter != "" && stateFilter != "all" && stateFilter != "ready" && stateFilter != "backlog" {
		return RosterPlanResult{}, fmt.Errorf("roster plan 的 --state 须为 backlog、ready 或 all：%q", stateFilter)
	}

	var tasks []Record
	for _, r := range s.list() {
		if folder(r.ID) != "tasks" {
			continue
		}
		if stateFilter == "ready" && r.State != "ready" {
			continue
		}
		if stateFilter == "backlog" && r.State != "backlog" {
			continue
		}
		if (stateFilter == "" || stateFilter == "all") && r.State != "ready" && r.State != "backlog" {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
			continue
		}
		if !in.Reassign && strings.TrimSpace(r.Assignee) != "" {
			continue
		}
		tasks = append(tasks, r)
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Priority != tasks[j].Priority {
			return tasks[i].Priority < tasks[j].Priority
		}
		if tasks[i].State != tasks[j].State {
			return tasks[i].State == "ready"
		}
		return tasks[i].Created < tasks[j].Created
	})

	load := map[string]int{}
	selectedNames := make([]string, 0, len(candidates))
	for _, c := range candidates {
		selectedNames = append(selectedNames, c.Name)
		load[c.Name] = c.ActiveTasks + c.ReadyTasks
	}

	assignments := []RosterAssignment{}
	unassigned := []RosterUnassigned{}
	var toSave []Record
	actor := who(in.Actor)

	for _, t := range tasks {
		text := strings.ToLower(strings.Join([]string{t.Title, t.Body, t.Product, t.Kind, t.SuggestedBot, t.SuggestedHarness}, "\n"))
		isReadOnlyTask := looksReadOnlyTask(t)

		bestIdx := -1
		bestScore := -100000
		bestReason := ""

		for idx, c := range candidates {
			if c.ReadOnly && !isReadOnlyTask {
				continue
			}
			if len(c.Priorities) > 0 && !slices.Contains(c.Priorities, strings.ToUpper(t.Priority)) {
				continue
			}

			score := 0
			var reasons []string

			if t.SuggestedBot != "" && strings.EqualFold(t.SuggestedBot, c.Name) {
				score += 40
				reasons = append(reasons, "命中任务建议执行人")
			}
			if t.SuggestedHarness != "" && c.Harness != "" && strings.EqualFold(t.SuggestedHarness, c.Harness) {
				score += 30
				reasons = append(reasons, "匹配工具 "+c.Harness)
			}
			if len(c.Products) > 0 {
				if t.Product != "" && slices.ContainsFunc(c.Products, func(p string) bool { return strings.EqualFold(p, t.Product) }) {
					score += 25
					reasons = append(reasons, "专攻产品 "+t.Product)
				}
			} else {
				score += 5
			}

			var matchedRoles []string
			for _, role := range c.Roles {
				if matchesRole(role, text) {
					matchedRoles = append(matchedRoles, role)
				}
			}
			if len(matchedRoles) > 0 {
				roleBonus := len(matchedRoles) * 15
				if roleBonus > 45 {
					roleBonus = 45
				}
				score += roleBonus
				reasons = append(reasons, "角色命中 "+strings.Join(matchedRoles, "/"))
			}

			if c.ReadOnly && isReadOnlyTask {
				score += 15
				reasons = append(reasons, "轻量只读巡检优先")
			}

			curLoad := load[c.Name]
			score -= curLoad * 12
			if len(reasons) == 0 {
				reasons = append(reasons, fmt.Sprintf("均衡分配（当前负载 %d）", curLoad))
			} else {
				reasons = append(reasons, fmt.Sprintf("当前负载 %d", curLoad))
			}

			if bestIdx < 0 || score > bestScore || (score == bestScore && load[c.Name] < load[candidates[bestIdx].Name]) {
				bestIdx = idx
				bestScore = score
				bestReason = strings.Join(reasons, " · ")
			}
		}

		if bestIdx < 0 {
			unassigned = append(unassigned, RosterUnassigned{
				TaskID:   t.ID,
				Title:    t.Title,
				Priority: t.Priority,
				Product:  t.Product,
				Reason:   "所选 Agent 均受只读边界或优先级范围限制，请增加可写代码的 Agent 或手工指派",
			})
			continue
		}

		chosen := candidates[bestIdx]
		newState := t.State
		if in.Apply && in.AutoReady && t.State == "backlog" {
			newState = "ready"
		}
		assignments = append(assignments, RosterAssignment{
			TaskID:           t.ID,
			Title:            t.Title,
			Priority:         t.Priority,
			Product:          t.Product,
			PreviousState:    t.State,
			NewState:         newState,
			PreviousAssignee: t.Assignee,
			Agent:            chosen.Name,
			Harness:          chosen.Harness,
			SessionMode:      chosen.SessionMode,
			Model:            chosen.Model,
			Score:            bestScore,
			Reason:           bestReason,
		})
		load[chosen.Name]++

		if in.Apply {
			updated := t
			updated.Assignee = chosen.Name
			if updated.SuggestedHarness == "" && chosen.Harness != "" {
				updated.SuggestedHarness = chosen.Harness
			}
			if updated.SuggestedModel == "" && chosen.Model != "" {
				updated.SuggestedModel = chosen.Model
			}
			if newState != updated.State {
				updated.State = newState
			}
			updated.log(actor, "roster.assign", fmt.Sprintf("指派给 %s（%s）", chosen.Name, bestReason))
			toSave = append(toSave, updated)
		}
	}

	if in.Apply && len(toSave) > 0 {
		if err := s.save(toSave...); err != nil {
			return RosterPlanResult{}, err
		}
	}

	return RosterPlanResult{
		Applied:        in.Apply,
		OpenReady:      in.AutoReady,
		SelectedAgents: selectedNames,
		Assignments:    assignments,
		Unassigned:     unassigned,
		LoadSummary:    load,
	}, nil
}
