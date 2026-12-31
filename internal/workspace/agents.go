package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	workdeck "workdeck.local/workdeck"
)

var roles = []string{"workspace-coordinator", "workspace-worker", "workspace-memory", "workspace-onboarding"}

func skillText(name string) (string, error) {
	if !slices.Contains(roles, name) {
		return "", errors.New("未知 Skill")
	}
	data, err := workdeck.Skills.ReadFile("skills/" + name + "/SKILL.md")
	return string(data), err
}

// User-facing commands use the installed CLI when available. Standalone Mac
// installs can still hand off the bundled executable to a local worker.
func commandName() (string, error) {
	if _, err := exec.LookPath("workdeck"); err == nil {
		return "workdeck", nil
	}
	return os.Executable()
}

func shellArg(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func pollPrompt(dir, root, actor string) (string, error) {
	if strings.TrimSpace(actor) == "" {
		return "", errors.New("请指定执行者名称")
	}
	cli, err := commandName()
	if err != nil {
		return "", err
	}
	if cli != "workdeck" {
		cli = shellArg(cli)
	}
	return fmt.Sprintf("每次触发时运行以下命令：\n%s --dir %s poll --actor %s\n\nidle 或 busy 时结束。claimed 时运行 %s skills.show --title workspace-worker，在 %s 内按该协议处理返回的任务。", cli, shellArg(dir), shellArg(actor), cli, root), nil
}

type SkillState struct {
	Name         string `json:"name"`
	Scope        string `json:"scope"`
	Path         string `json:"path,omitempty"`
	Matches      bool   `json:"matches"`
	CanUninstall bool   `json:"can_uninstall,omitempty"`
}

func skillStatus(dir string) []SkillState {
	return skillStatusWithRoot(dir, dir)
}

func skillStatusWithRoot(dir, root string) []SkillState {
	home, _ := os.UserHomeDir()
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	type location struct {
		base, scope  string
		canUninstall bool
	}
	seenBase := map[string]bool{}
	locations := []location{}
	addLoc := func(base, scope string, canUninstall bool) {
		clean := filepath.Clean(base)
		if clean == "" || seenBase[clean] {
			return
		}
		seenBase[clean] = true
		locations = append(locations, location{clean, scope, canUninstall})
	}
	addLoc(filepath.Join(dir, ".agents/skills"), "当前工作区", true)
	if root != "" && filepath.Clean(root) != filepath.Clean(dir) {
		addLoc(filepath.Join(root, ".agents/skills"), "工作区根目录", true)
	}
	// Repository-scoped discovery follows the active checkout, including worktrees.
	if out, e := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output(); e == nil {
		top := filepath.Clean(strings.TrimSpace(string(out)))
		real, e := filepath.EvalSymlinks(dir)
		if e == nil {
			rel, _ := filepath.Rel(top, real)
			if filepath.IsLocal(rel) && rel != "." {
				for cur := filepath.Dir(real); ; cur = filepath.Dir(cur) {
					addLoc(filepath.Join(cur, ".agents/skills"), "上级项目", false)
					if cur == top || filepath.Dir(cur) == cur {
						break
					}
				}
			}
		}
	}
	addLoc(filepath.Join(home, ".agents/skills"), "用户目录", false)
	addLoc(filepath.Join(codexHome, "skills"), "Codex 用户目录", false)
	addLoc("/etc/codex/skills", "系统目录", false)
	out := []SkillState{}
	for _, name := range roles {
		bundled, _ := workdeck.Skills.ReadFile("skills/" + name + "/SKILL.md")
		info := SkillState{Name: name}
		for _, loc := range locations {
			path := filepath.Join(loc.base, name, "SKILL.md")
			if e := validateLocation(path); e != nil {
				continue
			}
			b, e := os.ReadFile(path)
			if e == nil {
				info.Scope = loc.scope
				info.Path = path
				info.Matches = bytes.Equal(b, bundled)
				info.CanUninstall = loc.canUninstall
				break
			}
		}
		out = append(out, info)
	}
	return out
}

func installSkill(dir, name string) (any, error) {
	return installSkillWithOptions(dir, dir, name, "data", false)
}

func installSkillWithOptions(dir, root, name, scope string, force bool) (any, error) {
	if !slices.Contains(roles, name) {
		return nil, errors.New("未知 Skill")
	}
	targetRoot := dir
	if scope == "root" && strings.TrimSpace(root) != "" {
		targetRoot = root
	}
	return withStore(dir, func(s *Store) (any, error) {
		base := targetRoot
		for _, piece := range []string{".agents", "skills", name} {
			base = filepath.Join(base, piece)
			st, e := os.Lstat(base)
			if os.IsNotExist(e) {
				if e = os.Mkdir(base, 0700); e != nil {
					return nil, e
				}
			} else if e != nil || !st.IsDir() {
				if force && st != nil && st.Mode()&os.ModeSymlink != 0 && piece == name {
					if e = os.Remove(base); e != nil {
						return nil, e
					}
					if e = os.Mkdir(base, 0700); e != nil {
						return nil, e
					}
				} else {
					return nil, errors.New("安装目录无效")
				}
			}
		}
		target := filepath.Join(base, "SKILL.md")
		b, _ := workdeck.Skills.ReadFile("skills/" + name + "/SKILL.md")
		temp, e := os.CreateTemp(base, ".skill-")
		if e != nil {
			return nil, e
		}
		defer os.Remove(temp.Name())
		if _, e = temp.Write(b); e == nil {
			e = temp.Sync()
		}
		ce := temp.Close()
		if e != nil {
			return nil, e
		}
		if ce != nil {
			return nil, ce
		}
		if force {
			if st, se := os.Lstat(target); se == nil && !st.Mode().IsRegular() {
				return nil, errors.New("目标不是常规文件，无法覆盖更新")
			}
			if e = os.Rename(temp.Name(), target); e != nil {
				return nil, e
			}
			return skillStatusWithRoot(dir, root), nil
		}
		// Publish a fully written file without replacing an existing skill.
		if e = os.Link(temp.Name(), target); e != nil {
			if os.IsExist(e) {
				if st, se := os.Lstat(target); se == nil && st.Mode().IsRegular() {
					if old, re := os.ReadFile(target); re == nil && bytes.Equal(old, b) {
						return skillStatusWithRoot(dir, root), nil
					}
				}
			}
			return nil, errors.New("目标已存在或不可写，请核对已有 Skill")
		}
		return skillStatusWithRoot(dir, root), nil
	})
}

func uninstallSkill(dir, root, name string) (any, error) {
	if !slices.Contains(roles, name) {
		return nil, errors.New("未知 Skill")
	}
	return withStore(dir, func(_ *Store) (any, error) {
		targets := []string{dir}
		if strings.TrimSpace(root) != "" && filepath.Clean(root) != filepath.Clean(dir) {
			targets = append(targets, root)
		}
		removed := false
		for _, base := range targets {
			skillDir := filepath.Join(base, ".agents", "skills", name)
			st, err := os.Lstat(skillDir)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if st.Mode()&os.ModeSymlink != 0 {
				if err := os.Remove(skillDir); err != nil {
					return nil, err
				}
				removed = true
				continue
			}
			if !st.IsDir() {
				return nil, errors.New("卸载目标不是有效 Skill 目录")
			}
			skillFile := filepath.Join(skillDir, "SKILL.md")
			if fst, ferr := os.Lstat(skillFile); ferr == nil {
				if !fst.Mode().IsRegular() && fst.Mode()&os.ModeSymlink == 0 {
					return nil, errors.New("SKILL.md 不是常规文件，拒绝卸载")
				}
				if err := os.Remove(skillFile); err != nil {
					return nil, err
				}
				removed = true
			}
			_ = os.Remove(skillDir) // Remove directory only when empty.
		}
		if !removed {
			return nil, errors.New("当前工作区或根目录未安装该 Skill（用户/系统目录需手动清理）")
		}
		return skillStatusWithRoot(dir, root), nil
	})
}

var threadID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
var chatID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type Handoff struct {
	Host       string `json:"host,omitempty"`
	URL        string `json:"url"`
	Prompt     string `json:"prompt"`
	Copy       bool   `json:"copy"`
	Command    string `json:"command,omitempty"`
	SessionRef string `json:"session_ref,omitempty"`
	Resumed    bool   `json:"resumed,omitempty"`
}

func hostFromURL(raw, fallbackActor string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return inferHost(fallbackActor)
	}
	if u.Scheme == "codex" {
		return "codex"
	}
	if u.Scheme == "cursor" {
		return "cursor"
	}
	switch u.Host {
	case "cursor.com":
		return "cursor"
	case "claude.ai":
		return "claude"
	case "gemini.google.com":
		return "gemini"
	case "chatgpt.com":
		return "chatgpt"
	default:
		return inferHost(fallbackActor)
	}
}

