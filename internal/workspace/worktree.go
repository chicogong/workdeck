package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	worktreeStateFileName = "worktrees.json"
	worktreeStaleAfter    = 7 * 24 * time.Hour
)

// FileOverlap reports a file touched concurrently by another active worktree in the same repo.
type FileOverlap struct {
	File          string   `json:"file"`
	OtherTasks    []string `json:"other_tasks,omitempty"`
	OtherBranches []string `json:"other_branches"`
}

// WorktreeContext is the compact (~150 token) worktree payload passively returned by
// `claim --worktree --json`, `progress --json`, and `report --json`.
type WorktreeContext struct {
	Repo         string        `json:"repo,omitempty"`
	Path         string        `json:"path,omitempty"`
	Branch       string        `json:"branch,omitempty"`
	BaseBranch   string        `json:"base_branch,omitempty"`
	Created      bool          `json:"created,omitempty"`
	AheadMain    int           `json:"ahead_main"`
	BehindMain   int           `json:"behind_main"`
	Dirty        bool          `json:"dirty"`
	ChangedCount int           `json:"changed_count"`
	FileOverlaps []FileOverlap `json:"file_overlaps,omitempty"`
	Warnings     []string      `json:"warnings,omitempty"`
}

// WorktreeInfo represents a scanned linked worktree with git divergence, overlap, and task status.
type WorktreeInfo struct {
	Repo         string        `json:"repo"`
	RepoPath     string        `json:"repo_path"`
	Path         string        `json:"path"`
	Branch       string        `json:"branch"`
	BaseBranch   string        `json:"base_branch"`
	TaskID       string        `json:"task_id,omitempty"`
	TaskTitle    string        `json:"task_title,omitempty"`
	TaskState    string        `json:"task_state,omitempty"`
	Actor        string        `json:"actor,omitempty"`
	LastStep     string        `json:"last_step,omitempty"`
	AheadMain    int           `json:"ahead_main"`
	BehindMain   int           `json:"behind_main"`
	Dirty        bool          `json:"dirty"`
	ChangedFiles []string      `json:"changed_files,omitempty"`
	FileOverlaps []FileOverlap `json:"file_overlaps,omitempty"`
	Merged       bool          `json:"merged,omitempty"`
	Stale        bool          `json:"stale,omitempty"`
	Prunable     bool          `json:"prunable,omitempty"`
	PruneReason  string        `json:"prune_reason,omitempty"`
	Missing      bool          `json:"missing,omitempty"`
	UpdatedAt    string        `json:"updated_at,omitempty"`
}

// WorktreeStatusReport is returned by `workdeck worktree status`.
type WorktreeStatusReport struct {
	WorkspaceRoot string         `json:"workspace_root"`
	WorktreesRoot string         `json:"worktrees_root"`
	Total         int            `json:"total"`
	BehindCount   int            `json:"behind_count"`
	OverlapCount  int            `json:"overlap_count"`
	PrunableCount int            `json:"prunable_count"`
	Worktrees     []WorktreeInfo `json:"worktrees"`
}

// WorktreePruneItem describes a worktree removed or skipped during `workdeck worktree prune`.
type WorktreePruneItem struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	TaskID string `json:"task_id,omitempty"`
	Reason string `json:"reason"`
}

// WorktreePruneReport is returned by `workdeck worktree prune`.
type WorktreePruneReport struct {
	DryRun  bool                `json:"dry_run"`
	Removed []WorktreePruneItem `json:"removed"`
	Skipped []WorktreePruneItem `json:"skipped,omitempty"`
}

type worktreeBinding struct {
	TaskID     string `json:"task_id"`
	Repo       string `json:"repo"`
	RepoPath   string `json:"repo_path"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	BaseBranch string `json:"base_branch"`
	Actor      string `json:"actor,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
}

type worktreeStateFile struct {
	Bindings map[string]worktreeBinding `json:"bindings"`
}

