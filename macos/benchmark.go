package main

import (
	"fmt"
	"golang.org/x/text/unicode/norm"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

type probe func(string) ([]string, time.Duration, error)

func samples(x *index) []string {
	terms := []string{}
	add := func(t string) {
		if len(terms) >= 12 || slices.Contains(terms, t) {
			return
		}
		_, n := x.search(query{Q: t}, true)
		if n > 0 {
			terms = append(terms, t)
		}
	}
	for _, t := range []string{"pdf", "jpg", "png", "docx", "202", "report", "صورة", "فاتورة"} {
		add(t)
	}
	for i := 0; i < len(x.files) && len(terms) < 12; i += max(1, len(x.files)/100) {
		for _, word := range strings.FieldsFunc(x.files[i].key, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
			runes := []rune(word)
			if len(runes) >= 3 {
				add(string(runes[:min(6, len(runes))]))
				break
			}
		}
	}
	return terms
}
func pct(times []time.Duration, p int) float64 {
	slices.Sort(times)
	return float64(times[(p*len(times)+99)/100-1]) / 1e6
}
func same(a, b []string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for _, paths := range [][]string{a, b} {
		for i := range paths {
			paths[i] = norm.NFC.String(paths[i])
		}
		slices.Sort(paths)
	}
	return slices.Equal(a, b)
}
func trial(term string, a, b probe) ([]time.Duration, []time.Duration, int, error) {
	var left, right []time.Duration
	var reference []string
	for i := 0; i <= 21; i++ {
		first, second := a, b
		if i%2 == 1 {
			first, second = b, a
		}
		paths, t, err := first(term)
		if err != nil {
			return nil, nil, 0, err
		}
		other, u, err := second(term)
		if err != nil {
			return nil, nil, 0, err
		}
		if !same(paths, other) || i > 0 && !slices.Equal(reference, paths) {
			return nil, nil, 0, nil
		}
		if i == 0 {
			reference = paths
			continue
		}
		if i%2 == 1 {
			t, u = u, t
		}
		left = append(left, t)
		right = append(right, u)
	}
	return left, right, len(reference), nil
}
func compare(root string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	remote, close, err := spotlight(root)
	if err != nil {
		return err
	}
	defer close()
	start := time.Now()
	x := build([]string{root}, nil)
	fmt.Printf("Luma index: %d entries, %d skipped, %.2f s. %s/%s\n", len(x.files), x.skipped, time.Since(start).Seconds(), runtime.GOOS, runtime.GOARCH)
	local := func(t string) ([]string, time.Duration, error) {
		start := time.Now()
		rows, _ := x.search(query{Q: t}, true)
		elapsed := time.Since(start)
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = r.Dir + r.Name
		}
		return out, elapsed, nil
	}
	terms := samples(x)
	fmt.Println("Filename only, 1 warm-up + 21 paired runs per term. Times in ms. No UI or indexing.")
	fmt.Println("Test   Hits   Luma p50 / p95      Spotlight p50 / p95")
	var l, r []time.Duration
	wins, valid := 0, 0
	for i, t := range terms {
		left, right, hits, err := trial(t, local, remote)
		if err != nil {
			return err
		}
		if hits == 0 {
			fmt.Printf("%02d    excluded: unequal or changing result paths\n", i+1)
			continue
		}
		fmt.Printf("%02d  %6d    %8.3f / %8.3f    %8.3f / %8.3f\n", i+1, hits, pct(left, 50), pct(left, 95), pct(right, 50), pct(right, 95))
		l = append(l, left...)
		r = append(r, right...)
		valid++
		if pct(left, 50) < pct(right, 50) && pct(left, 95) < pct(right, 95) {
			wins++
		}
	}
	if valid > 0 {
		fmt.Printf("Pooled p50 / p95 (ms): Luma %.3f / %.3f, Spotlight %.3f / %.3f\n", pct(l, 50), pct(l, 95), pct(r, 50), pct(r, 95))
	}
	fmt.Printf("Luma ahead at both percentiles: %d of %d comparable terms (%d attempted).\n", wins, valid, len(terms))
	switch {
	case valid < 5 || valid != len(terms) || x.skipped > 0:
		fmt.Println("INCONCLUSIVE. Try a stable, Spotlight-indexed folder with more distinct names.")
	case wins == valid:
		fmt.Println("Luma faster for this sample at p50 and p95. No system-wide guarantee.")
	default:
		fmt.Println("Luma was not consistently faster on this sample.")
	}
	return nil
}
