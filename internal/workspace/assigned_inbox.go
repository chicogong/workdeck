package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const assignedNotifyStateFileName = "assigned-notify-state.json"

// assignedDispatchNotifier is injectable in tests so local verification never sends real notifications.
var assignedDispatchNotifier = dispatchNotifiers

// AssignedPermissionBoundary explicitly communicates approval and safety gates
// for remote assistants claiming a task from the "assigned to me" queue.
type AssignedPermissionBoundary struct {
	ReadOnly                  bool     `json:"read_only"`
	RequiresPlanReview        bool     `json:"requires_plan_review"`
	RequiresHumanDecision     bool     `json:"requires_human_decision"`
	RequiresIndependentVerify bool     `json:"requires_independent_verify"`
	HumanGates                []string `json:"human_gates"`
}

// AssignedTaskCard is the self-contained claimable card for a remote assistant's
// "assigned to me" entry point.
type AssignedTaskCard struct {
	ID                 string                     `json:"id"`
	Product            string                     `json:"product,omitempty"`
	Priority           string                     `json:"priority"`
	Title              string                     `json:"title"`
	Goal               string                     `json:"goal"`
	Criteria           []Check                    `json:"criteria"`
	PermissionBoundary AssignedPermissionBoundary `json:"permission_boundary"`
	DependsOn          []string                   `json:"depends_on,omitempty"`
	DepsSatisfied      bool                       `json:"deps_satisfied"`
	Revision           int                        `json:"revision"`
	Assignee           string                     `json:"assignee,omitempty"`
	State              string                     `json:"state"`
	ArrivalStatus      string                     `json:"arrival_status"` // new | updated | already_notified | waiting_host_offline
}

// AssignedArrivalResult summarizes the actor's claimable queue and incremental arrivals.
type AssignedArrivalResult struct {
	Actor              string             `json:"actor"`
	HostOnline         bool               `json:"host_online"`
	Status             string             `json:"status"` // arrivals | idle | waiting_host_offline
	TotalClaimable     int                `json:"total_claimable"`
	NewCount           int                `json:"new_count"`
	UpdatedCount       int                `json:"updated_count"`
	WaitingCount       int                `json:"waiting_count"`
	BlockedByDepsCount int                `json:"blocked_by_deps_count"`
	Cards              []AssignedTaskCard `json:"cards"`
	Arrivals           []AssignedTaskCard `json:"arrivals"`
	Deliveries         []NotifyDelivery   `json:"deliveries,omitempty"`
	DryRun             bool               `json:"dry_run,omitempty"`
	CheckedAt          string             `json:"checked_at"`
}

type assignedNotifyStateFile struct {
	Actors map[string]*actorAssignedNotifyState `json:"actors"`
}

type actorAssignedNotifyState struct {
	Tasks     map[string]assignedTaskNotifyRecord `json:"tasks"`
	UpdatedAt string                              `json:"updated_at,omitempty"`
}

type assignedTaskNotifyRecord struct {
	NotifiedRevision    int    `json:"notified_revision,omitempty"`
	NotifiedFingerprint string `json:"notified_fingerprint,omitempty"`
	NotifiedAt          string `json:"notified_at,omitempty"`
	Status              string `json:"status"` // notified | waiting_host_offline
	PendingRevision     int    `json:"pending_revision,omitempty"`
	PendingFingerprint  string `json:"pending_fingerprint,omitempty"`
	UpdatedAt           string `json:"updated_at,omitempty"`
}

func loadAssignedNotifyState(dir string) assignedNotifyStateFile {
	p := filepath.Join(dir, ".runtime", assignedNotifyStateFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		return assignedNotifyStateFile{Actors: map[string]*actorAssignedNotifyState{}}
	}
	var st assignedNotifyStateFile
	if err := json.Unmarshal(b, &st); err != nil || st.Actors == nil {
		return assignedNotifyStateFile{Actors: map[string]*actorAssignedNotifyState{}}
	}
	return st
}

