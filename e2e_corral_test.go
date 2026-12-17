//go:build windows

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// corralE2E makes a root with 4 plain files (no version resource: cluster "(unknown)").
func corralE2E(t *testing.T) (e *e2eEnv, root string, names []string) {
	e = newE2E(t)
	root = filepath.Join(t.TempDir(), "root")
	names = []string{"a.dll", "b.dll", "c.dll", "d.dll"}
	for _, n := range names {
		e2eWrite(t, filepath.Join(root, n), "x")
	}
	return
}

func (e *e2eEnv) corrals() []corralRecord {
	b, err := os.ReadFile(filepath.Join(e.local, "cleanvibe", "corrals.json"))
	if err != nil {
		return nil
	}
	var rs []corralRecord
	if err := json.Unmarshal(b, &rs); err != nil {
		e.t.Fatal(err)
	}
	return rs
}

var corralArgs = func(root string, more ...string) []string {
	return append([]string{"corral", "--cluster", "(unknown)", "--into", "Foo", "--root", root}, more...)
}

// AC5 + AC-T: crash after 2 of 4 renames. The journal lists every item. "undo" finishes the rollback.
func TestCorral_E2E_CrashAfterHalfRecovers(t *testing.T) {
	e, root, names := corralE2E(t)
	out, code := e.run([]string{"CLEANVIBE_CRASH_AT=corral-item-2"}, corralArgs(root, "--yes")...)
	if code != 3 {
		t.Fatalf("crash hook did not fire (%d): %s", code, out)
	}
	rs := e.corrals()
	if len(rs) != 1 || rs[0].State != stMoving || len(rs[0].Items) != 4 { // heal-ready: every item is in the journal
		t.Fatalf("journal after crash: %+v", rs)
	}
	if !exists(filepath.Join(root, "Foo", "a.dll")) || !exists(filepath.Join(root, "d.dll")) {
		t.Fatal("not a half-moved state")
	}
	if out, code = e.run(nil, "undo"); code != 0 {
		t.Fatalf("recovery failed (%d): %s", code, out)
	}
	allIn(t, root, names)
	if exists(filepath.Join(root, "Foo")) {
		t.Error("target left")
	}
	if rs = e.corrals(); rs[0].State != stRolledBack {
		t.Errorf("state %s", rs[0].State)
	}
}

// Crash right after the journal write: nothing moved yet, all items listed, recovery is a no-op rollback.
func TestCorral_E2E_JournalListsEveryItemBeforeMove(t *testing.T) {
	e, root, names := corralE2E(t)
	if out, code := e.run([]string{"CLEANVIBE_CRASH_AT=corral-journaled"}, corralArgs(root, "--yes")...); code != 3 {
		t.Fatalf("code %d: %s", code, out)
	}
	rs := e.corrals()
	if len(rs) != 1 || len(rs[0].Items) != 4 {
		t.Fatalf("journal %+v", rs)
	}
	allIn(t, root, names)
	if out, code := e.run(nil, "corral", "--undo"); code == 0 {
		t.Logf("undo after recovery: %s", out) // recovery ran, no finished corral to undo
	}
	if rs = e.corrals(); rs[0].State != stRolledBack {
		t.Errorf("state %s", rs[0].State)
	}
}

// A second process refuses while another holds the lock.
func TestCorral_E2E_LockHeldRefuses(t *testing.T) {
	e, root, names := corralE2E(t)
	c := exec.Command(e2eBinary(t), corralArgs(root, "--yes")...)
	c.Env = append(os.Environ(), "LOCALAPPDATA="+e.local, "CLEANVIBE_HOLD_AT=corral-journaled")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	for i := 0; i < 200 && len(e.corrals()) == 0; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	out, code := e.run(nil, corralArgs(root, "--yes")...)
	if code == 0 || !strings.Contains(out, lockBusyMsg) {
		t.Fatalf("code %d out %s", code, out)
	}
	allIn(t, root, names)
}
