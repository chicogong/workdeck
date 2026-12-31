package workspace

import (
	"bufio"
	"fmt"
	"html"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// WorkspaceConfig is the optional, workspace-scoped configuration stored at
// .workdeck/workspace.yaml. It lets any open-source user map their own folder
// layout to WorkDeck kinds and document tiers without touching business repos.
type WorkspaceConfig struct {
	Version   int                       `yaml:"version,omitempty" json:"version,omitempty"`
	Groups    []WorkspaceGroupRule      `yaml:"groups,omitempty" json:"groups,omitempty"`
	Ignore    []string                  `yaml:"ignore,omitempty" json:"ignore,omitempty"`
	Overrides map[string]RepoMetaConfig `yaml:"overrides,omitempty" json:"overrides,omitempty"`
}

// WorkspaceGroupRule maps glob patterns (relative to workspace root) to default
// repository kind, document tier, and optional shape.
type WorkspaceGroupRule struct {
	Match []string `yaml:"match" json:"match"`
	Kind  string   `yaml:"kind,omitempty" json:"kind,omitempty"`
	Tier  string   `yaml:"tier,omitempty" json:"tier,omitempty"`
	Shape string   `yaml:"shape,omitempty" json:"shape,omitempty"`
}

// RepoMetaConfig is the optional per-repository metadata stored at
// <repo>/.workdeck.yaml (or under WorkspaceConfig.Overrides).
type RepoMetaConfig struct {
	Name    string          `yaml:"name,omitempty" json:"name,omitempty"`
	Summary string          `yaml:"summary,omitempty" json:"summary,omitempty"`
	Kind    string          `yaml:"kind,omitempty" json:"kind,omitempty"`
	Shape   string          `yaml:"shape,omitempty" json:"shape,omitempty"`
	Tier    string          `yaml:"tier,omitempty" json:"tier,omitempty"`
	Docs    *RepoDocsConfig `yaml:"docs,omitempty" json:"docs,omitempty"`
}

type RepoDocsConfig struct {
	Primary []string `yaml:"primary,omitempty" json:"primary,omitempty"`
	Ignore  []string `yaml:"ignore,omitempty" json:"ignore,omitempty"`
}

var (
	validRepoKinds = map[string]bool{
		"product": true, "infra": true, "ops": true, "experiment": true, "archive": true,
	}
	validDocTiers = map[string]bool{
		"active": true, "snapshot": true, "archive": true,
	}
	compactDateToken = regexp.MustCompile(`(?:^|[-_/])20\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])(?:$|[-_.])`)
	inlineMDLink     = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
)

func loadWorkspaceConfig(root string) (WorkspaceConfig, bool, error) {
	var cfg WorkspaceConfig
	p, err := sourceFile(root, ".workdeck/workspace.yaml")
	if os.IsNotExist(err) {
		return cfg, false, nil
	}
	if err != nil {
		return cfg, false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return cfg, true, err
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, true, fmt.Errorf("解析 .workdeck/workspace.yaml 失败: %w", err)
	}
	if err := validateWorkspaceConfig(cfg); err != nil {
		return cfg, true, err
	}
	return cfg, true, nil
}

func validateWorkspaceConfig(cfg WorkspaceConfig) error {
	for i, g := range cfg.Groups {
		if g.Kind != "" && !validRepoKinds[strings.ToLower(g.Kind)] {
			return fmt.Errorf("groups[%d].kind 无效: %q", i, g.Kind)
		}
		if g.Tier != "" && !validDocTiers[strings.ToLower(g.Tier)] {
			return fmt.Errorf("groups[%d].tier 无效: %q", i, g.Tier)
		}
	}
	for k, ov := range cfg.Overrides {
		if err := validateRepoMetaConfig(ov); err != nil {
			return fmt.Errorf("overrides[%q]: %w", k, err)
		}
	}
	return nil
}

func validateRepoMetaConfig(m RepoMetaConfig) error {
	if m.Kind != "" && !validRepoKinds[strings.ToLower(m.Kind)] {
		return fmt.Errorf("kind 无效: %q（允许: product|infra|ops|experiment|archive）", m.Kind)
	}
	if m.Tier != "" && !validDocTiers[strings.ToLower(m.Tier)] {
		return fmt.Errorf("tier 无效: %q（允许: active|snapshot|archive）", m.Tier)
	}
	return nil
}

func loadRepoMetaConfig(root, repoRel string) (RepoMetaConfig, bool, error) {
	var meta RepoMetaConfig
	if repoRel == "" {
		return meta, false, nil
	}
	rel := ".workdeck.yaml"
	if repoRel != "." {
		rel = filepath.Join(repoRel, ".workdeck.yaml")
	}
	p, err := sourceFile(root, rel)
	if os.IsNotExist(err) {
		return meta, false, nil
	}
	if err != nil {
		return meta, false, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return meta, true, err
	}
	if err := yaml.Unmarshal(b, &meta); err != nil {
		return meta, true, fmt.Errorf("解析 %s 失败: %w", rel, err)
	}
	if err := validateRepoMetaConfig(meta); err != nil {
		return meta, true, err
	}
	return meta, true, nil
}

func matchWorkspaceGlob(pattern, rel string) bool {
	pattern = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(pattern), "./"))
	rel = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(rel), "./"))
	if pattern == "" {
		return false
	}
	if pattern == rel {
		return true
	}
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	if strings.HasPrefix(pattern, "**/") {
		suffix := strings.TrimPrefix(pattern, "**/")
		if ok, _ := path.Match(suffix, path.Base(rel)); ok {
			return true
		}
		return strings.HasSuffix(rel, "/"+suffix) || rel == suffix
	}
	ok, err := path.Match(pattern, rel)
	return err == nil && ok
}

