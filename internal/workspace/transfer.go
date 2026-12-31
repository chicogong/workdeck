package workspace

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) export(path string) (any, error) {
	if path == "" {
		return nil, errors.New("请指定导出路径")
	}
	if e := validateLocation(path); e != nil {
		return nil, e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".workdeck-export-")
	if e != nil {
		return nil, e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(tmp)
	write := func(n string, b []byte) error {
		w, e := z.Create(n)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	if e = write(fm, []byte(manifest)); e != nil {
		return nil, e
	}
	for _, r := range s.list() {
		b, e := encode(r)
		if e != nil {
			return nil, e
		}
		if e = write(filename(r), b); e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if e = tmp.Close(); e != nil {
		return nil, e
	}
	if e = os.Link(tmp.Name(), path); e != nil {
		return nil, fmt.Errorf("导出目标须为新文件: %w", e)
	}
	return map[string]any{"path": path, "records": len(s.Records)}, nil
}
func (s *Store) restore(path string) (any, error) {
	if len(s.Records) > 0 {
		return nil, errors.New("只支持恢复到空白工作区")
	}
	if e := validateLocation(path); e != nil {
		return nil, e
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return nil, e
	}
	defer z.Close()
	const limit = 64 << 20
	size := 0
	seen := map[string]bool{}
	var records []Record
	valid := false
	for _, f := range z.File {
		if seen[f.Name] || len(seen) >= 20000 || f.UncompressedSize64 > limit || !f.Mode().IsRegular() {
			return nil, errors.New("压缩包条目无效")
		}
		seen[f.Name] = true
		rd, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(rd, int64(limit-size+1)))
		rd.Close()
		if e != nil {
			return nil, e
		}
		size += len(b)
		if size > limit {
			return nil, errors.New("压缩包超过 64 MiB")
		}
		if f.Name == fm {
			valid = string(b) == manifest
			continue
		}
		r, e := decode(b)
		if e != nil {
			return nil, e
		}
		if f.Name != filename(r) {
			return nil, errors.New("压缩包路径与记录不符")
		}
		if r.State == "doing" {
			r.State = "blocked"
			r.Owner = ""
			r.log("workdeck", "restore", "换机恢复，确认原执行者已停止后重新开放领取")
		}
		records = append(records, r)
	}
	if !valid {
		return nil, errors.New("不是可识别的 WorkDeck 数据包")
	}
	return map[string]any{"restored": len(records)}, s.save(records...)
}
func remoteToWebURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "git@") {
		rest := strings.TrimPrefix(raw, "git@")
		if host, path, ok := strings.Cut(rest, ":"); ok {
			path = strings.TrimSuffix(path, ".git")
			return "https://" + host + "/" + strings.TrimPrefix(path, "/")
		}
	}
	if strings.HasPrefix(raw, "ssh://git@") {
		rest := strings.TrimPrefix(raw, "ssh://git@")
		rest = strings.TrimSuffix(rest, ".git")
		return "https://" + rest
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return strings.TrimSuffix(raw, ".git")
	}
	return ""
}

