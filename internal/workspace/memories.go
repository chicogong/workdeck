package workspace

import (
	"crypto/sha256"
	"encoding/hex"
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

var (
	validMemoryDomains     = []string{"global", "open-source", "personal", "work"}
	validMemoryInjectModes = []string{"always", "on_demand", "manual", "off"}
	validMemorySourceTypes = []string{"local_file", "web_url", "inline"}
)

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

type MemoryListFilter struct {
	Domain     string
	Tag        string
	Query      string
	BrokenOnly bool
}

type MemoryListResult struct {
	Links      []MemoryLinkView `json:"links"`
	InboxCount int              `json:"inbox_count"`
	InboxPath  string           `json:"inbox_path"`
	Registry   string           `json:"registry_path"`
}

type MemoryInboxItem struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp,omitempty"`
	Title     string `json:"title"`
	Domain    string `json:"domain"`
	Source    string `json:"source,omitempty"`
	Actor     string `json:"actor,omitempty"`
	Body      string `json:"body"`
}

type parsedInboxSection struct {
	item MemoryInboxItem
	raw  string
}

type MemoryDiagnostic struct {
	Code         string `json:"code"`
	Severity     string `json:"severity"`
	LinkID       string `json:"link_id,omitempty"`
	Index        int    `json:"index"`
	Title        string `json:"title,omitempty"`
	Path         string `json:"path,omitempty"`
	ResolvedPath string `json:"resolved_path,omitempty"`
	Message      string `json:"message"`
	Suggestion   string `json:"suggestion,omitempty"`
}

type MemoryDoctorSummary struct {
	TotalLinks    int `json:"total_links"`
	HealthyLinks  int `json:"healthy_links"`
	BrokenLinks   int `json:"broken_links"`
	ErrorCount    int `json:"error_count"`
	WarningCount  int `json:"warning_count"`
	IssueCount    int `json:"issue_count"`
	DuplicateIDs  int `json:"duplicate_ids"`
	MissingFiles  int `json:"missing_files"`
	InvalidFields int `json:"invalid_fields"`
	InboxCount    int `json:"inbox_count"`
}

type MemoryDoctorResult struct {
	Healthy      bool                `json:"healthy"`
	RegistryPath string              `json:"registry_path"`
	Summary      MemoryDoctorSummary `json:"summary"`
	Issues       []MemoryDiagnostic  `json:"issues"`
}

func memoriesDir(dir string) string {
	return filepath.Join(dir, "memories")
}

