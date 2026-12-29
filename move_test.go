//go:build windows

package main

// Shared helpers for the move tests (CV-MOVE-T1..T8). Test names: TestMove_T<n>_<P|N><k>_<Name> (CV-QA-7).

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// isolate points the journal at a temp file, the uninstall roots at a temp HKCU key,
// and restores every test hook when the test ends.
func isolate(t *testing.T) (uninstallPath string) {
	t.Helper()
	jp := filepath.Join(t.TempDir(), "moves.json")
	oU, oK := updateRegistry, keepBackup
	keepBackup = false
	updateRegistry = true // legacy tests cover the opt-in rewrite; CV-MOVE-9 tests set false
	oJ, oR, oS, oM, oRm, oD, oV, oH, oF := safefs.Opts.JournalPath, uninstallRoots, sameVolume, mkJunction, removeAllFn, driveType, verifyFn, startHook, safefs.Opts.FreeBytes
	safefs.Opts.JournalPath = func() string { return jp }
	base := `Software\CleanVibeTest-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	uninstallPath = base + `\Uninstall`
	uninstallRoots = []uninstallRoot{{"HKCU", registry.CURRENT_USER, uninstallPath}}
	if _, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallPath, registry.ALL_ACCESS); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		updateRegistry, keepBackup = oU, oK
		safefs.Opts.JournalPath, uninstallRoots, sameVolume, mkJunction, removeAllFn, driveType, verifyFn, startHook, safefs.Opts.FreeBytes = oJ, oR, oS, oM, oRm, oD, oV, oH, oF
		registry.DeleteKey(registry.CURRENT_USER, uninstallPath+`\App`)
		registry.DeleteKey(registry.CURRENT_USER, uninstallPath)
		registry.DeleteKey(registry.CURRENT_USER, base)
	})
	return
}

func crossVol(t *testing.T) { sameVolume = func(a, b string) bool { return false } }

func fakeFree(t *testing.T, n int64) {
	safefs.Opts.FreeBytes = func(string) (int64, error) { return n, nil }
}

func failJunction() {
	mkJunction = func(l, tg string) error { return errors.New("injected junction failure") }
}

func mkApp(t *testing.T, dir string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755)
	os.MkdirAll(filepath.Join(dir, "empty"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "deep", "b.bin"), make([]byte, 5000), 0o644)
	// fixed file times, so two fixtures never differ by a second boundary (verify compares times)
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(filepath.Join(dir, "sub", "a.txt"), ts, ts)
	os.Chtimes(filepath.Join(dir, "sub", "deep", "b.bin"), ts, ts)
}

func sameTree(t *testing.T, a, b string) {
	t.Helper()
	x, err1 := listTree(a)
	y, err2 := listTree(b)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if d := diffTrees(x, y); len(d) > 0 {
		t.Fatalf("trees differ: %v", d)
	}
}

func readJournal(t *testing.T) []record {
	t.Helper()
	rs, err := loadJournal()
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func lastState(t *testing.T) string {
	t.Helper()
	rs := readJournal(t)
	if len(rs) == 0 {
		t.Fatal("journal is empty")
	}
	return rs[len(rs)-1].State
}

func registerApp(t *testing.T, uninstallPath, loc string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallPath+`\App`, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	k.SetStringValue("InstallLocation", loc)
	k.Close()
}

func installLoc(t *testing.T, uninstallPath string) string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallPath+`\App`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("InstallLocation")
	return v
}

// captureOut returns what f printed to stdout.
func captureOut(f func()) string {
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	f()
	os.Stdout = old
	w.Close()
	return <-done
}

// lockOpen holds a file open (no delete sharing) so renaming its folder fails.
func lockOpen(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
}

// startPing runs a copy of ping.exe from dir (a long-lived process under dir).
func startPing(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "System32", "ping.exe"))
	if err != nil {
		t.Skip("ping.exe not available:", err)
	}
	os.MkdirAll(dir, 0o755)
	exe := filepath.Join(dir, "ping.exe")
	if err := os.WriteFile(exe, b, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-n", "60", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

func setAttr(t *testing.T, p string, a uint32) {
	t.Helper()
	pp, _ := windows.UTF16PtrFromString(p)
	if err := windows.SetFileAttributes(pp, a); err != nil {
		t.Fatal(err)
	}
}

func getAttr(p string) uint32 {
	pp, _ := windows.UTF16PtrFromString(p)
	a, _ := windows.GetFileAttributes(pp)
	return a
}

// intact reports whether the sample app is present at dir as a real folder.
func intact(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "sub", "a.txt"))
	return err == nil && string(b) == "hello" && exists(filepath.Join(dir, "empty")) && !isJunction(dir)
}

func contains(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, x := range subs {
		if !strings.Contains(s, x) {
			t.Fatalf("%q does not contain %q", s, x)
		}
	}
}

// plan makes a temp root with the sample app at root\app; the target is root\moved\app.
func plan(t *testing.T) (root, src, dst string) {
	t.Helper()
	root = t.TempDir()
	src, dst = filepath.Join(root, "app"), filepath.Join(root, "moved", "app")
	mkApp(t, src)
	return
}

// CV-GO-3: when the junction fails and the old folder cannot be restored, the copy must stay.
// CV-QA-7: was TestMove_JunctionFailRollbackFailKeepsCopy.
func TestMove_JunctionFailRollbackFailKeepsCopy(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	root := t.TempDir()
	src, dst := filepath.Join(root, "App"), filepath.Join(root, "moved", "App")
	mkApp(t, src)
	mkJunction = func(l, tg string) error {
		os.RemoveAll(l + ".cleanvibe-old") // the old folder vanishes, so the rename back must fail
		return errors.New("injected junction failure")
	}
	err := moveCtx(context.Background(), src, dst)
	if err == nil || !strings.Contains(err.Error(), "rollback failed") {
		t.Fatalf("want rollback error, got %v", err)
	}
	if !exists(filepath.Join(dst, "sub", "a.txt")) {
		t.Fatal("the only copy was deleted")
	}
	if lastState(t) == stRolledBack {
		t.Fatal("state must not be rolled_back")
	}
}

// CV-MOVE-9 AC1: default move leaves InstallLocation alone and journals the entry.
// CV-QA-7: was TestMove9_DefaultKeepsRegistry.
func TestMove_9_DefaultKeepsRegistry(t *testing.T) {
	up := isolate(t)
	updateRegistry = false
	crossVol(t)
	_, src, dst := plan(t)
	registerApp(t, up, src)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != src {
		t.Fatalf("InstallLocation changed to %q", installLoc(t, up))
	}
	rs := readJournal(t)
	if len(rs) != 1 || rs[0].State != stDone || len(rs[0].Reg) != 1 || rs[0].Reg[0].Value != src {
		t.Fatalf("journal = %+v", rs)
	}
	if err := undo([]string{src}); err != nil || installLoc(t, up) != src {
		t.Fatalf("undo: %v, loc %q", err, installLoc(t, up))
	}
}

// CV-MOVE-9 AC2 (positive) and AC3 (negative: write fails, move still completes with a warning).
// CV-QA-7: was TestMove9_UpdateRegistryOptIn.
func TestMove_9_UpdateRegistryOptIn(t *testing.T) {
	up := isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	registerApp(t, up, src)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != safefs.Long(dst) {
		t.Fatalf("InstallLocation = %q, want %q", installLoc(t, up), safefs.Long(dst))
	}
	if rs := readJournal(t); rs[0].Reg[0].Value != src {
		t.Fatalf("old value not journaled: %+v", rs[0].Reg)
	}
}

// CV-QA-7: was TestMove9_UpdateRegistryReadOnlyWarns.
func TestMove_9_UpdateRegistryReadOnlyWarns(t *testing.T) {
	up := isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	registerApp(t, up, src)
	o := setInstallLocation
	setInstallLocation = func(regChange, string) error { return errors.New("access denied") }
	t.Cleanup(func() { setInstallLocation = o })
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil || lastState(t) != stDone || !isJunction(src) {
		t.Fatalf("move did not complete: %v", err)
	}
	contains(t, out, "warning: could not update registry")
	if installLoc(t, up) != src {
		t.Fatal("registry changed despite failure")
	}
}

// CV-MOVE-9 AC4: a record from the old version (value rewritten to dst) still undoes.
// CV-QA-7: was TestMove9_OldRecordUndoRestores.
func TestMove_9_OldRecordUndoRestores(t *testing.T) {
	up := isolate(t)
	updateRegistry = false // the new default must not stop undo of old records
	crossVol(t)
	_, src, dst := plan(t)
	os.RemoveAll(src)
	mkApp(t, dst)
	makeJunction(src, dst)
	registerApp(t, up, dst) // what the old version left behind
	r := rec(src, dst, stDone, false)
	r.Reg = []regChange{{"HKCU", up + `\App`, src}}
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if installLoc(t, up) != src {
		t.Fatalf("not restored: %q", installLoc(t, up))
	}
}

// Negative for AC4: a value the user changed after the move is not overwritten.
// CV-QA-7: was TestMove9_UndoKeepsForeignValue.
func TestMove_9_UndoKeepsForeignValue(t *testing.T) {
	up := isolate(t)
	registerApp(t, up, `E:\user\other`)
	r := &record{Dst: `D:\dst`, Reg: []regChange{{"HKCU", up + `\App`, `C:\src`}}}
	regRestore(r)
	if installLoc(t, up) != `E:\user\other` {
		t.Fatal("foreign value overwritten")
	}
}

// CV-MOVE-22: move flags in any position, "--" ends them, unknown "-" arguments are refused.
func TestMove_DryRun_ParseArgs(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want moveArgs
		err  bool
	}{
		{"pos/flag first", []string{"--dry-run", "a", "b"}, moveArgs{dryRun: true, pos: []string{"a", "b"}}, false},
		{"pos/flag last (AC1)", []string{"a", "b", "--dry-run"}, moveArgs{dryRun: true, pos: []string{"a", "b"}}, false},
		{"pos/keep-backup last (AC2)", []string{"a", "b", "--keep-backup"}, moveArgs{keepBackup: true, pos: []string{"a", "b"}}, false},
		{"pos/all flags mixed", []string{"--force", "a", "--update-registry", "b", "--keep-backup"},
			moveArgs{force: true, keepBackup: true, updateRegistry: true, pos: []string{"a", "b"}}, false},
		{"neg/unknown long flag (AC3)", []string{"a", "--unknown"}, moveArgs{}, true},
		{"neg/unknown short flag (AC3)", []string{"a", "-x", "b"}, moveArgs{}, true},
		{"neg/bare dash", []string{"a", "-", "b"}, moveArgs{}, true},
		{"neg/no target (AC4)", []string{"a", "--dry-run"}, moveArgs{dryRun: true, pos: []string{"a"}}, false},
		{"pos/after -- is a path (AC5)", []string{"--", "a", "-odd-name"}, moveArgs{pos: []string{"a", "-odd-name"}}, false},
		{"pos/flag after -- is a path", []string{"--dry-run", "--", "a", "--force"}, moveArgs{dryRun: true, pos: []string{"a", "--force"}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseMoveArgs(c.args)
			if c.err {
				if err == nil || !strings.Contains(err.Error(), "unknown flag") {
					t.Fatalf("want unknown flag error, got %v", err)
				}
				return
			}
			if err != nil || got.dryRun != c.want.dryRun || got.force != c.want.force || got.keepBackup != c.want.keepBackup ||
				got.updateRegistry != c.want.updateRegistry || strings.Join(got.pos, "|") != strings.Join(c.want.pos, "|") {
				t.Fatalf("got %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

// dryRunUnchanged runs moveDryRun and checks that the folders and the journal did not change.
func dryRunUnchanged(t *testing.T, src, dst string) (string, error) {
	t.Helper()
	jb, _ := os.ReadFile(journalPath())
	var err error
	out := captureOut(func() { err = moveDryRun(src, dst) })
	if ja, _ := os.ReadFile(journalPath()); string(ja) != string(jb) {
		t.Fatalf("journal changed:\n%s\n->\n%s", jb, ja)
	}
	if !intact(src) || exists(dst) || exists(src+probeSuffix) || exists(src+".cleanvibe-old") {
		t.Fatal("dry run changed a folder")
	}
	return out, err
}

// AC1 (unit): copy path prints space, hard-link extra, blockers, mode and the four steps.
func TestMove_DryRun_P1_CopyPlanChangesNothing(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	out, err := dryRunUnchanged(t, src, dst)
	if err != nil {
		t.Fatal(err)
	}
	src, dst = safefs.Long(src), safefs.Long(dst) // the plan prints the long form
	contains(t, out, "dry run", "space needed:", "hard-link extra:", "blockers: none", "lock holders: none",
		"mode: copy", "[1/4]", "[2/4] copy "+src+" -> "+dst, "[3/4]", "[4/4]", "remove "+src+".cleanvibe-old")
}

// AC1 (unit): same drive prints the rename plan.
func TestMove_DryRun_P2_SameDrivePlan(t *testing.T) {
	isolate(t)
	fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	out, err := dryRunUnchanged(t, src, dst)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "mode: rename", "2. rename "+safefs.Long(src)+" -> "+safefs.Long(dst), "3. junction")
}

// Unfinished records: a warning, and no recovery (the record keeps its state).
func TestMove_DryRun_P3_UnfinishedRecordWarnsOnly(t *testing.T) {
	isolate(t)
	fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	other := filepath.Join(t.TempDir(), "other")
	rec(other, other+"-dst", stCopying, false).save()
	out, err := dryRunUnchanged(t, src, dst)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "unfinished move records exist, a real run would recover them first")
	if lastState(t) != stCopying {
		t.Fatal("record was recovered")
	}
}

// AC6 (unit): a blocker gives the same refusal as a real run.
func TestMove_DryRun_N1_BlockerRefused(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := os.WriteFile(filepath.Join(src, "drv.sys"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := dryRunUnchanged(t, src, dst)
	if err == nil || !strings.Contains(err.Error(), "not safe to move") {
		t.Fatalf("got %v", err)
	}
}

// AC7: a held file: lock holders are printed and the folder is not renamed.
func TestMove_DryRun_P4_LockHoldersNoRename(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	calls := fakeRM(t, []rmHolder{{4242, "Helper App", "HelperSvc"}}, nil)
	_, src, dst := plan(t)
	if err := os.WriteFile(filepath.Join(src, "a.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	out, err := dryRunUnchanged(t, src, dst)
	if err != nil || *calls != 1 {
		t.Fatalf("err %v, calls %d", err, *calls)
	}
	contains(t, out, "in use", "[4242] Helper App (HelperSvc)")
}
