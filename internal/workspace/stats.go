package workspace

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// StatsTotals counts records currently stored in the workspace by folder/entity type.
type StatsTotals struct {
	All       int `json:"all"`
	Ideas     int `json:"ideas"`
	Todos     int `json:"todos"`
	Tasks     int `json:"tasks"`
	Schedules int `json:"schedules"`
	Notices   int `json:"notices"`
	Other     int `json:"other"`
}

// StatsThroughput counts record lifecycle transitions within the requested day window.
type StatsThroughput struct {
	CreatedIdeas   int `json:"created_ideas"`
	CreatedTodos   int `json:"created_todos"`
	CreatedTasks   int `json:"created_tasks"`
	CompletedTodos int `json:"completed_todos"`
	DoneTasks      int `json:"done_tasks"`
	CanceledItems  int `json:"canceled_items"`
}

// ActorStat summarizes an actor's actions inside the stats window.
type ActorStat struct {
	Actor    string `json:"actor"`
	Total    int    `json:"total"`
	Captures int    `json:"captures"`
	Claims   int    `json:"claims"`
	Reports  int    `json:"reports"`
	Accepts  int    `json:"accepts"`
	Updates  int    `json:"updates"`
}

// AgeBuckets groups open backlog items (inbox, todo, backlog/ready/blocked tasks) by age since update.
type AgeBuckets struct {
	LT7d   int `json:"lt_7d"`
	D7_13  int `json:"d_7_13"`
	D14_29 int `json:"d_14_29"`
	GE30d  int `json:"ge_30d"`
}

// MetadataHygiene flags missing structured fields and case-variant product names.
type MetadataHygiene struct {
	MissingTaskProduct  int      `json:"missing_task_product"`
	MissingTodoPriority int      `json:"missing_todo_priority"`
	ProductCaseVariants []string `json:"product_case_variants,omitempty"`
}

// CycleTimeStats reports median hours spent in key task transitions.
type CycleTimeStats struct {
	ReadyToDoingP50Hours float64 `json:"ready_to_doing_p50_hours"`
	ReadyToDoingSamples  int     `json:"ready_to_doing_samples"`
	DoingToDoneP50Hours  float64 `json:"doing_to_done_p50_hours"`
	DoingToDoneSamples   int     `json:"doing_to_done_samples"`
}

// WorkspaceStats is a pure read-only aggregation over existing WorkDeck Markdown records.
type WorkspaceStats struct {
	GeneratedAt   string          `json:"generated_at"`
	WindowDays    int             `json:"window_days"`
	ProductFilter string          `json:"product_filter,omitempty"`
	Totals        StatsTotals     `json:"totals"`
	Throughput    StatsThroughput `json:"throughput"`
	BacklogAge    AgeBuckets      `json:"backlog_age"`
	Metadata      MetadataHygiene `json:"metadata"`
	CycleTime     CycleTimeStats  `json:"cycle_time"`
	ByActor       []ActorStat     `json:"by_actor"`
}

func parseTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func medianHours(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	var m float64
	if len(cp)%2 == 1 {
		m = cp[mid]
	} else {
		m = (cp[mid-1] + cp[mid]) / 2
	}
	return math.Round(m*100) / 100
}

