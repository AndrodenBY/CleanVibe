//go:build windows

package main

import (
	"path/filepath"
	"sync"
	"testing"
)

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
