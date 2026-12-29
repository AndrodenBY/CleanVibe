//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-QA-7: was TestT8_P1_PathRulesAccepted.
func TestMove_T8_P1_PathRulesAccepted(t *testing.T) {
	pf := os.Getenv("ProgramFiles")
	for _, c := range [][2]string{
		{`C:\apps\x`, `D:\apps\x`},
		{`C:\apps\x`, `C:\apps\xy`}, // sibling with the same prefix
		{`C:\apps\xy`, `C:\apps\x`},
		{pf + `\Vendor`, `D:\v`},
		{`C:\Users\me\app`, `D:\app`},
		{`C:\apps\x`, `c:\other\x`},
	} {
		if err := pathRules(c[0], c[1]); err != nil {
			t.Errorf("pathRules(%s, %s) = %v", c[0], c[1], err)
		}
	}
}

// CV-QA-7: was TestT8_P2_PreflightAccepts.
func TestMove_T8_P2_PreflightAccepts(t *testing.T) {
	_, src, dst := plan(t)
	if err := preflight(src, dst); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT8_P3_UnicodeSpaceAmpersandAccepted.
func TestMove_T8_P3_UnicodeSpaceAmpersandAccepted(t *testing.T) {
	if err := pathRules(`C:\Ünï & 100%\app x`, `D:\дир & %PATH%\new`); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT8_N1_NestedTargetRefused.
func TestMove_T8_N1_NestedTargetRefused(t *testing.T) {
	err := pathRules(`C:\apps\x`, `C:\apps\x\inner\y`)
	if err == nil || !strings.Contains(err.Error(), "inside the source") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestT8_N2_SourceInsideTargetRefused.
func TestMove_T8_N2_SourceInsideTargetRefused(t *testing.T) {
	err := pathRules(`C:\apps\x\inner`, `C:\apps\x`)
	if err == nil || !strings.Contains(err.Error(), "inside the target") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestT8_N3_ProtectedRootsRefused.
func TestMove_T8_N3_ProtectedRootsRefused(t *testing.T) {
	roots := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData"), os.Getenv("SystemDrive") + `\Users`}
	n := 0
	for _, r := range roots {
		if r == "" || r == `\Users` {
			continue
		}
		n++
		for _, v := range []string{r, strings.ToUpper(r), strings.ToLower(r)} {
			if err := pathRules(v, `D:\x`); err == nil || !strings.Contains(err.Error(), "itself") {
				t.Errorf("pathRules(%s) = %v", v, err)
			}
		}
	}
	if n < 3 {
		t.Skip("environment variables of the protected folders are missing")
	}
}

// CV-QA-7: was TestT8_N4_WindowsPathsRefused.
func TestMove_T8_N4_WindowsPathsRefused(t *testing.T) {
	win := os.Getenv("WINDIR")
	for _, p := range []string{win, win + `\Fonts`, win + `\System32\drivers`, `C:\Program Files\WindowsApps\Some.App_1.0`} {
		if err := pathRules(p, `D:\x`); err == nil || !strings.Contains(err.Error(), "system path") {
			t.Errorf("pathRules(%s) = %v", p, err)
		}
	}
}

// CV-QA-7: was TestT8_N5_DriveRootRefused.
func TestMove_T8_N5_DriveRootRefused(t *testing.T) {
	if err := pathRules(`C:\`, `D:\x`); err == nil || !strings.Contains(err.Error(), "drive root") {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestT8_N6_UncAndRelativeTargetRefused.
func TestMove_T8_N6_UncAndRelativeTargetRefused(t *testing.T) {
	for _, dst := range []string{`\\server\share\x`, `rel\dir`, `\nodrive\x`} {
		if err := pathRules(`C:\apps\x`, dst); err == nil || !strings.Contains(err.Error(), "drive letter") {
			t.Errorf("pathRules(.., %s) = %v", dst, err)
		}
	}
}

// CV-QA-7: was TestT8_N7_PreflightSourceProblems.
func TestMove_T8_N7_PreflightSourceProblems(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "f")
	os.WriteFile(file, nil, 0o644)
	real := filepath.Join(root, "real")
	mkApp(t, real)
	link := filepath.Join(root, "link")
	makeJunction(link, real)
	for name, src := range map[string]string{"missing": filepath.Join(root, "none"), "file": file, "junction": link} {
		if err := preflight(src, filepath.Join(root, "out-"+name)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if !intact(real) {
		t.Fatal("target of the junction touched")
	}
	// protected source: preflight only reads, it never changes anything
	if err := preflight(filepath.Join(os.Getenv("WINDIR"), "Fonts"), `D:\x`); err == nil {
		t.Fatal("Windows\\Fonts accepted")
	}
}

// CV-QA-7: was TestT8_N8_TargetExistsRefused.
func TestMove_T8_N8_TargetExistsRefused(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	mkApp(t, dst)
	if err := move(src, dst); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || !intact(dst) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT8_N9_NonFixedDriveRefused.
func TestMove_T8_N9_NonFixedDriveRefused(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	for _, dt := range []uint32{windows.DRIVE_REMOVABLE, windows.DRIVE_REMOTE, windows.DRIVE_CDROM, windows.DRIVE_UNKNOWN} {
		driveType = func(*uint16) uint32 { return dt }
		if err := preflight(src, dst); err == nil || !strings.Contains(err.Error(), "not a local fixed drive") {
			t.Errorf("drive type %d: %v", dt, err)
		}
	}
	driveType = func(*uint16) uint32 { return windows.DRIVE_REMOVABLE }
	if err := move(src, dst); err == nil || exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
		t.Fatal("move not refused cleanly")
	}
}

// CV-QA-7: was TestT8_N10_BackupRemovalFailureWarns.
func TestMove_T8_N10_BackupRemovalFailureWarns(t *testing.T) {
	isolate(t)
	crossVol(t)
	removeAllFn = func(string) error { return os.ErrPermission }
	_, src, dst := plan(t)
	out := captureOut(func() {
		if err := move(src, dst); err != nil {
			t.Error(err)
		}
	})
	old := src + ".cleanvibe-old"
	contains(t, out, "warning", safefs.Long(old))
	if lastState(t) != stDone || !isJunction(src) || !exists(old) {
		t.Fatal("state wrong")
	}
}

// CV-QA-7: was TestT8_N11_MoveNestedTargetNothingChanged.
func TestMove_T8_N11_MoveNestedTargetNothingChanged(t *testing.T) {
	isolate(t)
	_, src, _ := plan(t)
	err := move(src, filepath.Join(src, "inner"))
	if err == nil || !strings.Contains(err.Error(), "inside the source") {
		t.Fatalf("got %v", err)
	}
	if !intact(src) || exists(filepath.Join(src, "inner")) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}