func matchGroupRule(rel string, cfg WorkspaceConfig) (WorkspaceGroupRule, bool) {
	for _, g := range cfg.Groups {
		for _, pat := range g.Match {
			if matchWorkspaceGlob(pat, rel) {
				return g, true
			}
		}
	}
	return WorkspaceGroupRule{}, false
}

func repoOverride(rel string, cfg WorkspaceConfig) RepoMetaConfig {
	rel = filepath.ToSlash(filepath.Clean(rel))
	if ov, ok := cfg.Overrides[rel]; ok {
		return ov
	}
	return RepoMetaConfig{}
}

func mergeRepoMeta(base, override RepoMetaConfig) RepoMetaConfig {
	out := base
	if override.Name != "" {
		out.Name = override.Name
	}
	if override.Summary != "" {
		out.Summary = override.Summary
	}
	if override.Kind != "" {
		out.Kind = override.Kind
	}
	if override.Shape != "" {
		out.Shape = override.Shape
	}
	if override.Tier != "" {
		out.Tier = override.Tier
	}
	if override.Docs != nil {
		if out.Docs == nil {
			out.Docs = &RepoDocsConfig{
				Primary: append([]string(nil), override.Docs.Primary...),
				Ignore:  append([]string(nil), override.Docs.Ignore...),
			}
		} else {
			merged := &RepoDocsConfig{
				Primary: append([]string(nil), out.Docs.Primary...),
				Ignore:  append([]string(nil), out.Docs.Ignore...),
			}
			merged.Primary = append(merged.Primary, override.Docs.Primary...)
			merged.Ignore = append(merged.Ignore, override.Docs.Ignore...)
			out.Docs = merged
		}
	}
	return out
}

func isIgnoredByWorkspace(rel string, wsCfg WorkspaceConfig) bool {
	cleanRel := filepath.ToSlash(filepath.Clean(rel))
	for _, pat := range wsCfg.Ignore {
		p := filepath.ToSlash(strings.TrimSuffix(strings.TrimSpace(pat), "/"))
		if p == "" {
			continue
		}
		if matchWorkspaceGlob(p, cleanRel) || matchWorkspaceGlob(p+"/**", cleanRel) {
			return true
		}
	}
	return false
}

