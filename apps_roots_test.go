//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// rootsEnv gives a temp CLEANVIBE_HOME, no fixed drives, and restores the seams.
func rootsEnv(t *testing.T, lines ...string) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("CLEANVIBE_HOME", home)
	clSetenv(t, "SystemDrive", "Z:")
	old := fixedDrivesFn
	oldR := rootsFile
	t.Cleanup(func() { fixedDrivesFn, rootsFile = old, oldR })
	rootsFile = defaultRootsFile // follows CLEANVIBE_HOME set above
	fixedDrivesFn = func() []string { return nil }
	if len(lines) > 0 {
		if err := os.WriteFile(filepath.Join(home, "roots.txt"), []byte(strings.Join(lines, "\r\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func appDirs(list []appInfo) (s []string) {
	for _, a := range list {
		s = append(s, a.Dir)
	}
	return
}

func TestApps_RootsFileFollowsHome(t *testing.T) {
	t.Setenv("CLEANVIBE_HOME", `X:\h`)
	if got := defaultRootsFile(); got != `X:\h\roots.txt` {
		t.Errorf("got %s", got)
	}
	t.Setenv("CLEANVIBE_HOME", "")
	clSetenv(t, "APPDATA", `X:\ad`)
	if got := defaultRootsFile(); got != `X:\ad\CleanVibe\roots.txt` {
		t.Errorf("got %s", got)
	}
}

// AC1 + AC-T: a root from the file lists the app; `apps --drives` shows it, plain `apps` does not.
func TestApps_RootsFileListsApp(t *testing.T) {
	root := t.TempDir()
	app := tmkdir(t, root, "Apps", "Obsidian")
	ttouch(t, filepath.Join(app, "Obsidian.exe"))
	rootsEnv(t, "# my roots", "", filepath.Join(root, "Apps"))
	got := rootApps(&bytes.Buffer{})
	if len(got) != 1 || got[0].Dir != app {
		t.Fatalf("want %s, got %v", app, appDirs(got))
	}
	old := installedAppsFn
	t.Cleanup(func() { installedAppsFn = old })
	installedAppsFn = func() []appInfo { return nil }
	for _, c := range []struct {
		args []string
		want bool
	}{{[]string{"--drives"}, true}, {nil, false}} {
		var w bytes.Buffer
		collect := collectRelatedFn
		collectRelatedFn = func() []relRec { return nil }
		err := appsCmd(c.args, &w)
		collectRelatedFn = collect
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(w.String(), app) != c.want {
			t.Errorf("args %v: listed=%v want %v\n%s", c.args, !c.want, c.want, w.String())
		}
	}
}

// AC4: no roots file gives nothing from the file; fixed drives' standard folders are still scanned.
func TestApps_NoRootsFileDriveFoldersOnly(t *testing.T) {
	root := t.TempDir()
	rootsEnv(t)
	if got := rootApps(&bytes.Buffer{}); len(got) != 0 {
		t.Errorf("no drives and no file must find nothing: %v", appDirs(got))
	}
	ttouch(t, filepath.Join(root, "Games", "Doom", "doom.exe"))
	ttouch(t, filepath.Join(root, "Other", "Skip", "skip.exe")) // not a standard folder
	fixedDrivesFn = func() []string { return []string{root} }
	got := rootApps(&bytes.Buffer{})
	if len(got) != 1 || got[0].Name != "Doom" {
		t.Errorf("want only Games\\Doom, got %v", appDirs(got))
	}
}

// AC2: removable and network drives are not fixed drives; a root on one is skipped with a message.
func TestApps_RemovableAndNetworkSkipped(t *testing.T) {
	oldL, oldT := logicalDrivesFn, driveType
	t.Cleanup(func() { logicalDrivesFn, driveType = oldL, oldT })
	logicalDrivesFn = func() (uint32, error) { return 1<<3 | 1<<4 | 1<<5 | 1<<6, nil } // D E F G
	driveType = func(p *uint16) uint32 {
		switch windows.UTF16PtrToString(p)[0] {
		case 'D':
			return windows.DRIVE_FIXED
		case 'E':
			return windows.DRIVE_REMOVABLE
		case 'F':
			return windows.DRIVE_REMOTE
		}
		return windows.DRIVE_CDROM
	}
	if got := fixedDrives(); len(got) != 1 || got[0] != "D:" {
		t.Errorf("want [D:], got %v", got)
	}
	// a root on E: (removable) is skipped
	rootsEnv(t, `E:\Apps`)
	var w bytes.Buffer
	if got := rootApps(&w); len(got) != 0 || !strings.Contains(w.String(), "not on a fixed drive") {
		t.Errorf("got %v, msg %q", appDirs(got), w.String())
	}
}

// AC3: a missing root warns once and the other root still works.
func TestApps_MissingRootWarnsOnce(t *testing.T) {
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "Apps", "Good", "good.exe"))
	missing := filepath.Join(root, "NoSuch")
	rootsEnv(t, missing, filepath.Join(root, "Apps"))
	var w bytes.Buffer
	got := rootApps(&w)
	if len(got) != 1 || got[0].Name != "Good" {
		t.Errorf("rest must work: %v", appDirs(got))
	}
	if n := strings.Count(w.String(), missing); n != 1 {
		t.Errorf("want one warning, got %d: %q", n, w.String())
	}
}

// AC3 on drives: an unreadable drive gets one message and no standard folder is tried.
func TestApps_UnreadableDriveOneMessage(t *testing.T) {
	rootsEnv(t)
	fixedDrivesFn = func() []string { return []string{filepath.Join(t.TempDir(), "gone")} }
	var w bytes.Buffer
	if got := rootApps(&w); len(got) != 0 || strings.Count(w.String(), "skipped") != 1 {
		t.Errorf("got %v, msg %q", appDirs(got), w.String())
	}
}

// D10 negative: OS and system roots are refused with a message and the line is ignored.
func TestApps_SystemRootsRefused(t *testing.T) {
	root := t.TempDir()
	pf, up, win := tmkdir(t, root, "Program Files"), tmkdir(t, root, "User"), tmkdir(t, root, "Windows")
	clSetenv(t, "ProgramFiles", pf)
	clSetenv(t, "ProgramFiles(x86)", pf+" (x86)")
	clSetenv(t, "USERPROFILE", up)
	clSetenv(t, "WINDIR", win)
	ok := tmkdir(t, root, "D", "Apps")
	vn := filepath.VolumeName(root)
	rootsEnv(t, vn+`\`, vn, pf, pf+" (x86)", up, win, filepath.Join(win, "System32"), `relative\path`, ok, `%NOPE%\x`)
	var w bytes.Buffer
	got := readRoots(&w)
	if len(got) != 1 || got[0] != ok {
		t.Errorf("only the good root may stay: %v", got)
	}
	if n := strings.Count(w.String(), "ignored"); n != 9 {
		t.Errorf("want 9 refusals, got %d:\n%s", n, w.String())
	}
	if !strings.Contains(w.String(), "drive root") || !strings.Contains(w.String(), "Windows folder") {
		t.Errorf("reasons missing:\n%s", w.String())
	}
	// a folder inside the user profile is fine
	if badRoot(filepath.Join(up, "Games")) != "" {
		t.Error("child of USERPROFILE must be allowed")
	}
}

// Owner index: apps on a root own their AppData folders (no false orphan).
func TestOrphans_RootAppOwnsAppData(t *testing.T) {
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "Apps", "Obsidian", "Obsidian.exe"))
	local := tmkdir(t, root, "Local")
	ttouch(t, filepath.Join(local, "Obsidian", "a.txt"))
	ttouch(t, filepath.Join(local, "Ghostware", "a.txt"))
	rootsEnv(t, filepath.Join(root, "Apps"))
	oldE, oldI, oldA := extraAppsFn, installedAppsFn, offDriveAppsFn
	t.Cleanup(func() { extraAppsFn, installedAppsFn, offDriveAppsFn = oldE, oldI, oldA })
	installedAppsFn = func() []appInfo { return nil }
	offDriveAppsFn = func() []appInfo { return nil }
	extraAppsFn = func() []appInfo { return rootApps(&bytes.Buffer{}) }
	out := orphanOut(t, local)
	if strings.Contains(out, `Local\Obsidian`) {
		t.Errorf("root app's folder listed as orphan:\n%s", out)
	}
	if !strings.Contains(out, "Ghostware") {
		t.Errorf("real orphan missing:\n%s", out)
	}
}

// AC5: orphans --clean --yes aborts when a root is offline; the override, a dry run and an online root pass.
func TestOrphans_OfflineRootGuard(t *testing.T) {
	root := t.TempDir()
	online := tmkdir(t, root, "Apps")
	run := func(lines []string, offline bool, args ...string) error {
		rootsEnv(t, lines...)
		old := volumeOnline
		t.Cleanup(func() { volumeOnline = old })
		volumeOnline = func(string) bool { return !offline }
		return orphansCmd(append([]string{"--clean"}, args...), &bytes.Buffer{}, tmkdir(t, t.TempDir(), "L"), tmkdir(t, t.TempDir(), "R"))
	}
	t.Run("offline_aborts", func(t *testing.T) {
		err := run([]string{`Q:\Apps`}, true, "--yes")
		if err == nil || !strings.Contains(err.Error(), `Q:\Apps`) || !strings.Contains(err.Error(), "offline") {
			t.Errorf("want abort naming the root, got %v", err)
		}
	})
	t.Run("override_passes", func(t *testing.T) {
		if err := run([]string{`Q:\Apps`}, true, "--yes", "--allow-offline-roots"); err != nil {
			t.Error(err)
		}
	})
	t.Run("dry_run_passes", func(t *testing.T) {
		if err := run([]string{`Q:\Apps`}, true); err != nil {
			t.Error(err)
		}
	})
	t.Run("online_passes", func(t *testing.T) {
		if err := run([]string{online}, false, "--yes"); err != nil {
			t.Error(err)
		}
	})
	t.Run("no_roots_file_passes", func(t *testing.T) {
		if err := run(nil, true, "--yes"); err != nil {
			t.Error(err)
		}
	})
	t.Run("refused_line_is_not_a_root", func(t *testing.T) {
		if err := run([]string{`Q:\`}, true, "--yes"); err != nil { // drive root is ignored, so nothing is offline
			t.Error(err)
		}
	})
}
