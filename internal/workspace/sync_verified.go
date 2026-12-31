package workspace

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type gitCommand = func(...string) (string, error)

// Only data may be staged by WorkDeck. Repository administration files require
// a separate, manual commit even in a repository which allows those files.
var syncDataPaths = []string{"inbox", "todos", "tasks", "schedules", "notices", "memories", "catalog", "catalog.json", "workspace.yaml", fm, "attachments"}

func syncDataPath(p string) bool {
	for _, allowed := range syncDataPaths {
		if allowed == fm || allowed == "catalog.json" || allowed == "workspace.yaml" {
			if p == allowed {
				return true
			}
		} else if strings.HasPrefix(p, allowed+"/") {
			return true
		}
	}
	return false
}

type syncTarget struct{ branch, remote, ref, url, base string }

func upstreamTarget(git gitCommand) (syncTarget, error) {
	var t syncTarget
	branch, err := git("symbolic-ref", "--short", "HEAD")
	if err != nil {
		return t, err
	}
	remote, e1 := git("config", "--get", "branch."+branch+".remote")
	ref, e2 := git("config", "--get", "branch."+branch+".merge")
	base, e3 := git("rev-parse", "--verify", "@{u}")
	if e1 != nil || e2 != nil || e3 != nil || remote == "." || strings.HasPrefix(remote, "-") || !strings.HasPrefix(ref, "refs/heads/") {
		return t, errors.New("缺少可验证的远端上游")
	}
	url, err := git("remote", "get-url", "--all", remote)
	push, pe := git("remote", "get-url", "--push", "--all", remote)
	if err != nil || pe != nil || url == "" || strings.Contains(url, "\n") || url != push {
		return t, errors.New("远端地址不唯一或收发目标不同，请手动核对")
	}
	return syncTarget{branch, remote, ref, url, base}, nil
}

func (t syncTarget) token(sha string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{sha, t.branch, t.remote, t.ref, t.url, t.base}, "\x00"))))
}

func (t syncTarget) verify(git gitCommand, expected string) error {
	raw, err := git("ls-remote", "--exit-code", "--refs", t.remote, t.ref)
	if err != nil {
		return err
	}
	if raw != expected+"\t"+t.ref {
		return errors.New("共享分支已变化或未确认收到提交，请回读后再试")
	}
	return nil
}

// Only a child of the observed upstream may be sent. Never push a symbolic
// HEAD, a configured wildcard refspec, tags, or a branch with extra ancestors.
func (t syncTarget) send(git gitCommand, sha, expectedHead string) error {
	parents, err := git("rev-list", "--parents", "-n", "1", sha)
	if err != nil || parents != sha+" "+t.base {
		return errors.New("本次提交必须直接基于上游，禁止夹带历史提交")
	}
	if err := t.verify(git, t.base); err != nil {
		return err
	}
	current, err := upstreamTarget(git)
	if err != nil || current != t {
		return errors.New("分支或上游已变化")
	}
	if currentHead, err := git("rev-parse", "HEAD"); err != nil || currentHead != expectedHead {
		return errors.New("HEAD 已变化")
	}
	if _, err = git("push", "--no-follow-tags", "--recurse-submodules=no", t.remote, sha+":"+t.ref); err != nil {
		return err
	}
	return t.verify(git, sha)
}

type syncObservation struct {
	LastChecked string `json:"last_checked,omitempty"`
	CheckFailed bool   `json:"check_failed,omitempty"`
	Target      string `json:"target,omitempty"`
}

func gitStatePath(dir string, git gitCommand, name string) string {
	p, err := git("rev-parse", "--git-path", name)
	if err != nil || p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		if resolved, e := filepath.EvalSymlinks(dir); e == nil {
			dir = resolved
		}
		p = filepath.Join(dir, p)
	}
	return p
}

func observation(dir string, git gitCommand) syncObservation {
	var o syncObservation
	data, _ := os.ReadFile(gitStatePath(dir, git, "workdeck-observation.json"))
	if json.Unmarshal(data, &o) != nil {
		return syncObservation{}
	}
	t, err := upstreamTarget(git)
	if err != nil || o.Target != t.token("") {
		return syncObservation{}
	}
	return o
}

