//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-QA-7: was TestPlanRunningAndAdmin.
func TestClean_PlanRunningAndAdmin(t *testing.T) { // CV-CLEAN-3, CV-CLEAN-5 AC4
	mk := func(exes ...string) *clItem { return &clItem{Name: "x", Exes: exes} }
	a, b, c := mk("foo.exe"), mk("bar.exe"), mk()
	adm := mk()
	adm.Admin = true
	clPlan([]*clItem{a, b, c, adm}, clEnv{Running: map[string]bool{"foo.exe": true}, Elevated: false})
	if !strings.Contains(a.Skip, "foo.exe is running") || b.Skip != "" || c.Skip != "" || !strings.Contains(adm.Skip, "needs admin") {
		t.Errorf("%q %q %q %q", a.Skip, b.Skip, c.Skip, adm.Skip)
	}
	adm.Skip = ""
	clPlan([]*clItem{adm}, clEnv{Elevated: true})
	if adm.Skip != "" {
		t.Error("elevated admin rule skipped")
	}
	// process list failure: rules with exes skip, others run
	d, e := mk("foo.exe"), mk()
	clPlan([]*clItem{d, e}, clEnv{RunErr: errors.New("boom"), Elevated: true})
	if !strings.Contains(d.Skip, "cannot list processes") || e.Skip != "" {
		t.Errorf("%q %q", d.Skip, e.Skip)
	}
}

// CV-QA-7: was TestProcessesSeesSelf.
func TestClean_ProcessesSeesSelf(t *testing.T) {
	m, err := clProcesses()
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	if !m[strings.ToLower(filepath.Base(exe))] {
		t.Errorf("own process %s not listed", exe)
	}
}

func testRules(t *testing.T) (root string, rules []clRule) {
	root = t.TempDir()
	t.Setenv("CVT", root)
	clWrite(t, filepath.Join(root, "one", "a.bin"), "12345")
	clWrite(t, filepath.Join(root, "one", "s", "b.bin"), "123")
	clWrite(t, filepath.Join(root, "two", "c.bin"), "1234567")
	rs, err := clParseRules([]byte(`[
	{"id":"one","name":"One","kind":"dir","paths":["%CVT%\\one"],"safe":true},
	{"id":"two","name":"Two","kind":"dir","paths":["%CVT%\\two"],"safe":true,"exes":["cvtest-running.exe"]},
	{"id":"adm","name":"Adm","kind":"dir","paths":["%CVT%\\one"],"safe":true,"admin":true},
	{"id":"uns","name":"Uns","kind":"dir","paths":["%CVT%\\uns"],"safe":false}]`))
	if err != nil {
		t.Fatal(err)
	}
	return root, rs
}

// CV-QA-7: was TestDryRunThenRealRun.
func TestClean_DryRunThenRealRun(t *testing.T) { // CV-CLEAN-5 AC1-AC4, CV-CLEAN-6 AC4
	root, rules := testRules(t)
	env := clEnv{Running: map[string]bool{"cvtest-running.exe": true}, Elevated: false}
	f := clFlagSet{}
	clWalks = 0
	items := clScanItems(rules[:3], false, nil)
	clPlan(items, env)
	rep := clExecute(items, f, env)
	if clWalks != 3 {
		t.Errorf("walks=%d, want one per path", clWalks)
	}
	scanWalks := clWalks
	var buf bytes.Buffer
	clRenderClean(&buf, rep, f)
	out := buf.String()
	for _, want := range []string{"would free", "Dry run, nothing deleted", "cvtest-running.exe is running", "needs admin", "One"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry output lacks %q:\n%s", want, out)
		}
	}
	if clWalks != scanWalks {
		t.Error("render walked again")
	}
	if !clExists(filepath.Join(root, "one", "a.bin")) {
		t.Fatal("dry run deleted a file")
	}
	if rep.Totals.Bytes != 8 || rep.Totals.Skipped != 2 {
		t.Errorf("totals %+v", rep.Totals)
	}
	// real run
	f.yes = true
	items = clScanItems(rules[:3], false, nil)
	clPlan(items, env)
	rep = clExecute(items, f, env)
	if clExists(filepath.Join(root, "one", "a.bin")) || !clExists(filepath.Join(root, "two", "c.bin")) {
		t.Error("real run wrong files")
	}
	if rep.Totals.Bytes != 8 || rep.Totals.Files != 2 {
		t.Errorf("real totals %+v", rep.Totals)
	}
	buf.Reset()
	clRenderClean(&buf, rep, f)
	if !strings.Contains(buf.String(), "freed") || strings.Contains(buf.String(), "Dry run") {
		t.Errorf("real output:\n%s", buf.String())
	}
	// JSON
	b, err := json.Marshal(rep)
	var back map[string]any
	if err != nil || json.Unmarshal(b, &back) != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"dry_run", "items", "totals"} {
		if _, ok := back[k]; !ok {
			t.Errorf("json lacks %s", k)
		}
	}
}

// CV-QA-7: was TestFlags.
func TestClean_Flags(t *testing.T) { // CV-CLEAN-5 AC5
	if f, err := clFlags([]string{"--yes", "--json", "--all"}); err != nil || !f.yes || !f.json || !f.all {
		t.Errorf("%+v %v", f, err)
	}
	if _, err := clFlags([]string{"--nope"}); err == nil {
		t.Error("unknown flag accepted")
	}
}

// CV-QA-7: was TestScanRenderSorted.
func TestScan_RenderSorted(t *testing.T) { // CV-SCAN-2 AC1
	_, rules := testRules(t)
	items := clScanItems(rules, false, nil)
	clPlan(items, clEnv{Running: map[string]bool{"cvtest-running.exe": true}})
	var buf bytes.Buffer
	clRenderScan(&buf, items, clEnv{})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], "One") || !strings.Contains(buf.String(), "needs admin") || !strings.Contains(buf.String(), "safe") {
		t.Errorf("scan output:\n%s", buf.String())
	}
	// missing path (rule "uns") must not print an error or a line
	if strings.Contains(buf.String(), "Uns") {
		t.Error("empty rule listed")
	}
}
