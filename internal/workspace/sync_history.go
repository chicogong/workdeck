package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// SyncHistoryCommit represents one parsed commit from the `.workdeck/` Git log,
// supporting both new zero-token structured commits and legacy `sync: ...` commits.
type SyncHistoryCommit struct {
	SHA          string                  `json:"sha"`
	ShortSHA     string                  `json:"short_sha"`
	Subject      string                  `json:"subject"`
	DisplayTitle string                  `json:"display_title"`
	Body         string                  `json:"body,omitempty"`
	Outcome      []string                `json:"outcome,omitempty"`
	AuthorName   string                  `json:"author_name"`
	AuthorEmail  string                  `json:"author_email"`
	Actor        string                  `json:"actor"`
	CoAuthors    []string                `json:"co_authors,omitempty"`
	CommittedAt  string                  `json:"committed_at"`
	Action       string                  `json:"action,omitempty"`
	Product      string                  `json:"product,omitempty"`
	RecordIDs    []string                `json:"record_ids,omitempty"`
	DeepLink     string                  `json:"deep_link,omitempty"`
	WebURL       string                  `json:"web_url,omitempty"`
	Structured   bool                    `json:"structured"`
	Pushed       bool                    `json:"pushed"`
	Files        []SyncHistoryFileChange `json:"files,omitempty"`
}

// SyncHistoryFileChange represents a single changed file in a commit.
type SyncHistoryFileChange struct {
	Status string `json:"status"`
	Path   string `json:"path"`
}

// SyncHistoryActorStat aggregates commit counts and products per contributor.
type SyncHistoryActorStat struct {
	Actor    string   `json:"actor"`
	Count    int      `json:"count"`
	LastAt   string   `json:"last_at"`
	Products []string `json:"products,omitempty"`
}

// SyncHistoryResponse is returned by `sync history` / `/api/sync?state=history`.
type SyncHistoryResponse struct {
	Sync            GitSyncStatus          `json:"sync"`
	HookMessage     string                 `json:"hook_message,omitempty"`
	Branch          string                 `json:"branch"`
	WebURL          string                 `json:"web_url,omitempty"`
	GitHubOwner     string                 `json:"github_owner,omitempty"`
	AheadCount      int                    `json:"ahead_count"`
	HookInstalled   bool                   `json:"hook_installed"`
	HookManaged     bool                   `json:"hook_managed"`
	TotalCommits    int                    `json:"total_commits"`
	StructuredCount int                    `json:"structured_count"`
	LegacyCount     int                    `json:"legacy_count"`
	Actors          []SyncHistoryActorStat `json:"actors"`
	Commits         []SyncHistoryCommit    `json:"commits"`
}

var (
	recordIDPattern    = regexp.MustCompile(`\b(TASK|TODO|IDEA|INBOX|SCHED|NOTICE)-[a-zA-Z0-9]+\b`)
	githubOwnerPattern = regexp.MustCompile(`github\.com[:/]([A-Za-z0-9_.-]+)/`)
)

func extractGitHubOwner(remoteURL string) string {
	m := githubOwnerPattern.FindStringSubmatch(strings.TrimSpace(remoteURL))
	if len(m) >= 2 {
		return m[1]
	}
	return ""
}