func gitSyncInfo(dir string) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "WORKDECK_SKIP_POST_COMMIT=1", "WORKDECK_SKIP_PRE_PUSH=0")
		b, e := cmd.CombinedOutput()
		if e != nil {
			return "", e
		}
		return strings.TrimSpace(string(b)), nil
	}
	top, e := git("rev-parse", "--show-toplevel")
	if e != nil {
		return map[string]any{"git": false}
	}
	top, _ = filepath.EvalSymlinks(top)
	real, e := filepath.EvalSymlinks(dir)
	if e != nil || real != top {
		return map[string]any{"git": false}
	}
	branch, _ := git("rev-parse", "--abbrev-ref", "HEAD")
	remoteName := "origin"
	remoteURL, err := git("remote", "get-url", remoteName)
	if err != nil || remoteURL == "" {
		if remotes, rerr := git("remote"); rerr == nil && remotes != "" {
			remoteName = strings.Fields(remotes)[0]
			remoteURL, _ = git("remote", "get-url", remoteName)
		} else {
			remoteName = ""
		}
	}
	_, upErr := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	porcelain, _ := git("status", "--porcelain")
	dirty := 0
	for _, line := range strings.Split(porcelain, "\n") {
		if strings.TrimSpace(line) != "" {
			dirty++
		}
	}
	st := gitSyncStatus(dir)
	return map[string]any{
		"sync": st, "ahead": st.Ahead, "behind": st.Behind,
		"git":          true,
		"branch":       branch,
		"remote_name":  remoteName,
		"remote_url":   remoteURL,
		"web_url":      remoteToWebURL(remoteURL),
		"github_owner": extractGitHubOwner(remoteURL),
		"has_upstream": upErr == nil,
		"dirty":        dirty,
	}
}

func gitSync(dir, mode string) (any, error) {
	return gitSyncInput(dir, Input{State: mode})
}

func gitSyncInput(dir string, in Input) (any, error) {
	mode := in.State
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	git := newGitRunner(ctx, dir)
	top, e := git("rev-parse", "--show-toplevel")
	if e != nil {
		return nil, e
	}
	top, _ = filepath.EvalSymlinks(top)
	real, e := filepath.EvalSymlinks(dir)
	if e != nil || real != top {
		return nil, errors.New("数据目录必须是独立 Git 仓库的根")
	}
	switch mode {
	case "auto", "send", "push":
		if _, e := git("rev-parse", "--verify", "@{u}"); e == nil || mode == "push" {
			if err := requireIsolatedPrePush(dir, git); err != nil {
				return nil, err
			}
		}
	}
	switch mode {
	case "", "status":
		return git("status", "--short", "--branch")
	case "pull", "push":
		status, e := git("status", "--porcelain")
		if e != nil {
			return nil, e
		}
		if status != "" {
			return nil, errors.New("请先检查并提交工作区记录，再同步")
		}
		if mode == "pull" {
			return git("pull", "--ff-only")
		}
		return git("push")
	case "preview":
		return previewSync(dir, git)
	case "ticket":
		t, err := upstreamTarget(git)
		if err != nil {
			return nil, err
		}
		if head, e := git("rev-parse", "HEAD"); e != nil || head != in.Commit {
			return nil, errors.New("请核对授权提交 SHA")
		}
		return t.token(in.Commit), nil
	case "send":
		result, err := sendAuthorized(dir, git, in.Commit, in.Ticket)
		if err != nil {
			st := gitSyncStatus(dir)
			_, _ = recordSyncPushFailure(dir, st.Branch, st.Ahead, err)
			return nil, fmt.Errorf("未确认发送，请查看 sync preview: %w", err)
		}
		return result, nil
	case "commit":
		return gitSyncCommitLocal(dir, git)
	case "auto":
		if in.Ticket != "" {
			now, err := previewSync(dir, git)
			if err != nil || now.Token != in.Ticket {
				return nil, errors.New("预览后工作区已变化，请重新确认")
			}
		}
		return gitSyncAuto(dir, git)
	case "auto-pull", "auto_pull":
		return gitSyncAutoPull(dir, git)
	case "history", "log":
		return gitSyncHistory(dir, git)
	case "hooks-status", "hooks_status":
		return gitSyncHooksStatus(dir, git)
	case "hooks-install", "hooks_install":
		return gitSyncHooksInstall(dir, git)
	case "hooks-remove", "hooks_remove":
		return gitSyncHooksRemove(dir, git)
	default:
		return nil, errors.New("sync 支持 init、status、commit、pull、push、auto、auto-pull、history、hooks-install、hooks-remove 或 hooks-status")
	}
}

