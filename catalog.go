package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Repo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Group   string `json:"group"`
	Remote  string `json:"remote,omitempty"`
	Product bool   `json:"product"`
	Purpose string `json:"purpose,omitempty"`
}
type Resource struct {
	Title    string `json:"title"`
	Path     string `json:"path"`
	Category string `json:"category"`
}
type Legacy struct {
	Title  string `json:"title"`
	State  string `yaml:"status" json:"state"`
	Next   string `yaml:"next_action" json:"next"`
	Domain string `json:"-"`
}
type Catalog struct {
	Products  []Product  `json:"products"`
	Repos     []Repo     `json:"repos"`
	Resources []Resource `json:"resources"`
	Legacy    []Legacy   `json:"legacy"`
	Notices   []string   `json:"notices"`
}

// Sources are configured per workspace. Every path is relative to its root.
type CatalogSources struct {
	Manifest, RepoIndex, WorkItems, ProductsDir, ProductGuides, Matrix, Portfolio, SelfRepo string
	RepoDirs                                                                                []string
	Guides                                                                                  []Resource
}

func catalogSources(root string) (CatalogSources, error) {
	var cfg CatalogSources
	path, err := safeMember(root, ".workdeck/catalog.json")
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := regular(filepath.Dir(path), filepath.Base(path)); err != nil {
		return cfg, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(b, &cfg)
	return cfg, err
}

func safeMember(root, rel string) (string, error) {
	if !filepath.IsLocal(rel) || rel == "." {
		return "", errors.New("目录指针无效")
	}
	p := filepath.Join(root, rel)
	if e := validateLocation(p); e != nil {
		return "", e
	}
	// Only read literal, curated workspace paths, never redirected entries.
	for cur := p; cur != filepath.Clean(root); cur = filepath.Dir(cur) {
		i, e := os.Lstat(cur)
		if e != nil {
			return "", e
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("目录指针包含符号链接")
		}
	}
	return p, nil
}

func sourceFile(root, rel string) (string, error) {
	p, err := safeMember(root, rel)
	if err != nil {
		return "", err
	}
	if err = regular(filepath.Dir(p), filepath.Base(p)); err != nil {
		return "", err
	}
	return p, nil
}

var slugPattern = regexp.MustCompile("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")

func githubURL(raw string) string {
	u, e := url.Parse(strings.TrimSuffix(raw, ".git"))
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || !slugPattern.MatchString(strings.TrimPrefix(u.Path, "/")) {
		return ""
	}
	return "https://github.com" + u.Path
}
func catalog(root string) Catalog {
	c := Catalog{Repos: []Repo{}, Resources: []Resource{}, Legacy: []Legacy{}, Notices: []string{}}
	cfg, err := catalogSources(root)
	if err != nil {
		c.Notices = append(c.Notices, "无法读取 .workdeck/catalog.json")
		cfg = CatalogSources{}
	}
	repos := map[string]Repo{}
	manifest, e := sourceFile(root, cfg.Manifest)
	if e == nil {
		var rows []string
		rows, e = readLines(manifest)
		for _, line := range rows {
			f := strings.Split(line, "\t")
			if len(f) != 4 || !filepath.IsLocal(f[0]) || strings.HasPrefix(line, "#") || slices.Contains([]string{"personal", "handoff", "vault"}, f[3]) || strings.HasPrefix(f[0], "personal/") || strings.HasPrefix(f[0], "archive/") {
				continue
			}
			repos[f[0]] = Repo{filepath.Base(f[0]), f[0], f[3], githubURL(f[1]), cfg.ProductsDir != "" && strings.HasPrefix(f[0], cfg.ProductsDir+"/"), ""}
		}
	}
	if cfg.Manifest != "" && e != nil {
		c.Notices = append(c.Notices, "仓库恢复清单不可用")
	}
	// New products can precede their entry in the restoration manifest.
	for _, base := range cfg.RepoDirs {
		p, e := safeMember(root, base)
		if e != nil {
			continue
		}
		entries, _ := os.ReadDir(p)
		for _, x := range entries {
			if !x.IsDir() || strings.HasPrefix(x.Name(), ".") {
				continue
			}
			rel := filepath.Join(base, x.Name())
			if _, ok := repos[rel]; ok {
				continue
			}
			if _, e = safeMember(root, filepath.Join(rel, ".git")); e == nil {
				repos[rel] = Repo{Name: x.Name(), Path: rel, Group: "products", Product: true}
			}
		}
	}
	var managed struct {
		Repositories []struct{ Name, Category, Local, Github, Purpose string }
	}
	readYAML := func(file string, target any) error {
		p, e := sourceFile(root, file)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		return yaml.Unmarshal(b, target)
	}
	if e = readYAML(cfg.RepoIndex, &managed); e == nil {
		for _, item := range managed.Repositories {
			rel := strings.TrimPrefix(strings.TrimPrefix(item.Local, root+"/"), "~/"+filepath.Base(root)+"/")
			r, ok := repos[rel]
			if !ok {
				continue
			}
			r.Purpose = item.Purpose
			if slugPattern.MatchString(item.Github) {
				r.Remote = "https://github.com/" + item.Github
			}
			repos[rel] = r
		}
	}
	for _, r := range repos {
		c.Repos = append(c.Repos, r)
	}
	sort.Slice(c.Repos, func(i, j int) bool { return c.Repos[i].Path < c.Repos[j].Path })
	for _, g := range cfg.Guides {
		if _, e := sourceFile(root, g.Path); e == nil {
			c.Resources = append(c.Resources, g)
		}
	}
	var old struct{ Items []Legacy }
	if e := readYAML(cfg.WorkItems, &old); e == nil {
		for _, v := range old.Items {
			if !strings.Contains(v.Domain, "notes") {
				c.Legacy = append(c.Legacy, v)
			}
		}
	} else if cfg.WorkItems != "" {
		c.Notices = append(c.Notices, "历史事项不可用")
	}
	c.Products = portfolio(root, &c, cfg)
	c.Resources = append(c.Resources, Resource{"WorkDeck 产品蓝图", blueprintPath, "产品蓝图"})
	return c
}
func resource(root, path string) (any, error) {
	if path == blueprintPath {
		return map[string]any{"title": "WorkDeck 产品蓝图", "body": workdeckBlueprint, "bundled": true}, nil
	}
	if path == "WorkDeck/workflow.md" {
		return map[string]any{"title": "Agent 工作流程", "body": agentWorkflow, "bundled": true}, nil
	}
	for _, name := range roles {
		if path == "WorkDeck/skills/"+name+"/SKILL.md" {
			source, err := skillText(name)
			if err != nil {
				return nil, err
			}
			_, body, ok := strings.Cut(source, "\n---\n")
			if !ok {
				body = source
			}
			return map[string]any{"title": name, "body": strings.TrimSpace(body), "bundled": true}, nil
		}
	}
	resources := catalog(root).Resources
	for _, g := range resources {
		if g.Path == path {
			p, e := sourceFile(root, path)
			if e != nil {
				return nil, e
			}
			b, e := os.ReadFile(p)
			return map[string]any{"title": g.Title, "body": string(b), "resources": resources}, e
		}
	}
	return nil, errors.New("未知资源")
}
func activity(root, path string) (any, error) {
	var remote string
	for _, r := range catalog(root).Repos {
		if r.Path == path {
			remote = r.Remote
			break
		}
	}
	if remote == "" {
		return nil, errors.New("该仓库未登记 GitHub 地址")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	slug := strings.TrimPrefix(remote, "https://github.com/")
	out := map[string]json.RawMessage{}
	for _, kind := range []string{"pr", "issue"} {
		cmd := exec.CommandContext(ctx, "gh", kind, "list", "--repo", slug, "--state", "open", "--limit", "20", "--json", "number,title,url")
		cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
		b, e := cmd.Output()
		if e != nil {
			return nil, fmt.Errorf("读取 %s 失败，请核对 gh 登录和仓库访问权限（%w）", kind, e)
		}
		out[kind] = b
	}
	return out, nil
}

func catalogAction(root, path, action string) (any, error) {
	c := catalog(root)
	if action == "open.guide" {
		for _, r := range c.Resources {
			if r.Path == path {
				p, e := safeMember(root, path)
				if e != nil {
					return nil, e
				}
				return "opened", exec.Command("/usr/bin/open", p).Run()
			}
		}
		return nil, errors.New("资源未登记")
	}
	for _, r := range c.Repos {
		if r.Path != path {
			continue
		}
		p, e := safeMember(root, path)
		if e != nil {
			return nil, errors.New("本机尚无该目录")
		}
		if _, e = safeMember(root, filepath.Join(path, ".git")); e != nil {
			return nil, errors.New("该目录没有独立 Git 检出")
		}
		if action == "open.repo" {
			return "opened", exec.Command("/usr/bin/open", p).Run()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		b, e := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", p, "status", "--short", "--branch", "--ignore-submodules=all").Output()
		if e != nil {
			return nil, errors.New("无法读取本机 Git 状态")
		}
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		return map[string]any{"branch": strings.TrimPrefix(lines[0], "## "), "changes": len(lines) - 1}, nil
	}
	return nil, errors.New("仓库未登记")
}
