package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTagsPerRecord = 10
	maxTagRunes      = 24
	maxCategoryRunes = 24
)

func normalizeTags(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, chunk := range raw {
		for _, part := range strings.Split(chunk, ",") {
			tag := strings.ToLower(strings.TrimSpace(part))
			if tag == "" {
				continue
			}
			if utf8.RuneCountInString(tag) > maxTagRunes {
				return nil, fmt.Errorf("标签过长（最多 %d 字符）：%s", maxTagRunes, tag)
			}
			if strings.ContainsAny(tag, " \t\r\n") {
				return nil, fmt.Errorf("标签不能包含空白字符：%s", tag)
			}
			if !seen[tag] {
				seen[tag] = true
				out = append(out, tag)
			}
		}
	}
	if len(out) > maxTagsPerRecord {
		return nil, fmt.Errorf("单条记录最多支持 %d 个标签", maxTagsPerRecord)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func applyTagMutation(existing, replace []string, replaceSet bool, add, remove []string) ([]string, bool, error) {
	if !replaceSet && len(add) == 0 && len(remove) == 0 {
		return existing, false, nil
	}
	base := slices.Clone(existing)
	if replaceSet {
		norm, err := normalizeTags(replace)
		if err != nil {
			return nil, false, err
		}
		base = norm
	}
	if len(add) > 0 {
		combined := append(slices.Clone(base), add...)
		norm, err := normalizeTags(combined)
		if err != nil {
			return nil, false, err
		}
		base = norm
	}
	if len(remove) > 0 {
		remNorm, err := normalizeTags(remove)
		if err != nil {
			return nil, false, err
		}
		remSet := map[string]bool{}
		for _, r := range remNorm {
			remSet[r] = true
		}
		filtered := make([]string, 0, len(base))
		for _, t := range base {
			if !remSet[strings.ToLower(t)] {
				filtered = append(filtered, t)
			}
		}
		base = filtered
		if len(base) == 0 {
			base = nil
		}
	}
	return base, !slices.Equal(existing, base), nil
}

func hasTag(tags []string, want string) bool {
	w := strings.ToLower(strings.TrimSpace(want))
	if w == "" {
		return true
	}
	for _, t := range tags {
		if strings.EqualFold(strings.TrimSpace(t), w) {
			return true
		}
	}
	return false
}

func cleanCategory(raw string) (string, error) {
	c := singleLine(raw)
	if c == "" {
		return "", nil
	}
	if utf8.RuneCountInString(c) > maxCategoryRunes {
		return "", fmt.Errorf("分类名称过长（最多 %d 字符）：%s", maxCategoryRunes, c)
	}
	return c, nil
}

func cleanScore(v int) (int, error) {
	if v < 0 || v > 5 {
		return 0, fmt.Errorf("评分须为 0–5（0 表示清空评分），当前：%d", v)
	}
	return v, nil
}

func cleanCommentKind(raw string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(raw))
	if k == "" {
		return "note", nil
	}
	switch k {
	case "note", "review", "decision":
		return k, nil
	default:
		return "", fmt.Errorf("评论类型无效 %q（可选：note / review / decision）", raw)
	}
}

func (s *Store) addComment(in Input, r Record) (Record, error) {
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return r, errors.New("请输入评论内容（--body）")
	}
	kind, err := cleanCommentKind(in.CommentKind)
	if err != nil {
		return r, err
	}
	actor := who(in.Actor)
	commentID := fmt.Sprintf("C-%d", len(r.Comments)+1)
	c := Comment{
		ID:    commentID,
		At:    now(),
		Actor: actor,
		State: r.State,
		Kind:  kind,
		Body:  body,
	}
	r.Comments = append(r.Comments, c)
	summary := singleLine(strings.Split(body, "\n")[0])
	if rs := []rune(summary); len(rs) > 80 {
		summary = string(rs[:80]) + "…"
	}
	r.log(actor, "comment", fmt.Sprintf("[%s] %s", kind, summary))
	return r, s.save(r)
}