func isDocIgnoredByRepo(docRel, repoRel string, metaCfg RepoMetaConfig) bool {
	if metaCfg.Docs == nil || len(metaCfg.Docs.Ignore) == 0 {
		return false
	}
	cleanDoc := filepath.ToSlash(filepath.Clean(docRel))
	cleanRepo := filepath.ToSlash(filepath.Clean(repoRel))
	relInRepo := cleanDoc
	if cleanRepo != "" && cleanRepo != "." {
		relInRepo = strings.TrimPrefix(cleanDoc, cleanRepo+"/")
	}
	for _, pat := range metaCfg.Docs.Ignore {
		p := filepath.ToSlash(strings.TrimSuffix(strings.TrimSpace(pat), "/"))
		if p == "" {
			continue
		}
		if matchWorkspaceGlob(p, relInRepo) || matchWorkspaceGlob(p+"/**", relInRepo) ||
			matchWorkspaceGlob(p, cleanDoc) || matchWorkspaceGlob(p+"/**", cleanDoc) {
			return true
		}
	}
	return false
}

type markdownMeta struct {
	Title   string
	Summary string
	HasH1   bool
}

// extractMarkdownMeta reads the head of a Markdown file, skipping YAML
// frontmatter, fenced code blocks, HTML comments, and badge lines to avoid
// false-positive headings (such as `# install` inside shell snippets).
func extractMarkdownMeta(absPath string) markdownMeta {
	f, err := os.Open(absPath)
	if err != nil {
		return markdownMeta{}
	}
	defer f.Close()

	var meta markdownMeta
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 0, 16*1024), 256*1024)

	inFrontmatter := false
	inFence := false
	fenceChar := ""
	inHTMLComment := false

	for lineNo := 0; lineNo < 80 && scan.Scan(); lineNo++ {
		raw := scan.Text()
		line := strings.TrimSpace(raw)

		if lineNo == 0 && line == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if line == "---" || line == "..." {
				inFrontmatter = false
				continue
			}
			low := strings.ToLower(line)
			if strings.HasPrefix(low, "title:") && meta.Title == "" {
				meta.Title = cleanYAMLValue(line[len("title:"):])
			} else if strings.HasPrefix(low, "summary:") && meta.Summary == "" {
				meta.Summary = cleanSummaryLine(cleanYAMLValue(line[len("summary:"):]))
			} else if strings.HasPrefix(low, "description:") && meta.Summary == "" {
				meta.Summary = cleanSummaryLine(cleanYAMLValue(line[len("description:"):]))
			}
			continue
		}

		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			ch := line[:3]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
				fenceChar = ""
			}
			continue
		}
		if inFence {
			continue
		}

		if inHTMLComment {
			if strings.Contains(line, "-->") {
				inHTMLComment = false
			}
			continue
		}
		if strings.HasPrefix(line, "<!--") {
			if !strings.Contains(line, "-->") {
				inHTMLComment = true
			}
			continue
		}
		if line == "" {
			continue
		}

		if m := htmlHeading.FindStringSubmatch(line); m != nil && meta.Title == "" {
			meta.Title = strings.TrimSpace(html.UnescapeString(m[1]))
			meta.HasH1 = meta.Title != ""
			continue
		}
		if strings.HasPrefix(line, "# ") && !strings.HasPrefix(line, "##") && meta.Title == "" {
			meta.Title = cleanTitleLine(strings.TrimSpace(line[2:]))
			meta.HasH1 = meta.Title != ""
			continue
		}
		if m := htmlSubtitle.FindStringSubmatch(line); m != nil && meta.Summary == "" {
			cand := cleanSummaryLine(html.UnescapeString(m[1]))
			if len([]rune(cand)) >= 8 {
				meta.Summary = cand
			}
			continue
		}
		if meta.Summary == "" && isSummaryCandidate(line) {
			cand := cleanSummaryLine(line)
			if len([]rune(cand)) >= 8 {
				meta.Summary = cand
			}
		}
		if meta.Title != "" && meta.Summary != "" {
			break
		}
	}
	return meta
}

func cleanYAMLValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Trim(v, `"'`)
	return strings.TrimSpace(v)
}

func cleanTitleLine(s string) string {
	s = inlineMDLink.ReplaceAllString(s, "$1")
	s = strings.TrimRight(strings.TrimSpace(s), "# ")
	return strings.TrimSpace(s)
}

