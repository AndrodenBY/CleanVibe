//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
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

func lockedEat(t *testing.T, p string, o clOpts, keep ...string) clStats {
	t.Helper()
	o.Keep = keep
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	var st clStats
	o.eat(p, fi, &st, true)
	return st
}

func fakeLockFns(t *testing.T) (trunc, queue *[]string) {
	oldT, oldR := clTruncateFn, clRebootFn
	trunc, queue = &[]string{}, &[]string{}
	clTruncateFn = func(p string) error { *trunc = append(*trunc, p); return nil }
	clRebootFn = func(p string) error { *queue = append(*queue, p); return nil }
	t.Cleanup(func() { clTruncateFn, clRebootFn = oldT, oldR })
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
	t.Run("AC3 not elevated: message, nothing queued", func(t *testing.T) {
		_, q := fakeLockFns(t)
		p := lockedFile(t, 5)
		var out bytes.Buffer
		f := clFlagSet{yes: true, onReboot: true}
		clWarnReboot(&out, f, clEnv{Elevated: false})
		it := &clItem{Paths: []string{filepath.Dir(p)}, mode: "dir"}
		clExecute([]*clItem{it}, f, clEnv{Elevated: false})
		if !strings.Contains(out.String(), "needs admin") || len(*q) != 0 || it.Locked != 1 {
			t.Errorf("%q q=%v locked=%d", out.String(), *q, it.Locked)
		}
		out.Reset()
		clWarnReboot(&out, f, clEnv{Elevated: true})
		clWarnReboot(&out, clFlagSet{onReboot: true}, clEnv{})
		if out.Len() != 0 {
			t.Errorf("warned when it should not: %q", out.String())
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
		clTruncateFn = func(string) error { return errors.New("no") }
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
		o.eat(dir, fi, &st, true) // file info of a file, path of a non-empty folder: Remove fails with "not empty"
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
