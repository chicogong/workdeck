package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

func (s *Store) runTaskAction(in Input, r Record) (any, error) {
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
			DiscoveryMode:    r.DiscoveryMode,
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
		if in.DiscoveryModeSet || in.DiscoveryMode != "" || in.ProactiveOnly {
			p.DiscoveryMode = resolveDiscoveryModeInput(in.DiscoveryMode, in.ProactiveOnly)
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
		r.DiscoveryMode = p.DiscoveryMode
		if newTags, tagChanged, err := applyTagMutation(r.Tags, in.Tags, in.TagsSet, in.AddTags, in.RemoveTags); err != nil {
			return nil, err
		} else if tagChanged {
			r.Tags = newTags
		}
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
		if r.Owner != "" || !eligible(r, in.Actor) {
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
		if isTaskDeferred(r, time.Now()) {
			if !in.ForceEarly || in.Note == "" {
				return nil, errors.New("尚未到可领取时间，提前领取须显式提供 --force-early 和 --note 原因")
			}
			in.Note = "提前领取（原计划 " + r.StartAfter + "） " + in.Note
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
	if in.Action == "claim" && in.claimReceipt != "" {
		detail = strings.TrimSpace(detail + " " + in.claimReceipt)
	}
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
