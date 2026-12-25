package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type stagedRecordChange struct {
	code       string
	path       string
	rec        Record
	decoded    bool
	verb       string
	icon       string
	signalRank int
	actor      string
	reviewer   string
	outcome    string
	deepLink   string
	webLink    string
}

func classifyRecordChange(code string, r Record) (verb, icon string, rank int) {
	lastAction := ""
	if len(r.History) > 0 {
		lastAction = strings.ToLower(strings.TrimSpace(r.History[len(r.History)-1].Action))
	}
	state := strings.ToLower(strings.TrimSpace(r.State))
	switch {
	case lastAction == "accept" || lastAction == "auto-done" || lastAction == "complete" || state == "done" || state == "completed":
		return "ship", "✓", 100
	case lastAction == "report" || state == "verify":
		return "verify", "◎", 90
	case lastAction == "reopen":
		return "reopen", "↩", 85
	case lastAction == "block" || state == "blocked":
		return "block", "⚠", 80
	case lastAction == "claim" || lastAction == "progress" || state == "doing":
		return "wip", "▶", 70
	case lastAction == "plan" || lastAction == "approve" || state == "review":
		return "plan", "◇", 65
	case lastAction == "cancel" || state == "canceled":
		return "cancel", "×", 25
	case strings.HasPrefix(r.ID, "TASK-"):
		if strings.HasPrefix(code, "A") {
			return "task", "+", 60
		}
		return "task", "~", 55
	case strings.HasPrefix(r.ID, "TODO-"):
		if strings.HasPrefix(code, "A") {
			return "todo", "+", 50
		}
		return "todo", "~", 45
	case strings.HasPrefix(r.ID, "IDEA-"):
		if strings.HasPrefix(code, "A") {
			return "idea", "+", 40
		}
		return "idea", "~", 35
	case strings.HasPrefix(r.ID, "SCHED-"):
		return "sched", "↻", 30
	case strings.HasPrefix(r.ID, "NOTICE-"):
		return "notice", "!", 28
	default:
		return "sync", "~", 10
	}
}

func resolvePrimaryActor(r Record) string {
	if len(r.History) > 0 {
		for i := len(r.History) - 1; i >= 0; i-- {
			a := strings.TrimSpace(r.History[i].Actor)
			if a != "" && a != "workdeck" && a != "scheduler" {
				return a
			}
		}
	}
	for _, candidate := range []string{r.Owner, r.ReportBy, r.Assignee, r.Reporter} {
		if c := strings.TrimSpace(candidate); c != "" {
			return c
		}
	}
	return ""
}

func extractOutcomeLine(r Record) string {
	if len(r.History) > 0 {
		if note := singleLineTrim(r.History[len(r.History)-1].Note, 110); note != "" {
			return note
		}
	}
	if report := singleLineTrim(r.Report, 110); report != "" {
		return report
	}
	if dec := singleLineTrim(r.DecisionReason, 110); dec != "" {
		return dec
	}
	return ""
}

func singleLineTrim(raw string, maxRunes int) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		s = strings.TrimLeft(s, "#-*•> ")
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		return truncateRunes(s, maxRunes)
	}
	return ""
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	out := make([]rune, 0, maxRunes)
	for _, r := range s {
		if len(out) >= maxRunes-1 {
			break
		}
		out = append(out, r)
	}
	return string(out) + "…"
}

func cleanRecordTitle(title string) string {
	s := strings.TrimSpace(title)
	// Strip up to 2 leading [P1] / [product] prefixes for cleaner commit subjects.
	for i := 0; i < 2; i++ {
		if strings.HasPrefix(s, "[") {
			if idx := strings.Index(s, "]"); idx > 1 && idx < 24 {
				rest := strings.TrimSpace(s[idx+1:])
				if rest != "" {
					s = rest
					continue
				}
			}
		}
		break
	}
	return s
}

func recordDeepLink(r Record) string {
	if r.State == "verify" || r.State == "review" {
		return "workdeck://verify/" + r.ID
	}
	return "workdeck://record/" + r.ID
}

