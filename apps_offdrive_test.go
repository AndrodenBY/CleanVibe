//go:build windows

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// offDriveFake makes every temp folder "not on the system drive" and fakes one registry app there.
func offDriveFake(t *testing.T, entries func(dir string) []rawEntry) (appDir, local string) {
	t.Helper()
	root := t.TempDir()
	clSetenv(t, "SystemDrive", "Z:") // temp folders are then off-drive, like D:
	clSetenv(t, "WINDIR", `Z:\Windows`)
	appDir = tmkdir(t, root, "Apps", "Obsidian")
	local = tmkdir(t, root, "Local")
	ttouch(t, filepath.Join(local, "Obsidian", "a.txt"))
	ttouch(t, filepath.Join(local, "Ghostware", "a.txt"))
	old, oldI := readEntriesFn, installedAppsFn
	t.Cleanup(func() { readEntriesFn, installedAppsFn = old, oldI })
	readEntriesFn = func() []rawEntry { return entries(appDir) }
	installedAppsFn = func() []appInfo { return registryApps(defaultScope()) }
	return
}

func orphanOut(t *testing.T, local string) string {
	var w bytes.Buffer
	if err := orphansCmd([]string{"--min", "bad"}, &w, local, tmkdir(t, t.TempDir(), "Roam")); err != nil {
		t.Fatal(err)
	}
	return w.String()
}

// CV-QA-7: was TestOffDriveAppOwnsAppData.
func TestApps_OffDriveAppOwnsAppData(t *testing.T) {
	_, local := offDriveFake(t, func(d string) []rawEntry {
		return []rawEntry{{Name: "Obsidian", InstallLocation: d}}
	})
	out := orphanOut(t, local)
	t.Run("AC1_owned_not_listed", func(t *testing.T) {
		if strings.Contains(out, `Local\Obsidian`) {
			t.Errorf("off-drive app's folder listed as orphan:\n%s", out)
		}
	})
	t.Run("AC3_unowned_still_orphan", func(t *testing.T) {
		if !strings.Contains(out, "Ghostware") {
			t.Errorf("real orphan missing:\n%s", out)
		}
	})
	t.Run("AC2_apps_output_unchanged", func(t *testing.T) {
		if got := registryApps(defaultScope()); len(got) != 0 {
			t.Errorf("apps list must stay system-drive only: %v", got)
		}
	})
	t.Run("owner_index_sees_it", func(t *testing.T) {
		list := append(installedAppsFn(), offDriveApps(defaultScope())...)
		if _, ok := newOwnerIndex(list).ownerOf(filepath.Join(local, "Obsidian"), []string{local}); !ok {
			t.Error("owner index has no owner")
		}
	})
}

// CV-QA-7: was TestOffDriveAppsBadEntries.
func TestApps_OffDriveAppsBadEntries(t *testing.T) { // AC4
	offDriveFake(t, func(d string) []rawEntry {
		return []rawEntry{
			{}, {Name: "NoFolder"}, {Name: "", InstallLocation: d},
			{Name: "Junk", InstallLocation: `::bad`, UninstallString: `"`, DisplayIcon: `,0`},
			{Name: "Msi", UninstallString: `MsiExec.exe /X{x}`},
			{Name: "Sys", InstallLocation: d, System: true},
			{Name: "OnC", InstallLocation: `Z:\Games\X`}, // system drive: listed by apps, not here
		}
	})
	if got := offDriveApps(defaultScope()); len(got) != 0 {
		t.Errorf("want none, got %v", got)
	}
}