func cleanSummaryLine(s string) string {
	s = inlineMDLink.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 140 {
		return strings.TrimSpace(string(runes[:137])) + "…"
	}
	return s
}

func isSummaryCandidate(line string) bool {
	if line == "" {
		return false
	}
	for _, prefix := range []string{"#", "![", "[![", "<", "|", "---", "***", "___", "- ", "* ", "+ ", ">"} {
		if strings.HasPrefix(line, prefix) {
			return false
		}
	}
	return true
}

func humanizeSlug(slug string) string {
	slug = strings.TrimSuffix(filepath.Base(slug), filepath.Ext(slug))
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 0 {
		return slug
	}
	for i, p := range parts {
		if p == "" {
			continue
		}
		r := []rune(p)
		if r[0] >= 'a' && r[0] <= 'z' {
			r[0] -= 'a' - 'A'
		}
		parts[i] = string(r)
	}
	return strings.Join(parts, " ")
}

func inferRepoKind(rel string, wsCfg WorkspaceConfig, repoMeta RepoMetaConfig) string {
	if k := strings.ToLower(strings.TrimSpace(repoMeta.Kind)); validRepoKinds[k] {
		return k
	}
	if ov := repoOverride(rel, wsCfg); validRepoKinds[strings.ToLower(ov.Kind)] {
		return strings.ToLower(ov.Kind)
	}
	if g, ok := matchGroupRule(rel, wsCfg); ok && validRepoKinds[strings.ToLower(g.Kind)] {
		return strings.ToLower(g.Kind)
	}
	slash := strings.ToLower(filepath.ToSlash(filepath.Clean(rel)))
	top := strings.Split(slash, "/")[0]
	base := path.Base(slash)

	switch {
	case top == "archive" || strings.HasPrefix(top, "archive") || top == "legacy" || strings.HasPrefix(base, "legacy") || strings.Contains(base, "deprecated"):
		return "archive"
	case top == "experiments" || strings.HasPrefix(top, "experiment") || top == "playground" || top == "sandbox" || strings.HasPrefix(base, "demo-") || strings.HasSuffix(base, "-poc"):
		return "experiment"
	case top == "infra" || top == "tools" || top == "tool" || top == "ops" || top == "scripts" || top == "skills" || top == "workspace" ||
		strings.HasSuffix(base, "-vault") || strings.HasSuffix(base, "-sites") || strings.HasSuffix(base, "-infra") || strings.HasSuffix(base, "-tools"):
		return "infra"
	case top == "personal" || top == "profile" || top == "command-center":
		return "ops"
	default:
		return "product"
	}
}

func inferRepoShape(root, rel, name, summary, kind string, wsCfg WorkspaceConfig, repoMeta RepoMetaConfig) string {
	if s := strings.TrimSpace(repoMeta.Shape); s != "" {
		return s
	}
	if ov := repoOverride(rel, wsCfg); strings.TrimSpace(ov.Shape) != "" {
		return strings.TrimSpace(ov.Shape)
	}
	if g, ok := matchGroupRule(rel, wsCfg); ok && strings.TrimSpace(g.Shape) != "" {
		return strings.TrimSpace(g.Shape)
	}
	if s := productShape(name + " " + summary + " " + filepath.Base(rel)); s != "" {
		return s
	}
	// Tech-stack file heuristics (universal, zero personal hardcoding).
	if root != "" && rel != "" {
		dir := filepath.Join(root, rel)
		exists := func(f string) bool {
			_, err := os.Lstat(filepath.Join(dir, f))
			return err == nil
		}
		switch {
		case exists("SKILL.md"):
			return "Agent Skill"
		case exists("Package.swift"):
			return "桌面 / 移动应用"
		case exists("go.mod") || exists("Cargo.toml"):
			return "CLI / 后端服务"
		case exists("package.json"):
			return "Web / JS 项目"
		case exists("pyproject.toml") || exists("requirements.txt"):
			return "Python 工具 / 模型"
		}
	}
	switch kind {
	case "infra":
		return "基础设施 / 工具"
	case "ops":
		return "运营 / 资料库"
	case "experiment":
		return "实验项目"
	case "archive":
		return "归档仓库"
	default:
		return "代码仓库"
	}
}