func newGitRunner(ctx context.Context, dir string) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "WORKDECK_SKIP_POST_COMMIT=1", "WORKDECK_SKIP_PRE_PUSH=0")
		b, e := cmd.CombinedOutput()
		if e != nil {
			return "", fmt.Errorf("git %s 失败: %s", args[0], strings.TrimSpace(string(b)))
		}
		return strings.TrimSpace(string(b)), nil
	}
}

func verifyGitRepoRoot(dir string, git func(args ...string) (string, error)) error {
	top, e := git("rev-parse", "--show-toplevel")
	if e != nil {
		return e
	}
	top, _ = filepath.EvalSymlinks(top)
	real, e := filepath.EvalSymlinks(dir)
	if e != nil || real != top {
		return errors.New("数据目录必须是独立 Git 仓库的根")
	}
	return nil
}

func countGitDirty(git func(args ...string) (string, error)) (int, error) {
	porcelain, err := git("status", "--porcelain")
	if err != nil {
		return 0, err
	}
	dirty := 0
	for _, line := range strings.Split(porcelain, "\n") {
		if strings.TrimSpace(line) != "" {
			dirty++
		}
	}
	return dirty, nil
}

// gitSyncAutoPullTwoPhase runs git fetch outside the exclusive workspace lock
// so slow/unreachable remotes cannot stall local reads or edits, then acquires
// withStore to re-verify cleanliness and fast-forward eligibility before merge.
func gitSyncAutoPullTwoPhase(dir string) (any, error) {
	fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer fetchCancel()
	fetchGit := newGitRunner(fetchCtx, dir)
	if err := verifyGitRepoRoot(dir, fetchGit); err != nil {
		return nil, err
	}
	if dirty, err := countGitDirty(fetchGit); err != nil {
		return nil, err
	} else if dirty > 0 {
		return map[string]any{
			"status":  "skipped_dirty",
			"pulled":  false,
			"dirty":   dirty,
			"message": "工作区有未提交改动，已跳过自动拉取（不自动提交或推送）",
		}, nil
	}
	if _, err := fetchGit("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return map[string]any{
			"status":  "skipped_no_upstream",
			"pulled":  false,
			"dirty":   0,
			"message": "当前分支未配置远端上游，已跳过自动拉取",
		}, nil
	}
	if _, err := fetchGit("fetch", "--quiet"); err != nil {
		noteConnection(dir, fetchGit, err)
		return nil, err
	}
	noteConnection(dir, fetchGit, nil)
	return withStore(dir, func(s *Store) (any, error) {
		mergeCtx, mergeCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer mergeCancel()
		mergeGit := newGitRunner(mergeCtx, s.Dir)
		if err := verifyGitRepoRoot(s.Dir, mergeGit); err != nil {
			return nil, err
		}
		return gitSyncAutoPullApply(mergeGit)
	})
}

func gitSyncAutoPull(dir string, git func(args ...string) (string, error)) (any, error) {
	if dirty, err := countGitDirty(git); err != nil {
		return nil, err
	} else if dirty > 0 {
		return map[string]any{
			"status":  "skipped_dirty",
			"pulled":  false,
			"dirty":   dirty,
			"message": "工作区有未提交改动，已跳过自动拉取（不自动提交或推送）",
		}, nil
	}
	if _, err := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return map[string]any{
			"status":  "skipped_no_upstream",
			"pulled":  false,
			"dirty":   0,
			"message": "当前分支未配置远端上游，已跳过自动拉取",
		}, nil
	}
	if _, err := git("fetch", "--quiet"); err != nil {
		noteConnection(dir, git, err)
		return nil, err
	}
	noteConnection(dir, git, nil)
	return gitSyncAutoPullApply(git)
}

