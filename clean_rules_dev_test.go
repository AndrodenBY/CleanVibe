//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var devRuleIDs = []string{"go-build-cache", "go-mod-cache", "nuget-packages", "playwright-browsers"}

// devCacheSetup points every variable the dev rules use at a temp folder and returns only those rules.
// It fails when a rule path resolves outside that folder, so no test can reach a real cache.
func devCacheSetup(t *testing.T) (local, home string, rs []clRule) {
	t.Helper()
	home = filepath.Join(t.TempDir(), "home")
	local = filepath.Join(home, "AppData", "Local")
	clSetenv(t, "USERPROFILE", home)
	clSetenv(t, "LOCALAPPDATA", local)
	clSetenv(t, "APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("CLEANVIBE_HOME", filepath.Join(home, "cv"))
	for _, r := range embeddedRules(t) {
		for _, id := range devRuleIDs {
			if r.ID == id {
				rs = append(rs, r)
			}
		}
	}
	if len(rs) != len(devRuleIDs) {
		t.Fatalf("found %d dev rules, want %d", len(rs), len(devRuleIDs))
	}
	for _, r := range rs {
		for _, p := range r.Paths {
			if x, ok := clExpand(p); !ok || !underOrEq(strings.ToLower(x), strings.ToLower(home)) {
				t.Fatalf("%s: %s is outside the fixture", r.ID, x)
			}
		}
	}
	return local, home, rs
}

func devClean(t *testing.T, rs []clRule, all bool, running ...string) string {
	t.Helper()
	env := clEnv{Running: map[string]bool{}}
	for _, e := range running {
		env.Running[strings.ToLower(e)] = true
	}
	var buf bytes.Buffer
	if err := clCleanWith(&buf, clFlagSet{yes: true, all: all}, rs, env); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func devWant(t *testing.T, root string, exists bool, rel ...string) {
	t.Helper()
	for _, r := range rel {
		if clExists(filepath.Join(root, r)) != exists {
			t.Errorf("%s: exists=%v, want %v", r, !exists, exists)
		}
	}
}

func TestRules_DevGoBuildCache(t *testing.T) { // CV-CLEAN-19 AC1
	local, _, rs := devCacheSetup(t)
	gone := []string{`go-build\00\a-a`, `go-build\7f\b-d`, `go-build\ff\c-a`}
	stay := []string{`go-build\fuzz\mod\FuzzX\input`, `go-build\README`, `go-build\trim.txt`, `go-build\zz\x`, `go-build\0g\x`, `go-build\abc\x`}
	for _, f := range append(append([]string{}, gone...), stay...) {
		clWrite(t, filepath.Join(local, f), "x")
	}
	out := devClean(t, rs, false)
	devWant(t, local, false, gone...)
	devWant(t, local, true, stay...)
	devWant(t, local, true, `go-build\00`, `go-build\ff`) // the go command expects these folders
	if !strings.Contains(out, "Go build cache") {
		t.Errorf("output:\n%s", out)
	}
}

func TestRules_DevPlaywright(t *testing.T) { // CV-CLEAN-19 AC2
	local, _, rs := devCacheSetup(t)
	gone := []string{`chromium-1255\INSTALLATION_COMPLETE`, `chromium-1255\chrome-win64\chrome.exe`, `chromium_headless_shell-1255\a`,
		`chromium_tip_of_tree-1400\a`, `chromium_tip_of_tree_headless_shell-1400\a`, `firefox-1500\a`, `firefox_beta-1490\a`,
		`webkit-2200\a`, `ffmpeg-1013\a`, `winldd-1007\a`, `android-1001\a`}
	stay := []string{`.links\0337e2`, `mcp-chrome-abc\Default\Preferences`, `mcp-chrome-abc\Default\Network\Cookies`, `mcp-chromium-1\a`,
		`chromium-profile\a`, `my-firefox-1500\a`}
	pw := filepath.Join(local, "ms-playwright")
	for _, f := range append(append([]string{}, gone...), stay...) {
		clWrite(t, filepath.Join(pw, f), "x")
	}
	devClean(t, rs, true)
	devWant(t, pw, false, gone...)
	devWant(t, pw, true, stay...)
}

// devFill writes one file into each of the four caches and returns the file of each rule.
func devFill(t *testing.T, local, home string) map[string]string {
	t.Helper()
	f := map[string]string{
		"go-build-cache":      filepath.Join(local, `go-build\00\a-a`),
		"go-mod-cache":        filepath.Join(home, `go\pkg\mod\example.com\m@v1.0.0\m.go`),
		"nuget-packages":      filepath.Join(home, `.nuget\packages\pkg\1.0.0\pkg.nupkg`),
		"playwright-browsers": filepath.Join(local, `ms-playwright\chromium-1255\chrome.exe`),
	}
	for _, p := range f {
		clWrite(t, p, "x")
	}
	return f
}

func TestRules_DevDefaultClean(t *testing.T) { // CV-CLEAN-19 AC3
	local, home, rs := devCacheSetup(t)
	files := devFill(t, local, home)
	out := devClean(t, rs, false)
	if !strings.Contains(out, "3 not-safe rules") {
		t.Errorf("output:\n%s", out)
	}
	for _, r := range rs {
		safe := r.ID == "go-build-cache"
		if r.Safe != safe || clExists(files[r.ID]) == safe {
			t.Errorf("%s: safe=%v, file exists=%v", r.ID, r.Safe, clExists(files[r.ID]))
		}
		if !safe && !strings.Contains(r.Name, "re-download cost") {
			t.Errorf("%s: name does not state the cost: %s", r.ID, r.Name)
		}
		if r.ID == "playwright-browsers" && !strings.Contains(r.Name, "playwright install") {
			t.Errorf("name lacks playwright install: %s", r.Name)
		}
	}
}

func TestRules_DevSkippedWhileRunning(t *testing.T) { // CV-CLEAN-19 AC4
	for exe, ids := range map[string]string{
		"go.exe": "go-build-cache go-mod-cache", "gopls.exe": "go-build-cache go-mod-cache",
		"dotnet.exe": "nuget-packages", "MSBuild.exe": "nuget-packages", "devenv.exe": "nuget-packages",
		"node.exe": "playwright-browsers",
	} {
		t.Run(exe, func(t *testing.T) {
			local, home, rs := devCacheSetup(t)
			files := devFill(t, local, home)
			out := devClean(t, rs, true, exe)
			for id, f := range files {
				if skip := strings.Contains(ids, id); clExists(f) != skip {
					t.Errorf("%s: file exists=%v, want %v\n%s", id, !skip, skip, out)
				}
			}
			if !strings.Contains(out, exe+" is running") {
				t.Errorf("no reason in output:\n%s", out)
			}
		})
	}
}

func TestRules_DevReadOnly(t *testing.T) { // CV-CLEAN-19 AC5
	local, home, rs := devCacheSetup(t)
	files := devFill(t, local, home)
	for _, f := range files {
		if err := os.Chmod(f, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	sum := filepath.Join(home, `go\pkg\sumdb\latest`) // not part of the module cache
	clWrite(t, sum, "x")
	out := devClean(t, rs, true)
	for id, f := range files {
		if clExists(f) {
			t.Errorf("%s: read-only file stays\n%s", id, out)
		}
	}
	if !clExists(sum) {
		t.Error("go\\pkg\\sumdb was cleaned")
	}
}

func TestRules_DevToolsMissing(t *testing.T) { // CV-CLEAN-19 AC6
	local, _, rs := devCacheSetup(t)
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := clScanWith(&buf, clFlagSet{}, rs, clEnv{}); err != nil || buf.Len() != 0 {
		t.Errorf("err=%v output=%q", err, buf.String())
	}
}
