//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-MOVE-25: a crash during undo never loses the full copy.

// undoEnv moves a registered fake app (InstallLocation rewritten) and returns the env and the hash of the app.
func undoEnv(t *testing.T, same bool) (*e2eEnv, string) {
	t.Helper()
	e := newE2E(t)
	e.register()
	t.Parallel() // after register: its key name comes from the clock, so two at once can collide
	h := e2eHash(t, e.src)
	env := []string{"CLEANVIBE_FORCE_COPY=1"}
	if same {
		env = nil
	}
	if out, code := e.run(env, "move", "--update-registry", e.src, e.dst); code != 0 {
		t.Fatalf("setup move failed: %s", out)
	}
	return e, h
}

func (e *e2eEnv) lastRecord() record {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.local, "cleanvibe", "moves.json"))
	if err != nil {
		e.t.Fatal(err)
	}
	var rs []record
	if err := json.Unmarshal(b, &rs); err != nil || len(rs) == 0 {
		e.t.Fatal(err, len(rs))
	}
	return rs[len(rs)-1]
}

// wantDone checks: junction, unchanged target, record done, registry on the target.
func (e *e2eEnv) wantDone(h string) {
	e.t.Helper()
	if !junctionTo(e.src, safefs.Long(e.dst)) || e2eHash(e.t, e.dst) != h {
		e.t.Fatal("no junction to an unchanged target")
	}
	if r := e.lastRecord(); r.status() != stDone {
		e.t.Fatalf("record is %s, want done", r.status())
	}
	if got := e.installLoc(); !strings.EqualFold(got, safefs.Long(e.dst)) {
		e.t.Fatalf("InstallLocation %q, want the target", got)
	}
}

// wantUndone checks: full plain folder at the source, no target, record undone, registry restored.
func (e *e2eEnv) wantUndone(h string) {
	e.t.Helper()
	if !e2eIsPlainDir(e.src) || e2eHash(e.t, e.src) != h || exists(e.dst) {
		e.t.Fatal("source is not the full copy, or the target is left")
	}
	if r := e.lastRecord(); r.status() != stUndone {
		e.t.Fatalf("record is %s, want undone", r.status())
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.src) {
		e.t.Fatalf("InstallLocation %q, want the source", got)
	}
}

// childOf returns a handle to the first child process of pid, 0 when there is none.
func childOf(t *testing.T, pid int) windows.Handle {
	t.Helper()
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(s)
	pe := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(s, &pe); err == nil; err = windows.Process32Next(s, &pe) {
		if int(pe.ParentProcessID) == pid && strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), "robocopy.exe") {
			h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pe.ProcessID)
			if err != nil {
				t.Fatal(err)
			}
			return h
		}
	}
	return 0
}

// Main regression test (audit M3): stop the undo while robocopy writes the last file back. It uses no
// crash hook and no new name, so it also runs on the old code. There --keep-c deletes the full copy.
// "power loss" stops cleanvibe and robocopy. "kill" stops cleanvibe only, robocopy must end with it.
func TestMove_E2E_UndoKilledInCopyKeepsFullCopy(t *testing.T) {
	for _, mode := range []string{"power loss", "kill"} {
		t.Run(mode, func(t *testing.T) { undoKilledInCopy(t, mode == "power loss") })
	}
}

func undoKilledInCopy(t *testing.T, both bool) {
	e := newE2E(t)
	e.register()
	big := filepath.Join(e.src, "nested", "zz.bin") // the last file, so no file is missing in the partial copy
	if err := os.WriteFile(big, bytes.Repeat([]byte("cleanvibe"), 30<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(e.src, "nested", "more"))
	h := e2eHash(t, e.src)
	if out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "move", "--update-registry", e.src, e.dst); code != 0 {
		t.Fatal(out)
	}
	back := filepath.Join(e.src, "nested", "zz.bin")
	c := e.startBin(nil, "undo", e.src)
	for end := time.Now().Add(30 * time.Second); isJunction(e.src) || !exists(back); {
		if time.Now().After(end) {
			t.Fatal("the copy back did not start: ", e.states())
		}
		time.Sleep(time.Millisecond)
	}
	var robo windows.Handle
	if both {
		robo = childOf(t, c.cmd.Process.Pid)
	}
	c.stop()
	if robo != 0 {
		windows.TerminateProcess(robo, 1)
		windows.CloseHandle(robo)
	}
	time.Sleep(300 * time.Millisecond)
	if !exists(e.dst) || e2eHash(t, e.src) == h {
		t.Fatal("the copy back ended although cleanvibe was stopped")
	}
	st1, _ := os.ReadFile(back)
	time.Sleep(300 * time.Millisecond)
	st2, _ := os.ReadFile(back)
	if !bytes.Equal(st1, st2) {
		t.Error("robocopy goes on after cleanvibe was killed")
	}

	out, code := e.run(nil, "doctor", "--resolve", e.src, "--keep-c", "--yes")
	if code == 0 || !exists(e.dst) || e2eHash(t, e.dst) != h {
		t.Fatalf("doctor --keep-c deleted the only full copy (code %d): %s", code, out)
	}
	if out, _ := e.run(nil, "doctor"); !strings.Contains(out, dgUnfinished) || strings.Contains(out, dgClobbered) {
		t.Fatalf("doctor: %s", out)
	}
	if out, code := e.run(nil, "undo"); code != 0 {
		t.Fatal(out)
	}
	e.wantDone(h)
	if out, code := e.run(nil, "undo", e.src); code != 0 {
		t.Fatalf("second undo: %s", out)
	}
	e.wantUndone(h)
}

