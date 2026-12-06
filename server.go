package main

import (
	"crypto/rand"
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
	"time"
)

//go:embed ui/*
var assets embed.FS

func serve(dir, root string, parent bool) error {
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
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(b, &fields)
		_, in.assignSet = fields["assignee"]
		_, in.reviewSet = fields["review"]
		out, e := dispatch(dir, root, in)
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
	fmt.Println(origin + "/#" + token)
	e = srv.Serve(l)
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}
