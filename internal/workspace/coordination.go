package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// A committed policy can restrict automatic data paths, never expand them.
// A PR-only workspace produces a local proposal ref, never a direct claim push.
type workspacePolicy struct {
	Data          []string `json:"data"`
	ClaimPR       bool     `json:"claim_pr"`
	SchedulerHost string   `json:"scheduler_host"`
}

func readPolicy(dir string) (workspacePolicy, error) {
	var p workspacePolicy
	path := filepath.Join(dir, ".github", "workdeck.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return workspacePolicy{Data: syncDataPaths}, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil || len(p.Data) == 0 {
		return p, errors.New("工作区 .github/workdeck.json 配置无效")
	}
	return p, nil
}

func (p workspacePolicy) allows(path string) bool {
	root, _, _ := strings.Cut(path, "/")
	for _, allowed := range p.Data {
		if allowed == root {
			return syncDataPath(path)
		}
	}
	return false
}

type PendingClaim struct {
	RecordID    string `json:"record_id,omitempty"`
	Status      string `json:"status"`
	Confirmed   bool   `json:"confirmed"`
	Message     string `json:"message"`
	RequestID   string `json:"request_id,omitempty"`
	ProposalRef string `json:"proposal_ref,omitempty"`
}

type confirmedClaim struct {
	Record
	Confirmed bool   `json:"confirmed"`
	Host      string `json:"claim_host"`
	RequestID string `json:"request_id"`
	Commit    string `json:"commit"`
}

func hasGitStore(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return !os.IsNotExist(err)
}

func coordinate(dir string, in Input) (any, error) {
	in.Actor = strings.TrimSpace(in.Actor)
	schedule := in.Action == "schedule.tick" || in.Action == "schedule.run"
	if !hasGitStore(dir) {
		if in.RequestID != "" {
			return nil, errors.New("缺少共享工作区，无法核对领取回执")
		}
		if in.Action == "schedule.tick" && in.WithSync && !in.DryRun {
			return TickReport{SyncError: "未配置独立 Git 工作区，未派发"}, nil
		}
		return withStore(dir, func(s *Store) (any, error) { return s.run(in) })
	}
	in.shared = true
	if in.Action == "poll" {
		in.Now = ""
	}
	policy, err := readPolicy(dir)
	if err != nil {
		return nil, err
	}
	in.schedulerHost = policy.SchedulerHost
	if in.DryRun && in.Action == "schedule.tick" {
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.run(in) })
	}
	var request, proposal string
	pending := func(err error) (any, error) {
		if in.Action == "schedule.tick" {
			return TickReport{Host: in.HostTag, SyncError: err.Error(), Created: []Record{}}, nil
		}
		if schedule {
			return nil, err
		}
		return PendingClaim{RecordID: in.ID, Status: "pending_claim", Message: err.Error(), RequestID: request, ProposalRef: proposal}, nil
	}
	if in.Action == "schedule.tick" {
		if !in.WithSync {
			return pending(errors.New("共享派发须指定 --host 和 --with-sync，或仅 --dry-run 预览"))
		}
		if _, err := gitSyncAutoPullTwoPhase(dir); err != nil {
			return pending(err)
		}
	}
	return withStore(dir, func(s *Store) (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		git := newGitRunner(ctx, dir)
		if err := verifyGitRepoRoot(dir, git); err != nil {
			return pending(err)
		}
		if in.Action == "poll" {
			if in.Actor == "" || strings.EqualFold(in.Actor, "coordinator") || strings.EqualFold(in.Actor, "human") || len([]rune(in.Actor)) > 80 {
				return nil, errors.New("请指定独立执行者名称 --actor")
			}
			if err := recordAgentPoll(dir, in.Actor, now()); err != nil {
				return nil, err
			}
			for _, r := range s.Records {
				if r.State == "doing" && r.Owner == in.Actor {
					return pollResult{Status: "busy"}, nil
				}
			}
			if q := s.queue(in); len(q) > 0 {
				in.ID = q[0].ID
			} else {
				return pollResult{Status: "idle"}, nil
			}
		}
		t, err := upstreamTarget(git)
		if err != nil {
			return pending(err)
		}
		if err = cleanSharedBase(git, t); err != nil {
			return pending(err)
		}
		// A feature branch cannot establish ownership, even if it has an upstream.
		defaultRef, err := git("ls-remote", "--symref", t.remote, "HEAD")
		if err != nil || !strings.HasPrefix(defaultRef, "ref: "+t.ref+"\tHEAD\n") {
			noteConnection(dir, git, errors.New("未确认"))
			return pending(errors.New("无法确认共享默认分支，请联网并切回跟踪该分支的工作区"))
		}
		if err = t.verify(git, t.base); err != nil {
			noteConnection(dir, git, err)
			return pending(err)
		}
		noteConnection(dir, git, nil)
		policy, err := readPolicy(dir)
		if err != nil {
			return nil, err
		}
		in.schedulerHost = policy.SchedulerHost
		host := strings.TrimSpace(in.HostTag)
		if !schedule {
			r := s.Records[in.ID]
			if in.Action == "todo.claim" && r.Owner != "" && in.RequestID == "" {
				return pending(errors.New("待办已被领取，请确认原主机停止后再交接"))
			}
			instance, err := cloneIdentity(dir, git)
			if err != nil {
				return pending(err)
			}
			if host == "" {
				host = instance
			}
			if len(host) > 80 || strings.ContainsAny(host, "\r\n") {
				return nil, errors.New("主机标签无效")
			}
			key := func(rev int) string {
				return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d", instance, host, in.Actor, in.ID, rev))))[:24]
			}
			if in.RequestID != "" {
				request = key(r.Revision - 1)
				if in.Action != "poll" && request == in.RequestID && r.Owner == in.Actor && len(r.History) > 0 {
					last := r.History[len(r.History)-1]
					if last.Action == in.Action && last.Actor == in.Actor && strings.Contains(last.Note, "request="+request+" ") {
						r.Upstream = s.upstreamContext(r)
						return confirmedClaim{r, true, host, request, t.base}, nil
					}
				}
				return pending(errors.New("尚未核对到当前主机、领取人和修订的确认记录，请回读共享分支"))
			}
			request = key(r.Revision)
			in.claimReceipt = fmt.Sprintf("host=%s request=%s base_revision=%d", host, request, r.Revision)
		}
		// Existing domain actions write to a disposable store. No unconfirmed
		// owner, instance, journal or index entry is ever shown in the live store.
		temp, err := os.MkdirTemp("", "workdeck-transaction-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(temp)
		draft := *s
		draft.Dir = temp
		for _, sub := range allStoreSubdirs {
			if err := os.Mkdir(filepath.Join(temp, sub), 0700); err != nil {
				return nil, err
			}
		}
		result, err := draft.run(in)
		if err != nil {
			return nil, err
		}
		if r, ok := result.(pollResult); ok && r.Status != "claimed" {
			return result, nil
		}
		if r, ok := result.(TickReport); ok && r.Triggered == 0 {
			return r, nil
		}
		sha, err := buildProposal(ctx, dir, temp, git, t, in, policy)
		if err != nil {
			return pending(err)
		}
		if err = cleanSharedBase(git, t); err != nil {
			return pending(err)
		}
		if !schedule && policy.ClaimPR {
			proposal = "refs/workdeck/claims/" + request
			if _, err = git("update-ref", proposal, sha); err != nil {
				return pending(err)
			}
			return pending(errors.New("领取提案仅保存在本机，需通过 PR 合入并回读后才可开工"))
		}
		if err := requireIsolatedPrePush(dir, git); err != nil {
			return pending(err)
		}
		if err = t.send(git, sha, t.base); err != nil {
			noteConnection(dir, git, err)
			return pending(err)
		}
		noteConnection(dir, git, nil)
		if err = cleanSharedBase(git, t); err != nil {
			return pending(err)
		}
		if _, err = git("merge", "--ff-only", sha); err != nil {
			return pending(err)
		}
		if head, e := git("rev-parse", "HEAD"); e != nil || head != sha {
			return pending(errors.New("共享分支已更新，须重新回读"))
		}
		switch v := result.(type) {
		case TickReport:
			v.Sync = map[string]any{"pushed": true, "commit": sha}
			return v, nil
		case pollResult:
			v.Confirmed = true
			v.RequestID = request
			v.Host = host
			v.Commit = sha
			return v, nil
		case Record:
			if !schedule {
				return confirmedClaim{v, true, host, request, sha}, nil
			}
		}
		return result, nil
	})
}

