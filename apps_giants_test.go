//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// giantsRun runs `apps --on-c` with fake profile folders. sizes maps a folder path suffix to a fake size.
func giantsRun(t *testing.T, up string, sizes map[string]int64, offC func(string) bool, args ...string) string {
	t.Helper()
	la, pd := t.TempDir(), t.TempDir()
	clSetenv(t, "LOCALAPPDATA", la)
	clSetenv(t, "USERPROFILE", up)
	clSetenv(t, "PROGRAMDATA", pd)
	for _, v := range []string{"CARGO_HOME", "GRADLE_USER_HOME", "OLLAMA_MODELS"} {
		t.Setenv(v, "")
	}
	for _, d := range []string{filepath.Join(la, "Packages"), filepath.Join(la, "Docker"), filepath.Join(pd, "Package Cache")} {
		os.MkdirAll(d, 0o755)
		sizes[d] = 3 << 30
	}
	oi, oo, os_, osz := installedAppsFn, offCFn, listServicesFn, giantSizeFn
	t.Cleanup(func() { installedAppsFn, offCFn, listServicesFn, giantSizeFn = oi, oo, os_, osz })
	installedAppsFn = func() []appInfo { return nil }
	listServicesFn = func() []svcEntry { return nil }
	offCFn = func(d string) bool { return offC != nil && offC(d) }
	giantSizeFn = func(d string) int64 { return sizes[d] }
	var w bytes.Buffer
	if err := appsCmd(append([]string{"--on-c"}, args...), &w); err != nil {
		t.Fatal(err)
	}
	return w.String()
}

