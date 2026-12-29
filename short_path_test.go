//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-CI-7: a path in its 8.3 form names the same folder as its long form. The folders here have long names,
// so the tests also use short paths when TEMP is a long path. Without 8.3 names on the volume short8 skips.

// longApp makes a sample app in a folder with a long name and gives its long path.
func longApp(t *testing.T) (src, dst string) {
	t.Helper()
	root := safefs.Long(t.TempDir())
	src, dst = filepath.Join(root, "application folder"), filepath.Join(root, "moved", "application folder")
	mkApp(t, src)
	return
}

func TestMove_ShortPath_Undo(t *testing.T) { // AC1
	for _, cross := range []bool{false, true} {
		isolate(t)
		if cross {
			crossVol(t)
		}
		src, dst := longApp(t)
		if err := move(src, dst); err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(filepath.Dir(src), "application other")
		mkApp(t, other)
		if err := undo([]string{short8(t, other)}); err == nil || !strings.Contains(err.Error(), "no finished move recorded") {
			t.Fatalf("cross=%v: undo of another folder: %v", cross, err)
		}
		if err := undo([]string{short8(t, dst)}); err == nil || !strings.Contains(err.Error(), "no finished move recorded") {
			t.Fatalf("cross=%v: undo of the target: %v", cross, err)
		}
		if err := undo([]string{short8(t, src)}); err != nil { // the parent and the last part are short
			t.Fatalf("cross=%v: %v", cross, err)
		}
		if isJunction(src) || !intact(src) || exists(dst) || lastState(t) != stUndone {
			t.Fatalf("cross=%v: not restored", cross)
		}
	}
}

func TestMove_ShortPath_E2E_DoctorResolve(t *testing.T) { // AC1
	e := newE2E(t)
	e.clobber()
	if out, code := e.run(nil, "doctor", "--resolve", short8(t, e.src), "--keep-c", "--yes"); code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(e.src, "data.txt")); string(b) != "updated-data" || exists(e.dst) {
		t.Fatalf("source holds %q, target left: %v", b, exists(e.dst))
	}
}

func TestMove_ShortPath_RunningAppRefused(t *testing.T) { // AC2
	isolate(t)
	src, dst := longApp(t)
	cmd := startPing(t, short8(t, src))
	contains(t, strings.Join(runningUnder(src), "\n"), fmt.Sprintf("PID %d", cmd.Process.Pid))
	if err := move(src, dst); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
	if !orphanFolderBusy(src) {
		t.Error("orphans --clean: the folder of a running program is not busy")
	}
}

func TestMove_ShortPath_LoadedModule(t *testing.T) { // AC2
	src, _ := longApp(t)
	b, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "System32", "msimg32.dll"))
	if err != nil {
		t.Skip("msimg32.dll not available")
	}
	os.WriteFile(filepath.Join(src, "msimg32.dll"), b, 0o644)
	h, err := windows.LoadLibrary(filepath.Join(short8(t, src), "msimg32.dll"))
	if err != nil {
		t.Skip("cannot load test dll:", err)
	}
	defer windows.FreeLibrary(h)
	if got := procHit(uint32(os.Getpid()), src); !strings.EqualFold(filepath.Base(got), "msimg32.dll") {
		t.Fatalf("procHit = %q", got)
	}
}

func TestMove_ShortPath_ServiceBlocks(t *testing.T) { // AC2
	src, dst := longApp(t)
	img := `"` + filepath.Join(short8(t, src), "svc.exe") + `" -run`
	if got := hardBlockersOf(src, []svcEntry{{"Boot", img, 0}}); len(got) != 1 {
		t.Errorf("boot service: %v", got)
	}
	if got := softBlockersOf(src, nil, []svcEntry{{"Auto", img, 2}}); len(got) != 1 {
		t.Errorf("automatic service: %v", got)
	}
	if got := hardBlockersOf(dst, []svcEntry{{"Boot", img, 0}}); len(got) != 0 {
		t.Errorf("service of another folder: %v", got)
	}
}

func TestMove_ShortPath_InstallLocation(t *testing.T) { // AC3
	up := isolate(t)
	src, dst := longApp(t)
	short := short8(t, src)
	registerApp(t, up, short)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if got := installLoc(t, up); got != dst {
		t.Fatalf("InstallLocation = %q, want %q", got, dst)
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if got := installLoc(t, up); got != short {
		t.Fatalf("after undo InstallLocation = %q, want the old value %q", got, short)
	}
}

func TestCorral_ShortPath_Repoint(t *testing.T) { // AC4
	src, _ := longApp(t)
	short := short8(t, src)
	from, to := filepath.Join(src, "app.exe"), filepath.Join(src, "App", "app.exe") // from is gone, its folder exists
	for _, items := range [][]corralItem{{{From: from, To: to}}, {{From: filepath.Join(short, "app.exe"), To: to}}} {
		for in, want := range map[string]string{
			`"` + short + `\app.exe" /SILENT`: `"` + to + `" /SILENT`,
			short + `\app.exe,0`:              to + ",0",
			from:                              to,
			short + `\app.exe2`:               "", // another file
			short:                             "",
		} {
			if got, ok := repoint(in, items); ok != (want != "") || ok && got != want {
				t.Errorf("%q: got %q %v, want %q", in, got, ok, want)
			}
		}
		if _, np, ok := movedTo(short+`\app.exe\x`, items); !ok || np != to+`\x` {
			t.Errorf("movedTo = %q %v", np, ok)
		}
	}
}

func TestCorral_ShortPath_ShortcutFolders(t *testing.T) { // AC4
	src, _ := longApp(t)
	short, lnk := short8(t, src), filepath.Join(t.TempDir(), "a.lnk")
	ps := func(script string) string {
		t.Helper()
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.Env = append(os.Environ(), "T_LNK="+lnk, "T_DIR="+short+`\bin`)
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, b)
		}
		return strings.TrimSpace(string(b))
	}
	const open = `$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:T_LNK); `
	ps(open + `$s.TargetPath=$env:T_DIR+'\a.exe'; $s.WorkingDirectory=$env:T_DIR; $s.IconLocation=$env:T_DIR+'\a.ico,3'; $s.Save()`)
	to := filepath.Join(src, "App", "bin")
	if err := setLnk(lnk, filepath.Join(to, "a.exe"), filepath.Join(src, "bin"), to); err != nil {
		t.Fatal(err)
	}
	if got, want := ps(open+`$s.WorkingDirectory+'|'+$s.IconLocation`), to+"|"+to+`\a.ico,3`; !strings.EqualFold(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// A drive that is not there: the value stays, and the search for an existing folder ends.
	ps(open + "$s.WorkingDirectory='B:\\gone\\ab~1'; $s.Save()")
	if err := setLnk(lnk, filepath.Join(to, "a.exe"), filepath.Join(src, "bin"), to); err != nil {
		t.Fatal(err)
	}
	if got := ps(open + "$s.WorkingDirectory"); got != `B:\gone\ab~1` {
		t.Errorf("working folder changed to %q", got)
	}
}
