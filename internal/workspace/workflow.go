package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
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
	verifySet        bool
	Assignee         string `json:"assignee,omitempty"`
	SuggestedHarness string `json:"suggested_harness,omitempty"`
	SuggestedModel   string `json:"suggested_model,omitempty"`
	SuggestedBot     string `json:"suggested_bot,omitempty"`
	SuggestReason    string `json:"suggest_reason,omitempty"`
	DiscoveryMode    string `json:"discovery_mode,omitempty"`
}
type Pack struct {
	Idea  string     `json:"idea"`
	Tasks []Proposal `json:"tasks"`
}

func (pk *Pack) UnmarshalJSON(data []byte) error {
	type rawProposal struct {
		Proposal
		Verify *bool `json:"verify,omitempty"`
	}
	var raw struct {
		Idea  string        `json:"idea"`
		Tasks []rawProposal `json:"tasks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	pk.Idea = raw.Idea
	pk.Tasks = make([]Proposal, len(raw.Tasks))
	for i, rp := range raw.Tasks {
		p := rp.Proposal
		if rp.Verify != nil {
			p.Verify = *rp.Verify
			p.verifySet = true
		}
		pk.Tasks[i] = p
	}
	return nil
}

type Input struct {
	ForceEarly    bool `json:"force_early,omitempty"`
	shared        bool
	schedulerHost string
	claimReceipt  string
	RequestID     string           `json:"request_id,omitempty"`
	Commit        string           `json:"commit,omitempty"`
	Ticket        string           `json:"ticket,omitempty"`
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
	DiscoveryModeSet    bool     `json:"-"`
	ProactiveOnly       bool     `json:"proactive,omitempty"`
	SourceURLSet        bool     `json:"-"`
	Action              string   `json:"action"`
	ID                  string   `json:"id,omitempty"`
	Actor               string   `json:"actor,omitempty"`
	Proposal
	Pack               *Pack    `json:"pack,omitempty"`
	Revision           int      `json:"revision,omitempty"`
	Note               string   `json:"note,omitempty"`
	Evidence           string   `json:"evidence,omitempty"`
	Steps              string   `json:"steps,omitempty"`
	Issues             string   `json:"issues,omitempty"`
	Index              int      `json:"index,omitempty"`
	Idle               bool     `json:"idle,omitempty"`
	Query              string   `json:"query,omitempty"`
	State              string   `json:"state,omitempty"`
	Path               string   `json:"path,omitempty"`
	SessionRef         string   `json:"session_ref,omitempty"`
	SourceURL          string   `json:"source_url,omitempty"`
	SuggestionState    string   `json:"suggestion_state,omitempty"`
	Target             string   `json:"target,omitempty"`
	ScheduleMode       string   `json:"schedule_mode,omitempty"`
	ScheduleSpec       string   `json:"schedule_spec,omitempty"`
	Timezone           string   `json:"timezone,omitempty"`
	MissPolicy         string   `json:"miss_policy,omitempty"`
	DispatchMode       string   `json:"dispatch_mode,omitempty"`
	HostTag            string   `json:"host_tag,omitempty"`
	AutoReady          bool     `json:"auto_ready,omitempty"`
	AutoReadySet       bool     `json:"-"`
	DueOnly            bool     `json:"due,omitempty"`
	DryRun             bool     `json:"dry_run,omitempty"`
	Notify             bool     `json:"notify,omitempty"`
	HostOffline        bool     `json:"host_offline,omitempty"`
	IncludeUnassigned  bool     `json:"include_unassigned,omitempty"`
	Now                string   `json:"now,omitempty"`
	Interval           int      `json:"interval,omitempty"`
	OlderThan          string   `json:"older_than,omitempty"`
	Quarter            string   `json:"quarter,omitempty"`
	IncludeArchived    bool     `json:"include_archived,omitempty"`
	SupersededBy       string   `json:"superseded_by,omitempty"`
	NoticeKey          string   `json:"notice_key,omitempty"`
	TagsSet            bool     `json:"-"`
	AddTags            []string `json:"add_tags,omitempty"`
	RemoveTags         []string `json:"remove_tags,omitempty"`
	Category           string   `json:"category,omitempty"`
	CategorySet        bool     `json:"-"`
	Score              int      `json:"score,omitempty"`
	ScoreSet           bool     `json:"-"`
	MinScore           int      `json:"min_score,omitempty"`
	CommentKind        string   `json:"comment_kind,omitempty"`
	Status             string   `json:"status,omitempty"`
	Severity           string   `json:"severity,omitempty"`
	SourceKind         string   `json:"source_kind,omitempty"`
	FailureThreshold   int      `json:"failure_threshold,omitempty"`
	SnoozeFor          string   `json:"snooze_for,omitempty"`
	Channel            string   `json:"channel,omitempty"`
	Compact            bool     `json:"compact,omitempty"`
	Pending            bool     `json:"pending,omitempty"`
	LinkID             string   `json:"link_id,omitempty"`
	InboxID            string   `json:"inbox_id,omitempty"`
	Tag                string   `json:"tag,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	Q                  string   `json:"q,omitempty"`
	BrokenOnly         bool     `json:"broken,omitempty"`
	Tier               string   `json:"tier,omitempty"`
	Plan               bool     `json:"plan,omitempty"`
	ReposAudit         bool     `json:"repos_audit,omitempty"`
	Limit              int      `json:"limit,omitempty"`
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
	LogSource          string   `json:"log_source,omitempty"`
	Tail               int      `json:"tail,omitempty"`
	Days               int      `json:"days,omitempty"`
	WithWorktree       bool     `json:"with_worktree,omitempty"`
	Repo               string   `json:"repo,omitempty"`
	Branch             string   `json:"branch,omitempty"`
	Force              bool     `json:"force,omitempty"`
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
		verifyVal, verifySet := p.Verify, p.verifySet || p.Verify
		if !verifySet && in.VerifySet {
			verifyVal, verifySet = in.Verify, true
		}
		p.Verify = resolveNeedsVerify(p.Review, p.Verifier, verifyVal, verifySet)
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
	case "assigned":
		return s.assignedInbox(in)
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
	case "inbox.archive":
		return s.archiveInbox(in)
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
		discoveryFilter := strings.TrimSpace(in.DiscoveryMode)
		if discoveryFilter == "" && in.ProactiveOnly {
			discoveryFilter = "proactive"
		}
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
			if strings.TrimSpace(in.Reporter) != "" && !strings.EqualFold(r.Reporter, strings.TrimSpace(in.Reporter)) {
				continue
			}
			if strings.TrimSpace(in.Tag) != "" && !hasTag(r.Tags, in.Tag) {
				continue
			}
			if in.Action == "inbox.list" && strings.TrimSpace(in.Category) != "" && !strings.EqualFold(r.Category, strings.TrimSpace(in.Category)) {
				continue
			}
			if in.Action == "inbox.list" && in.MinScore > 0 && r.Score < in.MinScore {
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
			if discoveryFilter != "" && !strings.EqualFold(r.DiscoveryMode, discoveryFilter) {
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
		discoveryMode, err := cleanDiscoveryMode(resolveDiscoveryModeInput(in.DiscoveryMode, in.ProactiveOnly))
		if err != nil {
			return nil, err
		}
		reporter := singleLine(in.Reporter)
		if reporter == "" {
			reporter = who(in.Actor)
		}
		tags, err := normalizeTags(in.Tags)
		if err != nil {
			return nil, err
		}
		category, err := cleanCategory(in.Category)
		if err != nil {
			return nil, err
		}
		score, err := cleanScore(in.Score)
		if err != nil {
			return nil, err
		}
		r := Record{
			ID:               id("IDEA"),
			Tags:             tags,
			Category:         category,
			Score:            score,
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
			DiscoveryMode:    discoveryMode,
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
		captureActor := strings.TrimSpace(in.Actor)
		if captureActor == "" && reporter != "" {
			captureActor = reporter
		}
		r.log(who(captureActor), "capture", "")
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
		in.Proposal.DiscoveryMode = resolveDiscoveryModeInput(in.Proposal.DiscoveryMode, in.ProactiveOnly)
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
	if in.Action == "comment" {
		return s.addComment(in, r)
	}
	if folder(r.ID) == "todos" {
		return s.runTodoAction(in, r)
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
		return s.runInboxAction(in, r)
	}
	return s.runTaskAction(in, r)
}
