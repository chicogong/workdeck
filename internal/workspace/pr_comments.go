package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type prMeta struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	IsDraft     bool   `json:"isDraft"`
	State       string `json:"state"`
	HeadRefName string `json:"headRefName"`
}

type prReviewComment struct {
	DatabaseID int64  `json:"databaseId"`
	Body       string `json:"body"`
	CreatedAt  string `json:"createdAt"`
	URL        string `json:"url"`
	Author     string `json:"author"`
}

type prReviewThread struct {
	ID           string            `json:"id"`
	Path         string            `json:"path"`
	Line         int               `json:"line,omitempty"`
	OriginalLine int               `json:"originalLine,omitempty"`
	IsResolved   bool              `json:"isResolved"`
	IsOutdated   bool              `json:"isOutdated"`
	Comments     []prReviewComment `json:"comments"`
}

type prIssueComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	URL       string `json:"url"`
	Author    string `json:"author"`
}

func resolveDocRepo(root, relPath string) (string, string, error) {
	absPath, err := sourceFile(root, relPath)
	if err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", filepath.Dir(absPath), "rev-parse", "--show-toplevel")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	b, err := cmd.Output()
	if err != nil {
		return "", "", errors.New("该文档不在 Git 仓库中")
	}
	repoTop := strings.TrimSpace(string(b))
	if realTop, err := filepath.EvalSymlinks(repoTop); err == nil {
		repoTop = realTop
	}
	if realAbs, err := filepath.EvalSymlinks(absPath); err == nil {
		absPath = realAbs
	}
	repoRel, err := filepath.Rel(repoTop, absPath)
	if err != nil || !filepath.IsLocal(repoRel) {
		return "", "", errors.New("无法解析文档在仓库中的相对路径")
	}
	return repoTop, filepath.ToSlash(repoRel), nil
}

func runGH(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return stdout.Bytes(), nil
}

func activeDocPR(ctx context.Context, repoTop string) (prMeta, string, error) {
	var pr prMeta
	b, err := runGH(ctx, repoTop, "pr", "view", "--json", "number,title,url,isDraft,state,headRefName")
	if err != nil {
		return pr, "", err
	}
	if err := json.Unmarshal(b, &pr); err != nil || pr.Number <= 0 {
		return pr, "", errors.New("当前分支没有关联的 PR")
	}
	repoBytes, err := runGH(ctx, repoTop, "repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner")
	if err != nil {
		return pr, "", err
	}
	slug := strings.TrimSpace(string(repoBytes))
	if !slugPattern.MatchString(slug) {
		return pr, "", errors.New("无法识别 GitHub 仓库标识")
	}
	return pr, slug, nil
}

