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
	"regexp"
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
	K map[string]int `json:"k,omitempty"` // kept file name -> size bucket (Chromium markers)
}

type shapeFile struct {
	Kept []string   `json:"kept"` // distinct kept names seen, for review
	Dirs []shapeDir `json:"dirs"`
}

// shapeKeep lists the names detection matches on, lower case: the detect names, the folder it
// skips, and the Chromium markers. App names from rules.json are hashed: detection does not need them.
func shapeKeep() map[string]bool {
	keep := map[string]bool{"packages": true}
	for n := range clDetectNames {
		keep[n] = true
	}
	for _, m := range clChromiumMarkers {
		keep[strings.ToLower(m)] = true
	}
	return keep
}

func shapeKept(keep map[string]bool, name string) bool { return keep[strings.ToLower(name)] }

// shapeOwnTemp matches the %TEMP% children that go test and the scan benches make
// (t.TempDir, go build, cleanvibe-bench-*, the cleanvibe-shape-* replay cache).
var shapeOwnTemp = regexp.MustCompile(`^(Test|Benchmark|Fuzz|go-build|cleanvibe-)`)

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
	tmp := filepath.Clean(os.TempDir())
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
			if d.IsDir() && strings.EqualFold(filepath.Dir(p), tmp) && shapeOwnTemp.MatchString(d.Name()) {
				return filepath.SkipDir // this repo's own test and bench trees are not the profile
			}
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
	bench := filepath.Join(src, `L\Temp\BenchmarkScan_X123`) // a bench tree in %TEMP%: skipped, so Temp stays empty
	os.MkdirAll(bench, 0o755)
	os.WriteFile(filepath.Join(bench, "big"), []byte("123456789"), 0o644)
	t.Setenv("TMP", filepath.Join(src, `L\Temp`))
	s := shapeCapture(map[string]string{"LOCALAPPDATA": filepath.Join(src, "L"), "APPDATA": filepath.Join(src, "A")})
	shape := filepath.Join(t.TempDir(), "s.json.gz")
	if err := shapeWrite(shape, s); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	for _, bad := range []string{"SecretApp", "Other", "secret", "hello", "User Data", "Default", "Benchmark"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("shape holds %q: %s", bad, b)
		}
	}
	if got := strings.Join(s.Kept, ","); got != "Cache,GPUCache,Local State,Temp,logs" {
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
	sort.Strings(got)                                       // order follows the hashed names, which change with the salt
	if strings.Join(got, ",") != "Cache4,GPUCache4,logs4" { // 5 bytes -> bucket 3 -> 4 bytes
		t.Errorf("detected %v", got)
	}
}

// shapeCachedTree returns a replayed tree in %TEMP%\cleanvibe-shape-<fixture hash>, building it only
// when its .ready marker (which holds the file count) is missing. The tree is kept between runs:
// replaying 810k sparse files takes about 10 minutes. Delete the folder to free it.
func shapeCachedTree(tb testing.TB, shapePath string) (root string, files int) {
	raw, err := os.ReadFile(shapePath)
	if err != nil {
		tb.Fatal(err)
	}
	h := sha256.Sum256(raw)
	root = filepath.Join(os.TempDir(), "cleanvibe-shape-"+hex.EncodeToString(h[:6]))
	ready := filepath.Join(root, ".ready")
	if b, err := os.ReadFile(ready); err == nil {
		if _, err := fmt.Sscan(string(b), &files); err == nil {
			return root, files
		}
	}
	os.RemoveAll(root) // a half-built tree from a stopped run
	files = buildShapeTree(tb, root, shapePath)
	if tb.Failed() {
		tb.FailNow()
	}
	if err := os.WriteFile(ready, []byte(fmt.Sprint(files)), 0o644); err != nil {
		tb.Fatal(err)
	}
	return root, files
}

// BenchmarkScan_Shape runs clDetectItems on the replayed real shape. The outer function runs once
// because it calls b.Run. walk is the baseline: one plain WalkDir with Info over both roots.
func BenchmarkScan_Shape(b *testing.B) {
	if _, err := os.Stat(shapeFixture); err != nil {
		b.Skip("no " + shapeFixture + ", run TestScan_ShapeCapture first")
	}
	root, n := shapeCachedTree(b, shapeFixture)
	roots := []string{filepath.Join(root, "LOCALAPPDATA"), filepath.Join(root, "APPDATA")}
	b.Setenv("CLEANVIBE_HOME", b.TempDir())
	b.Setenv("LOCALAPPDATA", roots[0])
	b.Setenv("APPDATA", roots[1])
	b.Run("walk", func(b *testing.B) {
		var files int
		for b.Loop() {
			files = 0
			for _, r := range roots {
				filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						if _, err := d.Info(); err == nil {
							files++
						}
					}
					return nil
				})
			}
		}
		b.ReportMetric(float64(files), "files")
	})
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
