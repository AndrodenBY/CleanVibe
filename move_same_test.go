//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-QA-7: was TestT5_P1_SameVolumeRename.
func TestMove_T5_P1_SameVolumeRename(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t) // the target parent does not exist yet (bug CV-MOVE-B1)
	before, _ := os.Stat(filepath.Join(src, "sub", "a.txt"))
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(dst, "sub", "a.txt"))
	if err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("file changed: %v", err)
	}
	if !isJunction(src) || exists(src+".cleanvibe-old") || !intact(dst) {
		t.Fatal("want junction, no backup, app at target")
	}
	if rs := readJournal(t); len(rs) != 1 || !rs[0].Same || rs[0].State != stDone || rs[0].Old != "" {
		t.Fatalf("%+v", rs)
	}
}

// CV-QA-7: was TestT5_P2_SameVolumeFunction.
func TestMove_T5_P2_SameVolumeFunction(t *testing.T) {
	// the default implementation, not the test hook
	same := func(a, b string) bool { return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b)) }
	if !same(`C:\a`, `c:\b`) || same(`C:\a`, `D:\b`) {
		t.Fatal("volume compare wrong")
	}
	if !sameVolume(`C:\a`, `c:\b`) || sameVolume(`C:\a`, `D:\b`) {
		t.Fatal("sameVolume wrong")
	}
}

// CV-QA-7: was TestT5_P3_RegistryUpdatedAndRestored.
func TestMove_T5_P3_RegistryUpdatedAndRestored(t *testing.T) {
	up := isolate(t)
	_, src, dst := plan(t)
	registerApp(t, up, src)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != safefs.Long(dst) {
		t.Fatal("not updated")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != src {
		t.Fatal("not restored")
	}
}

// CV-QA-7: was TestT5_P4_SpecialNamesNestedEmpty.
func TestMove_T5_P4_SpecialNamesNestedEmpty(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	src, dst := filepath.Join(root, "ünï & 100% app"), filepath.Join(root, "moved ü & dir", "new name")
	ref := filepath.Join(root, "ref")
	for _, d := range []string{src, ref} {
		mkApp(t, d)
		os.MkdirAll(filepath.Join(d, "ф", "b&c", "100%"), 0o755)
		f := filepath.Join(d, "ф", "b&c", "f ü.txt")
		os.WriteFile(f, []byte("x"), 0o644)
		// fixed time like mkApp: two wall-clock writes can fall in different seconds
		ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
		os.Chtimes(f, ts, ts)
	}
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	sameTree(t, ref, dst)
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	sameTree(t, ref, src)
	if isJunction(src) || exists(dst) {
		t.Fatal("leftovers")
	}
}

// CV-QA-7: was TestT5_P5_EmptySourceFolder.
func TestMove_T5_P5_EmptySourceFolder(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	src, dst := filepath.Join(root, "empty"), filepath.Join(root, "moved")
	os.MkdirAll(src, 0o755)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if !isJunction(src) || !exists(dst) {
		t.Fatal("not moved")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if isJunction(src) || !isEmptyDir(src) || exists(dst) {
		t.Fatal("not restored")
	}
}

// CV-QA-7: was TestT5_P6_ReadOnlyFile.
func TestMove_T5_P6_ReadOnlyFile(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	ro := filepath.Join(src, "sub", "a.txt")
	setAttr(t, ro, windows.FILE_ATTRIBUTE_READONLY)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if getAttr(filepath.Join(dst, "sub", "a.txt"))&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatal("attribute lost")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if !intact(src) {
		t.Fatal("not restored")
	}
}

// CV-QA-7: was TestT5_P7_RecoverCopyingAfterRename.
func TestMove_T5_P7_RecoverCopyingAfterRename(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Rename(src, dst) // crash right after the rename
	rec(src, dst, stCopying, true).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || exists(dst) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT5_P8_RecoverLinkedNoJunction.
func TestMove_T5_P8_RecoverLinkedNoJunction(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Rename(src, dst)
	os.MkdirAll(src, 0o755) // empty folder left behind
	rec(src, dst, stLinked, true).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || exists(dst) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT5_N1_RenameFailsFileOpen.
func TestMove_T5_N1_RenameFailsFileOpen(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || exists(dst) || lastState(t) != stRolledBack {
		t.Fatal("state wrong")
	}
}

// CV-QA-7: was TestT5_N2_JunctionFailsRevertsRename.
func TestMove_T5_N2_JunctionFailsRevertsRename(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	failJunction()
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "junction failed") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || exists(dst) || lastState(t) != stRolledBack {
		t.Fatal("rename not reverted")
	}
}

// CV-QA-7: was TestT5_N3_UndoRenameBackFailsRelinks.
func TestMove_T5_N3_UndoRenameBackFailsRelinks(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	lockOpen(t, filepath.Join(dst, "sub", "a.txt"))
	if err := undo([]string{src}); err == nil {
		t.Fatal("expected error")
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("junction not restored")
	}
}

// CV-QA-7: was TestT5_N4_RecoverCopyingNothingMoved.
func TestMove_T5_N4_RecoverCopyingNothingMoved(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	rec(src, dst, stCopying, true).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || exists(dst) || lastState(t) != stRolledBack {
		t.Fatal("state wrong")
	}
}

// CV-QA-7: was TestT5_N5_TargetExistsRefused.
func TestMove_T5_N5_TargetExistsRefused(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(dst, 0o755)
	os.WriteFile(filepath.Join(dst, "mine.txt"), []byte("m"), 0o644)
	if err := move(src, dst); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || !exists(filepath.Join(dst, "mine.txt")) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}

// CV-MOVE-B1: the target parent cannot be created.
// CV-QA-7: was TestB1_ParentBlockedRollsBack.
func TestMove_B1_ParentBlockedRollsBack(t *testing.T) {
	isolate(t)
	root, src, _ := plan(t)
	blocker := filepath.Join(root, "file")
	os.WriteFile(blocker, nil, 0o644)
	if err := move(src, filepath.Join(blocker, "app")); err == nil {
		t.Fatal("expected error")
	}
	if !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("state wrong")
	}
}
