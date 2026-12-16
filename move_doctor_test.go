//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-MOVE-16 tests. Temp folders only; the drive check is faked.

// doneMove builds a finished same-volume move: dst holds the app, src is a junction to it.
func doneMove(t *testing.T) (src, dst string) {
	t.Helper()
	isolate(t)
	_, src, dst = plan(t)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Rename(src, dst)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := rec(src, dst, stDone, true).save(); err != nil {
		t.Fatal(err)
	}
	return
}

func kinds(fs []finding) string {
	var k []string
	for _, f := range fs {
		k = append(k, f.Kind)
	}
	return strings.Join(k, ",")
}

func TestMove_Doctor_AC1_P_HealthyIsOK(t *testing.T) {
	doneMove(t)
	if err := doctor(nil); err != nil {
		t.Fatal(err)
	}
	rs, _ := parseJournal(journalPath())
	if fs := diagnose(rs[0]); len(fs) != 0 {
		t.Fatal(kinds(fs))
	}
}

func TestMove_Doctor_AC1_N_UnknownFlagRefused(t *testing.T) {
	doneMove(t)
	if doctor([]string{"--yes"}) == nil || doctor([]string{"--bogus"}) == nil {
		t.Fatal("bad flags accepted")
	}
}

func TestMove_Doctor_AC2_P_RealFolderReportsDriftWithSizes(t *testing.T) {
	src, dst := doneMove(t)
	os.Remove(src)
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "new.bin"), make([]byte, 3000), 0o644)
	rs, _ := parseJournal(journalPath())
	fs := diagnose(rs[0])
	if kinds(fs) != dgClobbered {
		t.Fatal(kinds(fs))
	}
	contains(t, fs[0].Msg, human(3000), human(dirSize(dst)))
	if doctor(nil) == nil {
		t.Fatal("exit must be 1")
	}
}

func TestMove_Doctor_AC2_N_OtherJunctionIsNotDrift(t *testing.T) {
	src, _ := doneMove(t)
	other := filepath.Join(filepath.Dir(src), "other")
	mkApp(t, other)
	os.Remove(src)
	makeJunction(src, other)
	rs, _ := parseJournal(journalPath())
	if k := kinds(diagnose(rs[0])); k != dgElsewhere {
		t.Fatal(k)
	}
	if doctor(nil) == nil {
		t.Fatal("exit must be 1")
	}
}

func TestMove_Doctor_AC3_P_MissingTargetIsDangling(t *testing.T) {
	_, dst := doneMove(t)
	os.RemoveAll(dst)
	rs, _ := parseJournal(journalPath())
	if k := kinds(diagnose(rs[0])); k != dgDangling {
		t.Fatal(k)
	}
	if doctor(nil) == nil {
		t.Fatal("exit must be 1")
	}
}

func TestMove_Doctor_AC3_AC7_P_OfflineDriveIsOfflineNotDangling(t *testing.T) {
	_, dst := doneMove(t)
	os.RemoveAll(dst) // an unplugged drive also looks like a missing target
	o := driveOnline
	driveOnline = func(string) bool { return false }
	t.Cleanup(func() { driveOnline = o })
	rs, _ := parseJournal(journalPath())
	if k := kinds(diagnose(rs[0])); k != dgOffline {
		t.Fatal(k)
	}
}

