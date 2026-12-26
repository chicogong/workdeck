package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestV16TagsCategoryScoreCommentsAndInboxArchive(t *testing.T) {
	dir := t.TempDir()
	if err := initDir(dir); err != nil {
		t.Fatalf("initDir failed: %v", err)
	}

	// 1. Add idea with tags, category, score
	addedAny, err := Dispatch(dir, dir, Input{
		Action: "inbox.add",
		Actor:  "human",
		Proposal: Proposal{
			Body:    "Support structured tags and cross-state comments",
			Product: "workdeck",
		},
		Tags:     []string{"UX,ux", "v1.6"},
		Category: "feature",
		Score:    5,
	})
	if err != nil {
		t.Fatalf("inbox.add failed: %v", err)
	}
	rec := addedAny.(Record)
	if len(rec.Tags) != 2 || rec.Tags[0] != "ux" || rec.Tags[1] != "v1.6" {
		t.Fatalf("unexpected tags: %+v", rec.Tags)
	}
	if rec.Category != "feature" || rec.Score != 5 {
		t.Fatalf("unexpected category/score: %q / %d", rec.Category, rec.Score)
	}

	// 2. Filter inbox.list by --tag, --category, --min-score
	listAny, err := Dispatch(dir, dir, Input{
		Action:   "inbox.list",
		Tag:      "v1.6",
		Category: "feature",
		MinScore: 4,
	})
	if err != nil {
		t.Fatalf("inbox.list filter failed: %v", err)
	}
	if len(listAny.([]Record)) != 1 {
		t.Fatalf("expected 1 filtered idea, got %d", len(listAny.([]Record)))
	}

	// 3. Cross-state comment on inbox record + round-trip persistence
	cAny, err := Dispatch(dir, dir, Input{
		Action:      "comment",
		ID:          rec.ID,
		Actor:       "gemini",
		CommentKind: "review",
		Proposal:    Proposal{Body: "Reviewed YAML frontmatter compatibility with v1.5"},
	})
	if err != nil {
		t.Fatalf("comment failed: %v", err)
	}
	commented := cAny.(Record)
	if len(commented.Comments) != 1 || commented.Comments[0].Kind != "review" || commented.Comments[0].Actor != "gemini" {
		t.Fatalf("unexpected comments: %+v", commented.Comments)
	}

	// Verify YAML frontmatter round-trip
	raw, err := encode(commented)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	decoded, err := decode(raw)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(decoded.Comments) != 1 || decoded.Comments[0].Body != commented.Comments[0].Body {
		t.Fatalf("comment lost after round-trip: %+v", decoded.Comments)
	}

	// 4. inbox.archive dry-run and real archive
	dryAny, err := Dispatch(dir, dir, Input{Action: "inbox.archive", State: "inbox", OlderThan: "0d", DryRun: true})
	if err != nil {
		t.Fatalf("inbox.archive dry-run failed: %v", err)
	}
	if dryAny.(map[string]any)["count"].(int) != 1 {
		t.Fatalf("expected 1 dry-run archive candidate, got %+v", dryAny)
	}
	archAny, err := Dispatch(dir, dir, Input{Action: "inbox.archive", State: "inbox", OlderThan: "0d"})
	if err != nil {
		t.Fatalf("inbox.archive failed: %v", err)
	}
	moves := archAny.(map[string]any)["moves"].([]archiveMove)
	if len(moves) != 1 {
		t.Fatalf("expected 1 archived move, got %d", len(moves))
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(moves[0].To))); err != nil {
		t.Fatalf("archived file missing at %s: %v", moves[0].To, err)
	}
}
