//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// rawTryLock tries a second, independent lock handle on the lock file.
func rawTryLock(t *testing.T) error {
	t.Helper()
	f, err := os.OpenFile(lockPath(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol); err != nil {
		return err
	}
	windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol)
	return nil
}

// CV-QA-7: was TestLockPathNextToJournal.
func TestMove_LockPathNextToJournal(t *testing.T) {
	if got, want := lockPath(), filepath.Join(filepath.Dir(journalPath()), "cleanvibe.lock"); got != want {
		t.Fatalf("lock %s, want %s", got, want)
	}
	if filepath.Dir(lockPath()) == filepath.Dir(safefs.DefaultJournalPath()) {
		t.Fatal("tests would use the real lock folder")
	}
}

// AC1 positive and negative: held while locked, free after release, nested call is a no-op.
// CV-QA-7: was TestLockHeldThenReleased.
func TestMove_LockHeldThenReleased(t *testing.T) {
	unlock, err := acquireLock()
	if err != nil {
		t.Fatal(err)
	}
	if err := rawTryLock(t); err == nil {
		t.Fatal("second handle got the lock while held")
	}
	inner, err := acquireLock() // nested in the same process
	if err != nil {
		t.Fatal("nested acquire failed:", err)
	}
	inner()
	if err := rawTryLock(t); err == nil {
		t.Fatal("nested release freed the outer lock")
	}
	unlock()
	if err := rawTryLock(t); err != nil {
		t.Fatal("lock not released:", err)
	}
}

// AC1: every exit path of move (error path included) releases the lock.
// CV-QA-7: was TestLockReleasedAfterMoveError.
func TestMove_LockReleasedAfterMoveError(t *testing.T) {
	if err := moveCtxForTest(t); err == nil {
		t.Fatal("expected an error for a missing source")
	}
	if err := rawTryLock(t); err != nil {
		t.Fatal("lock still held after failed move:", err)
	}
	if err := undoMove(filepath.Join(t.TempDir(), "nothing")); err == nil {
		t.Fatal("expected an error")
	}
	if err := rawTryLock(t); err != nil {
		t.Fatal("lock still held after failed undo:", err)
	}
}

func moveCtxForTest(t *testing.T) error {
	d := t.TempDir()
	return move(filepath.Join(d, "missing"), filepath.Join(d, "dst"))
}

// CV-QA-7: was TestE2ELockContention.
func TestMove_E2E_LockContention(t *testing.T) {
	e := newE2E(t)
	e.register()
	h := e2eHash(t, e.src)
	holder := e.startBin([]string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_HOLD_AT=after-copied"}, "move", e.src, e.dst)
	e.waitState("copied")
	jp := filepath.Join(e.local, "cleanvibe", "moves.json")
	before, _ := os.ReadFile(jp)

	// AC2: second move and undo stop with the message and leave the journal alone.
	for _, args := range [][]string{{"move", e.src, e.dst + "2"}, {"undo"}, {"undo", e.src}} {
		out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, args...)
		if code != 1 || !strings.Contains(out, lockBusyMsg) {
			t.Fatalf("%v: code %d, out %q", args, code, out)
		}
	}
	if after, _ := os.ReadFile(jp); string(after) != string(before) {
		t.Fatal("blocked run changed the journal")
	}

	// AC4 (negative): read-only commands are not blocked.
	for _, cmd := range []string{"apps", "orphans"} {
		if out, code := e.run(nil, cmd); code != 0 || strings.Contains(out, lockBusyMsg) {
			t.Fatalf("%s blocked by the lock: code %d, out %q", cmd, code, out)
		}
	}

	// AC3: kill the holder, the next run gets the lock and recovers the record.
	holder.stop()
	out, code := e.run(nil, "undo")
	if code != 0 || !strings.Contains(out, "recovering unfinished move") {
		t.Fatalf("recovery after kill: code %d, out %q", code, out)
	}
	if st := e.states(); len(st) != 1 || st[0] != stRolledBack {
		t.Fatalf("states %v", st)
	}
	if got := e2eHash(t, e.src); got != h {
		t.Fatal("source changed")
	}
}

// AC1 positive at process level: a normal move, then undo, both run without the lock stuck.
// CV-QA-7: was TestE2ELockFreeAfterNormalRun.
func TestMove_E2E_LockFreeAfterNormalRun(t *testing.T) {
	e := newE2E(t)
	e.register()
	if out, code := e.move(); code != 0 {
		t.Fatalf("move: %d %s", code, out)
	}
	if out, code := e.run(nil, "undo", e.src); code != 0 {
		t.Fatalf("undo: %d %s", code, out)
	}
}
