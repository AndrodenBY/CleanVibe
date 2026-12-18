//go:build windows

package main

// CV-SCAN-4: replay the shape of a real profile (long tail, deep caches) instead of 300 equal apps.
// Capture (reads the real LOCALAPPDATA and APPDATA, writes testdata/scan_shape.json.gz):
//   $env:SHAPE_CAPTURE=1; go test -run TestScan_ShapeCapture -v -timeout 30m
// Replay: go test -run '^$' -bench BenchmarkScan_Shape -benchtime 1x -timeout 60m
// The fixture keeps no file contents and no real names, except the generic names the scanner
// matches on (shapeKeep). Every other name is a salted hash; the salt is random and never stored.

import (
	"compress/gzip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const shapeFixture = `testdata\scan_shape.json.gz`

// shapeDir is one folder. Dirs are in walk order, so a parent comes before its children.
type shapeDir struct {
	P int            `json:"p"`           // parent index, -1 for a root
	N string         `json:"n"`           // kept name, or hash
	F []int          `json:"f,omitempty"` // file count per size bucket: 0 = empty, b = [2^(b-1), 2^b) bytes
	K map[string]int `json:"k,omitempty"` // kept file name -> size bucket (Chromium markers, thumbcache_*.db)
}

type shapeFile struct {
	Kept []string   `json:"kept"` // distinct kept names seen, for review
	Dirs []shapeDir `json:"dirs"`
}

// shapeKeep lists the names the scanner matches on, lower case. Patterns may hold * and ?.
func shapeKeep() []string {
	// Same list as clDetectItems (local there), plus the folder it skips.
	keep := []string{"cache", "code cache", "gpucache", "dawncache", "shadercache", "crashpad",
		"crashdumps", "logs", "temp", "tmp", "packages"}
	for _, m := range clChromiumMarkers {
		keep = append(keep, strings.ToLower(m))
	}
	rules, err := clParseRules(clRulesJSON)
	if err != nil {
		panic(err)
	}
	for _, r := range rules {
		for _, p := range append(append([]string{}, r.Paths...), r.Each...) {
			for _, s := range strings.Split(p, `\`) {
				if s != "" && s[0] != '*' && !strings.Contains(s, "%") { // "*" and "*.dmp" would keep any name
					keep = append(keep, strings.ToLower(s))
				}
			}
		}
	}
	return keep
}

func shapeKept(keep []string, name string) bool {
	n := strings.ToLower(name)
	for _, k := range keep {
		if ok, _ := filepath.Match(k, n); ok {
			return true
		}
	}
	return false
}

// shapeCapture walks each root read-only. Links and reparse points are recorded as nothing.
func shapeCapture(roots map[string]string) shapeFile {
	key := make([]byte, 32)
	rand.Read(key)
	hash := func(s string) string {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(strings.ToLower(s)))
		return hex.EncodeToString(m.Sum(nil)[:4])
	}
	keep := shapeKeep()
	seen := map[string]bool{}
	name := func(s string) string {
		if shapeKept(keep, s) {
			seen[s] = true
			return s
		}
		return hash(s)
	}
	var out shapeFile
	labels := make([]string, 0, len(roots))
	for l := range roots {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	for _, label := range labels {
		idx := map[string]int{}
		filepath.WalkDir(roots[label], func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable: WalkDir already skips its content
			}
			fi, err := d.Info()
			if err != nil || clIsLink(fi) {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if p == roots[label] {
				idx[p] = len(out.Dirs)
				out.Dirs = append(out.Dirs, shapeDir{P: -1, N: label})
				return nil
			}
			parent := idx[filepath.Dir(p)]
			if d.IsDir() {
				idx[p] = len(out.Dirs)
				out.Dirs = append(out.Dirs, shapeDir{P: parent, N: name(d.Name())})
				return nil
			}
			b := bits.Len64(uint64(fi.Size()))
			sd := &out.Dirs[parent]
			if shapeKept(keep, d.Name()) {
				if sd.K == nil {
					sd.K = map[string]int{}
				}
				seen[d.Name()] = true
				sd.K[d.Name()] = b
				return nil
			}
			for len(sd.F) <= b {
				sd.F = append(sd.F, 0)
			}
			sd.F[b]++
			return nil
		})
	}
	for k := range seen {
		out.Kept = append(out.Kept, k)
	}
	sort.Strings(out.Kept)
	return out
}

func shapeWrite(path string, s shapeFile) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	if err := json.NewEncoder(z).Encode(s); err != nil {
		f.Close()
		return err
	}
	if err := z.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func shapeRead(tb testing.TB, path string) shapeFile {
	f, err := os.Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		tb.Fatal(err)
	}
	var s shapeFile
	if err := json.NewDecoder(z).Decode(&s); err != nil {
		tb.Fatal(err)
	}
	return s
}

// buildShapeTree recreates the shape under root (root\LOCALAPPDATA, root\APPDATA) with sparse files
// of the bucket's lower size, and returns the number of files.
func buildShapeTree(tb testing.TB, root string, shapePath string) int {
	s := shapeRead(tb, shapePath)
	paths := make([]string, len(s.Dirs))
	for i, d := range s.Dirs {
		if d.P < 0 {
			paths[i] = filepath.Join(root, d.N)
		} else {
			paths[i] = filepath.Join(paths[d.P], d.N)
		}
		if err := os.MkdirAll(paths[i], 0o755); err != nil {
			tb.Fatal(err)
		}
	}
	mk := func(p string, b int) error {
		if b == 0 {
			return os.WriteFile(p, nil, 0o644)
		}
		return benchSparse(p, int64(1)<<(b-1))
	}
	n := 0
	for _, d := range s.Dirs {
		n += len(d.K)
		for _, c := range d.F {
			n += c
		}
	}
	pool(len(s.Dirs), func(i int) {
		d := s.Dirs[i]
		for name, b := range d.K {
			if err := mk(filepath.Join(paths[i], name), b); err != nil {
				tb.Error(err)
				return
			}
		}
		j := 0
		for b, c := range d.F {
			for ; c > 0; c-- {
				if err := mk(filepath.Join(paths[i], fmt.Sprintf("f%d", j)), b); err != nil {
					tb.Error(err)
					return
				}
				j++
			}
		}
	})
	return n
}

func TestScan_ShapeCapture(t *testing.T) {
	if os.Getenv("SHAPE_CAPTURE") != "1" {
		t.Skip("set SHAPE_CAPTURE=1 to capture the real profile shape into " + shapeFixture)
	}
	s := shapeCapture(map[string]string{"LOCALAPPDATA": os.Getenv("LOCALAPPDATA"), "APPDATA": os.Getenv("APPDATA")})
	os.MkdirAll("testdata", 0o755)
	if err := shapeWrite(shapeFixture, s); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(shapeFixture)
	t.Logf("%d dirs, %d bytes, kept: %q", len(s.Dirs), fi.Size(), s.Kept)
}

// TestScan_ShapeRoundTrip: secret names never reach the file, kept names do, and the replay detects the same.
func TestScan_ShapeRoundTrip(t *testing.T) {
	src := t.TempDir()
	for _, p := range []string{`L\SecretApp\Cache`, `L\SecretApp\User Data\Default\GPUCache`, `A\Other\logs`} {
		os.MkdirAll(filepath.Join(src, p), 0o755)
		os.WriteFile(filepath.Join(src, p, "secret.txt"), []byte("hello"), 0o644)
	}
	os.WriteFile(filepath.Join(src, `L\SecretApp\User Data\Local State`), []byte("{}"), 0o644)
	s := shapeCapture(map[string]string{"LOCALAPPDATA": filepath.Join(src, "L"), "APPDATA": filepath.Join(src, "A")})
	shape := filepath.Join(t.TempDir(), "s.json.gz")
	if err := shapeWrite(shape, s); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	for _, bad := range []string{"SecretApp", "Other", "secret", "hello"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("shape holds %q: %s", bad, b)
		}
	}
	if got := strings.Join(s.Kept, ","); got != "Cache,Default,GPUCache,Local State,User Data,logs" {
		t.Errorf("kept = %s", got)
	}
	dst := t.TempDir()
	if n := buildShapeTree(t, dst, shape); n != 4 {
		t.Errorf("replayed %d files, want 4", n)
	}
	t.Setenv("CLEANVIBE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", filepath.Join(dst, "LOCALAPPDATA"))
	t.Setenv("APPDATA", filepath.Join(dst, "APPDATA"))
	var got []string
	for _, it := range clDetectItems(nil, nil) {
		got = append(got, filepath.Base(it.Name)+fmt.Sprint(it.Size))
	}
	if strings.Join(got, ",") != "Cache4,GPUCache4,logs4" { // 5 bytes -> bucket 3 -> 4 bytes
		t.Errorf("detected %v", got)
	}
}

// BenchmarkScan_Shape runs clDetectItems on the replayed real shape. The tree is built once:
// the outer function runs once because it calls b.Run.
func BenchmarkScan_Shape(b *testing.B) {
	if _, err := os.Stat(shapeFixture); err != nil {
		b.Skip("no " + shapeFixture + ", run TestScan_ShapeCapture first")
	}
	root := b.TempDir()
	n := buildShapeTree(b, root, shapeFixture)
	b.Setenv("CLEANVIBE_HOME", filepath.Join(root, "home"))
	b.Setenv("LOCALAPPDATA", filepath.Join(root, "LOCALAPPDATA"))
	b.Setenv("APPDATA", filepath.Join(root, "APPDATA"))
	b.Run("detect", func(b *testing.B) {
		var items []*clItem
		for b.Loop() {
			items = clDetectItems(nil, nil)
		}
		var size int64
		for _, it := range items {
			size += it.Size
		}
		b.ReportMetric(float64(n), "files")
		b.ReportMetric(float64(len(items)), "items")
		b.ReportMetric(float64(size)/(1<<30), "GB")
	})
}
