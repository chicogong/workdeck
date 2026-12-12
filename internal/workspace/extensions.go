package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type TaxonomyCategory struct {
	ID    string   `yaml:"id" json:"id"`
	Label string   `yaml:"label" json:"label"`
	Icon  string   `yaml:"icon,omitempty" json:"icon,omitempty"`
	Items []string `yaml:"items,omitempty" json:"items,omitempty"`
}

type TaxonomyDimension struct {
	Key    string   `yaml:"key" json:"key"`
	Label  string   `yaml:"label" json:"label"`
	Values []string `yaml:"values,omitempty" json:"values,omitempty"`
}

type Taxonomy struct {
	Categories []TaxonomyCategory  `yaml:"categories,omitempty" json:"categories,omitempty"`
	Dimensions []TaxonomyDimension `yaml:"dimensions,omitempty" json:"dimensions,omitempty"`
	Source     string              `yaml:"-" json:"source,omitempty"`
}

type ViewFilter struct {
	Kind     []string `yaml:"kind,omitempty" json:"kind,omitempty"`
	State    []string `yaml:"state,omitempty" json:"state,omitempty"`
	Product  []string `yaml:"product,omitempty" json:"product,omitempty"`
	Priority []string `yaml:"priority,omitempty" json:"priority,omitempty"`
	Tag      []string `yaml:"tag,omitempty" json:"tag,omitempty"`
}

type ViewDef struct {
	ID        string     `yaml:"id" json:"id"`
	Title     string     `yaml:"title" json:"title"`
	Icon      string     `yaml:"icon,omitempty" json:"icon,omitempty"`
	Layout    string     `yaml:"layout,omitempty" json:"layout,omitempty"`
	GroupBy   string     `yaml:"group_by,omitempty" json:"group_by,omitempty"`
	Columns   []string   `yaml:"columns,omitempty" json:"columns,omitempty"`
	Filter    ViewFilter `yaml:"filter,omitempty" json:"filter,omitempty"`
	Source    string     `yaml:"-" json:"source,omitempty"`
	Extension string     `yaml:"-" json:"extension,omitempty"`
}

type ViewColumn struct {
	Name    string   `json:"name"`
	Records []Record `json:"records"`
}

type EvaluatedView struct {
	ViewDef
	Total   int          `json:"total"`
	Columns []ViewColumn `json:"groups"`
}

type ExtensionManifest struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Icon        string   `yaml:"icon,omitempty" json:"icon,omitempty"`
	Version     string   `yaml:"version,omitempty" json:"version,omitempty"`
	HasSkill    bool     `yaml:"-" json:"has_skill,omitempty"`
	SkillPath   string   `yaml:"-" json:"skill_path,omitempty"`
	Templates   []string `yaml:"-" json:"templates,omitempty"`
	Views       []string `yaml:"-" json:"views,omitempty"`
}

type ExtensionsSnapshot struct {
	Taxonomy   Taxonomy            `json:"taxonomy"`
	Extensions []ExtensionManifest `json:"extensions"`
	Views      []EvaluatedView     `json:"views"`
}

var yearPattern = regexp.MustCompile(`\b(20\d{2})\b`)

