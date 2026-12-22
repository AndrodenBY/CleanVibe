//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type corralReport struct {
	Clusters []corralJSONCluster
	DryRun   *bool `json:"dry_run"`
	Moves    []corralJSONMove
	ID       string
	State    string
	Healed   []healChange
	Warnings []string
	Error    string
}

// parseCorral fails when out is not exactly one JSON object with a warnings list.
func parseCorral(t *testing.T, out string) (r corralReport) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, out)
	}
	if r.Warnings == nil {
		t.Errorf("warnings is not a list: %s", out)
	}
	return
}

func corralJSONRun(t *testing.T, args ...string) (corralReport, string, error) {
	t.Helper()
	out, err := runCorral(append(args, "--json")...)
	r := parseCorral(t, out)
	if (err == nil) != (r.Error == "") || err != nil && err.Error() != r.Error {
		t.Errorf("error field %q, returned error %v", r.Error, err)
	}
	return r, out, err
}

func fakeRoots(t *testing.T, note string, roots ...string) {
	t.Helper()
	old := corralRootsFn
	corralRootsFn = func(w io.Writer) []string { fmt.Fprint(w, note); return roots }
	t.Cleanup(func() { corralRootsFn = old })
}

// AC1
func TestCorral_JSON_Scan(t *testing.T) {
	root, items := corralRoot(t, 8) // more than the 6 names that the text shows
	fakeRoots(t, "roots file: refused X\n", root, filepath.Join(root, "missing"))
	r, _, err := corralJSONRun(t, "--scan")
	if err != nil || len(r.Clusters) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	c := r.Clusters[0]
	if c.Root != root || c.Name != "Foo" || len(c.Items) != len(items) || c.Score < 2 || len(c.Reasons) == 0 {
		t.Errorf("cluster %+v", c)
	}
	if len(r.Warnings) != 2 || r.Warnings[0] != "roots file: refused X" || !strings.Contains(r.Warnings[1], "cannot be read") {
		t.Errorf("warnings %q", r.Warnings)
	}
	fakeRoots(t, "", t.TempDir())
	if _, out, _ := corralJSONRun(t, "--scan"); !strings.Contains(out, `"clusters":[]`) {
		t.Errorf("no cluster: %s", out)
	}
}

// AC2 + AC3 (undo)
func TestCorral_JSON_ClusterAndUndo(t *testing.T) {
	isolate(t)
	root, items := corralRoot(t, 4)
	r, _, err := corralJSONRun(t, "--cluster", "Foo", "--root", root)
	if err != nil || r.DryRun == nil || !*r.DryRun || len(r.Moves) != len(items) || r.State != "" {
		t.Fatalf("dry run %+v %v", r, err)
	}
	allIn(t, root, items)
	r, _, err = corralJSONRun(t, "--cluster", "Foo", "--root", root, "--yes")
	if err != nil || r.DryRun == nil || *r.DryRun || len(r.Moves) != len(items) || r.State != stDone || r.ID == "" {
		t.Fatalf("real run %+v %v", r, err)
	}
	for _, m := range r.Moves {
		if exists(m.From) || !exists(m.To) {
			t.Errorf("move not on disk: %+v", m)
		}
	}
	u, _, err := corralJSONRun(t, "--undo", r.ID)
	if err != nil || u.ID != r.ID || u.State != stUndone {
		t.Fatalf("undo %+v %v", u, err)
	}
	allIn(t, root, items)
}

// AC2: the MSI warning is data.
func TestCorral_JSON_MSIWarning(t *testing.T) {
	isolate(t)
	root, items := corralRoot(t, 2)
	msiPathsFn = func(map[string]bool) map[string][]string { // corralRoot restores it
		return map[string][]string{"{11111111-1111-1111-1111-111111111111}": {filepath.Join(root, items[1]), filepath.Join(root, items[2])}}
	}
	readEntriesFn = func() []rawEntry {
		return []rawEntry{{Name: "Msi", UninstallString: "MsiExec.exe /X{11111111-1111-1111-1111-111111111111}"}}
	}
	r, _, err := corralJSONRun(t, "--cluster", "Msi", "--root", root, "--yes")
	if err != nil || len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "this app is MSI-managed") {
		t.Fatalf("%+v %v", r, err)
	}
}

// AC3 (heal): id, state, the healed values and a warning for the value that could not change.
func TestCorral_JSON_Heal(t *testing.T) {
	_, _, _, _, rec := healSetup(t)
	o := healSetReg
	healSetReg = func(hive, key, name string, typ uint32, val string) error {
		if strings.HasSuffix(key, `\Ro`) {
			return errors.New("access denied")
		}
		return o(hive, key, name, typ, val)
	}
	t.Cleanup(func() { healSetReg = o })
	r, out, err := corralJSONRun(t, "--heal")
	if err != nil || r.ID != rec.ID || r.State != stDone || len(r.Healed) != 3 {
		t.Fatalf("%v %s", err, out)
	}
	if !strings.Contains(strings.Join(r.Warnings, "|"), "not changed: access denied") {
		t.Errorf("warnings %q", r.Warnings)
	}
	if strings.Contains(out, `"data"`) {
		t.Error("shortcut bytes in the output")
	}
	if rs, _ := loadCorrals(); len(rs[0].Heal) != 3 || rs[0].Heal[0].Data == "" {
		t.Error("journal lost the old shortcut bytes")
	}
}

