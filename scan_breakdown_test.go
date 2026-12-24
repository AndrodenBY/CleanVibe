//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// CV-SCAN-7: scan --details.

// bdFile makes a sparse file. bdFakeSizes makes its size on disk mb megabytes: the name holds the number.
func bdFile(t *testing.T, dir string, mb int) {
	t.Helper()
	sparseFile(t, filepath.Join(dir, strconv.Itoa(mb)+".bin"))
}

func bdFakeSizes(t *testing.T) {
	t.Helper()
	old := allocSizeFn
	t.Cleanup(func() { allocSizeFn = old })
	allocSizeFn = func(p string) (int64, error) {
		mb, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(p), ".bin"), 10, 64)
		return mb << 20, err
	}
}

// bdTree gives one item with two paths (1250 MB) and one small item. AC5: b holds a link to a folder of 5000 MB
// and a folder of 6000 MB that cannot be read.
func bdTree(t *testing.T) (root string, rules []clRule) {
	t.Helper()
	bdFakeSizes(t)
	root = t.TempDir()
	t.Setenv("CVT", root)
	bdFile(t, filepath.Join(root, "a", "big", "deep"), 600)
	bdFile(t, filepath.Join(root, "a", "big"), 100)
	bdFile(t, filepath.Join(root, "a", "small"), 50)
	bdFile(t, filepath.Join(root, "a"), 200) // a file is a child too
	bdFile(t, filepath.Join(root, "b", "mid"), 300)
	bdFile(t, filepath.Join(root, "outside"), 5000)
	clJunction(t, filepath.Join(root, "b", "link"), filepath.Join(root, "outside"))
	noRead := filepath.Join(root, "b", "noread")
	bdFile(t, noRead, 6000)
	aclIcacls(t, noRead, "/deny", "*S-1-1-0:(RD)")
	t.Cleanup(func() { aclIcacls(t, noRead, "/remove:d", "*S-1-1-0") }) // so that TempDir can remove it
	bdFile(t, filepath.Join(root, "little", "x"), 1023)
	rules, err := clParseRules([]byte(`[
	{"id":"two","name":"Two","kind":"dir","paths":["%CVT%\\a","%CVT%\\b"],"safe":true},
	{"id":"little","name":"Little","kind":"dir","paths":["%CVT%\\little"],"safe":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	return root, rules
}

func bdScan(t *testing.T, f clFlagSet, rules []clRule) string {
	t.Helper()
	f.skip = clDetectedID // the detected search reads the real AppData
	var b bytes.Buffer
	if err := clScanWith(&b, f, rules, clEnv{}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestScan_DetailsText(t *testing.T) { // AC1, AC2, AC5
	root, rules := bdTree(t)
	plain := bdScan(t, clFlagSet{}, rules)
	lines := strings.SplitAfterN(plain, "\n", 2)
	if !strings.Contains(lines[0], "Two") || !strings.Contains(lines[0], "1 locked, 1 links") || !strings.Contains(lines[1], "Little") {
		t.Fatalf("scan:\n%s", plain)
	}
	want := lines[0]
	for _, c := range []clPart{
		{filepath.Join(root, "a", "big"), 700 << 20},
		{filepath.Join(root, "b", "mid"), 300 << 20},
		{filepath.Join(root, "a", "200.bin"), 200 << 20},
	} {
		want += fmt.Sprintf("    %10s  %s\n", human(c.Size), c.Path)
	}
	want += lines[1] // 1023 MB: no breakdown
	if got := bdScan(t, clFlagSet{details: true}, rules); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestScan_DetailsJSON(t *testing.T) { // AC3
	root, rules := bdTree(t)
	parse := func(f clFlagSet) (items []map[string]any) {
		var m struct{ Items []map[string]any }
		if err := json.Unmarshal([]byte(bdScan(t, f, rules)), &m); err != nil || len(m.Items) != 2 {
			t.Fatal(err, m)
		}
		return m.Items
	}
	plain, det := parse(clFlagSet{json: true}), parse(clFlagSet{json: true, details: true})
	want := []any{
		map[string]any{"path": filepath.Join(root, "a", "big"), "bytes": float64(700 << 20)},
		map[string]any{"path": filepath.Join(root, "b", "mid"), "bytes": float64(300 << 20)},
		map[string]any{"path": filepath.Join(root, "a", "200.bin"), "bytes": float64(200 << 20)},
	}
	if !reflect.DeepEqual(det[0]["largest"], want) {
		t.Errorf("largest: %v", det[0]["largest"])
	}
	delete(det[0], "largest")
	if !reflect.DeepEqual(plain, det) { // also: no largest in plain, and none in the small item
		t.Errorf("plain:   %v\ndetails: %v", plain, det)
	}

	// clean shares the item type: it shows no breakdown.
	var b bytes.Buffer
	if err := clCleanWith(&b, clFlagSet{json: true}, rules, clEnv{}); err != nil || strings.Contains(b.String(), "largest") {
		t.Errorf("clean: %v\n%s", err, b.String())
	}
}

func TestScan_DetailsOpensNoMoreFolders(t *testing.T) { // AC4, AC5
	_, rules := bdTree(t)
	var dirs, files atomic.Int32
	old := scanCountFn
	t.Cleanup(func() { scanCountFn = old })
	scanCountFn = func(d bool) {
		if d {
			dirs.Add(1)
		} else {
			files.Add(1)
		}
	}
	for _, details := range []bool{false, true} {
		dirs.Store(0)
		files.Store(0)
		bdScan(t, clFlagSet{details: details}, rules)
		// a, big, deep, small, b, mid, noread (the try), little, x. Not the link.
		if dirs.Load() != 9 || files.Load() != 6 {
			t.Errorf("details=%v: %d folders, %d files", details, dirs.Load(), files.Load())
		}
	}
}

// The paths of a glob rule can be files. A file has no children: it competes itself.
func TestScan_DetailsGlobFiles(t *testing.T) {
	bdFakeSizes(t)
	root := t.TempDir()
	t.Setenv("CVT", root)
	for _, mb := range []int{500, 900, 800, 700} {
		bdFile(t, root, mb)
	}
	rules, err := clParseRules([]byte(`[{"id":"g","name":"G","kind":"glob","paths":["%CVT%\\*.bin"],"safe":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	items := clScanItems(rules, false, nil)
	want := []clPart{{filepath.Join(root, "900.bin"), 900 << 20}, {filepath.Join(root, "800.bin"), 800 << 20}, {filepath.Join(root, "700.bin"), 700 << 20}}
	if !reflect.DeepEqual(items[0].top, want) {
		t.Errorf("%v", items[0].top)
	}
}

func TestScan_DetailsFlag(t *testing.T) {
	if r := runCLI(t, true, "scan", "--details", "--json", "--only", "thumbnails"); r.code != 0 {
		t.Errorf("scan --details: %+v", r)
	}
	r := runCLI(t, true, "clean", "--details")
	wantUsage(t, r)
	if !strings.Contains(r.err, "--details applies only to scan") {
		t.Errorf("clean --details: %s", r.err)
	}
}
