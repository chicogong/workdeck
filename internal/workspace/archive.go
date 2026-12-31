package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	titleTagPattern = regexp.MustCompile(`^\[([Pp][0-4])\](?:\[([^\[\]]+)\])?\s*`)
	quarterPattern  = regexp.MustCompile(`^(\d{4})-Q([1-4])$`)
)

// parseTitleTags extracts leading [P0..P4] and optional [product] tags from a
// legacy title prefix so frontmatter metadata stays structured even when callers
// only encode tags in --title.
func parseTitleTags(title string) (priority, product string) {
	m := titleTagPattern.FindStringSubmatch(strings.TrimSpace(title))
	if len(m) < 2 {
		return "", ""
	}
	priority = strings.ToUpper(strings.TrimSpace(m[1]))
	if len(m) >= 3 {
		product = strings.TrimSpace(m[2])
	}
	return priority, product
}

// MetadataWarnings returns non-blocking CLI warnings when structured fields
// diverge from a title's leading [P0..P4] tag or when task add omits --product.
func MetadataWarnings(action, title, explicitPriority, effectivePriority, effectiveProduct string) []string {
	var warnings []string
	titlePrio, _ := parseTitleTags(title)
	expPrio := strings.ToUpper(strings.TrimSpace(explicitPriority))
	effPrio := strings.ToUpper(strings.TrimSpace(effectivePriority))
	switch action {
	case "inbox.add", "todo.add":
		if titlePrio != "" && expPrio != "" && expPrio != titlePrio {
			warnings = append(warnings, fmt.Sprintf("⚠ 警告：标题优先级 [%s] 与 --priority %s 不一致（实际生效：%s）", titlePrio, expPrio, effPrio))
		}
	case "add":
		if titlePrio != "" && effPrio != "" && effPrio != titlePrio {
			if expPrio == "" {
				warnings = append(warnings, fmt.Sprintf("⚠ 警告：标题包含 [%s]，但 task add 未传 --priority（实际生效：%s）", titlePrio, effPrio))
			} else {
				warnings = append(warnings, fmt.Sprintf("⚠ 警告：标题优先级 [%s] 与 --priority %s 不一致（实际生效：%s）", titlePrio, expPrio, effPrio))
			}
		}
		if strings.TrimSpace(effectiveProduct) == "" {
			warnings = append(warnings, "⚠ 警告：未指定 --product，任务在按产品筛选时将归为未分类")
		}
	}
	return warnings
}

// ProductCaseWarning returns a non-blocking warning when product differs only in
// letter case from the dominant product spelling already present in the workspace.
func ProductCaseWarning(dir, product, excludeID string) string {
	target := strings.TrimSpace(product)
	if dir == "" || target == "" {
		return ""
	}
	resAny, err := readOnlyStore(dir, func(s *Store) (any, error) {
		counts := map[string]int{}
		for _, r := range s.Records {
			if excludeID != "" && r.ID == excludeID {
				continue
			}
			p := strings.TrimSpace(r.Product)
			if p != "" && strings.EqualFold(p, target) {
				counts[p]++
			}
		}
		// Pick the most frequent pre-existing spelling (tie-break lexicographically).
		bestName := ""
		bestCount := 0
		for name, cnt := range counts {
			if cnt > bestCount || (cnt == bestCount && (bestName == "" || name < bestName)) {
				bestName = name
				bestCount = cnt
			}
		}
		if bestName == "" || bestName == target {
			return "", nil
		}
		return bestName, nil
	})
	if err != nil {
		return ""
	}
	existing := resAny.(string)
	if existing == "" {
		return ""
	}
	return fmt.Sprintf("⚠ 警告：产品名 %q 与已有产品名 %q 仅大小写不同，建议统一为 %q", target, existing, existing)
}

func priorityRank(p string) int {
	switch strings.ToUpper(strings.TrimSpace(p)) {
	case "P0":
		return 0
	case "P1":
		return 1
	case "P2":
		return 2
	case "P3":
		return 3
	case "P4":
		return 4
	default:
		return 5
	}
}

