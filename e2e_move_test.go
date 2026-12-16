//go:build windows

package main

import (
	"os"
	"strings"
	"testing"
)

// CV-E2E-1: real binary, real copy path, real junction.
// CV-QA-7: was TestE2EMove.
func TestMove_E2E_Move(t *testing.T) {
	e := newE2E(t)
	e.register()
	before := e2eHash(t, e.src)

	out, code := e.move()
	if code != 0 {
		t.Fatalf("move failed (%d): %s", code, out)
	}
	if !strings.Contains(out, "[2/4] copying") {
		t.Fatalf("copy path not used: %s", out)
	}
	if !isJunction(e.src) {
		t.Fatal("old path is not a junction")
	}
	if !e2eIsPlainDir(e.dst) {
		t.Fatal("target is not a plain folder")
	}
	if got := e2eRunFake(t, e.src); got != "hello-data|deep-data" { // run through the junction
		t.Fatalf("fake app via old path printed %q", got)
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.src) {
		t.Fatalf("InstallLocation = %q, want %q", got, e.src)
	}
	if st := e.states(); len(st) != 1 || st[0] != "done" {
		t.Fatalf("journal states = %v, want [done]", st)
	}
	if exists(e.src + ".cleanvibe-old") {
		t.Fatal("backup .cleanvibe-old still exists")
	}
	if after := e2eHash(t, e.dst); after != before { // content in new place is identical
		t.Fatal("content at the target differs from the original")
	}
}

// Negative: moving the junction again is refused and changes nothing.
// CV-QA-7: was TestE2EMoveTwiceRefused.
func TestMove_E2E_MoveTwiceRefused(t *testing.T) {
	e := newE2E(t)
	if out, code := e.move(); code != 0 {
		t.Fatal(out)
	}
	h := e2eHash(t, e.dst)
	e.dst += "2"
	out, code := e.move()
	if code == 0 || !strings.Contains(out, "not a plain directory") {
		t.Fatalf("second move: code %d, %s", code, out)
	}
	if exists(e.dst) || e2eHash(t, strings.TrimSuffix(e.dst, "2")) != h {
		t.Fatal("second move changed something")
	}
}

// Negative: the registry entry of another folder is not touched.
// CV-QA-7: was TestE2EMoveLeavesOtherRegistryAlone.
func TestMove_E2E_MoveLeavesOtherRegistryAlone(t *testing.T) {
	e := newE2E(t)
	e.register()
	other := newE2E(t)
	if out, code := other.move(); code != 0 {
		t.Fatal(out)
	}
	if e.installLoc() != e.src {
		t.Fatal("unrelated registry entry changed")
	}
	if _, err := os.Lstat(e.src); err != nil {
		t.Fatal(err)
	}
}

// CV-MOVE-9 AC2: --update-registry writes the new path, undo restores the old one.
// CV-QA-7: was TestE2EMoveUpdateRegistryFlag.
func TestMove_E2E_MoveUpdateRegistryFlag(t *testing.T) {
	e := newE2E(t)
	e.register()
	if out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "move", "--update-registry", e.src, e.dst); code != 0 {
		t.Fatal(out)
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.dst) {
		t.Fatalf("InstallLocation = %q, want %q", got, e.dst)
	}
	if out, code := e.run(nil, "undo", e.src); code != 0 {
		t.Fatal(out)
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.src) {
		t.Fatalf("after undo InstallLocation = %q, want %q", got, e.src)
	}
}
