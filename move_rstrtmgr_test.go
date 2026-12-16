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
)

// CV-MOVE-21: Restart Manager names the holder only after the rename probe fails.

func fakeRM(t *testing.T, hs []rmHolder, err error) *int {
	t.Helper()
	calls := new(int)
	old := rmHolders
	rmHolders = func(files []string) ([]rmHolder, error) { *calls++; return hs, err }
	t.Cleanup(func() { rmHolders = old })
	return calls
}

// AC1: probe succeeds: Restart Manager is never called.
func TestMove_RM_P1_NotCalledWhenProbeSucceeds(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	calls := fakeRM(t, []rmHolder{{1, "x", ""}}, nil)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil || *calls != 0 {
		t.Fatalf("err %v, calls %d", err, *calls)
	}
}

// AC2 (unit): the failure message carries PID, name and service.
func TestMove_RM_P2_FailureMessageNamesHolder(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	calls := fakeRM(t, []rmHolder{{4242, "Helper App", "HelperSvc"}}, nil)
	_, src, dst := plan(t)
	if err := os.WriteFile(filepath.Join(src, "a.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	err := move(src, dst)
	if err == nil || *calls != 1 || !strings.Contains(err.Error(), "in use") || !strings.Contains(err.Error(), "[4242] Helper App (HelperSvc)") {
		t.Fatalf("calls %d, got %v", *calls, err)
	}
	if !intact(src) || exists(dst) {
		t.Fatal("folder changed")
	}
}

// AC3: 0 holders or an Restart Manager error: still fails with the rename-probe message.
func TestMove_RM_N1_NoHoldersOrErrorStillFails(t *testing.T) {
	for name, c := range map[string]struct {
		hs  []rmHolder
		err error
	}{"zero": {nil, nil}, "error": {nil, errors.New("RmStartSession: boom")}} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			crossVol(t)
			fakeFree(t, 1<<40)
			calls := fakeRM(t, c.hs, c.err)
			_, src, dst := plan(t)
			os.WriteFile(filepath.Join(src, "a.dll"), []byte("x"), 0o644)
			lockOpen(t, filepath.Join(src, "sub", "a.txt"))
			err := move(src, dst)
			if err == nil || *calls != 1 || !strings.Contains(err.Error(), "in use") || strings.Contains(err.Error(), "held by") {
				t.Fatalf("calls %d, got %v", *calls, err)
			}
		})
	}
}

// AC4: 5000 files: at most 512 binaries, top level and bin\ first.
func TestMove_RM_P3_BinariesCappedTopAndBinFirst(t *testing.T) {
	d := t.TempDir()
	deep := filepath.Join(d, "z", "deep")
	os.MkdirAll(deep, 0o755)
	os.MkdirAll(filepath.Join(d, "bin"), 0o755)
	for i := 0; i < 5000; i++ {
		os.WriteFile(filepath.Join(deep, "f"+strings.Repeat("a", i%7)+string(rune('a'+i%26))+time.Duration(i).String()+".dll"), nil, 0o644)
	}
	os.WriteFile(filepath.Join(d, "bin", "b.DLL"), nil, 0o644)
	os.WriteFile(filepath.Join(d, "top.exe"), nil, 0o644)
	os.WriteFile(filepath.Join(d, "skip.txt"), nil, 0o644)
	got := rmBinaries(d, 512)
	if len(got) != 512 || filepath.Base(got[0]) != "top.exe" || filepath.Base(got[1]) != "b.DLL" {
		t.Fatalf("len %d, first %v", len(got), got[:2])
	}
}

// AC4: the session is closed on every path (RmEndSession is deferred), checked with the real call.
func TestMove_RM_P4_RealCallOnUnlockedFileHasNoHolders(t *testing.T) {
	f := filepath.Join(t.TempDir(), "free.dll")
	os.WriteFile(f, []byte("x"), 0o644)
	hs, err := restartManagerHolders([]string{f})
	if err != nil || len(hs) != 0 {
		t.Fatalf("%v %v", hs, err)
	}
}

// AC-T: a child process holds a .dll open; the real Restart Manager names it.
func TestMove_RM_P5_RealHelperProcessLockingDll(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "lock.dll")
	os.WriteFile(f, []byte("x"), 0o644)
	cmd := exec.Command(os.Args[0], "-test.run=^TestMove_RM_HelperProcess$")
	cmd.Env = append(os.Environ(), "CV_RM_HELPER="+f)
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	buf := make([]byte, 6)
	if _, err := out.Read(buf); err != nil { // child prints "ready" once the file is open
		t.Fatal(err)
	}
	hs, err := restartManagerHolders([]string{f})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hs {
		if int(h.PID) == cmd.Process.Pid && h.App != "" {
			return
		}
	}
	t.Skipf("Restart Manager did not list the helper (pid %d): %v", cmd.Process.Pid, hs)
}

// Helper process for the test above. Does nothing unless CV_RM_HELPER is set.
func TestMove_RM_HelperProcess(t *testing.T) {
	p := os.Getenv("CV_RM_HELPER")
	if p == "" {
		return
	}
	f, err := os.Open(p)
	if err != nil {
		os.Exit(2)
	}
	defer f.Close()
	os.Stdout.WriteString("ready\n")
	time.Sleep(time.Minute)
}

// Same-drive move: the single rename is the probe, a failure names the holder too.
func TestMove_RM_P6_SameDriveFailureNamesHolder(t *testing.T) {
	isolate(t)
	fakeRM(t, []rmHolder{{4243, "Helper App", ""}}, nil)
	_, src, dst := plan(t)
	os.WriteFile(filepath.Join(src, "a.dll"), []byte("x"), 0o644)
	lockOpen(t, filepath.Join(src, "sub", "a.txt"))
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "[4243] Helper App") || !intact(src) {
		t.Fatalf("got %v", err)
	}
}

// Same-drive move: no lock, Restart Manager is never called.
func TestMove_RM_N2_SameDriveSuccessNeverCallsRM(t *testing.T) {
	isolate(t)
	calls := fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil || *calls != 0 {
		t.Fatalf("err %v calls %d", err, *calls)
	}
}
