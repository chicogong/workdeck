package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDocRepoSubRepoAndTraversalGuard(t *testing.T) {
	ws := t.TempDir()
	subRepo := filepath.Join(ws, "experiments", "demo")
	docDir := filepath.Join(subRepo, "docs")
	if err := os.MkdirAll(docDir, 0700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, subRepo, "init", "-b", "main")
	docFile := filepath.Join(docDir, "rfc.md")
	if err := os.WriteFile(docFile, []byte("# RFC\n"), 0600); err != nil {
		t.Fatal(err)
	}

	repoTop, repoRel, err := resolveDocRepo(ws, "experiments/demo/docs/rfc.md")
	if err != nil {
		t.Fatalf("resolveDocRepo failed: %v", err)
	}
	wantTop, _ := filepath.EvalSymlinks(subRepo)
	if repoTop != wantTop {
		t.Fatalf("expected sub-repo top %q, got %q", wantTop, repoTop)
	}
	if repoRel != "docs/rfc.md" {
		t.Fatalf("expected repoRel docs/rfc.md, got %q", repoRel)
	}

	if _, _, err := resolveDocRepo(ws, filepath.Join("..", "outside.md")); err == nil {
		t.Fatal("expected parent traversal path to be rejected")
	}
}

func TestFilterDocThreadsAndParseIssueComments(t *testing.T) {
	rawGQL := []byte(`{
  "data": {
    "repository": {
      "pullRequest": {
        "reviewThreads": {
          "nodes": [
            {
              "id": "PRRT_1",
              "path": "docs/rfc.md",
              "line": 42,
              "originalLine": 40,
              "isResolved": false,
              "isOutdated": true,
              "comments": {
                "nodes": [
                  {
                    "databaseId": 1001,
                    "body": "这里建议补充超时策略",
                    "createdAt": "2026-12-08T10:00:00Z",
                    "url": "https://example.invalid/pr/1",
                    "author": {"login": "alice"}
                  }
                ]
              }
            },
            {
              "id": "PRRT_2",
              "path": "docs/other.md",
              "line": 10,
              "isResolved": false,
              "isOutdated": false,
              "comments": {"nodes": []}
            },
            {
              "id": "PRRT_3",
              "path": "docs/rfc.md",
              "line": 12,
              "isResolved": true,
              "isOutdated": false,
              "comments": {"nodes": []}
            }
          ]
        }
      }
    }
  }
}`)
	threads, unresolved, err := filterDocThreads(rawGQL, "docs/rfc.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 2 || unresolved != 1 {
		t.Fatalf("expected 2 matching threads and 1 unresolved, got %d and %d", len(threads), unresolved)
	}
	if !threads[0].IsOutdated || threads[0].Line != 42 || threads[0].Comments[0].Author != "alice" {
		t.Fatalf("unexpected thread[0]: %+v", threads[0])
	}

	rawIssues := []byte(`[{"id":2001,"body":"整体方案 LGTM","created_at":"2026-12-08T11:00:00Z","html_url":"https://example.invalid/pr/1#c2001","user":{"login":"bob"}}]`)
	issueComments, err := parseIssueComments(rawIssues)
	if err != nil {
		t.Fatal(err)
	}
	if len(issueComments) != 1 || issueComments[0].Author != "bob" || issueComments[0].Body != "整体方案 LGTM" {
		t.Fatalf("unexpected issueComments: %+v", issueComments)
	}
}

func TestDocPRCommentsGracefulFallbackWithoutPR(t *testing.T) {
	ws := t.TempDir()
	docPath := filepath.Join(ws, "docs", "note.md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte("# Note\n"), 0600); err != nil {
		t.Fatal(err)
	}
	loc := Location{Root: ws, Data: filepath.Join(ws, ".workdeck")}
	out, err := loc.docPRComments("docs/note.md")
	if err != nil {
		t.Fatalf("expected graceful fallback without error, got %v", err)
	}
	m := out.(map[string]any)
	if m["hasPR"].(bool) {
		t.Fatalf("expected hasPR=false outside git repo, got %+v", m)
	}
}