func isFrontDoorDoc(rel string) bool {
	base := strings.ToLower(path.Base(filepath.ToSlash(rel)))
	switch base {
	case "readme.md", "index.md", "agents.md", "blueprint.md", "design.md", "roadmap.md":
		return true
	default:
		return false
	}
}

func hasDatedDocName(rel string) bool {
	base := path.Base(filepath.ToSlash(rel))
	return dateToken.MatchString(base) || compactDateToken.MatchString(base)
}

func classifyDocTier(rel, repoRel string, wsCfg WorkspaceConfig, repoMeta RepoMetaConfig) string {
	slash := strings.ToLower(filepath.ToSlash(filepath.Clean(rel)))
	if repoMeta.Docs != nil {
		for _, p := range repoMeta.Docs.Primary {
			cand := filepath.ToSlash(filepath.Clean(p))
			if repoRel != "" && repoRel != "." {
				cand = filepath.ToSlash(filepath.Clean(filepath.Join(repoRel, p)))
			}
			if strings.ToLower(cand) == slash {
				return "active"
			}
		}
	}
	parts := strings.Split(slash, "/")
	for _, seg := range parts {
		if seg == "archive" || seg == "archived" || seg == "experiments" || seg == "legacy" || seg == "deprecated" {
			return "archive"
		}
	}
	for _, seg := range parts {
		if seg == "snapshots" || seg == "reports" || seg == "audits" {
			return "snapshot"
		}
	}
	if hasDatedDocName(slash) {
		return "snapshot"
	}
	if t := strings.ToLower(strings.TrimSpace(repoMeta.Tier)); validDocTiers[t] {
		if t == "archive" || !isFrontDoorDoc(slash) {
			return t
		}
	}
	if repoRel != "" {
		if ov := repoOverride(repoRel, wsCfg); validDocTiers[strings.ToLower(ov.Tier)] {
			t := strings.ToLower(ov.Tier)
			if t == "archive" || !isFrontDoorDoc(slash) {
				return t
			}
		}
	}
	if g, ok := matchGroupRule(rel, wsCfg); ok && validDocTiers[strings.ToLower(g.Tier)] {
		t := strings.ToLower(g.Tier)
		if t == "archive" || !isFrontDoorDoc(slash) {
			return t
		}
	}
	return "active"
}

func findRepoForDoc(rel string, repoSet map[string]bool) string {
	cur := filepath.ToSlash(filepath.Clean(rel))
	for {
		dir := path.Dir(cur)
		if dir == "." || dir == "/" || dir == cur {
			if repoSet["."] {
				return "."
			}
			return ""
		}
		if repoSet[dir] {
			return dir
		}
		cur = dir
	}
}

func docProductName(rel, repoRel string) string {
	if repoRel != "" && repoRel != "." {
		return path.Base(filepath.ToSlash(repoRel))
	}
	parts := strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/")
	if len(parts) >= 2 && (parts[0] == "products" || parts[0] == "open-source" || parts[0] == "voice" || parts[0] == "tools" || parts[0] == "infra" || parts[0] == "experiments" || parts[0] == "aimake-labs" || parts[0] == "skills" || parts[0] == "personal") {
		return parts[1]
	}
	if len(parts) >= 1 && parts[0] != "." {
		return parts[0]
	}
	return ""
}