func resolveSessionRef(raw, fallbackActor string) (host, targetURL string, ok bool) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return "", "", false
	}
	if allowedConversation(ref) {
		return hostFromURL(ref, fallbackActor), ref, true
	}
	prefix, tail, hasColon := strings.Cut(ref, ":")
	if !hasColon || strings.TrimSpace(tail) == "" {
		return "", "", false
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	t := strings.TrimSpace(tail)
	switch p {
	case "codex":
		if threadID.MatchString(t) {
			return "codex", (&url.URL{Scheme: "codex", Host: "threads", Path: "/" + t}).String(), true
		}
	case "cursor":
		if chatID.MatchString(t) {
			return "cursor", (&url.URL{Scheme: "https", Host: "cursor.com", Path: "/agents/" + t}).String(), true
		}
	case "claude":
		if chatID.MatchString(t) {
			return "claude", (&url.URL{Scheme: "https", Host: "claude.ai", Path: "/chat/" + t}).String(), true
		}
	case "chatgpt", "gpt":
		if chatID.MatchString(t) {
			return "chatgpt", (&url.URL{Scheme: "https", Host: "chatgpt.com", Path: "/c/" + t}).String(), true
		}
	case "gemini":
		if chatID.MatchString(t) {
			return "gemini", (&url.URL{Scheme: "https", Host: "gemini.google.com", Path: "/app/" + t}).String(), true
		}
	}
	return "", "", false
}