func normalizeMemoryTags(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		for _, part := range strings.Split(entry, ",") {
			tag := strings.TrimSpace(part)
			if tag == "" {
				continue
			}
			key := strings.ToLower(tag)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, tag)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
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

func buildMemoryLinkView(root string, link MemoryLink) MemoryLinkView {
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
	return view
}

func markdownFenceMarker(trimmed string) (byte, int) {
	if len(trimmed) < 3 {
		return 0, 0
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func parseInboxMarkdown(raw string) (string, []parsedInboxSection) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var headerLines []string
	var rawSections [][]string
	inSection := false
	fenceChar := byte(0)
	fenceLen := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if ch, n := markdownFenceMarker(trimmed); n >= 3 {
			if fenceChar == 0 {
				fenceChar, fenceLen = ch, n
			} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
				fenceChar, fenceLen = 0, 0
			}
		} else if fenceChar == 0 && strings.HasPrefix(line, "## [") {
			inSection = true
			rawSections = append(rawSections, []string{line})
			continue
		}
		if !inSection {
			headerLines = append(headerLines, line)
		} else {
			last := len(rawSections) - 1
			rawSections[last] = append(rawSections[last], line)
		}
	}
	header := strings.TrimSpace(strings.Join(headerLines, "\n"))
	sections := make([]parsedInboxSection, 0, len(rawSections))
	usedIDs := make(map[string]bool, len(rawSections))

	for _, secLines := range rawSections {
		secRaw := strings.TrimSpace(strings.Join(secLines, "\n"))
		sum := sha256.Sum256([]byte(secRaw))
		itemID := hex.EncodeToString(sum[:4])
		for dup := 2; usedIDs[itemID]; dup++ {
			dupSum := sha256.Sum256([]byte(fmt.Sprintf("%s\n#dup:%d", secRaw, dup)))
			itemID = hex.EncodeToString(dupSum[:4])
		}
		usedIDs[itemID] = true

		heading := secLines[0]
		afterPrefix := strings.TrimPrefix(heading, "## [")
		timestamp := ""
		title := ""
		if idx := strings.Index(afterPrefix, "]"); idx >= 0 {
			timestamp = strings.TrimSpace(afterPrefix[:idx])
			title = strings.TrimSpace(afterPrefix[idx+1:])
		} else {
			title = strings.TrimSpace(strings.TrimPrefix(heading, "## "))
		}

		domain := ""
		source := ""
		actor := ""
		var bodyLines []string
		for _, line := range secLines[1:] {
			trimmed := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(trimmed, "- domain:") && domain == "" && len(bodyLines) == 0:
				domain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed, "- domain:")))
			case strings.HasPrefix(trimmed, "- source:") && source == "" && len(bodyLines) == 0:
				source = strings.TrimSpace(strings.TrimPrefix(trimmed, "- source:"))
			case strings.HasPrefix(trimmed, "- actor:") && actor == "" && len(bodyLines) == 0:
				actor = strings.TrimSpace(strings.TrimPrefix(trimmed, "- actor:"))
			case strings.HasPrefix(trimmed, "- note:"):
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "- note:"))
				if val != "" {
					bodyLines = append(bodyLines, val)
				}
			default:
				bodyLines = append(bodyLines, line)
			}
		}
		body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
		if domain == "" {
			domain = "global"
		}
		if title == "" && body != "" {
			rs := []rune(singleLine(body))
			title = string(rs[:min(48, len(rs))])
		}

		sections = append(sections, parsedInboxSection{
			item: MemoryInboxItem{
				ID:        itemID,
				Timestamp: timestamp,
				Title:     title,
				Domain:    domain,
				Source:    source,
				Actor:     actor,
				Body:      body,
			},
			raw: secRaw,
		})
	}
	return header, sections
}

