package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const maxMemoryReadBytes = 64 * 1024

type MemoryLink struct {
	ID         string   `yaml:"id" json:"id"`
	Title      string   `yaml:"title" json:"title"`
	Domain     string   `yaml:"domain" json:"domain"`
	SourceType string   `yaml:"source_type" json:"source_type"`
	Path       string   `yaml:"path,omitempty" json:"path,omitempty"`
	URL        string   `yaml:"url,omitempty" json:"url,omitempty"`
	InjectMode string   `yaml:"inject_mode" json:"inject_mode"`
	Access     string   `yaml:"access,omitempty" json:"access,omitempty"`
	Tags       []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Summary    string   `yaml:"summary,omitempty" json:"summary,omitempty"`
}

type MemoryRegistry struct {
	Version int          `yaml:"version" json:"version"`
	Links   []MemoryLink `yaml:"links" json:"links"`
}

type MemoryLinkView struct {
	MemoryLink
	ResolvedPath string `json:"resolved_path,omitempty"`
	Exists       bool   `json:"exists"`
}

type MemoryListResult struct {
	Links      []MemoryLinkView `json:"links"`
	InboxCount int              `json:"inbox_count"`
	InboxPath  string           `json:"inbox_path"`
	Registry   string           `json:"registry_path"`
}

func memoriesDir(dir string) string {
	return filepath.Join(dir, "memories")
}

func loadMemoryRegistry(dir string) (MemoryRegistry, error) {
	reg := MemoryRegistry{Version: 1, Links: []MemoryLink{}}
	p := filepath.Join(memoriesDir(dir), "links.yaml")
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return reg, nil
	}
	if err != nil {
		return reg, err
	}
	if err := yaml.Unmarshal(b, &reg); err != nil {
		return reg, fmt.Errorf("解析 memories/links.yaml 失败: %w", err)
	}
	if reg.Version == 0 {
		reg.Version = 1
	}
	if reg.Links == nil {
		reg.Links = []MemoryLink{}
	}
	return reg, nil
}

func saveMemoryRegistry(dir string, reg MemoryRegistry) error {
	mDir := memoriesDir(dir)
	if err := os.MkdirAll(mDir, 0700); err != nil {
		return err
	}
	if reg.Version == 0 {
		reg.Version = 1
	}
	b, err := yaml.Marshal(reg)
	if err != nil {
		return err
	}
	return atomicWrite(mDir, "links.yaml", b)
}

func resolveMemoryPath(root, raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", false
	}
	if strings.HasPrefix(p, "$WORKSPACE_ROOT/") {
		if root == "" {
			return "", false
		}
		p = filepath.Join(root, strings.TrimPrefix(p, "$WORKSPACE_ROOT/"))
	} else if p == "$WORKSPACE_ROOT" {
		if root == "" {
			return "", false
		}
		p = root
	} else if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", false
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~/"))
	} else if !filepath.IsAbs(p) && root != "" {
		p = filepath.Join(root, p)
	}
	p = filepath.Clean(p)
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return p, false
	}
	return p, true
}

func countInboxEntries(dir string) (int, string, string) {
	p := filepath.Join(memoriesDir(dir), "_inbox.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, p, ""
	}
	body := string(b)
	count := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "## [") {
			count++
		}
	}
	return count, p, body
}

func memoryList(dir, root, domainFilter string) (MemoryListResult, error) {
	reg, err := loadMemoryRegistry(dir)
	if err != nil {
		return MemoryListResult{}, err
	}
	filter := strings.ToLower(strings.TrimSpace(domainFilter))
	if filter != "" && filter != "all" && !slices.Contains([]string{"global", "open-source", "personal", "work"}, filter) {
		return MemoryListResult{}, errors.New("作用域须为 all、global、open-source、personal 或 work")
	}
	views := make([]MemoryLinkView, 0, len(reg.Links))
	for _, link := range reg.Links {
		if filter != "" && filter != "all" && !strings.EqualFold(link.Domain, filter) && !strings.EqualFold(link.Domain, "global") {
			continue
		}
		view := MemoryLinkView{MemoryLink: link}
		switch link.SourceType {
		case "inline":
			view.Exists = strings.TrimSpace(link.Summary) != ""
		case "web_url":
			view.Exists = strings.TrimSpace(link.URL) != ""
		default:
			resolved, ok := resolveMemoryPath(root, link.Path)
			view.ResolvedPath = resolved
			view.Exists = ok
		}
		views = append(views, view)
	}
	inboxCount, inboxPath, _ := countInboxEntries(dir)
	return MemoryListResult{
		Links:      views,
		InboxCount: inboxCount,
		InboxPath:  inboxPath,
		Registry:   filepath.Join(memoriesDir(dir), "links.yaml"),
	}, nil
}

