//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"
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
	if got := e.installLoc(); !strings.EqualFold(got, safefs.Long(e.dst)) {
		t.Fatalf("InstallLocation = %q, want %q", got, e.dst)
	}
	if out, code := e.run(nil, "undo", e.src); code != 0 {
		t.Fatal(out)
	}
	if got := e.installLoc(); !strings.EqualFold(got, e.src) {
		t.Fatalf("after undo InstallLocation = %q, want %q", got, e.src)
	}
}

// CV-MOVE-22 AC1: --dry-run before or after the paths prints the plan, exits 0 and changes nothing.
func TestMove_E2E_DryRun(t *testing.T) {
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprintf("flag first=%v", first), func(t *testing.T) {
			e := newE2E(t)
			jp := filepath.Join(e.local, "cleanvibe", "moves.json")
			e2eWrite(t, jp, `[{"src":"C:\\x","dst":"D:\\x","state":"done"}]`)
			jb, _ := os.ReadFile(jp)
			before := e2eHash(t, e.src)
			args := []string{"move", e.src, e.dst, "--dry-run"}
			if first {
				args = []string{"move", "--dry-run", e.src, e.dst}
			}
			out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, args...)
			if code != 0 {
				t.Fatalf("code %d: %s", code, out)
			}
			for _, w := range []string{"space needed:", "hard-link extra:", "blockers: none", "mode: copy", "[2/4] copy", "[4/4]"} {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			if ja, _ := os.ReadFile(jp); string(ja) != string(jb) {
				t.Fatal("journal changed")
			}
			if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before || exists(e.dst) {
				t.Fatal("dry run changed a folder")
			}
		})
	}
}

// CV-MOVE-22 AC6: a running exe or a blocker gives the real refusal, exit 1, nothing changed.
func TestMove_E2E_DryRunRefusals(t *testing.T) {
	for _, c := range []struct{ name, want string }{{"running", "app is running"}, {"blocker", "not safe to move"}} {
		t.Run(c.name, func(t *testing.T) {
			e := newE2E(t)
			if c.name == "running" {
				e2eStartFake(t, e.src)
			} else {
				e2eWrite(t, filepath.Join(e.src, "drv.sys"), "x")
			}
			before := e2eHash(t, e.src)
			out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "move", "--dry-run", e.src, e.dst)
			if code != 1 || !strings.Contains(out, c.want) {
				t.Fatalf("code %d: %s", code, out)
			}
			if e2eHash(t, e.src) != before || exists(e.dst) || len(e.states()) != 0 {
				t.Fatal("dry run changed something")
			}
		})
	}
}

// CV-MOVE-22 AC2: --keep-backup after the paths keeps the backup, as with the flag first.
func TestMove_E2E_KeepBackupLast(t *testing.T) {
	e := newE2E(t)
	out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "move", e.src, e.dst, "--keep-backup")
	if code != 0 || !strings.Contains(out, "backup kept") {
		t.Fatalf("code %d: %s", code, out)
	}
	if !isJunction(e.src) || !e2eIsPlainDir(e.src+".cleanvibe-old") {
		t.Fatal("backup not kept")
	}
}

// CV-MOVE-22 AC3, AC4, AC5: unknown flag and missing target exit 2; after "--" a dash name is a path.
func TestMove_E2E_FlagErrors(t *testing.T) {
	e := newE2E(t)
	for _, args := range [][]string{{e.src, "--unknown"}, {e.src, "-x", e.dst}} {
		out, code := e.run(nil, append([]string{"move"}, args...)...)
		if code != 2 || !strings.Contains(out, "unknown flag") {
			t.Errorf("%v: code %d: %s", args, code, out)
		}
	}
	if out, code := e.run(nil, "move", e.src, "--dry-run"); code != 2 || !strings.Contains(out, "cleanvibe move") {
		t.Errorf("no target: code %d: %s", code, out)
	}
	out, code := e.run(nil, "move", "--", e.src, "-odd-name")
	if code != 1 || strings.Contains(out, "unknown flag") || !strings.Contains(out, "local drive letter") {
		t.Errorf("after --: code %d: %s", code, out)
	}
	if exists(e.dst) || !e2eIsPlainDir(e.src) || len(e.states()) != 0 {
		t.Fatal("a refused command changed something")
	}
}

// clobber moves the app, then acts like an updater: the junction becomes a real folder with the
// same file names and a new data.txt.
func (e *e2eEnv) clobber() {
	e.t.Helper()
	if out, code := e.move(); code != 0 {
		e.t.Fatal(out)
	}
	if err := os.Remove(e.src); err != nil {
		e.t.Fatal(err)
	}
	for _, f := range []string{"fakeapp.exe", `nested\deep.txt`, `nested\more\x.bin`} {
		b, err := os.ReadFile(filepath.Join(e.dst, f))
		if err != nil {
			e.t.Fatal(err)
		}
		e2eWrite(e.t, filepath.Join(e.src, f), string(b))
	}
	e2eWrite(e.t, filepath.Join(e.src, "data.txt"), "updated-data")
}

// CV-MOVE-23 AC2: --re-move --yes leaves a junction to a fresh copy, doctor shows OK.
func TestMove_E2E_ResolveReMove(t *testing.T) {
	e := newE2E(t)
	e.clobber()
	out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "doctor", "--resolve", e.src, "--re-move", "--yes")
	if code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	if !junctionTo(e.src, safefs.Long(e.dst)) || !e2eIsPlainDir(e.dst) || exists(e.dst+staleSuffix) || exists(e.src+".cleanvibe-old") {
		t.Fatalf("bad layout after --re-move: %s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(e.dst, "data.txt")); string(b) != "updated-data" {
		t.Fatalf("target holds %q, want the updated copy", b)
	}
	if st := e.states(); len(st) != 2 || st[0] != stUndone || st[1] != stDone {
		t.Fatalf("journal states = %v, want [undone(retired) done]", st)
	}
	out, code = e.run(nil, "doctor")
	if code != 0 || !strings.Contains(out, "OK  "+safefs.Long(e.src)) {
		t.Fatalf("doctor code %d: %s", code, out)
	}
	if out, _ := e.run(nil, "undo"); !strings.Contains(out, "retired") {
		t.Fatalf("undo list lacks retired: %s", out)
	}
}

// CV-MOVE-23 AC4: the copy fails (no space): the stale copy is back at <dst>, <src> is unchanged, the record stays done.
func TestMove_E2E_ResolveReMoveCopyFails(t *testing.T) {
	e := newE2E(t)
	e.clobber()
	before, dstBefore := e2eHash(t, e.src), e2eHash(t, e.dst)
	out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_FAKE_FREE=1"}, "doctor", "--resolve", e.src, "--re-move", "--yes")
	if code != 1 || !strings.Contains(out, "old record stays done") {
		t.Fatalf("code %d: %s", code, out)
	}
	if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before || e2eHash(t, e.dst) != dstBefore || exists(e.dst+staleSuffix) {
		t.Fatal("folders changed after a failed --re-move")
	}
	if st := e.states(); len(st) != 1 || st[0] != stDone {
		t.Fatalf("journal states = %v, want [done]", st)
	}
	if out, code := e.run(nil, "doctor"); code != 1 || !strings.Contains(out, dgClobbered) {
		t.Fatalf("doctor code %d: %s", code, out)
	}
}
