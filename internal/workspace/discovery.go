package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ignore "github.com/sabhiram/go-gitignore"
)

const catalogIndexFile = "catalog-index.json"

type catalogIndex struct {
	Root   string     `json:"root"`
	Repos  []string   `json:"repos"`
	Guides []Resource `json:"guides"`
}

type ignoreScope struct {
	dir   string
	rules *ignore.GitIgnore
}

func directoryRules(path, rel string, inherited []ignoreScope) ([]ignoreScope, error) {
	for _, name := range []string{".gitignore", ".ignore"} {
		file := filepath.Join(path, name)
		st, err := os.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() {
			continue
		}
		rules, err := ignore.CompileIgnoreFile(file)
		if err != nil {
			return nil, err
		}
		inherited = append(inherited, ignoreScope{rel, rules})
	}
	return inherited, nil
}

func skipDiscovery(rel string, dir bool, rules []ignoreScope) bool {
	name := filepath.Base(rel)
	if strings.HasPrefix(name, ".") {
		return true
	}
	if dir {
		switch strings.ToLower(name) {
		case "personal", "archive", "node_modules", "vendor", "build", "dist", "target", "deriveddata", "venv", "__pycache__":
			return true
		}
	}
	for _, scope := range rules {
		path, _ := filepath.Rel(scope.dir, rel)
		if dir {
			path += "/"
		}
		if scope.rules.MatchesPath(path) {
			return true
		}
	}
	return false
}

// Discover paths only. Stop at each Git checkout and inventory its front-door documents.
func discover(root string) (catalogIndex, error) {
	idx := catalogIndex{root, []string{}, []Resource{}}
	var visit func(string, int, bool, []ignoreScope) error
	visit = func(rel string, depth int, docs bool, inherited []ignoreScope) error {
		path := filepath.Join(root, rel)
		rules, err := directoryRules(path, rel, inherited)
		if err != nil {
			return err
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		git, err := os.Lstat(filepath.Join(path, ".git"))
		repo := err == nil && (git.IsDir() || git.Mode().IsRegular()) && !docs
		if repo {
			idx.Repos = append(idx.Repos, rel)
		}
		for _, ent := range entries {
			child := filepath.Join(rel, ent.Name())
			if ent.Type()&os.ModeSymlink != 0 || skipDiscovery(child, ent.IsDir(), rules) {
				continue
			}
			if ent.IsDir() {
				if docs {
					continue
				}
				isDocs := ent.Name() == "docs" && (repo || rel == ".")
				if isDocs || (!repo && depth < 2) {
					if err := visit(child, depth+1, isDocs, rules); err != nil {
						return err
					}
				}
				continue
			}
			if !ent.Type().IsRegular() || !strings.EqualFold(filepath.Ext(child), ".md") {
				continue
			}
			if !docs && !repo && rel != "." {
				continue
			}
			category := "项目文档"
			switch strings.ToLower(ent.Name()) {
			case "blueprint.md":
				category = "产品蓝图"
			case "roadmap.md":
				category = "路线图"
			case "agents.md":
				category = "Agent 规范"
			case "readme.md", "design.md":
			default:
				if !docs {
					continue
				}
			}
			absFile := filepath.Join(root, child)
			md := extractMarkdownMeta(absFile)
			title := md.Title
			if title == "" {
				title = humanizeSlug(child)
			}
			updated := ""
			if st, err := os.Stat(absFile); err == nil {
				updated = st.ModTime().UTC().Format("2006-01-02T15:04:05Z")
			}
			idx.Guides = append(idx.Guides, Resource{
				Title:    title,
				Path:     child,
				Category: category,
				Updated:  updated,
			})
		}
		return nil
	}
	err := visit(".", 0, false, nil)
	return idx, err
}

func (l Location) scanCatalog() (catalogIndex, error) {
	idx, err := discover(l.Root)
	if err != nil {
		return idx, fmt.Errorf("扫描资料库：%w", err)
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err == nil {
		err = atomicWrite(l.Data, catalogIndexFile, append(data, '\n'))
	}
	return idx, err
}

func (l Location) initializeCatalog() error {
	// A curated catalog already defines the first library. A rescan adds a separate index.
	for _, path := range []string{filepath.Join(l.Root, ".workdeck", "catalog.json"), filepath.Join(l.Data, catalogIndexFile)} {
		if _, err := os.Lstat(path); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	_, err := l.scanCatalog()
	return err
}

func (l Location) readIndex() (catalogIndex, error) {
	var idx catalogIndex
	if err := regular(l.Data, catalogIndexFile); err != nil {
		return idx, err
	}
	b, err := os.ReadFile(filepath.Join(l.Data, catalogIndexFile))
	if os.IsNotExist(err) {
		return idx, nil
	}
	if err != nil {
		return idx, err
	}
	err = json.Unmarshal(b, &idx)
	if err == nil && idx.Root != l.Root {
		return catalogIndex{}, fmt.Errorf("工作区位置已变化，请重新扫描资料库")
	}
	return idx, err
}
