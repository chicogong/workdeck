package workspace

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

type Check struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}
type Event struct {
	At     string `json:"at" yaml:"at"`
	Actor  string `json:"actor" yaml:"actor"`
	Action string `json:"action" yaml:"action"`
	Note   string `json:"note,omitempty" yaml:"note,omitempty"`
}
type Comment struct {
	ID    string `json:"id" yaml:"id"`
	At    string `json:"at" yaml:"at"`
	Actor string `json:"actor" yaml:"actor"`
	State string `json:"state,omitempty" yaml:"state,omitempty"`
	Kind  string `json:"kind,omitempty" yaml:"kind,omitempty"`
	Body  string `json:"body" yaml:"body"`
}

// ScheduleFields groups recurring-schedule and generated-instance metadata embedded into Record.
type ScheduleFields struct {
	ScheduleMode     string `json:"schedule_mode,omitempty" yaml:"schedule_mode,omitempty"`
	ScheduleSpec     string `json:"schedule_spec,omitempty" yaml:"schedule_spec,omitempty"`
	Timezone         string `json:"timezone,omitempty" yaml:"timezone,omitempty"`
	MissPolicy       string `json:"miss_policy,omitempty" yaml:"miss_policy,omitempty"`
	ScheduleTarget   string `json:"schedule_target,omitempty" yaml:"schedule_target,omitempty"`
	DispatchMode     string `json:"dispatch_mode,omitempty" yaml:"dispatch_mode,omitempty"`
	HostTag          string `json:"host_tag,omitempty" yaml:"host_tag,omitempty"`
	AutoReady        bool   `json:"auto_ready,omitempty" yaml:"auto_ready,omitempty"`
	ActiveInstanceID string `json:"active_instance_id,omitempty" yaml:"active_instance_id,omitempty"`
	LastRunAt        string `json:"last_run_at,omitempty" yaml:"last_run_at,omitempty"`
	LastPeriodKey    string `json:"last_period_key,omitempty" yaml:"last_period_key,omitempty"`
	NextRunAt        string `json:"next_run_at,omitempty" yaml:"next_run_at,omitempty"`
	ScheduleID       string `json:"schedule_id,omitempty" yaml:"schedule_id,omitempty"`
	PeriodKey        string `json:"period_key,omitempty" yaml:"period_key,omitempty"`
}

// NoticeFields groups monitoring-signal metadata embedded into Record.
type NoticeFields struct {
	NoticeKey        string `json:"notice_key,omitempty" yaml:"notice_key,omitempty"`
	Severity         string `json:"severity,omitempty" yaml:"severity,omitempty"`
	SourceKind       string `json:"source_kind,omitempty" yaml:"source_kind,omitempty"`
	Occurrences      int    `json:"occurrences,omitempty" yaml:"occurrences,omitempty"`
	FailureThreshold int    `json:"failure_threshold,omitempty" yaml:"failure_threshold,omitempty"`
	FirstSeenAt      string `json:"first_seen_at,omitempty" yaml:"first_seen_at,omitempty"`
	LastSeenAt       string `json:"last_seen_at,omitempty" yaml:"last_seen_at,omitempty"`
	ResolvedAt       string `json:"resolved_at,omitempty" yaml:"resolved_at,omitempty"`
	SnoozedUntil     string `json:"snoozed_until,omitempty" yaml:"snoozed_until,omitempty"`
	NotifiedAt       string `json:"notified_at,omitempty" yaml:"notified_at,omitempty"`
}

