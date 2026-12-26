package workspace

import (
	"errors"
	"slices"
	"sort"
)

// An idea keeps its original text when a personal follow-up is created.
func (s *Store) ideaTodo(idea Record, actor string) (Record, error) {
	for _, r := range s.Records {
		if folder(r.ID) == "todos" && len(r.Source) == 1 && r.Source[0] == idea.ID {
			return r, nil
		}
	}
	todo := Record{
		ID:               id("TODO"),
		Title:            idea.Title,
		Body:             idea.Body,
		State:            "todo",
		Product:          idea.Product,
		Priority:         idea.Priority,
		Doc:              idea.Doc,
		URL:              idea.URL,
		IssueURL:         idea.IssueURL,
		Reporter:         idea.Reporter,
		SourceChannel:    idea.SourceChannel,
		SuggestedHarness: idea.SuggestedHarness,
		SuggestedModel:   idea.SuggestedModel,
		SuggestedBot:     idea.SuggestedBot,
		SuggestReason:    idea.SuggestReason,
		DiscoveryMode:    idea.DiscoveryMode,
		Source:           []string{idea.ID},
	}
	todo.log(who(actor), "capture", idea.ID)
	idea.State = "organized"
	if idea.Kind == "suggestion" {
		idea.SuggestionState = "adopted"
		idea.DecisionReason = ""
	}
	if !slices.Contains(idea.ConvertedTo, todo.ID) {
		idea.ConvertedTo = append(idea.ConvertedTo, todo.ID)
	}
	idea.log(who(actor), "todo", todo.ID)
	return todo, s.save(idea, todo)
}

func (s *Store) moveTodo(in Input, item Record) (Record, error) {
	if item.State != "todo" {
		return item, errors.New("只可移动待处理的个人待办")
	}
	if in.Revision != 0 && in.Revision != item.Revision {
		return item, errors.New("待办已变更，请刷新后重试")
	}
	if in.Before == item.ID {
		return item, nil
	}
	var rows []Record
	for _, r := range s.Records {
		if r.State == "todo" && r.ID != item.ID {
			rows = append(rows, r)
		}
	}
	// Previously unranked items retain their creation order and follow ranked items.
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Order != b.Order {
			return a.Order > 0 && (b.Order == 0 || a.Order < b.Order)
		}
		if a.Created == b.Created {
			return a.ID < b.ID
		}
		return a.Created > b.Created
	})
	at := len(rows)
	if in.Before != "" {
		at = -1
		for i, r := range rows {
			if r.ID == in.Before {
				at = i
				break
			}
		}
		if at < 0 {
			return item, errors.New("目标待办已移动或完成，请刷新")
		}
	}
	rows = append(rows, Record{})
	copy(rows[at+1:], rows[at:])
	rows[at] = item
	var changed []Record
	for i := range rows {
		if rows[i].Order != i+1 {
			rows[i].Order = i + 1
			rows[i].Revision++
			changed = append(changed, rows[i])
		}
	}
	return rows[at], s.save(changed...)
}
