//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// chromiumEnv makes fake APPDATA / LOCALAPPDATA and returns the universal rule from rules.json.
func chromiumEnv(t *testing.T) (app, local string, rule clRule) {
	old := clOwnerExesFn
	clOwnerExesFn = func(string) []string { return nil }
	t.Cleanup(func() { clOwnerExesFn = old })
	root := t.TempDir()
	app, local = filepath.Join(root, "Roaming"), filepath.Join(root, "Local")
	clSetenv(t, "APPDATA", app)
	clSetenv(t, "LOCALAPPDATA", local)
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
		`Session Storage\a`, `GPUCache\data_0`, `Code Cache\js\index`, `Crashpad\reports\r.dmp`, `Crashpad\settings.dat`} {
		clWrite(t, filepath.Join(dir, f), "data1234")
	}
	clWrite(t, filepath.Join(dir, `Cache\Cache_Data\index`), string(clSimpleCacheMagic)+"rest")
	clWrite(t, filepath.Join(dir, `GPUCache\index`), string(clBlockfileMagic)+"rest")
	clWrite(t, filepath.Join(dir, `Code Cache\js\index`), string(clSimpleCacheMagic)+"rest")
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
	if u := clUnits(r); len(u) != 0 {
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
		if u := clUnits(r); len(u) != 0 {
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

// holdOpen opens path with full sharing, as a running app would, and releases it at the end of the test.
func holdOpen(t *testing.T, path string) func() {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(u, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	closeFn := func() {
		if !closed {
			closed = true
			windows.CloseHandle(h)
		}
	}
	t.Cleanup(closeFn)
	return closeFn
}

func TestClean_ChromiumMagicAccepted(t *testing.T) { // CV-CLEAN-15 AC1
	cases := map[string]struct{ file, data string }{
		"blockfile index":   {`Cache\index`, string(clBlockfileMagic) + "tail"},
		"simplecache index": {`Cache\index`, string(clSimpleCacheMagic) + "tail"},
		"simplecache entry": {`Cache\Cache_Data\0123456789abcdef_0`, string(clSimpleCacheMagic) + "tail"},
		"code cache js":     {`Code Cache\js\index`, string(clBlockfileMagic)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			app, _, r := chromiumEnv(t)
			clWrite(t, filepath.Join(app, "Foo", "Local State"), "{}")
			clWrite(t, filepath.Join(app, "Foo", "Preferences"), "{}")
			clWrite(t, filepath.Join(app, "Foo", c.file), c.data)
			clWrite(t, filepath.Join(app, "Foo", `Cache\Cache_Data\data_1`), "x") // shape
			out, _ := cleanChromium(t, r, false, clEnv{})
			if !strings.Contains(out, "Foo") {
				t.Errorf("verified cache not listed:\n%s", out)
			}
		})
	}
}

func TestClean_ChromiumMagicRejected(t *testing.T) { // CV-CLEAN-15 AC2 (negative)
	app, _, r := chromiumEnv(t)
	for _, f := range []string{"Local State", "Preferences"} {
		clWrite(t, filepath.Join(app, "Foo", f), "{}")
	}
	clWrite(t, filepath.Join(app, "Foo", `Cache\index`), "not-a-cache")
	clWrite(t, filepath.Join(app, "Foo", `Cache\Cache_Data\x_0`), "not-a-cache")
	clWrite(t, filepath.Join(app, "Foo", `Crashpad\reports\r.dmp`), "dump")
	// the-real-index with the SimpleCache magic is not evidence
	clWrite(t, filepath.Join(app, "Foo", `Code Cache\js\index-dir\the-real-index`), string(clSimpleCacheMagic))
	if u := clUnits(r); len(u) != 0 {
		t.Fatalf("units = %v, want none", u)
	}
	cleanChromium(t, r, true, clEnv{})
	for _, p := range []string{`Cache\index`, `Cache\Cache_Data\x_0`, `Crashpad\reports\r.dmp`} {
		if !clExists(filepath.Join(app, "Foo", p)) {
			t.Errorf("%s deleted", p)
		}
	}
}

func TestClean_ChromiumMagicPerFolder(t *testing.T) { // a verified cache does not verify a sibling without magic
	app, _, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo")) // Cache and GPUCache are verified
	clWrite(t, filepath.Join(app, "Foo", `ShaderCache\junk.bin`), "x")
	cleanChromium(t, r, true, clEnv{})
	if clExists(filepath.Join(app, "Foo", `Cache\Cache_Data\index`)) {
		t.Error("verified cache stays")
	}
	for _, p := range []string{`ShaderCache\junk.bin`} {
		if !clExists(filepath.Join(app, "Foo", p)) {
			t.Errorf("%s deleted without magic", p)
		}
	}
}

func TestClean_ChromiumShareLockSkips(t *testing.T) { // CV-CLEAN-15 AC3
	for _, anchor := range []string{`Network\Cookies`, `LOCK`} {
		t.Run(anchor, func(t *testing.T) {
			app, _, r := chromiumEnv(t)
			mkChromium(t, filepath.Join(app, "custom_name"))
			clWrite(t, filepath.Join(app, "custom_name", anchor), "x")
			release := holdOpen(t, filepath.Join(app, "custom_name", anchor))
			out, rep := cleanChromium(t, r, true, clEnv{}) // no process matches: only the probe can know
			if !strings.Contains(out, "is running") || !clExists(filepath.Join(app, "custom_name", `GPUCache\data_0`)) {
				t.Errorf("busy app not skipped:\n%s", out)
			}
			if rep.Totals.Bytes != 0 {
				t.Errorf("freed %d bytes from a busy app", rep.Totals.Bytes)
			}
			release()
			cleanChromium(t, r, true, clEnv{})
			if clExists(filepath.Join(app, "custom_name", `GPUCache\data_0`)) {
				t.Error("not cleaned after the handle closed")
			}
		})
	}
}

func TestClean_ChromiumShareLockFreeFiles(t *testing.T) { // closed anchor files do not block (negative of AC3)
	app, _, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo"))
	clWrite(t, filepath.Join(app, "Foo", "LOCK"), "")
	if b := clBusy(filepath.Join(app, "Foo")); b != "" {
		t.Errorf("busy = %q with no open handle", b)
	}
	cleanChromium(t, r, true, clEnv{})
	if clExists(filepath.Join(app, "Foo", `GPUCache\data_0`)) {
		t.Error("idle app not cleaned")
	}
}

func mkEBWebView(t *testing.T, base string) {
	clWrite(t, filepath.Join(base, "EBWebView", "Local State"), "{}")
	for _, f := range []string{"Preferences", `GPUCache\data_0`, `Code Cache\js\a`, `Crashpad\reports\r.dmp`} {
		clWrite(t, filepath.Join(base, "EBWebView", "Default", f), "data1234")
	}
	clWrite(t, filepath.Join(base, "EBWebView", "Default", `Cache\Cache_Data\index`), string(clSimpleCacheMagic))
	clWrite(t, filepath.Join(base, "EBWebView", "Default", `Local Storage\l`), "keep")
}

func TestClean_ChromiumEBWebViewListed(t *testing.T) { // CV-CLEAN-15 AC4
	_, local, r := chromiumEnv(t)
	mkEBWebView(t, filepath.Join(local, "PowerTool"))
	out, _ := cleanChromium(t, r, true, clEnv{})
	if !strings.Contains(out, "PowerTool") {
		t.Fatalf("EBWebView app not listed:\n%s", out)
	}
	d := filepath.Join(local, "PowerTool", "EBWebView", "Default")
	if clExists(filepath.Join(d, `Cache\Cache_Data\index`)) {
		t.Error("EBWebView cache stays")
	}
	for _, p := range []string{`Local Storage\l`, `Preferences`, `..\Local State`} {
		if !clExists(filepath.Join(d, p)) {
			t.Errorf("user data %s deleted", p)
		}
	}
}

func TestClean_ChromiumEBWebViewRules(t *testing.T) { // EBWebView needs magic, a LOCALAPPDATA parent and no browser name
	app, local, r := chromiumEnv(t)
	mkEBWebView(t, filepath.Join(app, "RoamingTool")) // %APPDATA% is not searched at depth 2
	mkEBWebView(t, filepath.Join(local, "Mozilla"))
	mkEBWebView(t, filepath.Join(local, "Vendor", "Deep")) // deeper than *\EBWebView
	clWrite(t, filepath.Join(local, "NoMagic", "EBWebView", "Local State"), "{}")
	clWrite(t, filepath.Join(local, "NoMagic", "EBWebView", "Default", "Preferences"), "{}")
	clWrite(t, filepath.Join(local, "NoMagic", "EBWebView", "Default", `Cache\Cache_Data\index`), "not-a-cache")
	if u := clUnits(r); len(u) != 0 {
		t.Errorf("units = %v, want none", u)
	}
}

func TestClean_ChromiumBrowserRootsIgnored(t *testing.T) { // CV-CLEAN-15 AC5 (negative)
	_, local, r := chromiumEnv(t)
	mkChromium(t, filepath.Join(local, `Microsoft\Edge\User Data\Default`))
	mkChromium(t, filepath.Join(local, `Google\Chrome\User Data\Default`))
	mkChromium(t, filepath.Join(local, `BraveSoftware`))
	if u := clUnits(r); len(u) != 0 {
		t.Errorf("browser caches listed: %v", u)
	}
	for _, rel := range []string{`Google\Chrome`, `Microsoft\Edge\User Data`, `BraveSoftware`, `Mozilla`, `Vivaldi`, `Arc`, `Opera Software`} {
		if !clBrowserRoot(rel) {
			t.Errorf("%s not a browser root", rel)
		}
	}
	if clBrowserRoot("PowerTool") || clBrowserRoot(`Google\Drive`) {
		t.Error("non-browser folder excluded")
	}
}

// FuzzClean_CacheMagic: a folder is a verified cache exactly when index or a *_0 file starts with a known magic.
func FuzzClean_CacheMagic(f *testing.F) {
	f.Add(append([]byte{0xC3, 0xCA, 0x03, 0xC1}, "x"...), false)
	f.Add(append([]byte{0x30, 0x5C, 0x72, 0xA7, 0x1B, 0x6D, 0xFB, 0xFC}, "x"...), true)
	f.Add([]byte("not-a-cache"), false)
	f.Add([]byte{0xC3, 0xCA, 0x03}, true)
	f.Fuzz(func(t *testing.T, data []byte, entry bool) {
		dir := t.TempDir()
		name := "index"
		if entry {
			name = "abc_0"
		}
		os.WriteFile(filepath.Join(dir, name), data, 0o644)
		want := bytes.HasPrefix(data, clSimpleCacheMagic) || !entry && bytes.HasPrefix(data, clBlockfileMagic)
		if got := clCacheMagic(dir); got != want {
			t.Fatalf("clCacheMagic(%q, entry=%v) = %v, want %v", data, entry, got, want)
		}
	})
}