type rawGraphQLThreads struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Data struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					Nodes []struct {
						ID           string `json:"id"`
						Path         string `json:"path"`
						Line         *int   `json:"line"`
						OriginalLine *int   `json:"originalLine"`
						IsResolved   bool   `json:"isResolved"`
						IsOutdated   bool   `json:"isOutdated"`
						Comments     struct {
							Nodes []struct {
								DatabaseID int64  `json:"databaseId"`
								Body       string `json:"body"`
								CreatedAt  string `json:"createdAt"`
								URL        string `json:"url"`
								Author     *struct {
									Login string `json:"login"`
								} `json:"author"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

func filterDocThreads(raw []byte, repoRelPath string) ([]prReviewThread, int, error) {
	var parsed rawGraphQLThreads
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, 0, err
	}
	if len(parsed.Errors) > 0 {
		return nil, 0, errors.New(parsed.Errors[0].Message)
	}
	threads := []prReviewThread{}
	unresolved := 0
	for _, n := range parsed.Data.Repository.PullRequest.ReviewThreads.Nodes {
		if filepath.ToSlash(n.Path) != repoRelPath {
			continue
		}
		t := prReviewThread{
			ID:         n.ID,
			Path:       n.Path,
			IsResolved: n.IsResolved,
			IsOutdated: n.IsOutdated,
			Comments:   []prReviewComment{},
		}
		if n.Line != nil {
			t.Line = *n.Line
		}
		if n.OriginalLine != nil {
			t.OriginalLine = *n.OriginalLine
		}
		for _, c := range n.Comments.Nodes {
			author := "ghost"
			if c.Author != nil && c.Author.Login != "" {
				author = c.Author.Login
			}
			t.Comments = append(t.Comments, prReviewComment{
				DatabaseID: c.DatabaseID,
				Body:       c.Body,
				CreatedAt:  c.CreatedAt,
				URL:        c.URL,
				Author:     author,
			})
		}
		if !t.IsResolved {
			unresolved++
		}
		threads = append(threads, t)
	}
	return threads, unresolved, nil
}

func parseIssueComments(raw []byte) ([]prIssueComment, error) {
	var items []struct {
		ID        int64  `json:"id"`
		Body      string `json:"body"`
		CreatedAt string `json:"created_at"`
		HTMLURL   string `json:"html_url"`
		User      *struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]prIssueComment, 0, len(items))
	for _, it := range items {
		author := "ghost"
		if it.User != nil && it.User.Login != "" {
			author = it.User.Login
		}
		out = append(out, prIssueComment{
			ID:        it.ID,
			Body:      it.Body,
			CreatedAt: it.CreatedAt,
			URL:       it.HTMLURL,
			Author:    author,
		})
	}
	return out, nil
}

func (l Location) docPRComments(relPath string) (any, error) {
	repoTop, repoRelPath, err := resolveDocRepo(l.Root, relPath)
	if err != nil {
		return map[string]any{"hasPR": false, "reason": err.Error()}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pr, slug, err := activeDocPR(ctx, repoTop)
	if err != nil {
		return map[string]any{"hasPR": false, "file": repoRelPath, "reason": err.Error()}, nil
	}
	owner, name, _ := strings.Cut(slug, "/")
	const query = `query($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      reviewThreads(first: 100) {
        nodes {
          id
          path
          line
          originalLine
          isResolved
          isOutdated
          comments(first: 50) {
            nodes {
              databaseId
              body
              createdAt
              url
              author { login }
            }
          }
        }
      }
    }
  }
}`
	gqlOut, err := runGH(ctx, repoTop, "api", "graphql",
		"-f", "query="+query,
		"-f", "owner="+owner,
		"-f", "repo="+name,
		"-F", "number="+strconv.Itoa(pr.Number),
	)
	if err != nil {
		return nil, fmt.Errorf("读取 PR 行内评论失败: %w", err)
	}
	threads, unresolved, err := filterDocThreads(gqlOut, repoRelPath)
	if err != nil {
		return nil, fmt.Errorf("解析 PR 行内评论失败: %w", err)
	}
	issueOut, err := runGH(ctx, repoTop, "api", fmt.Sprintf("repos/%s/issues/%d/comments?per_page=50", slug, pr.Number))
	if err != nil {
		return nil, fmt.Errorf("读取 PR 主评论区失败: %w", err)
	}
	issueComments, err := parseIssueComments(issueOut)
	if err != nil {
		return nil, fmt.Errorf("解析 PR 主评论区失败: %w", err)
	}
	return map[string]any{
		"hasPR":         true,
		"repo":          slug,
		"pr":            pr,
		"file":          repoRelPath,
		"unresolved":    unresolved,
		"threads":       threads,
		"issueComments": issueComments,
	}, nil
}

func (l Location) docPRComment(relPath, note, replyToID string) (any, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, errors.New("请输入评论内容")
	}
	repoTop, _, err := resolveDocRepo(l.Root, relPath)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pr, slug, err := activeDocPR(ctx, repoTop)
	if err != nil {
		return nil, fmt.Errorf("当前分支未找到关联 PR: %w", err)
	}
	replyToID = strings.TrimSpace(replyToID)
	var endpoint string
	if replyToID != "" {
		if _, err := strconv.ParseInt(replyToID, 10, 64); err != nil {
			return nil, errors.New("回复目标评论编号无效")
		}
		endpoint = fmt.Sprintf("repos/%s/pulls/%d/comments/%s/replies", slug, pr.Number, replyToID)
	} else {
		endpoint = fmt.Sprintf("repos/%s/issues/%d/comments", slug, pr.Number)
	}
	out, err := runGH(ctx, repoTop, "api", "-X", "POST", endpoint, "-f", "body="+note)
	if err != nil {
		return nil, fmt.Errorf("提交 PR 评论失败: %w", err)
	}
	var created map[string]any
	if err := json.Unmarshal(out, &created); err != nil {
		return map[string]any{"ok": true}, nil
	}
	return created, nil
}

func (l Location) docPRResolve(relPath, threadID, state string) (any, error) {
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil, errors.New("缺少评审线程编号")
	}
	var mutation string
	switch state {
	case "", "resolved":
		mutation = `mutation($id: ID!) { resolveReviewThread(input: {threadId: $id}) { thread { id isResolved } } }`
	case "unresolved":
		mutation = `mutation($id: ID!) { unresolveReviewThread(input: {threadId: $id}) { thread { id isResolved } } }`
	default:
		return nil, errors.New("状态须为 resolved 或 unresolved")
	}
	repoTop, _, err := resolveDocRepo(l.Root, relPath)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := runGH(ctx, repoTop, "api", "graphql", "-f", "query="+mutation, "-f", "id="+threadID)
	if err != nil {
		return nil, fmt.Errorf("更新评审线程状态失败: %w", err)
	}
	var resp map[string]any
	if err := json.Unmarshal(out, &resp); err != nil {
		return map[string]any{"ok": true}, nil
	}
	return resp, nil
}
