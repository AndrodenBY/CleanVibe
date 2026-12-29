//go:build windows

package main

import (
	"strings"
	"testing"

	"cleanvibe/internal/safefs"
)

// CV-MOVE-17 AC1 (positive): --keep-backup keeps the backup after done and the summary shows its size.
func TestMove_KeepBackup_KeptAfterDone(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	keepBackup = true
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil {
		t.Fatal(err)
	}
	old := src + ".cleanvibe-old"
	if !intact(old) {
		t.Fatal("backup folder missing after done")
	}
	rs := readJournal(t)
	if len(rs) != 1 || rs[0].State != stDone || !rs[0].KeepBackup {
		t.Fatalf("journal = %+v", rs)
	}
	contains(t, out, "backup kept", safefs.Long(old), "B")
}

// CV-MOVE-17 AC2 (negative: no flag): the backup is removed as before.
func TestMove_KeepBackup_DefaultRemoves(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil {
		t.Fatal(err)
	}
	if exists(src + ".cleanvibe-old") {
		t.Fatal("backup left without --keep-backup")
	}
	if strings.Contains(out, "backup kept") || readJournal(t)[0].KeepBackup {
		t.Fatalf("keep recorded without flag: %s", out)
	}
}

// CV-MOVE-17 AC3: undo after a kept backup succeeds and leaves no stale backup.
func TestMove_KeepBackup_UndoRemovesBackup(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	keepBackup = true
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	var err error
	out := captureOut(func() { err = undo([]string{src}) })
	if err != nil {
		t.Fatal(err)
	}
	if exists(src+".cleanvibe-old") || !intact(src) || isJunction(src) {
		t.Fatal("undo left a stale backup or no real folder")
	}
	contains(t, out, "removed the kept backup")
}

// CV-MOVE-17 AC3 (negative): undo without a kept backup prints no backup message.
func TestMove_KeepBackup_UndoDefaultSilent(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	var err error
	out := captureOut(func() { err = undo([]string{src}) })
	if err != nil || strings.Contains(out, "kept backup") {
		t.Fatalf("err=%v out=%s", err, out)
	}
}
