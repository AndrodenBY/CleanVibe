//go:build windows

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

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
