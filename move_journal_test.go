//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// rec builds an unfinished record of a dead process (so recovery acts on it).
func rec(src, dst, state string, same bool) *record {
	r := newRecord(src, dst, same)
	r.PID, r.State = 0, state
	if !same {
		r.Old = src + ".cleanvibe-old"
	}
	return r
}

// CV-QA-7: was TestT4_P1_SaveInsertAndReplace.
func TestMove_T4_P1_SaveInsertAndReplace(t *testing.T) {
	isolate(t)
	r := newRecord(`C:\a`, `D:\a`, false)
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	r.State = stDone
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	if rs := readJournal(t); len(rs) != 1 || rs[0].State != stDone {
		t.Fatalf("%+v", rs)
	}
}

// CV-QA-7: was TestT4_P2_LoadMissingJournal.
func TestMove_T4_P2_LoadMissingJournal(t *testing.T) {
	isolate(t)
	if rs, err := loadJournal(); rs != nil || err != nil {
		t.Fatalf("%v %v", rs, err)
	}
}

// CV-QA-7: was TestT4_P3_SaveCreatesFolderNoTmpLeft.
func TestMove_T4_P3_SaveCreatesFolderNoTmpLeft(t *testing.T) {
	isolate(t)
	p := filepath.Join(t.TempDir(), "x", "y", "moves.json")
	safefs.Opts.JournalPath = func() string { return p }
	if err := newRecord("a", "b", false).save(); err != nil {
		t.Fatal(err)
	}
	if !exists(p) || exists(p+".tmp") {
		t.Fatal("journal missing or tmp left")
	}
}

// CV-QA-7: was TestT4_P4_CrossMoveRecordsDone.
func TestMove_T4_P4_CrossMoveRecordsDone(t *testing.T) {
	up := isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	registerApp(t, up, src)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	rs := readJournal(t)
	if len(rs) != 1 {
		t.Fatalf("%+v", rs)
	}
	r := rs[0]
	if r.State != stDone || r.Old != safefs.Long(src)+".cleanvibe-old" || r.PID != os.Getpid() || r.Same || len(r.Reg) != 1 || r.Reg[0].Value != src || r.Src != safefs.Long(src) || r.Dst != safefs.Long(dst) {
		t.Fatalf("%+v", r)
	}
	if exists(r.Old) || !isJunction(src) {
		t.Fatal("backup left or no junction")
	}
}

// CV-QA-7: was TestT4_P5_CrossMoveUndoRoundTrip.
func TestMove_T4_P5_CrossMoveUndoRoundTrip(t *testing.T) {
	up := isolate(t)
	crossVol(t)
	root, src, dst := plan(t)
	ref := filepath.Join(root, "ref")
	mkApp(t, ref)
	registerApp(t, up, src)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != safefs.Long(dst) {
		t.Fatal("registry not updated")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if isJunction(src) || exists(dst) || exists(src+".cleanvibe-old") || !intact(src) {
		t.Fatal("not restored")
	}
	sameTree(t, src, ref)
	if installLoc(t, up) != src || lastState(t) != stUndone {
		t.Fatal("registry or journal wrong")
	}
}

// CV-QA-7: was TestT4_P6_UndoNoArgsListsRecords.
func TestMove_T4_P6_UndoNoArgsListsRecords(t *testing.T) {
	isolate(t)
	a, b := newRecord(`C:\one`, `D:\one`, false), newRecord(`C:\two`, `D:\two`, false)
	b.ID += "x"
	a.State, b.State = stDone, stUndone
	a.save()
	b.save()
	out := captureOut(func() {
		if err := undo(nil); err != nil {
			t.Error(err)
		}
	})
	contains(t, out, `C:\one`, `C:\two`, stDone, stUndone)
}

// CV-QA-7: was TestT4_P7_RecoverCopying.
func TestMove_T4_P7_RecoverCopying(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Join(dst, "part"), 0o755)
	rec(src, dst, stCopying, false).save()
	recoverAndCheckRolledBack(t, src, dst)
}