// AgentFields groups roster/worker configuration metadata embedded into Record.
type AgentFields struct {
	AgentHarness     string   `json:"agent_harness,omitempty" yaml:"agent_harness,omitempty"`
	AgentSessionMode string   `json:"agent_session_mode,omitempty" yaml:"agent_session_mode,omitempty"`
	AgentModel       string   `json:"agent_model,omitempty" yaml:"agent_model,omitempty"`
	AgentEffort      string   `json:"agent_effort,omitempty" yaml:"agent_effort,omitempty"`
	AgentRoles       []string `json:"agent_roles,omitempty" yaml:"agent_roles,omitempty"`
	AgentProducts    []string `json:"agent_products,omitempty" yaml:"agent_products,omitempty"`
	AgentPriorities  []string `json:"agent_priorities,omitempty" yaml:"agent_priorities,omitempty"`
	AgentReadOnly    bool     `json:"agent_read_only,omitempty" yaml:"agent_read_only,omitempty"`
	AgentStatus      string   `json:"agent_status,omitempty" yaml:"agent_status,omitempty"`
	AgentResumeAt    string   `json:"agent_resume_at,omitempty" yaml:"agent_resume_at,omitempty"`
	AgentMaxDaily    int      `json:"agent_max_daily,omitempty" yaml:"agent_max_daily,omitempty"`
	AgentTimeoutSec  int      `json:"agent_timeout_sec,omitempty" yaml:"agent_timeout_sec,omitempty"`
	AgentCommand     []string `json:"agent_command,omitempty" yaml:"agent_command,omitempty"`
}

// Record stores all WorkDeck record types as flat YAML frontmatter + Markdown sections.
// Naming rule: legacy camelCase tags are frozen for compatibility; v1.6+ fields use snake_case.
// Anonymous embedded structs carry yaml:",inline" and no json tag so disk & wire formats stay flat.
type Record struct {
	// --- Agent Roster (legacy read-only field kept for backward compatibility) ---
	LastPoll string `json:"lastPoll,omitempty" yaml:"lastPoll,omitempty"`

	// --- Catalog / Product ---
	Order     int      `json:"order,omitempty" yaml:"order,omitempty"`
	Shape     string   `json:"shape,omitempty" yaml:"shape,omitempty"`
	Blueprint string   `json:"blueprint,omitempty" yaml:"blueprint,omitempty"`
	NextStep  string   `json:"nextStep,omitempty" yaml:"nextStep,omitempty"`
	Repos     []string `json:"repos,omitempty" yaml:"repos,omitempty"`

	// --- Core ---
	URL              string            `json:"url,omitempty" yaml:"url,omitempty"`
	ID               string            `json:"id" yaml:"id"`
	Title            string            `json:"title" yaml:"title"`
	State            string            `json:"state" yaml:"state"`
	Created          string            `json:"created" yaml:"created"`
	Updated          string            `json:"updated" yaml:"updated"`
	Revision         int               `json:"revision" yaml:"revision"`
	Product          string            `json:"product,omitempty" yaml:"product,omitempty"`
	Priority         string            `json:"priority,omitempty" yaml:"priority,omitempty"`
	Kind             string            `json:"kind,omitempty" yaml:"kind,omitempty"`
	SuggestionState  string            `json:"suggestion_state,omitempty" yaml:"suggestion_state,omitempty"`
	DecisionReason   string            `json:"decision_reason,omitempty" yaml:"decision_reason,omitempty"`
	ConvertedTo      []string          `json:"converted_to,omitempty" yaml:"converted_to,omitempty"`
	Doc              string            `json:"doc,omitempty" yaml:"doc,omitempty"`
	Reporter         string            `json:"reporter,omitempty" yaml:"reporter,omitempty"`
	SourceChannel    string            `json:"source_channel,omitempty" yaml:"source_channel,omitempty"`
	Reviewer         string            `json:"reviewer,omitempty" yaml:"reviewer,omitempty"`
	Verifier         string            `json:"verifier,omitempty" yaml:"verifier,omitempty"`
	IssueURL         string            `json:"issue_url,omitempty" yaml:"issue_url,omitempty"`
	NeedDecision     bool              `json:"need_decision,omitempty" yaml:"need_decision,omitempty"`
	DependsOn        []string          `json:"depends_on,omitempty" yaml:"depends_on,omitempty"`
	Source           []string          `json:"source,omitempty" yaml:"source,omitempty"`
	Upstream         []UpstreamSummary `json:"upstream,omitempty" yaml:"-"`
	Worktree         *WorktreeContext  `json:"worktree,omitempty" yaml:"-"`
	Assignee         string            `json:"assignee,omitempty" yaml:"assignee,omitempty"`
	SuggestedHarness string            `json:"suggested_harness,omitempty" yaml:"suggested_harness,omitempty"`
	SuggestedModel   string            `json:"suggested_model,omitempty" yaml:"suggested_model,omitempty"`
	SuggestedBot     string            `json:"suggested_bot,omitempty" yaml:"suggested_bot,omitempty"`
	SuggestReason    string            `json:"suggest_reason,omitempty" yaml:"suggest_reason,omitempty"`
	DiscoveryMode    string            `json:"discovery_mode,omitempty" yaml:"discovery_mode,omitempty"`
	Owner            string            `json:"owner,omitempty" yaml:"owner,omitempty"`
	SessionRef       string            `json:"session_ref,omitempty" yaml:"session_ref,omitempty"`
	NeedsPlan        bool              `json:"review,omitempty" yaml:"review,omitempty"`
	NeedsVerify      bool              `json:"verify,omitempty" yaml:"verify,omitempty"`
	Approved         bool              `json:"approved,omitempty" yaml:"approved,omitempty"`
	PlanBy           string            `json:"planBy,omitempty" yaml:"planBy,omitempty"`
	ReportBy         string            `json:"reportBy,omitempty" yaml:"reportBy,omitempty"`
	DeliveryRevision int               `json:"deliveryRevision,omitempty" yaml:"deliveryRevision,omitempty"`
	TargetRevision   int               `json:"targetRevision,omitempty" yaml:"targetRevision,omitempty"`
	Target           string            `json:"target,omitempty" yaml:"target,omitempty"`
	Exclude          string            `json:"exclude,omitempty" yaml:"exclude,omitempty"`
	SupersededBy     string            `json:"superseded_by,omitempty" yaml:"superseded_by,omitempty"`
	StartAfter       string            `json:"start_after,omitempty" yaml:"start_after,omitempty"`
	History          []Event           `json:"history,omitempty" yaml:"history,omitempty"`
	Body             string            `json:"body" yaml:"-"`
	Checks           []Check           `json:"checks,omitempty" yaml:"-"`
	Plan             string            `json:"plan,omitempty" yaml:"-"`
	Report           string            `json:"report,omitempty" yaml:"-"`
	Evidence         string            `json:"evidence,omitempty" yaml:"-"`
	Steps            string            `json:"steps,omitempty" yaml:"-"`
	Issues           string            `json:"issues,omitempty" yaml:"-"`
	ScheduleFields   `yaml:",inline"`
	NoticeFields     `yaml:",inline"`
	AgentFields      `yaml:",inline"`

	// --- v1.6 Core & Inbox Extensions (snake_case, omitempty, v1.5-compatible YAML) ---
	Tags     []string  `json:"tags,omitempty" yaml:"tags,omitempty"`
	Category string    `json:"category,omitempty" yaml:"category,omitempty"`
	Score    int       `json:"score,omitempty" yaml:"score,omitempty"`
	Comments []Comment `json:"comments,omitempty" yaml:"comments,omitempty"`
}

type UpstreamSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Product  string `json:"product,omitempty"`
	Doc      string `json:"doc,omitempty"`
	URL      string `json:"url,omitempty"`
	Report   string `json:"report,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Steps    string `json:"steps,omitempty"`
}

var idPattern = regexp.MustCompile("^(IDEA|TASK|CARD|LINK|TODO|AGENT|SCHED|NOTICE)-[0-9a-f]{16}$")

func id(prefix string) string {
	var b [8]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return fmt.Sprintf("%s-%x", prefix, b)
}
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func folder(id string) string {
	if strings.HasPrefix(id, "TODO-") {
		return "todos"
	}
	if strings.HasPrefix(id, "SCHED-") {
		return "schedules"
	}
	if strings.HasPrefix(id, "NOTICE-") {
		return "notices"
	}
	if strings.HasPrefix(id, "AGENT-") || strings.HasPrefix(id, "CARD-") || strings.HasPrefix(id, "LINK-") {
		return "catalog"
	}
	if strings.HasPrefix(id, "IDEA-") {
		return "inbox"
	}
	return "tasks"
}
func filename(r Record) string { return filepath.Join(folder(r.ID), r.ID+".md") }
func (r *Record) log(actor, action, note string) {
	r.Updated = now()
	if r.Created == "" {
		r.Created = r.Updated
	}
	r.Revision++
	r.History = append(r.History, Event{r.Updated, actor, action, note})
}

const marker = "<!-- workdeck:"

var sections = []string{"body", "checks", "plan", "report", "evidence", "steps", "issues"}
var labels = []string{"需求或原始想法", "验收清单", "实施方案", "交付结果", "验证证据", "如何体验", "遗留问题"}

func encode(r Record) ([]byte, error) {
	enc := r
	if enc.State == "agent" {
		enc.LastPoll = ""
	}
	h, e := yaml.Marshal(&enc)
	if e != nil {
		return nil, e
	}
	var b strings.Builder
	fmt.Fprintf(&b, "---\n%s---\n\n", h)
	var checks []string
	for _, c := range r.Checks {
		mark := " "
		if c.Done {
			mark = "x"
		}
		checks = append(checks, "- ["+mark+"] "+c.Text)
	}
	content := []string{r.Body, strings.Join(checks, "\n"), r.Plan, r.Report, r.Evidence, r.Steps, r.Issues}
	for i, s := range content {
		if s != "" {
			if strings.Contains(s, marker) {
				return nil, errors.New("正文含有保留的 WorkDeck 段落标记")
			}
			fmt.Fprintf(&b, "%s%s -->\n## %s\n\n%s\n\n", marker, sections[i], labels[i], s)
		}
	}
	return []byte(b.String()), nil
}
func decode(data []byte) (Record, error) {
	var r Record
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	header, body, ok := strings.Cut(string(data), "\n---\n")
	if !ok || !strings.HasPrefix(header, "---\n") {
		return r, errors.New("Markdown 文件头无效")
	}
	// Direct YAML unmarshal into Record avoids intermediate map + JSON round-trips.
	if e := yaml.Unmarshal([]byte(header[4:]), &r); e != nil {
		return r, e
	}
	dest := map[string]*string{"body": &r.Body, "plan": &r.Plan, "report": &r.Report, "evidence": &r.Evidence, "steps": &r.Steps, "issues": &r.Issues}
	seen := map[string]bool{}
	for _, chunk := range strings.Split(body, marker) {
		if strings.TrimSpace(chunk) == "" {
			continue
		}
		key, v, ok := strings.Cut(chunk, " -->\n")
		if !ok || seen[key] {
			return r, errors.New("Markdown 段落标记无效")
		}
		seen[key] = true
		_, v, ok = strings.Cut(v, "\n")
		if !ok {
			return r, errors.New("缺少段落标题")
		}
		v = strings.TrimSpace(v)
		if key == "checks" {
			for _, line := range strings.Split(v, "\n") {
				if !(strings.HasPrefix(line, "- [ ] ") || strings.HasPrefix(line, "- [x] ")) {
					return r, errors.New("验收清单须使用 Markdown 复选框")
				}
				r.Checks = append(r.Checks, Check{line[6:], line[3] == 'x'})
			}
		} else if p := dest[key]; p != nil {
			*p = v
		} else {
			return r, fmt.Errorf("未知段落 %q", key)
		}
	}
	if !idPattern.MatchString(r.ID) || r.Revision < 1 || r.Title == "" || r.Body == "" {
		return r, errors.New("记录缺少有效编号、修订、标题或正文")
	}
	switch folder(r.ID) {
	case "todos":
		if r.State != "todo" && r.State != "completed" && r.State != "canceled" {
			return r, errors.New("待办状态无效")
		}
	case "tasks":
		if !slices.Contains([]string{"backlog", "ready", "doing", "review", "verify", "done", "blocked", "canceled"}, r.State) || !slices.Contains([]string{"P0", "P1", "P2", "P3", "P4"}, r.Priority) || len(r.Checks) == 0 {
			return r, errors.New("任务状态、优先级或验收清单无效")
		}
		if (r.State == "doing") != (r.Owner != "") {
			return r, errors.New("任务领取状态与执行人不一致")
		}
		if r.State == "review" && (!r.NeedsPlan || r.Plan == "" || r.PlanBy == "") {
			return r, errors.New("缺少待评审方案")
		}
		if r.State == "done" || r.State == "verify" {
			if r.ReportBy == "" || r.Report == "" || r.Steps == "" || r.Evidence == "" || (r.NeedsPlan && !r.Approved) {
				return r, errors.New("交付记录缺少报告、评审或证据")
			}
			for _, c := range r.Checks {
				if !c.Done {
					return r, errors.New("已交付任务仍有未核验的验收项")
				}
			}
		}
	case "inbox":
		if r.State != "inbox" && r.State != "organized" {
			return r, errors.New("想法状态无效")
		}
	case "schedules":
		if !slices.Contains([]string{"active", "paused", "archived"}, r.State) {
			return r, errors.New("周期任务状态无效")
		}
		if !slices.Contains([]string{"fixed", "after_completion", "flexible"}, r.ScheduleMode) || strings.TrimSpace(r.ScheduleSpec) == "" {
			return r, errors.New("周期任务模式或表达式无效")
		}
	case "notices":
		if !slices.Contains([]string{"open", "snoozed", "resolved", "promoted"}, r.State) {
			return r, errors.New("信号状态无效")
		}
		if strings.TrimSpace(r.NoticeKey) == "" {
			return r, errors.New("信号缺少有效 key")
		}
		if r.Severity != "" && !slices.Contains([]string{"info", "warn", "critical"}, r.Severity) {
			return r, errors.New("信号严重级别无效")
		}
	case "catalog":
		if strings.HasPrefix(r.ID, "AGENT-") && (r.State != "agent" || (r.URL != "" && !allowedConversation(r.URL))) {
			return r, errors.New("Agent 信息无效")
		}
		if (strings.HasPrefix(r.ID, "CARD-") && r.State != "product") || (strings.HasPrefix(r.ID, "LINK-") && r.State != "resource") {
			return r, errors.New("目录记录类型无效")
		}
	}
	return r, nil
}

const manifest = "WorkDeck/1\n"

var fm = "workdeck.version"

func validateLocation(path string) error {
	p, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	if strings.Contains(strings.ToLower(filepath.ToSlash(p))+"/", "/personal/notes/") {
		return errors.New("此目录属于受保护的笔记域")
	}
	for cur := p; ; cur = filepath.Dir(cur) {
		info, err := os.Lstat(cur)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			real, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return err
			}
			if real != cur {
				tail, _ := filepath.Rel(cur, p)
				return validateLocation(filepath.Join(real, tail))
			}
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		if filepath.Dir(cur) == cur {
			break
		}
	}
	return nil
}
func validateDataDir(dir string) error {
	if filepath.Base(dir) == ".workdeck" {
		if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
			return fmt.Errorf("数据目录不能重定向到其他位置：%s", dir)
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return validateLocation(dir)
}

// initDir is a low-level store primitive for a deliberately selected directory.
// User-facing bootstrap paths check guardCloudCheckout before any writes.
func initDir(dir string) error {
	if err := validateDataDir(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if e := regular(dir, fm); e != nil {
		return e
	}
	if b, e := os.ReadFile(filepath.Join(dir, fm)); e == nil && string(b) == manifest {
		return nil
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	for _, x := range entries {
		if filepath.Base(dir) == ".workdeck" && x.Name() == "catalog.json" && x.Type().IsRegular() {
			continue
		}
		if x.Name() != ".git" && x.Name() != ".gitignore" && x.Name() != ".DS_Store" {
			return errors.New("请选择空目录或已有的 WorkDeck 工作区")
		}
	}
	return atomicWrite(dir, fm, []byte(manifest))
}
func atomicWrite(dir, name string, b []byte) error {
	tmp, e := os.CreateTemp(dir, ".workdeck-write-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(b); e == nil {
		e = tmp.Sync()
	}
	ce := tmp.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// Managed paths never traverse symlinks; an explicit workspace holds only WorkDeck records.
func regular(dir, name string) error {
	st, e := os.Lstat(filepath.Join(dir, name))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("工作区文件类型无效 %s", name)
	}
	return nil
}

type Store struct {
	Dir     string
	Records map[string]Record
}

type cachedRecord struct {
	mtimeNano int64
	size      int64
	hash      [sha256.Size]byte
	rec       Record
}

var (
	recordCacheMu sync.RWMutex
	recordCache   = map[string]cachedRecord{}
)

func cloneRecord(r Record) Record {
	r.Repos = slices.Clone(r.Repos)
	r.DependsOn = slices.Clone(r.DependsOn)
	r.Source = slices.Clone(r.Source)
	r.ConvertedTo = slices.Clone(r.ConvertedTo)
	r.History = slices.Clone(r.History)
	r.Checks = slices.Clone(r.Checks)
	r.Upstream = slices.Clone(r.Upstream)
	return r
}

func decodeCached(fullPath string, st os.FileInfo) (Record, error) {
	mtimeNano := st.ModTime().UnixNano()
	size := st.Size()
	recordCacheMu.RLock()
	cached, ok := recordCache[fullPath]
	recordCacheMu.RUnlock()
	// Git-style racy-clean guard: skip ReadFile only when mtime is >2s old so
	// same-timestamp external overwrites are always detected via content hash.
	if ok && cached.mtimeNano == mtimeNano && cached.size == size && time.Since(st.ModTime()) > 2*time.Second {
		return cloneRecord(cached.rec), nil
	}
	b, e := os.ReadFile(fullPath)
	if e != nil {
		return Record{}, e
	}
	sum := sha256.Sum256(b)
	if ok && cached.hash == sum {
		if cached.mtimeNano != mtimeNano || cached.size != size {
			recordCacheMu.Lock()
			recordCache[fullPath] = cachedRecord{mtimeNano: mtimeNano, size: size, hash: sum, rec: cached.rec}
			recordCacheMu.Unlock()
		}
		return cloneRecord(cached.rec), nil
	}
	r, e := decode(b)
	if e != nil {
		return Record{}, e
	}
	recordCacheMu.Lock()
	recordCache[fullPath] = cachedRecord{mtimeNano: mtimeNano, size: size, hash: sum, rec: cloneRecord(r)}
	recordCacheMu.Unlock()
	return r, nil
}

var allStoreSubdirs = []string{"inbox", "tasks", "catalog", "todos", "schedules", "notices"}

func withStore(dir string, f func(*Store) (any, error)) (any, error) {
	return loadStoreSubdirs(dir, true, allStoreSubdirs, nil, f)
}

func readOnlyStore(dir string, f func(*Store) (any, error)) (any, error) {
	return loadStoreSubdirs(dir, false, allStoreSubdirs, nil, f)
}

func readOnlySubdirs(dir string, subdirs []string, f func(*Store) (any, error)) (any, error) {
	return loadStoreSubdirs(dir, false, subdirs, nil, f)
}

func readStore(dir string, parse func([]byte) (Record, error), f func(*Store) (any, error)) (any, error) {
	return loadStoreSubdirs(dir, false, allStoreSubdirs, parse, f)
}

// StoreFingerprint computes a stat-only digest across all managed workspace
// files, catalog.json, memories files, and .runtime/agent-polls.json without
// reading or parsing any Markdown record. racy is true when a crash journal
// exists or any file's mtime is within the 2-second git-style racy-clean window.
func StoreFingerprint(dir string) (string, bool, error) {
	if e := validateDataDir(dir); e != nil {
		return "", false, e
	}
	if e := regular(dir, fm); e != nil {
		return "", false, e
	}
	fd, e := os.Open(dir)
	if e != nil {
		return "", false, e
	}
	defer fd.Close()
	if e = syscall.Flock(int(fd.Fd()), syscall.LOCK_SH); e != nil {
		return "", false, e
	}
	defer syscall.Flock(int(fd.Fd()), syscall.LOCK_UN)

	if _, je := os.Lstat(filepath.Join(dir, journal)); !os.IsNotExist(je) {
		return "", true, nil
	}
	h := sha256.New()
	nowTime := time.Now()
	racy := false
	for _, d := range allStoreSubdirs {
		entries, err := os.ReadDir(filepath.Join(dir, d))
		if err != nil {
			return "", true, nil
		}
		for _, x := range entries {
			if filepath.Ext(x.Name()) != ".md" {
				continue
			}
			fullPath := filepath.Join(dir, d, x.Name())
			st, err := os.Lstat(fullPath)
			if err != nil || !st.Mode().IsRegular() {
				return "", true, nil
			}
			if nowTime.Sub(st.ModTime()) <= 2*time.Second {
				racy = true
			}
			fmt.Fprintf(h, "%s/%s:%d:%d\n", d, x.Name(), st.ModTime().UnixNano(), st.Size())
		}
	}
	if st, err := os.Stat(filepath.Join(dir, "catalog.json")); err == nil && nowTime.Sub(st.ModTime()) <= 2*time.Second {
		racy = true
	}
	for _, name := range []string{"links.yaml", "_inbox.md"} {
		if st, err := os.Stat(filepath.Join(dir, "memories", name)); err == nil && nowTime.Sub(st.ModTime()) <= 2*time.Second {
			racy = true
		}
	}
	fmt.Fprintf(h, "catalog:%s\n", catalogStamp(dir))
	fmt.Fprintf(h, "memories:%s\n", memoriesStamp(dir))
	if st, err := os.Stat(filepath.Join(dir, ".runtime", agentPollCacheFileName)); err == nil {
		if nowTime.Sub(st.ModTime()) <= 2*time.Second {
			racy = true
		}
		fmt.Fprintf(h, "polls:%d:%d\n", st.ModTime().UnixNano(), st.Size())
	}
	return fmt.Sprintf("%x", h.Sum(nil)), racy, nil
}

func loadStoreSubdirs(dir string, exclusive bool, targetSubdirs []string, parse func([]byte) (Record, error), f func(*Store) (any, error)) (any, error) {
	if e := validateDataDir(dir); e != nil {
		return nil, e
	}
	if e := regular(dir, fm); e != nil {
		return nil, e
	}
	b, e := os.ReadFile(filepath.Join(dir, fm))
	if e != nil || string(b) != manifest {
		if err := guardCloudCheckout(dir); err != nil {
			return nil, err
		}
		return nil, errors.New("请先运行 workdeck init 初始化数据目录")
	}
	// Lock the directory inode. Git and exports never see a lock file.
	fd, e := os.Open(dir)
	if e != nil {
		return nil, e
	}
	defer fd.Close()
	lockMode := syscall.LOCK_SH
	if exclusive {
		lockMode = syscall.LOCK_EX
	}
	if e = syscall.Flock(int(fd.Fd()), lockMode); e != nil {
		return nil, e
	}
	defer syscall.Flock(int(fd.Fd()), syscall.LOCK_UN)
	s := &Store{dir, map[string]Record{}}
	subdirs := allStoreSubdirs
	scanSubdirs := targetSubdirs
	if len(scanSubdirs) == 0 {
		scanSubdirs = allStoreSubdirs
	}
	fullScan := len(scanSubdirs) == len(allStoreSubdirs)
	needsWrite := exclusive
	if !needsWrite {
		// Upgrade to LOCK_EX if any managed subdir is missing or a crash journal exists.
		if _, je := os.Lstat(filepath.Join(dir, journal)); !os.IsNotExist(je) {
			needsWrite = true
		}
		if !needsWrite {
			for _, d := range subdirs {
				if st, de := os.Lstat(filepath.Join(dir, d)); de != nil || !st.IsDir() {
					needsWrite = true
					break
				}
			}
		}
		if needsWrite {
			if e = syscall.Flock(int(fd.Fd()), syscall.LOCK_EX); e != nil {
				return nil, e
			}
		}
	}
	if needsWrite {
		for _, d := range subdirs {
			p := filepath.Join(dir, d)
			st, e := os.Lstat(p)
			if os.IsNotExist(e) {
				e = os.Mkdir(p, 0700)
			} else if e == nil && !st.IsDir() {
				return nil, fmt.Errorf("工作区子目录无效 %s", d)
			}
			if e != nil {
				return nil, e
			}
		}
		if e = s.recover(); e != nil {
			return nil, e
		}
	}
	type fileItem struct {
		relPath  string
		fullPath string
		st       os.FileInfo
	}
	var items []fileItem
	seenPaths := map[string]bool{}
	for _, d := range scanSubdirs {
		entries, e := os.ReadDir(filepath.Join(dir, d))
		if e != nil {
			return nil, e
		}
		for _, x := range entries {
			if filepath.Ext(x.Name()) != ".md" {
				continue
			}
			p := filepath.Join(d, x.Name())
			fullPath := filepath.Join(dir, p)
			if fullScan {
				seenPaths[fullPath] = true
			}
			st, e := os.Lstat(fullPath)
			if e != nil {
				return nil, e
			}
			if !st.Mode().IsRegular() {
				return nil, fmt.Errorf("工作区文件类型无效 %s", p)
			}
			items = append(items, fileItem{relPath: p, fullPath: fullPath, st: st})
		}
	}
	if parse == nil && len(items) >= 16 {
		results := make([]Record, len(items))
		errs := make([]error, len(items))
		workers := runtime.NumCPU()
		if workers > 8 {
			workers = 8
		}
		if workers > len(items) {
			workers = len(items)
		}
		jobs := make(chan int, len(items))
		for i := range items {
			jobs <- i
		}
		close(jobs)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for idx := range jobs {
					it := items[idx]
					r, err := decodeCached(it.fullPath, it.st)
					if err != nil {
						errs[idx] = fmt.Errorf("%s: %w", it.relPath, err)
						continue
					}
					if it.relPath != filename(r) {
						errs[idx] = fmt.Errorf("记录编号与路径不符 %s", it.relPath)
						continue
					}
					results[idx] = r
				}
			}()
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				return nil, err
			}
			s.Records[results[i].ID] = results[i]
		}
	} else {
		for _, it := range items {
			var r Record
			var e error
			if parse != nil {
				b, err := os.ReadFile(it.fullPath)
				if err != nil {
					return nil, err
				}
				r, e = parse(b)
			} else {
				r, e = decodeCached(it.fullPath, it.st)
			}
			if e != nil {
				return nil, fmt.Errorf("%s: %w", it.relPath, e)
			}
			if it.relPath != filename(r) {
				return nil, fmt.Errorf("记录编号与路径不符 %s", it.relPath)
			}
			s.Records[r.ID] = r
		}
	}
	if parse == nil && fullScan {
		prefix := filepath.Clean(dir) + string(os.PathSeparator)
		recordCacheMu.Lock()
		for k := range recordCache {
			if strings.HasPrefix(k, prefix) && !seenPaths[k] {
				delete(recordCache, k)
			}
		}
		recordCacheMu.Unlock()
	}
	if fullScan || slices.Contains(scanSubdirs, "catalog") {
		mergeRuntimeAgentPolls(dir, s.Records)
	}
	return f(s)
}

// Replay all files of an interrupted batch before admitting any reader.
const journal = ".workdeck-pending.json"

func (s *Store) recover() error {
	if e := regular(s.Dir, journal); e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(s.Dir, journal))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var batch []Record
	if e = json.Unmarshal(b, &batch); e != nil {
		return e
	}
	for _, r := range batch {
		if !idPattern.MatchString(r.ID) {
			return errors.New("事务编号无效")
		}
		b, e := encode(r)
		if e != nil {
			return e
		}
		p := filename(r)
		if e = atomicWrite(filepath.Join(s.Dir, filepath.Dir(p)), filepath.Base(p), b); e != nil {
			return e
		}
	}
	return os.Remove(filepath.Join(s.Dir, journal))
}
func (s *Store) save(batch ...Record) error {
	if len(batch) == 0 {
		return nil
	}
	for _, r := range batch {
		b, e := encode(r)
		if e != nil {
			return e
		}
		if _, e = decode(b); e != nil {
			return e
		}
	}
	b, e := json.Marshal(batch)
	if e != nil {
		return e
	}
	if e = atomicWrite(s.Dir, journal, b); e != nil {
		return e
	}
	return s.recover()
}
func (s *Store) list() []Record {
	out := make([]Record, 0, len(s.Records))
	for _, r := range s.Records {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}
func readLines(path string) ([]string, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var rows []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		rows = append(rows, sc.Text())
	}
	return rows, sc.Err()
}