func enrichResource(root string, g Resource, repoSet map[string]bool, wsCfg WorkspaceConfig, repoMetas map[string]RepoMetaConfig) Resource {
	cleanPath := filepath.ToSlash(filepath.Clean(g.Path))
	repoRel := findRepoForDoc(cleanPath, repoSet)
	metaCfg := mergeRepoMeta(repoOverride(repoRel, wsCfg), repoMetas[repoRel])

	if g.Product == "" {
		g.Product = docProductName(cleanPath, repoRel)
	}
	if g.Tier == "" {
		g.Tier = classifyDocTier(cleanPath, repoRel, wsCfg, metaCfg)
	}
	if abs, err := sourceFile(root, g.Path); err == nil {
		if st, err := os.Stat(abs); err == nil && g.Updated == "" {
			g.Updated = st.ModTime().UTC().Format(time.RFC3339)
		}
		if g.Title == "" || filepath.ToSlash(filepath.Clean(g.Title)) == cleanPath {
			md := extractMarkdownMeta(abs)
			if md.Title != "" {
				g.Title = md.Title
			} else {
				g.Title = humanizeSlug(cleanPath)
			}
		}
	} else if g.Title == "" || filepath.ToSlash(filepath.Clean(g.Title)) == cleanPath {
		g.Title = humanizeSlug(cleanPath)
	}
	return g
}

// DocsListResult is the low-token JSON payload returned by `workdeck docs list/search`.
type DocsListResult struct {
	Tier          string     `json:"tier"`
	Product       string     `json:"product,omitempty"`
	Query         string     `json:"query,omitempty"`
	Total         int        `json:"total"`
	ActiveCount   int        `json:"active_count"`
	SnapshotCount int        `json:"snapshot_count"`
	ArchiveCount  int        `json:"archive_count"`
	Items         []Resource `json:"items"`
}

