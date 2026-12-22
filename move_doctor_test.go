//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// doneMoveWithOld is doneMove plus a .cleanvibe-old backup on disk, kept on purpose or not.
func doneMoveWithOld(t *testing.T, keep bool) (src, old string) {
	t.Helper()
	src, _ = doneMove(t)
	old = src + ".cleanvibe-old"
	mkApp(t, old)
	rs, _ := parseJournal(journalPath())
	rs[0].Old, rs[0].KeepBackup = old, keep
	b, _ := json.Marshal(rs)
	os.WriteFile(journalPath(), b, 0o644)
	return
}

// K7 (positive): a backup kept with move --keep-backup is KEPT_BACKUP, record still OK, exit 0.
func TestMove_Doctor_KeepBackup_KeptIsNotAProblem(t *testing.T) {
	_, old := doneMoveWithOld(t, true)
	var err error
	out := captureOut(func() { err = doctor(nil) })
	if err != nil {
		t.Fatalf("kept backup made doctor fail: %v\n%s", err, out)
	}
	contains(t, out, "KEPT_BACKUP", old, "doctor --purge-old --yes", "OK  ")
	if strings.Contains(out, "LEFTOVER_OLD") || !exists(old) {
		t.Fatalf("kept backup reported as leftover or removed:\n%s", out)
	}
}

// K7 (negative): a backup without keepBackup stays LEFTOVER_OLD and fails.
func TestMove_Doctor_KeepBackup_UnexpectedLeftoverFails(t *testing.T) {
	doneMoveWithOld(t, false)
	var err error
	out := captureOut(func() { err = doctor(nil) })
	if err == nil {
		t.Fatalf("unexpected leftover must fail:\n%s", out)
	}
	contains(t, out, "LEFTOVER_OLD")
	if strings.Contains(out, "KEPT_BACKUP") {
		t.Fatalf("leftover reported as kept:\n%s", out)
	}
}

// K7: --purge-old --yes still removes a kept backup.
func TestMove_Doctor_KeepBackup_PurgeRemovesKept(t *testing.T) {
	_, old := doneMoveWithOld(t, true)
	var err error
	out := captureOut(func() { err = doctor([]string{"--purge-old", "--yes"}) })
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if exists(old) {
		t.Fatal("kept backup not removed by --purge-old --yes")
	}
	contains(t, out, "removed", old)
}