func loadWorktreeState(dir string) worktreeStateFile {
	p := filepath.Join(dir, ".runtime", worktreeStateFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		return worktreeStateFile{Bindings: map[string]worktreeBinding{}}
	}
	var st worktreeStateFile
	if err := json.Unmarshal(b, &st); err != nil || st.Bindings == nil {
		return worktreeStateFile{Bindings: map[string]worktreeBinding{}}
	}
	return st
}

func saveWorktreeState(dir string, st worktreeStateFile) error {
	ensureRuntimeGitExclude(dir)
	rtDir := filepath.Join(dir, ".runtime")
	if err := os.MkdirAll(rtDir, 0700); err != nil {
		return err
	}
	if st.Bindings == nil {
		st.Bindings = map[string]worktreeBinding{}
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(rtDir, worktreeStateFileName, append(b, '\n'))
}

func canonicalPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	parent := filepath.Dir(abs)
	if resolvedParent, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolvedParent, filepath.Base(abs))
	}
	return abs
}

var (
	wtSlugRe   = regexp.MustCompile(`[^a-z0-9-]+`)
	wtTaskIDRe = regexp.MustCompile(`(?i)TASK-[0-9a-f]{16}`)
)

func sanitizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = wtSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	return s
}

func runGitQuiet(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"--no-optional-locks", "-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimRight(string(out), "\r\n")
	if err != nil {
		if strings.TrimSpace(trimmed) != "" {
			return trimmed, fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(trimmed))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return trimmed, nil
}

func isGitDir(path string) bool {
	st, err := os.Lstat(filepath.Join(path, ".git"))
	return err == nil && (st.IsDir() || st.Mode().IsRegular())
}

func detectBaseBranch(ctx context.Context, repoPath string) string {
	candidates := []string{"main", "origin/main", "master", "origin/master", "develop", "origin/develop"}
	for _, ref := range candidates {
		if _, err := runGitQuiet(ctx, repoPath, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref
		}
	}
	if branch, err := runGitQuiet(ctx, repoPath, "symbolic-ref", "--short", "HEAD"); err == nil && branch != "" {
		return branch
	}
	return "HEAD"
}

func resolveWorktreeRepo(root, product, explicitRepo string) (string, string, error) {
	if strings.TrimSpace(explicitRepo) != "" {
		cand := strings.TrimSpace(explicitRepo)
		if !filepath.IsAbs(cand) && root != "" {
			cand = filepath.Join(root, cand)
		}
		cand = canonicalPath(cand)
		if !isGitDir(cand) {
			return "", "", fmt.Errorf("指定的仓库路径不是有效 Git 仓库：%s", explicitRepo)
		}
		return filepath.Base(cand), cand, nil
	}

	target := strings.TrimSpace(product)
	if root != "" {
		loc := Location{Root: root, Data: filepath.Join(root, ".workdeck")}
		cat := loc.catalog()
		for _, r := range cat.Repos {
			if target == "" {
				continue
			}
			if strings.EqualFold(r.Name, target) || strings.EqualFold(filepath.Base(r.Path), target) || strings.EqualFold(r.Path, target) {
				abs := root
				if r.Path != "." && r.Path != "" {
					abs = filepath.Join(root, r.Path)
				}
				abs = canonicalPath(abs)
				if isGitDir(abs) {
					return filepath.Base(abs), abs, nil
				}
			}
		}
		// Fallback: check direct child or 2-level subdir matching product name.
		if target != "" {
			direct := filepath.Join(root, target)
			if isGitDir(direct) {
				abs := canonicalPath(direct)
				return filepath.Base(abs), abs, nil
			}
			entries, _ := os.ReadDir(root)
			for _, ent := range entries {
				if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
					continue
				}
				sub := filepath.Join(root, ent.Name(), target)
				if isGitDir(sub) {
					abs := canonicalPath(sub)
					return filepath.Base(abs), abs, nil
				}
			}
		}
		// Single-repo workspace fallback.
		if isGitDir(root) {
			abs := canonicalPath(root)
			return filepath.Base(abs), abs, nil
		}
	}

	if target != "" {
		return "", "", fmt.Errorf("找不到产品 %q 对应的本机 Git 仓库，请通过 --repo 指定路径", target)
	}
	return "", "", errors.New("无法确定目标 Git 仓库，请设置任务产品名或通过 --repo 指定路径")
}

