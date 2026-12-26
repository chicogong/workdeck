package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	workdeck "workdeck.local/workdeck"
	"workdeck.local/workdeck/internal/workspace"
)

var allowedAttachmentExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".gif":  true,
}

func serveAttachment(w http.ResponseWriter, r *http.Request, dir string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/attachments/")
	if name == "" || strings.HasPrefix(name, ".") || strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if !allowedAttachmentExts[ext] {
		http.NotFound(w, r)
		return
	}
	baseDir := filepath.Join(dir, "attachments")
	realBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(realBase, name)
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rel, err := filepath.Rel(realBase, realTarget)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(realTarget)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, realTarget)
}

// Only read-only dashboard requests share decoded Markdown. Hash the bytes
// under the store lock so external edits with unchanged timestamps are visible.
type briefCache struct {
	snapshot         string
	catalogStamp     string
	memoriesStamp    string
	openNoticeStamp  string
	lastFingerprint  string
	nextTimeBoundary time.Time
	mu               sync.Mutex
	previous         map[[sha256.Size]byte]workspace.Record
}

func recordIDsStamp(v any) string {
	recs, ok := v.([]workspace.Record)
	if !ok || len(recs) == 0 {
		return ""
	}
	ids := make([]string, len(recs))
	for i, r := range recs {
		ids[i] = r.ID
	}
	return strings.Join(ids, ",")
}

// earliestTimeBoundary finds the soonest future timestamp (snoozed notice
// expiry or active schedule due time) that could change Brief() output without
// any file modification on disk.
func earliestTimeBoundary(records []workspace.Record, now time.Time) time.Time {
	var earliest time.Time
	consider := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
			if err != nil {
				return
			}
		}
		if !t.After(now) {
			return
		}
		if earliest.IsZero() || t.Before(earliest) {
			earliest = t
		}
	}
	for _, r := range records {
		if r.SnoozedUntil != "" && (r.State == "snoozed" || r.State == "open") {
			consider(r.SnoozedUntil)
		}
		if r.NextRunAt != "" && r.State == "active" {
			consider(r.NextRunAt)
		}
	}
	return earliest
}

func (c *briefCache) read(dir string, in workspace.Input) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Stat-only fast path: when the client already holds our current snapshot,
	// no time boundary (notice snooze / schedule due) has elapsed, and no file
	// is inside the 2s racy-clean window, skip all ReadFile/SHA256/Brief work.
	fp, racy, fpErr := workspace.StoreFingerprint(dir)
	if fpErr == nil && !racy && c.snapshot != "" && c.lastFingerprint != "" && fp == c.lastFingerprint &&
		in.Since == c.snapshot && (c.nextTimeBoundary.IsZero() || time.Now().Before(c.nextTimeBoundary)) {
		return map[string]string{"snapshot": c.snapshot}, nil
	}

	current := make(map[[sha256.Size]byte]workspace.Record, len(c.previous))
	changed := c.snapshot == ""
	parse := func(raw []byte) (workspace.Record, error) {
		key := sha256.Sum256(raw)
		r, ok := c.previous[key]
		if !ok {
			changed = true
			var err error
			r, err = workspace.Decode(raw)
			if err != nil {
				return workspace.Record{}, err
			}
		}
		current[key] = r
		return r, nil
	}
	return workspace.ReadStore(dir, parse, func(s *workspace.Store) (any, error) {
		result := s.Brief()
		catStamp, _ := result["catalogStamp"].(string)
		memStamp, _ := result["memoriesStamp"].(string)
		noticeStamp := recordIDsStamp(result["open_notices"])
		if changed || len(current) != len(c.previous) || catStamp != c.catalogStamp || memStamp != c.memoriesStamp || noticeStamp != c.openNoticeStamp {
			c.snapshot = workspace.NewID("view")
			c.catalogStamp = catStamp
			c.memoriesStamp = memStamp
			c.openNoticeStamp = noticeStamp
		}
		c.previous = current
		if recs, ok := result["records"].([]workspace.Record); ok {
			c.nextTimeBoundary = earliestTimeBoundary(recs, time.Now())
		}
		if fpErr == nil && !racy {
			c.lastFingerprint = fp
		} else {
			c.lastFingerprint = ""
		}
		if in.Since == c.snapshot {
			return map[string]string{"snapshot": c.snapshot}, nil
		}
		result["snapshot"] = c.snapshot
		return result, nil
	})
}

func openSystemBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// Serve starts the local HTTP API and static UI server.
func Serve(dir, root string, parent, openBrowser bool) error {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	secret := make([]byte, 32)
	if _, e = rand.Read(secret); e != nil {
		return e
	}
	token := hex.EncodeToString(secret)
	host := l.Addr().String()
	origin := "http://" + host
	files, _ := fs.Sub(workdeck.UI, "ui")
	static := http.FileServer(http.FS(files))
	var dashboard briefCache
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.Host != host {
			http.Error(w, "host", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/attachments/") {
			serveAttachment(w, r, dir)
			return
		}
		if r.URL.Path != "/api" {
			static.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-WorkDeck")), []byte(token)) != 1 || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "forbidden", 403)
			return
		}
		var in workspace.Input
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if e == nil {
			e = json.Unmarshal(b, &in)
		}
		if e != nil {
			http.Error(w, "请求格式无效", 400)
			return
		}
		if in.Action == "add" || in.Action == "update" || in.Action == "block" || in.Action == "inbox.update" || in.Action == "inbox.adopt" || in.Action == "inbox.apply" || in.Action == "inbox.preview" || in.Action == "todo.update" || in.Action == "notice.promote" || in.Action == "schedule.add" || in.Action == "schedule.update" {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(b, &fields)
			_, in.AssignSet = fields["assignee"]
			_, in.ReviewSet = fields["review"]
			_, in.VerifySet = fields["verify"]
			_, in.DependsOnSet = fields["depends_on"]
			_, in.NeedDecisionSet = fields["need_decision"]
			_, in.SuggestedHarnessSet = fields["suggested_harness"]
			_, in.SuggestedModelSet = fields["suggested_model"]
			_, in.SuggestedBotSet = fields["suggested_bot"]
			if rawAgent, ok := fields["suggested_agent"]; ok && !in.SuggestedBotSet {
				var alias string
				if err := json.Unmarshal(rawAgent, &alias); err == nil {
					in.SuggestedBot = alias
					in.SuggestedBotSet = true
				}
			}
			_, in.SuggestReasonSet = fields["suggest_reason"]
			_, in.DiscoveryModeSet = fields["discovery_mode"]
			_, in.SourceURLSet = fields["source_url"]
			_, in.AutoReadySet = fields["auto_ready"]
		}
		var out any
		if in.Action == "brief" && !in.Compact {
			out, e = dashboard.read(dir, in)
		} else {
			out, e = workspace.Dispatch(dir, root, in)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if e != nil {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	if parent {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); _ = srv.Close() }()
	}
	endpoint := origin + "/#" + token
	fmt.Println(endpoint)
	if openBrowser {
		go openSystemBrowser(endpoint)
	}
	e = srv.Serve(l)
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}