func gitSyncHistory(dir string, git func(args ...string) (string, error)) (*SyncHistoryResponse, error) {
	branch, _ := git("rev-parse", "--abbrev-ref", "HEAD")
	remoteURL, rerr := git("remote", "get-url", "origin")
	if rerr != nil || remoteURL == "" {
		if remotes, err2 := git("remote"); err2 == nil && remotes != "" {
			remoteURL, _ = git("remote", "get-url", strings.Fields(remotes)[0])
		}
	}
	webURL := remoteToWebURL(remoteURL)
	githubOwner := extractGitHubOwner(remoteURL)

	// Determine unpushed commit SHAs (ahead of upstream).
	unpushed := map[string]bool{}
	if aheadList, err := git("rev-list", "@{u}..HEAD"); err == nil && aheadList != "" {
		for _, sha := range strings.Split(aheadList, "\n") {
			sha = strings.TrimSpace(sha)
			if sha != "" {
				unpushed[sha] = true
			}
		}
	}

	st := gitSyncStatus(dir)
	hookSt, _ := gitSyncHooksStatus(dir, git)
	hookInstalled, _ := hookSt["installed"].(bool)
	msg, _ := hookSt["message"].(string)
	hookManaged, _ := hookSt["managed"].(bool)

	const recSep = "---WORKDECK-COMMIT-SEP---"
	const fieldSep = "\x1f"
	format := recSep + "%n%H" + fieldSep + "%h" + fieldSep + "%aI" + fieldSep + "%an" + fieldSep + "%ae" + fieldSep + "%s" + fieldSep + "%b" + fieldSep
	rawLog, err := git("log", "-n", "80", "--name-status", "--format="+format)
	if err != nil {
		// Empty repo with no commits yet
		return &SyncHistoryResponse{Sync: st, HookMessage: msg,
			Branch:        branch,
			WebURL:        webURL,
			GitHubOwner:   githubOwner,
			AheadCount:    len(unpushed),
			HookInstalled: hookInstalled,
			HookManaged:   hookManaged,
			Actors:        []SyncHistoryActorStat{},
			Commits:       []SyncHistoryCommit{},
		}, nil
	}

	chunks := strings.Split(rawLog, recSep)
	commits := make([]SyncHistoryCommit, 0, len(chunks))
	actorMap := map[string]*SyncHistoryActorStat{}
	actorProds := map[string]map[string]bool{}
	structuredCount := 0
	legacyCount := 0

	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		parts := strings.SplitN(chunk, fieldSep, 8)
		if len(parts) < 7 {
			continue
		}
		sha := strings.TrimSpace(parts[0])
		shortSHA := strings.TrimSpace(parts[1])
		committedAt := strings.TrimSpace(parts[2])
		authorName := strings.TrimSpace(parts[3])
		authorEmail := strings.TrimSpace(parts[4])
		subject := strings.TrimSpace(parts[5])
		body := strings.TrimSpace(parts[6])
		filesRaw := ""
		if len(parts) >= 8 {
			filesRaw = strings.TrimSpace(parts[7])
		}

		var files []SyncHistoryFileChange
		for _, line := range strings.Split(filesRaw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			fields := strings.Split(line, "\t")
			if len(fields) >= 2 {
				status := strings.TrimSpace(fields[0])
				path := strings.TrimSpace(fields[len(fields)-1])
				files = append(files, SyncHistoryFileChange{Status: status, Path: path})
			}
		}

		c := parseCommitEntry(dir, sha, shortSHA, committedAt, authorName, authorEmail, subject, body, files, webURL, st.HasUpstream && !unpushed[sha])
		if c.Structured {
			structuredCount++
		} else {
			legacyCount++
		}
		commits = append(commits, c)

		actorKey := c.Actor
		if actorKey == "" {
			actorKey = "human"
		}
		st, ok := actorMap[actorKey]
		if !ok {
			st = &SyncHistoryActorStat{Actor: actorKey, LastAt: c.CommittedAt}
			actorMap[actorKey] = st
			actorProds[actorKey] = map[string]bool{}
		}
		st.Count++
		if c.Product != "" {
			actorProds[actorKey][c.Product] = true
		}
	}

	actors := make([]SyncHistoryActorStat, 0, len(actorMap))
	for k, st := range actorMap {
		for p := range actorProds[k] {
			st.Products = append(st.Products, p)
		}
		sort.Strings(st.Products)
		actors = append(actors, *st)
	}
	sort.Slice(actors, func(i, j int) bool {
		if actors[i].Count != actors[j].Count {
			return actors[i].Count > actors[j].Count
		}
		return actors[i].Actor < actors[j].Actor
	})

	return &SyncHistoryResponse{Sync: st, HookMessage: msg,
		Branch:          branch,
		WebURL:          webURL,
		GitHubOwner:     githubOwner,
		AheadCount:      len(unpushed),
		HookInstalled:   hookInstalled,
		HookManaged:     hookManaged,
		TotalCommits:    len(commits),
		StructuredCount: structuredCount,
		LegacyCount:     legacyCount,
		Actors:          actors,
		Commits:         commits,
	}, nil
}