func mkdir(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// CV-APPS-13 AC1: a 2 GB .gradle is listed with its env var hint. Negative: a 10 MB .nuget is not.
func TestApps_GiantsGradleEnvHint(t *testing.T) {
	up := t.TempDir()
	g := mkdir(t, filepath.Join(up, ".gradle"))
	n := mkdir(t, filepath.Join(up, ".nuget", "packages"))
	out := giantsRun(t, up, map[string]int64{g: 2 << 30, n: 10 << 20}, nil)
	if l := lineOf(out, ".gradle"); !strings.Contains(l, "2.0 GB") || !strings.Contains(out, "GRADLE_USER_HOME") {
		t.Errorf("gradle row or hint missing: %s", out)
	}
	if strings.Contains(out, ".nuget") { // under the 100 MB threshold
		t.Errorf("small folder listed: %s", out)
	}
}

// CV-APPS-13 AC2: Packages and Docker are special with a tool hint, never SAFE.
func TestApps_GiantsPackagesDockerSpecial(t *testing.T) {
	out := giantsRun(t, t.TempDir(), map[string]int64{}, nil)
	for _, k := range []string{"Packages", "Docker", "Package Cache"} {
		if l := lineOf(out, filepath.Join("", k)); !strings.Contains(l, "special") || strings.Contains(l, "SAFE") {
			t.Errorf("%s must be special: %q", k, l)
		}
	}
	if !strings.Contains(out, "Disk image location") || !strings.Contains(out, "wsl --export") {
		t.Errorf("tool hints missing: %s", out)
	}
}

// CV-APPS-13 AC3: .ssh is protected, no size, no hint, no move suggestion (even when big).
func TestApps_GiantsSSHProtectedOnly(t *testing.T) {
	up := t.TempDir()
	s := mkdir(t, filepath.Join(up, ".ssh"))
	out := giantsRun(t, up, map[string]int64{s: 5 << 30}, nil)
	l := lineOf(out, ".ssh")
	if !strings.Contains(l, "protected") {
		t.Fatalf("not protected: %s", out)
	}
	i := strings.Index(out, l)
	rest := out[i+len(l):]
	if strings.Contains(l, "GB") || strings.Contains(l, "junction") || strings.HasPrefix(strings.TrimLeft(rest, "\r\n"), "     ") && strings.Contains(strings.SplitN(strings.TrimLeft(rest, "\r\n"), "\n", 2)[0], "move") {
		t.Errorf(".ssh must carry no size or move hint: %s", out)
	}
}

// CV-APPS-13 AC4: 1.2 GB .cargo with CARGO_HOME unset: prefer-env guidance and a junction fallback.
func TestApps_GiantsCargoPreferEnv(t *testing.T) {
	up := t.TempDir()
	c := mkdir(t, filepath.Join(up, ".cargo"))
	out := giantsRun(t, up, map[string]int64{c: 1288490189}, nil) // 1.2 GB
	l := lineOf(out, ".cargo")
	if !strings.Contains(l, "1.2 GB") || !strings.Contains(out, "prefer-env: CARGO_HOME") || !strings.Contains(out, "fallback: junction") {
		t.Errorf("cargo guidance missing: %s", out)
	}
}

// CV-APPS-13 AC5: a junction off C: and a folder relocated by its env var are excluded; under 100 MB too.
func TestApps_GiantsExcludesRelocated(t *testing.T) {
	up := t.TempDir()
	o := mkdir(t, filepath.Join(up, ".ollama"))
	g := mkdir(t, filepath.Join(up, ".gradle"))
	r := mkdir(t, filepath.Join(up, ".rustup"))
	sizes := map[string]int64{o: 4 << 30, g: 4 << 30, r: 50 << 20}
	out := giantsRun(t, up, sizes, func(d string) bool { return d == o })
	if strings.Contains(out, ".ollama") || strings.Contains(out, ".rustup") || !strings.Contains(out, ".gradle") {
		t.Errorf("exclusion wrong: %s", out)
	}
	t.Setenv("GRADLE_USER_HOME", `D:\Dev\gradle`) // giantsRun resets it: set the var through a seam-free second run
	la := t.TempDir()
	clSetenv(t, "LOCALAPPDATA", la)
	clSetenv(t, "USERPROFILE", up)
	clSetenv(t, "PROGRAMDATA", t.TempDir())
	oo, osz := offCFn, giantSizeFn
	t.Cleanup(func() { offCFn, giantSizeFn = oo, osz })
	offCFn = func(string) bool { return false }
	giantSizeFn = func(d string) int64 { return sizes[d] }
	for _, x := range giants() {
		if x.Env == "GRADLE_USER_HOME" {
			t.Errorf("gradle relocated by env var must be excluded: %+v", x)
		}
	}
}

// CV-APPS-13 AC6: no entry is rated SAFE, and every env-var entry shows the env var before any junction advice.
func TestApps_GiantsNeverSafeEnvFirst(t *testing.T) {
	up := t.TempDir()
	sizes := map[string]int64{}
	for _, d := range []string{".cargo", ".rustup", ".ollama", ".gradle", ".nuget/packages", ".vscode/extensions"} {
		sizes[mkdir(t, filepath.Join(up, filepath.FromSlash(d)))] = 1 << 30
	}
	out := giantsRun(t, up, sizes, nil)
	if strings.Contains(out[strings.Index(out, "Hidden giants"):], "SAFE") {
		t.Errorf("a giant is rated SAFE: %s", out)
	}
	for _, g := range giants() {
		if g.Env != "" && (len(g.Hints) < 2 || !strings.Contains(g.Hints[0], "set "+g.Env+"=") || strings.Contains(g.Hints[0], "junction")) {
			t.Errorf("env var not first: %+v", g)
		}
	}
}

// CV-APPS-13 AC7: --json carries folder, size, rating and hints (env var first).
func TestApps_GiantsJSON(t *testing.T) {
	up := t.TempDir()
	c := mkdir(t, filepath.Join(up, ".cargo"))
	out := giantsRun(t, up, map[string]int64{c: 2 << 30}, nil, "--json")
	var v struct {
		Giants []giant `json:"giants"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out)
	}
	var found bool
	for _, g := range v.Giants {
		if g.Folder == c {
			found = g.Size == 2<<30 && g.Rating == "prefer-env" && len(g.Hints) == 2 && strings.HasPrefix(g.Hints[0], "set CARGO_HOME=") && strings.Contains(g.Hints[1], "junction")
		}
	}
	if !found {
		t.Errorf("cargo entry wrong: %s", out)
	}
	// negative: an unknown flag is refused
	if err := appsCmd([]string{"--on-c", "--xml"}, &bytes.Buffer{}); err == nil {
		t.Error("unknown flag accepted")
	}
}
