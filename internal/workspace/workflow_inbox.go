package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

func (s *Store) runInboxAction(in Input, r Record) (any, error) {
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
		discoveryMode := r.DiscoveryMode
		if in.DiscoveryModeSet || in.DiscoveryMode != "" || in.ProactiveOnly {
			discoveryMode = resolveDiscoveryModeInput(in.DiscoveryMode, in.ProactiveOnly)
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
			Reviewer:         in.Reviewer,
			Verifier:         in.Verifier,
			NeedDecision:     r.NeedDecision,
			Criteria:         criteria,
			Review:           in.Review,
			Assignee:         in.Assignee,
			SuggestedHarness: sugHarness,
			SuggestedModel:   sugModel,
			SuggestedBot:     sugBot,
			SuggestReason:    sugReason,
			DiscoveryMode:    discoveryMode,
		})
		if err != nil {
			return nil, err
		}
		p.Verify = resolveNeedsVerify(p.Review, p.Verifier, in.Verify, in.VerifySet)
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
		if in.CategorySet {
			cat, err := cleanCategory(in.Category)
			if err != nil {
				return nil, err
			}
			r.Category = cat
			changed = true
		}
		if in.ScoreSet {
			sc, err := cleanScore(in.Score)
			if err != nil {
				return nil, err
			}
			r.Score = sc
			changed = true
		}
		if newTags, tagChanged, err := applyTagMutation(r.Tags, in.Tags, in.TagsSet, in.AddTags, in.RemoveTags); err != nil {
			return nil, err
		} else if tagChanged {
			r.Tags = newTags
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
		if in.DiscoveryModeSet || in.DiscoveryMode != "" || in.ProactiveOnly {
			v, err := cleanDiscoveryMode(resolveDiscoveryModeInput(in.DiscoveryMode, in.ProactiveOnly))
			if err != nil {
				return nil, err
			}
			r.DiscoveryMode = v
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
