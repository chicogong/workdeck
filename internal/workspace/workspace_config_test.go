package workspace

import (
	workdeck "workdeck.local/workdeck"
	"gopkg.in/yaml.v3"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractMarkdownMetaSkipsFrontmatterAndCodeFences(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "README.md")
	content := strings.Join([]string{
		"---",
		"tags: [demo]",
		"---",
		"<!-- comment with # Fake Heading -->",
		"```bash",
		"# 安装依赖",
		"npm install",
		"```",
		"[![CI](badge.svg)](ci.html)",
		"",
		"# Real Project Title",
		"",
		"Build [fast tools](docs/guide.md) for **every** developer.",
	}, "\n")
	if err := os.WriteFile(md, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	got := extractMarkdownMeta(md)
	if !got.HasH1 || got.Title != "Real Project Title" {
		t.Fatalf("unexpected title: %+v", got)
	}
	if got.Summary != "Build fast tools for every developer." {
		t.Fatalf("unexpected summary: %q", got.Summary)
	}

	// Frontmatter title takes precedence when present.
	mdFM := filepath.Join(dir, "fm.md")
	if err := os.WriteFile(mdFM, []byte("---\ntitle: \"Frontmatter Title\"\nsummary: 'Concise summary text'\n---\n# Body Heading\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gotFM := extractMarkdownMeta(mdFM)
	if gotFM.Title != "Frontmatter Title" || gotFM.Summary != "Concise summary text" {
		t.Fatalf("unexpected frontmatter meta: %+v", gotFM)
	}
}

func TestZeroConfigOpenSourceCatalogAndDocTiers(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mkGit := func(rel string) {
		if err := os.MkdirAll(filepath.Join(root, rel, ".git"), 0700); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Open-source app repo (no .workdeck/catalog.json)
	mkGit("apps/my-cli")
	write("apps/my-cli/go.mod", "module my-cli\n")
	write("apps/my-cli/README.md", "# My CLI\n\nFast command-line helper for local repos.\n")
	write("apps/my-cli/docs/architecture.md", "# System Architecture\n\nCore pipeline overview.\n")
	write("apps/my-cli/docs/audit-20261231.md", "# Audit Snapshot\n\nPoint-in-time report.\n")

	// 2. Infra repo
	mkGit("tools/secrets-vault")
	write("tools/secrets-vault/README.md", "# secrets-vault\n\nPrivate repository for SOPS-encrypted secrets.\n")

	// 3. Experiment repo
	mkGit("experiments/proto-a")
	write("experiments/proto-a/README.md", "# Proto A\n\nExperimental spike.\n")

	loc := testCatalogLocation(root)
	if err := initDir(loc.Data); err != nil {
		t.Fatal(err)
	}
	if _, err := loc.scanCatalog(); err != nil {
		t.Fatal(err)
	}

	c := loc.catalog()
	// Must NOT inject hardcoded WorkDeck product for arbitrary open-source workspaces.
	for _, p := range c.Products {
		if p.Name == "WorkDeck" {
			t.Fatalf("unexpected hardcoded WorkDeck product in open-source workspace: %+v", p)
		}
		if p.Shape == "" {
			t.Fatalf("product %q has empty shape: %+v", p.Name, p)
		}
	}
	if len(c.Products) != 2 {
		t.Fatalf("expected 2 products (my-cli + secrets-vault), got %d: %+v", len(c.Products), c.Products)
	}
	// Product kind must sort before infra kind.
	if c.Products[0].Kind != "product" || c.Products[1].Kind != "infra" {
		t.Fatalf("expected product before infra, got %+v", c.Products)
	}

	// Verify semantic titles (no title == path) and 3-tier classification.
	for _, r := range c.Resources {
		if r.Title == r.Path {
			t.Fatalf("resource title duplicates raw path: %+v", r)
		}
	}
	docsAll := loc.docsList(Input{Tier: "all", Limit: 50})
	if docsAll.ActiveCount == 0 || docsAll.SnapshotCount != 1 || docsAll.ArchiveCount != 1 {
		t.Fatalf("unexpected doc tier counts: active=%d snapshot=%d archive=%d items=%+v",
			docsAll.ActiveCount, docsAll.SnapshotCount, docsAll.ArchiveCount, docsAll.Items)
	}
	docsActive := loc.docsList(Input{Proposal: Proposal{Product: "my-cli"}, Tier: "active"})
	for _, r := range docsActive.Items {
		if r.Tier != "active" {
			t.Fatalf("expected only active docs, got %+v", r)
		}
	}
}

func TestWorkspaceAndRepoConfigPrecedence(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "products/product-sites/.git"), 0700); err != nil {
		t.Fatal(err)
	}
	write("products/product-sites/README.md", "# product-sites\n\nStatic sites hub.\n")
	loc := testCatalogLocation(root)
	if err := initDir(loc.Data); err != nil {
		t.Fatal(err)
	}
	write(".workdeck/workspace.yaml", strings.Join([]string{
		"version: 1",
		"groups:",
		"  - match: ['products/**']",
		"    kind: product",
		"    tier: active",
		"overrides:",
		"  products/product-sites:",
		"    name: Workspace Override Name",
		"    kind: infra",
		"    shape: 官网矩阵",
	}, "\n"))
	// Repo-level .workdeck.yaml overrides workspace.yaml name, inherits kind/shape from workspace override.
	write("products/product-sites/.workdeck.yaml", "name: 官网站点矩阵\nsummary: 多语言产品官网与落地页矩阵\n")
	if _, err := loc.scanCatalog(); err != nil {
		t.Fatal(err)
	}
	c := loc.catalog()
	if len(c.Products) != 1 {
		t.Fatalf("expected 1 product, got %+v", c.Products)
	}
	p := c.Products[0]
	if p.Name != "官网站点矩阵" || p.Summary != "多语言产品官网与落地页矩阵" || p.Kind != "infra" || p.Shape != "官网矩阵" {
		t.Fatalf("unexpected merged product metadata: %+v", p)
	}
}

func TestInitPlanAndDoctorRepos(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, repo := range []string{"products/good-app", "tools/bare-tool", "experiments/spike"} {
		if err := os.MkdirAll(filepath.Join(root, repo, ".git"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("products/good-app/README.md", "# Good App\n\nA well-documented application.\n")
	write("products/good-app/docs/report-2026-12-30.md", "# Weekly Report\n\nSnapshot.\n")
	write("tools/bare-tool/README.md", "# bare-tool\n")
	write("experiments/spike/README.md", "# spike\n")

	loc := testCatalogLocation(root)
	plan, err := loc.initPlan()
	if err != nil {
		t.Fatal(err)
	}
	if plan.RepoCount != 3 || plan.DatedDocCount != 1 || plan.ConfigExists {
		t.Fatalf("unexpected init plan: %+v", plan)
	}
	if !strings.Contains(plan.SuggestedYAML, "version: 1") {
		t.Fatalf("expected suggested YAML, got:\n%s", plan.SuggestedYAML)
	}
	// init --plan must be strictly read-only (must not create .workdeck).
	if _, err := os.Lstat(loc.Data); !os.IsNotExist(err) {
		t.Fatalf("initPlan mutated disk and created %s", loc.Data)
	}

	rep, err := loc.doctorRepos()
	if err != nil {
		t.Fatal(err)
	}
	if rep.ReposChecked != 3 || rep.Healthy {
		t.Fatalf("expected unhealthy repo doctor report, got %+v", rep)
	}
	codes := map[string]bool{}
	for _, iss := range rep.Issues {
		codes[iss.Code] = true
	}
	for _, want := range []string{"bare_title", "missing_summary", "unarchived_dated_docs"} {
		if !codes[want] {
			t.Fatalf("expected issue code %q in %+v", want, rep.Issues)
		}
	}
}

func TestCodexReviewFixesSymlinkIgnoreAndWorkspaceOverridePrimary(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secretReadme := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secretReadme, []byte("# Secret Outside Title\n\nShould never be read.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mkGit := func(rel string) {
		if err := os.MkdirAll(filepath.Join(root, rel, ".git"), 0700); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Symlinked README repo (P1)
	mkGit("apps/linked-app")
	if err := os.Symlink(secretReadme, filepath.Join(root, "apps/linked-app/README.md")); err != nil {
		t.Fatal(err)
	}

	// 2. Ignored repo via workspace.yaml ignore (P2)
	mkGit("scratch/ignored-repo")
	write("scratch/ignored-repo/README.md", "# Ignored Repo\n\nShould be filtered out.\n")

	// 3. Active repo with docs.ignore in .workdeck.yaml and docs.primary in workspace.yaml overrides (P2)
	mkGit("apps/main-app")
	write("apps/main-app/README.md", "# Main App\n\nPrimary application.\n")
	write("apps/main-app/docs/raw-notes.md", "# Raw Notes\n\nIgnored by repo docs.ignore.\n")
	write("apps/main-app/docs/roadmap-2026-12-31.md", "# Q1 Roadmap\n\nPromoted to active via workspace overrides.docs.primary.\n")
	write("apps/main-app/.workdeck.yaml", "docs:\n  ignore:\n    - docs/raw-*.md\n")

	loc := testCatalogLocation(root)
	if err := initDir(loc.Data); err != nil {
		t.Fatal(err)
	}
	write(".workdeck/workspace.yaml", strings.Join([]string{
		"version: 1",
		"ignore:",
		"  - scratch/**",
		"overrides:",
		"  apps/main-app:",
		"    docs:",
		"      primary:",
		"        - docs/roadmap-2026-12-31.md",
	}, "\n"))

	// Verify initPlan blocks symlinked README and ignores scratch/**
	plan, err := loc.initPlan()
	if err != nil {
		t.Fatal(err)
	}
	if plan.RepoCount != 2 {
		t.Fatalf("expected 2 repos (scratch/** ignored), got %d: %+v", plan.RepoCount, plan.Groups)
	}
	joinedAttention := strings.Join(plan.NeedsAttention, "\n")
	if !strings.Contains(joinedAttention, "apps/linked-app: README.md rejected") {
		t.Fatalf("expected symlink rejection in initPlan attention, got: %v", plan.NeedsAttention)
	}

	// Verify doctorRepos rejects symlinked README with unsafe_readme and ignores scratch/**
	rep, err := loc.doctorRepos()
	if err != nil {
		t.Fatal(err)
	}
	foundUnsafe := false
	for _, iss := range rep.Issues {
		if iss.Repo == "scratch/ignored-repo" {
			t.Fatalf("ignored repo should not appear in doctorRepos: %+v", iss)
		}
		if iss.Repo == "apps/linked-app" && iss.Code == "unsafe_readme" {
			foundUnsafe = true
		}
	}
	if !foundUnsafe {
		t.Fatalf("expected unsafe_readme issue for symlinked README, got: %+v", rep.Issues)
	}

	// Verify catalog + docsList enforce workspace ignore, repo docs.ignore, and workspace overrides.docs.primary
	if _, err := loc.scanCatalog(); err != nil {
		t.Fatal(err)
	}
	c := loc.catalog()
	for _, r := range c.Repos {
		if r.Path == "scratch/ignored-repo" {
			t.Fatalf("ignored repo leaked into catalog.Repos: %+v", r)
		}
	}
	foundPromoted := false
	for _, doc := range c.Resources {
		if strings.Contains(doc.Path, "scratch/ignored-repo") {
			t.Fatalf("ignored repo doc leaked into catalog.Resources: %+v", doc)
		}
		if strings.HasSuffix(doc.Path, "raw-notes.md") {
			t.Fatalf("repo docs.ignore file leaked into catalog.Resources: %+v", doc)
		}
		if doc.Path == "apps/main-app/docs/roadmap-2026-12-31.md" {
			foundPromoted = true
			if doc.Tier != "active" {
				t.Fatalf("expected workspace overrides.docs.primary to promote dated doc to active, got %+v", doc)
			}
		}
	}
	if !foundPromoted {
		t.Fatalf("promoted roadmap doc missing from catalog.Resources: %+v", c.Resources)
	}
}

func extractYAMLBlocks(md string) []string {
	var blocks []string
	lines := strings.Split(md, "\n")
	inBlock := false
	indent := ""
	var cur []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			if trimmed == "```yaml" {
				inBlock = true
				indent = line[:len(line)-len(strings.TrimLeft(line, " \t"))]
				cur = nil
			}
			continue
		}
		if trimmed == "```" {
			blocks = append(blocks, strings.Join(cur, "\n"))
			inBlock = false
			continue
		}
		cur = append(cur, strings.TrimPrefix(line, indent))
	}
	return blocks
}

func TestOnboardingTemplatesMatchConfigSchema(t *testing.T) {
	skillBytes, err := workdeck.Skills.ReadFile("skills/workspace-onboarding/SKILL.md")
	if err != nil {
		t.Fatalf("read bundled workspace-onboarding skill: %v", err)
	}
	docBytes, err := os.ReadFile(filepath.Join("..", "..", "docs", "workspace-onboarding.md"))
	if err != nil {
		t.Fatalf("read docs/workspace-onboarding.md: %v", err)
	}

	sources := []struct {
		name string
		md   string
	}{
		{name: "skills/workspace-onboarding/SKILL.md", md: string(skillBytes)},
		{name: "docs/workspace-onboarding.md", md: string(docBytes)},
	}

	for _, src := range sources {
		blocks := extractYAMLBlocks(src.md)
		if len(blocks) < 2 {
			t.Fatalf("%s: expected at least 2 yaml template blocks (workspace.yaml + .workdeck.yaml), got %d", src.name, len(blocks))
		}
		var sawWorkspace, sawRepo bool
		for idx, block := range blocks {
			if strings.Contains(block, "groups:") || strings.Contains(block, "version:") {
				sawWorkspace = true
				var strictCfg WorkspaceConfig
				dec := yaml.NewDecoder(bytes.NewBufferString(block))
				dec.KnownFields(true)
				if err := dec.Decode(&strictCfg); err != nil {
					t.Fatalf("%s yaml block %d failed strict WorkspaceConfig decode: %v\n%s", src.name, idx, err, block)
				}
				tmp := t.TempDir()
				wdDir := filepath.Join(tmp, ".workdeck")
				if err := os.MkdirAll(wdDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(wdDir, "workspace.yaml"), []byte(block), 0o600); err != nil {
					t.Fatal(err)
				}
				cfg, ok, err := loadWorkspaceConfig(tmp)
				if err != nil || !ok {
					t.Fatalf("%s yaml block %d rejected by loadWorkspaceConfig: ok=%v err=%v", src.name, idx, ok, err)
				}
				if len(cfg.Groups) == 0 {
					t.Fatalf("%s yaml block %d parsed 0 groups", src.name, idx)
				}
				for gi, g := range cfg.Groups {
					if len(g.Match) == 0 {
						t.Fatalf("%s yaml block %d groups[%d] missing match patterns", src.name, idx, gi)
					}
				}
			} else {
				sawRepo = true
				var strictMeta RepoMetaConfig
				dec := yaml.NewDecoder(bytes.NewBufferString(block))
				dec.KnownFields(true)
				if err := dec.Decode(&strictMeta); err != nil {
					t.Fatalf("%s yaml block %d failed strict RepoMetaConfig decode: %v\n%s", src.name, idx, err, block)
				}
				tmp := t.TempDir()
				if err := os.WriteFile(filepath.Join(tmp, ".workdeck.yaml"), []byte(block), 0o600); err != nil {
					t.Fatal(err)
				}
				meta, ok, err := loadRepoMetaConfig(tmp, ".")
				if err != nil || !ok {
					t.Fatalf("%s yaml block %d rejected by loadRepoMeta: ok=%v err=%v", src.name, idx, ok, err)
				}
				if meta.Name == "" || meta.Kind == "" {
					t.Fatalf("%s yaml block %d missing name/kind: %+v", src.name, idx, meta)
				}
			}
		}
		if !sawWorkspace || !sawRepo {
			t.Fatalf("%s: expected both workspace.yaml and .workdeck.yaml examples (sawWorkspace=%v, sawRepo=%v)", src.name, sawWorkspace, sawRepo)
		}
	}
}