func formatCoAuthorDisplay(actor string) string {
	lower := strings.ToLower(strings.TrimSpace(actor))
	switch lower {
	case "grok-bot":
		return "Grok Bot"
	case "grok-build":
		return "Grok Build"
	case "grok":
		return "Grok"
	case "gemini":
		return "Gemini"
	case "agy":
		return "Antigravity (Gemini)"
	case "codex":
		return "Codex"
	case "codex-dev":
		return "Codex Dev"
	case "codex-qa":
		return "Codex QA"
	case "claude", "claude-code":
		return "Claude Code"
	case "cursor":
		return "Cursor"
	case "opencode":
		return "OpenCode"
	default:
		parts := strings.FieldsFunc(actor, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
		for i, p := range parts {
			if len(p) > 0 {
				parts[i] = strings.ToUpper(p[:1]) + p[1:]
			}
		}
		if len(parts) == 0 {
			return actor
		}
		return strings.Join(parts, " ")
	}
}

func isAgentCoAuthor(actor string) bool {
	lower := strings.ToLower(strings.TrimSpace(actor))
	if lower == "" {
		return false
	}
	switch lower {
	case "human", "user", "owner", "workdeck", "scheduler", "launchd":
		return false
	default:
		return true
	}
}

func sanitizeActorEmailLocal(actor string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(actor)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "agent"
	}
	return b.String()
}

