package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed index.html
var page string

type service struct {
	roots             []string
	current           atomic.Pointer[index]
	progress, version atomic.Int64
	scanning          atomic.Bool
}

func (s *service) refresh() {
	if !s.scanning.CompareAndSwap(false, true) {
		return
	}
	s.progress.Store(0)
	go func() {
		x := build(s.roots, func(n int) { s.progress.Store(int64(n)) })
		s.current.Store(x)
		s.version.Add(1)
		s.scanning.Store(false)
	}()
}

// Bound background I/O. New and removed names change the parent's timestamp.
// Content-only changes to file size/date require an explicit refresh.
func (s *service) watch() {
	var cursor int
	for range time.Tick(5 * time.Second) {
		x := s.current.Load()
		if x == nil || s.scanning.Load() {
			continue
		}
		for j := 0; j < min(512, len(x.dirs)); j++ {
			cursor = (cursor + 1) % len(x.dirs)
			d := x.dirs[cursor]
			st, err := os.Stat(d.path)
			if err != nil || !st.ModTime().Equal(d.stamp) {
				time.Sleep(90 * time.Second)
				if s.current.Load() == x {
					s.refresh()
				}
				break
			}
		}
	}
}
func (s *service) status() map[string]any {
	count, skipped := 0, 0
	if x := s.current.Load(); x != nil {
		count = len(x.files)
		skipped = x.skipped
	}
	if s.scanning.Load() {
		count = int(s.progress.Load())
	}
	roots := make([]string, len(s.roots))
	for i, r := range s.roots {
		roots[i] = strings.TrimSuffix(r, "/") + "/"
	}
	return map[string]any{"count": count, "roots": roots, "skipped": skipped, "scanning": s.scanning.Load(), "version": s.version.Load()}
}
func (x *index) contains(path string) bool {
	for _, d := range x.dirs {
		if !strings.HasPrefix(path, d.path) {
			continue
		}
		for i := d.start; i < d.end; i++ {
			if d.path+x.files[i].Name == path {
				return true
			}
		}
	}
	return false
}
func (s *service) handler(host, token string) http.HandlerFunc {
	html := strings.NewReplacer("__TOKEN__", token, "Show in Explorer", "Show in Finder", "إظهار في المجلد", "إظهار في Finder", "الأقراص", "المواقع", "e.ctrlKey&&", "(e.ctrlKey||e.metaKey)&&", "run(),65", "run(),24").Replace(page)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != host {
			http.Error(w, "Invalid host", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, html)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/query" || r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Luma") != token {
			http.Error(w, "Forbidden", 403)
			return
		}
		raw, err := readBody(w, r)
		var q query
		if err != nil || json.Unmarshal([]byte(raw), &q) != nil || len(q.Q) > 1024 || len(q.Ext) > 512 {
			http.Error(w, "Bad request", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		switch q.Action {
		case "refresh":
			s.refresh()
			out.Encode(s.status())
		case "status":
			out.Encode(s.status())
		case "reveal":
			x := s.current.Load()
			if x == nil || !x.contains(q.Path) || runtime.GOOS != "darwin" {
				http.Error(w, "Unavailable", 404)
				return
			}
			if exec.Command("/usr/bin/open", "-R", q.Path).Run() != nil {
				http.Error(w, "Finder failed", 500)
				return
			}
			out.Encode(true)
		case "":
			status := s.status()
			start := time.Now()
			rows := []entry{}
			total := 0
			if x := s.current.Load(); x != nil {
				rows, total = x.search(q, false)
			}
			out.Encode(map[string]any{"rows": rows, "total": total, "status": status, "ms": float64(time.Since(start).Microseconds()) / 1000})
		default:
			http.Error(w, "Unknown action", 400)
		}
	}
}
func readBody(w http.ResponseWriter, r *http.Request) (string, error) {
	var b strings.Builder
	_, err := io.Copy(&b, http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		return "", err
	}
	return url.PathUnescape(b.String())
}
func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "-benchmark" {
		root := filepath.Join(home, "Documents")
		if len(args) > 1 {
			root = args[1]
		}
		root, err = filepath.Abs(root)
		if err != nil {
			log.Fatal(err)
		}
		if err = compare(root); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(args) == 0 {
		args = []string{home, "/Applications"}
	}
	var roots []string
	for _, r := range args {
		full, err := filepath.Abs(r)
		if err != nil {
			log.Fatal(err)
		}
		real := full
		if runtime.GOOS == "darwin" {
			real, err = filepath.EvalSymlinks(full)
		}
		if err != nil {
			log.Println(err)
			continue
		}
		roots = append(roots, real)
	}
	sort.Strings(roots)
	s := &service{}
	for _, r := range roots {
		duplicate := false
		for _, a := range s.roots {
			if a == r || strings.HasPrefix(r, strings.TrimSuffix(a, "/")+"/") {
				duplicate = true
				break
			}
		}
		if !duplicate {
			s.roots = append(s.roots, r)
		}
	}
	if len(s.roots) == 0 {
		log.Fatal("No readable roots")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	host := listener.Addr().String()
	token := make([]byte, 24)
	rand.Read(token)
	server := http.Server{Handler: s.handler(host, hex.EncodeToString(token)), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
	s.refresh()
	go s.watch()
	fmt.Println("Luma   http://" + host + "/")
	fmt.Println("Keep Terminal open. Press Control+C to quit.")
	if runtime.GOOS == "darwin" && os.Getenv("LUMA_NO_BROWSER") == "" {
		go exec.Command("/usr/bin/open", "http://"+host+"/").Run()
	}
	log.Fatal(server.Serve(listener))
}
