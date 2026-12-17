//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// CV-QA-7: was TestT2_P1_ImagePathExeForms.
func TestMove_T2_P1_ImagePathExeForms(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\App\svc.exe" -k run`:          `C:\App\svc.exe`,
		`"C:\Program Files\X\svc.exe"`:     `C:\Program Files\X\svc.exe`,
		`C:\Program Files\X\svc.exe /a`:    `C:\Program Files\X\svc.exe`,
		`C:\App\svc.exe`:                   `C:\App\svc.exe`,
		`\??\C:\App\svc.exe -x`:            `C:\App\svc.exe`,
		`%SystemRoot%\system32\foo.exe -x`: os.Getenv("SystemRoot") + `\system32\foo.exe`,
		`C:\APP\SVC.EXE -x`:                `C:\APP\SVC.EXE`,
		// driver forms (Start 0/1 services): must map to a real path or the hard blocker never fires
		`\SystemRoot\System32\drivers\x.sys`: os.Getenv("SystemRoot") + `\System32\drivers\x.sys`,
		`\systemroot\system32\drivers\x.sys`: os.Getenv("SystemRoot") + `\system32\drivers\x.sys`,
		`System32\drivers\x.sys`:             os.Getenv("SystemRoot") + `\System32\drivers\x.sys`,
		`\??\D:\path\x.sys`:                  `D:\path\x.sys`,
		`"D:\a b\x.sys"`:                     `D:\a b\x.sys`,
		`"\??\D:\a b\x.sys"`:                 `D:\a b\x.sys`,
	} {
		if got := imagePathExe(in); got != want {
			t.Errorf("imagePathExe(%q) = %q, want %q", in, got, want)
		}
	}
}

// CV-QA-7: was TestT2_P2_EmptyFolderNoBlockers.
func TestMove_T2_P2_EmptyFolderNoBlockers(t *testing.T) {
	if got := runningUnder(t.TempDir()); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// CV-QA-7: was TestT2_P3_ProcessUnderFolderListed.
func TestMove_T2_P3_ProcessUnderFolderListed(t *testing.T) {
	app := t.TempDir()
	cmd := startPing(t, app)
	got := strings.Join(runningUnder(app), "\n")
	contains(t, got, "ping.exe", fmt.Sprintf("PID %d", cmd.Process.Pid))
}

// CV-QA-7: was TestT2_P4_ProcessInSubfolderListed.
func TestMove_T2_P4_ProcessInSubfolderListed(t *testing.T) {
	app := t.TempDir()
	startPing(t, filepath.Join(app, "bin", "x64"))
	contains(t, strings.Join(runningUnder(app), "\n"), "ping.exe")
}

// CV-QA-7: was TestT2_P5_StoppedProcessNotListed.
func TestMove_T2_P5_StoppedProcessNotListed(t *testing.T) {
	app := t.TempDir()
	cmd := startPing(t, app)
	cmd.Process.Kill()
	cmd.Wait()
	if got := runningUnder(app); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// CV-QA-7: was TestT2_P6_LoadedModuleListed.
func TestMove_T2_P6_LoadedModuleListed(t *testing.T) {
	app := t.TempDir()
	b, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "System32", "msimg32.dll"))
	if err != nil {
		t.Skip("msimg32.dll not available")
	}
	dll := filepath.Join(app, "msimg32.dll")
	os.WriteFile(dll, b, 0o644)
	h, err := windows.LoadLibrary(dll)
	if err != nil {
		t.Skip("cannot load test dll:", err)
	}
	defer windows.FreeLibrary(h)
	if got := procHit(uint32(os.Getpid()), app); !strings.EqualFold(got, dll) {
		t.Fatalf("procHit = %q, want %q", got, dll)
	}
}

// CV-QA-7: was TestT2_P7_RunningServiceListed.
func TestMove_T2_P7_RunningServiceListed(t *testing.T) {
	got := servicesUnder(filepath.Join(os.Getenv("WINDIR"), "System32"))
	if len(got) == 0 {
		t.Skip("no running service with an image under System32 is visible to this user")
	}
	contains(t, got[0], "service ")
}

// CV-QA-7: was TestT2_P8_ServiceRunningUnknownIsRunning.
func TestMove_T2_P8_ServiceRunningUnknownIsRunning(t *testing.T) {
	if !serviceRunning(0, "AnyService") {
		t.Fatal("unknown state must count as running")
	}
}

// CV-QA-7: was TestT2_N1_SiblingPrefixNotListed.
func TestMove_T2_N1_SiblingPrefixNotListed(t *testing.T) {
	root := t.TempDir()
	startPing(t, filepath.Join(root, "app2"))
	if got := runningUnder(filepath.Join(root, "app")); len(got) != 0 {
		t.Fatalf("sibling reported: %v", got)
	}
}

// CV-QA-7: was TestT2_N2_ImagePathExeOddInputs.
func TestMove_T2_N2_ImagePathExeOddInputs(t *testing.T) {
	for in, want := range map[string]string{
		``:                     ``,
		`"C:\App\svc.exe -x`:   `C:\App\svc.exe -x`,
		`C:\Drivers\thing.sys`: `C:\Drivers\thing.sys`,
		`   "C:\a b\c.exe"  `:  `C:\a b\c.exe`,
	} {
		if got := imagePathExe(in); got != want {
			t.Errorf("imagePathExe(%q) = %q, want %q", in, got, want)
		}
	}
}

// CV-QA-7: was TestT2_N3_NoServiceInTempFolder.
func TestMove_T2_N3_NoServiceInTempFolder(t *testing.T) {
	if got := servicesUnder(t.TempDir()); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// CV-QA-7: was TestT2_N4_MoveRefusedWhileRunning.
func TestMove_T2_N4_MoveRefusedWhileRunning(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	startPing(t, src)
	err := move(src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "running", "ping.exe")
	if exists(dst) || isJunction(src) || exists(src+".cleanvibe-old") || len(readJournal(t)) != 0 || !intact(src) {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT2_N5_SameVolumeMoveRefusedWhileRunning.
func TestMove_T2_N5_SameVolumeMoveRefusedWhileRunning(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	startPing(t, src)
	if err := move(src, dst); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT2_N6_UndoRefusedWhileRunning.
func TestMove_T2_N6_UndoRefusedWhileRunning(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	startPing(t, dst)
	err := undo([]string{src})
	if err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("got %v", err)
	}
	if !isJunction(src) || lastState(t) != stDone {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT2_N7_BlockerMessageNamesProcess.
func TestMove_T2_N7_BlockerMessageNamesProcess(t *testing.T) {
	app := t.TempDir()
	startPing(t, app)
	err := checkNotRunning(app)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "close it and retry", "ping.exe")
}
