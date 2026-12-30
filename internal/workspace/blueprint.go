package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type blueprintFile struct {
	rel  string
	mode os.FileMode
	body string
}

var workspaceBlueprintFiles = []blueprintFile{
	{
		rel:  ".gitignore",
		mode: 0644,
		body: `.DS_Store
*.tmp
.workdeck-pending.json
.coordinator-chat.lock
coordinator-thread
coordinator-provider
catalog-index.json
.runtime/
`,
	},
	{
		rel:  "attachments/.gitkeep",
		mode: 0644,
		body: "",
	},
	{
		rel:  "AGENTS.md",
		mode: 0644,
		body: `# WorkDeck Shared Workspace Agent Rules

This directory is a Git-backed WorkDeck shared workspace (WorkDeck/1) for humans and AI agents (1 developer + AI or a multi-person team + AI).
Keep private workspaces Private. Never commit secrets, API keys, credentials, or private personal notes.

## Rules

1. **CLI-only writes**: Always create or update records in inbox/, todos/, tasks/, and catalog/ via the workdeck CLI or workdeck mcp. Never hand-create or rename Markdown files in those directories.
2. **Tag the source (--actor)**: Always pass --actor <source> (cursor, claude, codex, gemini, chatgpt, github-issue, human, or teammate handle).
3. **Priority & suggestions**: Use P0-P4 (default P2). External or cloud-agent proposals should enter as workdeck suggestion add.
4. **Attachment guardrail (attachments/)**: Keep review screenshots strictly under 1 MiB (1,048,576 bytes). Never commit videos (.mp4, .mov, .mkv, .webm, .avi, .m4v).
5. **PR boundary**: Cloud agents or collaborators modifying existing TASK-* records should work on a branch and open a PR so validate.yml verifies schema integrity.
`,
	},
	{
		rel:  ".githooks/pre-push",
		mode: 0755,
		body: `#!/bin/sh
set -eu

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

for f in .workdeck-pending.json .coordinator-chat.lock coordinator-thread coordinator-provider catalog-index.json .runtime; do
  if [ -n "$(git ls-files "$f")" ]; then
    echo "pre-push: runtime file must not be tracked in Git: $f" >&2
    exit 1
  fi
done

if ! command -v workdeck >/dev/null 2>&1; then
  echo "pre-push: install WorkDeck CLI before pushing" >&2
  exit 1
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
while read -r local_ref sha remote_ref remote_sha; do
  case "$sha" in *[!0]*) ;; *) continue ;; esac
  tree="$tmp/$sha"
  mkdir -p "$tree"
  GIT_INDEX_FILE="$tmp/index" git read-tree "$sha"
  GIT_INDEX_FILE="$tmp/index" git checkout-index --all --prefix="$tree/"
  workdeck --dir "$tree" --catalog-root "$tmp" brief >/dev/null
  workdeck --dir "$tree" --catalog-root "$tmp" todo list --include-archived >/dev/null
  workdeck --dir "$tree" --catalog-root "$tmp" schedule list >/dev/null
done
`,
	},
	{
		rel:  ".github/ISSUE_TEMPLATE/quick-capture.yml",
		mode: 0644,
		body: `name: Quick Capture
description: Capture a TODO or idea into WorkDeck from mobile or web (auto-imported by GitHub Actions).
title: ""
labels:
  - quick-capture
body:
  - type: dropdown
    id: kind
    attributes:
      label: Type
      options:
        - todo
        - idea
    validations:
      required: true
  - type: dropdown
    id: priority
    attributes:
      label: Priority
      options:
        - P2
        - P1
        - P0
        - P3
        - P4
    validations:
      required: true
  - type: input
    id: product
    attributes:
      label: Product
      placeholder: workdeck
    validations:
      required: false
  - type: textarea
    id: details
    attributes:
      label: Details
      placeholder: Describe what needs to be done or explored.
    validations:
      required: true
`,
	},
	{
		rel:  ".github/workflows/validate.yml",
		mode: 0644,
		body: `name: Validate WorkDeck Workspace

on:
  pull_request:
    paths:
      - "inbox/**"
      - "todos/**"
      - "tasks/**"
      - "catalog/**"
      - "workdeck.version"
      - ".github/workflows/validate.yml"
  workflow_dispatch:

permissions:
  contents: read

concurrency:
  group: validate-${{ github.ref }}
  cancel-in-progress: true

env:
  WORKDECK_NPM_SPEC: workdeck@latest

jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout workspace
        uses: actions/checkout@v4
      - name: Reject local runtime artifacts
        run: |
          for f in .workdeck-pending.json .coordinator-chat.lock coordinator-thread coordinator-provider catalog-index.json .runtime; do
            if [ -e "$f" ] || [ -n "$(git ls-files "$f")" ]; then
              echo "Runtime file must not be committed: $f" >&2
              exit 1
            fi
          done
      - name: Setup Node.js
        uses: actions/setup-node@v4
        with:
          node-version: "24"
      - name: Install WorkDeck CLI
        run: npm install -g "${WORKDECK_NPM_SPEC}"
      - name: Validate WorkDeck records
        run: |
          workdeck --version
          workdeck --dir . brief > /dev/null
          workdeck --dir . list > /dev/null
          workdeck --dir . inbox list > /dev/null
`,
	},
}

