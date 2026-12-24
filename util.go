//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
)

// scanCountFn is nil in production. Benchmarks set it to count each folder opened (dir=true)
// and each file visited by dirSize, diskSize, clDetectItems and clean's eat.
var scanCountFn func(dir bool)

func scanTick(dir bool) {
	if scanCountFn != nil {
		scanCountFn(dir)
	}
}

// dirSize is the logical size of p: what a copy to another drive can need. move uses it.
// The listing commands use diskSize.
func dirSize(p string) (n int64) {
	filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && (d.IsDir() || d.Type().IsRegular()) {
			scanTick(d.IsDir())
		}
		if err == nil && d.Type().IsRegular() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return
}

// sizeWorkers bounds the walks that run at once in pool (CV-SCAN-4).
const sizeWorkers = 8

var dirSizeFn = diskSize // tests count walks through it

// pool runs fn(0..n-1) with at most sizeWorkers calls at once and returns when all are done.
func pool(n int, fn func(i int)) {
	sem := make(chan struct{}, sizeWorkers)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			fn(i)
		}()
	}
	wg.Wait()
}

// dirSizes measures the on-disk size of each folder once (paths compared without case) in the pool.
// out[i] is the size of paths[i]. Listing commands only: move must keep calling dirSize,
// because it needs the logical size and measures folders that change during the run.
func dirSizes(paths []string) []int64 {
	idx := map[string]int{}
	var uniq []string
	for _, p := range paths {
		k := strings.ToLower(filepath.Clean(p))
		if _, ok := idx[k]; !ok {
			idx[k] = len(uniq)
			uniq = append(uniq, p)
		}
	}
	sz := make([]int64, len(uniq))
	pool(len(uniq), func(i int) { sz[i] = dirSizeFn(uniq[i]) })
	out := make([]int64, len(paths))
	for i, p := range paths {
		out[i] = sz[idx[strings.ToLower(filepath.Clean(p))]]
	}
	return out
}

func human(n int64) string {
	const u = "KMGT"
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	f, i := float64(n)/1024, 0
	for f >= 1024 && i < len(u)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %cB", f, u[i])
}

func underOrEq(p, root string) bool {
	p, root = strings.ToLower(filepath.Clean(p)), strings.ToLower(filepath.Clean(root))
	return p == root || strings.HasPrefix(p, root+`\`)
}