// AC1-AC3: crash at each step of the undo, then recover with "undo" (no path).
func TestMove_E2E_UndoCrashRecovery(t *testing.T) {
	partial := func(t *testing.T, e *e2eEnv) { // the copy back stopped: one file is missing, one is half-written
		os.Remove(filepath.Join(e.src, "data.txt"))
		half := make([]byte, 15000) // full size, zeros at the end, new time: what a killed robocopy leaves
		copy(half, bytes.Repeat([]byte{7, 8, 9}, 1000))
		e2eWrite(t, filepath.Join(e.src, "nested", "more", "x.bin"), string(half))
	}
	dstPartial := func(t *testing.T, e *e2eEnv) { os.Remove(filepath.Join(e.dst, "data.txt")) }
	for _, c := range []struct {
		step   string
		same   bool
		tamper func(*testing.T, *e2eEnv)
		undone bool // recovery ends with undone, else with done
	}{
		{step: "before-undoing"},
		{step: "after-undoing"},
		{step: "undo-unlinked"},
		{step: "undo-copied"},
		{step: "undo-copied", tamper: partial},
		{step: "before-restored", tamper: partial},
		{step: "after-restored", undone: true},
		{step: "after-restored", tamper: dstPartial, undone: true},
		{step: "undo-moved", undone: true},
		{step: "before-undone", undone: true},
		{step: "after-undone", undone: true},
		{step: "after-undoing", same: true},
		{step: "undo-unlinked", same: true},
		{step: "undo-moved", same: true, undone: true},
		{step: "before-undone", same: true, undone: true},
	} {
		t.Run(fmt.Sprintf("same=%v/%s/tamper=%v", c.same, c.step, c.tamper != nil), func(t *testing.T) {
			e, h := undoEnv(t, c.same)
			if out, code := e.run([]string{"CLEANVIBE_CRASH_AT=" + c.step}, "undo", e.src); code != 3 {
				t.Fatalf("crash hook did not fire (code %d): %s", code, out)
			}
			if c.tamper != nil {
				c.tamper(t, e)
			}
			if final := c.step == "before-undoing" || c.step == "after-undone"; !final {
				out, _ := e.run(nil, "doctor")
				if !strings.Contains(out, dgUnfinished) || strings.Contains(out, dgClobbered) {
					t.Fatalf("doctor: %s", out)
				}
			}
			if out, code := e.run(nil, "undo"); code != 0 {
				t.Fatalf("recovery failed (%d): %s", code, out)
			}
			if c.undone {
				e.wantUndone(h)
				return
			}
			e.wantDone(h)
			if out, code := e.run(nil, "undo", e.src); code != 0 {
				t.Fatalf("undo after recovery: %s", out)
			}
			e.wantUndone(h)
		})
	}
}

// AC1: a crash in the recovery itself (junction made, "done" not saved) is repaired by the next run.
func TestMove_E2E_UndoCrashInRecovery(t *testing.T) {
	e, h := undoEnv(t, false)
	for _, c := range [][]string{{"undo-copied", "undo", e.src}, {"before-done", "undo"}} {
		if out, code := e.run([]string{"CLEANVIBE_CRASH_AT=" + c[0]}, c[1:]...); code != 3 {
			t.Fatalf("%v: code %d: %s", c, code, out)
		}
	}
	if out, code := e.run(nil, "undo"); code != 0 {
		t.Fatal(out)
	}
	e.wantDone(h)
}

// undoRecord saves a record of a crashed undo. Both folders hold the full app.
func undoRecord(t *testing.T, step string, same bool) (src, dst string) {
	t.Helper()
	isolate(t)
	_, src, dst = plan(t)
	mkApp(t, dst)
	r := rec(src, dst, stLinked, same)
	r.Undo = step
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	return
}

