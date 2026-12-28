//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// short8 returns the 8.3 form of an existing path, or skips when the volume has no short names.
func short8(t *testing.T, p string) string {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(p)
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(u, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		t.Skipf("no 8.3 name for %s: %v", p, err)
	}
	s := windows.UTF16ToString(buf[:n])
	if !strings.Contains(s, "~") {
		t.Skipf("no 8.3 name for %s", p)
	}
	return s
}

// CV-QA-7: was TestMove10_AC1_ShortProgramFilesRefused.
func TestMove_10_AC1_ShortProgramFilesRefused(t *testing.T) {
	pf := os.Getenv("ProgramFiles")
	err := pathRules(short8(t, pf), `D:\x`)
	if err == nil || !strings.Contains(err.Error(), "itself") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestMove10_AC1_ShortWindirRefused.
func TestMove_10_AC1_ShortWindirRefused(t *testing.T) {
	win := os.Getenv("WINDIR")
	ents, _ := os.ReadDir(win)
	for _, e := range ents {
		if !e.IsDir() || len(e.Name()) <= 8 {
			continue
		}
		u, _ := windows.UTF16PtrFromString(filepath.Join(win, e.Name()))
		buf := make([]uint16, 1024)
		n, err := windows.GetShortPathName(u, &buf[0], uint32(len(buf)))
		if p := windows.UTF16ToString(buf[:n]); err == nil && strings.Contains(p, "~") {
			if err := pathRules(p, `D:\x`); err == nil || !strings.Contains(err.Error(), "system path") {
				t.Errorf("pathRules(%s) = %v", p, err)
			}
			return
		}
	}
	t.Skip("no 8.3 name under WINDIR")
}

// CV-QA-7: was TestMove10_AC2_ExtendedPrefixRefused.
func TestMove_10_AC2_ExtendedPrefixRefused(t *testing.T) {
	win := os.Getenv("WINDIR")
	for _, p := range []string{`\\?\` + win, `\\?\` + win + `\System32`} {
		if err := pathRules(p, `D:\x`); err == nil || !strings.Contains(err.Error(), "system path") {
			t.Errorf("pathRules(%s) = %v", p, err)
		}
	}
	if err := pathRules(`\\?\`+os.Getenv("ProgramFiles"), `D:\x`); err == nil || !strings.Contains(err.Error(), "itself") {
		t.Errorf("program files: %v", err)
	}
}

// AC2 negative: the prefix alone does not block a normal folder.
// CV-QA-7: was TestMove10_AC2_ExtendedPrefixNormalAllowed.
func TestMove_10_AC2_ExtendedPrefixNormalAllowed(t *testing.T) {
	root := t.TempDir()
	if err := pathRules(`\\?\`+root, `D:\x`); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestMove10_AC1_JunctionInParentRefused.
func TestMove_10_AC1_JunctionInParentRefused(t *testing.T) {
	link := filepath.Join(t.TempDir(), "w")
	if err := makeJunction(link, os.Getenv("WINDIR")); err != nil {
		t.Skip(err)
	}
	if err := pathRules(filepath.Join(link, "Fonts"), `D:\x`); err == nil || !strings.Contains(err.Error(), "system path") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestMove10_AC4_TildeFolderAllowed.
func TestMove_10_AC4_TildeFolderAllowed(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "My~App")
	os.MkdirAll(app, 0o755)
	if err := pathRules(app, `D:\My~App`); err != nil {
		t.Fatal(err)
	}
	if err := pathRules(`C:\Apps\My~App`, `D:\Apps\My~App`); err != nil { // does not exist
		t.Fatal(err)
	}
}

// CV-QA-7: was TestMove10_AC5_UnresolvablePathRefused.
func TestMove_10_AC5_UnresolvablePathRefused(t *testing.T) {
	old := safefs.Opts.FinalPath
	t.Cleanup(func() { safefs.Opts.FinalPath = old })
	safefs.Opts.FinalPath = func(string) (string, error) { return "", windows.ERROR_ACCESS_DENIED }
	err := pathRules(`C:\apps\x`, `D:\x`)
	if err == nil || !strings.Contains(err.Error(), "cannot resolve") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestMove10_FinalPath_Basics.
func TestMove_10_FinalPath_Basics(t *testing.T) {
	root := t.TempDir()
	got, err := finalPath(filepath.Join(root, "a", "b"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := finalPath(root)
	if !strings.EqualFold(got, filepath.Join(want, "a", "b")) || strings.HasPrefix(got, `\\?\`) {
		t.Fatalf("got %s want %s", got, want)
	}
	// negative: a missing drive is not an error, the path stays as typed
	if g, err := finalPath(`Q:\nope\x`); err != nil || !strings.EqualFold(g, `Q:\nope\x`) {
		if _, e := os.Stat(`Q:\`); e != nil {
			t.Fatalf("got %s, %v", g, err)
		}
	}
}

// CV-QA-7: was TestMove10_AC3_MountPointIsOtherVolume.
func TestMove_10_AC3_MountPointIsOtherVolume(t *testing.T) {
	old := volumeKey
	t.Cleanup(func() { volumeKey = old })
	volumeKey = func(p string) (string, error) { // fake: C:\mnt\data is its own volume
		if underOrEq(p, `C:\mnt\data`) {
			return "vol-data", nil
		}
		return "vol-" + strings.ToUpper(filepath.VolumeName(p)), nil
	}
	if sameVolume(`C:\apps\x`, `C:\mnt\data\x`) {
		t.Fatal("mount point must be another volume")
	}
	if !sameVolume(`C:\apps\x`, `C:\other\x`) { // negative: same volume stays same
		t.Fatal("same volume reported different")
	}
	volumeKey = func(string) (string, error) { return "", errors.New("boom") }
	if sameVolume(`C:\a`, `C:\b`) { // unknown volume: copy path is the safe side
		t.Fatal("error must mean different")
	}
}

// CV-QA-7: was TestMove10_AC3_MountPointTargetChecksSpace.
func TestMove_10_AC3_MountPointTargetChecksSpace(t *testing.T) {
	isolate(t)
	old := volumeKey
	t.Cleanup(func() { volumeKey = old })
	root := t.TempDir()
	src, dst := filepath.Join(root, "App"), filepath.Join(root, "mnt", "App")
	mkApp(t, src)
	volumeKey = func(p string) (string, error) {
		if underOrEq(p, filepath.Join(root, "mnt")) {
			return "vol-mnt", nil
		}
		return "vol-c", nil
	}
	sameVolume = defaultSameVolume
	fakeFree(t, 10)
	err := move(src, dst)
	if err == nil || !strings.Contains(err.Error(), "not enough space") {
		t.Fatalf("got %v", err)
	}
	if !exists(src) || exists(dst) {
		t.Fatal("nothing may change")
	}
}
