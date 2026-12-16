//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-MOVE-18: probe the rename before the copy.

// AC1: a file held open stops the move before the copy.
// CV-QA-7: was TestProbe_N1_OpenFileStopsBeforeCopy.
func TestMove_Probe_N1_OpenFileStopsBeforeCopy(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	_, src, dst := plan(t)
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || exists(src+probeSuffix) || exists(src+".cleanvibe-old") || !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("copy started, or folder changed")
	}
}

// AC2: no open file: the name is the same after the probe and the move continues.
// CV-QA-7: was TestProbe_P1_NoLockKeepsNameAndMoves.
func TestMove_Probe_P1_NoLockKeepsNameAndMoves(t *testing.T) {
	isolate(t)
	_, src, _ := plan(t)
	if err := probeRename(src); err != nil || !intact(src) || exists(src+probeSuffix) {
		t.Fatalf("probe changed the folder: %v", err)
	}
	crossVol(t)
	fakeFree(t, 1<<40)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if !isJunction(src) || !intact(dst) || exists(src+probeSuffix) || lastState(t) != stDone {
		t.Fatal("move did not finish")
	}
}

// AC3 (unit): a record left in "copying" with the folder at the probe name is renamed back.
// CV-QA-7: was TestProbe_P2_RecoveryRenamesHalfProbeBack.
func TestMove_Probe_P2_RecoveryRenamesHalfProbeBack(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := os.Rename(src, src+probeSuffix); err != nil {
		t.Fatal(err)
	}
	rec(src, dst, stCopying, false).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || exists(src+probeSuffix) || lastState(t) != stRolledBack {
		t.Fatal("half probe not undone")
	}
}

// AC3 (negative): the probe name is not touched when the source is still in place.
// CV-QA-7: was TestProbe_N2_RecoveryLeavesProbeNameAloneWhenSourceExists.
func TestMove_Probe_N2_RecoveryLeavesProbeNameAloneWhenSourceExists(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(src+probeSuffix, 0o755)
	rec(src, dst, stCopying, false).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || !exists(src+probeSuffix) {
		t.Fatal("recovery touched an unrelated folder")
	}
}
