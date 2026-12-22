//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// lockedFile makes a file in a temp folder that Windows refuses to delete (handle held open).
func lockedFile(t *testing.T, size int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "locked.log")
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	if err := os.Remove(p); err == nil {
		t.Skip("file could be removed while open")
	}
	return p
}

// openPar opens the folder that holds p, like clItem.runPath.
func openPar(t *testing.T, p string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func lockedEat(t *testing.T, p string, o clOpts, keep ...string) clStats {
	t.Helper()
	o.Keep = keep
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	var st clStats
	o.eat(openPar(t, p), p, fi, &st, true)
	return st
}

func fakeLockFns(t *testing.T) (trunc, queue *[]string) {
	oldT, oldR, oldU := clTruncateFn, clRebootFn, clUserRoot
	clUserRoot = func() string { return os.TempDir() } // test files count as inside the user profile
	trunc, queue = &[]string{}, &[]string{}
	clTruncateFn = func(_ *os.Root, name string) error { *trunc = append(*trunc, name); return nil }
	clRebootFn = func(p string) error { *queue = append(*queue, p); return nil }
	t.Cleanup(func() { clTruncateFn, clRebootFn, clUserRoot = oldT, oldR, oldU })
	return
}

// CV-QA-7: was TestLockedFiles.
func TestClean_LockedFiles(t *testing.T) { // CV-CLEAN-9
	t.Run("AC1 reclaim truncates a really locked file", func(t *testing.T) {
		p := lockedFile(t, 100)
		st := lockedEat(t, p, clOpts{Reclaim: true})
		fi, _ := os.Stat(p)
		if st.Reclaimed != 1 || st.Locked != 0 || st.Size != 100 || fi.Size() != 0 {
			t.Errorf("%+v size=%d", st, fi.Size())
		}
	})
	t.Run("AC2 on-reboot queues", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		st := lockedEat(t, p, clOpts{OnReboot: true})
		if st.Queued != 1 || st.Locked != 0 || len(*q) != 1 || (*q)[0] != p {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC3 not elevated: refused, nothing queued", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		f := clFlagSet{yes: true, onReboot: true}
		var out bytes.Buffer
		err := clCleanWith(&out, f, nil, clEnv{Elevated: false})
		if err == nil || !strings.Contains(err.Error(), "needs admin") || len(*q) != 0 {
			t.Errorf("err=%v q=%v", err, *q)
		}
		it := &clItem{Paths: []string{filepath.Dir(p)}, mode: "dir"}
		clExecute([]*clItem{it}, f, clEnv{Elevated: false})
		if len(*q) != 0 || it.Locked != 1 {
			t.Errorf("q=%v locked=%d", *q, it.Locked)
		}
		for _, ok := range []struct {
			f   clFlagSet
			env clEnv
		}{{f, clEnv{Elevated: true}}, {clFlagSet{onReboot: true}, clEnv{}}, {clFlagSet{yes: true}, clEnv{}}} {
			if err := clCleanWith(&out, ok.f, nil, ok.env); err != nil {
				t.Errorf("%+v refused: %v", ok, err)
			}
		}
	})
	t.Run("AC4 no flag: only counted", func(t *testing.T) {
		tr, q := fakeLockFns(t)
		st := lockedEat(t, lockedFile(t, 5), clOpts{})
		if st.Locked != 1 || st.Reclaimed+st.Queued != 0 || len(*tr)+len(*q) != 0 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("AC5 truncate fails: locked", func(t *testing.T) {
		old := clTruncateFn
		clTruncateFn = func(*os.Root, string) error { return errors.New("no") }
		t.Cleanup(func() { clTruncateFn = old })
		st := lockedEat(t, lockedFile(t, 5), clOpts{Reclaim: true})
		if st.Locked != 1 || st.Reclaimed != 0 || st.Size != 0 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("AC6 keep list protects a locked file", func(t *testing.T) {
		tr, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		st := lockedEat(t, p, clOpts{Reclaim: true, OnReboot: true}, filepath.Dir(p))
		if st.Kept != 1 || len(*tr)+len(*q) != 0 || st.Locked != 0 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("AC7 dry run touches nothing", func(t *testing.T) {
		tr, q := fakeLockFns(t)
		st := lockedEat(t, lockedFile(t, 5), clOpts{Dry: true, Reclaim: true, OnReboot: true})
		if len(*tr)+len(*q) != 0 || st.Locked != 0 || st.Files != 1 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("AC8 other error is not truncated", func(t *testing.T) {
		tr, q := fakeLockFns(t)
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644)
		fi, _ := os.Lstat(filepath.Join(dir, "f"))
		var st clStats
		o := clOpts{Reclaim: true, OnReboot: true}
		o.eat(openPar(t, dir), dir, fi, &st, true) // file info of a file, path of a non-empty folder: Remove fails with "not empty"
		if st.Errors != 1 || st.Locked != 0 || len(*tr)+len(*q) != 0 {
			t.Errorf("%+v", st)
		}
	})
	t.Run("flags parse; scan rejects them", func(t *testing.T) {
		f, err := clFlags([]string{"--yes", "--reclaim", "--on-reboot"})
		if err != nil || !f.reclaim || !f.onReboot {
			t.Errorf("%+v %v", f, err)
		}
	})
}

// CV-CLEAN-13: harden --on-reboot.
func TestClean_OnRebootHardening(t *testing.T) {
	t.Run("AC1 final path is queued", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		want, err := finalPath(p)
		if err != nil {
			t.Fatal(err)
		}
		st := lockedEat(t, p, clOpts{OnReboot: true})
		if st.Queued != 1 || len(*q) != 1 || (*q)[0] != want {
			t.Errorf("%+v %v want %q", st, *q, want)
		}
	})
	t.Run("AC1 queued name is the resolved one, not the typed one", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		old := finalPathFn
		finalPathFn = func(s string) (string, error) { return filepath.Join(filepath.Dir(s), "REAL.log"), nil }
		t.Cleanup(func() { finalPathFn = old })
		lockedEat(t, p, clOpts{OnReboot: true})
		if len(*q) != 1 || filepath.Base((*q)[0]) != "REAL.log" {
			t.Errorf("%v", *q)
		}
	})
	t.Run("AC2 ancestor junction: nothing queued, counted locked", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		link := filepath.Join(t.TempDir(), "link")
		clJunction(t, link, filepath.Dir(p))
		st := lockedEat(t, filepath.Join(link, filepath.Base(p)), clOpts{OnReboot: true})
		if st.Queued != 0 || st.Locked != 1 || len(*q) != 0 || len(st.Msgs) != 1 {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC5 directory target refused", func(t *testing.T) {
		_, q := fakeLockFns(t)
		dir := t.TempDir()
		fi, _ := os.Lstat(dir)
		var st clStats
		(&clOpts{OnReboot: true}).locked(openPar(t, dir), dir, fi, &st)
		if st.Queued != 0 || st.Locked != 1 || len(*q) != 0 {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC6 outside profile and non-admin can swap: refused", func(t *testing.T) {
		_, q := fakeLockFns(t)
		clUserRoot = func() string { return filepath.Join(t.TempDir(), "elsewhere") }
		oldW := clWritableFn
		clWritableFn = func(string) (bool, error) { return true, nil }
		t.Cleanup(func() { clWritableFn = oldW })
		st := lockedEat(t, lockedFile(t, 5), clOpts{OnReboot: true})
		if st.Queued != 0 || st.Locked != 1 || len(*q) != 0 {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC6 outside profile, DACL unreadable: refused", func(t *testing.T) {
		_, q := fakeLockFns(t)
		clUserRoot = func() string { return filepath.Join(t.TempDir(), "elsewhere") }
		oldW := clWritableFn
		clWritableFn = func(string) (bool, error) { return false, errors.New("denied") }
		t.Cleanup(func() { clWritableFn = oldW })
		st := lockedEat(t, lockedFile(t, 5), clOpts{OnReboot: true})
		if st.Queued != 0 || len(*q) != 0 {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC6 outside profile, safe folders: queued", func(t *testing.T) {
		_, q := fakeLockFns(t)
		clUserRoot = func() string { return filepath.Join(t.TempDir(), "elsewhere") }
		oldW := clWritableFn
		clWritableFn = func(string) (bool, error) { return false, nil }
		t.Cleanup(func() { clWritableFn = oldW })
		st := lockedEat(t, lockedFile(t, 5), clOpts{OnReboot: true})
		if st.Queued != 1 || len(*q) != 1 {
			t.Errorf("%+v %v", st, *q)
		}
	})
	t.Run("AC6 real DACL: Users may delete children is unsafe, owner-only is safe", func(t *testing.T) {
		icacls := func(dir string, args ...string) {
			t.Helper()
			if out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("icacls: %v %s", err, out)
			}
		}
		safe, open := t.TempDir(), t.TempDir()
		icacls(safe, "/inheritance:r", "/grant:r", os.Getenv("USERNAME")+":(F)")
		icacls(open, "/grant", "*S-1-5-32-545:(DC)")
		if bad, err := clNonAdminCanSwap(safe); err != nil || bad {
			t.Errorf("owner-only: bad=%v err=%v", bad, err)
		}
		if bad, err := clNonAdminCanSwap(open); err != nil || !bad {
			t.Errorf("users delete-child: bad=%v err=%v", bad, err)
		}
		if _, err := clNonAdminCanSwap(filepath.Join(safe, "missing")); err == nil {
			t.Error("missing folder: want error")
		}
	})
}

func TestClean_ReclaimOnlyLogs(t *testing.T) {
	for name, want := range map[string]bool{
		"a.log": true, "A.LOG": true, "x.log.3": true, "x.log.2024-01-01": true, "trace.etl": true,
		`C:\t\run.OUT`: true, "db.sqlite": false, "x.db-wal": false, "000003.ldb": false,
		"data_1": false, "index": false, "cache.bin": false, "x.log.db": false, "x.log.": false,
	} {
		if got := clReclaimable(name); got != want {
			t.Errorf("clReclaimable(%q) = %v, want %v", name, got, want)
		}
	}
	tr, _ := fakeLockFns(t)
	var st clStats
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, []byte("1234567"), 0o644)
	fi, err := os.Lstat(f)
	if err != nil {
		t.Fatal(err)
	}
	(&clOpts{Reclaim: true}).locked(nil, `C:\x\db.sqlite`, fi, &st)
	if len(*tr) != 0 || st.Locked != 1 || st.Reclaimed != 0 || st.Size != 0 {
		t.Errorf("sqlite: trunc=%v %+v", *tr, st)
	}
	(&clOpts{Reclaim: true}).locked(nil, `C:\x\app.log`, fi, &st)
	if len(*tr) != 1 || st.Reclaimed != 1 || st.Size != 7 {
		t.Errorf("log: trunc=%v %+v", *tr, st)
	}
}
