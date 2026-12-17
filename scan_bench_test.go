//go:build windows

package main

// CV-SCAN-1 spike: times dirSize and clDetectItems on synthetic trees, then a prototype
// (bounded worker pool + per-run size cache). Heavy, so it runs only with SCAN_BENCH=1:
//   $env:SCAN_BENCH=1; go test -run TestScan_Bench -v -timeout 60m
// Every tree lives under t.TempDir() (inside %TEMP%) and is deleted at the end.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// ---- prototype (lives here only: no production change in the spike) ----

// sizeCache walks each folder at most once per run, even when several goroutines ask.
type sizeCache struct {
	mu sync.Mutex
	m  map[string]*sizeEnt
	fn func(string) int64
}
type sizeEnt struct {
	once sync.Once
	n    int64
}

func newSizeCache(fn func(string) int64) *sizeCache {
	return &sizeCache{m: map[string]*sizeEnt{}, fn: fn}
}

func (c *sizeCache) size(p string) int64 {
	k := strings.ToLower(filepath.Clean(p))
	c.mu.Lock()
	e := c.m[k]
	if e == nil {
		e = &sizeEnt{}
		c.m[k] = e
	}
	c.mu.Unlock()
	e.once.Do(func() { e.n = c.fn(p) })
	return e.n
}

// sizesPool measures folders with at most `workers` walks at once. Result order = input order.
func sizesPool(folders []string, workers int, fn func(string) int64) []int64 {
	out := make([]int64, len(folders))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, f := range folders {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			out[i] = fn(f)
			<-sem
		}()
	}
	wg.Wait()
	return out
}

// dirSizePar is dirSize with sub-folders walked in parallel (helps one huge folder).
// A goroutine is spawned only when a slot is free, otherwise the caller walks inline: no deadlock.
func dirSizePar(p string, sem chan struct{}) int64 {
	ents, err := os.ReadDir(p)
	if err != nil {
		return 0
	}
	var n int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, e := range ents {
		switch {
		case e.Type().IsRegular():
			if i, err := e.Info(); err == nil {
				n += i.Size()
			}
		case e.IsDir() && e.Type()&fs.ModeSymlink == 0:
			sub := filepath.Join(p, e.Name())
			select {
			case sem <- struct{}{}:
				wg.Add(1)
				go func() {
					defer wg.Done()
					s := dirSizePar(sub, sem)
					<-sem
					mu.Lock()
					n += s
					mu.Unlock()
				}()
			default:
				s := dirSizePar(sub, sem)
				mu.Lock()
				n += s
				mu.Unlock()
			}
		}
	}
	wg.Wait()
	return n
}

