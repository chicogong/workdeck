package workspace

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const blueprintPath = "WorkDeck/BLUEPRINT.md"

type Product struct {
	Stage   string   `json:"stage,omitempty"`
	Gate    string   `json:"gate,omitempty"`
	AsOf    string   `json:"asOf,omitempty"`
	Repos   []string `json:"repos,omitempty"`
	URL     string   `json:"url,omitempty"`
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Shape   string   `json:"shape"`
	Kind    string   `json:"kind,omitempty"`
	Repo    string   `json:"repo,omitempty"`
	Guide   string   `json:"guide,omitempty"`
}

var htmlHeading = regexp.MustCompile(`(?i)^<h1[^>]*>([^<>]+)</h1>`)
var htmlSubtitle = regexp.MustCompile(`(?i)^<p[^>]*>([^<>]+)</p>`)
var dateToken = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
var mdURL = regexp.MustCompile(`\[[^\]]+\]\((https://[^ )]+)\)`)

func productKey(name string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(strings.Split(name, "（")[0], "(")[0]))
}

func tableRow(line string) []string {
	if !strings.HasPrefix(strings.TrimSpace(line), "|") {
		return nil
	}
	cells := strings.Split(strings.Trim(line, " |"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func productShape(text string) string {
	low := strings.ToLower(text)
	if strings.Contains(low, "mac") && strings.Contains(low, "iphone") {
		return "桌面与移动应用"
	}
	for _, rule := range []struct {
		words []string
		kind  string
	}{
		{[]string{"secrets", "vault", "sops", "密钥", "加密"}, "安全 / 密钥库"},
		{[]string{"product-sites", "sites", "官网", "落地页", "生态入口", "门户", "portal"}, "官网 / 站点矩阵"},
		{[]string{"macos", "desktop", "桌面", "桌面端"}, "桌面应用"},
		{[]string{"ios", "android", "小程序", "移动", "mobile"}, "移动应用"},
		{[]string{"voice", "tts", "asr", "audio", "语音", "音频"}, "语音 / AI 引擎"},
		{[]string{"cli", "sdk", "mcp", "plugin", "skill", "命令行", "工具"}, "CLI / 开发工具"},
		{[]string{"scheduler", "pipeline", "relay", "infra", "基础设施", "调度", "运维"}, "基础设施 / 运维"},
		{[]string{"书", "知识库", "知识记录", "笔记", "wiki", "book", "docs"}, "知识产品"},
		{[]string{"浏览器", "web", "在线", "saas", "dashboard"}, "Web 应用"},
	} {
		for _, w := range rule.words {
			if strings.Contains(low, w) {
				return rule.kind
			}
		}
	}
	return ""
}

func resolvedBlueprintPath(root string, cfg CatalogSources) string {
	if cfg.SelfRepo != "" {
		rel := filepath.Clean(filepath.Join(cfg.SelfRepo, "BLUEPRINT.md"))
		if _, err := sourceFile(root, rel); err == nil {
			return rel
		}
	}
	return blueprintPath
}

func portfolio(root string, c *Catalog, cfg CatalogSources) []Product {
	return portfolioWithConfig(root, c, cfg, WorkspaceConfig{}, map[string]RepoMetaConfig{})
}

func portfolioWithConfig(root string, c *Catalog, cfg CatalogSources, wsCfg WorkspaceConfig, repoMetas map[string]RepoMetaConfig) []Product {
	out := []Product{}
	if cfg.SelfRepo != "" {
		self := Product{
			Name:    "WorkDeck",
			Kind:    "product",
			Shape:   "桌面应用",
			Summary: "让一个人从想法、产品蓝图到 Agent 交付都在同一个工作台里安排。",
			Guide:   resolvedBlueprintPath(root, cfg),
		}
		if _, e := safeMember(root, filepath.Join(cfg.SelfRepo, ".git")); e == nil {
			self.Repo = cfg.SelfRepo
		}
		out = append(out, self)
	}

	specs := map[string]Product{}
	if p, e := sourceFile(root, filepath.Join(cfg.ProductsDir, "README.md")); cfg.ProductsDir != "" && e == nil {
		if rows, e := readLines(p); e == nil {
			for _, l := range rows {
				cells := strings.Split(strings.Trim(l, " |"), "|")
				if len(cells) != 3 || !strings.HasPrefix(strings.TrimSpace(cells[0]), "`") {
					continue
				}
				rel := strings.Trim(strings.TrimSpace(cells[0]), "`/")
				if !filepath.IsLocal(rel) {
					continue
				}
				desc := strings.TrimSpace(cells[2])
				name := strings.TrimSpace(cells[1])
				specs[filepath.Join(cfg.ProductsDir, rel)] = Product{Name: name, Summary: desc, Shape: productShape(name + " " + desc)}
			}
		}
	}
	indexedDocs := map[string]bool{}
	for _, g := range c.Resources {
		indexedDocs[filepath.Clean(g.Path)] = true
	}
	for _, r := range c.Repos {
		if !r.Product {
			continue
		}
		cleanPath := filepath.ToSlash(filepath.Clean(r.Path))
		if cfg.SelfRepo != "" && cleanPath == filepath.ToSlash(filepath.Clean(cfg.SelfRepo)) {
			continue
		}
		metaCfg := mergeRepoMeta(repoOverride(r.Path, wsCfg), repoMetas[cleanPath])
		p := specs[r.Path]
		if metaCfg.Name != "" {
			p.Name = metaCfg.Name
		}
		if metaCfg.Summary != "" {
			p.Summary = metaCfg.Summary
		}
		if p.Name == "" || p.Summary == "" {
			readme := filepath.Join(r.Path, "README.md")
			if file, e := sourceFile(root, readme); e == nil && (!r.discovered || indexedDocs[readme]) {
				md := extractMarkdownMeta(file)
				if p.Name == "" && md.Title != "" {
					p.Name = md.Title
				}
				if p.Summary == "" && md.Summary != "" {
					p.Summary = md.Summary
				}
			}
		}
		if p.Name == "" {
			p.Name = r.Name
		}
		if p.Summary == "" {
			p.Summary = r.Purpose
		}
		p.Repo = r.Path
		p.Kind = inferRepoKind(r.Path, wsCfg, metaCfg)
		p.Shape = inferRepoShape(root, r.Path, p.Name, p.Summary, p.Kind, wsCfg, metaCfg)
		if p.Shape == "" {
			p.Shape = "代码仓库"
		}

		candidates := []string{r.Path + "/BLUEPRINT.md", r.Path + "/DESIGN.md", r.Path + "/docs/ROADMAP.md", r.Path + "/ROADMAP.md", r.Path + "/README.md"}
		if cfg.ProductGuides != "" {
			candidates = append([]string{filepath.Join(cfg.ProductGuides, r.Name+".md")}, candidates...)
		}
		for _, rel := range candidates {
			rel = filepath.Clean(rel)
			if r.discovered && !indexedDocs[rel] {
				continue
			}
			if _, e := sourceFile(root, rel); e == nil {
				p.Guide = rel
				c.Resources = append(c.Resources, Resource{Title: p.Name, Path: rel, Category: "产品文档", Tier: "active", Product: r.Name})
				break
			}
		}
		out = append(out, p)
	}
	// Join explicitly catalogued product names and repository URLs when legacy matrix/portfolio files are configured.
	positions := map[string]int{}
	for i, p := range out {
		positions[productKey(p.Name)] = i
	}
	lookup := func(name string) int {
		k := productKey(name)
		if i, ok := positions[k]; ok {
			return i
		}
		positions[k] = len(out)
		out = append(out, Product{Name: name, Kind: "product"})
		return len(out) - 1
	}
	if f, e := sourceFile(root, cfg.Matrix); cfg.Matrix != "" && e == nil {
		lines, _ := readLines(f)
		for _, line := range lines {
			v := tableRow(line)
			if len(v) != 4 || !strings.Contains(v[2], "https://github.com/") {
				continue
			}
			i := lookup(v[0])
			p := &out[i]
			if p.Summary == "" {
				p.Summary = v[1]
			}
			if p.Shape == "" {
				p.Shape = productShape(v[0] + " " + v[1])
				if p.Shape == "" {
					p.Shape = "创作产品"
				}
			}
			if p.Kind == "" {
				p.Kind = "product"
			}
			if p.Guide == "" {
				p.Guide = cfg.Matrix
			}
			for _, m := range mdURL.FindAllStringSubmatch(v[2], -1) {
				for _, r := range c.Repos {
					if r.Remote == githubURL(m[1]) {
						p.Repos = append(p.Repos, r.Path)
					}
				}
			}
			if m := mdURL.FindStringSubmatch(v[3]); m != nil {
				p.URL = m[1]
			}
		}
	}
	if f, e := sourceFile(root, cfg.Portfolio); cfg.Portfolio != "" && e == nil {
		lines, _ := readLines(f)
		active := false
		asOf := ""
		for _, line := range lines {
			if strings.Contains(line, "快照") && asOf == "" {
				asOf = dateToken.FindString(line)
			}
			if strings.HasPrefix(line, "## ") {
				active = strings.TrimSpace(line) == "## 当前组合"
				continue
			}
			if !active {
				continue
			}
			v := tableRow(line)
			if len(v) != 5 || v[0] == "产品" || strings.HasPrefix(v[0], "--") {
				continue
			}
			i := lookup(v[0])
			p := &out[i]
			p.Stage = v[3]
			p.Gate = v[4]
			p.AsOf = asOf
			if p.Summary == "" {
				p.Summary = v[1]
			}
			if p.Shape == "" {
				p.Shape = inferRepoShape(root, p.Repo, v[0], p.Summary, p.Kind, wsCfg, RepoMetaConfig{})
			}
			if p.Kind == "" {
				p.Kind = "product"
			}
			if p.Guide == "" {
				p.Guide = cfg.Portfolio
			}
		}
	}

	kindRank := func(k string) int {
		switch k {
		case "", "product":
			return 0
		case "infra":
			return 1
		case "ops":
			return 2
		case "experiment":
			return 3
		default:
			return 4
		}
	}
	startIdx := 0
	if cfg.SelfRepo != "" && len(out) > 0 {
		startIdx = 1
	}
	if len(out) > startIdx+1 {
		sort.SliceStable(out[startIdx:], func(i, j int) bool {
			a, b := out[startIdx+i], out[startIdx+j]
			ra, rb := kindRank(a.Kind), kindRank(b.Kind)
			if ra != rb {
				return ra < rb
			}
			return a.Name < b.Name
		})
	}
	return out
}
