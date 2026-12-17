//go:build windows

package main

import (
	"path/filepath"
	"sync"
	"testing"
)

// CV-QA-7: was TestOwnerCases.
func TestApps_OwnerCases(t *testing.T) {
	L, R := `C:\U\AppData\Local`, `C:\U\AppData\Roaming`
	roots := []string{L, R}
	ix := newOwnerIndex([]appInfo{
		{Name: "Visual Studio Code", Publisher: "Microsoft Corporation", Exes: []string{"Code.exe"}},
		{Name: "Foobar Studio", Publisher: "Acme"},
		{Name: "Foobar"},
		{Name: "Zeta Tool", Publisher: "Acme"},
		{Name: "Prögramm Ünï 日本", Publisher: "Müller GmbH"},
		{Name: "Big Editor Pro 2", Publisher: "Pubco Inc", Exes: []string{"bigeditor.exe"}},
		{Name: "Codec Pack"},
		{Name: "", Publisher: "", Exes: nil},
		{Name: "My_App-Name.x64 Software"},
	})
	cases := []struct {
		id, path, want string
	}{
		{"P1", L + `\Visual Studio Code\x`, "Visual Studio Code"},
		{"P2", L + `\VISUAL studio CODE`, "Visual Studio Code"},
		{"P3", R + `\Pubco`, "Big Editor Pro 2"},
		{"P4", L + `\bigeditor\Cache`, "Big Editor Pro 2"},
		{"P5", L + `\Acme\Foobar`, "Foobar"},
		{"P6", L + `\Big Editor Pro 2 Beta Files`, "Big Editor Pro 2"},
		{"P7a", L + `\my app name`, "My_App-Name.x64 Software"},
		{"P7b", L + `\Prögramm_Ünï-日本`, "Prögramm Ünï 日本"},
		{"P8", L + `\Pubco Software`, "Big Editor Pro 2"},
		{"P9", R + `\Code\User`, "Visual Studio Code"},
		{"P10", L + `\Foobar`, "Foobar"},
		{"P11", L + `\Acme`, "Foobar Studio"},
		{"P7c", R + `\müller`, "Prögramm Ünï 日本"},
		{"N1", L + `\Nothing Matches Here`, ""},
		{"N2", `C:\U\Documents\Code`, ""},
		{"N3a", L, ""},
		{"N3b", R + `\`, ""},
		{"N4a", L + `\Microsoft\Vault`, ""},
		{"N4b", L + `\Packages\x`, ""},
		{"N4c", L + `\Temp`, ""},
		{"N4d", L + `\Cache`, ""},
		{"N5", ``, ""},
		{"N6", L + `\Code2x`, ""},
		{"N6b", L + `\Cod`, ""},
		{"N7", L + `\Inc Software`, ""},
		{"N7b", L + `\x64`, ""},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			got, ok := ix.ownerOf(c.path, roots)
			if got != c.want || ok != (c.want != "") {
				t.Errorf("ownerOf(%q) = %q,%v want %q", c.path, got, ok, c.want)
			}
		})
	}
	t.Run("N9", func(t *testing.T) {
		if got, ok := newOwnerIndex(nil).ownerOf(L+`\Anything`, roots); ok || got != "" {
			t.Error("empty index must not match")
		}
	})
}

// CV-QA-7: was TestOwnerPackageFunc.
func TestApps_OwnerPackageFunc(t *testing.T) { // P12
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "Roaming"))
	oldFn, oldIx := ownerListFn, ownerIx
	t.Cleanup(func() { ownerListFn, ownerIx, ownerOnce = oldFn, oldIx, sync.Once{} })
	app := tmkdir(t, root, "pf", "Zed Editor")
	ttouch(t, filepath.Join(app, "zed.exe"))
	calls := 0
	ownerListFn = func() []appInfo { calls++; return []appInfo{{Name: "Zed Editor", Dir: app}} }
	ownerOnce, ownerIx = sync.Once{}, nil
	if got, ok := ownerOf(filepath.Join(root, "Local", "Zed Editor", "cache")); !ok || got != "Zed Editor" {
		t.Errorf("got %q %v", got, ok)
	}
	if got, ok := ownerOf(filepath.Join(root, "Roaming", "zed")); !ok || got != "Zed Editor" { // exe name zed.exe
		t.Errorf("exe match: %q %v", got, ok)
	}
	if _, ok := ownerOf(filepath.Join(root, "Local", "Other")); ok {
		t.Error("no owner expected")
	}
	if _, ok := ownerOf(""); ok {
		t.Error("empty path")
	}
	if calls != 1 {
		t.Errorf("index must be built once, built %d times", calls)
	}
}

// CV-QA-7: was TestExeNamesEdge.
func TestApps_ExeNamesEdge(t *testing.T) { // N10
	root := t.TempDir()
	if got := exeNames(filepath.Join(root, "missing")); len(got) != 0 {
		t.Errorf("missing: %v", got)
	}
	ttouch(t, filepath.Join(root, "a.EXE"))
	ttouch(t, filepath.Join(root, "b.txt"))
	ttouch(t, filepath.Join(root, "c.exe.txt"))
	tmkdir(t, root, "d.exe") // a folder named like an exe
	if got := exeNames(root); len(got) != 1 || got[0] != "a.EXE" {
		t.Errorf("got %v", got)
	}
}
