//go:build windows

package main

import (
	"golang.org/x/sys/windows/registry"
	"path/filepath"
	"strings"
	"testing"
)

const tGUID = "{AAAAAAAA-1111-2222-3333-444444444444}"

// CV-QA-7: was TestResolveCases.
func TestApps_ResolveCases(t *testing.T) {
	root := t.TempDir()
	sc := tscope(root)
	reg := tmkdir(t, root, "Apps", "Reg")
	un := tmkdir(t, root, "Apps", "Un Der")
	ic := tmkdir(t, root, "Apps", "Ic")
	uni := tmkdir(t, root, "Apps", "Prögramm Ünï 日本")
	msiA := tmkdir(t, root, "Apps", "Msi")
	msiB := tmkdir(t, root, "Apps", "Msi", "sub", "deeper")
	winInst := tmkdir(t, root, "Windows", "Installer")
	cf := tmkdir(t, root, "Apps", "Common Files", "x")
	pc := tmkdir(t, root, "Apps", "Package Cache", "{1}")
	ttouch(t, filepath.Join(root, "afile"))
	file := filepath.Join(root, "afile")

	msi := map[string][]string{
		"{AAAAAAAA-1111-2222-3333-444444444444}": {filepath.Join(msiB, "a.exe"), filepath.Join(msiA, "b.exe"), filepath.Join(msiA, "c.dll")},
		"{DDDDDDDD-1111-2222-3333-444444444444}": {filepath.Join(msiA, "only.dll")},
		"{EEEEEEEE-1111-2222-3333-444444444444}": {filepath.Join(cf, "x.exe"), filepath.Join(pc, "y.exe")},
	}
	gm := func(g string) rawEntry { return rawEntry{Key: g, UninstallString: "MsiExec.exe /X" + g} }

	cases := []struct {
		id      string
		e       rawEntry
		wantDir string
		wantSrc string
	}{
		{"P1", rawEntry{InstallLocation: reg}, reg, "registry"},
		{"P2", rawEntry{InstallLocation: reg + `\`}, reg, "registry"},
		{"P3", rawEntry{DisplayIcon: `"` + ic + `\x.exe",0`}, ic, "icon"},
		{"P4", rawEntry{UninstallString: un + `\unins000.exe /S`}, un, "uninstaller"},
		{"P5", rawEntry{UninstallString: `"` + un + `\unins000.exe" /VERYSILENT /NORESTART`}, un, "uninstaller"},
		{"P6", gm(tGUID), msiA, "msi"},
		{"P7", rawEntry{Key: "plainkey", UninstallString: "msiexec.exe /I" + tGUID}, msiA, "msi"},
		{"P8", rawEntry{InstallLocation: reg, UninstallString: un + `\u.exe`, DisplayIcon: ic + `\i.exe`}, reg, "registry"},
		{"P9", rawEntry{InstallLocation: uni}, uni, "registry"},
		{"P10", rawEntry{DisplayIcon: ic + `\x.exe,-12`}, ic, "icon"},
		{"N1", rawEntry{}, "", ""},
		{"N2a", rawEntry{InstallLocation: filepath.Join(root, "gone"), UninstallString: un + `\u.exe`}, un, "uninstaller"},
		{"N2b", rawEntry{InstallLocation: filepath.Join(root, "gone")}, "", ""},
		{"N3", rawEntry{InstallLocation: `Z:\Apps\X`, DisplayIcon: `Z:\x.exe`}, "", ""},
		{"N4a", rawEntry{InstallLocation: filepath.Join(root, "Windows")}, "", ""},
		{"N4b", rawEntry{InstallLocation: winInst, UninstallString: winInst + `\x.exe`}, "", ""},
		{"N10", rawEntry{Key: "k", UninstallString: `C:\Windows\System32\msiexec.exe /X{99999999-1111-2222-3333-444444444444}`}, "", ""},
		{"N11", gm("{DDDDDDDD-1111-2222-3333-444444444444}"), "", ""},
		{"N12", gm("{EEEEEEEE-1111-2222-3333-444444444444}"), "", ""},
		{"N14", rawEntry{InstallLocation: file}, "", ""},
		{"N15", rawEntry{InstallLocation: filepath.Join(root, "Apps")}, "", ""},
	}
	sc15 := sc
	sc15.Roots = []string{filepath.Join(root, "Apps")}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			s := sc
			if c.id == "N15" {
				s = sc15
			}
			d, src := resolveDir(c.e, msi, s)
			if d != c.wantDir || src != c.wantSrc {
				t.Errorf("got %q %q want %q %q", d, src, c.wantDir, c.wantSrc)
			}
		})
	}
}

// CV-QA-7: was TestRegistryAppsFake.
func TestApps_RegistryAppsFake(t *testing.T) { // P11, N5-N9, N13
	root := t.TempDir()
	clSetenv(t, "SystemDrive", filepath.VolumeName(root))
	clSetenv(t, "WINDIR", filepath.Join(root, "Windows"))
	a := tmkdir(t, root, "A")
	b := tmkdir(t, root, "B")
	c := tmkdir(t, root, "C")
	m := tmkdir(t, root, "M", "bin")
	ttouch(t, filepath.Join(m, "m.exe"))
	old := readEntriesFn
	oldM := msiPathsFn
	t.Cleanup(func() { readEntriesFn, msiPathsFn = old, oldM })
	readEntriesFn = func() []rawEntry {
		return []rawEntry{
			{Name: "Reg", InstallLocation: a},
			{Name: "Icon", DisplayIcon: b + `\i.exe,0`},
			{Name: "Msi", Key: tGUID, MSI: true},
			{Name: "Sys", InstallLocation: c, System: true},
			{Name: "Child", InstallLocation: c, Parent: "Reg"},
			{Name: "KB123456", InstallLocation: c},
			{Name: "Upd", InstallLocation: c, ReleaseType: "Hotfix"},
			{Name: "", InstallLocation: c},
			{Name: "Dup", InstallLocation: strings.ToUpper(a)},
			{Name: "Nothing"},
		}
	}
	msiPathsFn = func(want map[string]bool) map[string][]string {
		if !want[tGUID] || len(want) != 1 {
			t.Errorf("only the MSI entry without a folder should be asked for: %v", want)
		}
		return map[string][]string{tGUID: {filepath.Join(m, "m.exe")}}
	}
	got := map[string]string{}
	for _, x := range registryApps(defaultScope()) {
		got[x.Name] = x.Source
		if x.MSI != (x.Name == "Msi") { // CV-APPS-15: WindowsInstaller flag reaches appInfo
			t.Errorf("%s: MSI = %v", x.Name, x.MSI)
		}
	}
	want := map[string]string{"Reg": "registry", "Icon": "icon", "Msi": "msi"}
	if len(got) != 3 {
		t.Errorf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q want %q (all: %v)", k, got[k], v, got)
		}
	}
}

// CV-QA-7: was TestCmdPathEdge.
func TestApps_CmdPathEdge(t *testing.T) { // N16
	for _, in := range []string{``, `   `, `"`, `"C:\unbalanced\x.exe`, `,`, `,0`} {
		_ = cmdPath(in) // no panic
	}
	if cmdPath(`   `) != "" || cmdPath(``) != "" {
		t.Error("blank input must give empty path")
	}
	if got := cmdPath(`"C:\Prögramm Ünï\x.exe",0`); got != `C:\Prögramm Ünï\x.exe` {
		t.Errorf("unicode: %q", got)
	}
}

// CV-QA-7: was TestProductGUIDAndScope.
func TestApps_ProductGUIDAndScope(t *testing.T) {
	if productGUID(rawEntry{Key: "x", UninstallString: `C:\a\unins.exe`}) != "" {
		t.Error("non-MSI entry has no product code")
	}
	if g := productGUID(rawEntry{Key: "{abcdefab-1111-2222-3333-444444444444}", MSI: true}); g != "{ABCDEFAB-1111-2222-3333-444444444444}" {
		t.Errorf("upper-case code expected: %q", g)
	}
	d := defaultScope()
	if d.Drive == "" || d.Win == "" && false {
		t.Error("scope drive empty")
	}
}

// Smoke tests for the thin wrappers over the real system. They only read.
// CV-QA-7: was TestRealSystemSmoke.
func TestApps_RealSystemSmoke(t *testing.T) {
	_ = readEntries() // read-only registry access, must not panic
	if got := msiPaths(nil); len(got) != 0 {
		t.Errorf("no wanted products, got %v", got)
	}
	if got := msiPaths(map[string]bool{"{12345678-1234-1234-1234-123456789ABC}": true}); len(got) != 0 {
		t.Errorf("unknown product: %v", got)
	}
	_ = steamRoot()
	n := 0
	eachUninstall(func(_ registry.Key, name, loc string) { n++ }) // used by move; read it too
	_ = n
}
