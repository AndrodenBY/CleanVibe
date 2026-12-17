//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"testing"
)

func exes(t *testing.T, dir string, n int) {
	t.Helper()
	tmkdir(t, dir)
	for i := 0; i < n; i++ {
		ttouch(t, filepath.Join(dir, fmt.Sprintf("f%02d.exe", i)))
	}
}

func names(list []appInfo) map[string]bool {
	m := map[string]bool{}
	for _, a := range list {
		m[a.Name] = true
	}
	return m
}

// CV-QA-7: was TestFolderAppsCases.
func TestApps_FolderAppsCases(t *testing.T) {
	root := t.TempDir()
	r := filepath.Join(root, "Root")
	exes(t, filepath.Join(r, "one"), 1)
	exes(t, filepath.Join(r, "three"), 3)
	exes(t, filepath.Join(r, "forty"), 40)
	exes(t, filepath.Join(r, "onlybin", "bin"), 2)
	exes(t, filepath.Join(r, "onlyx64", "x64"), 1)
	exes(t, filepath.Join(r, "onlywin64", "win64"), 1)
	exes(t, filepath.Join(r, "onlyapp", "app"), 1)
	exes(t, filepath.Join(r, "Prögramm Ünï 日本"), 2)
	exes(t, filepath.Join(r, "Go"), 5)
	exes(t, filepath.Join(r, "nodejs"), 1)
	exes(t, filepath.Join(r, "dotnet"), 1)
	exes(t, filepath.Join(r, "zero"), 0)
	exes(t, filepath.Join(r, "fortyone"), 41)
	exes(t, filepath.Join(r, "split"), 30)
	exes(t, filepath.Join(r, "split", "bin"), 11)
	exes(t, filepath.Join(r, "othersub", "tools"), 3)
	exes(t, filepath.Join(r, "Common Files"), 2)
	exes(t, filepath.Join(r, "WindowsApps"), 2)
	exes(t, filepath.Join(r, "Microsoft Office"), 2)
	exes(t, filepath.Join(r, "Windows Kits"), 2)
	exes(t, filepath.Join(r, "knownapp"), 2)
	exes(t, filepath.Join(r, "knownparent", "child"), 2)
	exes(t, filepath.Join(r, "inside"), 2)
	exes(t, filepath.Join(r, "UPPER"), 0)
	ttouch(t, filepath.Join(r, "UPPER", "a.EXE"))
	ttouch(t, filepath.Join(r, "textonly", "a.exe.txt"))
	ttouch(t, filepath.Join(r, "afile.exe"))
	known := []string{filepath.Join(r, "knownapp"), filepath.Join(r, "knownparent", "child"), filepath.Join(r, "inside", "deeper")}
	got := names(folderApps([]string{r, filepath.Join(root, "missing"), filepath.Join(r, "afile.exe"), r}, known))

	for _, n := range []string{"one", "three", "forty", "onlybin", "onlyx64", "onlywin64", "onlyapp", "Prögramm Ünï 日本", "Go", "nodejs", "dotnet", "UPPER"} {
		t.Run("P_"+n, func(t *testing.T) {
			if !got[n] {
				t.Errorf("%s should be listed", n)
			}
		})
	}
	for _, n := range []string{"zero", "fortyone", "split", "othersub", "Common Files", "WindowsApps", "Microsoft Office", "Windows Kits",
		"knownapp", "knownparent", "inside", "textonly", "afile.exe"} {
		t.Run("N_"+n, func(t *testing.T) {
			if got[n] {
				t.Errorf("%s must not be listed", n)
			}
		})
	}
	if len(got) != 12 {
		t.Errorf("exactly 12 expected: %v", got)
	}
	t.Run("N9_listed_once", func(t *testing.T) {
		c := 0
		for _, a := range folderApps([]string{r, r}, nil) {
			if a.Name == "one" {
				c++
			}
		}
		if c != 1 {
			t.Errorf("one listed %d times", c)
		}
	})
}

// CV-QA-7: was TestFolderRoots.
func TestApps_FolderRoots(t *testing.T) { // P9
	clSetenv(t, "ProgramFiles", `C:\PF`)
	clSetenv(t, "ProgramFiles(x86)", `C:\PF86`)
	got := map[string]bool{}
	for _, r := range folderRoots(scope{Drive: "C:"}) {
		got[r] = true
	}
	for _, w := range []string{`C:\PF`, `C:\PF86`, `C:\Apps`, `C:\Programs`, `C:\Games`, `C:\Portable`, `C:\PortableApps`} {
		if !got[w] {
			t.Errorf("missing root %s in %v", w, got)
		}
	}
	clSetenv(t, "ProgramFiles", "")
	clSetenv(t, "ProgramFiles(x86)", "")
	if len(folderRoots(scope{Drive: "D:"})) != 5 {
		t.Error("without env only the 5 drive-root folders remain")
	}
}

// CV-QA-7: was TestInstalledAppsMerge.
func TestApps_InstalledAppsMerge(t *testing.T) { // P10, P6
	root := t.TempDir()
	vol := filepath.VolumeName(root)
	clSetenv(t, "SystemDrive", vol)
	clSetenv(t, "WINDIR", filepath.Join(root, "Windows"))
	pf := filepath.Join(root, "PF")
	clSetenv(t, "ProgramFiles", pf)
	clSetenv(t, "ProgramFiles(x86)", "")
	regDir := tmkdir(t, pf, "Registered")
	ttouch(t, filepath.Join(regDir, "r.exe"))
	exes(t, filepath.Join(pf, "Portable One"), 2)
	steam := filepath.Join(root, "Steam")
	tmkdir(t, steam, "steamapps", "common", "GameX")
	twrite(t, filepath.Join(steam, "steamapps", "appmanifest_5.acf"), `"AppState" { "name" "Game X" "installdir" "GameX" "SizeOnDisk" "77" }`)
	oldR, oldS := readEntriesFn, steamRootFn
	t.Cleanup(func() { readEntriesFn, steamRootFn = oldR, oldS })
	readEntriesFn = func() []rawEntry { return []rawEntry{{Name: "Registered", InstallLocation: regDir}} }
	steamRootFn = func() string { return steam }
	src := map[string]string{}
	count := map[string]int{}
	for _, a := range installedApps() {
		src[a.Name] = a.Source
		count[a.Dir]++
	}
	if src["Registered"] != "registry" || src["Portable One"] != "folder" || src["Game X"] != "steam" || len(src) != 3 {
		t.Errorf("got %v", src)
	}
	for d, n := range count {
		if n != 1 {
			t.Errorf("%s listed %d times", d, n)
		}
	}
	steamRootFn = func() string { return "" } // no Steam
	if got := installedApps(); len(got) != 2 {
		t.Errorf("without steam: %v", got)
	}
}
