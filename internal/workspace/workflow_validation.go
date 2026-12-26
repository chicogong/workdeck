package workspace

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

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
	if p.DiscoveryMode, err = cleanDiscoveryMode(p.DiscoveryMode); err != nil {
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
		DiscoveryMode:    p.DiscoveryMode,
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
