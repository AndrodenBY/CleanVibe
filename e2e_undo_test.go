//go:build windows

package main

import (
	"strings"
	"testing"
)

// movedEnv moves a fresh app and returns the env plus the hash of the original tree.
func movedEnv(t *testing.T) (*e2eEnv, string) {
	e := newE2E(t)
	e.register()
	h := e2eHash(t, e.src)
	if out, code := e.move(); code != 0 {
		t.Fatalf("setup move failed: %s", out)
	}
	return e, h
}

// CV-E2E-2 AC1-AC3
// CV-QA-7: was TestE2EUndo.
func TestMove_E2E_Undo(t *testing.T) {
	e, h := movedEnv(t)
	out, code := e.run(nil, "undo", e.src)
	if code != 0 {
		t.Fatalf("undo failed (%d): %s", code, out)
	}
	if !e2eIsPlainDir(e.src) {
		t.Fatal("old path is not a plain folder")
	}
	if got := e2eHash(t, e.src); got != h {
		t.Fatal("restored content differs from the original")
	}
	if exists(e.dst) {
		t.Fatal("target folder still exists")
	}
	if got := e2eRunFake(t, e.src); got != "hello-data|deep-data" {
		t.Fatalf("fake app printed %q", got)
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.src) {
		t.Fatalf("InstallLocation = %q, want old path", got)
	}
	if st := e.states(); len(st) != 1 || st[0] != "undone" {
		t.Fatalf("journal = %v, want [undone]", st)
	}
}

// AC4: second undo fails and changes nothing.
// CV-QA-7: was TestE2EUndoTwice.
func TestMove_E2E_UndoTwice(t *testing.T) {
	e, h := movedEnv(t)
	if out, code := e.run(nil, "undo", e.src); code != 0 {
		t.Fatal(out)
	}
	out, code := e.run(nil, "undo", e.src)
	if code == 0 || !strings.Contains(out, "no finished move") {
		t.Fatalf("second undo: code %d, %s", code, out)
	}
	if e2eHash(t, e.src) != h || exists(e.dst) {
		t.Fatal("second undo changed something")
	}
}

// AC5: no journal.
// CV-QA-7: was TestE2EUndoNoJournal.
func TestMove_E2E_UndoNoJournal(t *testing.T) {
	e := newE2E(t)
	h := e2eHash(t, e.src)
	out, code := e.run(nil, "undo", e.src)
	if code == 0 || !strings.Contains(out, "no finished move") {
		t.Fatalf("code %d, %s", code, out)
	}
	if e2eHash(t, e.src) != h {
		t.Fatal("folder changed")
	}
}

// AC6: app runs from the new place, undo refuses, junction and target stay.
// CV-QA-7: was TestE2EUndoWhileRunning.
func TestMove_E2E_UndoWhileRunning(t *testing.T) {
	e, h := movedEnv(t)
	e2eStartFake(t, e.dst)
	out, code := e.run(nil, "undo", e.src)
	if code == 0 || !strings.Contains(out, "running") {
		t.Fatalf("code %d, %s", code, out)
	}
	if !isJunction(e.src) {
		t.Fatal("junction was removed")
	}
	if e2eHash(t, e.dst) != h {
		t.Fatal("target changed")
	}
}
