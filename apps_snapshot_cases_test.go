//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-QA-7: was TestSnapshotCases.
func TestApps_SnapshotCases(t *testing.T) {
	dir := t.TempDir()
	list := []appInfo{{Name: "Prögramm Ünï 日本", Publisher: "Müller", Dir: `C:\Apps\Ünï X`, Source: "registry"}, {Name: "B", Dir: `C:\B`, Source: "folder"}}
	t.Run("P1_P4", func(t *testing.T) {
		f := filepath.Join(dir, "a.json")
		if err := writeSnapshot(f, list); err != nil {
			t.Fatal(err)
		}
		got, err := loadSnapshot(f)
		if err != nil || len(got) != 2 || got[0] != (snapEntry{"Prögramm Ünï 日本", "Müller", `C:\Apps\Ünï X`, "registry"}) {
			t.Errorf("%v %+v", err, got)
		}
	})
	t.Run("P3_empty", func(t *testing.T) {
		f := filepath.Join(dir, "e.json")
		if err := writeSnapshot(f, nil); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f)
		if strings.TrimSpace(string(b)) != "[]" {
			t.Errorf("file: %q", b)
		}
		if got, err := loadSnapshot(f); err != nil || len(got) != 0 {
			t.Errorf("%v %v", got, err)
		}
	})
	t.Run("N1_corrupt", func(t *testing.T) {
		f := filepath.Join(dir, "bad.json")
		twrite(t, f, `{"not":"a list"`)
		if _, err := loadSnapshot(f); err == nil || !strings.Contains(err.Error(), "bad.json") {
			t.Errorf("error should name the file: %v", err)
		}
		twrite(t, f, `{"not":"a list"}`)
		if _, err := loadSnapshot(f); err == nil {
			t.Error("object instead of list must fail")
		}
	})
	t.Run("N2_missing", func(t *testing.T) {
		if _, err := loadSnapshot(filepath.Join(dir, "nope.json")); err == nil {
			t.Error("want error")
		}
	})
	t.Run("N3_unwritable_keeps_old_file", func(t *testing.T) {
		if err := writeSnapshot(filepath.Join(dir, "no", "such", "x.json"), list); err == nil {
			t.Error("missing folder must fail")
		}
		f := filepath.Join(dir, "keep.json")
		twrite(t, f, "[]")
		tmkdir(t, dir, "keep.json.tmp") // a folder where the temp file must go
		if err := writeSnapshot(f, list); err == nil {
			t.Error("blocked temp file must fail")
		}
		if b, _ := os.ReadFile(f); string(b) != "[]" {
			t.Errorf("old file changed: %q", b)
		}
	})
	t.Run("N4_path_is_folder", func(t *testing.T) {
		d := tmkdir(t, dir, "adir")
		if err := writeSnapshot(d, list); err == nil {
			t.Error("want error")
		}
		if _, err := os.Stat(d + ".tmp"); err == nil {
			t.Error(".tmp left behind")
		}
	})
}

// CV-QA-7: was TestUninstalledSinceCases.
func TestApps_UninstalledSinceCases(t *testing.T) {
	a := []snapEntry{{Name: "A", Dir: `C:\A`}, {Name: "B", Dir: `C:\B`}}
	if g := uninstalledSince(a, a[:1]); len(g) != 1 || g[0].Name != "B" { // P5
		t.Errorf("%v", g)
	}
	if g := uninstalledSince(a, []snapEntry{{Name: "A", Dir: `c:\a`}, {Name: "B", Dir: `C:\b`}}); len(g) != 0 { // P6
		t.Errorf("case: %v", g)
	}
	if len(uninstalledSince(a, a)) != 0 || len(uninstalledSince(nil, a)) != 0 || len(uninstalledSince(a, nil)) != 2 { // N7
		t.Error("equal, empty-old and empty-now cases")
	}
}

// CV-QA-7: was TestParseAppsArgsCases.
func TestApps_ParseAppsArgsCases(t *testing.T) {
	for _, in := range [][]string{{"--snapshot", "f", "--details"}, {"--details", "--snapshot", "f"}} { // P7
		d, s, err := parseAppsArgs(in)
		if err != nil || !d || s != "f" {
			t.Errorf("%v: %v %q %v", in, d, s, err)
		}
	}
	if d, s, err := parseAppsArgs(nil); err != nil || d || s != "" {
		t.Error("no args")
	}
	for _, bad := range [][]string{{"--snapshot"}, {"--snapshot", "--details"}, {"--nope"}, {"x"}} { // N5, N6
		if _, _, err := parseAppsArgs(bad); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: want usage error, got %v", bad, err)
		}
	}
}

// CV-QA-7: was TestAppsCmdCases.
func TestApps_CmdCases(t *testing.T) {
	oldI, oldC := installedAppsFn, collectRelatedFn
	t.Cleanup(func() { installedAppsFn, collectRelatedFn = oldI, oldC })
	installedAppsFn = func() []appInfo {
		return []appInfo{
			{Name: "Alpha", Dir: `C:\Apps\Alpha`, Source: "registry", Size: 2048},
			{Name: "Beta Ünï", Dir: `C:\Apps\Beta`, Source: "steam", Size: 5},
		}
	}
	collectRelatedFn = func() []relRec {
		return []relRec{{"service", "alphasvc", `C:\Apps\Alpha\s.exe`}, {"shortcut", "Alpha", `C:\Apps\Alpha\a.exe`}}
	}
	t.Run("P8", func(t *testing.T) {
		var w bytes.Buffer
		if err := appsCmd(nil, &w); err != nil {
			t.Fatal(err)
		}
		out := w.String()
		for _, s := range []string{"2.0 KB", "Alpha", "registry", "service", `C:\Apps\Alpha`, "Beta Ünï", "steam", "5 B"} {
			if !strings.Contains(out, s) {
				t.Errorf("missing %q in %q", s, out)
			}
		}
		if strings.Contains(out, "shortcut:") {
			t.Error("related lines only with --details")
		}
		w.Reset()
		appsCmd([]string{"--details"}, &w)
		if !strings.Contains(w.String(), "service: alphasvc ->") || !strings.Contains(w.String(), "shortcut: Alpha ->") {
			t.Errorf("details: %q", w.String())
		}
	})
	t.Run("P9", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "s.json")
		var w bytes.Buffer
		if err := appsCmd([]string{"--snapshot", f}, &w); err != nil {
			t.Fatal(err)
		}
		if got, err := loadSnapshot(f); err != nil || len(got) != 2 || !strings.Contains(w.String(), "snapshot of 2 apps saved") {
			t.Errorf("%v %v %q", got, err, w.String())
		}
	})
	t.Run("N8", func(t *testing.T) {
		var w bytes.Buffer
		if err := appsCmd([]string{"--wat"}, &w); err == nil || w.Len() != 0 {
			t.Errorf("err=%v out=%q", err, w.String())
		}
		if err := appsCmd([]string{"--snapshot", filepath.Join(t.TempDir(), "no", "x.json")}, &w); err == nil {
			t.Error("unwritable snapshot must return an error")
		}
	})
}