// detectPar = clDetectItems with the walk split per top-level folder and the measures in a pool.
// Same rules, same result set; items are sorted by name so the output is stable.
func detectPar(known, keep []string, workers int) []*clItem {
	names := map[string]bool{"cache": true, "code cache": true, "gpucache": true, "dawncache": true,
		"shadercache": true, "crashpad": true, "crashdumps": true, "logs": true, "temp": true, "tmp": true}
	var mu sync.Mutex
	var cands []string
	seen := map[string]bool{}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, root := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")} {
		if root == "" {
			continue
		}
		root := root
		base := strings.Count(root, `\`)
		fn := func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() || p == root {
				return nil
			}
			if fi, e := d.Info(); e != nil || clIsLink(fi) || strings.Count(p, `\`)-base > 6 || strings.EqualFold(d.Name(), "Packages") {
				return filepath.SkipDir
			}
			if !names[strings.ToLower(d.Name())] {
				return nil
			}
			mu.Lock()
			k := strings.ToLower(p)
			covered := seen[k]
			seen[k] = true
			mu.Unlock()
			for _, kp := range known {
				covered = covered || underOrEq(p, kp)
			}
			if !covered {
				mu.Lock()
				cands = append(cands, p)
				mu.Unlock()
			}
			return filepath.SkipDir
		}
		ents, _ := os.ReadDir(root)
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				filepath.WalkDir(filepath.Join(root, e.Name()), fn)
				<-sem
			}()
		}
	}
	wg.Wait()
	sort.Strings(cands)
	items := make([]*clItem, len(cands))
	idx := map[string]int{}
	for i, c := range cands {
		idx[c] = i
	}
	sizesPool(cands, workers, func(p string) int64 {
		it := &clItem{ID: "detected", Name: p, Kind: "detected", Paths: []string{p}, mode: "dir"}
		it.measure(keep)
		items[idx[p]] = it // distinct slot per candidate: no lock needed
		return it.Size
	})
	var out []*clItem
	for _, it := range items {
		if it != nil && it.Size > 0 {
			out = append(out, it)
		}
	}
	return out
}

// ---- tree builders ----

func benchSparse(path string, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var ret uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), 0x900C4 /* FSCTL_SET_SPARSE */, nil, 0, nil, 0, &ret, nil); err != nil {
		return err
	}
	return f.Truncate(size)
}

// parallelDo runs fn(0..n-1) on 16 goroutines (only used to build trees fast).
func parallelDo(n int, fn func(i int)) {
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < 16; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		ch <- i
	}
	close(ch)
	wg.Wait()
}

func buildBig(t *testing.T, root string) { // 1000 sparse files x 100 MB in 10 folders = 100 GB logical
	data := make([]string, 10)
	for i := range data {
		data[i] = filepath.Join(root, fmt.Sprintf("d%02d", i))
		os.MkdirAll(data[i], 0o755)
	}
	parallelDo(1000, func(i int) {
		if err := benchSparse(filepath.Join(data[i%10], fmt.Sprintf("f%04d.bin", i)), 100<<20); err != nil {
			t.Error(err)
		}
	})
}

func buildSmall(t *testing.T, root string) { // 200,000 x 1 KB in 2000 folders (100 each), all under root\app
	kb := make([]byte, 1024)
	parallelDo(2000, func(i int) {
		d := filepath.Join(root, "app", fmt.Sprintf("d%04d", i))
		os.MkdirAll(d, 0o755)
		for j := 0; j < 100; j++ {
			if err := os.WriteFile(filepath.Join(d, fmt.Sprintf("f%03d", j)), kb, 0o644); err != nil {
				t.Error(err)
				return
			}
		}
	})
}

func buildDeep(t *testing.T, root string) { // 20 levels, 500 files per level
	d := filepath.Join(root, "deep")
	for l := 0; l < 20; l++ {
		d = filepath.Join(d, fmt.Sprintf("level%02d", l))
		os.MkdirAll(d, 0o755)
		for j := 0; j < 500; j++ {
			os.WriteFile(filepath.Join(d, fmt.Sprintf("f%03d", j)), []byte("x"), 0o644)
		}
	}
}

func buildAppData(t *testing.T, local string) { // 300 apps x (Cache 300 + Logs 100 + data 300 files), depth 3
	parallelDo(300, func(i int) {
		a := filepath.Join(local, fmt.Sprintf("App%03d", i))
		for _, sub := range []struct {
			d string
			n int
		}{{`Cache`, 300}, {`Logs`, 100}, {`User Data\Default`, 300}} {
			d := filepath.Join(a, sub.d)
			os.MkdirAll(d, 0o755)
			for j := 0; j < sub.n; j++ {
				os.WriteFile(filepath.Join(d, fmt.Sprintf("f%03d", j)), make([]byte, 1024), 0o644)
			}
		}
	})
}

// ---- timing ----

func med(fn func()) (first, warm time.Duration) {
	t0 := time.Now()
	fn()
	first = time.Since(t0)
	var d []time.Duration
	for i := 0; i < 3; i++ {
		t0 = time.Now()
		fn()
		d = append(d, time.Since(t0))
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return first, d[1]
}

func children(p string) (out []string) {
	ents, _ := os.ReadDir(p)
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, filepath.Join(p, e.Name()))
		}
	}
	return
}

func sum(v []int64) (n int64) {
	for _, x := range v {
		n += x
	}
	return
}

func TestScan_Bench(t *testing.T) {
	if os.Getenv("SCAN_BENCH") != "1" {
		t.Skip("set SCAN_BENCH=1 to run the scan benchmark spike")
	}
	root := t.TempDir()
	t.Setenv("CLEANVIBE_HOME", filepath.Join(root, "home")) // never the real moves.json
	row := func(tree string, files int, gb float64, variant string, first, warm time.Duration) {
		fmt.Printf("| %-22s | %7d | %6.1f | %-34s | %8.3f | %8.3f |\n", tree, files, gb, variant, first.Seconds(), warm.Seconds())
	}
	fmt.Println("| tree | files | GB | variant | first run s | warm median s |")

	type tree struct {
		name  string
		files int
		gb    float64
		dir   string
		build func(*testing.T, string)
	}
	trees := []tree{
		{"big (sparse 100MB)", 1000, 100, filepath.Join(root, "big"), buildBig},
		{"small (1KB x 200k)", 200000, 0.2, filepath.Join(root, "small"), buildSmall},
		{"deep (20 levels)", 10000, 0, filepath.Join(root, "deep"), buildDeep},
	}
	for _, tr := range trees {
		os.MkdirAll(tr.dir, 0o755)
		t0 := time.Now()
		tr.build(t, tr.dir)
		fmt.Printf("# built %s in %.1fs\n", tr.name, time.Since(t0).Seconds())
		// "one folder" = the whole tree is one app folder; "many folders" = its children are the units.
		one := []string{tr.dir}
		many := children(tr.dir)
		if tr.name[:5] == "small" {
			many = children(filepath.Join(tr.dir, "app")) // 2000 units
			one = []string{filepath.Join(tr.dir, "app")}
		}
		want := dirSize(one[0])

		f, w := med(func() { dirSize(one[0]) })
		row(tr.name, tr.files, tr.gb, "serial dirSize (1 folder)", f, w)
		f, w = med(func() {
			if got := dirSizePar(one[0], make(chan struct{}, 16)); got != want {
				t.Errorf("dirSizePar %d != %d", got, want)
			}
		})
		row(tr.name, tr.files, tr.gb, "recursive parallel, 16 (1 folder)", f, w)
		f, w = med(func() { sizesPool(one, 16, dirSize) })
		row(tr.name, tr.files, tr.gb, "pool 16 over [1 folder]", f, w)

		f, w = med(func() {
			for _, m := range many {
				dirSize(m)
			}
		})
		row(tr.name, tr.files, tr.gb, fmt.Sprintf("serial over %d folders", len(many)), f, w)
		for _, k := range []int{8, 16} {
			f, w = med(func() {
				if got := sum(sizesPool(many, k, dirSize)); got != want {
					t.Errorf("pool %d: %d != %d", k, got, want)
				}
			})
			row(tr.name, tr.files, tr.gb, fmt.Sprintf("pool %d over %d folders", k, len(many)), f, w)
		}

		// size cache: 3 consumers (measure, clean, apps) ask for the same folders
		f, w = med(func() {
			for r := 0; r < 3; r++ {
				for _, m := range many {
					dirSize(m)
				}
			}
		})
		row(tr.name, tr.files, tr.gb, "3 passes, no cache, serial", f, w)
		f, w = med(func() {
			c := newSizeCache(dirSize)
			for r := 0; r < 3; r++ {
				sizesPool(many, 16, c.size)
			}
		})
		row(tr.name, tr.files, tr.gb, "3 passes, cache + pool 16", f, w)
	}

	// cache detection: needs LOCALAPPDATA / APPDATA, both pointed at temp folders.
	local, roam := filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	os.MkdirAll(roam, 0o755)
	t0 := time.Now()
	buildAppData(t, local)
	fmt.Printf("# built appdata in %.1fs\n", time.Since(t0).Seconds())
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("APPDATA", roam)
	var base []*clItem
	f, w := med(func() { base = clDetectItems(nil, nil) })
	row("appdata (300 apps)", 210000, 0.2, "clDetectItems serial", f, w)
	for _, k := range []int{8, 16} {
		var got []*clItem
		f, w = med(func() { got = detectPar(nil, nil, k) })
		row("appdata (300 apps)", 210000, 0.2, fmt.Sprintf("detect parallel, pool %d", k), f, w)
		if !sameItems(base, got) {
			t.Errorf("detectPar(%d) differs from clDetectItems", k)
		}
	}
	// walk part only: how much of the detect time is the tree walk, how much the measures
	f, w = med(func() {
		filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error { return nil })
	})
	row("appdata (300 apps)", 210000, 0.2, "bare WalkDir of whole tree", f, w)
	fmt.Println("# trees deleted by t.TempDir cleanup")
}

// sameItems compares name+size+files of two detect results as sets.
func sameItems(a, b []*clItem) bool {
	k := func(l []*clItem) []string {
		var s []string
		for _, it := range l {
			s = append(s, fmt.Sprintf("%s|%d|%d", it.Name, it.Size, it.Files))
		}
		sort.Strings(s)
		return s
	}
	return reflect.DeepEqual(k(a), k(b))
}

// BenchmarkDenied: cost of the per-file safety check that every dry measure pays.
func BenchmarkDenied(b *testing.B) {
	p := filepath.Join(os.Getenv("LOCALAPPDATA"), `App001\Cache\f001`)
	for i := 0; i < b.N; i++ {
		clDenied(p)
	}
}