func gitSyncAutoPullApply(git func(args ...string) (string, error)) (any, error) {
	if dirty, err := countGitDirty(git); err != nil {
		return nil, err
	} else if dirty > 0 {
		return map[string]any{
			"status":  "skipped_dirty",
			"pulled":  false,
			"dirty":   dirty,
			"message": "工作区有未提交改动，已跳过自动拉取（不自动提交或推送）",
		}, nil
	}
	if _, err := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		return map[string]any{
			"status":  "skipped_no_upstream",
			"pulled":  false,
			"dirty":   0,
			"message": "当前分支未配置远端上游，已跳过自动拉取",
		}, nil
	}
	countsRaw, err := git("rev-list", "--left-right", "--count", "HEAD...@{u}")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(countsRaw)
	if len(fields) != 2 {
		return nil, fmt.Errorf("无法解析分支领先/落后提交数: %s", countsRaw)
	}
	ahead, behind := 0, 0
	_, _ = fmt.Sscanf(fields[0], "%d", &ahead)
	_, _ = fmt.Sscanf(fields[1], "%d", &behind)
	if behind == 0 && ahead > 0 {
		return map[string]any{"status": "pending_push", "ahead": ahead, "behind": 0, "pulled": false, "dirty": 0, "message": "无待拉内容，仍有本地提交待推"}, nil
	}
	if behind == 0 {
		return map[string]any{
			"status":  "up_to_date",
			"pulled":  false,
			"dirty":   0,
			"message": "工作区已是最新",
		}, nil
	}
	if ahead > 0 {
		return map[string]any{
			"status":  "skipped_diverged",
			"pulled":  false,
			"dirty":   0,
			"message": "本地与远端提交分叉，无法快进拉取（请手动同步处理）",
		}, nil
	}
	if _, err := git("merge", "--ff-only", "@{u}"); err != nil {
		return map[string]any{
			"status":  "skipped_diverged",
			"pulled":  false,
			"dirty":   0,
			"message": "无法快进拉取远端变更，已跳过（请手动同步处理）",
		}, nil
	}
	return map[string]any{
		"status":  "pulled",
		"pulled":  true,
		"dirty":   0,
		"message": "已自动拉取远端最新提交",
	}, nil
}

// Match workdeck-data's 1 MiB attachment pre-push check so sync auto never
// commits 1-5 MiB images that permanently wedge subsequent pushes.
const maxSyncAttachmentBytes int64 = 1 << 20

var syncSkipVideoExts = map[string]bool{
	".mp4":  true,
	".mov":  true,
	".avi":  true,
	".mkv":  true,
	".webm": true,
	".m4v":  true,
}

func collectSyncableAttachments(dir string, git func(args ...string) (string, error)) (include []string, skipped []string) {
	attDir := filepath.Join(dir, "attachments")
	if info, err := os.Stat(attDir); err != nil || !info.IsDir() {
		return nil, nil
	}
	seen := map[string]bool{}
	_ = filepath.WalkDir(attDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(d.Name()))
		info, ierr := d.Info()
		if ierr != nil || !info.Mode().IsRegular() {
			return nil
		}
		if syncSkipVideoExts[ext] || info.Size() >= maxSyncAttachmentBytes {
			skipped = append(skipped, rel)
			return nil
		}
		seen[rel] = true
		include = append(include, rel)
		return nil
	})
	if len(include) > 0 {
		cmd := exec.Command("git", "-C", dir, "check-ignore", "--stdin", "-z")
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "WORKDECK_SKIP_POST_COMMIT=1", "WORKDECK_SKIP_PRE_PUSH=0")
		cmd.Stdin = strings.NewReader(strings.Join(include, "\x00") + "\x00")
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			ignored := map[string]bool{}
			for _, p := range strings.Split(string(out), "\x00") {
				if p = filepath.ToSlash(p); p != "" {
					ignored[p] = true
				}
			}
			filtered := include[:0]
			for _, p := range include {
				if !ignored[p] {
					filtered = append(filtered, p)
				}
			}
			include = filtered
		}
	}
	if deletedRaw, err := git("ls-files", "--deleted", "-z", "--", "attachments"); err == nil && deletedRaw != "" {
		for _, p := range strings.Split(deletedRaw, "\x00") {
			p = filepath.ToSlash(p)
			if p != "" && !seen[p] {
				seen[p] = true
				include = append(include, p)
			}
		}
	}
	return include, skipped
}

