package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultPushCooldownSec = 60
const legacyHookDigest = "374eb8140b392b13ea25ce61fb36532fc9a1a18c107268e113428adb6bb623ee"

// Opt in for one manual commit only. Pin its identity and destination before
// waiting. Never re-scan the tree to create a second commit or drain a queue.
const workdeckPostCommitScript = `#!/bin/sh
# workdeck-managed-hook: post-commit-v2
[ "$WORKDECK_SKIP_POST_COMMIT" != 1 ] && [ "$WORKDECK_AUTHORIZE_PUSH" = 1 ] || exit 0
root=$(git rev-parse --show-toplevel) || exit 1
[ -f "$root/workdeck.version" ] || exit 1
sha=$(git rev-parse HEAD) || exit 1
pending=$(git rev-parse --git-path workdeck-push-pending)
stamp=$(git rev-parse --git-path workdeck-push-success)
printf '%s\n' "$sha" > "$pending" || exit 1
bin=$(command -v workdeck || echo /Applications/WorkDeck.app/Contents/MacOS/workdeck-cli)
unset GIT_INDEX_FILE GIT_DIR GIT_WORK_TREE GIT_PREFIX WORKDECK_AUTHORIZE_PUSH
export WORKDECK_SKIP_POST_COMMIT=1
ticket=$("$bin" --dir "$root" sync ticket --commit "$sha") || exit 1
(
  delay=$WORKDECK_PUSH_COOLDOWN_SEC
  case "$delay" in ''|*[!0-9]*) delay=60 ;; esac
  sleep "$delay" || exit 1
  [ "$(cat "$pending")" = "$sha" ] || exit 0
  [ -x "$(git rev-parse --git-path hooks/post-commit)" ] || exit 0
  if "$bin" --dir "$root" sync send --commit "$sha" --ticket "$ticket"; then
    date +%s > "$stamp"
    if [ "$(cat "$pending")" = "$sha" ]; then rm -f "$pending"; fi
  fi
) </dev/null >/dev/null 2>&1 &
exit 0
`

func resolveGitHooksDir(dir string, git gitCommand) (string, error) {
	path := gitStatePath(dir, git, "hooks/post-commit")
	if path == "" {
		return "", errors.New("无法解析 Git 生效的 hooks 路径")
	}
	return filepath.Dir(path), nil
}

func gitSyncHooksStatus(dir string, git gitCommand) (map[string]any, error) {
	hooks, err := resolveGitHooksDir(dir, git)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(hooks, "post-commit")
	st, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var data []byte
	if st != nil && st.Mode().IsRegular() {
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	}
	legacy := fmt.Sprintf("%x", sha256.Sum256(data)) == legacyHookDigest
	managed := string(data) == workdeckPostCommitScript || legacy
	exec := st != nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0
	msg := "尚未安装 WorkDeck post-commit"
	switch {
	case legacy:
		msg = "旧版钩子需重新安装，普通提交不会自动发送"
	case managed && exec:
		msg = "仅发送显式授权的单次提交"
	case managed:
		msg = "钩子不可执行，请重新安装"
	case st != nil:
		msg = "已保留自定义 post-commit，请手动整合"
	}
	pending, _ := os.ReadFile(gitStatePath(dir, git, "workdeck-push-pending"))
	last, _ := os.ReadFile(gitStatePath(dir, git, "workdeck-push-success"))
	return map[string]any{"installed": exec && managed && !legacy, "exists": st != nil, "managed": managed,
		"executable": exec, "legacy": legacy, "hook_path": path, "cooldown_sec": defaultPushCooldownSec,
		"message": msg, "pending": strings.TrimSpace(string(pending)), "last_success": strings.TrimSpace(string(last))}, nil
}

func editableHook(dir string, git gitCommand) (string, error) {
	status, err := gitSyncHooksStatus(dir, git)
	if err != nil {
		return "", err
	}
	path := status["hook_path"].(string)
	gitDir, err := git("rev-parse", "--absolute-git-dir")
	hooks := filepath.Dir(path)
	if err != nil || hooks != filepath.Join(gitDir, "hooks") {
		return "", fmt.Errorf("生效路径 %s 为自定义或共享 hooksPath，请手动整合并保留现有校验", path)
	}
	if fi, e := os.Lstat(hooks); e == nil && !fi.IsDir() {
		return "", fmt.Errorf("拒绝操作链接 %s", hooks)
	}
	if status["exists"] == true && status["managed"] != true {
		return "", fmt.Errorf("保留自定义钩子 %s", path)
	}
	return path, nil
}

func gitSyncHooksInstall(dir string, git gitCommand) (map[string]any, error) {
	path, err := editableHook(dir, git)
	if err != nil {
		return nil, err
	}
	hooks := filepath.Dir(path)
	if err = os.MkdirAll(hooks, 0755); err != nil {
		return nil, err
	}
	if err = atomicWrite(hooks, "post-commit", []byte(workdeckPostCommitScript)); err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0755); err != nil {
		return nil, err
	}
	return gitSyncHooksStatus(dir, git)
}

func gitSyncHooksRemove(dir string, git gitCommand) (map[string]any, error) {
	path, err := editableHook(dir, git)
	if err != nil {
		return nil, err
	}
	err = os.Remove(path)
	if err == nil {
		// Cancel any sleeping sender without touching its local commit.
		if pending := gitStatePath(dir, git, "workdeck-push-pending"); pending != "" {
			_ = os.Remove(pending)
		}
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return map[string]any{"removed": err == nil, "hook_path": path}, nil
}

// The original template recursively takes the live store lock. Fail before
// committing instead of disabling the user's validation or deadlocking.
func requireIsolatedPrePush(dir string, git gitCommand) error {
	path := gitStatePath(dir, git, "hooks/pre-push")
	if path == "" {
		return errors.New("无法确定生效的 pre-push 路径")
	}
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0111 == 0 {
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(body), `workdeck --dir "$repo_root" brief`) {
		return fmt.Errorf("旧 pre-push 会重复锁定工作区，请将 %s 改为隔离校验待推提交，或在核对后手动执行 git push", path)
	}
	return nil
}
