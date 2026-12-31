package workspace

import (
	"strings"
	"time"

	workdeck "workdeck.local/workdeck"
)

func normalizeInputAction(in Input) Input {
	action := strings.TrimSpace(in.Action)
	switch {
	case strings.HasPrefix(action, "suggestion."):
		sub := strings.TrimPrefix(action, "suggestion.")
		in.Action = "inbox." + sub
		if (sub == "list" || sub == "add") && in.Kind == "" {
			in.Kind = "suggestion"
		}
	case strings.HasPrefix(action, "idea."):
		in.Action = "inbox." + strings.TrimPrefix(action, "idea.")
	case action == "verify" || action == "task.verify":
		in.Action = "delegate"
	case strings.HasPrefix(action, "task."):
		in.Action = strings.TrimPrefix(action, "task.")
	}
	return in
}

// Dispatch routes a workspace action to its handler without depending on CLI,
// HTTP server, or MCP transport packages.
func Dispatch(dir, root string, in Input) (any, error) {
	in = normalizeInputAction(in)
	l := Location{Root: root, Data: dir}
	switch in.Action {
	case "sync":
		if in.State == "init" {
			return syncInit(dir)
		}
		if in.State == "info" {
			return gitSyncInfo(dir), nil
		}
		if in.State == "auto-pull" || in.State == "auto_pull" {
			return gitSyncAutoPullTwoPhase(dir)
		}
		return withStore(dir, func(s *Store) (any, error) { return gitSyncInput(s.Dir, in) })
	case "examples.seed":
		return withStore(dir, func(s *Store) (any, error) { return s.seedExamples() })
	case "examples.clear":
		return withStore(dir, func(s *Store) (any, error) { return s.clearExamples() })
	case "workflow":
		return workdeck.AgentWorkflow, nil
	case "skills.show":
		return skillText(in.Title)
	case "agent.pollPrompt":
		return pollPrompt(dir, root, in.Actor)
	case "skills.status":
		return skillStatusWithRoot(dir, root), nil
	case "skills.install":
		scope := in.Target
		force := false
		switch in.State {
		case "root":
			scope = "root"
		case "data":
			scope = "data"
		case "update":
			force = true
		case "root:update":
			scope = "root"
			force = true
		case "data:update":
			scope = "data"
			force = true
		}
		return installSkillWithOptions(dir, root, in.Title, scope, force)
	case "skills.uninstall":
		return uninstallSkill(dir, root, in.Title)
	case "memory.list":
		q := strings.TrimSpace(in.Query)
		if q == "" {
			q = strings.TrimSpace(in.Q)
		}
		return memoryListFiltered(dir, root, MemoryListFilter{
			Domain:     in.Target,
			Tag:        in.Tag,
			Query:      q,
			BrokenOnly: in.BrokenOnly,
		})
	case "memory.show":
		return memoryShow(dir, root, in.ID)
	case "memory.add":
		return memoryAdd(dir, root, in)
	case "memory.remove":
		return memoryRemove(dir, root, in.ID)
	case "memory.set":
		mode := in.State
		if mode == "" {
			mode = in.ScheduleMode
		}
		return memorySet(dir, root, in.ID, mode)
	case "memory.propose":
		return memoryPropose(dir, in)
	case "memory.assemble":
		return memoryAssemble(dir, root, in.Target, in.Query)
	case "memory.inbox":
		return memoryInbox(dir), nil
	case "memory.promote":
		return memoryPromote(dir, root, in)
	case "memory.inbox.drop":
		id := strings.TrimSpace(in.InboxID)
		if id == "" {
			id = strings.TrimSpace(in.ID)
		}
		return memoryInboxDrop(dir, id)
	case "memory.inbox.clear":
		return memoryInboxClear(dir)
	case "memory.doctor":
		return memoryDoctor(dir, root)
	case "agent.draft", "agent.open":
		return openHandoff(dir, root, in)
	case "models", "suggest":
		return localModel(dir, in, ollama)
	case "catalog":
		return l.catalog(), nil
	case "catalog.scan":
		return withStore(dir, func(_ *Store) (any, error) { return l.scanCatalog() })
	case "docs", "docs.list", "docs.search":
		return l.docsList(in), nil
	case "init.plan":
		return l.initPlan()
	case "doctor.repos":
		return l.doctorRepos()
	case "resource":
		return l.resource(in.Path)
	case "repo.status", "open.repo", "open.guide":
		return l.catalogAction(in.Path, in.Action)
	case "activity":
		return l.activity(in.Path)
	case "doc.pr.comments":
		return l.docPRComments(in.Path)
	case "doc.pr.comment":
		return l.docPRComment(in.Path, in.Note, in.ID)
	case "doc.pr.resolve":
		return l.docPRResolve(in.Path, in.ID, in.State)
	case "extensions.init":
		return withStore(dir, func(s *Store) (any, error) { return initExtension(s.Dir, in.Title) })
	case "extensions.list":
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.extensionsSnapshot(), nil })
	case "taxonomy":
		return readOnlyStore(dir, func(s *Store) (any, error) { return readTaxonomy(s.Dir), nil })
	case "views.list":
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.extensionsSnapshot().Views, nil })
	case "views.show":
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.showView(in.ID) })
	case "roster.list":
		return readOnlySubdirs(dir, []string{"catalog"}, func(s *Store) (any, error) { return s.rosterList(in), nil })
	case "roster.set":
		return withStore(dir, func(s *Store) (any, error) { return s.rosterSet(in) })
	case "roster.pause":
		return withStore(dir, func(s *Store) (any, error) { return s.rosterSetStatus(in, "paused") })
	case "roster.resume":
		return withStore(dir, func(s *Store) (any, error) { return s.rosterSetStatus(in, "active") })
	case "roster.remove":
		return withStore(dir, func(s *Store) (any, error) { return s.rosterRemove(in) })
	case "roster.plan":
		if in.Apply {
			return withStore(dir, func(s *Store) (any, error) { return s.rosterPlan(in) })
		}
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.rosterPlan(in) })
	case "worker.status":
		return workerStatus(dir, in)
	case "worker.run":
		return workerRun(dir, root, in, false)
	case "worker.sweep":
		if !in.DryRun {
			maintainDaemonLog("workers")
			_, _ = PruneOldWorkerBudgetFiles(workerStateDir(), time.Now(), defaultBudgetKeepDays)
		}
		return workerSweep(dir, root, in)
	case "worker.pause-all":
		return workerPauseAll()
	case "worker.resume-all":
		return workerResumeAll()
	case "worker.install-daemon":
		return workerInstallDaemon(dir, root, in)
	case "worker.uninstall-daemon":
		return workerUninstallDaemon(in)
	case "worker.daemon-status":
		return workerDaemonStatus(in)
	case "doctor":
		return runDoctor(dir, root)
	case "logs":
		return ReadDaemonLogs(in.LogSource, in.Tail)
	case "stats":
		return computeStats(dir, in)
	case "setup":
		if err := guardCloudCheckout(dir); err != nil {
			return nil, err
		}
		return runSetup(dir, root, in)
	case "schedule.tick":
		if !in.DryRun {
			maintainDaemonLog("tick")
		}
		return coordinate(dir, in)
	case "worktree.status":
		return worktreeStatus(dir, root, in)
	case "worktree.prune":
		return worktreePrune(dir, root, in)
	case "claim":
		out, err := coordinate(dir, in)
		if err != nil {
			return out, err
		}
		if rec, ok := out.(Record); ok {
			if in.WithWorktree {
				wt, wtErr := ensureTaskWorktree(dir, root, rec, in.Actor, in.Repo, in.Branch)
				if wtErr != nil {
					return rec, wtErr
				}
				rec.Worktree = wt
			} else {
				rec.Worktree = attachTaskWorktreeContext(dir, root, rec, "claim")
			}
			return rec, nil
		}
		return out, nil
	case "progress", "report":
		out, err := withStore(dir, func(s *Store) (any, error) { return s.run(in) })
		if err != nil {
			return out, err
		}
		if rec, ok := out.(Record); ok {
			rec.Worktree = attachTaskWorktreeContext(dir, root, rec, in.Action)
			return rec, nil
		}
		return out, nil
	case "schedule.run", "todo.claim", "poll":
		return coordinate(dir, in)
	case "schedule.install-daemon":
		return scheduleInstallDaemon(dir, in)
	case "schedule.uninstall-daemon":
		return scheduleUninstallDaemon(in)
	case "schedule.daemon-status":
		return scheduleDaemonStatus(in)
	case "notifier.status":
		return notifierStatus()
	case "notifier.test":
		return notifierTest(in)
	case "list":
		return readOnlySubdirs(dir, []string{"tasks"}, func(s *Store) (any, error) { return s.run(in) })
	case "inbox.list":
		return readOnlySubdirs(dir, []string{"inbox"}, func(s *Store) (any, error) { return s.run(in) })
	case "todo.list":
		return readOnlySubdirs(dir, []string{"todos"}, func(s *Store) (any, error) { return s.run(in) })
	case "notice.list":
		return readOnlySubdirs(dir, []string{"notices"}, func(s *Store) (any, error) { return s.run(in) })
	case "status", "brief", "schedule.list", "search", "show", "next", "inbox.prompt", "inbox.preview":
		return readOnlyStore(dir, func(s *Store) (any, error) { return s.run(in) })
	case "ready":
		if in.ID == "" {
			return readOnlyStore(dir, func(s *Store) (any, error) { return s.run(in) })
		}
	}
	return withStore(dir, func(s *Store) (any, error) { return s.run(in) })
}