func isRecordMarkdownPath(path string) bool {
	if !strings.HasSuffix(path, ".md") {
		return false
	}
	for _, prefix := range []string{"tasks/", "todos/", "inbox/", "schedules/", "notices/", "catalog/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// buildSyncCommitMessage builds a deterministic, zero-token semantic commit
// message for .workdeck auto-sync commits, with itemized outcomes, workdeck://
// deep links, optional GitHub HTTPS blob links, and standard Git Trailers.
func buildSyncCommitMessage(dir, nameStatus, webURL, branch string) (subject string, fullMessage string) {
	compactSummary := summarizeStagedChanges(nameStatus)
	var changes []stagedRecordChange
	var otherPaths []string

	for _, rawLine := range strings.Split(nameStatus, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			fields = strings.Fields(line)
		}
		if len(fields) < 2 {
			continue
		}
		code := strings.TrimSpace(fields[0])
		path := filepath.ToSlash(strings.TrimSpace(fields[len(fields)-1]))
		if !isRecordMarkdownPath(path) {
			otherPaths = append(otherPaths, code+" "+path)
			continue
		}
		ch := stagedRecordChange{
			code: code,
			path: path,
		}
		if !strings.HasPrefix(code, "D") {
			if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path))); err == nil {
				if rec, derr := decode(b); derr == nil {
					ch.rec = rec
					ch.decoded = true
					ch.verb, ch.icon, ch.signalRank = classifyRecordChange(code, rec)
					ch.actor = resolvePrimaryActor(rec)
					ch.reviewer = strings.TrimSpace(rec.Reviewer)
					if ch.reviewer == "" {
						ch.reviewer = strings.TrimSpace(rec.Verifier)
					}
					ch.outcome = extractOutcomeLine(rec)
					ch.deepLink = recordDeepLink(rec)
					if webURL != "" && branch != "" {
						ch.webLink = strings.TrimRight(webURL, "/") + "/blob/" + branch + "/" + path
					}
				}
			}
		}
		if !ch.decoded {
			id := strings.TrimSuffix(filepath.Base(path), ".md")
			ch.rec = Record{ID: id, Title: id}
			if strings.HasPrefix(code, "D") {
				ch.verb, ch.icon, ch.signalRank = "remove", "-", 15
			} else {
				ch.verb, ch.icon, ch.signalRank = "sync", "~", 10
			}
		}
		changes = append(changes, ch)
	}

	if len(changes) == 0 {
		return compactSummary, compactSummary
	}

	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].signalRank != changes[j].signalRank {
			return changes[i].signalRank > changes[j].signalRank
		}
		if changes[i].rec.Updated != changes[j].rec.Updated {
			return changes[i].rec.Updated > changes[j].rec.Updated
		}
		return changes[i].rec.ID < changes[j].rec.ID
	})

	primary := changes[0]
	primaryTitle := truncateRunes(cleanRecordTitle(primary.rec.Title), 48)
	scope := strings.TrimSpace(primary.rec.Product)

	if len(changes) == 1 {
		if scope != "" {
			subject = fmt.Sprintf("%s(%s): %s [%s]", primary.verb, scope, primaryTitle, primary.rec.ID)
		} else {
			subject = fmt.Sprintf("%s: %s [%s]", primary.verb, primaryTitle, primary.rec.ID)
		}
	} else {
		rest := len(changes) - 1
		if scope != "" {
			subject = fmt.Sprintf("%s(%s): %s (+%d more)", primary.verb, scope, primaryTitle, rest)
		} else {
			subject = fmt.Sprintf("%s: %s (+%d more)", primary.verb, primaryTitle, rest)
		}
	}

	var b strings.Builder
	b.WriteString(subject)
	b.WriteString("\n\n")
	b.WriteString("Summary: ")
	b.WriteString(compactSummary)
	b.WriteString("\n\n")

	const maxItems = 15
	for i, ch := range changes {
		if i >= maxItems {
			fmt.Fprintf(&b, "... and %d more record changes\n", len(changes)-maxItems)
			break
		}
		prodTag := ""
		if p := strings.TrimSpace(ch.rec.Product); p != "" {
			prodTag = " (" + p + ")"
		}
		actorTag := ""
		if ch.actor != "" {
			actorTag = " — @" + ch.actor
		}
		fmt.Fprintf(&b, "- [%s %s] [%s]%s %s%s\n", ch.icon, ch.verb, ch.rec.ID, prodTag, truncateRunes(cleanRecordTitle(ch.rec.Title), 80), actorTag)
		if ch.outcome != "" {
			fmt.Fprintf(&b, "  > %s\n", ch.outcome)
		}
		if ch.deepLink != "" {
			fmt.Fprintf(&b, "  Open: %s\n", ch.deepLink)
		}
		if ch.webLink != "" {
			fmt.Fprintf(&b, "  Web:  %s\n", ch.webLink)
		}
	}

	if len(otherPaths) > 0 {
		limit := len(otherPaths)
		if limit > 5 {
			limit = 5
		}
		b.WriteString("\nAssets/Config: ")
		b.WriteString(strings.Join(otherPaths[:limit], ", "))
		if len(otherPaths) > limit {
			fmt.Fprintf(&b, " (+%d more)", len(otherPaths)-limit)
		}
		b.WriteString("\n")
	}

	// Standard Git Trailers block
	var recordIDs, products, actors, reviewers []string
	addUnique := func(dst *[]string, v string) {
		v = strings.TrimSpace(v)
		if v == "" || slices.Contains(*dst, v) {
			return
		}
		*dst = append(*dst, v)
	}
	for _, ch := range changes {
		if len(recordIDs) < 10 {
			addUnique(&recordIDs, ch.rec.ID)
		}
		addUnique(&products, ch.rec.Product)
		addUnique(&actors, ch.actor)
		addUnique(&reviewers, ch.reviewer)
	}
	sort.Strings(products)
	sort.Strings(actors)
	sort.Strings(reviewers)

	b.WriteString("\n")
	if len(recordIDs) > 0 {
		fmt.Fprintf(&b, "WorkDeck-Records: %s\n", strings.Join(recordIDs, ", "))
	}
	if len(products) > 0 {
		fmt.Fprintf(&b, "WorkDeck-Products: %s\n", strings.Join(products, ", "))
	}
	if len(actors) > 0 {
		fmt.Fprintf(&b, "WorkDeck-Actors: %s\n", strings.Join(actors, ", "))
	}
	if len(reviewers) > 0 {
		fmt.Fprintf(&b, "WorkDeck-Reviewers: %s\n", strings.Join(reviewers, ", "))
	}
	if primary.deepLink != "" {
		fmt.Fprintf(&b, "WorkDeck-Link: %s\n", primary.deepLink)
	}
	for _, a := range actors {
		if isAgentCoAuthor(a) {
			fmt.Fprintf(&b, "Co-Authored-By: %s <%s@agents.workdeck.local>\n", formatCoAuthorDisplay(a), sanitizeActorEmailLocal(a))
		}
	}

	return subject, strings.TrimRight(b.String(), "\n")
}