func parseOlderThan(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 30 * 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "D") {
		days, err := strconv.Atoi(s[:len(s)-1])
		if err != nil || days < 0 {
			return 0, fmt.Errorf("无效的 --older-than 天数：%s", raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("无效的 --older-than 时长：%s（示例：30d 或 720h）", raw)
	}
	return d, nil
}

func quarterOf(ts string) (string, error) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(ts))
	if err != nil {
		t, err = time.Parse(time.RFC3339, strings.TrimSpace(ts))
		if err != nil {
			return "", err
		}
	}
	u := t.UTC()
	q := (int(u.Month())-1)/3 + 1
	return fmt.Sprintf("%04d-Q%d", u.Year(), q), nil
}

func loadArchivedTodos(dir string) ([]Record, error) {
	archiveRoot := filepath.Join(dir, "todos", "archive")
	st, err := os.Lstat(archiveRoot)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("todos/archive 不是有效目录")
	}
	var out []Record
	err = filepath.WalkDir(archiveRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(d.Name()) != ".md" {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rec, err := decodeCached(path, info)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out, nil
}

func (s *Store) findArchivedTodo(todoID string) (Record, bool) {
	if !strings.HasPrefix(todoID, "TODO-") || !idPattern.MatchString(todoID) {
		return Record{}, false
	}
	archived, err := loadArchivedTodos(s.Dir)
	if err != nil {
		return Record{}, false
	}
	for _, r := range archived {
		if r.ID == todoID {
			return r, true
		}
	}
	return Record{}, false
}

// readyQueue returns unblocked active TODOs and ready tasks sorted by priority
// (P0..P4, then unprioritized), created time ascending, and ID ascending.
func (s *Store) readyQueue(in Input) []Record {
	out := []Record{}
	ref := refTimeOrNow(in.Now)
	for _, r := range s.Records {
		if r.Owner != "" || isTaskDeferred(r, ref) || (in.Actor != "" && !eligible(r, in.Actor)) || (in.State != "" && r.State != in.State) {
			continue
		}
		f := folder(r.ID)
		switch f {
		case "todos":
			if r.State != "todo" {
				continue
			}
		case "tasks":
			if r.State != "ready" {
				continue
			}
			if in.Actor != "" && r.Priority == "P4" && !in.Idle {
				continue
			}
		default:
			continue
		}
		if !s.depsSatisfied(r) {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
			continue
		}
		if in.Priority != "" && !strings.EqualFold(r.Priority, in.Priority) {
			continue
		}
		if strings.TrimSpace(in.SuggestedBot) != "" && !strings.EqualFold(r.SuggestedBot, strings.TrimSpace(in.SuggestedBot)) {
			continue
		}
		discoveryFilter := strings.TrimSpace(in.DiscoveryMode)
		if discoveryFilter == "" && in.ProactiveOnly {
			discoveryFilter = "proactive"
		}
		if discoveryFilter != "" && !strings.EqualFold(r.DiscoveryMode, discoveryFilter) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ra, rb := priorityRank(a.Priority), priorityRank(b.Priority)
		if ra != rb {
			return ra < rb
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})
	return out
}

type archiveMove struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Quarter string `json:"quarter"`
	From    string `json:"from"`
	To      string `json:"to"`
}

func (s *Store) archiveTodos(in Input) (any, error) {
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
		if folder(r.ID) != "todos" {
			continue
		}
		if r.State != "completed" && r.State != "canceled" {
			continue
		}
		if in.Product != "" && !strings.EqualFold(r.Product, in.Product) {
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
		relTo := filepath.ToSlash(filepath.Join("todos", "archive", q, r.ID+".md"))
		if !in.DryRun {
			dstDir := filepath.Join(s.Dir, "todos", "archive", q)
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

func cleanTodoDependsOn(raw []string) ([]string, error) {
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
		if (!strings.HasPrefix(dep, "TASK-") && !strings.HasPrefix(dep, "TODO-")) || !idPattern.MatchString(dep) {
			return nil, fmt.Errorf("前置依赖须为有效的 TASK 或 TODO 编号：%s", dep)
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