func summarizeStagedChanges(nameStatus string) string {
	var addedTodo, addedIdea, addedTask, addedSched, addedNotice, addedMem, addedAtt, updated, removed int
	for _, line := range strings.Split(nameStatus, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		code := fields[0]
		path := filepath.ToSlash(fields[len(fields)-1])
		switch {
		case strings.HasPrefix(code, "A"):
			switch {
			case strings.HasPrefix(path, "todos/"):
				addedTodo++
			case strings.HasPrefix(path, "inbox/"):
				addedIdea++
			case strings.HasPrefix(path, "tasks/"):
				addedTask++
			case strings.HasPrefix(path, "schedules/"):
				addedSched++
			case strings.HasPrefix(path, "notices/"):
				addedNotice++
			case strings.HasPrefix(path, "memories/"):
				addedMem++
			case strings.HasPrefix(path, "attachments/"):
				addedAtt++
			default:
				updated++
			}
		case strings.HasPrefix(code, "D"):
			removed++
		default:
			updated++
		}
	}
	var parts []string
	if addedTodo > 0 {
		parts = append(parts, fmt.Sprintf("+%d todo", addedTodo))
	}
	if addedIdea > 0 {
		parts = append(parts, fmt.Sprintf("+%d idea", addedIdea))
	}
	if addedTask > 0 {
		parts = append(parts, fmt.Sprintf("+%d task", addedTask))
	}
	if addedSched > 0 {
		parts = append(parts, fmt.Sprintf("+%d schedule", addedSched))
	}
	if addedNotice > 0 {
		parts = append(parts, fmt.Sprintf("+%d notice", addedNotice))
	}
	if addedMem > 0 {
		parts = append(parts, fmt.Sprintf("+%d memory", addedMem))
	}
	if addedAtt > 0 {
		parts = append(parts, fmt.Sprintf("+%d attachment", addedAtt))
	}
	if updated > 0 {
		parts = append(parts, fmt.Sprintf("%d updated", updated))
	}
	if removed > 0 {
		parts = append(parts, fmt.Sprintf("-%d removed", removed))
	}
	if len(parts) == 0 {
		return "sync: update workspace records"
	}
	return "sync: " + strings.Join(parts, ", ")
}

func commitStagedWorkspaceChanges(dir string, git func(args ...string) (string, error)) (committed bool, summary string, commitSubject string, skippedAtt []string, err error) {
	policy, e := readPolicy(dir)
	if e != nil {
		return false, "", "", nil, e
	}
	protocolPaths := syncDataPaths
	var existing []string
	for _, p := range protocolPaths {
		if p == "attachments" || !(policy.allows(p) || policy.allows(p+"/record")) {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(dir, p)); statErr == nil {
			existing = append(existing, p)
		}
	}
	attPaths, skippedAtt := collectSyncableAttachments(dir, git)
	if policy.allows("attachments/record") {
		existing = append(existing, attPaths...)
	}
	if len(skippedAtt) > 0 {
		return false, "", "", skippedAtt, fmt.Errorf("未创建提交，请压缩至小于 1 MiB 或移出视频及超限附件。原件已保留，可能阻止自动拉取: %s", strings.Join(skippedAtt, ", "))
	}
	if len(existing) == 0 {
		return false, "", "", skippedAtt, nil
	}
	args := append([]string{"add", "-A", "--"}, existing...)
	if _, err = git(args...); err != nil {
		return false, "", "", skippedAtt, err
	}
	diffArgs := append([]string{"diff", "--cached", "--name-status", "--"}, existing...)
	staged, err := git(diffArgs...)
	if err != nil {
		return false, "", "", skippedAtt, err
	}
	if staged == "" {
		return false, "", "", skippedAtt, nil
	}
	summary = summarizeStagedChanges(staged)
	branch, _ := git("rev-parse", "--abbrev-ref", "HEAD")
	remoteURL, rerr := git("remote", "get-url", "origin")
	if rerr != nil || remoteURL == "" {
		if remotes, err2 := git("remote"); err2 == nil && remotes != "" {
			remoteURL, _ = git("remote", "get-url", strings.Fields(remotes)[0])
		}
	}
	webURL := remoteToWebURL(remoteURL)
	var commitMsg string
	commitSubject, commitMsg = buildSyncCommitMessage(dir, staged, webURL, branch)
	namesRaw, err := git(append([]string{"diff", "--cached", "--name-only", "-z", "--"}, existing...)...)
	if err != nil {
		return false, "", "", skippedAtt, err
	}
	var changedPaths []string
	for _, p := range strings.Split(namesRaw, "\x00") {
		if p != "" {
			changedPaths = append(changedPaths, p)
		}
	}
	commitArgs := append([]string{"commit", "-m", commitMsg, "--"}, changedPaths...)
	if _, err = git(commitArgs...); err != nil {
		return false, "", "", skippedAtt, err
	}
	return true, summary, commitSubject, skippedAtt, nil
}