func readTaxonomy(dir string) Taxonomy {
	p := filepath.Join(dir, "catalog", "taxonomy.yaml")
	if err := validateLocation(p); err != nil {
		return Taxonomy{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Taxonomy{}
	}
	var tax Taxonomy
	if err := yaml.Unmarshal(b, &tax); err != nil {
		return Taxonomy{}
	}
	tax.Source = "catalog/taxonomy.yaml"
	return tax
}

func loadViewFile(path, rel, extID string) (ViewDef, bool) {
	if err := validateLocation(path); err != nil {
		return ViewDef{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ViewDef{}, false
	}
	var v ViewDef
	if err := yaml.Unmarshal(b, &v); err != nil {
		return ViewDef{}, false
	}
	if strings.TrimSpace(v.ID) == "" {
		v.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if strings.TrimSpace(v.Title) == "" {
		v.Title = v.ID
	}
	if strings.TrimSpace(v.Layout) == "" {
		v.Layout = "board"
	}
	v.Source = filepath.ToSlash(rel)
	v.Extension = extID
	return v, true
}

func discoverExtensions(dir string) ([]ExtensionManifest, []ViewDef) {
	var exts []ExtensionManifest
	var views []ViewDef
	seenViews := map[string]bool{}

	// 1. Top-level declarative views: <dir>/views/*.yaml
	viewsDir := filepath.Join(dir, "views")
	if entries, err := os.ReadDir(viewsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".yaml" && ext != ".yml" {
				continue
			}
			rel := filepath.Join("views", e.Name())
			if v, ok := loadViewFile(filepath.Join(viewsDir, e.Name()), rel, ""); ok && !seenViews[v.ID] {
				seenViews[v.ID] = true
				views = append(views, v)
			}
		}
	}

	// 2. Extension packs: <dir>/extensions/<name>/
	extRoot := filepath.Join(dir, "extensions")
	if entries, err := os.ReadDir(extRoot); err == nil {
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			extDir := filepath.Join(extRoot, e.Name())
			m := ExtensionManifest{ID: e.Name(), Name: e.Name()}
			if b, err := os.ReadFile(filepath.Join(extDir, "manifest.yaml")); err == nil {
				_ = yaml.Unmarshal(b, &m)
				if strings.TrimSpace(m.ID) == "" {
					m.ID = e.Name()
				}
				if strings.TrimSpace(m.Name) == "" {
					m.Name = m.ID
				}
			}
			skillPath := filepath.Join(extDir, "SKILL.md")
			if st, err := os.Stat(skillPath); err == nil && st.Mode().IsRegular() {
				m.HasSkill = true
				m.SkillPath = filepath.ToSlash(filepath.Join("extensions", e.Name(), "SKILL.md"))
			}
			if tmpls, err := os.ReadDir(filepath.Join(extDir, "templates")); err == nil {
				for _, t := range tmpls {
					if !t.IsDir() && !strings.HasPrefix(t.Name(), ".") {
						m.Templates = append(m.Templates, filepath.ToSlash(filepath.Join("extensions", e.Name(), "templates", t.Name())))
					}
				}
				sort.Strings(m.Templates)
			}
			if vEntries, err := os.ReadDir(filepath.Join(extDir, "views")); err == nil {
				for _, ve := range vEntries {
					if ve.IsDir() {
						continue
					}
					vext := strings.ToLower(filepath.Ext(ve.Name()))
					if vext != ".yaml" && vext != ".yml" {
						continue
					}
					rel := filepath.Join("extensions", e.Name(), "views", ve.Name())
					if v, ok := loadViewFile(filepath.Join(extDir, "views", ve.Name()), rel, m.ID); ok {
						m.Views = append(m.Views, v.ID)
						if !seenViews[v.ID] {
							seenViews[v.ID] = true
							views = append(views, v)
						}
					}
				}
				sort.Strings(m.Views)
			}
			exts = append(exts, m)
		}
	}

	sort.Slice(exts, func(i, j int) bool { return exts[i].ID < exts[j].ID })
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return exts, views
}

func recordMatchesView(r Record, f ViewFilter) bool {
	if folder(r.ID) == "catalog" {
		return false
	}
	if len(f.State) > 0 && !containsFold(f.State, r.State) {
		return false
	}
	if len(f.Priority) > 0 && !containsFold(f.Priority, r.Priority) {
		return false
	}
	if len(f.Product) > 0 && !containsFold(f.Product, r.Product) {
		return false
	}
	if len(f.Kind) > 0 {
		matched := containsFold(f.Kind, r.Kind)
		if !matched {
			// Also allow matching record type shorthands (todo/task/idea) or bracket tags in title/body.
			recType := strings.TrimSuffix(folder(r.ID), "s")
			if recType == "inbox" {
				recType = "idea"
			}
			if containsFold(f.Kind, recType) {
				matched = true
			}
		}
		if !matched {
			haystack := strings.ToLower(r.Title + "\n" + r.Body)
			for _, k := range f.Kind {
				kl := strings.ToLower(strings.TrimSpace(k))
				if kl != "" && (strings.Contains(haystack, "["+kl+"]") || strings.Contains(haystack, "#"+kl) || strings.Contains(haystack, "kind:"+kl)) {
					matched = true
					break
				}
			}
		}
		if !matched {
			return false
		}
	}
	if len(f.Tag) > 0 {
		haystack := strings.ToLower(r.Title + "\n" + r.Body + "\n" + r.Product)
		matched := false
		for _, tag := range f.Tag {
			tl := strings.ToLower(strings.TrimSpace(tag))
			if tl != "" && strings.Contains(haystack, tl) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func containsFold(list []string, target string) bool {
	t := strings.TrimSpace(target)
	if t == "" {
		return false
	}
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), t) {
			return true
		}
	}
	return false
}

func recordGroupKey(r Record, groupBy string) string {
	switch strings.ToLower(strings.TrimSpace(groupBy)) {
	case "meta.year", "year":
		if m := yearPattern.FindStringSubmatch(r.Title); len(m) == 2 {
			return m[1]
		}
		if m := yearPattern.FindStringSubmatch(r.Body); len(m) == 2 {
			return m[1]
		}
		if len(r.Created) >= 4 {
			return r.Created[:4]
		}
		return "未指定年份"
	case "product":
		if strings.TrimSpace(r.Product) != "" {
			return r.Product
		}
		return "未归类"
	case "priority":
		if strings.TrimSpace(r.Priority) != "" {
			return r.Priority
		}
		return "未分级"
	case "owner":
		if strings.TrimSpace(r.Owner) != "" {
			return r.Owner
		}
		return "未认领"
	case "state", "":
		return r.State
	default:
		return r.State
	}
}

func evaluateView(v ViewDef, records []Record) EvaluatedView {
	grouped := map[string][]Record{}
	total := 0
	for _, r := range records {
		if !recordMatchesView(r, v.Filter) {
			continue
		}
		k := recordGroupKey(r, v.GroupBy)
		grouped[k] = append(grouped[k], r)
		total++
	}
	var cols []ViewColumn
	used := map[string]bool{}
	for _, colName := range v.Columns {
		recs := grouped[colName]
		if recs == nil {
			recs = []Record{}
		}
		cols = append(cols, ViewColumn{Name: colName, Records: recs})
		used[colName] = true
	}
	var extraKeys []string
	for k := range grouped {
		if !used[k] {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		cols = append(cols, ViewColumn{Name: k, Records: grouped[k]})
	}
	return EvaluatedView{
		ViewDef: v,
		Total:   total,
		Columns: cols,
	}
}

func (s *Store) extensionsSnapshot() ExtensionsSnapshot {
	tax := readTaxonomy(s.Dir)
	exts, viewDefs := discoverExtensions(s.Dir)
	recs := s.list()
	views := make([]EvaluatedView, 0, len(viewDefs))
	for _, vd := range viewDefs {
		views = append(views, evaluateView(vd, recs))
	}
	return ExtensionsSnapshot{
		Taxonomy:   tax,
		Extensions: exts,
		Views:      views,
	}
}

func (s *Store) showView(viewID string) (EvaluatedView, error) {
	id := strings.TrimSpace(viewID)
	if id == "" {
		return EvaluatedView{}, errors.New("请指定视图 ID")
	}
	snap := s.extensionsSnapshot()
	for _, v := range snap.Views {
		if strings.EqualFold(v.ID, id) {
			return v, nil
		}
	}
	return EvaluatedView{}, fmt.Errorf("找不到自定义视图 %q", id)
}

func initExtension(dir, name string) (map[string]any, error) {
	pack := strings.TrimSpace(name)
	if pack == "" {
		pack = "annual-review"
	}
	if pack != "annual-review" {
		return nil, fmt.Errorf("内置示例扩展包目前仅支持 annual-review（收到 %q）", pack)
	}
	files := map[string]string{
		"catalog/taxonomy.yaml": starterTaxonomyYAML,
		"extensions/annual-review/manifest.yaml": starterAnnualManifestYAML,
		"extensions/annual-review/views/annual-plan.yaml": starterAnnualPlanViewYAML,
		"extensions/annual-review/templates/annual-goal.md": starterAnnualGoalTemplate,
		"extensions/annual-review/templates/project-report.md": starterProjectReportTemplate,
		"extensions/annual-review/SKILL.md": starterAnnualSkillMD,
	}
	var created, skipped []string
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		full := filepath.Join(dir, rel)
		if err := validateLocation(full); err != nil {
			return nil, err
		}
		if _, err := os.Lstat(full); err == nil {
			skipped = append(skipped, rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			return nil, err
		}
		if err := atomicWrite(filepath.Dir(full), filepath.Base(full), []byte(files[rel])); err != nil {
			return nil, err
		}
		created = append(created, rel)
	}
	msg := fmt.Sprintf("已初始化扩展包 %s（新建 %d 个文件，跳过已有 %d 个）", pack, len(created), len(skipped))
	return map[string]any{
		"extension": pack,
		"created":   created,
		"skipped":   skipped,
		"message":   msg,
	}, nil
}

const starterTaxonomyYAML = `categories:
  - id: flagship
    label: 核心主力产品
    icon: star.fill
    items:
      - workdeck
  - id: incubation
    label: 孵化与打磨中
    icon: hammer.fill
    items:
      - aimake-studio
  - id: content
    label: 内容与知识产品
    icon: book.closed.fill
    items:
      - agent-systems
      - blog

dimensions:
  - key: year
    label: 年度规划
    values: ["2026", "2027"]
  - key: quarter
    label: 季度节奏
    values: ["Q1", "Q2", "Q3", "Q4"]
`

const starterAnnualManifestYAML = `id: annual-review
name: 年度规划与项目汇报
description: 按今年 / 明年维度追踪年度目标、季度里程碑与项目阶段汇报，纯 YAML + Markdown + SKILL.md 零代码扩展包。
icon: calendar.badge.clock
version: "1.0.0"
`

const starterAnnualPlanViewYAML = `id: annual-plan
title: 年度规划与汇报
icon: calendar.badge.clock
layout: board
group_by: meta.year
columns: ["2026", "2027"]
filter:
  kind: [goal, review, report, todo, task]
`

const starterAnnualGoalTemplate = `# [2026] 年度核心目标模板

- **目标产品 / 方向**：
- **年度北极星结果**：
- **关键里程碑（Q1–Q4）**：
  - Q1：
  - Q2：
  - Q3：
  - Q4：
- **非目标（今年明确不做）**：
`

const starterProjectReportTemplate = `# [2026] 项目阶段汇报模板

- **项目名称**：
- **当前阶段**：
- **本阶段核心成果（含可点击证据）**：
- **当前阻塞与风险**：
- **下一阶段重点（含预计交付时间）**：
`

const starterAnnualSkillMD = `---
name: annual-review
description: 维护 WorkDeck 的年度规划（今年/明年）与项目阶段汇报，自动汇总进展并写入标准记录。
---

# 年度规划与项目汇报操作指南

1. **查看当前年度视图**：运行 ` + "`workdeck views.show annual-plan`" + ` 获取按年份（2026 / 2027）分栏的年度目标与项目进展。
2. **新增年度目标**：标题中带上年份标签（如 ` + "`[2026][goal] WorkDeck v1.1 发布`" + `），使用 ` + "`workdeck todo add`" + ` 或 ` + "`workdeck task add`" + ` 写入。
3. **生成项目汇报**：按 ` + "`templates/project-report.md`" + ` 结构，结合 ` + "`workdeck brief`" + ` 中近期已完成的任务和验收证据汇总输出。
4. **保持非破坏性**：只通过 ` + "`workdeck`" + ` CLI 读写记录，不手改 Markdown 文件头。
`

func ensureValidExtensionName(s string) bool {
	return slices.Contains([]string{"", "annual-review"}, strings.TrimSpace(s))
}