func (s *Store) archiveInbox(in Input) (any, error) {
	refNow := time.Now().UTC()
	if strings.TrimSpace(in.Now) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(in.Now))
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, strings.TrimSpace(in.Now))
			if err != nil {
				return nil, fmt.Errorf("无效的 --now 时间：%s", in.Now)
			}
		}
		refNow = parsed.UTC()
	}

	targetQuarter := strings.ToUpper(strings.TrimSpace(in.Quarter))
	if targetQuarter != "" && !quarterPattern.MatchString(targetQuarter) {
		return nil, fmt.Errorf("无效的 --quarter 格式：%s（示例：2026-Q4）", in.Quarter)
	}

	stateFilter := strings.ToLower(strings.TrimSpace(in.State))
	if stateFilter == "" {
		stateFilter = "organized"
	}
	if !slices.Contains([]string{"organized", "inbox", "all"}, stateFilter) {
		return nil, fmt.Errorf("无效的归档状态 %q（可选：organized / inbox / all）", stateFilter)
	}

	var cutoff time.Duration
	useAgeFilter := targetQuarter == "" || strings.TrimSpace(in.OlderThan) != ""
	if useAgeFilter {
		var err error
		cutoff, err = parseOlderThan(in.OlderThan)
		if err != nil {
			return nil, err
		}
	}

	moves := []archiveMove{}
	archivedIDs := []string{}
	for _, r := range s.list() {
		if folder(r.ID) != "inbox" {
			continue
		}
		if stateFilter != "all" && r.State != stateFilter {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
			continue
		}
		if in.Category != "" && !strings.EqualFold(r.Category, strings.TrimSpace(in.Category)) {
			continue
		}
		if in.Tag != "" && !hasTag(r.Tags, in.Tag) {
			continue
		}
		q, err := quarterOf(r.Updated)
		if err != nil {
			continue
		}
		if targetQuarter != "" && q != targetQuarter {
			continue
		}
		if useAgeFilter {
			upd, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(r.Updated))
			if err != nil {
				upd, err = time.Parse(time.RFC3339, strings.TrimSpace(r.Updated))
				if err != nil {
					continue
				}
			}
			if refNow.Sub(upd.UTC()) < cutoff {
				continue
			}
		}
		relFrom := filepath.ToSlash(filename(r))
		relTo := filepath.ToSlash(filepath.Join("inbox", "archive", q, r.ID+".md"))
		if !in.DryRun {
			dstDir := filepath.Join(s.Dir, "inbox", "archive", q)
			if err := os.MkdirAll(dstDir, 0700); err != nil {
				return nil, err
			}
			srcPath := filepath.Join(s.Dir, filepath.FromSlash(relFrom))
			dstPath := filepath.Join(s.Dir, filepath.FromSlash(relTo))
			if err := os.Rename(srcPath, dstPath); err != nil {
				return nil, err
			}
		}
		moves = append(moves, archiveMove{
			ID:      r.ID,
			Title:   r.Title,
			State:   r.State,
			Quarter: q,
			From:    relFrom,
			To:      relTo,
		})
		archivedIDs = append(archivedIDs, r.ID)
	}

	return map[string]any{
		"archived": archivedIDs,
		"count":    len(archivedIDs),
		"dry_run":  in.DryRun,
		"moves":    moves,
	}, nil
}

func cleanDiscoveryMode(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", nil
	}
	if !slices.Contains([]string{"user", "reactive", "proactive"}, v) {
		return "", fmt.Errorf("发现方式须为 user / reactive / proactive，收到：%s", raw)
	}
	return v, nil
}

func resolveDiscoveryModeInput(mode string, proactive bool) string {
	if strings.TrimSpace(mode) != "" {
		return mode
	}
	if proactive {
		return "proactive"
	}
	return ""
}
