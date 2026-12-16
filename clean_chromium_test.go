//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chromiumEnv makes fake APPDATA / LOCALAPPDATA and returns the universal rule from rules.json.
func chromiumEnv(t *testing.T) (app, local string, rule clRule) {
	old := clOwnerExesFn
	clOwnerExesFn = func(string) []string { return nil }
	t.Cleanup(func() { clOwnerExesFn = old })
	root := t.TempDir()
	app, local = filepath.Join(root, "Roaming"), filepath.Join(root, "Local")
	t.Setenv("APPDATA", app)
	t.Setenv("LOCALAPPDATA", local)
	rs, err := clParseRules(clRulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if r.ID == "chromium-universal-cache" {
			return app, local, r
		}
	}
	t.Fatal("rule chromium-universal-cache missing")
	return
}

// mkChromium builds a signed app folder with caches and user data.
func mkChromium(t *testing.T, dir string) {
	for _, f := range []string{"Local State", "Preferences", `Local Storage\leveldb\1.ldb`, `Cookies`, `IndexedDB\x\y`,
		`Session Storage\a`, `Cache\Cache_Data\index`, `GPUCache\data_0`, `Code Cache\js\index`, `Crashpad\reports\r.dmp`, `Crashpad\settings.dat`} {
		clWrite(t, filepath.Join(dir, f), "data1234")
	}
}

func cleanChromium(t *testing.T, r clRule, yes bool, env clEnv) (string, clReport) {
	items := clScanItems([]clRule{r}, false, env.Keep)
	clPlan(items, env)
	rep := clExecute(items, clFlagSet{yes: yes}, env)
	var b bytes.Buffer
	clRenderClean(&b, rep, clFlagSet{yes: yes, verbose: true})
	return b.String(), rep
}

// CV-QA-7: was TestChromiumUniversal.
func TestClean_ChromiumUniversal(t *testing.T) { // CV-CLEAN-14 AC1, AC3
	app, local, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo"))
	mkChromium(t, filepath.Join(local, "Bar"))
	out, rep := cleanChromium(t, r, false, clEnv{})
	for _, want := range []string{`Foo\GPUCache`, `Foo\Cache`, `Foo\Code Cache`, `Foo\Crashpad\reports`, `Bar\GPUCache`} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run misses %s\n%s", want, out)
		}
	}
	for _, bad := range []string{"Local Storage", "Cookies", "IndexedDB", "Session Storage", "Local State", "Preferences"} {
		if strings.Contains(out, bad) {
			t.Errorf("dry run lists %s\n%s", bad, out)
		}
	}
	if !rep.DryRun || !clExists(filepath.Join(app, "Foo", "GPUCache", "data_0")) {
		t.Fatal("dry run changed files")
	}
	cleanChromium(t, r, true, clEnv{})
	for _, gone := range []string{`Foo\GPUCache\data_0`, `Foo\Cache\Cache_Data\index`, `Foo\Crashpad\reports\r.dmp`, `Bar\Code Cache\js\index`} {
		if clExists(filepath.Join(app, gone)) || clExists(filepath.Join(local, gone)) && strings.HasPrefix(gone, "Bar") {
			t.Errorf("%s still there", gone)
		}
	}
	for _, kept := range []string{`Local State`, `Preferences`, `Local Storage\leveldb\1.ldb`, `Cookies`, `IndexedDB\x\y`, `Session Storage\a`, `Crashpad\settings.dat`} {
		if !clExists(filepath.Join(app, "Foo", kept)) {
			t.Errorf("user data %s deleted", kept)
		}
	}
}