func noteConnection(dir string, git gitCommand, err error) {
	p := gitStatePath(dir, git, "workdeck-observation.json")
	if p == "" {
		return
	}
	t, te := upstreamTarget(git)
	if te != nil {
		return
	}
	o := observation(dir, git)
	o.Target = t.token("")
	o.CheckFailed = err != nil
	if err == nil {
		o.LastChecked = time.Now().UTC().Format(time.RFC3339)
	}
	b, _ := json.Marshal(o)
	_ = atomicWrite(filepath.Dir(p), filepath.Base(p), b)
}

type syncPreview struct {
	Preview string `json:"preview"`
	Token   string `json:"token"`
}

func previewSync(dir string, git gitCommand) (syncPreview, error) {
	// Include both the index and worktree contents, including untracked files.
	status, err := git("status", "--short", "--branch", "-uall")
	if err != nil {
		return syncPreview{}, err
	}
	head, _ := git("rev-parse", "--verify", "HEAD")
	log, _ := git("log", "--oneline", "--name-status", "@{u}..HEAD")
	target, _ := upstreamTarget(git)
	index, err := git("ls-files", "-s", "-z")
	if err != nil {
		return syncPreview{}, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00", target.token(head), status, index)
	paths, err := git("ls-files", "--modified", "--others", "--exclude-standard", "-z")
	if err != nil {
		return syncPreview{}, err
	}
	for _, p := range strings.Split(paths, "\x00") {
		if !syncDataPath(p) {
			continue
		}
		path := filepath.Join(dir, p)
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !fi.Mode().IsRegular() {
			return syncPreview{}, fmt.Errorf("请检查非普通文件 %q", p)
		}
		fmt.Fprintf(h, "%s\x00%d\x00", p, fi.Size())
		f, err := os.Open(path)
		if err != nil {
			return syncPreview{}, err
		}
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return syncPreview{}, err
		}
	}
	return syncPreview{strings.TrimSpace(status + "\n" + log), fmt.Sprintf("%x", h.Sum(nil))}, nil
}

func sendAuthorized(dir string, git gitCommand, sha, ticket string) (any, error) {
	head, err := git("rev-parse", "--verify", "HEAD")
	if err != nil || head != sha {
		return nil, errors.New("HEAD 与授权提交不同，请运行 sync preview")
	}
	t, err := upstreamTarget(git)
	if err != nil || ticket != t.token(sha) {
		return nil, errors.New("授权目标已变化，请运行 sync preview")
	}
	counts, err := git("rev-list", "--left-right", "--count", "HEAD...@{u}")
	if err != nil || strings.Join(strings.Fields(counts), " ") != "1 0" {
		return nil, errors.New("仅允许一个待推提交，请运行 sync preview")
	}
	paths, err := git("diff", "--no-renames", "--name-only", "-z", t.base, sha)
	if err != nil || paths == "" {
		return nil, errors.New("无法核对授权文件")
	}
	policy, err := readPolicy(dir)
	if err != nil {
		return nil, err
	}
	for _, path := range strings.Split(strings.TrimSuffix(paths, "\x00"), "\x00") {
		if !policy.allows(path) {
			return nil, fmt.Errorf("拒绝自动推送非协议文件 %q", path)
		}
	}
	if err := validateSyncTree(git, sha); err != nil {
		return nil, err
	}
	if _, _, cooling := activeSyncCooldown(dir); cooling {
		return nil, errors.New("限流冷却中，仍待推送")
	}
	if dirty, err := countGitDirty(git); err != nil || dirty != 0 {
		return nil, errors.New("工作区还有草稿，请运行 sync preview")
	}
	if err := t.send(git, sha, sha); err != nil {
		noteConnection(dir, git, err)
		return nil, err
	}
	noteConnection(dir, git, nil)
	clearSyncPushFailuresOnSuccess(dir, t.branch)
	return map[string]any{"pushed": true, "commit": sha}, nil
}

func validateSyncTree(git gitCommand, sha string) error {
	rows, err := git("ls-tree", "-rlz", sha, "--", "attachments")
	if err != nil {
		return err
	}
	for _, row := range strings.Split(rows, "\x00") {
		if row == "" {
			continue
		}
		meta, path, _ := strings.Cut(row, "\t")
		var mode, kind, oid string
		var size int64
		_, err := fmt.Sscan(meta, &mode, &kind, &oid, &size)
		if err != nil || kind != "blob" || !strings.HasPrefix(mode, "100") || size >= maxSyncAttachmentBytes || syncSkipVideoExts[strings.ToLower(filepath.Ext(path))] {
			return fmt.Errorf("请先处理附件 %q，须为小于 1 MiB 的普通非视频文件", path)
		}
	}
	return nil
}
