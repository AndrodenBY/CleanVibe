//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestScan_HotPathAllocs fails when a per-file step of the scan walk allocates more than before.
// Alloc counts are stable, timings are not (known-problems G3). Limits are the measured count + 1.
// Counts are the same under -race (go1.27.5), so the test runs there too.
// The paths are fixed and have no ~: a ~ makes clNorm call GetLongPathName, which allocates more.
// No env var changes here, so no clSetenv: AllocsPerRun makes one warm-up call, which builds the deny table.
func TestScan_HotPathAllocs(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(f)
	if err != nil {
		t.Fatal(err)
	}
	p := `C:\CvAllocGate\App001\Cache\F001.tmp` // mixed case: clNorm must lower it (1 alloc)
	keep := []string{`C:\CvAllocGate\Keep`}
	dry, dryKeep := &clOpts{Dry: true}, &clOpts{Dry: true, Keep: keep}
	var st clStats
	for _, c := range []struct {
		name string
		max  float64
		fn   func()
	}{
		{"clDenied", 2, func() { clDenied(p) }},                                 // measured 1 (CV-CLEAN-17: was 89)
		{"clKept one entry", 3, func() { clKept(p, keep) }},                     // measured 2
		{"eat file dry", 3, func() { dry.eat(nil, p, fi, &st, true) }},          // measured 2: clDenied + fi.Sys
		{"eat file dry keep", 5, func() { dryKeep.eat(nil, p, fi, &st, true) }}, // measured 4
	} {
		n := testing.AllocsPerRun(200, c.fn)
		t.Logf("%s: %v allocs per call, limit %v", c.name, n, c.max)
		if n > c.max {
			t.Errorf("%s: over the limit", c.name)
		}
	}
	if st.Denied != 0 || st.Kept != 0 || st.Files == 0 {
		t.Errorf("path not counted as an ordinary file: %+v", st)
	}
}
