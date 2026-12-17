//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inspectRun runs `inspect` against fake apps and fake AppData, ProgramData and home folders.
func inspectRun(t *testing.T, list []appInfo, arg string) (string, error) {
	t.Helper()
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "u", "AppData", "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "u", "AppData", "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	return inspectIn(t, list, arg)
}

func inspectIn(t *testing.T, list []appInfo, arg string) (string, error) {
	t.Helper()
	ol, oc := ownerListFn, collectRelatedFn
	t.Cleanup(func() { ownerListFn, collectRelatedFn = ol, oc })
	ownerListFn = func() []appInfo { return list }
	collectRelatedFn = func() []relRec { return nil }
	var w bytes.Buffer
	err := inspectCmd([]string{arg}, &w)
	return w.String(), err
}

func inspectApp(t *testing.T, name string) appInfo {
	dir := filepath.Join(t.TempDir(), name)
	mk(t, filepath.Join(dir, strings.ToLower(name)+".exe"), 1000)
	return appInfo{Name: name, Dir: dir, Source: "registry"}
}

// CV-APPS-12 AC1: program, Roaming and cache folders give three roles with sizes.
func TestApps_InspectShowsRoles(t *testing.T) {
	a := inspectApp(t, "Zedit")
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "u", "AppData", "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "u", "AppData", "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	mk(t, filepath.Join(root, "u", "AppData", "Roaming", "Zedit", "settings.json"), 2048)
	mk(t, filepath.Join(root, "u", "AppData", "Local", "Zedit", "Cache", "blob"), 4096)
	mk(t, filepath.Join(root, "pd", "Zedit", "shared.bin"), 512)
	out, err := inspectIn(t, []appInfo{a}, "zedit")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{rolProgram, rolSettings, rolCache, rolShared} {
		if !strings.Contains(out, want) {
			t.Errorf("role %q missing:\n%s", want, out)
		}
	}
	if l := lineOf(out, "Local\\Zedit"); !strings.Contains(l, "Cleanable") || !strings.Contains(l, "4.0 KB") {
		t.Errorf("cache folder must be Cleanable with its size: %q", l)
	}
	if l := lineOf(out, "Roaming\\Zedit"); !strings.Contains(l, "Protected") {
		t.Errorf("settings folder must be Protected: %q", l)
	}
	if l := lineOf(out, a.Dir); !strings.Contains(l, "Protected") {
		t.Errorf("program folder must be Protected: %q", l)
	}
}

// CV-APPS-12 AC1 negative: a folder of another app is not listed; roles without folders are not printed.
func TestApps_InspectSkipsForeignFolders(t *testing.T) {
	a := inspectApp(t, "Zedit")
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	mk(t, filepath.Join(root, "Roaming", "Otherthing", "a.json"), 10)
	out, err := inspectIn(t, []appInfo{a}, "Zedit")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Otherthing") || strings.Contains(out, rolSettings) || strings.Contains(out, rolCache) {
		t.Errorf("unexpected folders or roles:\n%s", out)
	}
}

// CV-APPS-12: a dot-folder in the home folder and a Documents\My Games folder are settings and saves.
func TestApps_InspectFindsHomeFolders(t *testing.T) {
	a := inspectApp(t, "Zedit")
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	mk(t, filepath.Join(root, "u", ".zedit", "rc.toml"), 10)
	mk(t, filepath.Join(root, "u", "Documents", "My Games", "Zedit", "save1.dat"), 10)
	mk(t, filepath.Join(root, "u", "zedit", "x.txt"), 10) // not a dot-folder, not in Documents: ignored
	out, _ := inspectIn(t, []appInfo{a}, "Zedit")
	if !strings.Contains(out, `.zedit`) || !strings.Contains(out, `My Games\Zedit`) {
		t.Errorf("home folders missing:\n%s", out)
	}
	if strings.Contains(out, `u\zedit`) {
		t.Errorf("plain home folder must be ignored:\n%s", out)
	}
}

// CV-APPS-12 AC2: two matches are listed and the command stops with an error.
func TestApps_InspectTwoMatchesStops(t *testing.T) {
	list := []appInfo{inspectApp(t, "Zedit Pro"), inspectApp(t, "Zedit Lite")}
	out, err := inspectRun(t, list, "zedit")
	if err == nil {
		t.Fatal("two matches must be an error")
	}
	if !strings.Contains(out, "Zedit Pro") || !strings.Contains(out, "Zedit Lite") || strings.Contains(out, rolProgram) {
		t.Errorf("both apps listed, no folder view:\n%s", out)
	}
}

// CV-APPS-12 AC2 negative: an exact name beats a longer name, so one app is shown.
func TestApps_InspectExactNameWins(t *testing.T) {
	list := []appInfo{inspectApp(t, "Zedit"), inspectApp(t, "Zedit Lite")}
	out, err := inspectRun(t, list, "Zedit")
	if err != nil || !strings.Contains(out, rolProgram) {
		t.Fatalf("exact name must select one app: %v\n%s", err, out)
	}
}

// CV-APPS-12 AC3: an unknown name says so and fails; an empty name fails too.
func TestApps_InspectUnknownFails(t *testing.T) {
	_, err := inspectRun(t, []appInfo{inspectApp(t, "Zedit")}, "nothingherexyz")
	if err == nil || !strings.Contains(err.Error(), "no installed app") {
		t.Fatalf("want a no-match error, got %v", err)
	}
	if _, err := inspectRun(t, nil, "---"); err == nil {
		t.Error("a flag-like argument must fail")
	}
	if err := inspectCmd(nil, &bytes.Buffer{}); err == nil {
		t.Error("no argument must fail")
	}
}

// CV-APPS-12: the command only reads. The fake tree is the same before and after.
func TestApps_InspectIsReadOnly(t *testing.T) {
	a := inspectApp(t, "Zedit")
	root := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "Local"))
	clSetenv(t, "APPDATA", filepath.Join(root, "Roaming"))
	clSetenv(t, "USERPROFILE", filepath.Join(root, "u"))
	clSetenv(t, "ProgramData", filepath.Join(root, "pd"))
	mk(t, filepath.Join(root, "Local", "Zedit", "Cache", "blob"), 100)
	count := func() (n int) {
		filepath.WalkDir(root, func(string, os.DirEntry, error) error { n++; return nil })
		return
	}
	before := count()
	if _, err := inspectIn(t, []appInfo{a}, "Zedit"); err != nil {
		t.Fatal(err)
	}
	if count() != before {
		t.Error("inspect changed the file tree")
	}
}