func computeStats(dir string, in Input) (WorkspaceStats, error) {
	days := in.Days
	if days <= 0 {
		days = 7
	}
	if days > 365 {
		days = 365
	}
	ref := time.Now().UTC()
	if strings.TrimSpace(in.Now) != "" {
		if parsed, ok := parseTimestamp(in.Now); ok {
			ref = parsed.UTC()
		} else {
			return WorkspaceStats{}, fmt.Errorf("无效的 --now 时间 %q", in.Now)
		}
	}
	cutoff := ref.AddDate(0, 0, -days)
	productFilter := strings.TrimSpace(in.Product)

	resAny, err := readOnlyStore(dir, func(s *Store) (any, error) {
		out := WorkspaceStats{
			GeneratedAt:   ref.Format(time.RFC3339),
			WindowDays:    days,
			ProductFilter: productFilter,
		}
		actors := map[string]*ActorStat{}
		getActor := func(name string) *ActorStat {
			key := strings.TrimSpace(name)
			if key == "" {
				key = "unknown"
			}
			a, ok := actors[key]
			if !ok {
				a = &ActorStat{Actor: key}
				actors[key] = a
			}
			return a
		}
		productCases := map[string]map[string]bool{}
		var readyToDoing []float64
		var doingToDone []float64

		for _, r := range s.Records {
			if productFilter != "" && !strings.EqualFold(r.Product, productFilter) {
				continue
			}
			kind := folder(r.ID)
			out.Totals.All++
			switch kind {
			case "inbox":
				out.Totals.Ideas++
			case "todos":
				out.Totals.Todos++
			case "tasks":
				out.Totals.Tasks++
			case "schedules":
				out.Totals.Schedules++
			case "notices":
				out.Totals.Notices++
			default:
				out.Totals.Other++
			}

			if prod := strings.TrimSpace(r.Product); prod != "" {
				lk := strings.ToLower(prod)
				if productCases[lk] == nil {
					productCases[lk] = map[string]bool{}
				}
				productCases[lk][prod] = true
			}

			// Open backlog age & missing metadata hygiene.
			isOpen := (kind == "inbox" && r.State == "inbox") ||
				(kind == "todos" && r.State == "todo") ||
				(kind == "tasks" && (r.State == "backlog" || r.State == "ready" || r.State == "blocked"))
			if isOpen {
				if kind == "tasks" && strings.TrimSpace(r.Product) == "" {
					out.Metadata.MissingTaskProduct++
				}
				if kind == "todos" && strings.TrimSpace(r.Priority) == "" {
					out.Metadata.MissingTodoPriority++
				}
				tsRaw := r.Updated
				if tsRaw == "" {
					tsRaw = r.Created
				}
				if ts, ok := parseTimestamp(tsRaw); ok {
					ageDays := int(ref.Sub(ts).Hours() / 24)
					if ageDays < 0 {
						ageDays = 0
					}
					switch {
					case ageDays >= 30:
						out.BacklogAge.GE30d++
					case ageDays >= 14:
						out.BacklogAge.D14_29++
					case ageDays >= 7:
						out.BacklogAge.D7_13++
					default:
						out.BacklogAge.LT7d++
					}
				}
			}

			if created, ok := parseTimestamp(r.Created); ok && !created.Before(cutoff) {
				switch kind {
				case "inbox":
					out.Throughput.CreatedIdeas++
				case "todos":
					out.Throughput.CreatedTodos++
				case "tasks":
					out.Throughput.CreatedTasks++
				}
			}

			var firstReady, firstDoing, firstDone time.Time
			for _, ev := range r.History {
				ts, ok := parseTimestamp(ev.At)
				if !ok {
					continue
				}
				if kind == "tasks" {
					switch ev.Action {
					case "ready":
						if firstReady.IsZero() {
							firstReady = ts
						}
					case "claim":
						if firstDoing.IsZero() {
							firstDoing = ts
						}
					case "report", "accept", "auto-done":
						if firstDone.IsZero() && (ev.Action == "accept" || ev.Action == "auto-done" || !r.NeedsVerify) {
							firstDone = ts
						}
					}
				}
				if ts.Before(cutoff) {
					continue
				}
				switch ev.Action {
				case "capture", "create":
					a := getActor(ev.Actor)
					a.Captures++
					a.Total++
				case "claim", "todo.claim":
					a := getActor(ev.Actor)
					a.Claims++
					a.Total++
				case "report":
					a := getActor(ev.Actor)
					a.Reports++
					a.Total++
				case "accept":
					a := getActor(ev.Actor)
					a.Accepts++
					a.Total++
				case "update", "todo.update", "todo.append", "inbox.update", "inbox.append", "progress", "check":
					a := getActor(ev.Actor)
					a.Updates++
					a.Total++
				}
				if ev.Action == "accept" || ev.Action == "auto-done" {
					if kind == "tasks" {
						out.Throughput.DoneTasks++
					}
				}
				if ev.Action == "cancel" {
					out.Throughput.CanceledItems++
				}
			}

			if kind == "todos" {
				if upd, ok := parseTimestamp(r.Updated); ok && !upd.Before(cutoff) {
					if r.State == "completed" {
						out.Throughput.CompletedTodos++
					} else if r.State == "canceled" {
						out.Throughput.CanceledItems++
					}
				}
			}

			if kind == "tasks" {
				if !firstReady.IsZero() && !firstDoing.IsZero() && !firstDoing.Before(firstReady) && !firstDoing.Before(cutoff) {
					readyToDoing = append(readyToDoing, firstDoing.Sub(firstReady).Hours())
				}
				if !firstDoing.IsZero() && !firstDone.IsZero() && !firstDone.Before(firstDoing) && !firstDone.Before(cutoff) {
					doingToDone = append(doingToDone, firstDone.Sub(firstDoing).Hours())
				}
			}
		}

		var variants []string
		for _, seen := range productCases {
			if len(seen) > 1 {
				names := make([]string, 0, len(seen))
				for n := range seen {
					names = append(names, n)
				}
				sort.Strings(names)
				variants = append(variants, strings.Join(names, " / "))
			}
		}
		sort.Strings(variants)
		out.Metadata.ProductCaseVariants = variants

		out.CycleTime.ReadyToDoingSamples = len(readyToDoing)
		out.CycleTime.ReadyToDoingP50Hours = medianHours(readyToDoing)
		out.CycleTime.DoingToDoneSamples = len(doingToDone)
		out.CycleTime.DoingToDoneP50Hours = medianHours(doingToDone)

		list := make([]ActorStat, 0, len(actors))
		for _, a := range actors {
			list = append(list, *a)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Total != list[j].Total {
				return list[i].Total > list[j].Total
			}
			return list[i].Actor < list[j].Actor
		})
		out.ByActor = list
		return out, nil
	})
	if err != nil {
		return WorkspaceStats{}, err
	}
	return resAny.(WorkspaceStats), nil
}