// CV-QA-7: was TestT4_P8_RecoverCopied.
func TestMove_T4_P8_RecoverCopied(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	mkApp(t, dst)
	rec(src, dst, stCopied, false).save()
	recoverAndCheckRolledBack(t, src, dst)
}

func recoverAndCheckRolledBack(t *testing.T, src, dst string) {
	t.Helper()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if exists(dst) || !intact(src) || lastState(t) != stRolledBack {
		t.Fatalf("exists(dst)=%v intact=%v state=%s", exists(dst), intact(src), lastState(t))
	}
}

// CV-QA-7: was TestT4_P9_RecoverRenamed.
func TestMove_T4_P9_RecoverRenamed(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	rec(src, dst, stRenamed, false).save()
	recoverAndCheckRolledBack(t, src, dst)
	if exists(old) {
		t.Fatal("backup still there")
	}
}

// CV-QA-7: was TestT4_P10_RecoverRenamedEmptyDirLeft.
func TestMove_T4_P10_RecoverRenamedEmptyDirLeft(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	os.MkdirAll(src, 0o755) // empty folder left by a crash in the junction step
	mkApp(t, dst)
	rec(src, dst, stRenamed, false).save()
	recoverAndCheckRolledBack(t, src, dst)
}

// CV-QA-7: was TestT4_P11_RecoverLinkedFinishes.
func TestMove_T4_P11_RecoverLinkedFinishes(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	rec(src, dst, stLinked, false).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if exists(old) || !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("not finished")
	}
}

// CV-QA-7: was TestT4_P12_RecoverLinkedNoJunctionRollsBack. Audit M2: from "linked" the backup may be
// partly deleted, so recovery keeps both folders and the record unfinished instead of rolling back.
func TestMove_T4_P12_RecoverLinkedNoJunctionKeepsCopy(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	rec(src, dst, stLinked, false).save()
	out := captureOut(func() { recoverMoves() })
	if !intact(dst) || !exists(old) || lastState(t) != stLinked {
		t.Fatalf("copy or backup touched, or state changed (state %s):\n%s", lastState(t), out)
	}
	if !strings.Contains(out, "could not recover") {
		t.Fatalf("no message:\n%s", out)
	}
}

// Audit M2: crash while finishMove deletes the backup, target drive offline at the next run.
// The partial backup must not come back as the app, and the record must stay unfinished.
func TestMove_T4_RecoverLinkedTargetOfflineKeepsPartialBackup(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(old, "sub")) // partly deleted backup
	off := dst + ".offline"
	os.Rename(dst, off) // the target drive is gone
	rec(src, dst, stLinked, false).save()
	captureOut(func() { recoverMoves() })
	if !isJunction(src) || !exists(old) || lastState(t) != stLinked {
		t.Fatalf("recovery acted on an offline target (state %s)", lastState(t))
	}
	os.Rename(off, dst) // drive back: the next recovery finishes the move
	captureOut(func() { recoverMoves() })
	if !isJunction(src) || !intact(dst) || exists(old) || lastState(t) != stDone {
		t.Fatalf("not finished after the drive came back (state %s)", lastState(t))
	}
}

// CV-QA-7: was TestT4_P13_RecoverSkipsFinalRecords.
func TestMove_T4_P13_RecoverSkipsFinalRecords(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	for i, st := range []string{stDone, stUndone, stRolledBack} {
		dst := filepath.Join(root, "d"+st)
		mkApp(t, dst)
		r := rec(filepath.Join(root, "s"+st), dst, st, false)
		r.ID += string(rune('a' + i))
		r.save()
	}
	out := captureOut(func() { recoverMoves() })
	if out != "" {
		t.Fatalf("printed %q", out)
	}
	for _, st := range []string{stDone, stUndone, stRolledBack} {
		if !intact(filepath.Join(root, "d"+st)) {
			t.Fatalf("%s target touched", st)
		}
	}
}

