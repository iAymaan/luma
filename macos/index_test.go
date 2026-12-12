package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIndex(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "album")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 220; i++ {
		name := fmt.Sprintf("Trip-%03d.JPG", i)
		if i%2 == 0 {
			name = "Album-" + name
		}
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, i), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"تقرير.PDF", "Cafe\u0301.txt", "東京.pdf"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	x := build([]string{root}, nil)
	if x.skipped != 0 || len(x.files) != 224 {
		t.Fatal(x.skipped, len(x.files))
	}
	for _, tc := range []struct {
		q query
		n int
	}{
		{query{Q: "album Trip"}, 220}, {query{Q: "تقرير", Ext: "pdf"}, 1},
		{query{Q: "東京"}, 1}, {query{Q: "café"}, 1}, {query{Ext: "folder"}, 1},
		{query{Q: "Trip", Min: 210}, 10}, {query{Until: 1}, 0}, {query{Q: "not_present"}, 0},
	} {
		if _, n := x.search(tc.q, false); n != tc.n {
			t.Fatalf("%v got %d", tc.q, n)
		}
	}
	rows, n := x.search(query{Sort: "size", Q: "trip"}, false)
	if n != 220 || len(rows) != 100 || rows[0].Size != 219 || rows[99].Size != 120 {
		t.Fatal("ranking")
	}
	if _, n := x.search(query{Q: "Album"}, true); n != 111 {
		t.Fatal("filename only", n)
	}
	for _, term := range []string{"a", "al", "alb", "tri", "trip", "trIp-1", "jp", "012", "nonsense", "تقر", "京", ".pdf", "café", "album jpg", "jpg album", "trip album jpg"} {
		var want, got []string
		for _, e := range x.files {
			ok := true
			for _, part := range strings.Fields(fold(term)) {
				if !strings.Contains(e.key, part) && !strings.Contains(fold(e.Dir), part) {
					ok = false
				}
			}
			if ok {
				want = append(want, e.Name)
			}
		}
		hits, _ := x.search(query{Q: term, Limit: 1000}, false)
		for _, v := range hits {
			got = append(got, v.Name)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatal("postings mismatch", term)
		}
	}
	s := new(service)
	s.current.Store(x)
	h := s.handler("localhost", "token")
	for _, origin := range []string{"http://localhost", "https://other.invalid"} {
		r := httptest.NewRequest("POST", "http://localhost/query", strings.NewReader(url.PathEscape(`{"q":"تقرير"}`)))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Luma", "token")
		w := httptest.NewRecorder()
		h(w, r)
		if origin == "http://localhost" {
			var result struct{ Total int }
			if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != 1 {
				t.Fatal(w.Body.String())
			}
		} else if w.Code != 403 {
			t.Fatal("untrusted origin")
		}
	}
}
func TestTrials(t *testing.T) {
	gen := func(path string, n time.Duration) probe {
		return func(string) ([]string, time.Duration, error) { return []string{path}, n, nil }
	}
	a, b, n, err := trial("x", gen("Café", 2), gen("Cafe\u0301", 5))
	if err != nil || n != 1 || len(a) != 21 || len(b) != 21 || pct(a, 95) >= pct(b, 50) {
		t.Fatal("timings")
	}
	if _, _, n, _ := trial("x", gen("a", 1), gen("b", 2)); n != 0 {
		t.Fatal("matched only by count")
	}
}
func BenchmarkSearch(b *testing.B) {
	x := new(index)
	for i := 0; i < 500000; i++ {
		key := fmt.Sprintf("report-%06d.pdf", i)
		x.names.add(key, i)
		x.files = append(x.files, entry{Name: key, key: key, Dir: "/docs/", Time: int64(i)})
	}
	x.dirs = []folder{{key: "/docs/", end: len(x.files)}}
	x.paths.add("/docs/", 0)
	for _, word := range []string{"12345", "report-032", "missing", "pdf"} {
		b.Run(word, func(b *testing.B) {
			for b.Loop() {
				x.search(query{Q: word}, false)
			}
		})
	}
}
func TestRanking(t *testing.T) {
	x := new(index)
	for i := 0; i < 10003; i++ {
		x.files = append(x.files, entry{Time: int64(i * 3491 % 10003)})
	}
	x.dirs = []folder{{end: len(x.files)}}
	for _, limit := range []int{100, 200, 2000} {
		rows, total := x.search(query{Limit: limit}, false)
		if total != 10003 || len(rows) != limit {
			t.Fatal("result size")
		}
		for i, e := range rows {
			if e.Time != int64(10002-i) {
				t.Fatal(i, e.Time)
			}
		}
	}
}
