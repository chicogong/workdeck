package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

//go:embed ui/*
var assets embed.FS

// Only read-only dashboard requests share decoded Markdown. Hash the bytes
// under the store lock so external edits with unchanged timestamps are visible.
type briefCache struct {
	snapshot string
	mu       sync.Mutex
	previous map[[sha256.Size]byte]Record
}

func (c *briefCache) read(dir string, in Input) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := make(map[[sha256.Size]byte]Record, len(c.previous))
	changed := c.snapshot == ""
	parse := func(raw []byte) (Record, error) {
		key := sha256.Sum256(raw)
		r, ok := c.previous[key]
		if !ok {
			changed = true
			var err error
			r, err = decode(raw)
			if err != nil {
				return Record{}, err
			}
		}
		current[key] = r
		return r, nil
	}
	return readStore(dir, parse, func(s *Store) (any, error) {
		if changed || len(current) != len(c.previous) {
			c.snapshot = id("view")
		}
		c.previous = current
		if in.Since == c.snapshot {
			return map[string]string{"snapshot": c.snapshot}, nil
		}
		result := s.brief()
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

func serve(dir, root string, parent, openBrowser bool) error {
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
	files, _ := fs.Sub(assets, "ui")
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
		if r.URL.Path != "/api" {
			static.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-WorkDeck")), []byte(token)) != 1 || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "forbidden", 403)
			return
		}
		var in Input
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if e == nil {
			e = json.Unmarshal(b, &in)
		}
		if e != nil {
			http.Error(w, "请求格式无效", 400)
			return
		}
		if in.Action == "update" {
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(b, &fields)
			_, in.assignSet = fields["assignee"]
			_, in.reviewSet = fields["review"]
		}
		var out any
		if in.Action == "brief" {
			out, e = dashboard.read(dir, in)
		} else {
			out, e = dispatch(dir, root, in)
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