func TestMove_Doctor_AC3_N_OnlineDriveNeverOffline(t *testing.T) {
	_, dst := doneMove(t)
	if !driveOnline(dst) {
		t.Fatal("the temp drive must be online")
	}
	if driveOnline(`Q:\nothing`) && !exists(`Q:\`) {
		t.Fatal("a missing drive letter must be offline")
	}
}

func TestMove_Doctor_AC4_P_DamagedJournalFailsAndKeepsFiles(t *testing.T) {
	src, dst := doneMove(t)
	jp := journalPath()
	os.WriteFile(jp, []byte("{not json"), 0o644)
	os.WriteFile(jp+".bak", []byte("[]"), 0o644) // doctor must not hide the damage behind the backup
	err := doctor([]string{"--purge-old", "--yes"})
	if err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(jp)
	if string(b) != "{not json" || !isJunction(src) || !exists(dst) {
		t.Fatal("doctor changed something")
	}
}

func TestMove_Doctor_AC4_N_MissingJournalIsClean(t *testing.T) {
	isolate(t)
	if err := doctor(nil); err != nil {
		t.Fatal(err)
	}
}

func TestMove_Doctor_AC5_P_PurgeRemovesOldOfDoneRecord(t *testing.T) {
	src, _ := doneMove(t)
	old := src + ".cleanvibe-old"
	mkApp(t, old)
	rs, _ := parseJournal(journalPath())
	rs[0].Old = old
	b, _ := json.Marshal(rs)
	os.WriteFile(journalPath(), b, 0o644)
	if doctor([]string{"--purge-old"}) == nil || !exists(old) { // dry run: reports, keeps
		t.Fatal("dry run must report and keep")
	}
	if err := doctor([]string{"--purge-old", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if exists(old) {
		t.Fatal("old folder not removed")
	}
}

func TestMove_Doctor_AC5_N_PurgeKeepsOldOfUnfinishedRecord(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	mkApp(t, old)
	r := rec(src, dst, stRenamed, false)
	r.Old = old
	r.save()
	if doctor([]string{"--purge-old", "--yes"}) == nil {
		t.Fatal("an unfinished record is a problem")
	}
	if !exists(old) {
		t.Fatal("old folder of a record not in done was removed")
	}
}

func TestMove_Doctor_AC5_N_PurgeKeepsFolderWithoutOldSuffix(t *testing.T) {
	src, _ := doneMove(t)
	odd := src + "-keepme"
	mkApp(t, odd)
	rs, _ := parseJournal(journalPath())
	rs[0].Old = odd
	b, _ := json.Marshal(rs)
	os.WriteFile(journalPath(), b, 0o644)
	doctor([]string{"--purge-old", "--yes"})
	if !exists(odd) {
		t.Fatal("a folder without the .cleanvibe-old name was removed")
	}
}

func TestMove_Doctor_AC6_P_ClobberedReportedAndUndoRefuses(t *testing.T) {
	src, dst := doneMove(t)
	os.Remove(src)
	os.MkdirAll(src, 0o755)
	newer := filepath.Join(src, "newer.txt")
	os.WriteFile(newer, []byte("v2"), 0o644)
	rs, _ := parseJournal(journalPath())
	if k := kinds(diagnose(rs[0])); k != dgClobbered {
		t.Fatal(k)
	}
	err := undoMove(src)
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(newer); string(b) != "v2" || !intact(dst) {
		t.Fatal("undo changed the data")
	}
}

func TestMove_Doctor_AC6_N_RealFolderWithoutTargetIsNotClobbered(t *testing.T) {
	src, dst := doneMove(t)
	os.Remove(src)
	os.RemoveAll(dst)
	os.MkdirAll(src, 0o755)
	rs, _ := parseJournal(journalPath())
	if k := kinds(diagnose(rs[0])); k == dgClobbered {
		t.Fatal("no copy at the target, so no clobber")
	}
}

func writeCorrals(t *testing.T, cs []corralRecord) {
	t.Helper()
	b, _ := json.Marshal(cs)
	if err := os.WriteFile(corralsPath(), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMove_Doctor_AC8_P_CorralMissingItemsListedNothingChanged(t *testing.T) {
	isolate(t)
	d := t.TempDir()
	here, gone, back := filepath.Join(d, "here.txt"), filepath.Join(d, "gone.txt"), filepath.Join(d, "back.txt")
	os.WriteFile(here, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(d, "orig.txt"), []byte("x"), 0o644)
	cs := []corralRecord{{ID: "c1", State: stDone, Items: []corralItem{{From: "a", To: here}, {From: "b", To: gone}, {From: filepath.Join(d, "orig.txt"), To: back}}}}
	writeCorrals(t, cs)
	fs := diagnoseCorrals(cs)
	if len(fs) != 1 || fs[0].Kind != dgCorral {
		t.Fatal(fs)
	}
	contains(t, fs[0].Msg, "gone.txt", "back.txt", "moved back")
	if strings.Contains(fs[0].Msg, "here.txt") {
		t.Fatal("a present item was listed")
	}
	before, _ := os.ReadFile(corralsPath())
	if doctor(nil) == nil {
		t.Fatal("exit must be 1")
	}
	after, _ := os.ReadFile(corralsPath())
	if string(before) != string(after) || !exists(here) {
		t.Fatal("doctor changed something")
	}
}

func TestMove_Doctor_AC8_N_IntactAndNotDoneCorralsAreQuiet(t *testing.T) {
	isolate(t)
	d := t.TempDir()
	ok := filepath.Join(d, "ok.txt")
	os.WriteFile(ok, []byte("x"), 0o644)
	writeCorrals(t, []corralRecord{
		{ID: "c1", State: stDone, Items: []corralItem{{To: ok}}},
		{ID: "c2", State: stCopying, Items: []corralItem{{To: filepath.Join(d, "nope")}}},
	})
	if err := doctor(nil); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(corralsPath(), []byte("junk"), 0o644)
	if err := doctor(nil); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatal("a damaged corrals.json must be reported")
	}
}