// AC4: when the disk does not match the step, recovery deletes nothing, the record stays open and a hint prints.
func TestMove_UndoRecovery_AC4_MismatchDeletesNothing(t *testing.T) {
	newer := time.Now().Add(time.Hour)
	for _, c := range []struct {
		name, step string
		same       bool
		change     func(src, dst string)
		want       string
	}{
		{"extra file in partial source", undoUndoing, false, func(s, d string) { os.WriteFile(filepath.Join(s, "new.txt"), []byte("mine"), 0o644) }, "new.txt"},
		{"changed file in partial source", undoUndoing, false, func(s, d string) { os.WriteFile(filepath.Join(s, "sub", "a.txt"), []byte("mine!"), 0o644) }, "a.txt"},
		{"longer file in partial source", undoUndoing, false, func(s, d string) { os.WriteFile(filepath.Join(s, "sub", "a.txt"), []byte("hello more"), 0o644) }, "a.txt"},
		{"target missing", undoUndoing, false, func(s, d string) { os.RemoveAll(d) }, "missing"},
		{"target offline", undoUndoing, false, func(s, d string) { offline(s, d) }, "offline"},
		{"restored, target offline", undoRestored, false, func(s, d string) { offline(s, d) }, "offline"},
		{"source is a link to another place", undoUndoing, false, func(s, d string) {
			os.Rename(s, s+"-other")
			makeJunction(s, s+"-other")
		}, "a link"},
		{"source is a file", undoUndoing, false, func(s, d string) { os.RemoveAll(s); os.WriteFile(s, []byte("x"), 0o644) }, "do not match"},
		{"same drive, both present", undoUndoing, true, func(s, d string) {}, "do not match"},
		{"same drive, both missing", undoUndoing, true, func(s, d string) { os.RemoveAll(s); os.RemoveAll(d) }, "do not match"},
		{"restored, source missing", undoRestored, false, func(s, d string) { os.RemoveAll(s) }, "do not match"},
		{"restored, source empty", undoRestored, false, func(s, d string) { os.RemoveAll(s); os.Mkdir(s, 0o755) }, "no match"},
		{"restored, both empty or missing", undoRestored, false, func(s, d string) { os.RemoveAll(s); os.Mkdir(s, 0o755); os.RemoveAll(d) }, "empty folder"},
		{"restored, file missing in source", undoRestored, false, func(s, d string) { os.Remove(filepath.Join(s, "sub", "a.txt")) }, "a.txt"},
		{"restored, zeros in source after power loss", undoRestored, false, func(s, d string) {
			p := filepath.Join(s, "sub", "a.txt")
			os.WriteFile(p, make([]byte, 5), 0o644)
			os.Chtimes(p, newer, newer)
		}, "a.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst := undoRecord(t, c.step, c.same)
			old := driveOnline
			t.Cleanup(func() { driveOnline = old })
			c.change(src, dst)
			before := treeText(src) + treeText(dst)
			var err error
			out := captureOut(func() { err = undo(nil) })
			if err != nil {
				t.Fatal(err)
			}
			contains(t, out, "could not recover", c.want, "run cleanvibe undo")
			if after := treeText(src) + treeText(dst); after != before {
				t.Fatalf("recovery changed the disk\nbefore:\n%s\nafter:\n%s", before, after)
			}
			if r := onlyRecord(t); r.final() || r.Undo != c.step {
				t.Fatalf("record %+v", r)
			}
			if err := undo([]string{src}); err == nil || !strings.Contains(err.Error(), "unfinished") {
				t.Fatalf("undo of an unfinished record: %v", err)
			}
		})
	}
}

func offline(string, string) { driveOnline = func(string) bool { return false } }

// treeText lists every path under p with its content. It does not follow a junction at p.
func treeText(p string) string {
	if isJunction(p) || !exists(p) {
		return kindOf(p) + "\n"
	}
	var b strings.Builder
	for _, f := range append(listFiles(p), "") {
		c, _ := os.ReadFile(filepath.Join(p, f))
		fmt.Fprintf(&b, "%s %x\n", filepath.Join(p, f), c)
	}
	return b.String()
}

// AC2: the app ran at the source after the crash and changed a file. The newer file wins.
func TestMove_UndoRecovery_AC2_NewerSourceFileStays(t *testing.T) {
	src, dst := undoRecord(t, undoRestored, false)
	os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("changed by the app"), 0o644)
	if err := undo(nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(src, "sub", "a.txt")); string(b) != "changed by the app" || exists(dst) || lastState(t) != stUndone {
		t.Fatalf("content %q, target exists %v, state %s", b, exists(dst), lastState(t))
	}
}