func (l Location) docsList(in Input) DocsListResult {
	c := l.catalog()
	tier := strings.ToLower(strings.TrimSpace(in.Tier))
	if tier == "" {
		tier = "active"
	}
	productFilter := strings.ToLower(strings.TrimSpace(in.Product))
	query := strings.ToLower(strings.TrimSpace(in.Query))
	if query == "" {
		query = strings.ToLower(strings.TrimSpace(in.Q))
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 30
	}

	res := DocsListResult{
		Tier:    tier,
		Product: in.Product,
		Query:   query,
		Items:   []Resource{},
	}
	for _, r := range c.Resources {
		rt := r.Tier
		if rt == "" {
			rt = "active"
		}
		if productFilter != "" {
			pLow := strings.ToLower(r.Product)
			pathLow := strings.ToLower(r.Path)
			if pLow != productFilter && !strings.Contains(pLow, productFilter) && !strings.Contains(pathLow, productFilter) {
				continue
			}
		}
		if query != "" {
			hay := strings.ToLower(r.Title + " " + r.Path + " " + r.Product + " " + r.Category)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		switch rt {
		case "snapshot":
			res.SnapshotCount++
		case "archive":
			res.ArchiveCount++
		default:
			res.ActiveCount++
		}
		if tier != "all" && rt != tier {
			continue
		}
		res.Total++
		if len(res.Items) < limit {
			res.Items = append(res.Items, r)
		}
	}
	return res
}

// InitPlanGroup summarizes one top-level directory discovered in the workspace.
type InitPlanGroup struct {
	Directory     string `json:"directory"`
	RepoCount     int    `json:"repo_count"`
	SuggestedKind string `json:"suggested_kind"`
	SuggestedTier string `json:"suggested_tier"`
}

// InitPlanResult is the read-only onboarding blueprint returned by `workdeck init --plan --json`.
type InitPlanResult struct {
	Root            string          `json:"root"`
	WorkspaceConfig string          `json:"workspace_config_path"`
	ConfigExists    bool            `json:"config_exists"`
	RepoCount       int             `json:"repo_count"`
	DocCount        int             `json:"doc_count"`
	DatedDocCount   int             `json:"dated_doc_count"`
	Groups          []InitPlanGroup `json:"groups"`
	NeedsAttention  []string        `json:"needs_attention,omitempty"`
	SuggestedConfig WorkspaceConfig `json:"suggested_config"`
	SuggestedYAML   string          `json:"suggested_yaml"`
}

func (l Location) initPlan() (InitPlanResult, error) {
	idx, err := discover(l.Root)
	if err != nil {
		return InitPlanResult{}, err
	}
	_, exists, _ := loadWorkspaceConfig(l.Root)

	topCounts := map[string]int{}
	for _, rel := range idx.Repos {
		top := strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/")[0]
		topCounts[top]++
	}
	tops := make([]string, 0, len(topCounts))
	for k := range topCounts {
		tops = append(tops, k)
	}
	sort.Strings(tops)

	var groups []InitPlanGroup
	byRule := map[string][]string{} // "kind|tier" -> match patterns
	for _, top := range tops {
		sample := top
		if top != "." {
			sample = top + "/sample"
		}
		kind := inferRepoKind(sample, WorkspaceConfig{}, RepoMetaConfig{})
		tier := "active"
		if kind == "archive" || kind == "experiment" {
			tier = "archive"
		} else if kind == "ops" {
			tier = "snapshot"
		}
		groups = append(groups, InitPlanGroup{
			Directory:     top,
			RepoCount:     topCounts[top],
			SuggestedKind: kind,
			SuggestedTier: tier,
		})
		if top != "." {
			key := kind + "|" + tier
			byRule[key] = append(byRule[key], top+"/**")
		}
	}

	var rules []WorkspaceGroupRule
	ruleKeys := []string{"product|active", "infra|active", "ops|snapshot", "experiment|archive", "archive|archive"}
	for _, rk := range ruleKeys {
		pats := byRule[rk]
		if len(pats) == 0 {
			continue
		}
		sort.Strings(pats)
		parts := strings.Split(rk, "|")
		rules = append(rules, WorkspaceGroupRule{
			Match: pats,
			Kind:  parts[0],
			Tier:  parts[1],
		})
	}
	suggested := WorkspaceConfig{
		Version: 1,
		Groups:  rules,
	}
	yamlBytes, _ := yaml.Marshal(suggested)

	datedDocs := 0
	for _, g := range idx.Guides {
		if hasDatedDocName(g.Path) {
			datedDocs++
		}
	}

	var attention []string
	for _, rel := range idx.Repos {
		readmeRel := "README.md"
		if rel != "." {
			readmeRel = filepath.Join(rel, "README.md")
		}
		readmePath, err := sourceFile(l.Root, readmeRel)
		if err != nil {
			if os.IsNotExist(err) {
				attention = append(attention, rel+": missing README.md")
			} else {
				attention = append(attention, rel+": README.md rejected (symlink or non-regular file)")
			}
			continue
		}
		md := extractMarkdownMeta(readmePath)
		base := filepath.Base(rel)
		if !md.HasH1 || strings.EqualFold(strings.TrimSpace(md.Title), base) {
			attention = append(attention, rel+": README.md lacks descriptive # H1 title")
		}
	}
	if len(attention) > 15 {
		attention = append(attention[:15], fmt.Sprintf("...and %d more", len(attention)-15))
	}

	return InitPlanResult{
		Root:            l.Root,
		WorkspaceConfig: ".workdeck/workspace.yaml",
		ConfigExists:    exists,
		RepoCount:       len(idx.Repos),
		DocCount:        len(idx.Guides),
		DatedDocCount:   datedDocs,
		Groups:          groups,
		NeedsAttention:  attention,
		SuggestedConfig: suggested,
		SuggestedYAML:   string(yamlBytes),
	}, nil
}

// RepoDoctorIssue describes one hygiene finding on a repository or workspace config.
type RepoDoctorIssue struct {
	Repo     string `json:"repo"`
	Code     string `json:"code"`
	Severity string `json:"severity"` // error | warning | info
	Message  string `json:"message"`
	FixHint  string `json:"fix_hint"`
}

// RepoDoctorReport is returned by `workdeck doctor --repos --json`.
type RepoDoctorReport struct {
	Root         string            `json:"root"`
	ReposChecked int               `json:"repos_checked"`
	IssueCount   int               `json:"issue_count"`
	Healthy      bool              `json:"healthy"`
	Issues       []RepoDoctorIssue `json:"issues"`
}

func (l Location) doctorRepos() (RepoDoctorReport, error) {
	rep := RepoDoctorReport{
		Root:   l.Root,
		Issues: []RepoDoctorIssue{},
	}
	wsCfg, _, wsErr := loadWorkspaceConfig(l.Root)
	if wsErr != nil {
		rep.Issues = append(rep.Issues, RepoDoctorIssue{
			Repo:     ".workdeck/workspace.yaml",
			Code:     "invalid_workspace_yaml",
			Severity: "error",
			Message:  wsErr.Error(),
			FixHint:  "Fix YAML syntax or kind/tier enum values in .workdeck/workspace.yaml",
		})
	}
	idx, err := discover(l.Root)
	if err != nil {
		return rep, err
	}
	rep.ReposChecked = len(idx.Repos)
	for _, rel := range idx.Repos {
		metaCfg, _, metaErr := loadRepoMetaConfig(l.Root, rel)
		if metaErr != nil {
			rep.Issues = append(rep.Issues, RepoDoctorIssue{
				Repo:     rel,
				Code:     "invalid_workdeck_yaml",
				Severity: "error",
				Message:  metaErr.Error(),
				FixHint:  "Fix .workdeck.yaml syntax or kind/tier enum values",
			})
		}
		kind := inferRepoKind(rel, wsCfg, metaCfg)
		if kind == "archive" || kind == "experiment" {
			continue
		}
		readmeRel := "README.md"
		if rel != "." {
			readmeRel = filepath.Join(rel, "README.md")
		}
		readmePath, err := sourceFile(l.Root, readmeRel)
		if err != nil {
			if os.IsNotExist(err) {
				rep.Issues = append(rep.Issues, RepoDoctorIssue{
					Repo:     rel,
					Code:     "missing_readme",
					Severity: "warning",
					Message:  "Repository is missing README.md",
					FixHint:  "Add README.md with a descriptive # Title and 1-sentence summary",
				})
			} else {
				rep.Issues = append(rep.Issues, RepoDoctorIssue{
					Repo:     rel,
					Code:     "unsafe_readme",
					Severity: "warning",
					Message:  fmt.Sprintf("README.md rejected: %v", err),
					FixHint:  "Replace symlinked or non-regular README.md with a regular file inside the repository",
				})
			}
		} else {
			md := extractMarkdownMeta(readmePath)
			base := filepath.Base(rel)
			if metaCfg.Name == "" && repoOverride(rel, wsCfg).Name == "" && (!md.HasH1 || strings.EqualFold(strings.TrimSpace(md.Title), base)) {
				rep.Issues = append(rep.Issues, RepoDoctorIssue{
					Repo:     rel,
					Code:     "bare_title",
					Severity: "warning",
					Message:  fmt.Sprintf("README.md lacks a descriptive # H1 title (found %q)", md.Title),
					FixHint:  "Add a clear # Title heading to README.md or set name in .workdeck.yaml",
				})
			}
			if metaCfg.Summary == "" && repoOverride(rel, wsCfg).Summary == "" && md.Summary == "" {
				rep.Issues = append(rep.Issues, RepoDoctorIssue{
					Repo:     rel,
					Code:     "missing_summary",
					Severity: "warning",
					Message:  "README.md lacks a readable 1-sentence summary paragraph",
					FixHint:  "Add a concise summary line below the # Title in README.md or set summary in .workdeck.yaml",
				})
			}
		}
		// Check for dated reports sitting flat in docs/ root instead of docs/snapshots/.
		docsDir := filepath.Join(l.Root, rel, "docs")
		if ents, err := os.ReadDir(docsDir); err == nil {
			dated := 0
			for _, ent := range ents {
				if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ".md") && hasDatedDocName(ent.Name()) {
					dated++
				}
			}
			if dated > 0 {
				rep.Issues = append(rep.Issues, RepoDoctorIssue{
					Repo:     rel,
					Code:     "unarchived_dated_docs",
					Severity: "info",
					Message:  fmt.Sprintf("%d dated report(s) sit flat in docs/ root", dated),
					FixHint:  "Move dated reports into docs/snapshots/ to keep docs/ root focused on evergreen guides",
				})
			}
		}
	}
	rep.IssueCount = len(rep.Issues)
	hasErrOrWarn := false
	for _, iss := range rep.Issues {
		if iss.Severity == "error" || iss.Severity == "warning" {
			hasErrOrWarn = true
			break
		}
	}
	rep.Healthy = !hasErrOrWarn
	return rep, nil
}