func cloneIdentity(dir string, git gitCommand) (string, error) {
	path := gitStatePath(dir, git, "workdeck-instance")
	if path == "" {
		return "", errors.New("无法确认本机身份")
	}
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		return string(data), nil
	}
	instance := id("host")
	return instance, atomicWrite(filepath.Dir(path), filepath.Base(path), []byte(instance))
}

func cleanSharedBase(git gitCommand, t syncTarget) error {
	head, err := git("rev-parse", "HEAD")
	branch, e := git("symbolic-ref", "--short", "HEAD")
	if err != nil || e != nil || head != t.base || branch != t.branch {
		return errors.New("当前分支与上游不一致，请先核对待推和待拉提交")
	}
	if dirty, err := countGitDirty(git); err != nil || dirty != 0 {
		return errors.New("工作区有本地修改或状态未知，请先检查 sync preview")
	}
	return nil
}

func buildProposal(ctx context.Context, dir, temp string, git gitCommand, t syncTarget, in Input, policy workspacePolicy) (string, error) {
	index := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(temp, "index"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("创建共享提案失败 %s: %w", args[0], err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := index("read-tree", t.base); err != nil {
		return "", err
	}
	paths, err := filepath.Glob(filepath.Join(temp, "*", "*.md"))
	if err != nil || len(paths) == 0 {
		return "", errors.New("缺少可提交的协议记录")
	}
	for _, path := range paths {
		rel, err := filepath.Rel(temp, path)
		if err != nil || !policy.allows(rel) {
			return "", errors.New("提案范围无效")
		}
		oid, err := git("hash-object", "-w", "--no-filters", "--", path)
		if err != nil {
			return "", err
		}
		if _, err = index("update-index", "--add", "--cacheinfo", "100644", oid, rel); err != nil {
			return "", err
		}
	}
	tree, err := index("write-tree")
	if err != nil {
		return "", err
	}
	if err = validateSyncTree(git, tree); err != nil {
		return "", err
	}
	return git("commit-tree", tree, "-p", t.base, "-m", strings.TrimSpace("workdeck: "+in.Action+" "+in.ID+" "+in.claimReceipt))
}
