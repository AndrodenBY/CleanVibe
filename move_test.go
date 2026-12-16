//go:build windows

package main

// Shared helpers for the move tests (CV-MOVE-T1..T8). Test names: TestT<n>_<P|N><k>_<Name>.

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

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// isolate points the journal at a temp file, the uninstall roots at a temp HKCU key,
// and restores every test hook when the test ends.
func isolate(t *testing.T) (uninstallPath string) {
	t.Helper()
	jp := filepath.Join(t.TempDir(), "moves.json")
	oJ, oR, oS, oM, oRm, oD, oV, oH, oF := journalPath, uninstallRoots, sameVolume, mkJunction, removeAllFn, driveType, verifyFn, startHook, freeBytes
	journalPath = func() string { return jp }
	base := `Software\CleanVibeTest-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	uninstallPath = base + `\Uninstall`
	uninstallRoots = []uninstallRoot{{"HKCU", registry.CURRENT_USER, uninstallPath}}
	if _, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallPath, registry.ALL_ACCESS); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		journalPath, uninstallRoots, sameVolume, mkJunction, removeAllFn, driveType, verifyFn, startHook, freeBytes = oJ, oR, oS, oM, oRm, oD, oV, oH, oF
		registry.DeleteKey(registry.CURRENT_USER, uninstallPath+`\App`)
		registry.DeleteKey(registry.CURRENT_USER, uninstallPath)
		registry.DeleteKey(registry.CURRENT_USER, base)
	})
	return
}

func crossVol(t *testing.T) { sameVolume = func(a, b string) bool { return false } }

func fakeFree(t *testing.T, n int64) {
	freeBytes = func(string) (int64, error) { return n, nil }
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