func hasGitignoreRule(content, rule string) bool {
	want := strings.TrimSuffix(strings.TrimSpace(rule), "/")
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.TrimSuffix(trimmed, "/") == want {
			return true
		}
	}
	return false
}

func ensureIgnoreRuleInFile(path, rule string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	content := string(b)
	if hasGitignoreRule(content, rule) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return false, err
	}
	var next strings.Builder
	next.WriteString(content)
	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		next.WriteByte('\n')
	}
	next.WriteString(rule)
	next.WriteByte('\n')
	if err := os.WriteFile(path, []byte(next.String()), 0644); err != nil {
		return false, err
	}
	return true, nil
}

// ensureRuntimeGitExclude keeps .runtime/ untracked in existing Git workspaces
// without dirtying a tracked .gitignore file when notice report runs.
func ensureRuntimeGitExclude(dir string) {
	if b, err := os.ReadFile(filepath.Join(dir, ".gitignore")); err == nil && hasGitignoreRule(string(b), ".runtime/") {
		return
	}
	gitDir := filepath.Join(dir, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || !info.IsDir() {
		return
	}
	_, _ = ensureIgnoreRuleInFile(filepath.Join(gitDir, "info", "exclude"), ".runtime/")
}

// syncInit scaffolds missing workspace governance files non-destructively,
// initializes a standalone Git repository if needed, and activates .githooks/pre-push.
func syncInit(dir string) (any, error) {
	if err := guardCloudCheckout(dir); err != nil {
		return nil, err
	}
	if err := initDir(dir); err != nil {
		return nil, err
	}
	var created, skipped []string
	for _, f := range workspaceBlueprintFiles {
		dst := filepath.Join(dir, filepath.FromSlash(f.rel))
		if _, err := os.Stat(dst); err == nil {
			if f.rel == ".gitignore" {
				if _, uerr := ensureIgnoreRuleInFile(dst, ".runtime/"); uerr != nil {
					return nil, uerr
				}
			}
			skipped = append(skipped, f.rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, []byte(f.body), f.mode); err != nil {
			return nil, err
		}
		created = append(created, f.rel)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	runGit := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		b, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s 失败: %s", args[0], strings.TrimSpace(string(b)))
		}
		return strings.TrimSpace(string(b)), nil
	}
	gitInited := false
	isOwnRepo := false
	if top, err := runGit("rev-parse", "--show-toplevel"); err == nil {
		top, _ = filepath.EvalSymlinks(top)
		real, _ := filepath.EvalSymlinks(dir)
		isOwnRepo = top == real
	}
	if !isOwnRepo {
		if _, err := runGit("init", "-b", "main"); err != nil {
			return nil, err
		}
		gitInited = true
	}
	hooksConfigured := false
	if current, e := runGit("config", "--get", "core.hooksPath"); e == nil {
		hooksConfigured = current == ".githooks"
	} else if files, _ := filepath.Glob(filepath.Join(dir, ".git", "hooks", "*")); !hasCustomGitHooks(files) {
		_, err := runGit("config", "core.hooksPath", ".githooks")
		hooksConfigured = err == nil
	}
	msg := fmt.Sprintf("已初始化工作区同步模板（新增 %d 个文件，保留 %d 个已有文件）", len(created), len(skipped))
	if gitInited {
		msg += "，并已创建独立 Git 仓库（main 分支）"
	}
	return map[string]any{
		"initialized":      true,
		"git_initialized":  gitInited,
		"hooks_configured": hooksConfigured,
		"created":          created,
		"skipped":          skipped,
		"message":          msg,
	}, nil
}

func hasCustomGitHooks(files []string) bool {
	for _, file := range files {
		if !strings.HasSuffix(file, ".sample") {
			return true
		}
	}
	return false
}