type porcelainWorktree struct {
	Path     string
	Head     string
	Branch   string
	Detached bool
	Prunable bool
}

func parseWorktreePorcelain(raw string) []porcelainWorktree {
	var out []porcelainWorktree
	var cur *porcelainWorktree
	flush := func() {
		if cur != nil && cur.Path != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &porcelainWorktree{Path: strings.TrimSpace(strings.TrimPrefix(line, "worktree "))}
		case cur == nil:
			continue
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimSpace(strings.TrimPrefix(line, "HEAD "))
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimSpace(strings.TrimPrefix(line, "branch "))
			cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "detached":
			cur.Detached = true
		case strings.HasPrefix(line, "prunable"):
			cur.Prunable = true
		}
	}
	flush()
	return out
}

func collectWorktreeChangedFiles(ctx context.Context, wtPath, baseBranch string) (dirty bool, files []string) {
	seen := map[string]bool{}
	add := func(f string) {
		f = filepath.ToSlash(strings.TrimSpace(f))
		if f == "" || seen[f] {
			return
		}
		seen[f] = true
		files = append(files, f)
	}

	if out, err := runGitQuiet(ctx, wtPath, "status", "--porcelain=v1", "--untracked-files=normal"); err == nil && out != "" {
		dirty = true
		for _, line := range strings.Split(out, "\n") {
			if len(line) < 4 {
				continue
			}
			entry := strings.TrimSpace(line[3:])
			if _, after, ok := strings.Cut(entry, " -> "); ok {
				entry = strings.TrimSpace(after)
			}
			entry = strings.Trim(entry, `"`)
			add(entry)
		}
	}

	if baseBranch != "" && baseBranch != "HEAD" {
		if out, err := runGitQuiet(ctx, wtPath, "diff", "--name-only", baseBranch+"...HEAD"); err == nil && out != "" {
			for _, line := range strings.Split(out, "\n") {
				add(line)
			}
		}
	}
	sort.Strings(files)
	return dirty, files
}

func computeAheadBehind(ctx context.Context, wtPath, baseBranch string) (ahead, behind int) {
	if baseBranch == "" || baseBranch == "HEAD" {
		return 0, 0
	}
	out, err := runGitQuiet(ctx, wtPath, "rev-list", "--left-right", "--count", baseBranch+"...HEAD")
	if err != nil {
		return 0, 0
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, 0
	}
	behind, _ = strconv.Atoi(fields[0])
	ahead, _ = strconv.Atoi(fields[1])
	return ahead, behind
}

func isMergedIntoBase(ctx context.Context, wtPath, baseBranch string) bool {
	if baseBranch == "" || baseBranch == "HEAD" {
		return false
	}
	_, err := runGitQuiet(ctx, wtPath, "merge-base", "--is-ancestor", "HEAD", baseBranch)
	return err == nil
}

func lastProgressNote(r Record) string {
	for i := len(r.History) - 1; i >= 0; i-- {
		ev := r.History[i]
		if ev.Note != "" && (ev.Action == "progress" || ev.Action == "report" || ev.Action == "block" || ev.Action == "claim") {
			line := strings.Split(strings.TrimSpace(ev.Note), "\n")[0]
			rs := []rune(line)
			if len(rs) > 90 {
				return string(rs[:90]) + "…"
			}
			return line
		}
	}
	return ""
}

