package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Repository authorization is local to this host. Never interpret task text
// or a synced product name as a filesystem path.
func codexWorktree(actor string, task Record) (string, error) {
	var repos map[string]map[string]string
	buf, err := os.ReadFile(filepath.Join(workerStateDir(), "codex-repos.json"))
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(buf, &repos); err != nil {
		return "", err
	}
	repo := repos[actor][task.Product]
	if !filepath.IsAbs(repo) || !strings.HasPrefix(task.ID, "TASK-") || !idPattern.MatchString(task.ID) {
		return "", errors.New("没有匹配的本机编码仓库授权")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	git := newGitRunner(ctx, repo)
	if err := verifyGitRepoRoot(repo, git); err != nil {
		return "", err
	}
	if _, err := git("fetch", "origin", "refs/heads/main:refs/remotes/origin/main"); err != nil {
		return "", err
	}
	base, err := git("rev-parse", "--verify", "refs/remotes/origin/main^{commit}")
	if err != nil {
		return "", err
	}
	// Keep the worktree after exit (including timeout) for independent review.
	dir, err := os.MkdirTemp("/tmp", "wd-"+strings.ToLower(task.ID)+"-")
	if err != nil {
		return "", err
	}
	branch := "fix/" + filepath.Base(dir)
	if _, err = git("worktree", "add", "-b", branch, dir, base); err != nil {
		_ = os.Remove(dir) // Only remove an empty reservation.
		return "", err
	}
	return dir, nil
}

func prepareCodexCoding(dir string, task Record, actor string) (string, error) {
	root, err := codexWorktree(actor, task)
	action := "progress"
	note := fmt.Sprintf("Codex 独立工作树 %s", root)
	if err != nil {
		action = "block"
		note = "创建隔离工作树失败，请检查本机仓库授权、origin/main 和 Git 访问权限。"
	}
	_, saveErr := withStore(dir, func(s *Store) (any, error) {
		return s.run(Input{Action: action, Actor: actor, ID: task.ID, Note: note})
	})
	return root, errors.Join(err, saveErr)
}
