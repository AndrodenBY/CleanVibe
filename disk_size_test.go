//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CV-SCAN-6: sizes of sparse and compressed files.

const sparseLen = 100 << 20

// sparseFile makes a file of 100 MB logical size with no data.
func sparseFile(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := benchSparse(p, sparseLen); err != nil {
		t.Skipf("no sparse files on this volume: %v", err)
	}
	return p
}

// sparseRule gives a dir rule on a folder with one sparse file and one normal file of 5 bytes.
func sparseRule(t *testing.T) (f string, rules []clRule) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("CVT", root)
	f = sparseFile(t, filepath.Join(root, "one", "s.bin"))
	clWrite(t, filepath.Join(root, "one", "n.bin"), "12345")
	rules, err := clParseRules([]byte(`[{"id":"one","name":"One","kind":"dir","paths":["%CVT%\\one"],"safe":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	return f, rules
}

func TestScan_SparseFileOnDiskSize(t *testing.T) { // AC1
	d := t.TempDir()
	sparseFile(t, filepath.Join(d, "s.bin"))
	if st := clRun(d, "dir", nil, true); st.Size >= 1<<20 || st.Files != 1 {
		t.Errorf("measure: %+v", st)
	}
	if n := dirSizes([]string{d})[0]; n >= 1<<20 {
		t.Errorf("dirSizes: %d", n)
	}
	if n := dirSize(d); n != sparseLen { // move needs the logical size
		t.Errorf("dirSize: %d", n)
	}

	_, rules := sparseRule(t)
	items := clScanItems(rules, false, nil)
	rep := clExecute(items, clFlagSet{}, clEnv{})
	if rep.Totals.Bytes < 5 || rep.Totals.Bytes >= 1<<20 || rep.Totals.Files != 2 {
		t.Errorf("clean dry run: %+v", rep.Totals)
	}
}

func TestScan_CompressedFileOnDiskSize(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.bin")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	mode, ret := uint16(1), uint32(0) // COMPRESSION_FORMAT_DEFAULT
	err = windows.DeviceIoControl(windows.Handle(f.Fd()), 0x9C040 /* FSCTL_SET_COMPRESSION */, (*byte)(unsafe.Pointer(&mode)), 2, nil, 0, &ret, nil)
	if err != nil {
		f.Close()
		t.Skipf("no NTFS compression on this volume: %v", err)
	}
	_, err = f.WriteString(strings.Repeat("compress me ", 100_000))
	f.Sync() // NTFS compresses on the flush
	if e := f.Close(); err != nil || e != nil {
		t.Fatal(err, e)
	}
	if n := diskSize(p); n <= 0 || n >= 600_000 {
		t.Errorf("on disk %d of 1200000", n)
	}
}

func TestScan_NormalFileNoSizeCall(t *testing.T) { // AC2
	old := allocSizeFn
	t.Cleanup(func() { allocSizeFn = old })
	allocSizeFn = func(p string) (int64, error) { t.Errorf("size call for a normal file: %s", p); return 0, nil }
	d := t.TempDir()
	clWrite(t, filepath.Join(d, "a.bin"), "12345")
	clWrite(t, filepath.Join(d, "s", "b.bin"), "123")
	if n := diskSize(d); n != 8 || dirSize(d) != 8 {
		t.Errorf("diskSize %d", n)
	}
	if st := clRun(d, "dir", nil, true); st.Size != 8 || st.Files != 2 {
		t.Errorf("%+v", st)
	}
	if f := gatherFacts(d); f.Size != 8 || f.Disk != 8 {
		t.Errorf("%+v", f)
	}
}

// diskSize has its own walk: it must agree with dirSize on links, a file root, a link root and a missing path.
func TestScan_DiskSizeWalksLikeDirSize(t *testing.T) {
	d := t.TempDir()
	real, out := filepath.Join(d, "real"), filepath.Join(d, "out")
	clWrite(t, filepath.Join(real, "a", "b", "f.bin"), "12345")
	clWrite(t, filepath.Join(out, "big.bin"), "1234567")
	clJunction(t, filepath.Join(real, "link"), out)
	for p, want := range map[string]int64{real: 5, filepath.Join(real, "link"): 0, filepath.Join(out, "big.bin"): 7, filepath.Join(d, "none"): 0} {
		if n := diskSize(p); n != want || dirSize(p) != want {
			t.Errorf("%s: diskSize %d, dirSize %d, want %d", p, n, dirSize(p), want)
		}
	}
}

func TestScan_UnreadableDiskSizeUsesLogical(t *testing.T) { // AC6
	if _, err := allocSizeFn(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("no error for a missing file")
	}
	old := allocSizeFn
	t.Cleanup(func() { allocSizeFn = old })
	allocSizeFn = func(string) (int64, error) { return 0, errors.New("denied") }
	d := t.TempDir()
	sparseFile(t, filepath.Join(d, "s.bin"))
	clWrite(t, filepath.Join(d, "z.bin"), "12345") // the walk goes on after the failure
	const want = sparseLen + 5
	if st := clRun(d, "dir", nil, true); st.Size != want || st.Files != 2 || st.Errors != 0 {
		t.Errorf("%+v", st)
	}
	if n := diskSize(d); n != want {
		t.Errorf("diskSize %d", n)
	}
}

func TestClean_SparseFreedOnDiskSize(t *testing.T) { // AC7
	f, rules := sparseRule(t)
	flags := clFlagSet{yes: true}
	rep := clExecute(clScanItems(rules, false, nil), flags, clEnv{})
	if clExists(f) {
		t.Fatal("file not deleted")
	}
	if rep.Totals.Bytes < 5 || rep.Totals.Bytes >= 1<<20 || rep.Totals.Files != 2 {
		t.Errorf("%+v", rep.Totals)
	}
	var w strings.Builder
	clRenderClean(&w, rep, flags)
	if !strings.Contains(w.String(), "freed") || strings.Contains(w.String(), "MB") {
		t.Error(w.String())
	}
}

func TestClean_SparseReclaimOnDiskSize(t *testing.T) { // AC7, a locked log that --reclaim empties
	p := sparseFile(t, filepath.Join(t.TempDir(), "s.log"))
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	var st clStats
	(&clOpts{Reclaim: true}).locked(openPar(t, p), p, fi, &st)
	if st.Reclaimed != 1 || st.Size >= 1<<20 {
		t.Errorf("%+v", st)
	}
}

func TestClean_RecycleGuardSparseLogicalSize(t *testing.T) { // AC5
	d := t.TempDir()
	f := sparseFile(t, filepath.Join(d, "s.bin"))
	calls := clFakeRecycle(t, nil)
	run := func() clStats { return (&clItem{Paths: []string{d}, mode: "dir"}).run(false, true, nil) }

	fakeCap(t, sparseLen-1, 0, nil)
	if st := run(); len(*calls) != 0 || st.Files != 0 || st.Errors != 1 || !strings.Contains(st.Msgs[0], "too big for the Recycle Bin (100.0 MB") {
		t.Errorf("guard: calls=%v %+v", *calls, st)
	}
	fakeCap(t, sparseLen, 0, nil)
	if st := run(); len(*calls) != 1 || (*calls)[0][0] != f || st.Files != 1 || st.Size >= 1<<20 {
		t.Errorf("fits: calls=%v %+v", *calls, st)
	}
}

func TestOrphans_SparseOnDiskSize(t *testing.T) { // AC3 orphans, AC5 orphans --clean
	_, local, roaming, rec := cleanSetup(t)
	sparseFile(t, filepath.Join(local, "Strong", "Cache", "s.tmp"))

	sizeLine := func(out string) string { return lineOf(out, `Local\Strong`) }
	out, err := runClean(t, local, roaming)
	if l := sizeLine(out); err != nil || l == "" || strings.Contains(l, "MB") {
		t.Errorf("orphans: %v %q\n%s", err, l, out)
	}
	out, err = runClean(t, local, roaming, "--clean")
	if l := sizeLine(out); err != nil || l == "" || strings.Contains(out, "MB") {
		t.Errorf("orphans --clean: %v %q\n%s", err, l, out)
	}
	fakeCap(t, sparseLen-1, 0, nil)
	out, err = runClean(t, local, roaming, "--clean", "--yes", "--include-userdata")
	if l := sizeLine(out); err != nil || !strings.Contains(l, "skipped") || !strings.Contains(l, "too big for the Recycle Bin") {
		t.Errorf("quota: %v rec=%v\n%s", err, *rec, out)
	}
	fakeCap(t, 1<<40, 0, nil)
	out, err = runClean(t, local, roaming, "--clean", "--yes", "--include-userdata")
	if l := sizeLine(out); err != nil || !strings.Contains(l, "recycled") || strings.Contains(out, "MB") {
		t.Errorf("recycled: %v\n%s", err, out)
	}
}

// The user-data limit (50 MB with a database) keeps the logical size: a sparse database must not become cleanable.
func TestOrphans_SparseDatabaseStaysUserdata(t *testing.T) {
	d := filepath.Join(t.TempDir(), "App", "Cache")
	sparseFile(t, filepath.Join(d, "x", "cache.db"))
	f := gatherFacts(filepath.Dir(d))
	if f.Size != sparseLen || f.Disk >= 1<<20 || classify(filepath.Dir(d), false, f) != clsUserdata {
		t.Errorf("%+v", f)
	}
}

func TestOrphans_HomeSparseOnDiskSize(t *testing.T) { // AC3 orphans --home
	home := homeFixture(t, ".oldtool")
	sparseFile(t, filepath.Join(home, ".oldtool", "s.bin"))
	r := homeRows(homeAudit(newOwnerIndex(nil), nil, home))[".oldtool"]
	if r.Size < 5 || r.Size >= 1<<20 {
		t.Errorf("%+v", r)
	}
}

func TestApps_SparseOnDiskSize(t *testing.T) { // AC3 apps, inspect, apps --on-c
	dir := filepath.Join(t.TempDir(), "Zedit")
	mk(t, filepath.Join(dir, "zedit.exe"), 1000)
	sparseFile(t, filepath.Join(dir, "s.bin"))
	list := []appInfo{{Name: "Zedit", Dir: dir, Source: "registry"}}

	fillSizes(list) // apps
	if n := list[0].Size; n < 1000 || n >= 1<<20 {
		t.Errorf("apps: %d", n)
	}

	out, err := onCRun(t, t.TempDir(), []appInfo{{Name: "Zedit", Dir: dir}}, nil)
	if l := lineOf(out, dir); err != nil || l == "" || strings.Contains(l, "MB") {
		t.Errorf("--on-c: %v\n%s", err, out)
	}
	if n := giantSizeFn(dir); n < 1000 || n >= 1<<20 {
		t.Errorf("giants: %d", n)
	}

	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "u", "AppData", "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "u", "AppData", "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	sparseFile(t, filepath.Join(root, "u", "AppData", "Local", "Zedit", "Cache", "s.bin"))
	sparseFile(t, filepath.Join(root, "pd", "Zedit", "s.bin"))
	out, err = inspectIn(t, list, "zedit")
	if err != nil || lineOf(out, `Local\Zedit`) == "" || lineOf(out, `pd\Zedit`) == "" || strings.Contains(out, "MB") {
		t.Errorf("inspect: %v\n%s", err, out)
	}
}

func TestMove_SpaceCheckSparseLogicalSize(t *testing.T) { // AC4
	src := filepath.Join(t.TempDir(), "app")
	f := sparseFile(t, filepath.Join(src, "s.bin"))
	isolate(t)
	crossVol(t)
	fakeFree(t, needBytes(sparseLen)-1)
	err := moveCtx(t.Context(), src, filepath.Join(t.TempDir(), "dst"))
	if err == nil || !strings.Contains(err.Error(), "not enough space") || !strings.Contains(err.Error(), "need 105.0 MB") {
		t.Fatalf("want a space error for the logical size, got %v", err)
	}
	if !clExists(f) {
		t.Fatal("source changed")
	}
}