// Exported facade helpers for internal/cli, internal/server, and internal/mcp.

func WithStore(dir string, fn func(*Store) (any, error)) (any, error) {
	return withStore(dir, fn)
}

func ReadStore(dir string, parse func([]byte) (Record, error), fn func(*Store) (any, error)) (any, error) {
	return readStore(dir, parse, fn)
}

func Decode(raw []byte) (Record, error) {
	return decode(raw)
}

func Encode(r Record) ([]byte, error) {
	return encode(r)
}

func Filename(r Record) string {
	return filename(r)
}

func NewID(prefix string) string {
	return id(prefix)
}

func InitDir(dir string) error {
	return initDir(dir)
}

func ResolveLocation(root, dir string) (Location, error) {
	return resolveLocation(root, dir)
}

func ValidateLocation(path string) error {
	return validateLocation(path)
}

func PreferencesDir() string {
	return preferencesDir()
}

func AtomicWrite(dir, name string, data []byte) error {
	return atomicWrite(dir, name, data)
}

func (l Location) Prepare() error {
	return l.prepare()
}

func (l Location) InitializeCatalog() error {
	return l.initializeCatalog()
}

func (s *Store) Brief() map[string]any {
	return s.brief()
}

func (s *Store) Export(path string) (any, error) {
	return s.export(path)
}

func (s *Store) Restore(path string) (any, error) {
	return s.restore(path)
}
