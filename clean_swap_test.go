//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-CLEAN-18: another process swaps a folder for a junction while clean runs.

// swapSetup makes top\sub\{f.log,z.log}, top\other.txt and a victim folder that holds the same names as sub.
func swapSetup(t *testing.T) (top, sub, victim string) {
	t.Helper()
	r := t.TempDir()
	top, sub, victim = filepath.Join(r, "top"), filepath.Join(r, "top", "sub"), filepath.Join(r, "victim")
	for _, d := range []string{sub, victim} {
		clWrite(t, filepath.Join(d, "f.log"), "12345")
		clWrite(t, filepath.Join(d, "z.log"), "12345")
	}
	clWrite(t, filepath.Join(top, "other.txt"), "x")
	return
}

// swapNow moves dir aside and puts a junction to target in its place.
func swapNow(t *testing.T, dir, target string) {
	t.Helper()
	if err := os.Rename(dir, dir+"-aside"); err != nil {
		t.Fatal(err)
	}
	clJunction(t, dir, target)
}

// swapTry is swapNow for a folder that clean may hold open: Windows then refuses the swap, which is also safe.
func swapTry(t *testing.T, dir, target string) {
	t.Helper()
	if err := os.Rename(dir, dir+"-aside"); errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Log("Windows refused the swap")
		return
	} else if err != nil {
		t.Fatal(err)
	}
	clJunction(t, dir, target)
}

// swapAt runs fn once, at tick n of the wanted kind (folder or file) of the walk.
func swapAt(t *testing.T, dir bool, n int, fn func()) {
	t.Helper()
	old, seen := scanCountFn, 0
	t.Cleanup(func() {
		scanCountFn = old
		if seen < n {
			t.Errorf("the swap did not run: %d ticks, want %d", seen, n)
		}
	})
	scanCountFn = func(d bool) {
		if d == dir {
			if seen++; seen == n {
				fn()
			}
		}
	}
}

func swapVictimIntact(t *testing.T, victim string) {
	t.Helper()
	for _, n := range []string{"f.log", "z.log"} {
		if b, err := os.ReadFile(filepath.Join(victim, n)); err != nil || string(b) != "12345" {
			t.Errorf("file behind the junction was changed: %s %q %v", n, b, err)
		}
	}
}

func TestClean_SwapBeforeList(t *testing.T) { // AC1
	top, sub, victim := swapSetup(t)
	clWrite(t, filepath.Join(top, "zdir", "last.txt"), "x")
	swapAt(t, true, 2, func() { swapNow(t, sub, victim) }) // folder tick 1 is top, tick 2 is sub
	st := (&clItem{Paths: []string{top}, mode: "dir"}).run(false, false, nil)
	swapVictimIntact(t, victim)
	if clExists(filepath.Join(top, "other.txt")) || clExists(filepath.Join(top, "zdir")) {
		t.Error("the rest of the folder was not cleaned")
	}
	if st.Files != 2 || st.Errors != 1 || len(st.Msgs) != 1 {
		t.Errorf("%+v", st)
	}
}

// The new folder is a real one: os.Root opens it, so only the SameFile check can refuse it.
func TestClean_SwapBeforeListRealFolder(t *testing.T) { // AC1
	top, sub, _ := swapSetup(t)
	kept := filepath.Join(top, "zkept")
	clWrite(t, filepath.Join(kept, "k.txt"), "x")
	swapAt(t, true, 2, func() {
		for _, r := range [][2]string{{sub, sub + "-aside"}, {kept, sub}} {
			if err := os.Rename(r[0], r[1]); err != nil {
				t.Fatal(err)
			}
		}
	})
	st := (&clItem{Paths: []string{top}, mode: "dir"}).run(false, false, []string{kept})
	if !clExists(filepath.Join(sub, "k.txt")) || st.Errors != 1 {
		t.Errorf("a folder that was not listed was cleaned: %+v", st)
	}
}