// inferHost maps an actor name to its canonical conversation host when no
// explicit host (in.State) is supplied.
func inferHost(actor string) string {
	lower := strings.ToLower(strings.TrimSpace(actor))
	switch {
	case strings.Contains(lower, "cursor"):
		return "cursor"
	case strings.Contains(lower, "claude"):
		return "claude"
	case strings.Contains(lower, "gemini"):
		return "gemini"
	case strings.Contains(lower, "chatgpt") || strings.Contains(lower, "gpt"):
		return "chatgpt"
	case strings.Contains(lower, "orca"):
		return "orca"
	case strings.Contains(lower, "t3code") || strings.Contains(lower, "t3-code") || strings.Contains(lower, "t3 code"):
		return "t3code"
	default:
		return "codex"
	}
}

const maxCursorDeeplinkLen = 9500

func handoff(dir, root string, in Input) (Handoff, error) {
	actor := strings.TrimSpace(in.Actor)
	if actor == "" {
		actor = "coordinator"
	}
	exe, e := commandName()
	if e != nil {
		return Handoff{}, e
	}
	role := "执行 Agent " + actor
	skill := roles[1]
	if actor == "coordinator" {
		role = "主 Agent，负责整理想法与待办"
		skill = roles[0]
	}
	context := ""
	var rec Record
	var hasRec bool
	if in.ID != "" {
		v, e := withStore(dir, func(s *Store) (any, error) {
			r, ok := s.Records[in.ID]
			if !ok {
				return nil, errors.New("找不到关联记录")
			}
			if folder(r.ID) == "tasks" {
				r.Upstream = s.upstreamContext(r)
			}
			return r, nil
		})
		if e != nil {
			return Handoff{}, e
		}
		rec = v.(Record)
		hasRec = true
		context = fmt.Sprintf("\n当前事项 %s · %s\n%s", rec.ID, rec.Title, rec.Body)
		if len(rec.Checks) > 0 {
			var lines []string
			for _, c := range rec.Checks {
				mark := " "
				if c.Done {
					mark = "x"
				}
				lines = append(lines, "- ["+mark+"] "+c.Text)
			}
			context += "\n验收清单：\n" + strings.Join(lines, "\n")
		}
		if len(rec.Upstream) > 0 {
			var ups []string
			for _, u := range rec.Upstream {
				ups = append(ups, fmt.Sprintf("- %s (%s): %s", u.ID, u.Title, singleLine(u.Report)))
			}
			context += "\n上游交付摘要：\n" + strings.Join(ups, "\n")
		}
	}
	note := strings.TrimSpace(in.Note)
	if note != "" {
		context += "\n" + note
	}
	cwd := dir
	if dir == filepath.Join(root, ".workdeck") {
		cwd = root
	}
	rawState := strings.ToLower(strings.TrimSpace(in.State))
	if hasRec && rec.SessionRef != "" && (rawState == "" || rawState == "session") {
		if refHost, refURL, ok := resolveSessionRef(rec.SessionRef, actor); ok {
			trimmedContext := strings.TrimSpace(context)
			return Handoff{
				Host:       refHost,
				URL:        refURL,
				Prompt:     trimmedContext,
				Copy:       trimmedContext != "",
				SessionRef: rec.SessionRef,
				Resumed:    true,
			}, nil
		}
	}
	host := rawState
	if host == "" || host == "session" {
		host = inferHost(actor)
	}
	in.State = host
	prompt := fmt.Sprintf("你是 WorkDeck 的%s。使用 %s 工作协议。工作目录 %q，工作数据目录 %q，CLI 为 %q。调用 CLI 时用 --dir 指向该数据目录。可用 CLI 的 brief 和 show 查看已有工作。用该 CLI 的 skills.show --title %s 阅读角色说明，再与我讨论。%s", role, skill, cwd, dir, exe, skill, context)
	if in.State == "orca" {
		branchSlug := "workdeck-task"
		if hasRec {
			branchSlug = "workdeck/" + strings.ToLower(rec.ID)
		}
		orcaPrompt := fmt.Sprintf("通过 WorkDeck MCP/CLI 认领并在独立 git worktree（分支 %s）中完成以下事项，完成后回写验证证据与体验步骤。数据目录：%s；CLI：%s。%s", branchSlug, dir, exe, context)
		cmd := fmt.Sprintf("orca new --cwd %s --branch %s --prompt %s", shellArg(cwd), shellArg(branchSlug), shellArg(orcaPrompt))
		return Handoff{Host: "orca", URL: "orca://", Prompt: orcaPrompt, Copy: true, Command: cmd}, nil
	}
	if in.State == "t3code" {
		t3Prompt := fmt.Sprintf("请在 T3 Code 独立 git worktree 线程中通过 WorkDeck MCP（workdeck mcp）处理以下事项，完成后勾选验收清单并调用 workdeck report 交付。工作目录：%s；数据目录：%s。%s", cwd, dir, context)
		cmd := fmt.Sprintf("t3code --cwd %s", shellArg(cwd))
		return Handoff{Host: "t3code", URL: "t3code://", Prompt: t3Prompt, Copy: true, Command: cmd}, nil
	}
	if in.State == "cursor" {
		q := strings.ReplaceAll(url.Values{"text": {prompt}}.Encode(), "+", "%20")
		deeplink := "cursor://anysphere.cursor-deeplink/prompt?" + q
		if len(deeplink) > maxCursorDeeplinkLen {
			deeplink = ""
		}
		return Handoff{Host: "cursor", URL: deeplink, Prompt: prompt, Copy: true, Command: fmt.Sprintf("open -a Cursor %s", shellArg(cwd))}, nil
	}
	if in.State == "linked" {
		v, e := withStore(dir, func(s *Store) (any, error) {
			for _, r := range s.Records {
				if r.State == "agent" && strings.EqualFold(r.Title, actor) && allowedConversation(r.URL) {
					return r.URL, nil
				}
			}
			return nil, errors.New("尚未关联对话")
		})
		if e != nil {
			return Handoff{}, e
		}
		return Handoff{Host: "linked", URL: v.(string), Prompt: strings.TrimSpace(context), Copy: strings.TrimSpace(context) != ""}, nil
	}
	if in.State == "claude" || in.State == "gemini" || in.State == "chatgpt" {
		site := map[string]string{"claude": "https://claude.ai/new", "gemini": "https://gemini.google.com/app", "chatgpt": "https://chatgpt.com/"}[in.State]
		p := "你是 WorkDeck 的" + role + "。请和我讨论以下事项。" + context
		if strings.HasPrefix(in.ID, "IDEA-") && actor == "coordinator" {
			v, e := withStore(dir, func(s *Store) (any, error) { return s.run(Input{Action: "inbox.prompt", ID: in.ID}) })
			if e != nil {
				return Handoff{}, e
			}
			p = v.(string) + "\n" + note
		}
		return Handoff{Host: in.State, URL: site, Prompt: p, Copy: true}, nil
	}
	if in.State != "codex" {
		return Handoff{}, errors.New("未知对话宿主")
	}
	q := url.Values{"path": {cwd}, "prompt": {prompt}}
	return Handoff{Host: "codex", URL: "codex://threads/new?" + q.Encode(), Prompt: prompt, Copy: false}, nil
}
func openHandoff(dir, root string, in Input) (any, error) {
	h, e := handoff(dir, root, in)
	if e != nil {
		return nil, e
	}
	if in.Action == "agent.draft" {
		return h, nil
	}
	if h.Copy {
		clipText := h.Prompt
		if h.Host == "orca" && h.Command != "" {
			clipText = h.Command
		}
		cmd := exec.Command("/usr/bin/pbcopy")
		cmd.Stdin = strings.NewReader(clipText)
		if e = cmd.Run(); e != nil {
			return nil, errors.New("无法复制对话上下文")
		}
	}
	if h.Host == "orca" || h.Host == "t3code" {
		appName := "Orca"
		if h.Host == "t3code" {
			appName = "T3 Code"
		}
		opened := exec.Command("/usr/bin/open", "-a", appName).Run() == nil
		return map[string]any{"opened": opened, "copied": h.Copy, "host": h.Host, "command": h.Command, "prompt": h.Prompt}, nil
	}
	if h.Host == "cursor" && !h.Resumed {
		cwd := dir
		if dir == filepath.Join(root, ".workdeck") {
			cwd = root
		}
		opened := false
		if h.URL != "" {
			opened = exec.Command("/usr/bin/open", h.URL).Run() == nil
		}
		if !opened {
			opened = exec.Command("/usr/bin/open", "-a", "Cursor", cwd).Run() == nil
		}
		if !opened {
			return nil, errors.New("无法打开 Cursor，请确认已安装 Cursor 桌面端")
		}
		res := map[string]any{"opened": true, "copied": h.Copy, "host": h.Host}
		if h.SessionRef != "" {
			res["session_ref"] = h.SessionRef
		}
		return res, nil
	}
	if e = exec.Command("/usr/bin/open", h.URL).Run(); e != nil {
		return nil, errors.New("无法打开所选宿主，请选择其他对话入口")
	}
	res := map[string]any{"opened": true, "copied": h.Copy, "host": h.Host, "resumed": h.Resumed}
	if h.SessionRef != "" {
		res["session_ref"] = h.SessionRef
	}
	return res, nil
}