// CV-QA-7: was TestChromiumNegative.
func TestClean_ChromiumNegative(t *testing.T) { // CV-CLEAN-14 AC2 and the one-marker case
	app, local, r := chromiumEnv(t)
	// plain app with a Cache folder, no markers
	clWrite(t, filepath.Join(app, "Plain", "Cache", "x.bin"), "12345")
	// one marker only, with Chromium-like cache
	clWrite(t, filepath.Join(app, "OneMarker", "Preferences"), "{}")
	clWrite(t, filepath.Join(app, "OneMarker", "Cache", "Cache_Data", "index"), "12345")
	// two markers, but no cache structure (Cache holds loose files)
	clWrite(t, filepath.Join(app, "NoShape", "Local State"), "{}")
	clWrite(t, filepath.Join(app, "NoShape", "Preferences"), "{}")
	clWrite(t, filepath.Join(app, "NoShape", "Cache", "x.bin"), "12345")
	// signed app, but second level: not first level of the root
	mkChromium(t, filepath.Join(local, "Vendor", "Deep"))
	// signed app that is a file, not a folder
	clWrite(t, filepath.Join(local, "Local State"), "x")
	if u := r.units(); len(u) != 0 {
		t.Errorf("units = %v, want none", u)
	}
	out, _ := cleanChromium(t, r, true, clEnv{})
	if out != "" && strings.Contains(out, "freed") && !strings.Contains(out, "0 B") {
		t.Errorf("something was cleaned:\n%s", out)
	}
	for _, p := range []string{`Plain\Cache\x.bin`, `OneMarker\Cache\Cache_Data\index`, `NoShape\Cache\x.bin`} {
		if !clExists(filepath.Join(app, p)) {
			t.Errorf("%s deleted", p)
		}
	}
	if !clExists(filepath.Join(local, `Vendor\Deep\GPUCache\data_0`)) {
		t.Error("second level folder cleaned")
	}
}

// CV-QA-7: was TestChromiumRunningKeepDeny.
func TestClean_ChromiumRunningKeepDeny(t *testing.T) { // CV-CLEAN-14 AC4 and keep list
	app, _, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo"))
	mkChromium(t, filepath.Join(app, "Other"))
	env := clEnv{Running: map[string]bool{"foo.exe": true}}
	out, _ := cleanChromium(t, r, true, env)
	if !strings.Contains(out, "Foo.exe is running") || !clExists(filepath.Join(app, "Foo", "GPUCache", "data_0")) {
		t.Errorf("running app not skipped:\n%s", out)
	}
	if clExists(filepath.Join(app, "Other", "GPUCache", "data_0")) {
		t.Error("other app not cleaned")
	}
	// keep list
	mkChromium(t, filepath.Join(app, "Other"))
	keep := []string{filepath.Join(app, "Other", "GPUCache")}
	cleanChromium(t, r, true, clEnv{Keep: keep})
	if !clExists(filepath.Join(app, "Other", "GPUCache", "data_0")) {
		t.Error("kept folder cleaned")
	}
	if clExists(filepath.Join(app, "Other", "Cache", "Cache_Data", "index")) {
		t.Error("not kept folder stays")
	}
}

// CV-QA-7: was TestChromiumLinkAndOverlap.
func TestClean_ChromiumLinkAndOverlap(t *testing.T) {
	app, _, r := chromiumEnv(t)
	real := t.TempDir()
	mkChromium(t, real)
	os.MkdirAll(app, 0o755)
	if err := os.Symlink(real, filepath.Join(app, "Linked")); err == nil {
		if u := r.units(); len(u) != 0 {
			t.Errorf("linked app folder used: %v", u)
		}
	}
	// a per-app rule listed first owns the folder: no double count
	mkChromium(t, filepath.Join(app, "Foo"))
	per := clRule{ID: "foo", Name: "Foo", Kind: "dir", Paths: []string{filepath.Join(app, "Foo")}, Each: []string{"GPUCache", "Cache", "Code Cache", `Crashpad\reports`}, Safe: true}
	items := clScanItems([]clRule{per, r}, false, nil)
	if len(items) != 1 {
		t.Errorf("%d items, want 1 (per-app rule wins)", len(items))
	}
}

// CV-QA-7: was TestChromiumOwnerExes.
func TestClean_ChromiumOwnerExes(t *testing.T) { // exe of the owning app, not only the folder name
	app, _, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo"))
	clOwnerExesFn = func(p string) []string {
		if filepath.Base(p) == "Foo" {
			return []string{"FooHelper.exe"}
		}
		return nil
	}
	out, _ := cleanChromium(t, r, true, clEnv{Running: map[string]bool{"foohelper.exe": true}})
	if !strings.Contains(out, "FooHelper.exe is running") || !clExists(filepath.Join(app, "Foo", "GPUCache", "data_0")) {
		t.Errorf("owner exe not checked:\n%s", out)
	}
	cleanChromium(t, r, true, clEnv{}) // not running: cleaned
	if clExists(filepath.Join(app, "Foo", "GPUCache", "data_0")) {
		t.Error("not cleaned when not running")
	}
}