// Audit M1: when the target copy is gone, the backup is the last copy. --purge-old --yes must keep it.
func TestMove_Doctor_PurgeKeepsBackupOfBrokenMove(t *testing.T) {
	for _, keep := range []bool{true, false} {
		src, old := doneMoveWithOld(t, keep)
		tgt, _ := readJunction(src)
		os.RemoveAll(tgt) // DANGLING_JUNCTION
		var err error
		out := captureOut(func() { err = doctor([]string{"--purge-old", "--yes"}) })
		if err == nil || !exists(old) {
			t.Fatalf("keep=%v: last copy removed or no error (%v):\n%s", keep, err, out)
		}
		contains(t, out, "DANGLING_JUNCTION", "only good copy")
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

// CV-MOVE-23 tests: doctor --resolve for CLOBBERED_BY_UPDATER.

// clobbered builds a done same-volume move whose junction an updater replaced with a real folder
// that holds the same files as the target.
func clobbered(t *testing.T) (src, dst string) {
	t.Helper()
	src, dst = doneMove(t)
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	mkApp(t, src)
	return
}

func onlyRecord(t *testing.T) record {
	t.Helper()
	rs, err := parseJournal(journalPath())
	if err != nil || len(rs) != 1 {
		t.Fatalf("journal: %v, %d records", err, len(rs))
	}
	return rs[0]
}

func TestMove_Resolve_AC1_KeepCPlanThenYes(t *testing.T) {
	src, dst := clobbered(t)
	var err error
	out := captureOut(func() { err = doctor([]string{"--resolve", src, "--keep-c"}) })
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "plan:", "remove "+dst, "nothing was changed")
	if !exists(dst) || onlyRecord(t).State != stDone {
		t.Fatal("plan without --yes changed something")
	}
	if err := doctor([]string{"--resolve", src, "--keep-c", "--yes"}); err != nil {
		t.Fatal(err)
	}
	r := onlyRecord(t)
	if exists(dst) || !e2eIsPlainDir(src) || r.status() != stRetired || r.Retired != "clobbered-kept-c" {
		t.Fatalf("dst exists %v, record %+v", exists(dst), r)
	}
	// stored as undone: final for this and for older binaries, nothing for undo or doctor to act on
	if r.State != stUndone || !r.final() || len(diagnose(r)) != 0 {
		t.Fatalf("record %+v", r)
	}
	if err := doctor(nil); err != nil {
		t.Fatal("doctor after --keep-c:", err)
	}
	if out := captureOut(func() { undo(nil) }); !strings.Contains(out, "retired") {
		t.Fatalf("undo list: %s", out)
	}
	if undo([]string{src}) == nil {
		t.Fatal("undo acted on a retired record")
	}
}

func TestMove_Resolve_AC3_UniqueFilesRefused(t *testing.T) {
	src, dst := clobbered(t)
	for _, f := range []string{`mods\my.dll`, `logs\x.txt`, `Cache\y.bin`, `a\Temp\z`, `crashpad\d.dmp`, `run.LOG`} {
		p := filepath.Join(dst, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(dst, "SUB", "A.TXT"), []byte("x"), 0o644) // same name in another case: not unique
	for _, yes := range []bool{false, true} {
		args := []string{"--resolve", src, "--keep-c"}
		if yes {
			args = append(args, "--yes")
		}
		err := doctor(args)
		if err == nil {
			t.Fatal("refusal expected")
		}
		// "1 file(s)": the cache, logs, temp, crashpad, *.log and other-case names are not counted
		contains(t, err.Error(), `1 file(s) exist only in`, `mods\my.dll`, "--force")
		if !exists(filepath.Join(dst, "mods", "my.dll")) || onlyRecord(t).State != stDone {
			t.Fatal("refusal changed something")
		}
	}
	if err := doctor([]string{"--resolve", src, "--keep-c", "--force", "--yes"}); err != nil || exists(dst) {
		t.Fatalf("--force: %v, dst exists %v", err, exists(dst))
	}
}

func TestMove_Resolve_AC3_ListsAtMost20(t *testing.T) {
	src, dst := clobbered(t)
	for i := 0; i < 25; i++ {
		os.WriteFile(filepath.Join(dst, fmt.Sprintf("u%02d.dat", i)), []byte("x"), 0o644)
	}
	err := doctor([]string{"--resolve", src, "--re-move"})
	if err == nil {
		t.Fatal("refusal expected")
	}
	contains(t, err.Error(), "25 file(s)", "u19.dat", "... and 5 more")
	if strings.Contains(err.Error(), "u20.dat") {
		t.Fatal("more than 20 listed")
	}
}

func TestMove_Resolve_AC5_OtherDiagnosisRefused(t *testing.T) {
	src, dst := doneMove(t)
	err := doctor([]string{"--resolve", src, "--keep-c", "--yes"})
	if err == nil || !strings.Contains(err.Error(), "diagnosis is OK") {
		t.Fatal(err)
	}
	os.RemoveAll(dst) // now DANGLING_JUNCTION
	err = doctor([]string{"--resolve", src, "--re-move", "--yes"})
	if err == nil || !strings.Contains(err.Error(), "diagnosis is "+dgDangling) {
		t.Fatal(err)
	}
	if r := onlyRecord(t); r.State != stDone || !isJunction(src) {
		t.Fatal("refusal changed something")
	}
	if err := doctor([]string{"--resolve", src + "x", "--keep-c"}); err == nil || !strings.Contains(err.Error(), "no finished move") {
		t.Fatal(err)
	}
}

func TestMove_Resolve_FlagErrors(t *testing.T) {
	src, _ := clobbered(t)
	for _, a := range [][]string{
		{"--resolve", src},                          // no mode
		{"--resolve", src, "--keep-c", "--re-move"}, // both modes
		{"--resolve"},                               // no path
		{"--keep-c"}, {"--force"},                   // mode without --resolve
		{"--resolve", src, "--keep-c", "--purge-old"}, // mixed
	} {
		if err := doctor(a); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", a, err)
		}
	}
}

func TestMove_Resolve_ReMoveRefusesExistingStale(t *testing.T) {
	src, dst := clobbered(t)
	os.MkdirAll(dst+staleSuffix, 0o755)
	if err := doctor([]string{"--resolve", src, "--re-move", "--yes"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatal(err)
	}
	if !exists(dst) || onlyRecord(t).State != stDone {
		t.Fatal("refusal changed something")
	}
}

// CV-MOVE-25 AC6: a done record of an undo that crashed in an older version. The partial source has the same names.
func TestMove_Resolve_25AC6_BetterTargetFileRefused(t *testing.T) {
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC) // the file times of mkApp
	for _, c := range []struct {
		name, content string
		at            time.Time
		want          bool // refused
	}{
		{"shorter, same time", "he", ts, true},
		{"shorter, source older", "he", ts.Add(-time.Hour), true},
		{"same size, source older", "world", ts.Add(-time.Hour), true},
		{"half-written, source newer", "he\x00\x00\x00", ts.Add(time.Hour), true},
		{"updated, source newer", "updated", ts.Add(time.Hour), false},    // AC7
		{"same content, source newer", "hello", ts.Add(time.Hour), false}, // AC7
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst := clobbered(t)
			p := filepath.Join(src, "sub", "a.txt")
			os.WriteFile(p, []byte(c.content), 0o644)
			os.Chtimes(p, c.at, c.at)
			err := doctor([]string{"--resolve", src, "--keep-c", "--yes"})
			if !c.want {
				if err != nil || exists(dst) || onlyRecord(t).Retired == "" {
					t.Fatalf("a real updater case is refused: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("refusal expected")
			}
			contains(t, err.Error(), `sub\a.txt`, "--force", "nothing was changed")
			if b, _ := os.ReadFile(p); string(b) != c.content || !intact(dst) || onlyRecord(t).State != stDone {
				t.Fatal("refusal changed something")
			}
			if err := doctor([]string{"--resolve", src, "--keep-c", "--force", "--yes"}); err != nil || exists(dst) {
				t.Fatalf("--force: %v", err)
			}
		})
	}
}