func allowedConversation(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	tail := strings.Trim(u.Path, "/")
	if tail == "" {
		return false
	}
	if u.Scheme == "codex" && u.Host == "threads" {
		return threadID.MatchString(tail)
	}
	if u.Scheme != "https" {
		return false
	}
	prefix, ok := map[string]string{"chatgpt.com": "c/", "claude.ai": "chat/", "gemini.google.com": "app/", "cursor.com": "agents/"}[u.Host]
	return ok && strings.HasPrefix(tail, prefix) && chatID.MatchString(strings.TrimPrefix(tail, prefix))
}

func (s *Store) bindAgent(in Input) (any, error) {
	label := strings.TrimSpace(in.Actor)
	if label == "" || len([]rune(label)) > 80 {
		return nil, errors.New("请输入 Agent 名称")
	}
	target := strings.TrimSpace(in.Path)
	if target != "" && !allowedConversation(target) {
		return nil, errors.New("请输入 Cursor、Codex、ChatGPT、Claude 或 Gemini 的具体对话链接")
	}
	r := s.agentCard(label)
	if in.Revision != r.Revision {
		return nil, errors.New("Agent 信息已变更，请重新打开")
	}
	r.URL = target
	r.log("human", "bind", "")
	return r, s.save(r)
}

func (s *Store) agentCard(name string) Record {
	for _, r := range s.Records {
		if r.State == "agent" && strings.EqualFold(r.Title, name) {
			return r
		}
	}
	return Record{ID: id("AGENT"), State: "agent", Title: name, Body: name}
}