func readMemoryContent(root string, link MemoryLink) (string, string, bool, error) {
	switch link.SourceType {
	case "inline":
		return link.Summary, "", strings.TrimSpace(link.Summary) != "", nil
	case "web_url":
		body := strings.TrimSpace(link.Summary)
		if link.URL != "" {
			if body != "" {
				body += "\n\n"
			}
			body += "URL: " + link.URL
		}
		return body, "", link.URL != "", nil
	default:
		resolved, ok := resolveMemoryPath(root, link.Path)
		if !ok {
			return "", resolved, false, nil
		}
		b, err := os.ReadFile(resolved)
		if err != nil {
			return "", resolved, false, err
		}
		truncated := false
		if len(b) > maxMemoryReadBytes {
			b = b[:maxMemoryReadBytes]
			truncated = true
		}
		content := string(b)
		if truncated {
			content += "\n\n...(内容超过 64KB 已截断，请直接打开原件查看)"
		}
		return content, resolved, true, nil
	}
}

func memoryShow(dir, root, id string) (any, error) {
	targetID := strings.TrimSpace(id)
	if targetID == "" {
		return nil, errors.New("请指定记忆链接 ID")
	}
	reg, err := loadMemoryRegistry(dir)
	if err != nil {
		return nil, err
	}
	for _, link := range reg.Links {
		if link.ID == targetID {
			body, resolved, exists, err := readMemoryContent(root, link)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"link":          MemoryLinkView{MemoryLink: link, ResolvedPath: resolved, Exists: exists},
				"body":          body,
				"exists":        exists,
				"resolved_path": resolved,
			}, nil
		}
	}
	return nil, fmt.Errorf("找不到记忆链接 %s", targetID)
}

func memorySet(dir, root, id, mode string) (any, error) {
	targetID := strings.TrimSpace(id)
	nextMode := strings.ToLower(strings.TrimSpace(mode))
	if targetID == "" {
		return nil, errors.New("请指定记忆链接 ID")
	}
	if !slices.Contains([]string{"always", "on_demand", "manual", "off"}, nextMode) {
		return nil, errors.New("注入模式须为 always、on_demand、manual 或 off")
	}
	return withStore(dir, func(_ *Store) (any, error) {
		reg, err := loadMemoryRegistry(dir)
		if err != nil {
			return nil, err
		}
		found := false
		for i := range reg.Links {
			if reg.Links[i].ID == targetID {
				reg.Links[i].InjectMode = nextMode
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("找不到记忆链接 %s", targetID)
		}
		if err := saveMemoryRegistry(dir, reg); err != nil {
			return nil, err
		}
		return memoryList(dir, root, "")
	})
}

func memoryPropose(dir string, in Input) (any, error) {
	note := strings.TrimSpace(in.Note)
	if note == "" {
		note = strings.TrimSpace(in.Body)
	}
	if note == "" {
		return nil, errors.New("请填写待沉淀的经验内容（--note）")
	}
	title := singleLine(in.Title)
	if title == "" {
		rs := []rune(singleLine(note))
		title = string(rs[:min(48, len(rs))])
	}
	domain := strings.ToLower(strings.TrimSpace(in.Target))
	if domain == "" {
		domain = "global"
	}
	if !slices.Contains([]string{"global", "open-source", "personal", "work"}, domain) {
		return nil, errors.New("作用域须为 global、open-source、personal 或 work")
	}
	actor := who(in.Actor)
	source := strings.TrimSpace(in.ID)
	if source == "" {
		source = "session"
	}
	return withStore(dir, func(_ *Store) (any, error) {
		mDir := memoriesDir(dir)
		if err := os.MkdirAll(mDir, 0700); err != nil {
			return nil, err
		}
		_, inboxPath, existing := countInboxEntries(dir)
		if strings.TrimSpace(existing) == "" {
			existing = "# WorkDeck Memory Staging Inbox\n"
		}
		entry := fmt.Sprintf("\n## [%s] %s\n- domain: %s\n- source: %s\n- actor: %s\n- note: %s\n",
			time.Now().Format("2006-01-02"), title, domain, source, actor, note)
		updated := strings.TrimRight(existing, "\n") + "\n" + entry
		if err := atomicWrite(mDir, "_inbox.md", []byte(updated)); err != nil {
			return nil, err
		}
		cnt, _, _ := countInboxEntries(dir)
		return map[string]any{
			"inbox_path":  inboxPath,
			"inbox_count": cnt,
			"title":       title,
			"domain":      domain,
		}, nil
	})
}

func memoryAssemble(dir, root, domainFilter, idsCSV string) (any, error) {
	reg, err := loadMemoryRegistry(dir)
	if err != nil {
		return nil, err
	}
	wantedIDs := map[string]bool{}
	for _, part := range strings.Split(idsCSV, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			wantedIDs[p] = true
		}
	}
	domain := strings.ToLower(strings.TrimSpace(domainFilter))
	if domain != "" && domain != "all" && !slices.Contains([]string{"global", "open-source", "personal", "work"}, domain) {
		return nil, errors.New("作用域须为 all、global、open-source、personal 或 work")
	}
	var sections []string
	usedIDs := []string{}
	for _, link := range reg.Links {
		if len(wantedIDs) > 0 {
			if !wantedIDs[link.ID] {
				continue
			}
		} else {
			if link.InjectMode != "always" {
				continue
			}
			if domain != "" && domain != "all" && !strings.EqualFold(link.Domain, domain) && !strings.EqualFold(link.Domain, "global") {
				continue
			}
		}
		body, _, exists, err := readMemoryContent(root, link)
		if err != nil || !exists || strings.TrimSpace(body) == "" {
			continue
		}
		sections = append(sections, fmt.Sprintf("### %s (%s · %s)\n\n%s", link.Title, link.ID, link.Domain, strings.TrimSpace(body)))
		usedIDs = append(usedIDs, link.ID)
	}
	text := ""
	if len(sections) > 0 {
		text = "## Active WorkDeck Context\n\n" + strings.Join(sections, "\n\n")
	}
	return map[string]any{
		"ids":   usedIDs,
		"count": len(usedIDs),
		"text":  text,
	}, nil
}

