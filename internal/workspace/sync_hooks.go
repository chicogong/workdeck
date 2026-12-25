package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	workdeckPostCommitMarker = "# workdeck-managed-hook: post-commit-v1"
	defaultPushCooldownSec   = 60
)

// workdeckPostCommitScript is a non-blocking, leading-edge + trailing-edge
// coalescing Git post-commit hook for the `.workdeck/` sync repository.
//
// Behavior:
//   - Skips immediately if WORKDECK_SKIP_POST_COMMIT=1 (prevents recursion from `sync auto`).
//   - Returns in <5ms by spawning a detached background subshell so `git commit` never blocks.
//   - Leading-edge: if >= COOLDOWN seconds since last push, pushes immediately in background.
//   - Trailing-edge: if inside cooldown window, marks `.workdeck-push-pending` and schedules a
//     single coalesced push when the cooldown expires (one atomic `mkdir` lock prevents races).
const workdeckPostCommitScript = `#!/bin/sh
` + workdeckPostCommitMarker + `
# Installed by: workdeck sync hooks-install
# Non-blocking leading-edge push + trailing-edge cooldown coalescing for .workdeck/

[ "${WORKDECK_SKIP_POST_COMMIT:-0}" = "1" ] && exit 0

GIT_DIR="$(git rev-parse --git-dir 2>/dev/null)" || exit 0
WORK_TREE="$(git rev-parse --show-toplevel 2>/dev/null)" || exit 0
COOLDOWN="${WORKDECK_PUSH_COOLDOWN_SEC:-60}"
LOCK_DIR="$GIT_DIR/.workdeck-push.lock"
LAST_TS_FILE="$GIT_DIR/.workdeck-last-push-ts"
PENDING_FILE="$GIT_DIR/.workdeck-push-pending"

WORKDECK_BIN="$(command -v workdeck 2>/dev/null || true)"
if [ -z "$WORKDECK_BIN" ] && [ -x "/Applications/WorkDeck.app/Contents/MacOS/workdeck-cli" ]; then
  WORKDECK_BIN="/Applications/WorkDeck.app/Contents/MacOS/workdeck-cli"
fi
[ -z "$WORKDECK_BIN" ] && exit 0

# Record that at least one local commit wants a remote push.
touch "$PENDING_FILE" 2>/dev/null || true

(
  # Acquire atomic directory lock; if another pusher is already running/sleeping, exit cleanly
  # because PENDING_FILE guarantees it will coalesce our commit before releasing the lock.
  if ! mkdir "$LOCK_DIR" 2>/dev/null; then
    exit 0
  fi
  trap 'rmdir "$LOCK_DIR" 2>/dev/null || true' EXIT

  while [ -f "$PENDING_FILE" ]; do
    now="$(date +%s)"
    last=0
    if [ -f "$LAST_TS_FILE" ]; then
      last="$(cat "$LAST_TS_FILE" 2>/dev/null || echo 0)"
    fi
    elapsed=$((now - last))
    if [ "$elapsed" -lt "$COOLDOWN" ]; then
      wait_sec=$((COOLDOWN - elapsed))
      [ "$wait_sec" -gt 0 ] && sleep "$wait_sec"
    fi

    rm -f "$PENDING_FILE" 2>/dev/null || true
    WORKDECK_SKIP_POST_COMMIT=1 "$WORKDECK_BIN" --workspace "$WORK_TREE" sync auto >/dev/null 2>&1 || true
    date +%s >"$LAST_TS_FILE" 2>/dev/null || true
  done
) </dev/null >/dev/null 2>&1 &

exit 0
`

func resolveGitHooksDir(dir string, git func(args ...string) (string, error)) (string, error) {
	gitDir, err := git("rev-parse", "--git-dir")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	return filepath.Join(gitDir, "hooks"), nil
}

func gitSyncHooksStatus(dir string, git func(args ...string) (string, error)) (map[string]any, error) {
	hooksDir, err := resolveGitHooksDir(dir, git)
	if err != nil {
		return nil, err
	}
	hookPath := filepath.Join(hooksDir, "post-commit")
	data, err := os.ReadFile(hookPath)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{
			"installed":    false,
			"managed":      false,
			"hook_path":    hookPath,
			"cooldown_sec": defaultPushCooldownSec,
			"message":      "尚未安装 WorkDeck post-commit 自动推送 Hook",
		}, nil
	}
	if err != nil {
		return nil, err
	}
	managed := strings.Contains(string(data), workdeckPostCommitMarker)
	msg := "已安装 WorkDeck 托管的 post-commit 异步节流推送 Hook"
	if !managed {
		msg = "存在非 WorkDeck 托管的自定义 post-commit Hook（将保持原样不覆盖）"
	}
	return map[string]any{
		"installed":    true,
		"managed":      managed,
		"hook_path":    hookPath,
		"cooldown_sec": defaultPushCooldownSec,
		"message":      msg,
	}, nil
}

func gitSyncHooksInstall(dir string, git func(args ...string) (string, error)) (map[string]any, error) {
	hooksDir, err := resolveGitHooksDir(dir, git)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return nil, err
	}
	hookPath := filepath.Join(hooksDir, "post-commit")
	if existing, err := os.ReadFile(hookPath); err == nil {
		if !strings.Contains(string(existing), workdeckPostCommitMarker) {
			return nil, fmt.Errorf("检测到自定义 post-commit Hook (%s)，为避免覆盖已中止安装", hookPath)
		}
	}
	if err := os.WriteFile(hookPath, []byte(workdeckPostCommitScript), 0o755); err != nil {
		return nil, err
	}
	return map[string]any{
		"installed":    true,
		"managed":      true,
		"hook_path":    hookPath,
		"cooldown_sec": defaultPushCooldownSec,
		"message":      "已安装 post-commit 异步节流推送 Hook（首次提交即刻后台推送，60s 内连续提交自动合并推送）",
	}, nil
}

func gitSyncHooksRemove(dir string, git func(args ...string) (string, error)) (map[string]any, error) {
	hooksDir, err := resolveGitHooksDir(dir, git)
	if err != nil {
		return nil, err
	}
	hookPath := filepath.Join(hooksDir, "post-commit")
	existing, err := os.ReadFile(hookPath)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{
			"removed":   false,
			"hook_path": hookPath,
			"message":   "未检测到 post-commit Hook，无需卸载",
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if !strings.Contains(string(existing), workdeckPostCommitMarker) {
		return nil, fmt.Errorf("post-commit Hook (%s) 非 WorkDeck 托管，已拒绝删除", hookPath)
	}
	if err := os.Remove(hookPath); err != nil {
		return nil, err
	}
	return map[string]any{
		"removed":   true,
		"hook_path": hookPath,
		"message":   "已卸载 WorkDeck 托管的 post-commit Hook",
	}, nil
}