func saveAssignedNotifyState(dir string, st assignedNotifyStateFile) error {
	ensureRuntimeGitExclude(dir)
	rtDir := filepath.Join(dir, ".runtime")
	if err := os.MkdirAll(rtDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(rtDir, assignedNotifyStateFileName, append(b, '\n'))
}

func assignedTaskFingerprint(r Record) string {
	var b strings.Builder
	b.WriteString(r.ID)
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(r.Revision))
	b.WriteByte('|')
	b.WriteString(r.State)
	b.WriteByte('|')
	b.WriteString(strings.ToLower(strings.TrimSpace(r.Assignee)))
	b.WriteByte('|')
	b.WriteString(r.Priority)
	b.WriteByte('|')
	b.WriteString(strings.TrimSpace(r.Product))
	b.WriteByte('|')
	b.WriteString(strings.TrimSpace(r.Title))
	b.WriteByte('|')
	b.WriteString(strings.TrimSpace(r.Body))
	b.WriteByte('|')
	deps := append([]string(nil), r.DependsOn...)
	sort.Strings(deps)
	b.WriteString(strings.Join(deps, ","))
	b.WriteByte('|')
	for _, c := range r.Checks {
		b.WriteString(strings.TrimSpace(c.Text))
		b.WriteByte(':')
		b.WriteString(strconv.FormatBool(c.Done))
		b.WriteByte(';')
	}
	b.WriteByte('|')
	b.WriteString(strconv.FormatBool(r.NeedsPlan))
	b.WriteByte('|')
	b.WriteString(strconv.FormatBool(r.NeedDecision))
	b.WriteByte('|')
	b.WriteString(strconv.FormatBool(r.NeedsVerify))
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

func buildPermissionBoundary(r Record, profile *RosterAgentView) AssignedPermissionBoundary {
	readOnly := profile != nil && profile.ReadOnly
	gates := []string{"push_release_confirm"}
	if r.NeedsPlan {
		gates = append(gates, "plan_approval")
	}
	if r.NeedDecision {
		gates = append(gates, "human_decision")
	}
	if r.NeedsVerify {
		gates = append(gates, "independent_verify")
	}
	if readOnly {
		gates = append(gates, "read_only_agent")
	}
	return AssignedPermissionBoundary{
		ReadOnly:                  readOnly,
		RequiresPlanReview:        r.NeedsPlan,
		RequiresHumanDecision:     r.NeedDecision,
		RequiresIndependentVerify: r.NeedsVerify,
		HumanGates:                gates,
	}
}

func (s *Store) assignedInbox(in Input) (AssignedArrivalResult, error) {
	actor := strings.TrimSpace(in.Actor)
	if actor == "" || len([]rune(actor)) > 80 || strings.EqualFold(actor, "coordinator") || strings.EqualFold(actor, "human") {
		return AssignedArrivalResult{}, errors.New("查询「分给我」入口需要指定独立执行者名称 --actor")
	}
	ref := refTimeOrNow(in.Now).UTC()
	checkedAt := ref.Format(time.RFC3339)

	// Attach configured roster profile if present so product/priority/read-only/pause constraints apply.
	var profile *RosterAgentView
	if rec, ok := s.findAgentRecord(actor); ok && isConfiguredRosterAgent(rec) {
		active, ready := s.agentLoads()
		view := s.rosterViewFromRecord(rec, active, ready, ref)
		profile = &view
	}

	hostOnline := !in.HostOffline
	// Match actor case-sensitively to stay consistent with eligible() and claim().
	actorKey := actor

	var claimable []Record
	// retainIDs tracks every task currently claimable by actor regardless of transient
	// query filters (product, idle, include_unassigned) so narrowing a query never
	// drops deduplication records for other tasks.
	retainIDs := map[string]bool{}
	blockedByDeps := 0
	for _, r := range s.Records {
		if r.State != "ready" {
			continue
		}
		if !eligible(r, actor) {
			continue
		}
		if !workerAllows(profile, r) {
			continue
		}
		if isTaskDeferred(r, ref) {
			continue
		}
		matchesProduct := in.Product == "" || strings.EqualFold(r.Product, in.Product)
		matchesIdle := in.Idle || r.Priority != "P4"
		matchesScope := r.Assignee == actor || (in.IncludeUnassigned && r.Assignee == "")
		if !s.depsSatisfied(r) {
			if matchesProduct && matchesIdle && matchesScope {
				blockedByDeps++
			}
			continue
		}
		retainIDs[r.ID] = true
		if !matchesProduct || !matchesIdle || !matchesScope {
			continue
		}
		claimable = append(claimable, r)
	}

	sort.Slice(claimable, func(i, j int) bool {
		a, b := claimable[i], claimable[j]
		aDirect := a.Assignee == actor
		bDirect := b.Assignee == actor
		if aDirect != bDirect {
			return aDirect
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})

	state := loadAssignedNotifyState(s.Dir)
	actorState := state.Actors[actorKey]
	if actorState == nil {
		actorState = &actorAssignedNotifyState{Tasks: map[string]assignedTaskNotifyRecord{}}
		state.Actors[actorKey] = actorState
	}
	if actorState.Tasks == nil {
		actorState.Tasks = map[string]assignedTaskNotifyRecord{}
	}

	res := AssignedArrivalResult{
		Actor:              actor,
		HostOnline:         hostOnline,
		Status:             "idle",
		TotalClaimable:     len(claimable),
		BlockedByDepsCount: blockedByDeps,
		Cards:              make([]AssignedTaskCard, 0, len(claimable)),
		Arrivals:           []AssignedTaskCard{},
		DryRun:             in.DryRun,
		CheckedAt:          checkedAt,
	}

	stateChanged := false

	for _, r := range claimable {
		fp := assignedTaskFingerprint(r)
		prev, existed := actorState.Tasks[r.ID]

		goal := strings.TrimSpace(r.Body)
		if goal == "" {
			goal = strings.TrimSpace(r.Title)
		}
		checks := append([]Check(nil), r.Checks...)
		if checks == nil {
			checks = []Check{}
		}
		card := AssignedTaskCard{
			ID:                 r.ID,
			Product:            r.Product,
			Priority:           r.Priority,
			Title:              r.Title,
			Goal:               goal,
			Criteria:           checks,
			PermissionBoundary: buildPermissionBoundary(r, profile),
			DependsOn:          append([]string(nil), r.DependsOn...),
			DepsSatisfied:      true,
			Revision:           r.Revision,
			Assignee:           r.Assignee,
			State:              r.State,
		}

		// Already notified for this exact revision & content fingerprint -> deduplicate.
		if existed && prev.Status == "notified" && prev.NotifiedRevision == r.Revision && prev.NotifiedFingerprint == fp {
			card.ArrivalStatus = "already_notified"
			res.Cards = append(res.Cards, card)
			continue
		}

		// Host is offline -> mark waiting, never send notification, never create duplicate cards.
		if !hostOnline {
			card.ArrivalStatus = "waiting_host_offline"
			res.WaitingCount++
			res.Cards = append(res.Cards, card)
			nextRec := prev
			nextRec.Status = "waiting_host_offline"
			nextRec.PendingRevision = r.Revision
			nextRec.PendingFingerprint = fp
			nextRec.UpdatedAt = checkedAt
			if !existed || prev.Status != nextRec.Status || prev.PendingRevision != nextRec.PendingRevision || prev.PendingFingerprint != nextRec.PendingFingerprint {
				actorState.Tasks[r.ID] = nextRec
				stateChanged = true
			}
			continue
		}

		// Host is online and task is newly claimable or changed since last notification.
		if existed && prev.NotifiedRevision > 0 {
			card.ArrivalStatus = "updated"
			res.UpdatedCount++
		} else {
			card.ArrivalStatus = "new"
			res.NewCount++
		}
		res.Cards = append(res.Cards, card)
		res.Arrivals = append(res.Arrivals, card)

		deliveryFailed := false
		if in.Notify && !in.DryRun {
			sev := "info"
			if r.Priority == "P0" || r.Priority == "P1" {
				sev = "warn"
			}
			ev := NotifyEvent{
				Transition: "opened",
				Key:        fmt.Sprintf("assigned:%s:%s:r%d", actorKey, r.ID, r.Revision),
				Title:      fmt.Sprintf("[%s][%s] 新可领取任务 %s", r.Priority, actor, r.Title),
				Body:       fmt.Sprintf("%s (rev %d) · gates=%s", r.ID, r.Revision, strings.Join(card.PermissionBoundary.HumanGates, ",")),
				Severity:   sev,
				SourceKind: "assigned",
				Product:    r.Product,
				At:         checkedAt,
			}
			if deliveries := assignedDispatchNotifier(ev, ref, ""); len(deliveries) > 0 {
				res.Deliveries = append(res.Deliveries, deliveries...)
				if allDeliveriesFailed(deliveries) {
					deliveryFailed = true
				}
			}
		}

		if !in.DryRun && !deliveryFailed {
			actorState.Tasks[r.ID] = assignedTaskNotifyRecord{
				NotifiedRevision:    r.Revision,
				NotifiedFingerprint: fp,
				NotifiedAt:          checkedAt,
				Status:              "notified",
				UpdatedAt:           checkedAt,
			}
			stateChanged = true
		}
	}

	// Prune only tasks that are no longer claimable by this actor at all
	// (claimed/completed/canceled/reassigned/deferred/unmet deps).
	for id := range actorState.Tasks {
		if !retainIDs[id] {
			delete(actorState.Tasks, id)
			stateChanged = true
		}
	}

	if res.WaitingCount > 0 && len(res.Arrivals) == 0 {
		res.Status = "waiting_host_offline"
	} else if len(res.Arrivals) > 0 {
		res.Status = "arrivals"
	}

	if stateChanged && !in.DryRun {
		actorState.UpdatedAt = checkedAt
		if err := saveAssignedNotifyState(s.Dir, state); err != nil {
			return AssignedArrivalResult{}, err
		}
	}
	return res, nil
}

func allDeliveriesFailed(deliveries []NotifyDelivery) bool {
	if len(deliveries) == 0 {
		return false
	}
	for _, d := range deliveries {
		if d.Status != "failed" {
			return false
		}
	}
	return true
}
