//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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

// cpuTime is the user plus kernel time of this process.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u); err != nil {
		t.Fatal(err)
	}
	ns := func(f windows.Filetime) int64 { return (int64(f.HighDateTime)<<32 | int64(f.LowDateTime)) * 100 }
	return time.Duration(ns(k) + ns(u))
}

// CV-SCAN-5 AC1, AC7: where a real scan of this computer spends its time. Read-only.
// Run it alone on an idle computer: go test -run TestScan_Phases -v
func TestScan_Phases(t *testing.T) {
	if testing.Short() {
		t.Skip("scans the real computer")
	}
	c := exec.Command(cliBin(t), "scan") // first, so that both scans see a warm file cache
	c.Env = append(os.Environ(), "CLEANVIBE_HOME="+t.TempDir())
	s := time.Now()
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	real := time.Since(s)

	phases := map[string]time.Duration{}
	start, cpu := time.Now(), cpuTime(t)
	last := start
	mark := func(p string) {
		now := time.Now()
		phases[p] += now.Sub(last)
		last = now
	}
	scanMarkFn = mark
	t.Cleanup(func() { scanMarkFn = nil })
	rules, _, err := clLoadRules()
	if err != nil {
		t.Fatal(err)
	}
	env := clEnvNow()
	mark("rules and process list")
	sharedOwnerIndex() // a scan builds it at the first lookup: here it gets its own line
	mark("owner index")
	var out bytes.Buffer
	if err := clScanWith(&out, clFlagSet{}, rules, env); err != nil {
		t.Fatal(err)
	}
	wall := time.Since(start)
	cores := (cpuTime(t) - cpu).Seconds() / wall.Seconds()
	scanMarkFn = nil

	var names []string
	var sum time.Duration
	for p, d := range phases {
		names = append(names, p)
		sum += d
	}
	sort.Slice(names, func(i, j int) bool { return phases[names[i]] > phases[names[j]] })
	for _, p := range names {
		t.Logf("%8.3f s  %5.1f%%  %s", phases[p].Seconds(), 100*phases[p].Seconds()/wall.Seconds(), p)
	}
	t.Logf("sum of phases %.2f s, wall %.2f s, average cores busy %.2f", sum.Seconds(), wall.Seconds(), cores)
	t.Logf("`cleanvibe scan` as its own process: %.2f s", real.Seconds())
	if d := (sum - wall).Abs(); d > wall/10 {
		t.Errorf("the phases miss %v of %v: a scanMark call is missing", d, wall)
	}
}

// serially runs fn with no extra goroutines in fanOut: the reference for the parallel walks.
func serially(fn func()) {
	old := fanSlots
	fanSlots = make(chan struct{}) // no free slot, ever
	defer func() { fanSlots = old }()
	fn()
}

// CV-SCAN-5 AC4, AC5: the parallel walks give the items, sizes, order and JSON of a serial walk. A folder that
// cannot be read counts 0, a junction is not entered, and nothing changes on disk.
func TestScan_ParallelSameAsSerial(t *testing.T) {
	local, roaming, out := t.TempDir(), t.TempDir(), t.TempDir()
	clSetenv(t, "LOCALAPPDATA", local)
	clSetenv(t, "APPDATA", roaming)
	e2eWrite(t, filepath.Join(out, "Cache", "secret.bin"), strings.Repeat("s", 9999))
	for i := range 12 {
		big := filepath.Join(local, "Big", fmt.Sprintf("v%02d", i)) // one folder with everything in it
		e2eWrite(t, filepath.Join(big, "Cache", "a", "b", "x.dat"), strings.Repeat("x", 100+i))
		e2eWrite(t, filepath.Join(big, "Cache", "top.dat"), strings.Repeat("x", 10*(i%3))) // equal sizes: ties
		e2eWrite(t, filepath.Join(big, "Logs", "l.txt"), "log")
		e2eWrite(t, filepath.Join(local, "Ruled", fmt.Sprintf("r%02d", i), "Cache", "r.dat"), strings.Repeat("r", 50+i%2))
		clJunction(t, filepath.Join(big, "Cache", "link"), out)
		clJunction(t, filepath.Join(local, "Ruled", fmt.Sprintf("link%02d", i)), out)
	}
	clJunction(t, filepath.Join(local, "Big", "to-out"), out)
	noRead := filepath.Join(local, "Ruled", "r05", "Cache")
	aclIcacls(t, noRead, "/deny", "*S-1-1-0:(RD)")
	t.Cleanup(func() { aclIcacls(t, noRead, "/remove:d", "*S-1-1-0") }) // so that TempDir can remove it
	rules, err := clParseRules([]byte(`[{"id":"ruled","name":"Ruled","kind":"dir","paths":["%LOCALAPPDATA%\\Ruled"],"safe":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	scan := func() (string, []*clItem) {
		items := clScanItems(rules, true, nil)
		b, err := json.Marshal(items)
		if err != nil {
			t.Fatal(err)
		}
		return string(b), items
	}
	var want string
	var ref []*clItem
	serially(func() { want, ref = scan() })
	for range 5 {
		got, items := scan()
		if got != want {
			t.Fatalf("parallel:\n%s\nserial:\n%s", got, want)
		}
		for i := range items {
			if !reflect.DeepEqual(items[i].top, ref[i].top) {
				t.Fatalf("%s: largest children %v, serial %v", items[i].Name, items[i].top, ref[i].top)
			}
		}
	}
	if len(ref) != 25 { // 12 Cache + 12 Logs + the rule. Nothing below Ruled is detected again.
		t.Errorf("%d items, want 25", len(ref))
	}
	for _, it := range ref {
		if it.ID == "ruled" && (it.Size != 11*50+6-1 || it.Files != 11 || it.Locked != 1 || it.Links != 12) {
			t.Errorf("rule: %+v", it.clStats)
		}
	}
	if !exists(filepath.Join(out, "Cache", "secret.bin")) || !exists(noRead) {
		t.Error("the scan changed the disk")
	}
}

// CV-SCAN-5 AC4: the parallel walk keeps the first 5 messages, in name order, like the serial walk.
func TestScan_ParallelMessages(t *testing.T) {
	root := t.TempDir()
	var want []string
	for i := range 9 {
		d := filepath.Join(root, fmt.Sprintf("d%d", i))
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		want = append(want, d)
	}
	var ticks atomic.Int32
	var once sync.Once
	scanCountFn = func(dir bool) {
		if dir && ticks.Add(1) > 1 { // the root is listed: each folder becomes a junction loop, which gives an error
			once.Do(func() {
				for _, d := range want {
					clJunction(t, d, d)
				}
			})
		}
	}
	t.Cleanup(func() { scanCountFn = nil })
	st := (&clItem{Paths: []string{root}, mode: "dir"}).run(true, false, nil)
	if st.Errors != 9 || len(st.Msgs) != 5 {
		t.Fatalf("%+v", st)
	}
	for i, m := range st.Msgs {
		if !strings.HasPrefix(m, want[i]+": ") {
			t.Errorf("message %d is %q", i, m)
		}
	}
}