func memoryInbox(dir string) any {
	count, path, body := countInboxEntries(dir)
	return map[string]any{
		"inbox_path":  path,
		"inbox_count": count,
		"body":        body,
	}
}

func slugMemoryID(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "mem-" + time.Now().Format("20060102-150405")
	}
	return s
}

func memoryAdd(dir, root string, in Input) (any, error) {
	title := singleLine(in.Title)
	if title == "" {
		return nil, errors.New("请填写记忆链接标题（--title）")
	}
	domain := strings.ToLower(strings.TrimSpace(in.Target))
	if domain == "" {
		domain = "global"
	}
	if !slices.Contains([]string{"global", "open-source", "personal", "work"}, domain) {
		return nil, errors.New("作用域须为 global、open-source、personal 或 work")
	}
	mode := strings.ToLower(strings.TrimSpace(in.State))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(in.ScheduleMode))
	}
	if mode == "" {
		mode = "on_demand"
	}
	if !slices.Contains([]string{"always", "on_demand", "manual", "off"}, mode) {
		return nil, errors.New("注入模式须为 always、on_demand、manual 或 off")
	}
	pathVal := strings.TrimSpace(in.Path)
	urlVal := strings.TrimSpace(in.SourceURL)
	summary := strings.TrimSpace(in.Body)
	if summary == "" {
		summary = strings.TrimSpace(in.Note)
	}
	sourceType := strings.ToLower(strings.TrimSpace(in.Kind))
	if sourceType == "" {
		switch {
		case pathVal != "":
			sourceType = "local_file"
		case urlVal != "":
			sourceType = "web_url"
		default:
			sourceType = "inline"
		}
	}
	switch sourceType {
	case "local_file":
		if pathVal == "" {
			return nil, errors.New("local_file 类型需要提供文件路径（--path）")
		}
	case "web_url":
		if urlVal == "" {
			return nil, errors.New("web_url 类型需要提供链接地址（--source-url）")
		}
		if _, err := cleanOptionalURL(urlVal); err != nil {
			return nil, err
		}
	case "inline":
		if summary == "" {
			return nil, errors.New("inline 类型需要提供摘要内容（--body）")
		}
	default:
		return nil, errors.New("来源类型须为 local_file、web_url 或 inline")
	}
	explicitID := strings.TrimSpace(in.ID) != ""
	linkID := strings.TrimSpace(in.ID)
	if linkID == "" {
		linkID = slugMemoryID(title)
	}
	return withStore(dir, func(_ *Store) (any, error) {
		reg, err := loadMemoryRegistry(dir)
		if err != nil {
			return nil, err
		}
		hasID := func(candidate string) bool {
			for _, existing := range reg.Links {
				if existing.ID == candidate {
					return true
				}
			}
			return false
		}
		if hasID(linkID) {
			if explicitID {
				return nil, fmt.Errorf("记忆链接 ID %q 已存在", linkID)
			}
			base := linkID
			for n := 2; hasID(linkID); n++ {
				linkID = fmt.Sprintf("%s-%d", base, n)
			}
		}
		reg.Links = append(reg.Links, MemoryLink{
			ID:         linkID,
			Title:      title,
			Domain:     domain,
			SourceType: sourceType,
			Path:       pathVal,
			URL:        urlVal,
			InjectMode: mode,
			Access:     "read_only",
			Summary:    summary,
		})
		if err := saveMemoryRegistry(dir, reg); err != nil {
			return nil, err
		}
		return memoryList(dir, root, "")
	})
}

func memoryRemove(dir, root, id string) (any, error) {
	targetID := strings.TrimSpace(id)
	if targetID == "" {
		return nil, errors.New("请指定要移除的记忆链接 ID")
	}
	return withStore(dir, func(_ *Store) (any, error) {
		reg, err := loadMemoryRegistry(dir)
		if err != nil {
			return nil, err
		}
		idx := -1
		for i, l := range reg.Links {
			if l.ID == targetID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("找不到记忆链接 %s", targetID)
		}
		reg.Links = append(reg.Links[:idx], reg.Links[idx+1:]...)
		if err := saveMemoryRegistry(dir, reg); err != nil {
			return nil, err
		}
		return memoryList(dir, root, "")
	})
}
