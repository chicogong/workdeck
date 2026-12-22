package workspace

import (
	"bufio"
	"html"
	"os"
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
	}{{[]string{"macos", "桌面", "桌面端"}, "桌面应用"}, {[]string{"ios", "小程序", "移动"}, "移动应用"}, {[]string{"书", "知识库", "知识记录", "笔记"}, "知识产品"}, {[]string{"浏览器", "web", "在线"}, "Web 应用"}} {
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
	out := []Product{{Name: "WorkDeck", Shape: "桌面应用", Summary: "让一个人从想法、产品蓝图到 Agent 交付都在同一个工作台里安排。", Guide: resolvedBlueprintPath(root, cfg)}}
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
				specs[filepath.Join(cfg.ProductsDir, rel)] = Product{Name: name, Summary: desc, Shape: productShape(name + desc)}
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
		p := specs[r.Path]
		if p.Name == "" {
			p.Name = r.Name
			p.Summary = r.Purpose
			readme := filepath.Join(r.Path, "README.md")
			if file, e := sourceFile(root, readme); e == nil && (!r.discovered || indexedDocs[readme]) {
				if f, e := os.Open(file); e == nil {
					scan := bufio.NewScanner(f)
					for n := 0; n < 20 && scan.Scan(); n++ {
						line := strings.TrimSpace(scan.Text())
						if m := htmlHeading.FindStringSubmatch(line); m != nil {
							p.Name = html.UnescapeString(m[1])
						} else if m := htmlSubtitle.FindStringSubmatch(line); m != nil && p.Summary == "" {
							p.Summary = html.UnescapeString(m[1])
						} else if strings.HasPrefix(line, "# ") {
							p.Name = strings.TrimSpace(line[2:])
						} else if p.Summary == "" && len([]rune(line)) >= 12 && !strings.ContainsAny(line[:1], "#[!<|`-*") {
							p.Summary = line
							break
						}
					}
					f.Close()
				}
			}
		}
		p.Repo = r.Path
		if p.Shape == "" {
			p.Shape = productShape(p.Name + p.Summary)
		}
		candidates := []string{r.Path + "/BLUEPRINT.md", r.Path + "/docs/ROADMAP.md", r.Path + "/ROADMAP.md", r.Path + "/README.md"}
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
				c.Resources = append(c.Resources, Resource{Title: p.Name, Path: rel, Category: "产品文档"})
				break
			}
		}
		out = append(out, p)
	}
	// Join explicitly catalogued product names and repository URLs. Keep dated strategy
	// snapshots separate from the live task queue and from user-authored next steps.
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
		out = append(out, Product{Name: name})
		return len(out) - 1
	}
	if f, e := sourceFile(root, cfg.Matrix); e == nil {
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
				p.Shape = "创作产品"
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
	if f, e := sourceFile(root, cfg.Portfolio); e == nil {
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
				p.Shape = productShape(v[0] + v[1])
			}
			if p.Guide == "" {
				p.Guide = cfg.Portfolio
			}
		}
	}
	if _, e := safeMember(root, filepath.Join(cfg.SelfRepo, ".git")); cfg.SelfRepo != "" && e == nil {
		out[0].Repo = cfg.SelfRepo
	}
	sort.SliceStable(out[1:], func(i, j int) bool { return out[i+1].Name < out[j+1].Name })
	return out
}
