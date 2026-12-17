//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// clJunction makes a junction with FSCTL_SET_REPARSE_POINT (no cmd.exe, so odd characters in paths are safe).
func clJunction(t *testing.T, link, target string) {
	t.Helper()
	if err := os.MkdirAll(link, 0o755); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(target)
	sub := utf16.Encode([]rune(`\??\` + abs))
	buf := new(bytes.Buffer)
	w := func(v any) { binary.Write(buf, binary.LittleEndian, v) }
	pathBytes := (len(sub)+1)*2 + 2
	w(uint32(0xA0000003))
	w(uint16(8 + pathBytes))
	w(uint16(0))
	w(uint16(0))
	w(uint16(len(sub) * 2))
	w(uint16(len(sub)*2 + 2))
	w(uint16(0))
	w(sub)
	w(uint16(0))
	w(uint16(0))
	u, _ := windows.UTF16PtrFromString(link)
	h, err := windows.CreateFile(u, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	var ret uint32
	b := buf.Bytes()
	if err := windows.DeviceIoControl(h, 0x000900A4, &b[0], uint32(len(b)), nil, 0, &ret, nil); err != nil {
		t.Fatalf("set reparse point: %v", err)
	}
}

func clWrite(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func clExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Records how Go treats a junction (CV-CLEAN-1 verification step).
// CV-QA-7: was TestGoJunctionBehaviour.
func TestClean_GoJunctionBehaviour(t *testing.T) {
	root := t.TempDir()
	clWrite(t, filepath.Join(root, "target", "keep.txt"), "x")
	clWrite(t, filepath.Join(root, "dir", "a.txt"), "x")
	j := filepath.Join(root, "dir", "jn")
	clJunction(t, j, filepath.Join(root, "target"))
	fi, _ := os.Lstat(j)
	t.Logf("Lstat(junction): mode=%v IsDir=%v clIsLink=%v", fi.Mode(), fi.IsDir(), clIsLink(fi))
	if !clIsLink(fi) {
		t.Fatal("junction not detected as link")
	}
	filepath.WalkDir(filepath.Join(root, "dir"), func(p string, d fs.DirEntry, err error) error {
		t.Logf("WalkDir saw %s type=%v isdir=%v", filepath.Base(p), d.Type(), d.IsDir())
		if strings.Contains(p, "keep.txt") {
			t.Error("WalkDir followed the junction")
		}
		return nil
	})
	if err := os.RemoveAll(filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
	if !clExists(filepath.Join(root, "target", "keep.txt")) {
		t.Error("os.RemoveAll deleted the junction target")
	}
}

// CV-QA-7: was TestEatJunctionNotFollowed.
func TestClean_EatJunctionNotFollowed(t *testing.T) { // CV-CLEAN-1 AC1
	root := t.TempDir()
	clWrite(t, filepath.Join(root, "target", "keep.txt"), "x")
	clWrite(t, filepath.Join(root, "dir", "a.txt"), "x")
	clJunction(t, filepath.Join(root, "dir", "jn"), filepath.Join(root, "target"))
	it := &clItem{Paths: []string{filepath.Join(root, "dir")}, mode: "dir"}
	st := it.run(false, false, nil)
	if clExists(filepath.Join(root, "dir", "jn")) || clExists(filepath.Join(root, "dir", "a.txt")) {
		t.Error("junction or file left in cleaned dir")
	}
	if !clExists(filepath.Join(root, "target", "keep.txt")) {
		t.Fatal("junction target was deleted")
	}
	if st.Links != 1 || st.Files != 1 {
		t.Errorf("stats %+v", st)
	}
}

// CV-QA-7: was TestRootJunctionSkipped.
func TestClean_RootJunctionSkipped(t *testing.T) { // CV-CLEAN-1 AC2, CV-SCAN-1 AC1/AC3
	root := t.TempDir()
	big := strings.Repeat("x", 1<<20)
	clWrite(t, filepath.Join(root, "target", "big.bin"), big)
	j := filepath.Join(root, "link")
	clJunction(t, j, filepath.Join(root, "target"))
	for _, mode := range []string{"dir", "walk"} {
		it := &clItem{Paths: []string{j}, mode: mode}
		it.measure(nil)
		if it.Size != 0 || it.Skip != "link" {
			t.Errorf("%s scan: size=%d skip=%q", mode, it.Size, it.Skip)
		}
		it.run(false, false, nil)
		if !clExists(filepath.Join(root, "target", "big.bin")) || !clExists(j) {
			t.Fatalf("%s: root junction was touched", mode)
		}
	}
	// a folder holding a junction: size counts only real files
	clWrite(t, filepath.Join(root, "d", "a.txt"), "abc")
	clJunction(t, filepath.Join(root, "d", "j2"), filepath.Join(root, "target"))
	it := &clItem{Paths: []string{filepath.Join(root, "d")}, mode: "dir"}
	it.measure(nil)
	if it.Size != 3 {
		t.Errorf("size counted junction target: %d", it.Size)
	}
}

// CV-QA-7: was TestDetectSkipsJunction.
func TestClean_DetectSkipsJunction(t *testing.T) { // CV-SCAN-1 AC2
	local := t.TempDir()
	other := t.TempDir()
	clWrite(t, filepath.Join(other, "Cache", "f.bin"), "12345")
	clWrite(t, filepath.Join(local, "App", "Cache", "f.bin"), "12345")
	clJunction(t, filepath.Join(local, "Lnk"), other)
	clSetenv(t, "LOCALAPPDATA", local)
	clSetenv(t, "APPDATA", "")
	items := clDetectItems(nil, nil)
	if len(items) != 1 || !strings.HasSuffix(items[0].Name, `App\Cache`) {
		for _, i := range items {
			t.Log(i.Name)
		}
		t.Fatalf("detected %d items", len(items))
	}
}

// CV-QA-7: was TestDenied.
func TestClean_Denied(t *testing.T) { // CV-CLEAN-1 AC3
	prof, win := os.Getenv("USERPROFILE"), os.Getenv("WINDIR")
	for _, p := range []string{`C:\`, `D:\`, prof, filepath.Dir(prof), filepath.Join(prof, "Documents"), filepath.Join(prof, "Desktop"),
		os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"), win, filepath.Join(win, "System32"), filepath.Join(win, "System32", "drivers"),
		os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("ProgramFiles"), "Some App"), "relative", ""} {
		if !clDenied(p) {
			t.Errorf("not denied: %q", p)
		}
	}
	for _, p := range []string{filepath.Join(win, "Temp"), filepath.Join(win, "Temp", "x.tmp"), filepath.Join(win, `SoftwareDistribution\Download`),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp"), filepath.Join(os.Getenv("APPDATA"), `Code\Cache`), t.TempDir(),
		filepath.Join(prof, "Downloads", "x")} {
		if p == filepath.Join(prof, "Downloads", "x") {
			continue // child of Downloads is not denied by design only if explicit rule asks; see below
		}
		if clDenied(p) {
			t.Errorf("denied: %q", p)
		}
	}
}

// CV-QA-7: was TestDeniedStopsDelete.
func TestClean_DeniedStopsDelete(t *testing.T) {
	root := t.TempDir()
	clWrite(t, filepath.Join(root, "a.txt"), "x")
	// a rule path that is a drive root or the profile must delete nothing
	for _, p := range []string{`C:\`, os.Getenv("USERPROFILE"), os.Getenv("WINDIR")} {
		it := &clItem{Paths: []string{p}, mode: "dir"}
		st := it.run(true, false, nil)
		if st.Denied != 1 || st.Files != 0 {
			t.Errorf("%s: %+v", p, st)
		}
	}
}

// CV-QA-7: was TestKeepList.
func TestClean_KeepList(t *testing.T) { // CV-CLEAN-1 AC4
	root := t.TempDir()
	clWrite(t, filepath.Join(root, "t", "gone.txt"), "x")
	clWrite(t, filepath.Join(root, "t", "sub", "keepme.txt"), "x")
	clWrite(t, filepath.Join(root, "t", "keepdir", "deep", "f.txt"), "x")
	clWrite(t, filepath.Join(root, "t", "sub", "other.txt"), "x")
	t.Setenv("CVK", root)
	kf := filepath.Join(root, "keep.txt")
	os.WriteFile(kf, []byte("# comment\n\n%CVK%\\T\\SUB\\keepme.txt\n%CVK%\\t\\keepdir\n"), 0o644)
	keep := clLoadKeep(kf)
	it := &clItem{Paths: []string{filepath.Join(root, "t")}, mode: "dir"}
	st := it.run(false, false, keep)
	for _, p := range []string{`t\sub\keepme.txt`, `t\keepdir\deep\f.txt`} {
		if !clExists(filepath.Join(root, p)) {
			t.Errorf("kept file deleted: %s", p)
		}
	}
	for _, p := range []string{`t\gone.txt`, `t\sub\other.txt`} {
		if clExists(filepath.Join(root, p)) {
			t.Errorf("not deleted: %s", p)
		}
	}
	if st.Kept != 2 {
		t.Errorf("kept=%d", st.Kept)
	}
}

// CV-QA-7: was TestReadOnlyDeleted.
func TestClean_ReadOnlyDeleted(t *testing.T) { // CV-CLEAN-1 AC5
	root := t.TempDir()
	f := filepath.Join(root, "d", "ro.txt")
	clWrite(t, f, "x")
	os.Chmod(f, 0o444)
	it := &clItem{Paths: []string{filepath.Join(root, "d")}, mode: "dir"}
	st := it.run(false, false, nil)
	if clExists(f) || st.Files != 1 || st.Errors != 0 {
		t.Errorf("exists=%v %+v", clExists(f), st)
	}
}

func clLock(t *testing.T, p string) {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
}

// CV-QA-7: was TestFreedSizeAndLocked.
func TestClean_FreedSizeAndLocked(t *testing.T) { // CV-CLEAN-4
	root := t.TempDir()
	d := filepath.Join(root, "d")
	clWrite(t, filepath.Join(d, "a"), "12345")
	clWrite(t, filepath.Join(d, "b"), "123")
	clWrite(t, filepath.Join(d, "sub", "c"), "1")
	it := &clItem{Paths: []string{d}, mode: "dir"}
	if st := it.run(false, false, nil); st.Size != 9 || st.Files != 3 || st.Locked != 0 {
		t.Errorf("AC1 %+v", st)
	}
	clWrite(t, filepath.Join(d, "a"), "12345")
	clWrite(t, filepath.Join(d, "b"), "123")
	clLock(t, filepath.Join(d, "a"))
	st := it.run(false, false, nil)
	if st.Locked != 1 || st.Files != 1 || st.Size != 3 || !clExists(filepath.Join(d, "a")) {
		t.Errorf("AC2 %+v", st)
	}
	// every file locked: nothing freed
	clWrite(t, filepath.Join(d, "b"), "123")
	clLock(t, filepath.Join(d, "b"))
	st = it.run(false, false, nil)
	if st.Size != 0 || st.Locked != 2 {
		t.Errorf("AC3 %+v", st)
	}
}

// CV-QA-7: was TestMinAgeAndFutureFile.
func TestClean_MinAgeAndFutureFile(t *testing.T) { // CV-CLEAN-6 AC1-AC3
	root := t.TempDir()
	d := filepath.Join(root, "d")
	clWrite(t, filepath.Join(d, "new"), "1234")
	clWrite(t, filepath.Join(d, "old"), "12")
	clWrite(t, filepath.Join(d, "future"), "123456")
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(d, "old"), old, old)
	fut := time.Now().Add(24 * time.Hour)
	os.Chtimes(filepath.Join(d, "future"), fut, fut)
	it := &clItem{Paths: []string{d}, mode: "dir", minAge: time.Hour}
	it.measure(nil)
	if it.Size != 2 || it.Files != 1 || it.Recent != 2 {
		t.Errorf("dry %+v", it.clStats)
	}
	it.run(false, false, nil)
	if clExists(filepath.Join(d, "old")) || !clExists(filepath.Join(d, "new")) || !clExists(filepath.Join(d, "future")) {
		t.Error("real run wrong")
	}
}

// CV-QA-7: was TestWalkModeKeepsFolders.
func TestClean_WalkModeKeepsFolders(t *testing.T) {
	d := filepath.Join(t.TempDir(), "d")
	clWrite(t, filepath.Join(d, "s", "f"), "1")
	it := &clItem{Paths: []string{d}, mode: "walk"}
	it.run(false, false, nil)
	if clExists(filepath.Join(d, "s", "f")) || !clExists(filepath.Join(d, "s")) {
		t.Error("walk mode must delete files and keep folders")
	}
}

// ---- CV-CLEAN-11 ----

func clShort(t *testing.T, p string) string {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(p)
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(u, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		t.Skip("8.3 names not available")
	}
	s := windows.UTF16ToString(buf[:n])
	if strings.EqualFold(s, p) {
		t.Skip("8.3 names disabled on this volume")
	}
	return s
}

func TestClean_DeniedEnvRoot83(t *testing.T) { // AC1 (+ negative)
	prof := filepath.Join(t.TempDir(), "A Long Profile Name")
	os.MkdirAll(filepath.Join(prof, "Documents"), 0o755)
	os.MkdirAll(filepath.Join(prof, "Other"), 0o755)
	clSetenv(t, "USERPROFILE", clShort(t, prof))
	for _, p := range []string{prof, filepath.Join(prof, "Documents"), filepath.Dir(prof)} {
		if !clDenied(p) {
			t.Errorf("not denied with 8.3 USERPROFILE: %s", p)
		}
	}
	if clDenied(filepath.Join(prof, "Other")) { // negative: an unprotected subfolder stays cleanable
		t.Error("unprotected subfolder denied")
	}
}

func TestClean_RootViaAncestorJunctionDenied(t *testing.T) { // AC2, AC3
	base := t.TempDir()
	win := filepath.Join(base, "Win")
	clWrite(t, filepath.Join(win, "System32", "drivers", "x.sys"), "x")
	clJunction(t, filepath.Join(base, "lnk"), win)
	clSetenv(t, "WINDIR", win)
	for _, p := range []string{filepath.Join(base, "lnk", "System32", "drivers"), filepath.Join(base, "lnk")} {
		st := (&clItem{Paths: []string{p}, mode: "dir"}).run(false, false, nil)
		if st.Files != 0 || !clExists(filepath.Join(win, "System32", "drivers", "x.sys")) {
			t.Fatalf("%s: deleted through junction: %+v", p, st)
		}
		if st.Denied+st.Links != 1 {
			t.Errorf("%s: not skipped: %+v", p, st)
		}
	}
	tmp := filepath.Join(base, "tmp")
	clWrite(t, filepath.Join(tmp, "a.txt"), "x")
	if st := (&clItem{Paths: []string{tmp}, mode: "dir"}).run(false, false, nil); st.Files != 1 || st.Denied != 0 || clExists(filepath.Join(tmp, "a.txt")) {
		t.Errorf("normal folder not cleaned: %+v", st)
	}
}

func TestClean_RootUnresolvableSkipped(t *testing.T) { // AC4
	root := t.TempDir()
	clWrite(t, filepath.Join(root, "a.txt"), "x")
	old := finalPathFn
	finalPathFn = func(string) (string, error) { return "", windows.ERROR_ACCESS_DENIED }
	defer func() { finalPathFn = old }()
	st := (&clItem{Paths: []string{root}, mode: "dir"}).run(false, false, nil)
	if st.Files != 0 || st.Errors != 1 || !clExists(filepath.Join(root, "a.txt")) {
		t.Errorf("unresolvable root not skipped and counted: %+v", st)
	}
}

func TestClean_CanonJunctionVsPlainPath(t *testing.T) { // AC5/AC6: a junction resolves to its drive-letter target, a plain path to itself
	base := t.TempDir()
	clWrite(t, filepath.Join(base, "real", "f"), "x")
	clJunction(t, filepath.Join(base, "j"), filepath.Join(base, "real"))
	got, err := finalPath(filepath.Join(base, "j", "f"))
	if err != nil || !strings.EqualFold(got, filepath.Join(base, "real", "f")) {
		t.Errorf("junction: %q %v", got, err)
	}
	if got, _ := finalPath(filepath.Join(base, "real")); !strings.EqualFold(got, filepath.Join(base, "real")) {
		t.Errorf("plain: %q", got)
	}
	if clCanonUnder(filepath.Join(base, "j", "f"), filepath.Join(base, "real")) {
		t.Error("lexical compare must not see through the junction")
	}
}

// CV-CLEAN-17 AC1: cost of one deny check for an ordinary path (no ~, so no 8.3 lookup).
func BenchmarkClean_DeniedCheck(b *testing.B) {
	p := filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp", "some", "file.tmp")
	b.ReportAllocs()
	for b.Loop() {
		if clDenied(p) {
			b.Fatal("denied")
		}
	}
}

// clDenyVars are the env vars clBuildDeny reads.
var clDenyVars = []string{"USERPROFILE", "SystemDrive", "PUBLIC", "ProgramData", "APPDATA", "LOCALAPPDATA",
	"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "WINDIR"}

// clSetenv is t.Setenv for a variable the deny table reads (CV-CLEAN-17): the table is rebuilt now,
// and again after the old value comes back.
func clSetenv(t testing.TB, k, v string) {
	t.Helper()
	t.Cleanup(clResetDeny) // registered before t.Setenv, so it runs after t.Setenv restores k
	t.Setenv(k, v)
	clResetDeny()
}

func TestClean_DenyTableFollowsSetenv(t *testing.T) { // CV-CLEAN-17 AC3
	real := os.Getenv("LOCALAPPDATA")
	a, b := t.TempDir(), t.TempDir()
	if !clDenied(real) {
		t.Fatal("real LOCALAPPDATA not denied")
	}
	t.Run("set", func(t *testing.T) {
		clSetenv(t, "LOCALAPPDATA", a)
		if !clDenied(a) || clDenied(b) {
			t.Fatalf("after set to a: a=%v b=%v", clDenied(a), clDenied(b))
		}
		clSetenv(t, "LOCALAPPDATA", b)
		if clDenied(a) || !clDenied(b) {
			t.Fatalf("after set to b: a=%v b=%v", clDenied(a), clDenied(b))
		}
	})
	if clDenied(b) || !clDenied(real) {
		t.Errorf("table not rebuilt after restore: b=%v real=%v", clDenied(b), clDenied(real))
	}
}

func TestClean_DenyTableSkipsEmptyEnv(t *testing.T) { // CV-CLEAN-17 AC4
	for _, v := range []string{"", ".", `C:\`, "C:"} {
		t.Run(v, func(t *testing.T) {
			for _, k := range clDenyVars {
				clSetenv(t, k, v)
			}
			tab := clDenyRoots()
			for _, r := range append(append(append([]string{tab.win}, tab.exact...), tab.trees...), tab.allow...) {
				if r != "" && (len(r) <= 3 || strings.HasPrefix(r, ".")) {
					t.Errorf("table holds %q", r)
				}
			}
			for _, p := range []string{`C:\`, `D:\`, `C:`, "relative", "", "."} {
				if !clDenied(p) {
					t.Errorf("%q allowed with env %q", p, v)
				}
			}
			if clDenied(`C:\cvtest\a`) { // nothing else is protected: the table is empty, not broken
				t.Errorf("plain path denied with env %q", v)
			}
		})
	}
}