func renderInboxMarkdown(header string, sections []parsedInboxSection) string {
	h := strings.TrimSpace(header)
	if h == "" {
		h = "# WorkDeck Memory Staging Inbox"
	}
	if len(sections) == 0 {
		return h + "\n"
	}
	parts := make([]string, 0, len(sections)+1)
	parts = append(parts, h)
	for _, s := range sections {
		parts = append(parts, s.raw)
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func readInboxParsed(dir string) (string, string, string, []parsedInboxSection, bool) {
	p := filepath.Join(memoriesDir(dir), "_inbox.md")
	b, err := os.ReadFile(p)
	if err != nil {
		return p, "", "", []parsedInboxSection{}, false
	}
	body := string(b)
	header, sections := parseInboxMarkdown(body)
	return p, body, header, sections, true
}

func inboxItemsFromSections(sections []parsedInboxSection) []MemoryInboxItem {
	items := make([]MemoryInboxItem, 0, len(sections))
	for _, s := range sections {
		items = append(items, s.item)
	}
	return items
}

func countInboxEntries(dir string) (int, string, string) {
	p, body, _, sections, _ := readInboxParsed(dir)
	return len(sections), p, body
}

func memoryLinkHasTag(link MemoryLink, tag string) bool {
	target := strings.TrimSpace(tag)
	if target == "" {
		return true
	}
	for _, t := range link.Tags {
		if strings.EqualFold(strings.TrimSpace(t), target) {
			return true
		}
	}
	return false
}

func memoryLinkMatchesQuery(link MemoryLink, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(link.ID), q) ||
		strings.Contains(strings.ToLower(link.Title), q) ||
		strings.Contains(strings.ToLower(link.Summary), q) ||
		strings.Contains(strings.ToLower(link.Path), q) ||
		strings.Contains(strings.ToLower(link.URL), q) {
		return true
	}
	for _, t := range link.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

func memoryList(dir, root, domainFilter string) (MemoryListResult, error) {
	return memoryListFiltered(dir, root, MemoryListFilter{Domain: domainFilter})
}

func memoryListFiltered(dir, root string, f MemoryListFilter) (MemoryListResult, error) {
	reg, err := loadMemoryRegistry(dir)
	if err != nil {
		return MemoryListResult{}, err
	}
	domain := strings.ToLower(strings.TrimSpace(f.Domain))
	if domain != "" && domain != "all" && !slices.Contains(validMemoryDomains, domain) {
		return MemoryListResult{}, errors.New("作用域须为 all、global、open-source、personal 或 work")
	}
	tagFilter := strings.TrimSpace(f.Tag)
	queryFilter := strings.TrimSpace(f.Query)

	views := make([]MemoryLinkView, 0, len(reg.Links))
	for _, link := range reg.Links {
		if domain != "" && domain != "all" && !strings.EqualFold(link.Domain, domain) && !strings.EqualFold(link.Domain, "global") {
			continue
		}
		if tagFilter != "" && !memoryLinkHasTag(link, tagFilter) {
			continue
		}
		if queryFilter != "" && !memoryLinkMatchesQuery(link, queryFilter) {
			continue
		}
		view := buildMemoryLinkView(root, link)
		if f.BrokenOnly {
			isLocalFile := link.SourceType == "" || link.SourceType == "local_file"
			if !isLocalFile || view.Exists {
				continue
			}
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
	if !slices.Contains(validMemoryInjectModes, nextMode) {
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
	if !slices.Contains(validMemoryDomains, domain) {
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
		_, _, _, sections, _ := readInboxParsed(dir)
		inboxID := ""
		if len(sections) > 0 {
			inboxID = sections[len(sections)-1].item.ID
		}
		return map[string]any{
			"id":          inboxID,
			"inbox_id":    inboxID,
			"inbox_path":  inboxPath,
			"inbox_count": len(sections),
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
	if domain != "" && domain != "all" && !slices.Contains(validMemoryDomains, domain) {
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

func memoryInbox(dir string) map[string]any {
	path, body, _, sections, _ := readInboxParsed(dir)
	items := inboxItemsFromSections(sections)
	return map[string]any{
		"inbox_path":  path,
		"inbox_count": len(items),
		"body":        body,
		"items":       items,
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

func buildValidatedMemoryLink(title, domain, mode, sourceType, pathVal, urlVal, summary string, tags []string) (MemoryLink, error) {
	title = singleLine(title)
	if title == "" {
		return MemoryLink{}, errors.New("请填写记忆链接标题（--title）")
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		domain = "global"
	}
	if !slices.Contains(validMemoryDomains, domain) {
		return MemoryLink{}, errors.New("作用域须为 global、open-source、personal 或 work")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "on_demand"
	}
	if !slices.Contains(validMemoryInjectModes, mode) {
		return MemoryLink{}, errors.New("注入模式须为 always、on_demand、manual 或 off")
	}
	pathVal = strings.TrimSpace(pathVal)
	urlVal = strings.TrimSpace(urlVal)
	summary = strings.TrimSpace(summary)
	sourceType = strings.ToLower(strings.TrimSpace(sourceType))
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
			return MemoryLink{}, errors.New("local_file 类型需要提供文件路径（--path）")
		}
	case "web_url":
		if urlVal == "" {
			return MemoryLink{}, errors.New("web_url 类型需要提供链接地址（--source-url）")
		}
		if _, err := cleanOptionalURL(urlVal); err != nil {
			return MemoryLink{}, err
		}
	case "inline":
		if summary == "" {
			return MemoryLink{}, errors.New("inline 类型需要提供摘要内容（--body）")
		}
	default:
		return MemoryLink{}, errors.New("来源类型须为 local_file、web_url 或 inline")
	}
	return MemoryLink{
		Title:      title,
		Domain:     domain,
		SourceType: sourceType,
		Path:       pathVal,
		URL:        urlVal,
		InjectMode: mode,
		Access:     "read_only",
		Tags:       normalizeMemoryTags(tags),
		Summary:    summary,
	}, nil
}

func assignMemoryLinkID(reg MemoryRegistry, customID, title string) (string, error) {
	explicitID := strings.TrimSpace(customID)
	hasID := func(candidate string) bool {
		for _, existing := range reg.Links {
			if existing.ID == candidate {
				return true
			}
		}
		return false
	}
	if explicitID != "" {
		if hasID(explicitID) {
			return "", fmt.Errorf("记忆链接 ID %q 已存在", explicitID)
		}
		return explicitID, nil
	}
	linkID := slugMemoryID(title)
	if hasID(linkID) {
		base := linkID
		for n := 2; hasID(linkID); n++ {
			linkID = fmt.Sprintf("%s-%d", base, n)
		}
	}
	return linkID, nil
}

func memoryAdd(dir, root string, in Input) (any, error) {
	mode := strings.TrimSpace(in.State)
	if mode == "" {
		mode = strings.TrimSpace(in.ScheduleMode)
	}
	summary := strings.TrimSpace(in.Body)
	if summary == "" {
		summary = strings.TrimSpace(in.Note)
	}
	link, err := buildValidatedMemoryLink(in.Title, in.Target, mode, in.Kind, in.Path, in.SourceURL, summary, in.Tags)
	if err != nil {
		return nil, err
	}
	customID := strings.TrimSpace(in.LinkID)
	if customID == "" {
		customID = strings.TrimSpace(in.ID)
	}
	return withStore(dir, func(_ *Store) (any, error) {
		reg, err := loadMemoryRegistry(dir)
		if err != nil {
			return nil, err
		}
		linkID, err := assignMemoryLinkID(reg, customID, link.Title)
		if err != nil {
			return nil, err
		}
		link.ID = linkID
		reg.Links = append(reg.Links, link)
		if err := saveMemoryRegistry(dir, reg); err != nil {
			return nil, err
		}
		return memoryList(dir, root, "")
	})
}

func memoryPromote(dir, root string, in Input) (any, error) {
	inboxID := strings.TrimSpace(in.InboxID)
	customID := strings.TrimSpace(in.LinkID)
	if inboxID == "" {
		inboxID = strings.TrimSpace(in.ID)
	} else if customID == "" {
		customID = strings.TrimSpace(in.ID)
	}
	if inboxID == "" {
		return nil, errors.New("请指定要升格的暂存箱记录 ID")
	}
	return withStore(dir, func(_ *Store) (any, error) {
		inboxPath, _, header, sections, _ := readInboxParsed(dir)
		idx := -1
		for i, s := range sections {
			if s.item.ID == inboxID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("找不到暂存箱记录 %s", inboxID)
		}
		entry := sections[idx].item

		title := singleLine(in.Title)
		if title == "" {
			title = entry.Title
		}
		domain := strings.TrimSpace(in.Target)
		if domain == "" {
			domain = entry.Domain
		}
		mode := strings.TrimSpace(in.State)
		if mode == "" {
			mode = strings.TrimSpace(in.ScheduleMode)
		}
		if mode == "" {
			mode = "on_demand"
		}
		summary := strings.TrimSpace(in.Body)
		if summary == "" {
			summary = strings.TrimSpace(in.Note)
		}
		if summary == "" {
			summary = entry.Body
		}
		link, err := buildValidatedMemoryLink(title, domain, mode, in.Kind, in.Path, in.SourceURL, summary, in.Tags)
		if err != nil {
			return nil, err
		}
		reg, err := loadMemoryRegistry(dir)
		if err != nil {
			return nil, err
		}
		linkID, err := assignMemoryLinkID(reg, customID, link.Title)
		if err != nil {
			return nil, err
		}
		link.ID = linkID
		reg.Links = append(reg.Links, link)
		if err := saveMemoryRegistry(dir, reg); err != nil {
			return nil, err
		}

		remaining := make([]parsedInboxSection, 0, len(sections)-1)
		remaining = append(remaining, sections[:idx]...)
		remaining = append(remaining, sections[idx+1:]...)
		updatedInbox := renderInboxMarkdown(header, remaining)
		mDir := memoriesDir(dir)
		if err := os.MkdirAll(mDir, 0700); err != nil {
			return nil, err
		}
		if err := atomicWrite(mDir, "_inbox.md", []byte(updatedInbox)); err != nil {
			return nil, err
		}

		listRes, err := memoryList(dir, root, "")
		if err != nil {
			return nil, err
		}
		promotedView := buildMemoryLinkView(root, link)
		remainingItems := inboxItemsFromSections(remaining)
		return map[string]any{
			"id":          link.ID,
			"inbox_id":    inboxID,
			"promoted":    promotedView,
			"links":       listRes.Links,
			"inbox_count": len(remainingItems),
			"inbox_path":  inboxPath,
			"items":       remainingItems,
			"body":        updatedInbox,
		}, nil
	})
}

func memoryInboxDrop(dir, id string) (any, error) {
	inboxID := strings.TrimSpace(id)
	if inboxID == "" {
		return nil, errors.New("请指定要移除的暂存箱记录 ID")
	}
	return withStore(dir, func(_ *Store) (any, error) {
		inboxPath, _, header, sections, _ := readInboxParsed(dir)
		idx := -1
		for i, s := range sections {
			if s.item.ID == inboxID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("找不到暂存箱记录 %s", inboxID)
		}
		dropped := sections[idx].item
		remaining := make([]parsedInboxSection, 0, len(sections)-1)
		remaining = append(remaining, sections[:idx]...)
		remaining = append(remaining, sections[idx+1:]...)
		updated := renderInboxMarkdown(header, remaining)
		mDir := memoriesDir(dir)
		if err := os.MkdirAll(mDir, 0700); err != nil {
			return nil, err
		}
		if err := atomicWrite(mDir, "_inbox.md", []byte(updated)); err != nil {
			return nil, err
		}
		items := inboxItemsFromSections(remaining)
		return map[string]any{
			"dropped":     dropped,
			"inbox_path":  inboxPath,
			"inbox_count": len(items),
			"body":        updated,
			"items":       items,
		}, nil
	})
}

func memoryInboxClear(dir string) (any, error) {
	return withStore(dir, func(_ *Store) (any, error) {
		inboxPath, _, header, sections, existed := readInboxParsed(dir)
		cleared := len(sections)
		cleanBody := renderInboxMarkdown(header, nil)
		if existed || cleared > 0 {
			mDir := memoriesDir(dir)
			if err := os.MkdirAll(mDir, 0700); err != nil {
				return nil, err
			}
			if err := atomicWrite(mDir, "_inbox.md", []byte(cleanBody)); err != nil {
				return nil, err
			}
		} else {
			cleanBody = ""
		}
		return map[string]any{
			"cleared":     cleared,
			"inbox_path":  inboxPath,
			"inbox_count": 0,
			"body":        cleanBody,
			"items":       []MemoryInboxItem{},
		}, nil
	})
}

func memoryDoctor(dir, root string) (MemoryDoctorResult, error) {
	reg, err := loadMemoryRegistry(dir)
	if err != nil {
		return MemoryDoctorResult{}, err
	}
	inboxCount, _, _ := countInboxEntries(dir)
	issues := make([]MemoryDiagnostic, 0)
	summary := MemoryDoctorSummary{
		TotalLinks: len(reg.Links),
		InboxCount: inboxCount,
	}

	seenIDs := make(map[string]int, len(reg.Links))
	for i, link := range reg.Links {
		linkHasError := false
		linkHasIssue := false
		addIssue := func(d MemoryDiagnostic) {
			d.Index = i
			d.LinkID = link.ID
			d.Title = link.Title
			issues = append(issues, d)
			linkHasIssue = true
			if d.Severity == "error" {
				summary.ErrorCount++
				linkHasError = true
			} else {
				summary.WarningCount++
			}
		}

		trimmedID := strings.TrimSpace(link.ID)
		if trimmedID == "" {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "empty_id",
				Severity:   "error",
				Message:    fmt.Sprintf("第 %d 条记忆链接缺少 id", i+1),
				Suggestion: "在 memories/links.yaml 中为该条目补充唯一 id",
			})
		} else if firstIdx, dup := seenIDs[trimmedID]; dup {
			summary.DuplicateIDs++
			addIssue(MemoryDiagnostic{
				Code:       "duplicate_id",
				Severity:   "error",
				Message:    fmt.Sprintf("记忆链接 ID %q 与第 %d 条记录重复", trimmedID, firstIdx+1),
				Suggestion: "修改或删除 memories/links.yaml 中的重复 ID 条目",
			})
		} else {
			seenIDs[trimmedID] = i
		}

		if strings.TrimSpace(link.Title) == "" {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "empty_title",
				Severity:   "warn",
				Message:    fmt.Sprintf("记忆链接 %q 缺少标题", trimmedID),
				Suggestion: "补充简洁的单行 title 以便渐进检索",
			})
		}

		domain := strings.ToLower(strings.TrimSpace(link.Domain))
		if !slices.Contains(validMemoryDomains, domain) {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "invalid_domain",
				Severity:   "error",
				Message:    fmt.Sprintf("无效的作用域 domain=%q", link.Domain),
				Suggestion: "将 domain 修正为 global、open-source、personal 或 work",
			})
		}

		mode := strings.ToLower(strings.TrimSpace(link.InjectMode))
		if !slices.Contains(validMemoryInjectModes, mode) {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "invalid_mode",
				Severity:   "error",
				Message:    fmt.Sprintf("无效的注入模式 inject_mode=%q", link.InjectMode),
				Suggestion: "将 inject_mode 修正为 always、on_demand、manual 或 off",
			})
		}

		if link.Access != "" && link.Access != "read_only" {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "non_readonly_access",
				Severity:   "warn",
				Message:    fmt.Sprintf("access=%q 不是只读模式", link.Access),
				Suggestion: "保持 access: read_only 以保护原件只读边界",
			})
		}

		srcType := strings.ToLower(strings.TrimSpace(link.SourceType))
		if srcType != "" && !slices.Contains(validMemorySourceTypes, srcType) {
			summary.InvalidFields++
			addIssue(MemoryDiagnostic{
				Code:       "invalid_source_type",
				Severity:   "error",
				Message:    fmt.Sprintf("无效的来源类型 source_type=%q", link.SourceType),
				Suggestion: "将 source_type 修正为 local_file、web_url 或 inline",
			})
		} else {
			switch srcType {
			case "", "local_file":
				if strings.TrimSpace(link.Path) == "" {
					summary.MissingFiles++
					addIssue(MemoryDiagnostic{
						Code:       "empty_path",
						Severity:   "error",
						Message:    "local_file 类型缺少 path",
						Suggestion: "补充有效的本地文件路径，或改为 inline 类型",
					})
				} else {
					resolved, ok := resolveMemoryPath(root, link.Path)
					if !ok {
						summary.MissingFiles++
						addIssue(MemoryDiagnostic{
							Code:         "missing_file",
							Severity:     "error",
							Path:         link.Path,
							ResolvedPath: resolved,
							Message:      fmt.Sprintf("目标文件不存在或不可读：%s", link.Path),
							Suggestion:   fmt.Sprintf("检查文件路径是否移动，或运行 workdeck memory remove %s 清理失效指针", trimmedID),
						})
					}
				}
			case "web_url":
				if strings.TrimSpace(link.URL) == "" {
					summary.InvalidFields++
					addIssue(MemoryDiagnostic{
						Code:       "empty_url",
						Severity:   "error",
						Message:    "web_url 类型缺少 url",
						Suggestion: "补充有效的 HTTP(S) 链接地址",
					})
				} else if _, err := cleanOptionalURL(link.URL); err != nil {
					summary.InvalidFields++
					addIssue(MemoryDiagnostic{
						Code:       "invalid_url",
						Severity:   "error",
						Path:       link.URL,
						Message:    fmt.Sprintf("web_url 地址无效：%v", err),
						Suggestion: "修正为合法的 http:// 或 https:// 链接",
					})
				}
			case "inline":
				if strings.TrimSpace(link.Summary) == "" {
					summary.InvalidFields++
					addIssue(MemoryDiagnostic{
						Code:       "empty_inline",
						Severity:   "warn",
						Message:    "inline 类型缺少 summary 内容",
						Suggestion: "补充 summary 字段以便装配上下文",
					})
				}
			}
		}

		if linkHasError {
			summary.BrokenLinks++
		}
		if !linkHasIssue {
			summary.HealthyLinks++
		}
	}

	summary.IssueCount = len(issues)
	return MemoryDoctorResult{
		Healthy:      summary.IssueCount == 0,
		RegistryPath: filepath.Join(memoriesDir(dir), "links.yaml"),
		Summary:      summary,
		Issues:       issues,
	}, nil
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