func inspectRepoWorktrees(
	ctx context.Context,
	repoName, repoPath string,
	records map[string]Record,
	bindings map[string]worktreeBinding,
	nowTime time.Time,
) []WorktreeInfo {
	absRepo := canonicalPath(repoPath)
	raw, err := runGitQuiet(ctx, absRepo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	entries := parseWorktreePorcelain(raw)
	if len(entries) <= 1 {
		return nil
	}
	baseBranch := detectBaseBranch(ctx, absRepo)

	// Index bindings by canonical path and branch for fast lookup.
	byPath := map[string]worktreeBinding{}
	byBranch := map[string]worktreeBinding{}
	for _, b := range bindings {
		if canonicalPath(b.RepoPath) != absRepo {
			continue
		}
		if b.Path != "" {
			byPath[canonicalPath(b.Path)] = b
		}
		if b.Branch != "" {
			byBranch[b.Branch] = b
		}
	}

	var infos []WorktreeInfo
	for _, ent := range entries {
		wtAbs := canonicalPath(ent.Path)
		if wtAbs == absRepo {
			continue // Skip primary checkout.
		}
		info := WorktreeInfo{
			Repo:       repoName,
			RepoPath:   absRepo,
			Path:       wtAbs,
			Branch:     ent.Branch,
			BaseBranch: baseBranch,
		}
		if info.Branch == "" && ent.Detached && len(ent.Head) >= 7 {
			info.Branch = "detached@" + ent.Head[:7]
		}

		// Match binding or TASK ID in path/branch.
		if b, ok := byPath[wtAbs]; ok {
			info.TaskID = b.TaskID
			info.Actor = b.Actor
			if b.BaseBranch != "" {
				info.BaseBranch = b.BaseBranch
			}
		} else if b, ok := byBranch[info.Branch]; ok {
			info.TaskID = b.TaskID
			info.Actor = b.Actor
			if b.BaseBranch != "" {
				info.BaseBranch = b.BaseBranch
			}
		} else {
			if m := wtTaskIDRe.FindString(info.Branch + " " + filepath.Base(wtAbs)); m != "" {
				info.TaskID = strings.ToUpper(m[:5]) + strings.ToLower(m[5:])
			}
		}

		if info.TaskID != "" {
			if rec, ok := records[info.TaskID]; ok {
				info.TaskTitle = rec.Title
				info.TaskState = rec.State
				if rec.Owner != "" {
					info.Actor = rec.Owner
				} else if info.Actor == "" && rec.ReportBy != "" {
					info.Actor = rec.ReportBy
				}
				info.LastStep = lastProgressNote(rec)
				info.UpdatedAt = rec.Updated
			}
		}

		st, statErr := os.Stat(wtAbs)
		if statErr != nil || ent.Prunable {
			info.Missing = true
			info.Prunable = true
			info.PruneReason = "directory_missing"
			infos = append(infos, info)
			continue
		}

		if info.UpdatedAt == "" {
			info.UpdatedAt = st.ModTime().UTC().Format(time.RFC3339)
		}
		info.AheadMain, info.BehindMain = computeAheadBehind(ctx, wtAbs, info.BaseBranch)
		info.Dirty, info.ChangedFiles = collectWorktreeChangedFiles(ctx, wtAbs, info.BaseBranch)
		if !info.Dirty && info.AheadMain == 0 && isMergedIntoBase(ctx, wtAbs, info.BaseBranch) {
			info.Merged = true
		}

		if commitTS, err := runGitQuiet(ctx, wtAbs, "log", "-1", "--format=%cI"); err == nil && commitTS != "" {
			if t, perr := time.Parse(time.RFC3339, commitTS); perr == nil && nowTime.Sub(t) > worktreeStaleAfter && !info.Dirty {
				info.Stale = true
			}
		}

		if !info.Dirty {
			switch {
			case info.TaskState == "done" || info.TaskState == "canceled":
				info.Prunable = true
				info.PruneReason = "task_" + info.TaskState
			case info.Merged:
				info.Prunable = true
				info.PruneReason = "merged_into_" + info.BaseBranch
			}
		}
		infos = append(infos, info)
	}

	// Build cross-worktree file overlap index within this repo.
	fileOwners := map[string][]int{}
	for idx, info := range infos {
		if info.Missing {
			continue
		}
		for _, f := range info.ChangedFiles {
			fileOwners[f] = append(fileOwners[f], idx)
		}
	}
	for idx := range infos {
		var overlaps []FileOverlap
		for _, f := range infos[idx].ChangedFiles {
			owners := fileOwners[f]
			if len(owners) < 2 {
				continue
			}
			var otherTasks, otherBranches []string
			for _, otherIdx := range owners {
				if otherIdx == idx {
					continue
				}
				o := infos[otherIdx]
				if o.TaskID != "" && !slices.Contains(otherTasks, o.TaskID) {
					otherTasks = append(otherTasks, o.TaskID)
				}
				if o.Branch != "" && !slices.Contains(otherBranches, o.Branch) {
					otherBranches = append(otherBranches, o.Branch)
				}
			}
			sort.Strings(otherTasks)
			sort.Strings(otherBranches)
			overlaps = append(overlaps, FileOverlap{
				File:          f,
				OtherTasks:    otherTasks,
				OtherBranches: otherBranches,
			})
		}
		if len(overlaps) > 0 {
			sort.Slice(overlaps, func(i, j int) bool { return overlaps[i].File < overlaps[j].File })
			infos[idx].FileOverlaps = overlaps
		}
	}

	sort.Slice(infos, func(i, j int) bool {
		if infos[i].Repo != infos[j].Repo {
			return infos[i].Repo < infos[j].Repo
		}
		return infos[i].Path < infos[j].Path
	})
	return infos
}

func buildWorktreeContext(info WorktreeInfo, created bool, action string) *WorktreeContext {
	ctx := &WorktreeContext{
		Repo:         info.Repo,
		Path:         info.Path,
		Branch:       info.Branch,
		BaseBranch:   info.BaseBranch,
		Created:      created,
		AheadMain:    info.AheadMain,
		BehindMain:   info.BehindMain,
		Dirty:        info.Dirty,
		ChangedCount: len(info.ChangedFiles),
		FileOverlaps: info.FileOverlaps,
	}
	if info.BehindMain > 0 {
		ctx.Warnings = append(ctx.Warnings, fmt.Sprintf("behind %s by %d commit(s)", info.BaseBranch, info.BehindMain))
	}
	if len(info.FileOverlaps) > 0 {
		ctx.Warnings = append(ctx.Warnings, fmt.Sprintf("%d file(s) overlap with other active worktree(s)", len(info.FileOverlaps)))
	}
	if action == "report" && info.Dirty {
		ctx.Warnings = append(ctx.Warnings, "worktree has uncommitted changes")
	}
	return ctx
}

func ensureTaskWorktree(dir, root string, rec Record, actor, explicitRepo, explicitBranch string) (*WorktreeContext, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st := loadWorktreeState(dir)
	if existing, ok := st.Bindings[rec.ID]; ok {
		if info, statErr := os.Stat(existing.Path); statErr == nil && info.IsDir() {
			recs := loadRecordsSnapshot(dir)
			infos := inspectRepoWorktrees(ctx, existing.Repo, existing.RepoPath, recs, st.Bindings, time.Now().UTC())
			targetPath := canonicalPath(existing.Path)
			for _, item := range infos {
				if canonicalPath(item.Path) == targetPath {
					return buildWorktreeContext(item, false, "claim"), nil
				}
			}
			return &WorktreeContext{
				Repo:       existing.Repo,
				Path:       existing.Path,
				Branch:     existing.Branch,
				BaseBranch: existing.BaseBranch,
				Created:    false,
			}, nil
		}
	}

	repoName, repoPath, err := resolveWorktreeRepo(root, rec.Product, explicitRepo)
	if err != nil {
		return nil, err
	}
	baseBranch := detectBaseBranch(ctx, repoPath)

	actorSlug := sanitizeSlug(actor)
	if actorSlug == "" {
		actorSlug = "agent"
	}
	shortID := strings.ToLower(strings.TrimPrefix(rec.ID, "TASK-"))
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	wtSlug := actorSlug + "-task-" + shortID
	branch := strings.TrimSpace(explicitBranch)
	if branch == "" {
		branch = "feat/" + wtSlug
	}

	worktreesRoot := filepath.Join(root, ".worktrees")
	if root == "" {
		worktreesRoot = filepath.Join(filepath.Dir(repoPath), ".worktrees")
	}
	wtDir := filepath.Join(worktreesRoot, repoName, wtSlug)
	if err := os.MkdirAll(filepath.Dir(wtDir), 0755); err != nil {
		return nil, err
	}

	// Create branch if missing, otherwise attach existing branch to worktree.
	_, branchExistsErr := runGitQuiet(ctx, repoPath, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	if branchExistsErr == nil {
		if _, err := runGitQuiet(ctx, repoPath, "worktree", "add", wtDir, branch); err != nil {
			return nil, err
		}
	} else {
		if _, err := runGitQuiet(ctx, repoPath, "worktree", "add", "-b", branch, wtDir, baseBranch); err != nil {
			return nil, err
		}
	}

	wtAbs := canonicalPath(wtDir)
	st.Bindings[rec.ID] = worktreeBinding{
		TaskID:     rec.ID,
		Repo:       repoName,
		RepoPath:   repoPath,
		Path:       wtAbs,
		Branch:     branch,
		BaseBranch: baseBranch,
		Actor:      actor,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if err := saveWorktreeState(dir, st); err != nil {
		return nil, err
	}

	recs := loadRecordsSnapshot(dir)
	infos := inspectRepoWorktrees(ctx, repoName, repoPath, recs, st.Bindings, time.Now().UTC())
	for _, item := range infos {
		if canonicalPath(item.Path) == wtAbs {
			return buildWorktreeContext(item, true, "claim"), nil
		}
	}
	return &WorktreeContext{
		Repo:       repoName,
		Path:       wtAbs,
		Branch:     branch,
		BaseBranch: baseBranch,
		Created:    true,
	}, nil
}

func attachTaskWorktreeContext(dir, root string, rec Record, action string) *WorktreeContext {
	st := loadWorktreeState(dir)
	binding, ok := st.Bindings[rec.ID]
	if !ok {
		return nil
	}
	if _, err := os.Stat(binding.Path); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	recs := loadRecordsSnapshot(dir)
	infos := inspectRepoWorktrees(ctx, binding.Repo, binding.RepoPath, recs, st.Bindings, time.Now().UTC())
	targetPath := canonicalPath(binding.Path)
	for _, item := range infos {
		if canonicalPath(item.Path) == targetPath {
			return buildWorktreeContext(item, false, action)
		}
	}
	return nil
}

func loadRecordsSnapshot(dir string) map[string]Record {
	res, err := readOnlySubdirs(dir, []string{"tasks"}, func(s *Store) (any, error) {
		out := make(map[string]Record, len(s.Records))
		for k, v := range s.Records {
			out[k] = v
		}
		return out, nil
	})
	if err != nil {
		return map[string]Record{}
	}
	if m, ok := res.(map[string]Record); ok {
		return m
	}
	return map[string]Record{}
}

type repoTarget struct {
	Name string
	Path string
}

func collectWorktreeRepoTargets(dir, root string, in Input, bindings map[string]worktreeBinding) ([]repoTarget, error) {
	if strings.TrimSpace(in.Repo) != "" || strings.TrimSpace(in.Path) != "" {
		explicit := strings.TrimSpace(in.Repo)
		if explicit == "" {
			explicit = strings.TrimSpace(in.Path)
		}
		name, abs, err := resolveWorktreeRepo(root, "", explicit)
		if err != nil {
			return nil, err
		}
		return []repoTarget{{Name: name, Path: abs}}, nil
	}

	seen := map[string]bool{}
	var targets []repoTarget
	add := func(name, abs string) {
		abs = canonicalPath(abs)
		if seen[abs] || !isGitDir(abs) {
			return
		}
		if strings.TrimSpace(in.Product) != "" && !strings.EqualFold(name, strings.TrimSpace(in.Product)) {
			return
		}
		seen[abs] = true
		targets = append(targets, repoTarget{Name: name, Path: abs})
	}

	for _, b := range bindings {
		if b.RepoPath != "" {
			name := b.Repo
			if name == "" {
				name = filepath.Base(b.RepoPath)
			}
			add(name, b.RepoPath)
		}
	}
	if root != "" {
		loc := Location{Root: root, Data: dir}
		for _, r := range loc.catalog().Repos {
			abs := root
			if r.Path != "." && r.Path != "" {
				abs = filepath.Join(root, r.Path)
			}
			add(r.Name, abs)
		}
		if isGitDir(root) {
			add(filepath.Base(canonicalPath(root)), root)
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Path < targets[j].Path })
	return targets, nil
}

func worktreeStatus(dir, root string, in Input) (WorktreeStatusReport, error) {
	st := loadWorktreeState(dir)
	targets, err := collectWorktreeRepoTargets(dir, root, in, st.Bindings)
	if err != nil {
		return WorktreeStatusReport{}, err
	}
	recs := loadRecordsSnapshot(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	report := WorktreeStatusReport{
		WorkspaceRoot: root,
		WorktreesRoot: filepath.Join(root, ".worktrees"),
		Worktrees:     []WorktreeInfo{},
	}
	nowTime := time.Now().UTC()
	for _, t := range targets {
		infos := inspectRepoWorktrees(ctx, t.Name, t.Path, recs, st.Bindings, nowTime)
		for _, info := range infos {
			if info.BehindMain > 0 {
				report.BehindCount++
			}
			if len(info.FileOverlaps) > 0 {
				report.OverlapCount++
			}
			if info.Prunable {
				report.PrunableCount++
			}
			report.Worktrees = append(report.Worktrees, info)
		}
	}
	report.Total = len(report.Worktrees)
	return report, nil
}

func worktreePrune(dir, root string, in Input) (WorktreePruneReport, error) {
	statusReport, err := worktreeStatus(dir, root, in)
	if err != nil {
		return WorktreePruneReport{}, err
	}
	st := loadWorktreeState(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res := WorktreePruneReport{
		DryRun:  in.DryRun,
		Removed: []WorktreePruneItem{},
		Skipped: []WorktreePruneItem{},
	}
	touchedRepos := map[string]bool{}
	stateDirty := false

	for _, wt := range statusReport.Worktrees {
		canRemove := wt.Prunable
		reason := wt.PruneReason
		if !canRemove && in.Force && !wt.Dirty {
			canRemove = true
			reason = "forced"
		}
		if !canRemove {
			skipReason := "active_unmerged"
			if wt.Dirty {
				skipReason = "dirty_working_tree"
			}
			res.Skipped = append(res.Skipped, WorktreePruneItem{
				Repo:   wt.Repo,
				Path:   wt.Path,
				Branch: wt.Branch,
				TaskID: wt.TaskID,
				Reason: skipReason,
			})
			continue
		}

		if !in.DryRun {
			if wt.Missing {
				touchedRepos[wt.RepoPath] = true
			} else {
				args := []string{"worktree", "remove"}
				if in.Force {
					args = append(args, "--force")
				}
				args = append(args, wt.Path)
				if _, err := runGitQuiet(ctx, wt.RepoPath, args...); err != nil {
					res.Skipped = append(res.Skipped, WorktreePruneItem{
						Repo:   wt.Repo,
						Path:   wt.Path,
						Branch: wt.Branch,
						TaskID: wt.TaskID,
						Reason: "remove_failed: " + err.Error(),
					})
					continue
				}
				touchedRepos[wt.RepoPath] = true
			}
			if wt.TaskID != "" {
				if _, ok := st.Bindings[wt.TaskID]; ok {
					delete(st.Bindings, wt.TaskID)
					stateDirty = true
				}
			}
		}
		res.Removed = append(res.Removed, WorktreePruneItem{
			Repo:   wt.Repo,
			Path:   wt.Path,
			Branch: wt.Branch,
			TaskID: wt.TaskID,
			Reason: reason,
		})
	}

	if !in.DryRun {
		for repoPath := range touchedRepos {
			_, _ = runGitQuiet(ctx, repoPath, "worktree", "prune")
		}
		// Clean up dangling bindings whose directories no longer exist.
		for taskID, b := range st.Bindings {
			if _, err := os.Stat(b.Path); os.IsNotExist(err) {
				delete(st.Bindings, taskID)
				stateDirty = true
			}
		}
		if stateDirty {
			_ = saveWorktreeState(dir, st)
		}
	}
	return res, nil
}