// CV-QA-7: was TestT4_P14_MoveUndoMoveUndo.
func TestMove_T4_P14_MoveUndoMoveUndo(t *testing.T) {
	isolate(t)
	crossVol(t)
	root, src, dst := plan(t)
	ref := filepath.Join(root, "ref")
	mkApp(t, ref)
	for i := 0; i < 2; i++ {
		if err := move(src, dst); err != nil {
			t.Fatalf("round %d move: %v", i, err)
		}
		if err := undo([]string{src}); err != nil {
			t.Fatalf("round %d undo: %v", i, err)
		}
		sameTree(t, src, ref)
		if isJunction(src) || exists(dst) {
			t.Fatal("leftovers")
		}
	}
	if rs := readJournal(t); len(rs) != 2 || rs[0].State != stUndone || rs[1].State != stUndone {
		t.Fatalf("%+v", rs)
	}
}

// CV-QA-7: was TestT4_P15_FindInstallLocationsMatching.
func TestMove_T4_P15_FindInstallLocationsMatching(t *testing.T) {
	up := isolate(t)
	registerApp(t, up, strings.ToUpper(`C:\Some App\`)+`\`)
	if got := findInstallLocations(`c:\some app`); len(got) != 1 || got[0].Hive != "HKCU" || got[0].Key != up+`\App` {
		t.Fatalf("%+v", got)
	}
}

// CV-QA-7: was TestT4_P16_FinishMoveTwice.
func TestMove_T4_P16_FinishMoveTwice(t *testing.T) {
	up := isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	makeJunction(src, dst)
	registerApp(t, up, src)
	r := rec(src, dst, stLinked, false)
	finishMove(r)
	finishMove(r)
	if len(r.Reg) != 1 || r.Reg[0].Value != src || r.State != stDone || installLoc(t, up) != dst || exists(old) {
		t.Fatalf("%+v loc=%s", r, installLoc(t, up))
	}
}

// CV-QA-7: was TestT4_P17_PidAliveSelf.
func TestMove_T4_P17_PidAliveSelf(t *testing.T) {
	if !pidAlive(os.Getpid()) {
		t.Fatal("own pid must be alive")
	}
}

// CV-QA-7: was TestT4_P18_RegRestoreOnlyIfStillDst.
func TestMove_T4_P18_RegRestoreOnlyIfStillDst(t *testing.T) {
	up := isolate(t)
	registerApp(t, up, `D:\dst`)
	r := &record{Dst: `D:\dst`, Reg: []regChange{{"HKCU", up + `\App`, `C:\src`}}}
	if w := regRestore(r); len(w) != 0 {
		t.Fatal(w)
	}
	if installLoc(t, up) != `C:\src` {
		t.Fatal("not restored")
	}
}

// CV-QA-7: was TestT4_P19_MoveNoRegistryEntry.
func TestMove_T4_P19_MoveNoRegistryEntry(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if rs := readJournal(t); len(rs[0].Reg) != 0 || rs[0].State != stDone {
		t.Fatalf("%+v", rs[0])
	}
}

// CV-QA-7: was TestT4_P20_ReadOnlyFilesMoveAndUndo.
func TestMove_T4_P20_ReadOnlyFilesMoveAndUndo(t *testing.T) {
	isolate(t)
	crossVol(t)
	root, src, dst := plan(t)
	ref := filepath.Join(root, "ref")
	mkApp(t, ref)
	setAttr(t, filepath.Join(src, "sub", "a.txt"), windows.FILE_ATTRIBUTE_READONLY)
	t.Cleanup(func() {
		for _, d := range []string{src, dst} {
			p, _ := windows.UTF16PtrFromString(filepath.Join(d, "sub", "a.txt"))
			windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) // may not exist any more
		}
	})
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if exists(src + ".cleanvibe-old") {
		t.Fatal("read-only file blocked the backup removal")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if exists(dst) || !intact(src) {
		t.Fatal("not restored")
	}
	sameTree(t, src, ref)
}

// ---- negative ----

// CV-QA-7: was TestT4_N1_UndoNoJournal.
func TestMove_T4_N1_UndoNoJournal(t *testing.T) {
	isolate(t)
	err := undo([]string{filepath.Join(t.TempDir(), "app")})
	if err == nil || !strings.Contains(err.Error(), "no finished move") {
		t.Fatalf("got %v", err)
	}
	if err := undo(nil); err != nil {
		t.Fatalf("undo with no journal and no args: %v", err)
	}
}

// CV-QA-7: was TestT4_N2_UndoUnknownPath.
func TestMove_T4_N2_UndoUnknownPath(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(src), "other")
	mkApp(t, other)
	if err := undo([]string{other}); err == nil {
		t.Fatal("expected error")
	}
	if !intact(other) || !isJunction(src) {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT4_N3_UndoTwice.
func TestMove_T4_N3_UndoTwice(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	move(src, dst)
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if err := undo([]string{src}); err == nil || !strings.Contains(err.Error(), "no finished move") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) {
		t.Fatal("source damaged")
	}
}

// CV-QA-7: was TestT4_N4_UndoNotJunction.
func TestMove_T4_N4_UndoNotJunction(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	mkApp(t, dst)
	r := newRecord(src, dst, false)
	r.State = stDone
	r.save()
	if err := undo([]string{src}); err == nil || !strings.Contains(err.Error(), "not a junction") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || !intact(dst) {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT4_N5_UndoTargetMissing.
func TestMove_T4_N5_UndoTargetMissing(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	move(src, dst)
	os.RemoveAll(dst)
	t.Cleanup(func() { os.Remove(src) })
	if err := undo([]string{src}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("got %v", err)
	}
	if !isJunction(src) {
		t.Fatal("junction removed")
	}
}

// CV-QA-7: was TestT4_N6_UndoNoSpace.
func TestMove_T4_N6_UndoNoSpace(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	fakeFree(t, 100)
	if err := undo([]string{src}); err == nil || !strings.Contains(err.Error(), "not enough space") {
		t.Fatalf("got %v", err)
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT4_N7_UndoTooManyArgs.
func TestMove_T4_N7_UndoTooManyArgs(t *testing.T) {
	isolate(t)
	if err := undo([]string{"a", "b"}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestT4_N8_UndoCopyBackFailsRelinks.
func TestMove_T4_N8_UndoCopyBackFailsRelinks(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	verifyFn = func(a, b string) error { return os.ErrInvalid }
	if err := undo([]string{src}); err == nil {
		t.Fatal("expected error")
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("junction not restored or target damaged")
	}
	if b, err := os.ReadFile(filepath.Join(src, "sub", "a.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("app not reachable through the junction: %v", err)
	}
}

// CV-QA-7: was TestT4_N9_UndoCopyBackAndRelinkFail.
func TestMove_T4_N9_UndoCopyBackAndRelinkFail(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	verifyFn = func(a, b string) error { return os.ErrInvalid }
	failJunction()
	err := undo([]string{src})
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "could not restore the junction")
	if !intact(dst) {
		t.Fatal("target damaged")
	}
}

// CV-QA-7: was TestT4_N10_DamagedJournal.
func TestMove_T4_N10_DamagedJournal(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Dir(journalPath()), 0o755)
	os.WriteFile(journalPath(), []byte("{not json"), 0o644)
	if err := move(src, dst); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("got %v", err)
	}
	if err := undo(nil); err == nil {
		t.Fatal("undo should fail")
	}
	if exists(dst) || !intact(src) {
		t.Fatal("state changed")
	}
	if b, _ := os.ReadFile(journalPath()); string(b) != "{not json" {
		t.Fatal("damaged journal overwritten")
	}
}

// CV-QA-7: was TestT4_N11_JournalNotWritable.
func TestMove_T4_N11_JournalNotWritable(t *testing.T) {
	isolate(t)
	root, src, dst := plan(t)
	blocker := filepath.Join(root, "file")
	os.WriteFile(blocker, nil, 0o644)
	safefs.Opts.JournalPath = func() string { return filepath.Join(blocker, "moves.json") }
	for _, cross := range []bool{false, true} {
		if cross {
			crossVol(t)
		}
		err := move(src, dst)
		if err == nil || !strings.Contains(err.Error(), "cannot write journal") {
			t.Fatalf("cross=%v got %v", cross, err)
		}
		if exists(dst) || !intact(src) || exists(src+".cleanvibe-old") {
			t.Fatal("state changed")
		}
	}
}

// The lock file works but the journal write fails: nothing moves (mutation M10).
func TestMove_JournalWriteFailsNothingMoves(t *testing.T) {
	for _, cross := range []bool{false, true} {
		isolate(t)
		if cross {
			crossVol(t)
		}
		_, src, dst := plan(t)
		_, restore := fakeReplace(99, windows.ERROR_ACCESS_DENIED)
		err := move(src, dst)
		restore()
		if err == nil || !strings.Contains(err.Error(), "cannot write journal") {
			t.Fatalf("cross=%v got %v", cross, err)
		}
		if exists(dst) || !intact(src) || exists(src+".cleanvibe-old") {
			t.Fatalf("cross=%v state changed", cross)
		}
	}
}

// CV-QA-7: was TestT4_N12_RecoverImpossibleStaysOpen.
func TestMove_T4_N12_RecoverImpossibleStaysOpen(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	rec(filepath.Join(root, "s"), filepath.Join(root, "d"), stRenamed, false).save()
	out := captureOut(func() {
		if err := recoverMoves(); err != nil {
			t.Error(err)
		}
	})
	contains(t, out, "could not recover")
	if lastState(t) != stRenamed {
		t.Fatal("record must stay open")
	}
}

// CV-QA-7: was TestT4_N13_RecoverJunctionInRenamedStateFinishes.
func TestMove_T4_N13_RecoverJunctionInRenamedStateFinishes(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.Rename(src, src+".cleanvibe-old")
	mkApp(t, dst)
	makeJunction(src, dst)
	t.Cleanup(func() { os.Remove(src) })
	rec(src, dst, stRenamed, false).save()
	captureOut(func() { recoverMoves() })
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone || exists(src+".cleanvibe-old") { // CV-FIX-2: finished, not left open
		t.Fatal("not finished")
	}
}

// CV-QA-7: was TestT4_N14_RecoverSkipsLiveProcess.
func TestMove_T4_N14_RecoverSkipsLiveProcess(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Join(dst, "part"), 0o755)
	cmd := startPing(t, t.TempDir())
	r := rec(src, dst, stCopying, false)
	r.PID = cmd.Process.Pid
	r.save()
	if out := captureOut(func() { recoverMoves() }); out != "" {
		t.Fatalf("printed %q", out)
	}
	if !exists(filepath.Join(dst, "part")) || lastState(t) != stCopying {
		t.Fatal("record of a live process was recovered")
	}
}

// CV-QA-7: was TestT4_N15_RegRestoreSkipsChangedValue.
func TestMove_T4_N15_RegRestoreSkipsChangedValue(t *testing.T) {
	up := isolate(t)
	registerApp(t, up, `E:\user\changed`)
	r := &record{Dst: `D:\dst`, Reg: []regChange{{"HKCU", up + `\App`, `C:\src`}}}
	regRestore(r)
	if installLoc(t, up) != `E:\user\changed` {
		t.Fatal("value overwritten")
	}
}

// CV-QA-7: was TestT4_N16_RegRestoreMissingKey.
func TestMove_T4_N16_RegRestoreMissingKey(t *testing.T) {
	isolate(t)
	r := &record{Dst: `D:\dst`, Reg: []regChange{{"HKCU", `Software\CleanVibeTest-nokey\Uninstall\App`, `C:\src`}}}
	if w := regRestore(r); len(w) != 0 {
		t.Fatal(w)
	}
}

// CV-QA-7: was TestT4_N17_SetInstallLocationMissingKey.
func TestMove_T4_N17_SetInstallLocationMissingKey(t *testing.T) {
	isolate(t)
	if err := setInstallLocation(regChange{"HKCU", `Software\CleanVibeTest-nokey\App`, ""}, "x"); err == nil {
		t.Fatal("expected error")
	}
}

// CV-QA-7: was TestT4_N18_SetStateSaveFailureIsWarning.
func TestMove_T4_N18_SetStateSaveFailureIsWarning(t *testing.T) {
	isolate(t)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	safefs.Opts.JournalPath = func() string { return filepath.Join(blocker, "moves.json") }
	r := newRecord("a", "b", false)
	out := captureOut(func() { r.set(stDone) })
	contains(t, out, "warning: could not write journal")
	if r.State != stDone {
		t.Fatal("state not set in memory")
	}
}

// CV-QA-7: was TestT4_N19_CrossRenameFailsRollsBack.
func TestMove_T4_N19_CrossRenameFailsRollsBack(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || exists(src+".cleanvibe-old") || !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT4_N20_CrossJunctionFailsRollsBack.
func TestMove_T4_N20_CrossJunctionFailsRollsBack(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	failJunction()
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "junction failed") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || exists(src+".cleanvibe-old") || !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT4_N21_PidAliveExited.
func TestMove_T4_N21_PidAliveExited(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if pidAlive(cmd.Process.Pid) {
		t.Fatal("exited process reported alive")
	}
}

// CV-QA-7: was TestT4_N22_RegistryNonMatchingIgnored.
func TestMove_T4_N22_RegistryNonMatchingIgnored(t *testing.T) {
	up := isolate(t)
	_, src, dst := plan(t)
	registerApp(t, up, `X:\somewhere\else`)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != `X:\somewhere\else` {
		t.Fatal("unrelated entry changed")
	}
}

// --- CV-MOVE-15: journal I/O hardening ---

func writeRaw(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMove_15AC1_SaveKeepsBak(t *testing.T) {
	isolate(t)
	r := newRecord(`C:\a`, `D:\a`, false)
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	r.State = stDone
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	p := journalPath()
	if rs, err := parseJournal(p); err != nil || rs[0].State != stDone {
		t.Fatalf("main: %v %+v", err, rs)
	}
	if rs, err := parseJournal(p + ".bak"); err != nil || rs[0].State != stCopying {
		t.Fatalf("bak must hold the previous version: %v %+v", err, rs)
	}
}

func TestMove_15AC1_BakNotOverwrittenByDamagedMain(t *testing.T) {
	isolate(t)
	p := journalPath()
	if err := newRecord("a", "b", false).save(); err != nil {
		t.Fatal(err)
	}
	if err := newRecord("c", "d", false).save(); err != nil { // bak = 1 record
		t.Fatal(err)
	}
	writeRaw(t, p, "{broken")
	if err := safefs.WriteJSONAtomic(p, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if rs, err := parseJournal(p + ".bak"); err != nil || len(rs) != 1 {
		t.Fatalf("damaged main must not replace a good bak: %v %+v", err, rs)
	}
}

func TestMove_15AC2_LoadFallsBackToBak(t *testing.T) {
	for name, bad := range map[string]string{"empty": "", "truncated": `[{"id":"x","src":`} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			p := journalPath()
			r := rec(`C:\a`, `D:\a`, stCopied, false)
			if err := r.save(); err != nil {
				t.Fatal(err)
			}
			r.State = stDone
			if err := r.save(); err != nil { // bak holds the "copied" record
				t.Fatal(err)
			}
			writeRaw(t, p, bad)
			rs, err := loadJournal()
			if err != nil || len(rs) != 1 || rs[0].State != stCopied {
				t.Fatalf("%v %+v", err, rs)
			}
		})
	}
}

func TestMove_15AC2_RecoveryWorksFromBak(t *testing.T) {
	isolate(t)
	p := journalPath()
	src := filepath.Join(t.TempDir(), "app")
	os.MkdirAll(src, 0o755)
	r := rec(src, src+"-dst", stCopying, true)
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	if err := newRecord("x", "y", false).save(); err != nil { // makes a bak that holds r
		t.Fatal(err)
	}
	writeRaw(t, p, "")
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if rs := readJournal(t); len(rs) == 0 || rs[0].State != stRolledBack {
		t.Fatalf("%+v", rs)
	}
}

func TestMove_15AC3_BothInvalidRefuses(t *testing.T) {
	isolate(t)
	p := journalPath()
	writeRaw(t, p, "{bad")
	writeRaw(t, p+".bak", "")
	if _, err := loadJournal(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("want a damaged error, got %v", err)
	}
	if err := newRecord("a", "b", false).save(); err == nil {
		t.Fatal("save must refuse")
	}
	for f, want := range map[string]string{p: "{bad", p + ".bak": ""} {
		if b, _ := os.ReadFile(f); string(b) != want {
			t.Fatalf("%s was changed: %q", f, b)
		}
	}
}

func TestMove_15AC3_MissingBakAndDamagedMainRefuses(t *testing.T) {
	isolate(t)
	writeRaw(t, journalPath(), "{bad")
	if _, err := loadJournal(); err == nil {
		t.Fatal("want error")
	}
}

func TestMove_15AC4_StaleTmp(t *testing.T) {
	isolate(t)
	p := journalPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	stale := p + ".12345.tmp"
	legacy := p + ".tmp"
	fresh := p + ".999.tmp"
	for _, f := range []string{stale, legacy, fresh} {
		writeRaw(t, f, `[{"id":"evil","state":"done"}]`)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(stale, old, old)
	os.Chtimes(legacy, old, old)
	if rs, err := loadJournal(); err != nil || rs != nil { // a lone tmp is never the journal
		t.Fatalf("%v %+v", err, rs)
	}
	if err := newRecord("a", "b", false).save(); err != nil {
		t.Fatal(err)
	}
	if exists(stale) || exists(legacy) {
		t.Fatal("stale tmp files must be removed")
	}
	if !exists(fresh) {
		t.Fatal("a young tmp may belong to a live writer and must stay")
	}
	if rs := readJournal(t); len(rs) != 1 || rs[0].ID == "evil" {
		t.Fatalf("%+v", rs)
	}
}

func fakeReplace(failures int, code error) (calls *int, restore func()) {
	n := 0
	orig := safefs.Opts.MoveFileEx
	safefs.Opts.MoveFileEx = func(from, to *uint16, flags uint32) error {
		n++
		if flags != windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH {
			return errors.New("wrong flags")
		}
		if n <= failures {
			return code
		}
		return orig(from, to, flags)
	}
	return &n, func() { safefs.Opts.MoveFileEx = orig }
}

func tmpLeft(t *testing.T, p string) bool {
	t.Helper()
	ms, _ := filepath.Glob(p + ".*.tmp")
	return len(ms) > 0
}

func TestMove_15AC5_TransientAccessDeniedRetries(t *testing.T) {
	for _, code := range []error{windows.ERROR_ACCESS_DENIED, windows.ERROR_SHARING_VIOLATION} {
		isolate(t)
		p := journalPath()
		calls, restore := fakeReplace(2, code)
		err := safefs.WriteJSONAtomic(p, []byte(`["new"]`))
		restore()
		if err != nil || *calls != 3 {
			t.Fatalf("%v: err=%v calls=%d", code, err, *calls)
		}
		if b, _ := os.ReadFile(p); string(b) != `["new"]` || tmpLeft(t, p) {
			t.Fatalf("content %q or tmp left", b)
		}
	}
}

func TestMove_15AC6_AllAttemptsFail(t *testing.T) {
	isolate(t)
	p := journalPath()
	writeRaw(t, p, `["old"]`)
	calls, restore := fakeReplace(100, windows.ERROR_ACCESS_DENIED)
	defer restore()
	start := time.Now()
	err := safefs.WriteJSONAtomic(p, []byte(`["new"]`))
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) || *calls != 5 {
		t.Fatalf("err=%v calls=%d", err, *calls)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("retry not bounded: %v", d)
	}
	if b, _ := os.ReadFile(p); string(b) != `["old"]` || tmpLeft(t, p) {
		t.Fatalf("old file changed (%q) or tmp left", b)
	}
}

func TestMove_15OtherErrorNotRetried(t *testing.T) {
	isolate(t)
	p := journalPath()
	calls, restore := fakeReplace(100, windows.ERROR_DISK_FULL)
	defer restore()
	if err := safefs.WriteJSONAtomic(p, []byte(`[]`)); err == nil || *calls != 1 {
		t.Fatalf("err=%v calls=%d", err, *calls)
	}
	if tmpLeft(t, p) {
		t.Fatal("tmp left")
	}
}