// gitSyncCommitLocal creates a deterministic structured commit locally without
// touching any network remote (0ms network wait, zero GitHub 429 risk). Ideal
// for atomic milestone commits right after accept/report/reopen.
func gitSyncCommitLocal(dir string, git func(args ...string) (string, error)) (any, error) {
	committed, summary, commitSubject, skippedAtt, err := commitStagedWorkspaceChanges(dir, git)
	if err != nil {
		return nil, err
	}
	status, _ := git("status", "--short", "--branch")
	msg := "工作区干净，无需本地提交"
	if committed {
		msg = "已完成本地结构化提交（未推送远端）"
	}
	res := map[string]any{
		"committed":      committed,
		"summary":        summary,
		"commit_subject": commitSubject,
		"pulled":         false,
		"pushed":         false,
		"message":        msg,
		"status":         status,
	}
	if len(skippedAtt) > 0 {
		res["skipped_attachments"] = skippedAtt
	}
	return res, nil
}

func gitSyncAuto(dir string, git func(args ...string) (string, error)) (any, error) {
	committed, summary, commitSubject, skippedAtt, err := commitStagedWorkspaceChanges(dir, git)
	if err != nil {
		return nil, err
	}
	if _, err := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		status, _ := git("status", "--short", "--branch")
		msg := "工作区干净（当前分支未配置远端上游）"
		if committed {
			msg = "已完成本地提交（当前分支未配置远端上游，跳过拉取与推送）"
		}
		if len(skippedAtt) > 0 {
			msg += fmt.Sprintf("；已跳过 %d 个超大或视频附件", len(skippedAtt))
		}
		res := map[string]any{
			"committed":      committed,
			"summary":        summary,
			"commit_subject": commitSubject,
			"pulled":         false,
			"pushed":         false,
			"message":        msg,
			"status":         status,
		}
		if len(skippedAtt) > 0 {
			res["skipped_attachments"] = skippedAtt
		}
		return res, nil
	}
	if st, until, cooling := activeSyncCooldown(dir); cooling {
		status, _ := git("status", "--short", "--branch")
		msg := fmt.Sprintf("GitHub 限流冷却中（预计 %s 后重试），本次跳过远端同步", until.Local().Format("15:04:05"))
		if committed {
			msg = fmt.Sprintf("已完成本地提交；GitHub 限流冷却中（预计 %s 后重试），请稍后手动重试", until.Local().Format("15:04:05"))
		}
		res := map[string]any{
			"committed":       committed,
			"summary":         summary,
			"commit_subject":  commitSubject,
			"pulled":          false,
			"pushed":          false,
			"rate_limited":    true,
			"retry_after":     st.RetryAfter,
			"consecutive_429": st.Consecutive429,
			"message":         msg,
			"status":          status,
		}
		if len(skippedAtt) > 0 {
			res["skipped_attachments"] = skippedAtt
		}
		return res, nil
	}
	if _, err := git("pull", "--rebase", "--autostash"); err != nil {
		noteConnection(dir, git, err)
		inRebase := false
		for _, marker := range []string{"rebase-merge", "rebase-apply"} {
			if gp, gerr := git("rev-parse", "--git-path", marker); gerr == nil && gp != "" {
				if !filepath.IsAbs(gp) {
					gp = filepath.Join(dir, gp)
				}
				if _, serr := os.Stat(gp); serr == nil {
					inRebase = true
					break
				}
			}
		}
		if inRebase {
			_, _ = git("rebase", "--abort")
		}
		if isGitRateLimitError(err) {
			st := recordSyncRateLimit(dir, err)
			return nil, fmt.Errorf("远端触发 GitHub HTTP 429 限流，已进入冷却退避（第 %d 次，预计 %s 后重试）: %w", st.Consecutive429, st.RetryAfter, err)
		}
		return nil, fmt.Errorf("自动同步拉取冲突，已自动回退 rebase（请先处理冲突再同步）: %w", err)
	}
	noteConnection(dir, git, nil)
	aheadOut, aheadErr := git("rev-list", "--count", "@{u}..HEAD")
	needPush := committed || aheadErr != nil || strings.TrimSpace(aheadOut) != "0"
	pushed := false
	if needPush {
		target, terr := upstreamTarget(git)
		if terr != nil {
			return nil, terr
		}
		head, herr := git("rev-parse", "HEAD")
		if herr != nil {
			return nil, herr
		}
		if err := validateSyncTree(git, head); err != nil {
			return nil, err
		}
		if _, err := git("push", "--no-follow-tags", "--recurse-submodules=no", target.remote, head+":"+target.ref); err != nil {
			noteConnection(dir, git, err)
			if isGitRateLimitError(err) {
				st := recordSyncRateLimit(dir, err)
				return nil, fmt.Errorf("远端触发 GitHub HTTP 429 限流，已进入冷却退避（第 %d 次，预计 %s 后重试）: %w", st.Consecutive429, st.RetryAfter, err)
			}
			ahead := 0
			if _, serr := fmt.Sscanf(strings.TrimSpace(aheadOut), "%d", &ahead); serr != nil && committed {
				ahead = 1
			}
			branch, _ := git("rev-parse", "--abbrev-ref", "HEAD")
			st, _ := recordSyncPushFailure(dir, branch, ahead, err)
			if st.ConsecutivePushFailures >= 2 {
				return nil, fmt.Errorf("同步推送失败（已连续 %d 次，ahead=%d，详见 .runtime/sync-state.json）: %w", st.ConsecutivePushFailures, ahead, err)
			}
			return nil, err
		}
		if err := target.verify(git, head); err != nil {
			noteConnection(dir, git, err)
			return nil, err
		}
		noteConnection(dir, git, nil)
		pushed = true
	}
	prevSync := loadSyncRateLimitState(dir)
	var recoverBranch string
	if prevSync.PushAlertNotifiedAt != "" {
		recoverBranch, _ = git("rev-parse", "--abbrev-ref", "HEAD")
	}
	clearSyncPushFailuresOnSuccess(dir, recoverBranch)
	status, _ := git("status", "--short", "--branch")
	res := map[string]any{
		"committed":      committed,
		"summary":        summary,
		"commit_subject": commitSubject,
		"pulled":         true,
		"pushed":         pushed,
		"status":         status,
	}
	if len(skippedAtt) > 0 {
		res["skipped_attachments"] = skippedAtt
		res["message"] = fmt.Sprintf("同步完成（已跳过 %d 个超大或视频附件）", len(skippedAtt))
	}
	return res, nil
}
