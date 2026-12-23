//go:build windows

package main

// Unit tests for CV-CLEAN-20 (clean and scan --only / --skip).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// clSelIDs runs clean (dry) or scan with --json and returns the sorted ids of all items.
func clSelIDs(t *testing.T, scan bool, f clFlagSet, rs []clRule) string {
	t.Helper()
	f.json = true
	var buf bytes.Buffer
	run := clCleanWith
	if scan {
		run = clScanWith
	}
	if err := run(&buf, f, rs, clEnv{Elevated: true}); err != nil {
		t.Fatal(err)
	}
	var r struct{ Items []struct{ ID string } }
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range r.Items {
		ids = append(ids, it.ID)
	}
	slices.Sort(ids)
	return strings.Join(ids, ",")
}

func TestClean_SelectFlags(t *testing.T) { // CV-CLEAN-20 AC6
	for _, c := range []struct {
		args       []string
		only, skip string
	}{
		{[]string{"--only", "a"}, "a", ""},
		{[]string{"--yes", "--only", "a, b", "--skip", "c", "--only", "d"}, "a,b,d", "c"},
	} {
		if f, err := clFlags(c.args); err != nil || f.only != c.only || f.skip != c.skip {
			t.Errorf("%q: %+v %v", c.args, f, err)
		}
	}
	for _, flag := range []string{"--only", "--skip"} {
		for _, a := range [][]string{{flag}, {flag, "--yes"}, {flag, ""}, {flag, " "}, {flag, ","}, {flag, "a,"}, {flag, "a,,b"}, {flag + "=a"}} {
			if _, err := clFlags(a); err == nil || !strings.Contains(err.Error(), flag) {
				t.Errorf("%q: err=%v, want an error that names %s", a, err, flag)
			}
		}
	}
}

func TestClean_SelectRules(t *testing.T) { // CV-CLEAN-20 AC1, AC2, AC4, AC5
	local, _ := clSandbox(t)
	clWrite(t, filepath.Join(local, "App", "Cache", "f.bin"), "12345")
	rs := clRulesFor(t, t.TempDir())
	for _, c := range []struct {
		scan  bool
		f     clFlagSet
		want  string
		walks int
	}{
		{false, clFlagSet{only: "safe1"}, "safe1", 1},
		{false, clFlagSet{only: "safe1", all: true}, "safe1", 1},
		{false, clFlagSet{skip: "safe1,app"}, "adm", 1},
		{false, clFlagSet{skip: "detected", all: true}, "adm,app,safe1,unsafe1", 4},
		{false, clFlagSet{only: "detected", all: true}, "detected", 1},
		{false, clFlagSet{only: "safe1,app", skip: "app"}, "safe1", 1},
		{false, clFlagSet{only: "safe1", skip: "app"}, "safe1", 1},
		{false, clFlagSet{only: "safe1", skip: "safe1"}, "", 0},
		{true, clFlagSet{only: "safe1"}, "safe1", 1},
		{true, clFlagSet{only: "unsafe1"}, "unsafe1", 1}, // scan reads only, so it needs no --all
		{true, clFlagSet{only: "detected"}, "detected", 1},
		{true, clFlagSet{skip: "safe1,detected"}, "adm,app,unsafe1", 3},
		{true, clFlagSet{}, "adm,app,detected,safe1,unsafe1", 5},
	} {
		clWalks = 0
		if got := clSelIDs(t, c.scan, c.f, rs); got != c.want || clWalks != c.walks {
			t.Errorf("scan=%v %+v: items %q with %d walks, want %q with %d", c.scan, c.f, got, clWalks, c.want, c.walks)
		}
	}
}

