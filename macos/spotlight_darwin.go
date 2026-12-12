package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"time"
)

// Resolve CoreServices lazily. Normal searches don't start a Spotlight query.
func spotlight(root string) (probe, func(), error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW)
	if err != nil {
		return nil, nil, err
	}
	md, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_NOW)
	if err != nil {
		return nil, nil, err
	}
	var str func(uintptr, string, uint32) uintptr
	var arr func(uintptr, []uintptr, int, uintptr) uintptr
	var release func(uintptr)
	var getText func(uintptr, []byte, int, uint32) bool
	var create func(uintptr, uintptr, uintptr, uintptr) uintptr
	var scope func(uintptr, uintptr, uint32)
	var execute func(uintptr, uintptr) bool
	var count func(uintptr) int
	var item func(uintptr, int) uintptr
	var attr func(uintptr, uintptr) uintptr
	purego.RegisterLibFunc(&str, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&arr, cf, "CFArrayCreate")
	purego.RegisterLibFunc(&release, cf, "CFRelease")
	purego.RegisterLibFunc(&getText, cf, "CFStringGetCString")
	purego.RegisterLibFunc(&create, md, "MDQueryCreate")
	purego.RegisterLibFunc(&scope, md, "MDQuerySetSearchScope")
	purego.RegisterLibFunc(&execute, md, "MDQueryExecute")
	purego.RegisterLibFunc(&count, md, "MDQueryGetResultCount")
	purego.RegisterLibFunc(&item, md, "MDQueryGetResultAtIndex")
	purego.RegisterLibFunc(&attr, md, "MDItemCopyAttribute")
	const utf8 = 0x08000100
	folder := str(0, root, utf8)
	// Null callbacks: retain the backing string for the entire benchmark.
	dirs := arr(0, []uintptr{folder}, 1, 0)
	path := str(0, "kMDItemPath", utf8)
	close := func() { release(dirs); release(folder); release(path) }
	return func(term string) ([]string, time.Duration, error) {
		// Only internal, letter/number-only samples are passed to this function.
		pred := str(0, "kMDItemFSName ==[c] \"*"+term+"*\"", utf8)
		defer release(pred)
		q := create(0, pred, 0, 0)
		if q == 0 {
			return nil, 0, fmt.Errorf("MDQueryCreate failed")
		}
		defer release(q)
		scope(q, dirs, 0)
		start := time.Now()
		if !execute(q, 1) {
			return nil, 0, fmt.Errorf("MDQueryExecute failed")
		}
		n := count(q)
		elapsed := time.Since(start)
		// Don't charge Spotlight for translating its results to Go strings.
		out := make([]string, n)
		buf := make([]byte, 16384)
		for i := range out {
			ref := item(q, i)
			if ref == 0 {
				return nil, 0, fmt.Errorf("missing metadata item")
			}
			p := attr(ref, path)
			if p == 0 {
				return nil, 0, fmt.Errorf("missing metadata path")
			}
			ok := getText(p, buf, len(buf), utf8)
			release(p)
			if !ok {
				return nil, 0, fmt.Errorf("invalid metadata path")
			}
			for j, b := range buf {
				if b == 0 {
					out[i] = string(buf[:j])
					break
				}
			}
		}
		return out, elapsed, nil
	}, close, nil
}
