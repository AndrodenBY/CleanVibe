//go:build windows

package main

// Scan benchmarks (CV-SCAN-1 spike, CV-SCAN-4): dirSize and clDetectItems on synthetic trees,
// next to prototypes (bounded worker pool, per-run size cache, parallel sub-folder walk).
//   go test -run '^$' -bench '^BenchmarkScan_' -benchtime 3x -count 6 . | benchstat -
// The trees are built once into %TEMP%\cleanvibe-bench-<benchVer> and kept, so later runs do not
// rebuild 420,000 files (and Defender does not scan them again). -short runs the "deep" tree only.
// Each sub-benchmark also reports the exact work of one op: dirs/op (folders opened), files/op
// (files visited), dirsize/op (dirSize calls), owners/op (owner lookups), and ns/file (time per
// file of the tree, so variants on one tree compare directly).

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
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
	scanTick(true)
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
			scanTick(false)
			if i, err := e.Info(); err == nil {
				n += onDisk(filepath.Join(p, e.Name()), i, fileAttrs(i))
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
				if err == nil && d.Type().IsRegular() {
					scanTick(false)
				}
				return nil
			}
			if fi, e := d.Info(); e != nil || clIsLink(fi) || strings.Count(p, `\`)-base > 6 || strings.EqualFold(d.Name(), "Packages") {
				return filepath.SkipDir
			}
			if !names[strings.ToLower(d.Name())] {
				scanTick(true)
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

// ---- fixture trees: built once into a persistent folder ----

// benchVer names the fixture folder. Bump it when a builder changes a tree's layout.
const benchVer = "v1"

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

// writeFiles makes folder d with n files f000, f001, ... that hold data.
func writeFiles(tb testing.TB, d string, n int, data []byte) {
	if err := os.MkdirAll(d, 0o755); err != nil {
		tb.Error(err)
		return
	}
	for j := 0; j < n; j++ {
		if err := os.WriteFile(filepath.Join(d, fmt.Sprintf("f%03d", j)), data, 0o644); err != nil {
			tb.Error(err)
			return
		}
	}
}

func buildBig(tb testing.TB, root string) { // 1000 sparse files x 100 MB in 10 folders = 100 GB logical
	data := make([]string, 10)
	for i := range data {
		data[i] = filepath.Join(root, fmt.Sprintf("d%02d", i))
		if err := os.MkdirAll(data[i], 0o755); err != nil {
			tb.Error(err)
			return
		}
	}
	parallelDo(1000, func(i int) {
		if err := benchSparse(filepath.Join(data[i%10], fmt.Sprintf("f%04d.bin", i)), 100<<20); err != nil {
			tb.Error(err)
		}
	})
}

func buildSmall(tb testing.TB, root string) { // 200,000 x 1 KB in 2000 folders (100 each), all under root\app
	kb := make([]byte, 1024)
	parallelDo(2000, func(i int) { writeFiles(tb, filepath.Join(root, "app", fmt.Sprintf("d%04d", i)), 100, kb) })
}

func buildDeep(tb testing.TB, root string) { // 20 levels, 500 files per level
	d := filepath.Join(root, "deep")
	for l := 0; l < 20; l++ {
		d = filepath.Join(d, fmt.Sprintf("level%02d", l))
		writeFiles(tb, d, 500, []byte("x"))
	}
}

// buildAppData: root\Local holds 300 apps x (Cache 300 + Logs 100 + data 300 files), root\Roaming is empty.
func buildAppData(tb testing.TB, root string) {
	if err := os.MkdirAll(filepath.Join(root, "Roaming"), 0o755); err != nil {
		tb.Error(err)
		return
	}
	kb := make([]byte, 1024)
	parallelDo(300, func(i int) {
		a := filepath.Join(root, "Local", fmt.Sprintf("App%03d", i))
		writeFiles(tb, filepath.Join(a, "Cache"), 300, kb)
		writeFiles(tb, filepath.Join(a, "Logs"), 100, kb)
		writeFiles(tb, filepath.Join(a, `User Data\Default`), 300, kb)
	})
}

type benchFix struct {
	name  string
	files int // files in the tree: ns/file divides by this
	build func(testing.TB, string)
}

var (
	fixBig     = benchFix{"big", 1000, buildBig}
	fixSmall   = benchFix{"small", 200000, buildSmall}
	fixDeep    = benchFix{"deep", 10000, buildDeep}
	fixAppData = benchFix{"appdata", 210000, buildAppData}
)

// benchTree returns the folder of tree f under $CLEANVIBE_BENCH_ROOT (default
// %TEMP%\cleanvibe-bench-<benchVer>; a custom root does not hold the version) and builds it
// when its marker is missing. The marker is written last and lives outside the tree, so a
// half-built tree is built again and the marker is never counted as a tree file.
func benchTree(b *testing.B, f benchFix) string {
	if testing.Short() && f.name != "deep" {
		b.Skip("heavy tree: skipped with -short")
	}
	base := os.Getenv("CLEANVIBE_BENCH_ROOT") // bench_cold.ps1 points it at a VHDX folder
	if base == "" {
		base = filepath.Join(os.TempDir(), "cleanvibe-bench-"+benchVer)
	}
	dir, mark := filepath.Join(base, f.name), filepath.Join(base, f.name+".done")
	if _, err := os.Stat(mark); err == nil {
		return dir
	}
	if err := os.RemoveAll(dir); err != nil {
		b.Fatal(err)
	}
	t0 := time.Now()
	f.build(b, dir)
	if b.Failed() {
		b.FailNow()
	}
	if err := os.WriteFile(mark, nil, 0o644); err != nil {
		b.Fatal(err)
	}
	b.Logf("built %s in %.1fs", dir, time.Since(t0).Seconds())
	return dir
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

// ---- timing and work counters ----

// benchRun runs fn once with the work counters on and checks its result with ok (not timed).
// Then it times fn with the counters off and reports the counted work of that one op.
// The counters go through scanCountFn, dirSizeFn and clOwnerExesFn: fn must call dirSizeFn, not dirSize.
func benchRun[T any](b *testing.B, files int, fn func() T, ok func(T) bool) {
	var dirs, nfiles, sizes, owners atomic.Int64
	oldS, oldD, oldO := scanCountFn, dirSizeFn, clOwnerExesFn
	scanCountFn = func(dir bool) {
		if dir {
			dirs.Add(1)
		} else {
			nfiles.Add(1)
		}
	}
	dirSizeFn = func(p string) int64 { sizes.Add(1); return oldD(p) }
	clOwnerExesFn = func(p string) []string { owners.Add(1); return oldO(p) }
	got := fn()
	scanCountFn, dirSizeFn, clOwnerExesFn = oldS, oldD, oldO
	if !ok(got) {
		b.Fatal("result differs from the serial reference")
	}
	for b.Loop() {
		fn()
	}
	b.ReportMetric(float64(dirs.Load()), "dirs/op")
	b.ReportMetric(float64(nfiles.Load()), "files/op")
	b.ReportMetric(float64(sizes.Load()), "dirsize/op")
	b.ReportMetric(float64(owners.Load()), "owners/op")
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(files), "ns/file")
}

// BenchmarkScan_DirSize sizes each tree with dirSize and the prototypes. The "1" variants size
// the whole tree as one folder, the "Many" variants size its sub-folders as separate units.
func BenchmarkScan_DirSize(b *testing.B) {
	b.Setenv("CLEANVIBE_HOME", b.TempDir()) // never the real moves.json
	for _, f := range []benchFix{fixBig, fixSmall, fixDeep} {
		b.Run(f.name, func(b *testing.B) {
			one := benchTree(b, f)
			if f.name == "small" {
				one = filepath.Join(one, "app") // 2000 units
			}
			many := children(one)
			want := dirSizeFn(one)
			run := func(name string, fn func() int64) {
				b.Run(name, func(b *testing.B) { benchRun(b, f.files, fn, func(n int64) bool { return n == want }) })
			}
			run("serial1", func() int64 { return dirSizeFn(one) })
			run("recursive16", func() int64 { return dirSizePar(one, make(chan struct{}, 16)) })
			run("serialMany", func() (n int64) {
				for _, m := range many {
					n += dirSizeFn(m)
				}
				return
			})
			run("dirSizes8Many", func() int64 { return sum(dirSizes(many)) }) // production pool
			run("pool16Many", func() int64 { return sum(sizesPool(many, 16, dirSizeFn)) })
			// size cache: 3 consumers (measure, clean, apps) ask for the same folders
			run("3passNoCache", func() (n int64) {
				for r := 0; r < 3; r++ {
					n = 0
					for _, m := range many {
						n += dirSizeFn(m)
					}
				}
				return
			})
			run("3passCache16", func() (n int64) {
				c := newSizeCache(dirSizeFn)
				for r := 0; r < 3; r++ {
					n = sum(sizesPool(many, 16, c.size))
				}
				return
			})
		})
	}
}

// BenchmarkScan_Detect runs cache detection on 300 fake apps (210,000 files) under fake
// LOCALAPPDATA and APPDATA: clDetectItems, the spike prototype (no owner lookup), and a bare WalkDir.
func BenchmarkScan_Detect(b *testing.B) {
	b.Setenv("CLEANVIBE_HOME", b.TempDir()) // never the real moves.json
	dir := benchTree(b, fixAppData)
	local := filepath.Join(dir, "Local")
	b.Setenv("LOCALAPPDATA", local)
	b.Setenv("APPDATA", filepath.Join(dir, "Roaming"))
	base := clDetectItems(nil, nil) // also builds the shared owner index, so no op pays for it
	if len(base) == 0 {
		b.Fatal("clDetectItems found nothing in the fixture")
	}
	same := func(got []*clItem) bool { return sameItems(base, got) }
	b.Run("clDetectItems", func(b *testing.B) {
		benchRun(b, fixAppData.files, func() []*clItem { return clDetectItems(nil, nil) }, same)
	})
	for _, k := range []int{8, 16} {
		b.Run(fmt.Sprintf("detectPar%d", k), func(b *testing.B) {
			benchRun(b, fixAppData.files, func() []*clItem { return detectPar(nil, nil, k) }, same)
		})
	}
	// walk part only: how much of the detect time is the tree walk, how much the measures
	b.Run("bareWalkDir", func(b *testing.B) {
		benchRun(b, fixAppData.files, func() (n int) {
			filepath.WalkDir(local, func(_ string, d fs.DirEntry, err error) error {
				if err == nil && (d.IsDir() || d.Type().IsRegular()) {
					scanTick(d.IsDir())
					if !d.IsDir() {
						n++
					}
				}
				return nil
			})
			return
		}, func(n int) bool { return n == fixAppData.files })
	})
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