// A repeated timer tick must never start a second run for an existing owner.
type pollResult struct {
	Status    string  `json:"status"`
	Task      *Record `json:"task,omitempty"`
	Confirmed bool    `json:"confirmed,omitempty"`
	RequestID string  `json:"request_id,omitempty"`
	Host      string  `json:"claim_host,omitempty"`
	Commit    string  `json:"commit,omitempty"`
}

func (s *Store) poll(in Input) (any, error) {
	if in.Actor == "" || len([]rune(in.Actor)) > 80 || strings.EqualFold(in.Actor, "coordinator") || strings.EqualFold(in.Actor, "human") {
		return nil, errors.New("请指定独立执行者名称 --actor")
	}
	card := s.agentCard(in.Actor)
	if card.Title != in.Actor {
		return nil, fmt.Errorf("请使用已登记的名称 %q", card.Title)
	}
	pollTS := now()
	if err := recordAgentPoll(s.Dir, card.Title, pollTS); err != nil {
		return nil, err
	}
	var batch []Record
	if card.Created == "" {
		card.Created = pollTS
		card.Updated = pollTS
		card.Revision++
		batch = append(batch, card)
	}
	result := pollResult{Status: "idle"}
	for _, r := range s.Records {
		if r.State == "doing" && r.Owner == in.Actor {
			result.Status = "busy"
			break
		}
	}
	if result.Status == "idle" {
		if q := s.queue(in); len(q) > 0 {
			r := q[0]
			r.take(in.Actor)
			r.log(in.Actor, "claim", in.claimReceipt)
			batch = append(batch, r)
			r.Upstream = s.upstreamContext(r)
			result.Status, result.Task = "claimed", &r
		}
	}
	if len(batch) == 0 {
		return result, nil
	}
	return result, s.save(batch...)
}
