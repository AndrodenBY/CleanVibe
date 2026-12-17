//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// CV-SCAN-4 AC3: one batch walks each folder once, whatever the case or trailing slash.
func TestScan_DirSizesWalksOnce(t *testing.T) {
	dir := t.TempDir()
	e2eWrite(t, filepath.Join(dir, "a", "f.bin"), "12345")
	var walks atomic.Int32
	old := dirSizeFn
	dirSizeFn = func(p string) int64 { walks.Add(1); return dirSize(p) }
	t.Cleanup(func() { dirSizeFn = old })

	a := filepath.Join(dir, "a")
	got := dirSizes([]string{a, strings.ToUpper(a), a + `\`})
	if walks.Load() != 1 {
		t.Fatalf("walks = %d, want 1", walks.Load())
	}
	for i, n := range got {
		if n != 5 {
			t.Fatalf("size[%d] = %d, want 5", i, n)
		}
	}
}

// CV-SCAN-4 AC4: at most sizeWorkers walks at once, and the sizes equal the serial sizes.
func TestScan_PoolBoundedAndMatchesSerial(t *testing.T) {
	root := t.TempDir()
	var dirs []string
	for i := 0; i < 40; i++ {
		d := filepath.Join(root, fmt.Sprintf("d%02d", i))
		for j := 0; j <= i%5; j++ {
			e2eWrite(t, filepath.Join(d, fmt.Sprintf("f%d.txt", j)), strings.Repeat("x", i+j))
		}
		dirs = append(dirs, d)
	}
	var cur, peak atomic.Int32
	old := dirSizeFn
	dirSizeFn = func(p string) int64 {
		n := cur.Add(1)
		for {
			m := peak.Load()
			if n <= m || peak.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond) // keep walks overlapping
		defer cur.Add(-1)
		return dirSize(p)
	}
	t.Cleanup(func() { dirSizeFn = old })

	got := dirSizes(dirs)
	if p := peak.Load(); p > sizeWorkers || p < 2 {
		t.Fatalf("peak walks = %d, want 2..%d", p, sizeWorkers)
	}
	for i, d := range dirs {
		if want := dirSize(d); got[i] != want {
			t.Fatalf("%s: pool %d, serial %d", d, got[i], want)
		}
	}
}

// CV-SCAN-4 AC6: a missing folder counts 0, a junction inside a folder is not entered,
// and the run changes nothing on disk.
func TestScan_DirSizesUnreadableAndJunction(t *testing.T) {
	root := t.TempDir()
	big := filepath.Join(root, "big")
	e2eWrite(t, filepath.Join(big, "data.bin"), strings.Repeat("x", 1000))
	app := filepath.Join(root, "app")
	e2eWrite(t, filepath.Join(app, "a.txt"), "abc")
	link := filepath.Join(app, "link")
	if err := makeJunction(link, big); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing")

	got := dirSizes([]string{app, missing, big})
	if got[0] != 3 || got[1] != 0 || got[2] != 1000 {
		t.Fatalf("sizes = %v, want [3 0 1000]", got)
	}
	if !junctionTo(link, big) || exists(missing) {
		t.Fatal("the run changed the disk")
	}
}

// CV-SCAN-4: pool runs every index once, also with fewer items than workers and with none.
func TestScan_PoolRunsEachIndexOnce(t *testing.T) {
	for _, n := range []int{0, 1, sizeWorkers - 1, 3 * sizeWorkers} {
		var mu sync.Mutex
		seen := map[int]int{}
		pool(n, func(i int) { mu.Lock(); seen[i]++; mu.Unlock() })
		if len(seen) != n {
			t.Fatalf("n=%d: ran %d indexes", n, len(seen))
		}
		for i, c := range seen {
			if c != 1 || i < 0 || i >= n {
				t.Fatalf("n=%d: index %d ran %d times", n, i, c)
			}
		}
	}
}

// CV-SCAN-4 AC1/AC5: clDetectItems in the pool gives the same items, sizes and order as a serial measure.
func TestScan_DetectPoolSameAsSerial(t *testing.T) {
	local, roaming := t.TempDir(), t.TempDir()
	clSetenv(t, "LOCALAPPDATA", local)
	clSetenv(t, "APPDATA", roaming)
	for i := 0; i < 30; i++ {
		for _, sub := range []string{"Cache", "Logs"} {
			e2eWrite(t, filepath.Join(local, fmt.Sprintf("App%02d", i), sub, "x.dat"), strings.Repeat("y", i*10+len(sub)))
		}
	}
	e2eWrite(t, filepath.Join(roaming, "Tool", "temp", "t.tmp"), "tmp")
	if err := os.MkdirAll(filepath.Join(local, "Empty", "Cache"), 0o755); err != nil { // size 0: not listed
		t.Fatal(err)
	}

	got := clDetectItems(nil, nil)
	if len(got) != 61 {
		t.Fatalf("items = %d, want 61", len(got))
	}
	for _, it := range got {
		serial := &clItem{ID: it.ID, Name: it.Name, Kind: it.Kind, Paths: it.Paths, mode: it.mode}
		serial.measure(nil)
		if serial.Size != it.Size || serial.Files != it.Files {
			t.Fatalf("%s: pool %d/%d, serial %d/%d", it.Name, it.Size, it.Files, serial.Size, serial.Files)
		}
	}
	for i := 1; i < len(got); i++ { // walk order: lexical inside each root, LOCALAPPDATA first
		a, b := got[i-1].Name, got[i].Name
		if strings.HasPrefix(a, local) == strings.HasPrefix(b, local) && strings.ToLower(a) > strings.ToLower(b) {
			t.Fatalf("order changed: %s before %s", a, b)
		}
	}
}

// CV-SCAN-4 AC6: like the old single WalkDir, a root that is a junction is not entered,
// and a junction one level down is not entered either.
func TestScan_DetectRootJunctionNotEntered(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	e2eWrite(t, filepath.Join(real, "App", "Cache", "c.bin"), "cache")
	rootLink := filepath.Join(root, "rootlink")
	if err := makeJunction(rootLink, real); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(root, "local")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := makeJunction(filepath.Join(local, "Lnk"), real); err != nil {
		t.Fatal(err)
	}
	clSetenv(t, "LOCALAPPDATA", rootLink)
	clSetenv(t, "APPDATA", local)
	if got := clDetectItems(nil, nil); len(got) != 0 {
		t.Fatalf("entered a junction: %v", got[0].Name)
	}
}