// AC4: every failure gives one object with the same error as the text run.
func TestCorral_JSON_Failures(t *testing.T) {
	isolate(t)
	root, items := corralRoot(t, 4)
	fakeRoots(t, "", root)
	for _, args := range [][]string{
		{}, {"--scan", "x"}, {"--cluster"}, {"--cluster", "Nope"}, {"--cluster", "Foo", "--into", `..\x`},
		{"--heal"}, {"--heal", "a", "b"}, {"--undo"}, {"--undo", "nope"},
	} {
		_, want := runCorral(args...)
		r, out, err := corralJSONRun(t, args...)
		if err == nil || want == nil || err.Error() != want.Error() {
			t.Errorf("%v: json error %v, text error %v", args, err, want)
		}
		if len(args) > 0 && args[0] == "--cluster" && (r.DryRun == nil || r.Moves == nil) {
			t.Errorf("%v: fields missing: %s", args, out)
		}
	}
	lockOpen(t, filepath.Join(root, items[len(items)-1]))
	fakeRM(t, nil, nil)
	r, _, err := corralJSONRun(t, "--cluster", "Foo", "--yes")
	if err == nil || r.State != stRolledBack || *r.DryRun {
		t.Fatalf("rollback %+v %v", r, err)
	}
	allIn(t, root, items)
}

// AC5: the exact text without --json, also after a --json run in the same process.
func TestCorral_JSON_TextUnchanged(t *testing.T) {
	isolate(t)
	root, items := corralRoot(t, 2)
	fakeRoots(t, "note\n", root, filepath.Join(root, "missing"))
	corralJSONRun(t, "--scan")
	check := func(want string, args ...string) {
		t.Helper()
		if out, err := runCorral(args...); err != nil || out != want {
			t.Errorf("%v: %v\ngot  %q\nwant %q", args, err, out, want)
		}
	}
	cl, _ := scanRoot(root)
	check(fmt.Sprintf("note\nroot %s: 1 cluster(s)\n  [score %d] Foo: 3 item(s)\n      reasons: %s\n      items: %s\nroot %s skipped: cannot be read\n",
		root, cl[0].Score, strings.Join(cl[0].Reasons, "; "), itemList(cl[0].Items), filepath.Join(root, "missing")), "--scan")
	plan := fmt.Sprintf("corral Foo: 3 item(s) from %s into Foo\\\n", canonOrRaw(root))
	for _, n := range items {
		plan += "  " + n + "\n"
	}
	check(plan+"dry run, nothing moved. Add --yes to move.\n", "--cluster", "Foo", "--root", root)
	out, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	rs, _ := loadCorrals()
	want := plan + fmt.Sprintf("done. 3 item(s) are in %s. Undo: cleanvibe corral --undo %s\n", filepath.Join(rs[0].Root, "Foo"), rs[0].ID)
	if err != nil || out != want {
		t.Errorf("%v\ngot  %q\nwant %q", err, out, want)
	}
	check(fmt.Sprintf("undone. 3 item(s) are back in %s\n", rs[0].Root), "--undo")
}

// AC4 with the real exe: exit code as in text mode, and stdout holds only the object,
// also when a crashed run is recovered first (that code prints to os.Stdout in text mode).
func TestCorral_JSON_E2E_StdoutAndExitCode(t *testing.T) {
	e, root, names := corralE2E(t)
	run := func(args ...string) (corralReport, int) {
		t.Helper()
		c := exec.Command(e2eBinary(t), append(args, "--json")...)
		c.Env = append(os.Environ(), "LOCALAPPDATA="+e.local)
		var so bytes.Buffer
		c.Stdout = &so
		c.Run() // ignored: the exit code is the result
		return parseCorral(t, so.String()), c.ProcessState.ExitCode()
	}
	if out, code := e.run([]string{"CLEANVIBE_CRASH_AT=corral-item-2"}, corralArgs(root, "--yes")...); code != 3 {
		t.Fatalf("crash hook did not fire (%d): %s", code, out)
	}
	r, code := run("corral", "--undo") // rolls the crashed run back, then finds nothing to undo
	if code != 1 || r.Error == "" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "recovering unfinished corral") {
		t.Errorf("code %d %+v", code, r)
	}
	allIn(t, root, names)
	if _, textCode := e.run(nil, "corral", "--undo"); textCode != code {
		t.Errorf("exit code %d with --json, %d without", code, textCode)
	}
	if r, code = run(corralArgs(root, "--yes")...); code != 0 || r.State != stDone {
		t.Errorf("code %d %+v", code, r)
	}
	if r, code = run("corral", "--undo"); code != 0 || r.State != stUndone {
		t.Errorf("code %d %+v", code, r)
	}
}