func TestClean_SelectOnlyNeedsAll(t *testing.T) { // CV-CLEAN-20 AC3
	local, _ := clSandbox(t)
	cache := filepath.Join(local, "App", "Cache", "f.bin")
	clWrite(t, cache, "12345")
	root := t.TempDir()
	rs := clRulesFor(t, root)
	var buf bytes.Buffer
	if err := clCleanWith(&buf, clFlagSet{yes: true, only: "unsafe1,detected"}, rs, clEnv{Elevated: true}); err != nil {
		t.Fatal(err)
	}
	if left := clFiles(root, "safe1", "unsafe1", "adm", "app"); len(left) != 4 || !clExists(cache) {
		t.Errorf("deleted something, left=%v", left)
	}
	for _, want := range []string{"Unsafe One: not safe, needs --all", "Detected folders: not safe, needs --all", "Total: freed 0 B in 0 files"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, buf.String())
		}
	}
	clCleanWith(&buf, clFlagSet{yes: true, all: true, only: "unsafe1"}, rs, clEnv{Elevated: true})
	if left := clFiles(root, "safe1", "unsafe1", "adm", "app"); strings.Join(left, ",") != "safe1,adm,app" || !clExists(cache) {
		t.Errorf("with --all: left=%v", left)
	}
}

func TestClean_SelectGuards(t *testing.T) { // CV-CLEAN-20 AC7
	clSandbox(t)
	root := t.TempDir()
	rs := clRulesFor(t, root)
	safe := filepath.Join(root, "safe1", "f.bin")
	run := func(f clFlagSet, rs []clRule, env clEnv) string {
		var buf bytes.Buffer
		f.yes, f.json = true, true
		clCleanWith(&buf, f, rs, env)
		return buf.String()
	}
	if out := run(clFlagSet{only: "app"}, rs, clEnv{Running: map[string]bool{"cvtest-app.exe": true}}); !strings.Contains(out, "cvtest-app.exe is running") {
		t.Error("running app:", out)
	}
	if out := run(clFlagSet{only: "adm"}, rs, clEnv{}); !strings.Contains(out, "needs admin") {
		t.Error("admin:", out)
	}
	if out := run(clFlagSet{only: "safe1"}, rs, clEnv{Keep: []string{safe}}); !strings.Contains(out, `"kept":1`) {
		t.Error("keep list:", out)
	}
	aged := slices.Clone(rs)
	aged[0].MinAgeHours = 1
	if out := run(clFlagSet{only: "safe1"}, aged, clEnv{}); !strings.Contains(out, `"recent":1`) {
		t.Error("age filter:", out)
	}
	if left := clFiles(root, "safe1", "unsafe1", "adm", "app"); len(left) != 4 {
		t.Errorf("a guard did not hold, left=%v", left)
	}
	// Dry: a denied folder must not be counted.
	bad := []clRule{{ID: "bad", Name: "Bad", Kind: "dir", Paths: []string{"%USERPROFILE%"}, Safe: true}}
	var buf bytes.Buffer
	clCleanWith(&buf, clFlagSet{only: "bad", json: true}, bad, clEnv{})
	if !strings.Contains(buf.String(), `"denied":1`) || !strings.Contains(buf.String(), `"files":0`) {
		t.Error("deny list:", buf.String())
	}
}

func TestClean_SelectRecycle(t *testing.T) { // CV-CLEAN-20 AC7
	calls := clFakeRecycle(t, nil)
	local, _ := clSandbox(t)
	f := filepath.Join(local, "App", "Cache", "f.bin")
	clWrite(t, f, "12345")
	root := t.TempDir()
	rs := clRulesFor(t, root)
	clCleanWith(&bytes.Buffer{}, clFlagSet{yes: true, all: true, recycle: true, only: "detected"}, rs, clEnv{Elevated: true})
	if len(*calls) != 1 || (*calls)[0][0] != f || len(clFiles(root, "safe1", "unsafe1", "adm", "app")) != 4 {
		t.Errorf("calls=%v", *calls)
	}
}

