//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// holdRawLock takes the instance lock on a separate handle, like another process would.
func holdRawLock(t *testing.T) {
	t.Helper()
	os.MkdirAll(filepath.Dir(lockPath()), 0o755)
	f, err := os.OpenFile(lockPath(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol); err != nil {
		f.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol); f.Close() })
}

// AC1 negative + AC2: with the lock held elsewhere, --yes runs stop at once and delete nothing; dry runs go on.
func TestClean_LockContention(t *testing.T) {
	root, local, roaming, rec := cleanSetup(t)
	before := tree(t, root)
	holdRawLock(t)

	if err := cleanCmd([]string{"--yes"}); err == nil || err.Error() != lockBusyMsg {
		t.Fatalf("clean --yes: err %v", err)
	}
	for _, a := range [][]string{{"--clean", "--yes"}, {"--clean", "--yes", "--min", "bad"}} {
		out, err := runClean(t, local, roaming, a...)
		if err == nil || err.Error() != lockBusyMsg || len(*rec) != 0 || out != "" {
			t.Fatalf("orphans %v: err %v rec %v out %q", a, err, *rec, out)
		}
	}
	if tree(t, root) != before {
		t.Fatal("blocked run changed the tree")
	}
	// AC2: dry runs are not blocked.
	for _, a := range [][]string{{}, {"--clean"}} {
		if out, err := runClean(t, local, roaming, a...); err != nil || strings.Contains(out, lockBusyMsg) {
			t.Fatalf("dry orphans %v: err %v out %q", a, err, out)
		}
	}
	unlock, err := lockIf(false)
	if err != nil {
		t.Fatal("dry lockIf blocked:", err)
	}
	unlock()
}

// AC1 positive + AC3: with the lock free, orphans --clean --yes works and frees the lock after.
func TestOrphans_CleanYesReleasesLock(t *testing.T) {
	_, local, roaming, rec := cleanSetup(t)
	if _, err := runClean(t, local, roaming, "--clean", "--yes"); err != nil || len(*rec) == 0 {
		t.Fatalf("err %v rec %v", err, *rec)
	}
	if err := rawTryLock(t); err != nil {
		t.Fatal("lock still held after orphans --clean --yes:", err)
	}
	// error path (bad flag after the lock would be taken): parse errors come first, lock stays free
	if _, err := runClean(t, local, roaming, "--clean", "--yes", "--bogus"); err == nil {
		t.Fatal("expected a usage error")
	}
	if err := rawTryLock(t); err != nil {
		t.Fatal("lock held after error:", err)
	}
	// lockIf(true) takes and releases the lock.
	unlock, err := lockIf(true)
	if err != nil {
		t.Fatal(err)
	}
	if err := rawTryLock(t); err == nil {
		t.Fatal("lockIf(true) did not lock")
	}
	unlock()
	if err := rawTryLock(t); err != nil {
		t.Fatal("not released:", err)
	}
}

// AC-T at process level: a long move holds the lock; clean --yes and orphans --clean --yes fail fast
// (they stop before any scan, so nothing real is touched); scan and dry runs still work.
func TestClean_E2ELockContention(t *testing.T) {
	e := newE2E(t)
	e.register()
	holder := e.startBin([]string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_HOLD_AT=after-copied"}, "move", e.src, e.dst)
	e.waitState("copied")
	jp := filepath.Join(e.local, "cleanvibe", "moves.json")
	before, _ := os.ReadFile(jp)

	for _, args := range [][]string{{"clean", "--yes"}, {"clean", "--all", "--yes"}, {"orphans", "--clean", "--yes"}} {
		out, code := e.run(nil, args...)
		if code != 1 || !strings.Contains(out, lockBusyMsg) {
			t.Fatalf("%v: code %d, out %q", args, code, out)
		}
	}
	// AC2: read-only commands run and do not touch the holder's journal (no startup rollback).
	for _, args := range [][]string{{"scan"}, {"clean"}, {"orphans"}, {"orphans", "--clean"}, {"apps"}, {"rules"}} {
		if out, code := e.run(nil, args...); code != 0 || strings.Contains(out, lockBusyMsg) {
			t.Fatalf("%v blocked: code %d, out %q", args, code, out)
		}
	}
	if after, _ := os.ReadFile(jp); string(after) != string(before) {
		t.Fatal("read-only run changed the journal")
	}
	holder.Process.Kill()
	holder.Wait()
}
