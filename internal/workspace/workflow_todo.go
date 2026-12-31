package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Store) runTodoAction(in Input, r Record) (any, error) {
	if in.Action == "todo.move" {
		return s.moveTodo(in, r)
	}
	if in.Revision != 0 && r.Revision != in.Revision {
		return nil, errors.New("待办已修改，请刷新")
	}
	if in.Action == "todo.claim" {
		if !eligible(r, in.Actor) {
			return nil, errors.New("此待办与领取人不匹配")
		}
		if isTaskDeferred(r, time.Now()) {
			if !in.ForceEarly || in.Note == "" {
				return nil, errors.New("提前领取须显式提供 --force-early 和 --note 原因")
			}
			in.Note = "提前领取（原计划 " + r.StartAfter + "） " + in.Note
		}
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
		r.log(in.Actor, "todo.claim", strings.TrimSpace(in.Note+" "+in.claimReceipt))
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
		if newTags, tagChanged, err := applyTagMutation(r.Tags, in.Tags, in.TagsSet, in.AddTags, in.RemoveTags); err != nil {
			return nil, err
		} else if tagChanged {
			r.Tags = newTags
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
