package main

import (
	"cmp"
	"golang.org/x/text/unicode/norm"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type query struct {
	Q, Ext, Drive, Sort, Action, Path string
	Since, Until, Min                 int64
	Limit                             int
}
type entry struct {
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time"`
	key    string
	parent string
}
type folder struct {
	path, key  string
	start, end int
	stamp      time.Time
}
type index struct {
	files        []entry
	dirs         []folder
	names, paths postings
	skipped      int
}

func fold(s string) string { return strings.ToLower(norm.NFC.String(s)) }

// Hash UTF-8 byte trigrams into posting lists. A collision can only add
// candidates: the full normalized strings must still match before ranking.
type postings [65536][]uint32

func hash(s string, i int) uint16 {
	h := uint32(s[i])<<16 | uint32(s[i+1])<<8 | uint32(s[i+2])
	return uint16((h * 2654435761) >> 16)
}
func (p *postings) add(s string, id int) {
	for i := 0; i+2 < len(s); i++ {
		b := hash(s, i)
		list := p[b]
		if len(list) == 0 || list[len(list)-1] != uint32(id) {
			p[b] = append(list, uint32(id))
		}
	}
}
func build(roots []string, progress func(int)) *index {
	x := new(index)
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		base := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		info, err := os.Lstat(base)
		if err != nil || !info.IsDir() {
			x.skipped++
			continue
		}
		list, err := os.ReadDir(base)
		if err != nil {
			x.skipped++
			continue
		}
		d := folder{path: base + string(os.PathSeparator), start: len(x.files), stamp: info.ModTime()}
		if base == string(os.PathSeparator) {
			d.path = base
		}
		d.key = fold(d.path)
		for _, de := range list {
			fi, err := de.Info()
			if err != nil {
				x.skipped++
				continue
			}
			name := de.Name()
			size := fi.Size()
			if fi.IsDir() {
				size = -1
				queue = append(queue, d.path+name)
			}
			e := entry{name, d.path, size, fi.ModTime().UnixMilli(), fold(name), d.key}
			x.names.add(e.key, len(x.files))
			x.files = append(x.files, e)
		}
		d.end = len(x.files)
		x.paths.add(d.key, len(x.dirs))
		x.dirs = append(x.dirs, d)
		if progress != nil {
			progress(d.end)
		}
	}
	return x
}

// Use the rarest trigram of any required term. A term must match wholly
// within the basename or wholly within its parent path.
func (x *index) candidates(terms []string, nameOnly bool, visit func(int, string)) {
	n := int(^uint(0) >> 1)
	var key string
	var bucket uint16
	for _, t := range terms {
		for i := 0; i+2 < len(t); i++ {
			b := hash(t, i)
			cost := len(x.names[b])
			if !nameOnly {
				cost += len(x.paths[b])
			}
			if cost < n {
				bucket = b
				n = cost
				key = t
			}
		}
	}
	if key == "" {
		for _, d := range x.dirs {
			for i := d.start; i < d.end; i++ {
				visit(i, d.key)
			}
		}
		return
	}
	// Both lists are ordered by file id, so a forward merge avoids duplicate hits.
	names := x.names[bucket]
	if nameOnly {
		for _, id := range names {
			visit(int(id), "")
		}
		return
	}
	pos := 0
	emit := func(until int) {
		for pos < len(names) && int(names[pos]) < until {
			i := int(names[pos])
			pos++
			if len(terms) == 1 || strings.Contains(x.files[i].key, key) {
				visit(i, x.files[i].parent)
			}
		}
	}
	for _, id := range x.paths[bucket] {
		d := x.dirs[id]
		if !strings.Contains(d.key, key) {
			continue
		}
		emit(d.start)
		for i := d.start; i < d.end; i++ {
			visit(i, d.key)
		}
		for pos < len(names) && int(names[pos]) < d.end {
			pos++
		}
	}
	emit(len(x.files))
}

type hit struct {
	id, rank int
	value    int64
}
type top []hit

func compareHit(a, b hit) int {
	if a.rank != b.rank {
		return cmp.Compare(b.rank, a.rank)
	}
	if a.value != b.value {
		return cmp.Compare(b.value, a.value)
	}
	return cmp.Compare(a.id, b.id)
}
func (h top) sink(i int) {
	v := h[i]
	for j := 2*i + 1; j < len(h); j = 2*i + 1 {
		if j+1 < len(h) && compareHit(h[j], h[j+1]) < 0 {
			j++
		}
		if compareHit(h[j], v) <= 0 {
			break
		}
		h[i] = h[j]
		i = j
	}
	h[i] = v
}
func (x *index) search(q query, nameOnly bool) ([]entry, int) {
	terms := strings.Fields(fold(q.Q))
	limit := min(max(q.Limit, 100), 2000)
	if nameOnly {
		limit = len(x.files)
	}
	exts := strings.Split(q.Ext, ",")
	best := make(top, 0, min(limit, 1000))
	total := 0
	x.candidates(terms, nameOnly, func(id int, parent string) {
		e := &x.files[id]
		if q.Since > 0 && e.Time < q.Since || q.Until > 0 && e.Time >= q.Until || q.Min > 0 && e.Size < q.Min || !strings.HasPrefix(e.Dir, q.Drive) {
			return
		}
		if q.Ext == "folder" {
			if e.Size >= 0 {
				return
			}
		} else if q.Ext != "" {
			if e.Size < 0 || !slices.Contains(exts, strings.TrimPrefix(filepath.Ext(e.key), ".")) {
				return
			}
		}
		rank := 0
		for _, t := range terms {
			p := strings.Index(e.key, t)
			switch {
			case p < 0:
				if nameOnly || !strings.Contains(parent, t) {
					return
				}
			case t == e.key:
				rank += 5
			case p == 0:
				rank += 3
			default:
				rank++
			}
		}
		total++
		a := hit{id, rank, e.Time}
		if q.Sort == "date" {
			a.rank = 0
		}
		if q.Sort == "size" {
			a.rank = 0
			a.value = e.Size
		}
		if len(best) < limit {
			best = append(best, a)
			if !nameOnly && len(best) == limit {
				for i := len(best)/2 - 1; i >= 0; i-- {
					best.sink(i)
				}
			}
		} else if compareHit(best[0], a) > 0 {
			best[0] = a
			best.sink(0)
		}
	})
	slices.SortFunc(best, compareHit)
	rows := make([]entry, len(best))
	for i, h := range best {
		rows[i] = x.files[h.id]
	}
	return rows, total
}