func parseCommitEntry(
	dir, sha, shortSHA, committedAt, authorName, authorEmail, subject, body string,
	files []SyncHistoryFileChange,
	repoWebURL string,
	pushed bool,
) SyncHistoryCommit {
	c := SyncHistoryCommit{
		SHA:          sha,
		ShortSHA:     shortSHA,
		Subject:      subject,
		DisplayTitle: subject,
		Body:         body,
		AuthorName:   authorName,
		AuthorEmail:  authorEmail,
		CommittedAt:  committedAt,
		Pushed:       pushed,
		Files:        files,
	}
	if repoWebURL != "" && sha != "" {
		c.WebURL = strings.TrimRight(repoWebURL, "/") + "/commit/" + sha
	}

	recordSet := map[string]bool{}
	addRecord := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !recordSet[id] {
			recordSet[id] = true
			c.RecordIDs = append(c.RecordIDs, id)
		}
	}

	inOutcome := false
	for _, rawLine := range strings.Split(body, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			inOutcome = false
			continue
		}
		if line == "Outcome:" || line == "Changes:" {
			inOutcome = true
			continue
		}
		if strings.HasPrefix(line, "WorkDeck-Record:") {
			inOutcome = false
			c.Structured = true
			for _, tok := range strings.Split(strings.TrimPrefix(line, "WorkDeck-Record:"), ",") {
				addRecord(tok)
			}
			continue
		}
		if strings.HasPrefix(line, "WorkDeck-Product:") {
			inOutcome = false
			c.Structured = true
			c.Product = strings.TrimSpace(strings.TrimPrefix(line, "WorkDeck-Product:"))
			continue
		}
		if strings.HasPrefix(line, "WorkDeck-Action:") {
			inOutcome = false
			c.Structured = true
			c.Action = strings.TrimSpace(strings.TrimPrefix(line, "WorkDeck-Action:"))
			continue
		}
		if strings.HasPrefix(line, "WorkDeck-Actor:") {
			inOutcome = false
			c.Structured = true
			c.Actor = strings.TrimSpace(strings.TrimPrefix(line, "WorkDeck-Actor:"))
			continue
		}
		if strings.HasPrefix(line, "Open:") {
			inOutcome = false
			val := strings.TrimSpace(strings.TrimPrefix(line, "Open:"))
			if strings.HasPrefix(val, "workdeck://") {
				c.DeepLink = val
			}
			continue
		}
		if strings.HasPrefix(line, "Co-Authored-By:") {
			inOutcome = false
			val := strings.TrimSpace(strings.TrimPrefix(line, "Co-Authored-By:"))
			if val != "" {
				c.CoAuthors = append(c.CoAuthors, val)
			}
			continue
		}
		if inOutcome && strings.HasPrefix(line, "- ") {
			c.Outcome = append(c.Outcome, strings.TrimSpace(strings.TrimPrefix(line, "- ")))
		}
	}

	// Extract record IDs from subject and changed file paths (great for legacy commits!).
	for _, m := range recordIDPattern.FindAllString(subject, -1) {
		addRecord(m)
	}
	for _, f := range files {
		for _, m := range recordIDPattern.FindAllString(f.Path, -1) {
			addRecord(m)
		}
	}

	// Enrich legacy commits with live record metadata from disk when available.
	if !c.Structured {
		c.Action = inferLegacyAction(subject, files)
		if len(c.RecordIDs) > 3 {
			c.DisplayTitle = summarizeBulkLegacyCommit(c.RecordIDs)
		} else if len(c.RecordIDs) > 0 {
			if metaTitle, metaProduct, metaActor := readRecordBriefFromDisk(dir, c.RecordIDs[0]); metaTitle != "" {
				if c.Product == "" {
					c.Product = metaProduct
				}
				if c.Actor == "" && metaActor != "" {
					c.Actor = metaActor
				}
				if len(c.RecordIDs) == 1 {
					c.DisplayTitle = metaTitle
				} else {
					c.DisplayTitle = fmt.Sprintf("%s 等 %d 条记录变更", metaTitle, len(c.RecordIDs))
				}
				if c.DeepLink == "" {
					c.DeepLink = "workdeck://record/" + c.RecordIDs[0]
				}
			}
		}
	}

	// Final actor fallback.
	if c.Actor == "" {
		c.Actor = inferActorFromAuthor(authorName, authorEmail)
	}
	if c.DeepLink == "" && len(c.RecordIDs) > 0 {
		c.DeepLink = "workdeck://record/" + c.RecordIDs[0]
	}

	return c
}

