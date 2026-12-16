//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// CV-QA-7: was TestSnapshot.
func TestApps_Snapshot(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "s.json")
	a := []appInfo{{Name: "A", Dir: `C:\A`, Source: "registry"}, {Name: "B", Dir: `C:\B`, Source: "folder"}}
	if err := writeSnapshot(f, a); err != nil { // AC1
		t.Fatal(err)
	}
	got, err := loadSnapshot(f)
	if err != nil || len(got) != 2 || got[1].Name != "B" {
		t.Fatalf("%v %+v", err, got)
	}
	if err := writeSnapshot(f, a[:1]); err != nil { // AC2
		t.Fatal(err)
	}
	if got, _ := loadSnapshot(f); len(got) != 1 {
		t.Errorf("not replaced: %+v", got)
	}
	if _, err := os.Stat(f + ".tmp"); err == nil {
		t.Error(".tmp left behind")
	}
	gone := uninstalledSince(toSnap(a), toSnap(a[:1])) // AC3
	if len(gone) != 1 || gone[0].Name != "B" {
		t.Errorf("gone = %+v", gone)
	}
	// AC4: missing folder keeps the old file and returns an error.
	if err := writeSnapshot(filepath.Join(dir, "nope", "s.json"), a); err == nil {
		t.Error("expected error for missing folder")
	}
	if got, _ := loadSnapshot(f); len(got) != 1 {
		t.Error("old file changed")
	}
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o644)
	if _, err := loadSnapshot(filepath.Join(dir, "bad.json")); err == nil {
		t.Error("bad json must fail")
	}
}

// CV-QA-7: was TestParseAppsArgs.
func TestApps_ParseAppsArgs(t *testing.T) {
	d, s, err := parseAppsArgs([]string{"--details", "--snapshot", "x.json"})
	if err != nil || !d || s != "x.json" {
		t.Errorf("%v %q %v", d, s, err)
	}
	for _, bad := range [][]string{{"--snapshot"}, {"--wat"}} {
		if _, _, err := parseAppsArgs(bad); err == nil {
			t.Errorf("%v should fail", bad)
		}
	}
}