// A rule that is left out keeps its folders: the detected search and the Chromium rule would clean them
// without the running-app and age checks of that rule.
func TestClean_SelectLeftOutFolders(t *testing.T) { // CV-CLEAN-20 AC2, AC7
	app, _, chromium := chromiumEnv(t)
	mkChromium(t, filepath.Join(app, "Foo"))
	f := filepath.Join(app, "Foo", "GPUCache", "data_0")
	foo := clRule{ID: "foo", Name: "Foo", Kind: "dir", Paths: []string{filepath.Join(app, "Foo")}, Safe: true,
		Each: []string{"Cache", "Code Cache", "GPUCache", "Crashpad"}, Exes: []string{"cvtest-foo.exe"}}
	notSafe := foo
	notSafe.Safe = false
	env := clEnv{Elevated: true, Running: map[string]bool{"cvtest-foo.exe": true}}
	for _, c := range []struct {
		f    clFlagSet
		rule clRule
	}{
		{clFlagSet{skip: "foo"}, foo},
		{clFlagSet{skip: "foo", all: true}, foo},
		{clFlagSet{skip: "foo,chromium-universal-cache", all: true}, foo},
		{clFlagSet{only: "detected", all: true}, foo},
		{clFlagSet{only: "chromium-universal-cache"}, foo},
		{clFlagSet{only: "chromium-universal-cache,foo"}, notSafe},
	} {
		c.f.yes = true
		var buf bytes.Buffer
		clCleanWith(&buf, c.f, []clRule{chromium, c.rule}, env) // user rules come after the built-in ones
		if !clExists(f) {
			t.Fatalf("%+v: folder of the rule foo cleaned\n%s", c.f, buf.String())
		}
	}
}

func TestClean_SelectExitCodes(t *testing.T) { // CV-CLEAN-20 AC1, AC6
	// Every folder that a built-in rule can name is in the sandbox: a broken check must not clean real folders.
	home := t.TempDir()
	local, _ := clSandbox(t)
	for _, v := range []string{"TEMP", "TMP", "USERPROFILE", "WINDIR", "PROGRAMDATA", "CLEANVIBE_HOME"} {
		d := filepath.Join(home, v)
		os.MkdirAll(d, 0o755) // the child needs its temp folder
		clSetenv(t, v, d)
	}
	npm, pip := filepath.Join(local, "npm-cache", "f.bin"), filepath.Join(local, "pip", "Cache", "f.bin")
	clWrite(t, npm, "12345")
	clWrite(t, pip, "12345")
	for _, c := range []struct{ cmd, args, want string }{
		{"clean", "--yes --only no-such-rule", `"no-such-rule"`},
		{"clean", "--yes --only npm-cache,no-such-rule", `"no-such-rule"`},
		{"clean", "--yes --skip no-such-rule", `"no-such-rule"`},
		{"clean", "--yes --only NPM-cache", `"NPM-cache"`},
		{"clean", "--yes --only", "--only needs"},
		{"clean", "--only --yes", "--only needs"},
		{"clean", "--yes --skip", "--skip needs"},
		{"clean", "--yes --only npm-cache,", "empty rule id"},
		{"clean", "--yes --skip ,", "empty rule id"},
		{"clean", "--yes --all --recycle --only npm-cache", "--recycle applies only"},
		{"clean", "--yes --all --recycle --skip detected", "--recycle applies only"},
		{"scan", "--only no-such-rule", `"no-such-rule"`},
		{"scan", "--skip", "--skip needs"},
	} {
		code, out := clChild(t, c.cmd, c.args)
		if code != 2 || !strings.Contains(out, c.want) {
			t.Errorf("%s %s: code=%d, want 2 and %q\n%s", c.cmd, c.args, code, c.want, out)
		}
		if !clExists(npm) || !clExists(pip) {
			t.Fatalf("%s %s deleted files", c.cmd, c.args)
		}
	}
	// The same sandbox with a good id: only that rule runs.
	if code, out := clChild(t, "clean", "--yes --only npm-cache"); code != 0 || clExists(npm) || !clExists(pip) {
		t.Errorf("good id: code=%d\n%s", code, out)
	}
	if code, out := clChild(t, "scan", "--only pip-cache"); code != 0 || !strings.Contains(out, "pip cache") || strings.Count(out, "owner:") != 1 {
		t.Errorf("scan: code=%d\n%s", code, out)
	}
}