func summarizeBulkLegacyCommit(recordIDs []string) string {
	counts := map[string]int{}
	for _, id := range recordIDs {
		upper := strings.ToUpper(id)
		switch {
		case strings.HasPrefix(upper, "IDEA-") || strings.HasPrefix(upper, "INBOX-"):
			counts["inbox"]++
		case strings.HasPrefix(upper, "TASK-"):
			counts["tasks"]++
		case strings.HasPrefix(upper, "TODO-"):
			counts["todos"]++
		case strings.HasPrefix(upper, "SCHED-"):
			counts["schedules"]++
		case strings.HasPrefix(upper, "NOTICE-"):
			counts["notices"]++
		default:
			counts["other"]++
		}
	}
	type kv struct {
		k string
		v int
	}
	var pairs []kv
	for k, v := range counts {
		pairs = append(pairs, kv{k: k, v: v})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].v != pairs[j].v {
			return pairs[i].v > pairs[j].v
		}
		return pairs[i].k < pairs[j].k
	})
	if len(pairs) == 0 {
		return fmt.Sprintf("批量同步 %d 条记录", len(recordIDs))
	}
	parts := make([]string, 0, len(pairs))
	for _, kv := range pairs {
		parts = append(parts, fmt.Sprintf("%s %d", kv.k, kv.v))
	}
	return fmt.Sprintf("批量同步 %d 条记录（%s）", len(recordIDs), strings.Join(parts, " · "))
}

func inferLegacyAction(subject string, files []SyncHistoryFileChange) string {
	lower := strings.ToLower(subject)
	switch {
	case strings.Contains(lower, "accept"):
		return "accept"
	case strings.Contains(lower, "report"):
		return "report"
	case strings.Contains(lower, "reopen"):
		return "reopen"
	case strings.Contains(lower, "add") || strings.Contains(lower, "create"):
		return "create"
	default:
		if len(files) > 0 && strings.HasPrefix(files[0].Status, "A") {
			return "create"
		}
		return "sync"
	}
}

func inferActorFromAuthor(name, email string) string {
	combined := strings.ToLower(name + " " + email)
	switch {
	case strings.Contains(combined, "grok-build"):
		return "grok-build"
	case strings.Contains(combined, "grok"):
		return "grok-bot"
	case strings.Contains(combined, "gemini"):
		return "gemini"
	case strings.Contains(combined, "agy") || strings.Contains(combined, "antigravity"):
		return "agy"
	case strings.Contains(combined, "codex"):
		return "codex"
	case strings.Contains(combined, "claude"):
		return "claude"
	case strings.Contains(combined, "cursor"):
		return "cursor"
	case strings.Contains(combined, "opencode"):
		return "opencode"
	default:
		return "human"
	}
}

func readRecordBriefFromDisk(dir, id string) (title, product, actor string) {
	candidates := []string{
		filepath.Join(dir, "tasks", id+".md"),
		filepath.Join(dir, "todos", id+".md"),
		filepath.Join(dir, "inbox", id+".md"),
		filepath.Join(dir, "archive", id+".md"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		// Lightweight frontmatter scan (zero extra allocations).
		lines := strings.SplitN(string(data), "\n", 45)
		inFM := false
		for _, raw := range lines {
			line := strings.TrimSpace(raw)
			if line == "---" {
				if !inFM {
					inFM = true
					continue
				}
				break
			}
			if !inFM {
				continue
			}
			if strings.HasPrefix(line, "title:") && title == "" {
				title = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "title:")), `"'`)
			} else if strings.HasPrefix(line, "product:") && product == "" {
				product = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "product:")), `"'`)
			} else if strings.HasPrefix(line, "assignee:") && actor == "" {
				actor = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "assignee:")), `"'`)
			} else if strings.HasPrefix(line, "reporter:") && actor == "" {
				actor = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "reporter:")), `"'`)
			}
		}
		if title != "" {
			return title, product, actor
		}
	}
	return "", "", ""
}
