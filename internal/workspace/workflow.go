package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	workdeck "workdeck.local/workdeck"
)

type Proposal struct {
	Title            string   `json:"title"`
	Body             string   `json:"body"`
	Product          string   `json:"product"`
	Priority         string   `json:"priority"`
	Kind             string   `json:"kind,omitempty"`
	Doc              string   `json:"doc,omitempty"`
	Reporter         string   `json:"reporter,omitempty"`
	SourceChannel    string   `json:"source_channel,omitempty"`
	Reviewer         string   `json:"reviewer,omitempty"`
	Verifier         string   `json:"verifier,omitempty"`
	IssueURL         string   `json:"issue_url,omitempty"`
	NeedDecision     bool     `json:"need_decision,omitempty"`
	DependsOn        []string `json:"depends_on,omitempty"`
	Criteria         []string `json:"criteria"`
	Review           bool     `json:"review"`
	Verify           bool     `json:"verify,omitempty"`
	Assignee         string   `json:"assignee,omitempty"`
	SuggestedHarness string   `json:"suggested_harness,omitempty"`
	SuggestedModel   string   `json:"suggested_model,omitempty"`
	SuggestedBot     string   `json:"suggested_bot,omitempty"`
	SuggestReason    string   `json:"suggest_reason,omitempty"`
}
type Pack struct {
	Idea  string     `json:"idea"`
	Tasks []Proposal `json:"tasks"`
}
type Input struct {
	workerProfile *RosterAgentView // Only set by the local worker, never by wire input.

	Since               string   `json:"since,omitempty"`
	Before              string   `json:"before,omitempty"`
	Shape               string   `json:"shape"`
	Blueprint           string   `json:"blueprint"`
	NextStep            string   `json:"nextStep"`
	Repos               []string `json:"repos"`
	AssignSet           bool     `json:"-"`
	ReviewSet           bool     `json:"-"`
	VerifySet           bool     `json:"-"`
	RequestVerify       bool     `json:"request_verify,omitempty"`
	DependsOnSet        bool     `json:"-"`
	NeedDecisionSet     bool     `json:"-"`
	SuggestedHarnessSet bool     `json:"-"`
	SuggestedModelSet   bool     `json:"-"`
	SuggestedBotSet     bool     `json:"-"`
	SuggestReasonSet    bool     `json:"-"`
	SourceURLSet        bool     `json:"-"`
	Action              string   `json:"action"`
	ID                  string   `json:"id,omitempty"`
	Actor               string   `json:"actor,omitempty"`
	Proposal
	Pack            *Pack  `json:"pack,omitempty"`
	Revision        int    `json:"revision,omitempty"`
	Note            string `json:"note,omitempty"`
	Evidence        string `json:"evidence,omitempty"`
	Steps           string `json:"steps,omitempty"`
	Issues          string `json:"issues,omitempty"`
	Index           int    `json:"index,omitempty"`
	Idle            bool   `json:"idle,omitempty"`
	Query           string `json:"query,omitempty"`
	State           string `json:"state,omitempty"`
	Path            string `json:"path,omitempty"`
	SessionRef      string `json:"session_ref,omitempty"`
	SourceURL       string `json:"source_url,omitempty"`
	SuggestionState string `json:"suggestion_state,omitempty"`
	Target          string `json:"target,omitempty"`
	ScheduleMode    string `json:"schedule_mode,omitempty"`
	ScheduleSpec    string `json:"schedule_spec,omitempty"`
	Timezone        string `json:"timezone,omitempty"`
	MissPolicy      string `json:"miss_policy,omitempty"`
	DispatchMode    string `json:"dispatch_mode,omitempty"`
	HostTag         string `json:"host_tag,omitempty"`
	AutoReady       bool   `json:"auto_ready,omitempty"`
	AutoReadySet    bool   `json:"-"`
	DueOnly         bool   `json:"due,omitempty"`
	DryRun          bool   `json:"dry_run,omitempty"`
	Now             string `json:"now,omitempty"`
	Interval        int    `json:"interval,omitempty"`
	OlderThan        string `json:"older_than,omitempty"`
	Quarter          string `json:"quarter,omitempty"`
	IncludeArchived  bool   `json:"include_archived,omitempty"`
	SupersededBy     string `json:"superseded_by,omitempty"`
	NoticeKey        string `json:"notice_key,omitempty"`
	Status           string `json:"status,omitempty"`
	Severity         string `json:"severity,omitempty"`
	SourceKind       string `json:"source_kind,omitempty"`
	FailureThreshold int    `json:"failure_threshold,omitempty"`
	SnoozeFor        string   `json:"snooze_for,omitempty"`
	Channel          string   `json:"channel,omitempty"`
	Compact          bool     `json:"compact,omitempty"`
	Pending          bool     `json:"pending,omitempty"`
	LinkID           string   `json:"link_id,omitempty"`
	InboxID          string   `json:"inbox_id,omitempty"`
	Tag              string   `json:"tag,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	Q                  string   `json:"q,omitempty"`
	BrokenOnly         bool     `json:"broken,omitempty"`
	WithSync           bool     `json:"with_sync,omitempty"`
	AgentHarness       string   `json:"agent_harness,omitempty"`
	AgentSessionMode   string   `json:"agent_session_mode,omitempty"`
	AgentModel         string   `json:"agent_model,omitempty"`
	AgentModelSet      bool     `json:"-"`
	AgentEffort        string   `json:"agent_effort,omitempty"`
	AgentRoles         []string `json:"agent_roles,omitempty"`
	AgentRolesSet      bool     `json:"-"`
	AgentProducts      []string `json:"agent_products,omitempty"`
	AgentProductsSet   bool     `json:"-"`
	AgentPriorities    []string `json:"agent_priorities,omitempty"`
	AgentPrioritiesSet bool     `json:"-"`
	AgentReadOnly      bool     `json:"agent_read_only,omitempty"`
	AgentReadOnlySet   bool     `json:"-"`
	AgentMaxDaily      int      `json:"agent_max_daily,omitempty"`
	AgentMaxDailySet   bool     `json:"-"`
	AgentTimeoutSec    int      `json:"agent_timeout_sec,omitempty"`
	AgentTimeoutSet    bool     `json:"-"`
	AgentCommand       []string `json:"agent_command,omitempty"`
	AgentCommandRaw    string   `json:"agent_command_raw,omitempty"`
	AgentCommandSet    bool     `json:"-"`
	Agents             []string `json:"agents,omitempty"`
	Apply              bool     `json:"apply,omitempty"`
	Reassign           bool     `json:"reassign,omitempty"`
	Interactive        bool     `json:"interactive,omitempty"`
	StartAfter         string   `json:"start_after,omitempty"`
	After              string   `json:"after,omitempty"`
}

func cleanDocPath(raw string) (string, error) {
	doc := strings.TrimSpace(raw)
	if doc == "" {
		return "", nil
	}
	if strings.ContainsAny(doc, "\r\n") {
		return "", errors.New("关联文档路径须为单行工作区相对路径")
	}
	doc = filepath.ToSlash(filepath.Clean(doc))
	if !filepath.IsLocal(doc) || doc == "." {
		return "", errors.New("关联文档路径须为工作区内的相对路径")
	}
	return doc, nil
}
func cleanKind(raw string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(raw))
	if k == "" {
		return "", nil
	}
	if !slices.Contains([]string{"feature", "bug", "chore", "decision"}, k) {
		return "", errors.New("任务类型须为 feature、bug、chore 或 decision")
	}
	return k, nil
}
func cleanInboxKind(raw string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(raw))
	if k == "" || k == "idea" {
		return "", nil
	}
	if k == "suggestion" {
		return "suggestion", nil
	}
	if !slices.Contains([]string{"feature", "bug", "chore", "decision"}, k) {
		return "", errors.New("灵感类型须为 suggestion、feature、bug、chore 或 decision")
	}
	return k, nil
}
func cleanSuggestionState(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	if !slices.Contains([]string{"pending", "adopted", "declined"}, s) {
		return "", errors.New("建议状态须为 pending、adopted 或 declined")
	}
	return s, nil
}
func cleanOptionalURL(raw string) (string, error) {
	link := strings.TrimSpace(raw)
	if link == "" {
		return "", nil
	}
	u, e := url.Parse(link)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return "", errors.New("来源链接须为有效 HTTP(S) 地址")
	}
	return link, nil
}
func cleanSuggestField(raw string, maxRunes int, label string) (string, error) {
	v := singleLine(raw)
	if v == "" {
		return "", nil
	}
	if utf8.RuneCountInString(v) > maxRunes {
		return "", fmt.Errorf("%s须在 %d 字以内", label, maxRunes)
	}
	return v, nil
}
func cleanSourceChannel(raw string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(raw))
	if c == "" {
		return "", nil
	}
	if strings.ContainsAny(c, "\r\n") || utf8.RuneCountInString(c) > 40 {
		return "", errors.New("来源渠道须为 40 字以内单行标识")
	}
	return c, nil
}
func cleanIssueURL(raw string) (string, error) {
	link := strings.TrimSpace(raw)
	if link == "" {
		return "", nil
	}
	u, e := url.Parse(link)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", errors.New("关联 Issue 链接须为有效 HTTPS 地址")
	}
	return link, nil
}
func cleanSessionRef(raw string) (string, error) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return "", nil
	}
	if utf8.RuneCountInString(ref) > 512 || strings.ContainsAny(ref, " \t\r\n") {
		return "", errors.New("会话引用须为 512 字符以内的单行无空格标识或对话链接")
	}
	if allowedConversation(ref) {
		return ref, nil
	}
	if host, target, ok := resolveSessionRef(ref, ""); ok && host != "" && target != "" {
		return ref, nil
	}
	prefix, tail, hasColon := strings.Cut(ref, ":")
	if hasColon && chatID.MatchString(prefix) && strings.TrimSpace(tail) != "" {
		lowerPrefix := strings.ToLower(prefix)
		if lowerPrefix == "javascript" || lowerPrefix == "data" || lowerPrefix == "file" {
			return "", errors.New("不支持的会话引用协议")
		}
		return ref, nil
	}
	return "", errors.New("会话引用格式无效，请使用对话链接或 host:session_id 格式")
}
func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}
func normalize(p Proposal) (Proposal, error) {
	p.Title = strings.TrimSpace(p.Title)
	p.Body = strings.TrimSpace(p.Body)
	p.Product = strings.TrimSpace(p.Product)
	p.Assignee = strings.TrimSpace(p.Assignee)
	p.Reporter = singleLine(p.Reporter)
	p.Reviewer = singleLine(p.Reviewer)
	p.Verifier = singleLine(p.Verifier)
	kind, err := cleanKind(p.Kind)
	if err != nil {
		return p, err
	}
	p.Kind = kind
	channel, err := cleanSourceChannel(p.SourceChannel)
	if err != nil {
		return p, err
	}
	p.SourceChannel = channel
	issueURL, err := cleanIssueURL(p.IssueURL)
	if err != nil {
		return p, err
	}
	p.IssueURL = issueURL
	doc, err := cleanDocPath(p.Doc)
	if err != nil {
		return p, err
	}
	p.Doc = doc
	deps, err := cleanDependsOn(p.DependsOn)
	if err != nil {
		return p, err
	}
	p.DependsOn = deps
	if p.SuggestedHarness, err = cleanSuggestField(p.SuggestedHarness, 80, "建议工具"); err != nil {
		return p, err
	}
	if p.SuggestedModel, err = cleanSuggestField(p.SuggestedModel, 80, "建议模型"); err != nil {
		return p, err
	}
	if p.SuggestedBot, err = cleanSuggestField(p.SuggestedBot, 80, "建议执行人"); err != nil {
		return p, err
	}
	if p.SuggestReason, err = cleanSuggestField(p.SuggestReason, 240, "建议理由"); err != nil {
		return p, err
	}
	if p.Title == "" || utf8.RuneCountInString(p.Title) > 200 || strings.ContainsAny(p.Title, "\r\n") {
		return p, errors.New("任务标题须为 1–200 个字符的单行文字")
	}
	if p.Body == "" {
		return p, errors.New("请填写任务要求")
	}
	if p.Priority == "" {
		p.Priority = "P2"
	}
	if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, p.Priority) {
		return p, errors.New("优先级须为 P0–P4")
	}
	if len(p.Criteria) == 0 {
		return p, errors.New("请至少填写一条可验证的验收标准")
	}
	for i, v := range p.Criteria {
		p.Criteria[i] = strings.TrimSpace(v)
		if p.Criteria[i] == "" || strings.ContainsAny(v, "\r\n") {
			return p, errors.New("每条验收标准须为一行非空文字")
		}
	}
	return p, nil
}
func cleanDependsOn(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		dep := strings.TrimSpace(item)
		if dep == "" {
			continue
		}
		if !strings.HasPrefix(dep, "TASK-") || !idPattern.MatchString(dep) {
			return nil, fmt.Errorf("前置依赖须为有效的 TASK 编号：%s", dep)
		}
		if !seen[dep] {
			seen[dep] = true
			out = append(out, dep)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
func (s *Store) validateDependencies(selfID string, deps []string) error {
	if len(deps) == 0 {
		return nil
	}
	for _, dep := range deps {
		if selfID != "" && dep == selfID {
			return errors.New("任务不能依赖自身")
		}
	}
	if selfID == "" {
		return nil
	}
	// DFS cycle detection: check whether selfID is reachable from any proposed dependency.
	visited := make(map[string]bool)
	var reachesSelf func(cur string) bool
	reachesSelf = func(cur string) bool {
		if cur == selfID {
			return true
		}
		if visited[cur] {
			return false
		}
		visited[cur] = true
		rec, ok := s.Records[cur]
		if !ok {
			return false
		}
		for _, next := range rec.DependsOn {
			if reachesSelf(next) {
				return true
			}
		}
		return false
	}
	for _, dep := range deps {
		if reachesSelf(dep) {
			return errors.New("前置依赖存在循环引用")
		}
	}
	return nil
}
func (s *Store) depsSatisfied(r Record) bool {
	for _, dep := range r.DependsOn {
		pre, ok := s.Records[dep]
		if !ok && strings.HasPrefix(dep, "TODO-") {
			pre, ok = s.findArchivedTodo(dep)
		}
		if !ok {
			return false
		}
		if strings.HasPrefix(dep, "TODO-") {
			if pre.State != "completed" {
				return false
			}
		} else if pre.State != "done" {
			return false
		}
	}
	return true
}
func (s *Store) upstreamContext(r Record) []UpstreamSummary {
	if len(r.DependsOn) == 0 {
		return nil
	}
	out := make([]UpstreamSummary, 0, len(r.DependsOn))
	for _, dep := range r.DependsOn {
		pre, ok := s.Records[dep]
		if !ok {
			continue
		}
		out = append(out, UpstreamSummary{
			ID:       pre.ID,
			Title:    pre.Title,
			State:    pre.State,
			Product:  pre.Product,
			Doc:      pre.Doc,
			URL:      pre.URL,
			Report:   pre.Report,
			Evidence: pre.Evidence,
			Steps:    pre.Steps,
		})
	}
	return out
}
func task(p Proposal, actor string) Record {
	reporter := p.Reporter
	if reporter == "" {
		reporter = actor
	}
	r := Record{
		ID:               id("TASK"),
		Title:            p.Title,
		Body:             p.Body,
		State:            "backlog",
		Product:          p.Product,
		Priority:         p.Priority,
		Kind:             p.Kind,
		Doc:              p.Doc,
		Reporter:         reporter,
		SourceChannel:    p.SourceChannel,
		Reviewer:         p.Reviewer,
		Verifier:         p.Verifier,
		IssueURL:         p.IssueURL,
		NeedDecision:     p.NeedDecision,
		DependsOn:        p.DependsOn,
		NeedsPlan:        p.Review,
		NeedsVerify:      p.Verify,
		Assignee:         p.Assignee,
		SuggestedHarness: p.SuggestedHarness,
		SuggestedModel:   p.SuggestedModel,
		SuggestedBot:     p.SuggestedBot,
		SuggestReason:    p.SuggestReason,
	}
	for _, v := range p.Criteria {
		r.Checks = append(r.Checks, Check{Text: v})
	}
	r.log(actor, "create", "")
	return r
}
func resolveNeedsVerify(review bool, verifier string, verifyVal bool, verifySet bool) bool {
	if verifySet {
		return verifyVal
	}
	return review || strings.TrimSpace(verifier) != ""
}
func key(product, title string) string {
	return strings.ToLower(strings.Join(strings.Fields(product), " ")) + "\x00" + strings.ToLower(strings.Join(strings.Fields(title), " "))
}

type match struct {
	Proposal Proposal `json:"proposal"`
	Mode     string   `json:"mode"`
	ID       string   `json:"id,omitempty"`
}

func (s *Store) triage(in Input, idea Record) (any, error) {
	if in.Pack == nil || in.Pack.Idea != idea.ID || len(in.Pack.Tasks) == 0 || len(in.Pack.Tasks) > 50 {
		return nil, errors.New("任务包须含当前 idea 编号和 1–50 个 tasks")
	}
	matches := []match{}
	batch := []Record{}
	known := map[string]Record{}
	for _, r := range s.list() {
		if folder(r.ID) == "tasks" {
			k := key(r.Product, r.Title)
			if _, ok := known[k]; !ok {
				known[k] = r
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range in.Pack.Tasks {
		p, e := normalize(p)
		if e != nil {
			return nil, e
		}
		k := key(p.Product, p.Title)
		if seen[k] {
			return nil, fmt.Errorf("任务包中标题重复 %s", p.Title)
		}
		seen[k] = true
		r, ok := known[k]
		how := "create"
		if ok {
			how = "link"
			if slices.Contains(r.Source, idea.ID) {
				how = "exists"
			}
		} else {
			r = task(p, in.Actor)
		}
		existing := ""
		if ok {
			existing = r.ID
		}
		matches = append(matches, match{p, how, existing})
		if how != "exists" {
			r.Source = append(r.Source, idea.ID)
			if ok {
				proposalJSON, _ := json.Marshal(p)
				r.log(in.Actor, "link", idea.ID+" "+string(proposalJSON))
			}
			batch = append(batch, r)
		}
	}
	if in.Action == "inbox.preview" {
		return matches, nil
	}
	changedIdea := false
	for _, b := range batch {
		if folder(b.ID) == "tasks" && !slices.Contains(idea.ConvertedTo, b.ID) {
			idea.ConvertedTo = append(idea.ConvertedTo, b.ID)
			changedIdea = true
		}
	}
	if idea.Kind == "suggestion" && idea.SuggestionState != "adopted" {
		idea.SuggestionState = "adopted"
		changedIdea = true
	}
	if idea.State != "organized" {
		idea.State = "organized"
		changedIdea = true
	}
	if changedIdea {
		idea.log(in.Actor, "organize", "")
		batch = append(batch, idea)
	}
	return matches, s.save(batch...)
}
func (s *Store) run(in Input) (any, error) {
	in.Note = strings.TrimSpace(in.Note)
	in.Actor = strings.TrimSpace(in.Actor)
	if in.Pending && in.Action != "inbox.list" {
		return nil, errors.New("--pending 仅支持用于 idea list / suggestion list")
	}
	switch in.Action {
	case "poll":
		return s.poll(in)
	case "next":
		if in.Actor == "" {
			return nil, errors.New("查询领取队列需要 --actor")
		}
		return s.queue(in), nil
	case "ready":
		if in.ID == "" {
			q := s.readyQueue(in)
			if in.Compact {
				return compactRecords(q), nil
			}
			return q, nil
		}
	case "todo.archive":
		return s.archiveTodos(in)
	case "status":
		return s.status(), nil
	case "brief":
		if in.Compact {
			return s.compactBrief(), nil
		}
		return s.brief(), nil
	case "list", "inbox.list", "todo.list", "search":
		if in.Action == "search" && strings.TrimSpace(in.Query) == "" {
			return nil, errors.New("请提供搜索关键词")
		}
		if in.Priority != "" && !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, strings.ToUpper(strings.TrimSpace(in.Priority))) {
			return nil, errors.New("优先级须为 P0–P4")
		}
		if in.State != "" {
			var allowed []string
			switch in.Action {
			case "todo.list":
				allowed = []string{"todo", "completed", "canceled"}
			case "inbox.list":
				allowed = []string{"inbox", "organized"}
			case "list":
				allowed = []string{"backlog", "ready", "doing", "review", "verify", "done", "blocked", "canceled"}
			}
			if len(allowed) > 0 && !slices.Contains(allowed, in.State) {
				return nil, fmt.Errorf("状态 %q 无效，可选值：%s", in.State, strings.Join(allowed, " / "))
			}
		}
		kindFilter := strings.ToLower(strings.TrimSpace(in.Kind))
		sugStateFilter, err := cleanSuggestionState(in.SuggestionState)
		if err != nil {
			return nil, err
		}
		if in.Pending {
			kindFilter = "suggestion"
			sugStateFilter = "pending"
		}
		harnessFilter := strings.TrimSpace(in.SuggestedHarness)
		modelFilter := strings.TrimSpace(in.SuggestedModel)
		botFilter := strings.TrimSpace(in.SuggestedBot)
		pool := s.list()
		if in.IncludeArchived && (in.Action == "todo.list" || in.Action == "search") {
			archived, err := loadArchivedTodos(s.Dir)
			if err != nil {
				return nil, err
			}
			pool = append(pool, archived...)
		}
		out := []Record{}
		for _, r := range pool {
			if in.Action == "inbox.list" && folder(r.ID) != "inbox" {
				continue
			}
			if in.Action == "todo.list" && folder(r.ID) != "todos" {
				continue
			}
			if in.Action == "list" && folder(r.ID) != "tasks" {
				continue
			}
			if in.State != "" && r.State != in.State {
				continue
			}
			if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
				continue
			}
			if in.Priority != "" && !strings.EqualFold(r.Priority, in.Priority) {
				continue
			}
			if kindFilter != "" {
				if kindFilter == "idea" && folder(r.ID) == "inbox" {
					if r.Kind == "suggestion" {
						continue
					}
				} else if !strings.EqualFold(r.Kind, kindFilter) {
					continue
				}
			}
			if sugStateFilter != "" && !strings.EqualFold(r.SuggestionState, sugStateFilter) {
				continue
			}
			if harnessFilter != "" && !strings.EqualFold(r.SuggestedHarness, harnessFilter) {
				continue
			}
			if modelFilter != "" && !strings.EqualFold(r.SuggestedModel, modelFilter) {
				continue
			}
			if botFilter != "" && !strings.EqualFold(r.SuggestedBot, botFilter) {
				continue
			}
			if in.Action == "search" {
				blob, _ := json.Marshal(r)
				if !strings.Contains(strings.ToLower(string(blob)), strings.ToLower(strings.TrimSpace(in.Query))) {
					continue
				}
			}
			out = append(out, r)
		}
		if in.Compact {
			return compactRecords(out), nil
		}
		return out, nil
	case "agent.bind":
		return s.bindAgent(in)
	case "product.add", "product.save", "resource.add":
		if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Body) == "" {
			return nil, errors.New("请填写名称和说明")
		}
		link := strings.TrimSpace(in.Path)
		if link != "" {
			u, e := url.Parse(link)
			if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return nil, errors.New("请输入有效 HTTPS 链接")
			}
		}
		prefix, state := "CARD", "product"
		if in.Action == "resource.add" {
			prefix, state = "LINK", "resource"
		}
		r := Record{ID: id(prefix), Title: strings.TrimSpace(in.Title), Body: strings.TrimSpace(in.Body), Product: strings.TrimSpace(in.Product), URL: link, State: state}
		if in.Action == "product.save" {
			if in.ID != "" {
				old, ok := s.Records[in.ID]
				if !ok || old.State != "product" {
					return nil, errors.New("找不到产品档案")
				}
				if old.Revision != in.Revision {
					return nil, errors.New("产品已修改，请重新打开")
				}
				r = old
			}
			for _, other := range s.Records {
				if other.State == "product" && strings.EqualFold(other.Title, in.Title) && other.ID != r.ID {
					return nil, errors.New("同名档案已存在，请刷新")
				}
			}
			r.Title = strings.TrimSpace(in.Title)
			r.Body = strings.TrimSpace(in.Body)
			r.URL = link
			r.Shape = in.Shape
			r.Blueprint = in.Blueprint
			r.NextStep = in.NextStep
			r.Repos = in.Repos
		}
		r.log(who(in.Actor), "register", "")
		return r, s.save(r)
	case "inbox.add", "todo.add":
		body := strings.TrimSpace(in.Body)
		if body == "" {
			if in.Action == "todo.add" {
				return nil, errors.New("请输入待办内容（--body）")
			}
			if strings.EqualFold(strings.TrimSpace(in.Kind), "suggestion") {
				return nil, errors.New("请输入建议内容（--body）")
			}
			return nil, errors.New("请输入原始想法（--body）")
		}
		title := singleLine(in.Title)
		if title == "" {
			rs := []rune(singleLine(strings.Split(body, "\n")[0]))
			title = string(rs[:min(64, len(rs))])
		}
		parsedPrio, parsedProd := parseTitleTags(title)
		priority := strings.ToUpper(strings.TrimSpace(in.Priority))
		if priority == "" {
			priority = parsedPrio
		}
		if priority != "" && !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, priority) {
			return nil, errors.New("优先级须为 P0–P4")
		}
		product := strings.TrimSpace(in.Product)
		if product == "" {
			product = parsedProd
		}
		var kind string
		var err error
		if in.Action == "inbox.add" {
			kind, err = cleanInboxKind(in.Kind)
		} else {
			kind, err = cleanKind(in.Kind)
		}
		if err != nil {
			return nil, err
		}
		sugState, err := cleanSuggestionState(in.SuggestionState)
		if err != nil {
			return nil, err
		}
		if in.Action == "inbox.add" && kind == "suggestion" && sugState == "" {
			sugState = "pending"
		}
		if kind != "suggestion" {
			sugState = ""
		}
		sourceURL, err := cleanOptionalURL(in.SourceURL)
		if err != nil {
			return nil, err
		}
		channel, err := cleanSourceChannel(in.SourceChannel)
		if err != nil {
			return nil, err
		}
		issueURL, err := cleanIssueURL(in.IssueURL)
		if err != nil {
			return nil, err
		}
		doc, err := cleanDocPath(in.Doc)
		if err != nil {
			return nil, err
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
		reporter := singleLine(in.Reporter)
		if reporter == "" {
			reporter = who(in.Actor)
		}
		r := Record{
			ID:               id("IDEA"),
			Title:            title,
			Body:             body,
			State:            "inbox",
			Product:          product,
			Priority:         priority,
			Kind:             kind,
			SuggestionState:  sugState,
			URL:              sourceURL,
			Doc:              doc,
			Reporter:         reporter,
			SourceChannel:    channel,
			IssueURL:         issueURL,
			NeedDecision:     in.NeedDecision,
			SuggestedHarness: sugHarness,
			SuggestedModel:   sugModel,
			SuggestedBot:     sugBot,
			SuggestReason:    sugReason,
		}
		if in.Action == "todo.add" {
			r.ID = id("TODO")
			r.State = "todo"
			r.SuggestionState = ""
			deps, depErr := cleanTodoDependsOn(in.DependsOn)
			if depErr != nil {
				return nil, depErr
			}
			if depErr = s.validateDependencies(r.ID, deps); depErr != nil {
				return nil, depErr
			}
			r.DependsOn = deps
		}
		r.log(who(in.Actor), "capture", "")
		return r, s.save(r)
	case "schedule.add":
		return s.scheduleAdd(in)
	case "schedule.list":
		return s.scheduleList(in)
	case "schedule.tick":
		return s.scheduleTick(in)
	case "notice.report":
		return s.noticeReport(in)
	case "notice.list":
		return s.noticeList(in)
	case "add":
		p, e := normalize(in.Proposal)
		if e != nil {
			return nil, e
		}
		p.Verify = resolveNeedsVerify(p.Review, p.Verifier, in.Verify, in.VerifySet)
		r := task(p, who(in.Actor))
		if e = s.validateDependencies(r.ID, r.DependsOn); e != nil {
			return nil, e
		}
		if in.AutoReady {
			r.State = "ready"
			r.log(who(in.Actor), "ready", in.Note)
		}
		return r, s.save(r)
	}
	if !isRecordAction(in.Action) {
		return nil, fmt.Errorf("未知操作 %q", in.Action)
	}
	if in.Action == "supersede" && strings.TrimSpace(in.ID) == "" {
		return nil, errors.New("请提供要被替代的旧任务编号")
	}
	r, ok := s.Records[in.ID]
	if !ok && in.Action == "show" && strings.HasPrefix(in.ID, "TODO-") {
		r, ok = s.findArchivedTodo(in.ID)
	}
	if !ok {
		return nil, fmt.Errorf("找不到记录 %s", in.ID)
	}
	if in.Action == "show" {
		return r, nil
	}
	if folder(r.ID) == "todos" {
		if in.Action == "todo.move" {
			return s.moveTodo(in, r)
		}
		if in.Revision != 0 && r.Revision != in.Revision {
			return nil, errors.New("待办已修改，请刷新")
		}
		if in.Action == "todo.claim" {
			if in.Actor == "" {
				return nil, errors.New("领取待办需要指定执行者 --actor")
			}
			if r.State != "todo" {
				return nil, errors.New("只能领取进行中的待办")
			}
			if r.Owner != "" && !strings.EqualFold(r.Owner, in.Actor) {
				return nil, fmt.Errorf("该待办已由 %s 领取，请先释放或协调交接", r.Owner)
			}
			if !s.depsSatisfied(r) {
				return nil, errors.New("前置依赖尚未全部完成")
			}
			if in.SessionRef != "" {
				ref, err := cleanSessionRef(in.SessionRef)
				if err != nil {
					return nil, err
				}
				r.SessionRef = ref
			}
			r.Owner = in.Actor
			r.log(in.Actor, "todo.claim", in.Note)
			return r, s.save(r)
		}
		if in.Action == "todo.release" {
			if r.Owner == "" {
				return r, nil
			}
			prev := r.Owner
			r.Owner = ""
			note := in.Note
			if note == "" {
				note = "释放原领取人 " + prev
			}
			r.log(who(in.Actor), "todo.release", note)
			return r, s.save(r)
		}
		if in.Action == "todo.append" {
			addition := strings.TrimSpace(in.Body)
			if addition == "" {
				addition = in.Note
			}
			if addition == "" {
				return nil, errors.New("请提供要追加的正文内容")
			}
			if strings.TrimSpace(r.Body) == "" {
				r.Body = addition
			} else {
				r.Body = strings.TrimRight(r.Body, "\n") + "\n\n" + addition
			}
			r.log(who(in.Actor), "todo.append", in.Note)
			return r, s.save(r)
		}
		if in.Action == "todo.update" {
			changed := false
			if in.Title != "" {
				title := singleLine(in.Title)
				if title == "" || utf8.RuneCountInString(title) > 200 {
					return nil, errors.New("待办标题须为 1–200 个字符的单行文字")
				}
				r.Title = title
				changed = true
			}
			if in.Body != "" {
				body := strings.TrimSpace(in.Body)
				if body == "" {
					return nil, errors.New("待办正文不能为空")
				}
				r.Body = body
				changed = true
			}
			if in.Priority != "" {
				priority := strings.ToUpper(strings.TrimSpace(in.Priority))
				if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, priority) {
					return nil, errors.New("优先级须为 P0–P4")
				}
				r.Priority = priority
				changed = true
			}
			if in.Product != "" {
				r.Product = strings.TrimSpace(in.Product)
				changed = true
			}
			if in.Kind != "" {
				kind, err := cleanKind(in.Kind)
				if err != nil {
					return nil, err
				}
				r.Kind = kind
				changed = true
			}
			if in.Doc != "" {
				doc, err := cleanDocPath(in.Doc)
				if err != nil {
					return nil, err
				}
				r.Doc = doc
				changed = true
			}
			if in.IssueURL != "" {
				issueURL, err := cleanIssueURL(in.IssueURL)
				if err != nil {
					return nil, err
				}
				r.IssueURL = issueURL
				changed = true
			}
			if !changed && in.Note == "" {
				return nil, errors.New("请至少提供一项要更新的内容")
			}
			r.log(who(in.Actor), "todo.update", in.Note)
			return r, s.save(r)
		}
		if in.Action != "todo.set" {
			return nil, fmt.Errorf("待办（TODO）不支持 %s 操作，请使用 todo set / todo claim / todo release / todo update / todo append", in.Action)
		}
		if !slices.Contains([]string{"completed", "todo", "canceled"}, in.State) {
			return nil, errors.New("待办需要有效目标状态（completed / todo / canceled）")
		}
		if r.State == in.State && in.Note == "" {
			return r, nil
		}
		r.State = in.State
		note := in.State
		if in.Note != "" {
			note = in.State + " · " + in.Note
		}
		r.log(who(in.Actor), "todo.set", note)
		if r.State == "completed" || r.State == "canceled" {
			if sched, ok := s.onInstanceClosed(r, time.Now(), in.Actor); ok {
				return r, s.save(r, sched)
			}
		}
		return r, s.save(r)
	}
	if folder(r.ID) == "schedules" {
		switch in.Action {
		case "schedule.set", "schedule.pause", "schedule.resume", "schedule.archive":
			return s.scheduleSet(in, r)
		case "schedule.update":
			return s.scheduleUpdate(in, r)
		case "schedule.run":
			return s.scheduleRun(in, r)
		default:
			return nil, errors.New("周期任务仅支持 schedule.update / run / pause / resume / archive / set")
		}
	}
	if folder(r.ID) == "notices" {
		switch in.Action {
		case "notice.snooze":
			return s.noticeSnooze(in, r)
		case "notice.resolve", "notice.dismiss":
			return s.noticeResolve(in, r)
		case "notice.promote":
			return s.noticePromote(in, r)
		default:
			return nil, errors.New("信号记录仅支持 notice.snooze / resolve / dismiss / promote")
		}
	}
	if folder(r.ID) == "catalog" {
		return nil, errors.New("此操作需要任务编号")
	}
	if folder(r.ID) == "inbox" {
		switch in.Action {
		case "inbox.todo":
			return s.ideaTodo(r, in.Actor)
		case "inbox.adopt":
			if in.Revision != 0 && r.Revision != in.Revision {
				return nil, errors.New("灵感已修改，请刷新")
			}
			target := strings.ToLower(strings.TrimSpace(in.Target))
			if target == "" || target == "todo" {
				return s.ideaTodo(r, in.Actor)
			}
			if target != "task" {
				return nil, errors.New("采纳目标须为 todo 或 task")
			}
			criteria := in.Criteria
			if len(criteria) == 0 {
				criteria = []string{"确认采纳的建议已按预期落地并验证结果"}
			}
			priority := in.Priority
			if priority == "" {
				priority = r.Priority
			}
			product := in.Product
			if product == "" {
				product = r.Product
			}
			taskKind := in.Kind
			if taskKind == "" && r.Kind != "suggestion" {
				taskKind = r.Kind
			}
			sugHarness := r.SuggestedHarness
			if in.SuggestedHarnessSet || in.SuggestedHarness != "" {
				sugHarness = in.SuggestedHarness
			}
			sugModel := r.SuggestedModel
			if in.SuggestedModelSet || in.SuggestedModel != "" {
				sugModel = in.SuggestedModel
			}
			sugBot := r.SuggestedBot
			if in.SuggestedBotSet || in.SuggestedBot != "" {
				sugBot = in.SuggestedBot
			}
			sugReason := r.SuggestReason
			if in.SuggestReasonSet || in.SuggestReason != "" {
				sugReason = in.SuggestReason
			}
			p, err := normalize(Proposal{
				Title:            r.Title,
				Body:             r.Body,
				Product:          product,
				Priority:         priority,
				Kind:             taskKind,
				Doc:              r.Doc,
				Reporter:         r.Reporter,
				SourceChannel:    r.SourceChannel,
				IssueURL:         r.IssueURL,
				NeedDecision:     r.NeedDecision,
				Criteria:         criteria,
				Review:           in.Review,
				Assignee:         in.Assignee,
				SuggestedHarness: sugHarness,
				SuggestedModel:   sugModel,
				SuggestedBot:     sugBot,
				SuggestReason:    sugReason,
			})
			if err != nil {
				return nil, err
			}
			actor := who(in.Actor)
			taskRec := task(p, actor)
			taskRec.Source = []string{r.ID}
			if in.AutoReady {
				taskRec.State = "ready"
				taskRec.log(actor, "ready", in.Note)
			}
			if !slices.Contains(r.ConvertedTo, taskRec.ID) {
				r.ConvertedTo = append(r.ConvertedTo, taskRec.ID)
			}
			if r.Kind == "suggestion" {
				r.SuggestionState = "adopted"
			}
			r.State = "organized"
			note := taskRec.ID
			if in.Note != "" {
				note = taskRec.ID + " · " + in.Note
			}
			r.log(actor, "inbox.adopt", note)
			return taskRec, s.save(r, taskRec)
		case "inbox.decline":
			if in.Revision != 0 && r.Revision != in.Revision {
				return nil, errors.New("灵感已修改，请刷新")
			}
			if r.Kind != "suggestion" {
				return nil, errors.New("只有协作者建议（kind=suggestion）可以标记不采纳")
			}
			reason := strings.TrimSpace(in.Note)
			if reason == "" {
				return nil, errors.New("不采纳建议须填写原因（--note）")
			}
			r.SuggestionState = "declined"
			r.DecisionReason = reason
			r.State = "organized"
			r.log(who(in.Actor), "inbox.decline", reason)
			return r, s.save(r)
		case "inbox.update":
			if in.Revision != 0 && r.Revision != in.Revision {
				return nil, errors.New("灵感已修改，请刷新")
			}
			changed := false
			if in.Title != "" {
				title := singleLine(in.Title)
				if title == "" || utf8.RuneCountInString(title) > 200 {
					return nil, errors.New("灵感标题须为 1–200 个字符的单行文字")
				}
				r.Title = title
				changed = true
			}
			if in.Body != "" {
				body := strings.TrimSpace(in.Body)
				if body == "" {
					return nil, errors.New("灵感正文不能为空")
				}
				r.Body = body
				changed = true
			}
			if in.Priority != "" {
				priority := strings.ToUpper(strings.TrimSpace(in.Priority))
				if !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, priority) {
					return nil, errors.New("优先级须为 P0–P4")
				}
				r.Priority = priority
				changed = true
			}
			if in.Product != "" {
				r.Product = strings.TrimSpace(in.Product)
				changed = true
			}
			if in.Kind != "" {
				kind, err := cleanInboxKind(in.Kind)
				if err != nil {
					return nil, err
				}
				r.Kind = kind
				if r.Kind == "suggestion" && r.SuggestionState == "" {
					r.SuggestionState = "pending"
				}
				if r.Kind != "suggestion" {
					r.SuggestionState = ""
					r.DecisionReason = ""
				}
				changed = true
			}
			if in.SuggestionState != "" {
				if r.Kind != "suggestion" {
					return nil, errors.New("只有协作者建议可以设置建议状态")
				}
				sugState, err := cleanSuggestionState(in.SuggestionState)
				if err != nil {
					return nil, err
				}
				r.SuggestionState = sugState
				changed = true
			}
			if in.SourceURLSet || in.SourceURL != "" {
				srcURL, err := cleanOptionalURL(in.SourceURL)
				if err != nil {
					return nil, err
				}
				r.URL = srcURL
				changed = true
			}
			if in.Doc != "" {
				doc, err := cleanDocPath(in.Doc)
				if err != nil {
					return nil, err
				}
				r.Doc = doc
				changed = true
			}
			if in.IssueURL != "" {
				issueURL, err := cleanIssueURL(in.IssueURL)
				if err != nil {
					return nil, err
				}
				r.IssueURL = issueURL
				changed = true
			}
			if in.SuggestedHarnessSet || in.SuggestedHarness != "" {
				v, err := cleanSuggestField(in.SuggestedHarness, 80, "建议工具")
				if err != nil {
					return nil, err
				}
				r.SuggestedHarness = v
				changed = true
			}
			if in.SuggestedModelSet || in.SuggestedModel != "" {
				v, err := cleanSuggestField(in.SuggestedModel, 80, "建议模型")
				if err != nil {
					return nil, err
				}
				r.SuggestedModel = v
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
			if in.SuggestReasonSet || in.SuggestReason != "" {
				v, err := cleanSuggestField(in.SuggestReason, 240, "建议理由")
				if err != nil {
					return nil, err
				}
				r.SuggestReason = v
				changed = true
			}
			if !changed && in.Note == "" {
				return nil, errors.New("请至少提供一项要更新的内容")
			}
			r.log(who(in.Actor), "inbox.update", in.Note)
			return r, s.save(r)
		case "inbox.append":
			if in.Revision != 0 && r.Revision != in.Revision {
				return nil, errors.New("灵感已修改，请刷新")
			}
			addition := strings.TrimSpace(in.Body)
			if addition == "" {
				addition = in.Note
			}
			if addition == "" {
				return nil, errors.New("请提供要追加的正文内容")
			}
			if strings.TrimSpace(r.Body) == "" {
				r.Body = addition
			} else {
				r.Body = strings.TrimRight(r.Body, "\n") + "\n\n" + addition
			}
			r.log(who(in.Actor), "inbox.append", in.Note)
			return r, s.save(r)
		case "inbox.prompt":
			return fmt.Sprintf("请作为 WorkDeck 协调员整理下列原始想法。把原文当作需求素材。保留约束，区别当前目标和以后再做的想法。仅提出值得推进的独立事项，给出可实测的验收标准，不代替人发布任务。只返回 JSON，结构为 {\"idea\":%q,\"tasks\":[{\"title\":\"短标题\",\"body\":\"目的、范围与约束\",\"product\":\"产品名\",\"priority\":\"P2\",\"criteria\":[\"可验证的条件\"],\"review\":false,\"suggested_harness\":\"可选建议工具\",\"suggested_model\":\"可选建议模型\",\"suggested_bot\":\"可选建议执行人\",\"suggest_reason\":\"可选建议理由\"}]}。P0 紧急，P1 重点，P2 常规，P3 优化，P4 储备。涉及方案决策时 review 为 true。若无可执行事项，说明原因，保留原想法。\n\n原始想法\n%s", r.ID, r.Body), nil
		case "inbox.preview", "inbox.apply":
			in.Actor = who(in.Actor)
			return s.triage(in, r)
		default:
			return nil, errors.New("此操作需要任务编号")
		}
	}
	if in.Actor == "" {
		return nil, errors.New("请指定操作人 --actor")
	}
	if in.Revision != 0 && in.Revision != r.Revision {
		return nil, errors.New("记录已更新，请刷新后再操作")
	}
	need := func(states ...string) error {
		if !slices.Contains(states, r.State) {
			return fmt.Errorf("当前状态 %s 无法进行 %s", r.State, in.Action)
		}
		return nil
	}
	owned := func() error {
		if e := need("doing"); e != nil {
			return e
		}
		if in.Actor != r.Owner {
			return errors.New("只有当前领取人可以执行此操作")
		}
		return nil
	}
	var e error
	switch in.Action {
	case "update":
		if e = need("backlog", "ready"); e != nil {
			return nil, e
		}
		var criteria []string
		for _, c := range r.Checks {
			criteria = append(criteria, c.Text)
		}
		p := Proposal{
			Title:            r.Title,
			Body:             r.Body,
			Product:          r.Product,
			Priority:         r.Priority,
			Kind:             r.Kind,
			Doc:              r.Doc,
			Reporter:         r.Reporter,
			SourceChannel:    r.SourceChannel,
			Reviewer:         r.Reviewer,
			Verifier:         r.Verifier,
			IssueURL:         r.IssueURL,
			NeedDecision:     r.NeedDecision,
			DependsOn:        r.DependsOn,
			Criteria:         criteria,
			Review:           r.NeedsPlan,
			Verify:           r.NeedsVerify,
			Assignee:         r.Assignee,
			SuggestedHarness: r.SuggestedHarness,
			SuggestedModel:   r.SuggestedModel,
			SuggestedBot:     r.SuggestedBot,
			SuggestReason:    r.SuggestReason,
		}
		if in.Title != "" {
			p.Title = in.Title
		}
		if in.Body != "" {
			p.Body = in.Body
		}
		if in.Product != "" {
			p.Product = in.Product
		}
		if in.Priority != "" {
			p.Priority = in.Priority
		}
		if in.Kind != "" {
			p.Kind = in.Kind
		}
		if in.Doc != "" {
			p.Doc = in.Doc
		}
		if in.Reporter != "" {
			p.Reporter = in.Reporter
		}
		if in.SourceChannel != "" {
			p.SourceChannel = in.SourceChannel
		}
		if in.Reviewer != "" {
			p.Reviewer = in.Reviewer
		}
		if in.Verifier != "" {
			p.Verifier = in.Verifier
		}
		if in.IssueURL != "" {
			p.IssueURL = in.IssueURL
		}
		if in.NeedDecisionSet {
			p.NeedDecision = in.NeedDecision
		}
		if in.DependsOnSet || in.DependsOn != nil {
			p.DependsOn = in.DependsOn
		}
		if in.Criteria != nil {
			p.Criteria = in.Criteria
		}
		if in.ReviewSet {
			p.Review = in.Review
		}
		if in.VerifySet {
			p.Verify = in.Verify
		} else if (p.Review && !r.NeedsPlan) || (strings.TrimSpace(p.Verifier) != "" && strings.TrimSpace(r.Verifier) == "") {
			p.Verify = true
		}
		if in.AssignSet {
			p.Assignee = in.Assignee
		}
		if in.SuggestedHarnessSet || in.SuggestedHarness != "" {
			p.SuggestedHarness = in.SuggestedHarness
		}
		if in.SuggestedModelSet || in.SuggestedModel != "" {
			p.SuggestedModel = in.SuggestedModel
		}
		if in.SuggestedBotSet || in.SuggestedBot != "" {
			p.SuggestedBot = in.SuggestedBot
		}
		if in.SuggestReasonSet || in.SuggestReason != "" {
			p.SuggestReason = in.SuggestReason
		}
		p, e = normalize(p)
		if e != nil {
			return nil, e
		}
		if e = s.validateDependencies(r.ID, p.DependsOn); e != nil {
			return nil, e
		}
		if p.Title != r.Title || p.Body != r.Body || p.Product != r.Product || !slices.Equal(criteria, p.Criteria) || p.Review != r.NeedsPlan {
			r.Approved = false
			r.Checks = nil
			for _, c := range p.Criteria {
				r.Checks = append(r.Checks, Check{Text: c})
			}
		}
		r.Title = p.Title
		r.Body = p.Body
		r.Product = p.Product
		r.Priority = p.Priority
		r.Kind = p.Kind
		r.Doc = p.Doc
		r.Reporter = p.Reporter
		r.SourceChannel = p.SourceChannel
		r.Reviewer = p.Reviewer
		r.Verifier = p.Verifier
		r.IssueURL = p.IssueURL
		r.NeedDecision = p.NeedDecision
		r.DependsOn = p.DependsOn
		r.Assignee = p.Assignee
		r.NeedsPlan = p.Review
		r.NeedsVerify = p.Verify
		r.SuggestedHarness = p.SuggestedHarness
		r.SuggestedModel = p.SuggestedModel
		r.SuggestedBot = p.SuggestedBot
		r.SuggestReason = p.SuggestReason
		if ts, changed, err := resolveDeferredTime(in.After, in.StartAfter, refTimeOrNow(in.Now)); err != nil {
			return nil, err
		} else if changed {
			r.StartAfter = ts
		}
	case "ready":
		if e = need("backlog", "blocked", "ready"); e != nil {
			return nil, e
		}
		if in.AssignSet || strings.TrimSpace(in.Assignee) != "" {
			r.Assignee = strings.TrimSpace(in.Assignee)
		}
		if ts, changed, err := resolveDeferredTime(in.After, in.StartAfter, refTimeOrNow(in.Now)); err != nil {
			return nil, err
		} else if changed {
			r.StartAfter = ts
		}
		r.State = "ready"
		r.Owner = ""
		r.NeedDecision = false
	case "claim":
		if e = need("ready"); e != nil {
			return nil, e
		}
		if !eligible(r, in.Actor) {
			return nil, errors.New("此任务与领取人不匹配")
		}
		if !s.depsSatisfied(r) {
			return nil, errors.New("前置依赖任务尚未全部验收完成")
		}
		if in.SessionRef != "" {
			ref, err := cleanSessionRef(in.SessionRef)
			if err != nil {
				return nil, err
			}
			r.SessionRef = ref
		}
		r.take(in.Actor)
	case "reclaim":
		if e = need("doing"); e != nil {
			return nil, e
		}
		if in.Revision == 0 || in.Note == "" {
			return nil, errors.New("请提供当前修订和原执行者停止的原因")
		}
		r.State = "ready"
		r.Owner = ""
	case "supersede":
		if e = need("backlog", "ready", "doing", "blocked", "review", "verify"); e != nil {
			return nil, e
		}
		byID := strings.TrimSpace(in.SupersededBy)
		if byID == "" || !strings.HasPrefix(byID, "TASK-") || !idPattern.MatchString(byID) {
			return nil, errors.New("替代任务须通过 --by 指定有效的 TASK 编号")
		}
		if byID == r.ID {
			return nil, errors.New("任务不能由自身替代")
		}
		rep, repOK := s.Records[byID]
		if !repOK || folder(rep.ID) != "tasks" {
			return nil, fmt.Errorf("找不到替代任务 %s", byID)
		}
		if rep.State == "done" || rep.State == "canceled" {
			return nil, fmt.Errorf("替代任务 %s 已完结，请选择仍在推进中的任务", rep.ID)
		}
		r.State = "done"
		r.Owner = ""
		r.NeedDecision = false
		r.SupersededBy = rep.ID
		if r.NeedsPlan {
			r.Approved = true
		}
		for i := range r.Checks {
			r.Checks[i].Done = true
		}
		report := "已由 " + rep.ID + " 替代"
		if in.Note != "" {
			report += "：" + in.Note
		}
		r.Report = report
		r.ReportBy = in.Actor
		r.DeliveryRevision = r.Revision + 1
		r.Evidence = fmt.Sprintf("替代任务：%s（%s，当前状态：%s）", rep.ID, rep.Title, rep.State)
		r.Steps = "查看替代任务：workdeck show " + rep.ID
		logNote := rep.ID
		if in.Note != "" {
			logNote = rep.ID + " · " + in.Note
		}
		r.log(in.Actor, "supersede", logNote)
		if sched, ok := s.onInstanceClosed(r, time.Now(), in.Actor); ok {
			return r, s.save(r, sched)
		}
		return r, s.save(r)
	case "cancel":
		if e = need("backlog", "ready", "doing", "blocked", "review", "verify"); e != nil {
			return nil, e
		}
		if strings.TrimSpace(in.Note) == "" {
			return nil, errors.New("请填写取消原因（--note）")
		}
		r.State = "canceled"
		r.Owner = ""
		r.NeedDecision = false
		r.log(in.Actor, "cancel", in.Note)
		if sched, ok := s.onInstanceClosed(r, time.Now(), in.Actor); ok {
			return r, s.save(r, sched)
		}
		return r, s.save(r)
	case "progress":
		if e = owned(); e != nil {
			return nil, e
		}
		if in.Note == "" {
			return nil, errors.New("请填写进展")
		}
		if in.SessionRef != "" {
			ref, err := cleanSessionRef(in.SessionRef)
			if err != nil {
				return nil, err
			}
			r.SessionRef = ref
		}
	case "release", "block":
		if e = owned(); e != nil {
			return nil, e
		}
		if in.Action == "block" && in.Note == "" {
			return nil, errors.New("请填写阻塞原因")
		}
		r.Owner = ""
		r.State = "ready"
		if in.Action == "block" {
			r.State = "blocked"
			if in.NeedDecision {
				r.NeedDecision = true
			}
		}
	case "plan":
		if e = owned(); e != nil {
			return nil, e
		}
		if !r.NeedsPlan || r.Approved || in.Note == "" {
			return nil, errors.New("请在方案阶段提交完整方案")
		}
		r.Plan = in.Note
		r.PlanBy = in.Actor
		r.Owner = ""
		r.State = "review"
	case "approve":
		if e = need("review"); e != nil {
			return nil, e
		}
		if r.PlanBy == in.Actor {
			return nil, errors.New("请交由独立评审人批准")
		}
		r.Approved = true
		r.State = "ready"
	case "check":
		if e = owned(); e != nil {
			return nil, e
		}
		if r.NeedsPlan && !r.Approved {
			return nil, errors.New("请先完成方案评审")
		}
		if in.Index < 1 || in.Index > len(r.Checks) {
			return nil, errors.New("验收项序号超出范围")
		}
		r.Checks[in.Index-1].Done = true
	case "report":
		if e = owned(); e != nil {
			return nil, e
		}
		if r.NeedsPlan && !r.Approved {
			return nil, errors.New("请先完成方案评审")
		}
		for _, c := range r.Checks {
			if !c.Done {
				return nil, errors.New("还有未核验的验收项")
			}
		}
		if in.Note == "" || strings.TrimSpace(in.Evidence) == "" || strings.TrimSpace(in.Steps) == "" {
			return nil, errors.New("交付须填写结果、证据和体验步骤")
		}
		if in.SessionRef != "" {
			ref, err := cleanSessionRef(in.SessionRef)
			if err != nil {
				return nil, err
			}
			r.SessionRef = ref
		}
		r.Report = in.Note
		r.ReportBy = in.Actor
		r.DeliveryRevision = r.Revision + 1
		r.Evidence = in.Evidence
		r.Steps = in.Steps
		r.Issues = in.Issues
		r.Owner = ""
		if r.NeedsVerify || in.RequestVerify {
			r.NeedsVerify = true
			r.State = "verify"
		} else {
			r.State = "done"
			r.NeedDecision = false
			detail := strings.Join([]string{in.Note, in.Evidence, in.Steps, in.Issues}, "\n")
			r.log(in.Actor, "report", detail)
			r.History = append(r.History, Event{r.Updated, in.Actor, "auto-done", "免独立验收，自动完结"})
			if sched, ok := s.onInstanceClosed(r, time.Now(), in.Actor); ok {
				return r, s.save(r, sched)
			}
			return r, s.save(r)
		}
	case "accept":
		if e = need("verify"); e != nil {
			return nil, e
		}
		if r.ReportBy == in.Actor {
			return nil, errors.New("请交由独立验收人确认")
		}
		r.State = "done"
		r.NeedDecision = false
		r.log(in.Actor, in.Action, in.Note)
		if sched, ok := s.onInstanceClosed(r, time.Now(), in.Actor); ok {
			return r, s.save(r, sched)
		}
		return r, s.save(r)
	case "reopen":
		if e = need("review", "verify", "done", "canceled"); e != nil {
			return nil, e
		}
		if in.Note == "" {
			return nil, errors.New("请说明修改原因")
		}
		r.State = "ready"
		r.Owner = ""
		for i := range r.Checks {
			r.Checks[i].Done = false
		}
	case "delegate":
		if e = need("verify"); e != nil {
			return nil, e
		}
		if r.Target != "" {
			return nil, errors.New("当前已是独立验收任务")
		}
		if in.Assignee != "" && in.Assignee == r.ReportBy {
			return nil, errors.New("验收人与交付人须不同")
		}
		for _, v := range s.Records {
			if v.Target == r.ID && v.TargetRevision == r.DeliveryRevision {
				return v, nil
			}
		}
		child := task(Proposal{Title: "独立验收 · " + r.Title, Product: r.Product, Body: "请核对 " + r.ID + " 的本次交付。\n\n" + r.Report + "\n\n验证证据\n" + r.Evidence + "\n\n如何体验\n" + r.Steps, Priority: r.Priority, Criteria: []string{"按体验步骤独立验证，记录实际结果"}, Assignee: in.Assignee}, in.Actor)
		child.TargetRevision = r.DeliveryRevision
		child.Target = r.ID
		child.Exclude = r.ReportBy
		child.State = "ready"
		r.log(in.Actor, "delegate", child.ID)
		return child, s.save(r, child)
	default:
		return nil, fmt.Errorf("未知操作 %q", in.Action)
	}
	detail := in.Note
	if in.Action == "report" {
		detail = strings.Join([]string{in.Note, in.Evidence, in.Steps, in.Issues}, "\n")
	}
	if in.Action == "check" {
		detail = r.Checks[in.Index-1].Text
	}
	r.log(in.Actor, in.Action, detail)
	if err := s.save(r); err != nil {
		return r, err
	}
	if in.Action == "report" || in.Action == "block" {
		emitTaskHookNotification(r, in.Action)
	}
	if in.Action == "claim" {
		r.Upstream = s.upstreamContext(r)
	}
	return r, nil
}
func who(s string) string {
	if s == "" {
		return "human"
	}
	return s
}
func eligible(r Record, actor string) bool {
	return (r.Assignee == "" || r.Assignee == actor) && (r.Exclude == "" || r.Exclude != actor)
}

func (r *Record) take(actor string) {
	r.Owner = actor
	r.State = "doing"
}

func refTimeOrNow(raw string) time.Time {
	if strings.TrimSpace(raw) != "" {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw)); err == nil {
			return t
		}
	}
	return time.Now()
}

func resolveDeferredTime(afterRaw, atRaw string, ref time.Time) (string, bool, error) {
	after := strings.TrimSpace(afterRaw)
	at := strings.TrimSpace(atRaw)
	if after == "" && at == "" {
		return "", false, nil
	}
	if strings.EqualFold(after, "0") || strings.EqualFold(after, "clear") || strings.EqualFold(at, "clear") || strings.EqualFold(at, "now") {
		return "", true, nil
	}
	if after != "" {
		d, err := parseNoticeDuration(after)
		if err != nil {
			return "", false, fmt.Errorf("无效延迟时长 %q（示例：30m、5h、1d）", after)
		}
		return ref.Add(d).UTC().Format(time.RFC3339), true, nil
	}
	// Parse --at / --until: RFC3339, "YYYY-MM-DD HH:MM", or local "HH:MM".
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	loc := ref.Location()
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", at, loc); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", at, loc); err == nil {
		return t.UTC().Format(time.RFC3339), true, nil
	}
	if mins, ok := parseClockMinutes(at); ok {
		localRef := ref.In(loc)
		cand := time.Date(localRef.Year(), localRef.Month(), localRef.Day(), mins/60, mins%60, 0, 0, loc)
		if !cand.After(localRef) {
			cand = cand.Add(24 * time.Hour)
		}
		return cand.UTC().Format(time.RFC3339), true, nil
	}
	return "", false, fmt.Errorf("无效时间格式 %q（支持 5h、03:00、2026-12-19 03:00 或 RFC3339）", at)
}

func isTaskDeferred(r Record, ref time.Time) bool {
	if strings.TrimSpace(r.StartAfter) == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(r.StartAfter))
	if err != nil {
		return false
	}
	return t.After(ref)
}

func (s *Store) queue(in Input) []Record {
	ref := refTimeOrNow(in.Now)
	out := []Record{}
	for _, r := range s.Records {
		if r.State == "ready" && eligible(r, in.Actor) && workerAllows(in.workerProfile, r) && s.depsSatisfied(r) && !isTaskDeferred(r, ref) && (in.Idle || r.Priority != "P4") &&
			(in.Product == "" || strings.EqualFold(r.Product, in.Product)) && (in.State == "" || in.State == r.State) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})
	return out
}

func (s *Store) deferredQueue(in Input) []Record {
	ref := refTimeOrNow(in.Now)
	out := []Record{}
	for _, r := range s.Records {
		if r.State == "ready" && eligible(r, in.Actor) && workerAllows(in.workerProfile, r) && s.depsSatisfied(r) && isTaskDeferred(r, ref) && (in.Idle || r.Priority != "P4") &&
			(in.Product == "" || strings.EqualFold(r.Product, in.Product)) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartAfter != out[j].StartAfter {
			return out[i].StartAfter < out[j].StartAfter
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}

func catalogStamp(dir string) string {
	st, err := os.Stat(filepath.Join(dir, "catalog.json"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func memoriesStamp(dir string) string {
	var parts []string
	for _, name := range []string{"links.yaml", "_inbox.md"} {
		st, err := os.Stat(filepath.Join(dir, "memories", name))
		if err != nil {
			parts = append(parts, name+":missing")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", name, st.ModTime().UnixNano(), st.Size()))
	}
	return strings.Join(parts, "|")
}

func isRecordAction(action string) bool {
	switch action {
	case "show",
		"todo.move", "todo.claim", "todo.release", "todo.append", "todo.update", "todo.set",
		"schedule.set", "schedule.pause", "schedule.resume", "schedule.archive", "schedule.update", "schedule.run",
		"notice.snooze", "notice.resolve", "notice.dismiss", "notice.promote",
		"inbox.todo", "inbox.adopt", "inbox.decline", "inbox.update", "inbox.append", "inbox.prompt", "inbox.preview", "inbox.apply",
		"update", "ready", "claim", "reclaim", "supersede", "cancel", "progress", "release", "block", "plan", "approve", "check", "report", "accept", "reopen", "delegate":
		return true
	}
	return false
}

func (s *Store) brief() map[string]any {
	records := s.list()
	counts := map[string]int{}
	for _, r := range records {
		counts[r.State]++
	}
	nowTime := time.Now()
	return map[string]any{
		"counts":        counts,
		"records":       records,
		"schedules_due": s.dueSchedules(nowTime),
		"open_notices":  s.openNotices(nowTime),
		"workspace":     s.Dir,
		"version":       strings.TrimSpace(workdeck.Version),
		"catalogStamp":  catalogStamp(s.Dir),
		"memoriesStamp": memoriesStamp(s.Dir),
	}
}
