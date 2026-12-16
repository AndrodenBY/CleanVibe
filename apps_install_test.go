//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func tmkdir(t *testing.T, p ...string) string {
	t.Helper()
	d := filepath.Join(p...)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func ttouch(t *testing.T, p string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tscope(root string) scope {
	return scope{Drive: filepath.VolumeName(root), Win: filepath.Join(root, "Windows")}
}

// CV-QA-7: was TestResolveDir.
func TestApps_ResolveDir(t *testing.T) {
	root := t.TempDir()
	sc := tscope(root)
	reg := tmkdir(t, root, "Apps", "Reg")
	un := tmkdir(t, root, "Apps", "Un")
	ic := tmkdir(t, root, "Apps", "Ic")
	m1 := tmkdir(t, root, "Apps", "Msi")
	m2 := tmkdir(t, root, "Apps", "Msi", "deep", "deeper")
	tmkdir(t, root, "Windows", "Installer")
	const g = "{11111111-2222-3333-4444-555555555555}"

	// AC1
	if d, s := resolveDir(rawEntry{InstallLocation: reg + `\`}, nil, sc); d != reg || s != "registry" {
		t.Errorf("registry: %q %q", d, s)
	}
	// AC2
	if d, s := resolveDir(rawEntry{UninstallString: `"` + un + `\unins000.exe" /S`}, nil, sc); d != un || s != "uninstaller" {
		t.Errorf("uninstaller: %q %q", d, s)
	}
	if d, s := resolveDir(rawEntry{UninstallString: un + `\unins000.exe /S`}, nil, sc); d != un || s != "uninstaller" {
		t.Errorf("unquoted uninstaller: %q %q", d, s)
	}
	if d, s := resolveDir(rawEntry{DisplayIcon: `"` + ic + `\x.exe",0`}, nil, sc); d != ic || s != "icon" {
		t.Errorf("icon: %q %q", d, s)
	}
	// AC3
	msi := map[string][]string{g: {
		filepath.Join(m2, "a.exe"), filepath.Join(m1, "b.exe"), filepath.Join(m1, "data.dll"),
		filepath.Join(root, "Windows", "Installer", "x.exe"),
	}}
	e := rawEntry{Key: g, UninstallString: `MsiExec.exe /X` + g, DisplayIcon: filepath.Join(root, "Windows", "Installer", "i.ico")}
	if d, s := resolveDir(e, msi, sc); d != m1 || s != "msi" {
		t.Errorf("msi: %q %q", d, s)
	}
	// AC5
	if d, s := resolveDir(rawEntry{InstallLocation: filepath.Join(root, "gone"), DisplayIcon: `D:\none\x.exe`}, nil, sc); d != "" || s != "" {
		t.Errorf("empty case: %q %q", d, s)
	}
	if d, _ := resolveDir(rawEntry{InstallLocation: filepath.Join(root, "Windows")}, nil, sc); d != "" {
		t.Errorf("windows dir must be refused: %q", d)
	}
}

// CV-QA-7: was TestIsSystemEntry.
func TestApps_IsSystemEntry(t *testing.T) { // AC4
	for _, e := range []rawEntry{
		{Name: ""}, {Name: "X", System: true}, {Name: "X", Parent: "Y"},
		{Name: "KB123456"}, {Name: "Update (KB5001)"}, {Name: "X", ReleaseType: "Security Update"},
	} {
		if !isSystemEntry(e) {
			t.Errorf("%+v should be system", e)
		}
	}
	if isSystemEntry(rawEntry{Name: "Real App"}) {
		t.Error("Real App is not system")
	}
}

// CV-QA-7: was TestCmdPath.
func TestApps_CmdPath(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\a b\u.exe" /S`: `C:\a b\u.exe`,
		`C:\a\u.exe /S`:     `C:\a\u.exe`,
		`C:\a\x.ico,0`:      `C:\a\x.ico`,
		`"C:\a\x.exe",-12`:  `C:\a\x.exe`,
		``:                  ``,
	} {
		if got := cmdPath(in); got != want {
			t.Errorf("cmdPath(%q)=%q want %q", in, got, want)
		}
	}
}

func twrite(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
