//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mk(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// onCRun runs `apps --on-c` against fake registry apps and a fake LOCALAPPDATA.
func onCRun(t *testing.T, la string, reg []appInfo, offC func(string) bool, args ...string) (string, error) {
	t.Helper()
	clSetenv(t, "LOCALAPPDATA", la)
	clSetenv(t, "USERPROFILE", t.TempDir()) // CV-APPS-13: no real giants in the report
	clSetenv(t, "PROGRAMDATA", t.TempDir())
	oi, oo, os_ := installedAppsFn, offCFn, listServicesFn
	t.Cleanup(func() { installedAppsFn, offCFn, listServicesFn = oi, oo, os_ })
	installedAppsFn = func() []appInfo { return reg }
	listServicesFn = func() []svcEntry { return nil }
	offCFn = offC
	if offC == nil {
		offCFn = func(string) bool { return false }
	}
	var w bytes.Buffer
	err := appsCmd(append([]string{"--on-c"}, args...), &w)
	return w.String(), err
}

func lineOf(out, sub string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

// CV-APPS-11 AC1: Squirrel layout is CAUTION, suggested unit is the app root; plain install is SAFE.
func TestApps_OnCSquirrelIsCaution(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Slack", "Update.exe"), 10)
	mk(t, filepath.Join(la, "Slack", "app-4.1.0", "slack.exe"), 100)
	mk(t, filepath.Join(la, "Programs", "Plain", "plain.exe"), 50)
	out, err := onCRun(t, la, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineOf(out, "CAUTION")
	if !strings.Contains(l, filepath.Join(la, "Slack")) || strings.Contains(l, "app-4.1.0") || !strings.Contains(out, "whole") {
		t.Errorf("want CAUTION with app root: %s", out)
	}
	if strings.Count(out, "Slack") < 1 || strings.Contains(lineOf(out, "Plain"), "CAUTION") || !strings.Contains(lineOf(out, "Plain"), "SAFE") { // negative
		t.Errorf("plain install must be SAFE: %s", out)
	}
	// a registry entry that points at app-<ver> is mapped to the root and listed once
	out, _ = onCRun(t, la, []appInfo{{Name: "Slack", Dir: filepath.Join(la, "Slack", "app-4.1.0")}}, nil)
	if strings.Count(out, "CAUTION") != 1 {
		t.Errorf("want one Slack row: %s", out)
	}
}

// CV-APPS-11 AC2: a .sys file makes it SYSTEM-BOUND with the reason; a clean folder is not.
func TestApps_OnCDriverIsSystemBound(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Programs", "Drv", "bin", "x.SYS"), 10)
	mk(t, filepath.Join(la, "Programs", "Ok", "a.exe"), 10)
	out, _ := onCRun(t, la, nil, nil)
	l := lineOf(out, "Drv")
	if !strings.Contains(l, "SYSTEM-BOUND") || !strings.Contains(out, "driver file") {
		t.Errorf("want SYSTEM-BOUND with reason: %s", out)
	}
	if strings.Contains(lineOf(out, "Ok"), "SYSTEM-BOUND") {
		t.Errorf("clean folder wrongly SYSTEM-BOUND: %s", out)
	}
}

// CV-APPS-11 AC3 (negative): VC++ redistributable and .NET are not listed.
func TestApps_OnCRuntimesNotListed(t *testing.T) {
	la := t.TempDir()
	reg := []appInfo{}
	for _, n := range []string{"Microsoft Visual C++ 2015-2022 Redistributable (x64)", "Microsoft .NET Runtime - 8.0.1", "Microsoft Windows Desktop Runtime - 8.0.1"} {
		d := filepath.Join(la, "Programs", strings.ReplaceAll(n, " ", "_"))
		mk(t, filepath.Join(d, "a.dll"), 5)
		reg = append(reg, appInfo{Name: n, Dir: d})
	}
	mk(t, filepath.Join(la, "Programs", "Real", "r.exe"), 5)
	out, _ := onCRun(t, la, reg, nil)
	if strings.Contains(out, "Visual C++") || strings.Contains(out, ".NET") || strings.Contains(out, "Desktop Runtime") {
		t.Errorf("runtime listed: %s", out)
	}
	if !strings.Contains(out, "Real") { // positive: real app stays
		t.Errorf("Real missing: %s", out)
	}
}

// CV-APPS-11 AC4: an unreadable folder is listed as unknown and the run completes.
func TestApps_OnCUnreadableIsUnknown(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Programs", "Fine", "a.exe"), 5)
	gone := filepath.Join(la, "Programs", "Gone") // registry points at a folder that cannot be read
	out, err := onCRun(t, la, []appInfo{{Name: "Gone", Dir: gone}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lineOf(out, "Gone"), "unknown") || !strings.Contains(out, "Fine") {
		t.Errorf("want Gone unknown and Fine listed: %s", out)
	}
	if strings.Contains(lineOf(out, "Fine"), "unknown") { // negative
		t.Errorf("readable folder marked unknown: %s", out)
	}
}

// CV-APPS-11 AC5: a folder that is a junction to a non-C: volume is excluded.
func TestApps_OnCOffDriveJunctionExcluded(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Programs", "Moved", "a.exe"), 5)
	mk(t, filepath.Join(la, "Programs", "Local", "a.exe"), 5)
	out, _ := onCRun(t, la, nil, func(d string) bool { return strings.HasSuffix(d, "Moved") })
	if strings.Contains(out, "Moved") || !strings.Contains(out, "Local") {
		t.Errorf("want Moved excluded, Local listed: %s", out)
	}
}

// CV-APPS-11: sorted by size, bad argument refused.
func TestApps_OnCSortAndArgs(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Programs", "Small", "a"), 10)
	mk(t, filepath.Join(la, "Programs", "Big", "a"), 5000)
	out, _ := onCRun(t, la, nil, nil)
	if strings.Index(out, "Big") > strings.Index(out, "Small") || !strings.Contains(out, "Small") {
		t.Errorf("want Big first: %s", out)
	}
	if _, err := onCRun(t, la, nil, nil, "--x"); err == nil {
		t.Error("want error for extra argument")
	}
}

// CV-APPS-15 AC1-AC4, AC6: each app gets its install kind in text and --json.
func TestApps_OnCKindLabels(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Sq", "Update.exe"), 10)
	mk(t, filepath.Join(la, "Sq", "app-1.0.0", "sq.exe"), 10)
	mk(t, filepath.Join(la, "Programs", "El", "resources", "app-update.yml"), 10)
	mk(t, filepath.Join(la, "Programs", "Plain", "p.exe"), 10)
	msiDir := filepath.Join(t.TempDir(), "MsiApp")
	mk(t, filepath.Join(msiDir, "m.exe"), 10)
	reg := []appInfo{{Name: "MsiApp", Dir: msiDir, MSI: true}}
	out, err := onCRun(t, la, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, kind := range map[string]string{"Sq": "squirrel", "El": "electron", "MsiApp": "msi", "Plain": "win32"} {
		if !strings.Contains(lineOf(out, name), kind) {
			t.Errorf("%s: want kind %s: %s", name, kind, out)
		}
	}
	js, _ := onCRun(t, la, reg, nil, "--json")
	if !strings.Contains(js, `"kind":"msi"`) || !strings.Contains(js, `"kind":"squirrel"`) {
		t.Errorf("want kind in --json: %s", js)
	}
}

// CV-APPS-15 AC5 (negative): a blocker keeps SYSTEM-BOUND, and the kind stays the install kind.
func TestApps_OnCKindKeepsTier(t *testing.T) {
	la := t.TempDir()
	mk(t, filepath.Join(la, "Programs", "Drv", "x.sys"), 10)
	mk(t, filepath.Join(la, "Programs", "Drv", "resources", "app-update.yml"), 10)
	out, _ := onCRun(t, la, nil, nil)
	if l := lineOf(out, "Drv"); !strings.Contains(l, "SYSTEM-BOUND") || !strings.Contains(l, "electron") {
		t.Errorf("want SYSTEM-BOUND and kind electron: %s", out)
	}
}

// CV-APPS-15: squirrel wins over electron and msi; msi wins over win32.
func TestApps_OnCKindOrder(t *testing.T) {
	d := t.TempDir()
	if k := installKind(d, false); k != "win32" {
		t.Errorf("empty folder: %s", k)
	}
	if k := installKind(d, true); k != "msi" {
		t.Errorf("msi: %s", k)
	}
	mk(t, filepath.Join(d, "resources", "app-update.yml"), 1)
	if k := installKind(d, true); k != "electron" {
		t.Errorf("electron before msi: %s", k)
	}
	mk(t, filepath.Join(d, "Update.exe"), 1)
	mk(t, filepath.Join(d, "app-2.0", "a.exe"), 1)
	if k := installKind(d, true); k != "squirrel" {
		t.Errorf("squirrel first: %s", k)
	}
}

// CV-APPS-11: the real offC check says no for an ordinary folder.
func TestApps_OnCRealOffCCheck(t *testing.T) {
	if offCFn(t.TempDir()) {
		t.Error("plain folder is not an off-C junction")
	}
}