// AC2: recovery does not delete a kept backup, it cannot compare it any more.
func TestMove_UndoRecovery_KeptBackupStays(t *testing.T) {
	src, dst := undoRecord(t, undoRestored, false)
	mkApp(t, src+".cleanvibe-old")
	os.RemoveAll(dst)
	out := captureOut(func() { undo(nil) })
	contains(t, out, "backup "+src+".cleanvibe-old stays")
	if !intact(src) || !intact(src+".cleanvibe-old") || lastState(t) != stUndone {
		t.Fatal("backup or source changed")
	}
}

// AC5: doctor reports a record in a new state as unfinished, --resolve and --purge-old change nothing.
func TestMove_UndoState_AC5_DoctorUnfinished(t *testing.T) {
	for _, step := range []string{undoUndoing, undoRestored} {
		t.Run(step, func(t *testing.T) {
			src, dst := undoRecord(t, step, false)
			mkApp(t, src+".cleanvibe-old")
			var err error
			out := captureOut(func() { err = doctor([]string{"--purge-old", "--yes"}) })
			if err == nil || !strings.Contains(out, dgUnfinished) || !strings.Contains(out, step) || strings.Contains(out, dgClobbered) {
				t.Fatalf("err %v, out %s", err, out)
			}
			for _, mode := range []string{"--keep-c", "--re-move"} {
				err := doctor([]string{"--resolve", src, mode, "--force", "--yes"})
				if err == nil || !strings.Contains(err.Error(), "unfinished") {
					t.Fatalf("%s: %v", mode, err)
				}
			}
			if !intact(src) || !intact(dst) || !intact(src+".cleanvibe-old") || onlyRecord(t).Undo != step {
				t.Fatal("doctor changed something")
			}
		})
	}
}

// A binary that predates the undo field must not delete the target: it sees state "linked" and refuses.
func TestMove_UndoState_OlderBinaryKeepsTarget(t *testing.T) {
	src, dst := undoRecord(t, undoUndoing, false)
	r := onlyRecord(t)
	r.Undo = "" // what the older binary reads
	if r.final() || rollback(&r) == nil || !intact(src) || !intact(dst) {
		t.Fatal("an older binary would delete data")
	}
}

// AC8: the journal cannot be written before the junction is removed: undo stops and changes nothing.
func TestMove_Undo_AC8_JournalWriteFailsChangesNothing(t *testing.T) {
	for _, cross := range []bool{false, true} {
		isolate(t)
		if cross {
			crossVol(t)
		}
		_, src, dst := plan(t)
		if err := move(src, dst); err != nil {
			t.Fatal(err)
		}
		_, restore := fakeReplace(99, windows.ERROR_ACCESS_DENIED)
		err := undo([]string{src})
		restore()
		if err == nil || !strings.Contains(err.Error(), "cannot write journal") {
			t.Fatalf("cross=%v: %v", cross, err)
		}
		if !junctionTo(src, safefs.Long(dst)) || !intact(dst) || lastState(t) != stDone {
			t.Fatal("undo changed something")
		}
	}
}

// The second state cannot be written: the target must stay and the junction comes back.
func TestMove_Undo_RestoredNotSavedKeepsTarget(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	restore := func() {}
	verifyFn = func(a, b string) error { // from here on no journal write succeeds
		_, restore = fakeReplace(99, windows.ERROR_ACCESS_DENIED)
		return nil
	}
	err := undo([]string{src})
	restore()
	if err == nil || !strings.Contains(err.Error(), "cannot write journal") {
		t.Fatal(err)
	}
	if !junctionTo(src, safefs.Long(dst)) || !intact(dst) || onlyRecord(t).Undo != undoUndoing {
		t.Fatalf("record %+v", onlyRecord(t))
	}
	if err := undo(nil); err != nil || lastState(t) != stDone {
		t.Fatalf("recovery: %v, %s", err, lastState(t))
	}
}

// The junction cannot be restored after a failed copy back: the next run repairs it.
func TestMove_Undo_RelinkFailsRecoveryRepairs(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	okJ, okV := mkJunction, verifyFn
	verifyFn = func(a, b string) error { return errors.New("injected") }
	failJunction()
	if err := undo([]string{src}); err == nil || onlyRecord(t).Undo != undoUndoing {
		t.Fatalf("err %v, record %+v", err, onlyRecord(t))
	}
	mkJunction, verifyFn = okJ, okV
	if err := undo(nil); err != nil || !junctionTo(src, safefs.Long(dst)) || !intact(dst) || lastState(t) != stDone {
		t.Fatalf("not repaired: %v, %s", err, lastState(t))
	}
}