// A relative symlink stays inside the opened folder, so os.Root follows it. The SameFile check must refuse it.
func TestClean_SwapBeforeListRelativeSymlink(t *testing.T) { // AC1
	top, sub, _ := swapSetup(t)
	kept := filepath.Join(top, "kept")
	clWrite(t, filepath.Join(kept, "k.txt"), "x")
	probe := filepath.Join(t.TempDir(), "probe")
	if err := os.Symlink("x", probe); err != nil {
		t.Skip("no right to create symlinks:", err)
	}
	swapAt(t, true, 2, func() {
		if err := os.Rename(sub, sub+"-aside"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("kept", sub); err != nil {
			t.Fatal(err)
		}
	})
	st := (&clItem{Paths: []string{top}, mode: "dir"}).run(false, false, []string{kept})
	if !clExists(filepath.Join(kept, "k.txt")) || st.Errors != 1 {
		t.Errorf("a kept file was deleted through a relative symlink: %+v", st)
	}
}

func TestClean_SwapAfterList(t *testing.T) { // AC2
	top, sub, victim := swapSetup(t)
	swapAt(t, false, 2, func() { swapNow(t, sub, victim) }) // file tick 1 is other.txt, tick 2 is sub\f.log
	(&clItem{Paths: []string{top}, mode: "dir"}).run(false, false, nil)
	swapVictimIntact(t, victim)
}

// swapAtDenyCheck runs fn right after the deny check resolved the rule path.
func swapAtDenyCheck(t *testing.T, fn func()) {
	t.Helper()
	old, done := safefs.Opts.FinalPath, false
	t.Cleanup(func() { safefs.Opts.FinalPath = old })
	safefs.Opts.FinalPath = func(p string) (string, error) {
		s, err := old(p)
		if !done {
			done = true
			fn()
		}
		return s, err
	}
}

func TestClean_SwapRootAfterDenyCheck(t *testing.T) { // AC3
	for _, mode := range []string{"dir", "walk", "glob"} {
		t.Run(mode+" root", func(t *testing.T) {
			_, sub, victim := swapSetup(t)
			swapAtDenyCheck(t, func() { swapTry(t, sub, victim) })
			(&clItem{Paths: []string{sub}, mode: mode}).run(false, false, nil)
			swapVictimIntact(t, victim)
		})
		t.Run(mode+" parent of root", func(t *testing.T) {
			top, sub, _ := swapSetup(t)
			victim := filepath.Join(t.TempDir(), "v")
			for _, n := range []string{"f.log", "z.log"} {
				clWrite(t, filepath.Join(victim, "sub", n), "12345")
			}
			swapAtDenyCheck(t, func() { swapTry(t, top, victim) })
			(&clItem{Paths: []string{sub}, mode: mode}).run(false, false, nil)
			swapVictimIntact(t, filepath.Join(victim, "sub"))
		})
	}
	t.Run("glob file", func(t *testing.T) {
		_, sub, victim := swapSetup(t)
		swapAtDenyCheck(t, func() { swapTry(t, sub, victim) })
		(&clItem{Paths: []string{filepath.Join(sub, "f.log")}, mode: "glob"}).run(false, false, nil)
		swapVictimIntact(t, victim)
	})
}

// The parent folder resolves to a protected folder when it is opened, and is swapped back before the deny check.
func TestClean_SwapBackBeforeDenyCheck(t *testing.T) { // AC3
	base := t.TempDir()
	win, work := filepath.Join(base, "Win"), filepath.Join(base, "work")
	clWrite(t, filepath.Join(win, "System32", "x.sys"), "x")
	clWrite(t, filepath.Join(work, "System32", "a.txt"), "x")
	clSetenv(t, "WINDIR", win)
	if err := os.Rename(work, work+"-aside"); err != nil {
		t.Fatal(err)
	}
	clJunction(t, work, win)
	old, done := safefs.Opts.FinalPath, false
	t.Cleanup(func() { safefs.Opts.FinalPath = old })
	safefs.Opts.FinalPath = func(p string) (string, error) {
		if !done { // the junction leaves before the deny check resolves the path
			done = true
			if err := os.Remove(work); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(work+"-aside", work); err != nil {
				t.Fatal(err)
			}
		}
		return old(p)
	}
	st := (&clItem{Paths: []string{filepath.Join(work, "System32")}, mode: "dir"}).run(false, false, nil)
	if !clExists(filepath.Join(win, "System32", "x.sys")) || st.Denied != 1 || st.Files != 0 {
		t.Errorf("protected folder cleaned through an opened junction: %+v", st)
	}
}

func TestClean_SwapRecycle(t *testing.T) { // AC4
	calls := clFakeRecycle(t, nil)
	fakeCap(t, 1<<30, 0, nil)
	top, sub, victim := swapSetup(t)
	swapAt(t, false, 3, func() { swapNow(t, sub, victim) }) // sub\f.log is queued already, sub\z.log is next
	st := (&clItem{Paths: []string{top}, mode: "dir"}).run(false, true, nil)
	for _, c := range *calls {
		for _, p := range c {
			if strings.HasPrefix(p, sub+`\`) {
				t.Errorf("sent to the Recycle Bin through the junction: %s", p)
			}
		}
	}
	if st.Files != 1 || st.Size != 1 || st.Errors != 2 {
		t.Errorf("%+v", st)
	}
}

func TestClean_SwapReclaim(t *testing.T) { // AC4
	top, sub, victim := swapSetup(t)
	clLockShareWrite(t, filepath.Join(victim, "f.log"))
	swapAt(t, false, 2, func() { swapNow(t, sub, victim) })
	(&clItem{Paths: []string{top}, mode: "dir", reclaim: true}).run(false, false, nil)
	swapVictimIntact(t, victim)
}

// openSub opens sub like the walk does: as a child of its opened parent.
func openSub(t *testing.T, sub string) *os.Root {
	t.Helper()
	r, err := clOpenDir(openPar(t, sub), filepath.Base(sub))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestClean_SwapLockedReclaim(t *testing.T) { // AC4: the real truncate works on the opened folder
	_, sub, victim := swapSetup(t)
	par, p := openSub(t, sub), filepath.Join(sub, "f.log")
	fi, _ := os.Lstat(p)
	swapNow(t, sub, victim)
	var st clStats
	(&clOpts{Reclaim: true}).locked(par, p, fi, &st)
	swapVictimIntact(t, victim)
	if a, err := os.Stat(filepath.Join(sub+"-aside", "f.log")); err != nil || a.Size() != 0 || st.Reclaimed != 1 {
		t.Errorf("the listed file was not emptied: %+v %v", st, err)
	}
}

func TestClean_SwapLockedReboot(t *testing.T) { // AC4: swapped after the parent link check
	for _, swap := range []bool{false, true} {
		_, q := fakeLockFns(t)
		_, sub, victim := swapSetup(t)
		par, p := openSub(t, sub), filepath.Join(sub, "f.log")
		fi, _ := os.Lstat(p)
		old, done := safefs.Opts.FinalPath, !swap
		safefs.Opts.FinalPath = func(s string) (string, error) {
			if !done {
				done = true
				swapNow(t, sub, victim)
			}
			return old(s)
		}
		var st clStats
		(&clOpts{OnReboot: true}).locked(par, p, fi, &st)
		safefs.Opts.FinalPath = old
		if swap && (len(*q) != 0 || st.Locked != 1 || len(st.Msgs) != 1) || !swap && len(*q) != 1 {
			t.Errorf("swap=%v: queue=%v %+v", swap, *q, st)
		}
	}
}

// clLockShareWrite holds p open so that it cannot be deleted but can be emptied.
func clLockShareWrite(t *testing.T, p string) {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
}

// AC5: one tree with every kind of entry. The numbers are the same on the code before CV-CLEAN-18.
func TestClean_SwapFixKeepsResults(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "d")
	old := time.Now().Add(-48 * time.Hour)
	mk := func(rel, s string) string {
		p := filepath.Join(d, rel)
		clWrite(t, p, s)
		os.Chtimes(p, old, old)
		return p
	}
	mk("a.txt", "1")
	ro := mk(`ro\r.txt`, "22")
	os.Chmod(ro, 0o444)
	long := mk(strings.Repeat(strings.Repeat("n", 60)+`\`, 5)+"long.txt", "333")
	if len(long) <= 260 {
		t.Fatal("path is not long")
	}
	keep := mk(`k\keep.txt`, "4444")
	locked := mk(`l\locked.bin`, "55555")
	clLockShareWrite(t, locked)
	logf := mk(`l\locked.log`, "666666")
	clLockShareWrite(t, logf)
	recent := filepath.Join(d, "recent.txt")
	clWrite(t, recent, "7777777")
	clWrite(t, filepath.Join(root, "target", "t.txt"), "x")
	clJunction(t, filepath.Join(d, "jn"), filepath.Join(root, "target"))
	it := &clItem{Paths: []string{d}, mode: "dir", minAge: time.Hour, reclaim: true}
	st := it.run(false, false, []string{keep})
	want := clStats{Size: 1 + 2 + 3 + 6, Files: 3, Locked: 1, Reclaimed: 1, Recent: 1, Kept: 1, Links: 1}
	if st.Size != want.Size || st.Files != want.Files || st.Locked != want.Locked || st.Reclaimed != want.Reclaimed ||
		st.Recent != want.Recent || st.Kept != want.Kept || st.Links != want.Links || st.Errors != 0 || st.Denied != 0 {
		t.Errorf("got %+v\nwant %+v", st, want)
	}
	for _, p := range []string{keep, locked, logf, recent, filepath.Join(root, "target", "t.txt"), d} {
		if !clExists(p) {
			t.Errorf("must stay: %s", p)
		}
	}
	for _, p := range []string{filepath.Join(d, "a.txt"), filepath.Join(d, "ro"), filepath.Join(d, strings.Repeat("n", 60)), filepath.Join(d, "jn")} {
		if clExists(p) {
			t.Errorf("must be gone: %s", p)
		}
	}
}

// AC6: a dry run opens each folder once and does not use the opened-folder path.
func TestClean_SwapFixDryCount(t *testing.T) {
	top, _, _ := swapSetup(t)
	dirs, files := 0, 0
	old := scanCountFn
	t.Cleanup(func() { scanCountFn = old })
	scanCountFn = func(d bool) {
		if d {
			dirs++
		} else {
			files++
		}
	}
	w := clWalks
	st := (&clItem{Paths: []string{top}, mode: "dir"}).run(true, false, nil)
	if dirs != 2 || files != 3 || clWalks-w != 1 || st.Files != 3 || st.Size != 11 {
		t.Errorf("dirs=%d files=%d walks=%d %+v", dirs, files, clWalks-w, st)
	}
}
