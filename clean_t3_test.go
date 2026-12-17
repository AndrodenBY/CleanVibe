//go:build windows

package main

// Unit tests for CV-CLEAN-T5 (output, flags, JSON, admin, default), T7 (embedded rules), T8 (recycle),
// CV-SCAN-T1 (detected folders, scan walk) and CV-SCAN-T2 (scan output).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ---- helpers ----

// clSandbox points LOCALAPPDATA and APPDATA at empty temp folders, so detected-folder walks never see real data.
func clSandbox(t *testing.T) (local, roam string) {
	t.Helper()
	root := t.TempDir()
	local, roam = filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	os.MkdirAll(local, 0o755)
	os.MkdirAll(roam, 0o755)
	clSetenv(t, "LOCALAPPDATA", local)
	clSetenv(t, "APPDATA", roam)
	return
}

func clRulesFor(t *testing.T, root string) []clRule {
	t.Helper()
	t.Setenv("CVT", root)
	rs, err := clParseRules([]byte(`[
	{"id":"safe1","name":"Safe One","kind":"dir","paths":["%CVT%\\safe1"],"safe":true},
	{"id":"unsafe1","name":"Unsafe One","kind":"dir","paths":["%CVT%\\unsafe1"],"safe":false},
	{"id":"adm","name":"Admin One","kind":"dir","paths":["%CVT%\\adm"],"safe":true,"admin":true},
	{"id":"app","name":"App One","kind":"dir","paths":["%CVT%\\app"],"safe":true,"exes":["cvtest-app.exe"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"safe1", "unsafe1", "adm", "app"} {
		clWrite(t, filepath.Join(root, d, "f.bin"), "12345")
	}
	return rs
}

func clFiles(root string, names ...string) (left []string) {
	for _, n := range names {
		if clExists(filepath.Join(root, n, "f.bin")) {
			left = append(left, n)
		}
	}
	return
}

// CV-QA-7: was TestCleanHelperProcess.
func TestClean_HelperProcess(t *testing.T) {
	cmd := os.Getenv("CLEANVIBE_TEST_HELPER")
	if cmd == "" {
		return // normal test run: only the parent test starts this helper
	}
	args := strings.Fields(os.Getenv("CLEANVIBE_TEST_ARGS"))
	if cmd == "clean" {
		cleanCmd(args)
	} else {
		scanCmd(args)
	}
	os.Exit(0)
}

// clChild runs cleanCmd or scanCmd in a child process and returns its exit code and output.
func clChild(t *testing.T, cmd, args string) (int, string) {
	t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^TestClean_HelperProcess$")
	c.Env = append(os.Environ(), "CLEANVIBE_TEST_HELPER="+cmd, "CLEANVIBE_TEST_ARGS="+args)
	out, err := c.CombinedOutput()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

// ---- CV-CLEAN-T5 ----

// CV-QA-7: was TestCleanT5_Flags.
func TestClean_T5_Flags(t *testing.T) {
	for _, c := range []struct {
		args string
		want clFlagSet
	}{
		{"", clFlagSet{}}, {"--yes", clFlagSet{yes: true}}, {"--all", clFlagSet{all: true}}, {"--json", clFlagSet{json: true}},
		{"--verbose", clFlagSet{verbose: true}}, {"--recycle", clFlagSet{recycle: true}},
		{"--yes --all --json --verbose --recycle", clFlagSet{yes: true, all: true, json: true, verbose: true, recycle: true}}, {"--yes --yes", clFlagSet{yes: true}},
	} {
		c := c
		pos(t, fmt.Sprintf("flags %q => parsed", c.args), func(t *testing.T) {
			f, err := clFlags(strings.Fields(c.args))
			if err != nil || f != c.want {
				t.Errorf("%+v %v", f, err)
			}
		})
	}
	for _, a := range []string{"--nope", "--YES", "-y", "--yes=true", "yes", "--json --bogus", "--"} {
		a := a
		neg(t, fmt.Sprintf("flags %q => error", a), func(t *testing.T) {
			if _, err := clFlags(strings.Fields(a)); err == nil {
				t.Error("accepted")
			}
		})
	}
	neg(t, "empty string argument => error", func(t *testing.T) {
		if _, err := clFlags([]string{""}); err == nil {
			t.Error("accepted")
		}
	})
}

// CV-QA-7: was TestCleanT5_ExitCodeOnBadFlag.
func TestClean_T5_ExitCodeOnBadFlag(t *testing.T) {
	for _, c := range []struct{ cmd, args string }{
		{"clean", "--bogus"}, {"clean", "--YES"}, {"clean", "--yes --nope"}, {"scan", "--bogus"},
		{"scan", "--yes"}, {"scan", "--all"}, {"scan", "--recycle"}, {"scan", "--verbose"},
		{"clean", "--recycle --yes"}, {"clean", "--recycle"},
	} {
		c := c
		neg(t, fmt.Sprintf("%s %s => exit code 2, usage printed, no work done", c.cmd, c.args), func(t *testing.T) {
			code, out := clChild(t, c.cmd, c.args)
			if code != 2 || !strings.Contains(out, "CleanVibe") || !strings.Contains(out, "error:") {
				t.Errorf("code=%d out=%s", code, out)
			}
		})
	}
}

// CV-QA-7: was TestCleanT5_DefaultSafeOnlyAndAll.
func TestClean_T5_DefaultSafeOnlyAndAll(t *testing.T) {
	pos(t, "default run (--yes) => only safe rules run, not-safe rule untouched, footer says so", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		var buf bytes.Buffer
		if err := clCleanWith(&buf, clFlagSet{yes: true}, rs, clEnv{Elevated: true}); err != nil {
			t.Fatal(err)
		}
		left := clFiles(root, "safe1", "unsafe1", "adm", "app")
		if strings.Join(left, ",") != "unsafe1" {
			t.Errorf("left=%v", left)
		}
		if !strings.Contains(buf.String(), "1 not-safe rules and all detected folders are not included") {
			t.Errorf("output:\n%s", buf.String())
		}
	})
	pos(t, "--all --yes => not-safe rule runs too", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true, all: true}, rs, clEnv{Elevated: true})
		if left := clFiles(root, "safe1", "unsafe1", "adm", "app"); len(left) != 0 {
			t.Errorf("left=%v", left)
		}
		if strings.Contains(buf.String(), "not included") {
			t.Error("footer shown with --all")
		}
	})
	neg(t, "dry run => nothing deleted, output says dry run", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{all: true}, rs, clEnv{Elevated: true})
		if len(clFiles(root, "safe1", "unsafe1", "adm", "app")) != 4 {
			t.Error("dry run deleted files")
		}
		if !strings.Contains(buf.String(), "Dry run, nothing deleted") || !strings.Contains(buf.String(), "would free") {
			t.Error(buf.String())
		}
	})
	neg(t, "admin rule, not elevated, real run => skipped, files intact, no error", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		var buf bytes.Buffer
		err := clCleanWith(&buf, clFlagSet{yes: true}, rs, clEnv{})
		if err != nil || !clExists(filepath.Join(root, "adm", "f.bin")) || !strings.Contains(buf.String(), "Admin One: needs admin") {
			t.Errorf("err=%v\n%s", err, buf.String())
		}
	})
	neg(t, "running app, real run => skipped with reason, files intact", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true}, rs, clEnv{Elevated: true, Running: map[string]bool{"cvtest-app.exe": true}})
		if !clExists(filepath.Join(root, "app", "f.bin")) || !strings.Contains(buf.String(), "cvtest-app.exe is running") {
			t.Error(buf.String())
		}
	})
	neg(t, "rule on the profile root, dry run => denied, 0 files", func(t *testing.T) {
		clSandbox(t)
		rs, _ := clParseRules([]byte(`[{"id":"bad","name":"Bad","kind":"dir","paths":["%USERPROFILE%"],"safe":true}]`))
		items := clScanItems(rs, false, nil)
		if len(items) != 1 || items[0].Denied != 1 || items[0].Files != 0 {
			t.Errorf("%+v", items[0].clStats)
		}
	})
}

// CV-QA-7: was TestCleanT5_JSON.
func TestClean_T5_JSON(t *testing.T) {
	decode := func(t *testing.T, s string) map[string]any {
		t.Helper()
		dec := json.NewDecoder(strings.NewReader(s))
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			t.Fatalf("not JSON: %v\n%s", err, s)
		}
		if dec.More() {
			t.Fatal("text after the JSON object")
		}
		return m
	}
	for _, yes := range []bool{false, true} {
		yes := yes
		pos(t, fmt.Sprintf("--json yes=%v => one valid JSON object with dry_run, items, totals", yes), func(t *testing.T) {
			clSandbox(t)
			rs := clRulesFor(t, t.TempDir())
			var buf bytes.Buffer
			clCleanWith(&buf, clFlagSet{yes: yes, json: true}, rs, clEnv{Elevated: false, Running: map[string]bool{"cvtest-app.exe": true}})
			m := decode(t, buf.String())
			if m["dry_run"] != !yes {
				t.Errorf("dry_run=%v", m["dry_run"])
			}
			tot := m["totals"].(map[string]any)
			for _, k := range []string{"bytes", "files", "locked", "errors", "skipped"} {
				if _, ok := tot[k]; !ok {
					t.Errorf("totals lacks %s", k)
				}
			}
			items := m["items"].([]any)
			if len(items) != 3 { // safe1 + skipped adm + skipped app (unsafe1 not included)
				t.Errorf("items=%d", len(items))
			}
			if tot["skipped"].(float64) != 2 {
				t.Errorf("skipped=%v", tot["skipped"])
			}
		})
	}
	pos(t, "--json real run => totals.bytes is the freed size", func(t *testing.T) {
		clSandbox(t)
		rs := clRulesFor(t, t.TempDir())
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true, json: true}, rs, clEnv{Elevated: true})
		if b := decode(t, buf.String())["totals"].(map[string]any)["bytes"].(float64); b != 15 {
			t.Errorf("bytes=%v, want 15 (safe1, adm, app: 5 bytes each)", b)
		}
	})
	neg(t, "--json with no rules => items is [] not null", func(t *testing.T) {
		clSandbox(t)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{json: true}, nil, clEnv{})
		decode(t, buf.String())
		if !strings.Contains(buf.String(), `"items":[]`) {
			t.Error(buf.String())
		}
	})
	neg(t, "--json item whose paths do not exist => paths is [] not null", func(t *testing.T) {
		clSandbox(t)
		rs, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["C:\\cv-no-such-dir"],"safe":true,"admin":true}]`))
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{json: true}, rs, clEnv{})
		if strings.Contains(buf.String(), `"paths":null`) {
			t.Error(buf.String())
		}
	})
	neg(t, "--json prints nothing but JSON (no dry-run text)", func(t *testing.T) {
		clSandbox(t)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{json: true}, clRulesFor(t, t.TempDir()), clEnv{Elevated: true})
		if strings.Contains(buf.String(), "Dry run") || strings.Contains(buf.String(), "would free") {
			t.Error(buf.String())
		}
	})
}

// CV-QA-7: was TestCleanT5_Render.
func TestClean_T5_Render(t *testing.T) {
	full := &clItem{Name: "Full", Kind: "safe", Paths: []string{`C:\p1`, `C:\p2`},
		clStats: clStats{Size: 2048, Files: 3, Locked: 1, Errors: 2, Recent: 4, Kept: 5, Denied: 6, Links: 7, Msgs: []string{`C:\x: boom`}}}
	skipped := &clItem{Name: "Skip me", Skip: "needs admin, run in an elevated terminal"}
	empty := &clItem{Name: "Nothing here"}
	lockedOnly := &clItem{Name: "Only locked", clStats: clStats{Locked: 2}}
	rep := clReport{DryRun: true, Items: []*clItem{full, skipped, empty, lockedOnly}, NotIncluded: 3}
	rep.Totals.Bytes, rep.Totals.Files, rep.Totals.Skipped = 2048, 3, 1
	render := func(rep clReport, f clFlagSet) string {
		var b bytes.Buffer
		clRenderClean(&b, rep, f)
		return b.String()
	}
	has := func(t *testing.T, out string, subs ...string) {
		t.Helper()
		for _, s := range subs {
			if !strings.Contains(out, s) {
				t.Errorf("missing %q in:\n%s", s, out)
			}
		}
	}
	pos(t, "dry run => 'would free' line with size and file count, dry-run footer", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "would free", "2.0 KB", "3 files", "Full", "Dry run, nothing deleted. Use --yes to clean.")
	})
	pos(t, "every note is shown: locked, errors, recent kept, whitelisted, denied, links", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "1 locked", "2 errors", "4 recent kept", "5 whitelisted", "6 denied", "7 links")
	})
	pos(t, "error messages are printed under the item", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), `error: C:\x: boom`)
	})
	pos(t, "item with size 0 but locked files is still shown", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "Only locked")
	})
	pos(t, "not-included footer", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "3 not-safe rules and all detected folders are not included. Use --all.")
	})
	pos(t, "summary line", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "Total: would free 2.0 KB in 3 files. Locked: 0. Errors: 0. Skipped: 1.")
	})
	pos(t, "skipped item => reason shown", func(t *testing.T) {
		has(t, render(rep, clFlagSet{}), "skipped", "Skip me: needs admin")
	})
	pos(t, "--verbose => paths listed", func(t *testing.T) {
		has(t, render(rep, clFlagSet{verbose: true}), `C:\p1`, `C:\p2`)
	})
	// mixed: one rule item (always deleted) and one detected item (recycled with --recycle)
	det := &clItem{Name: `C:\d\Cache`, Kind: "detected", clStats: clStats{Size: 1024, Files: 1}}
	mixed := clReport{DryRun: true, Items: []*clItem{full, det}}
	mixed.Totals.Bytes, mixed.Totals.Recycled, mixed.Totals.Files = 3072, 1024, 4
	pos(t, "--recycle dry run => rule item 'would free', detected item 'would recycle', split total", func(t *testing.T) {
		out := render(mixed, clFlagSet{all: true, recycle: true})
		has(t, out, "Total: would free 2.0 KB (deleted permanently) and would recycle 1.0 KB in 4 files.")
		if !regexp.MustCompile(`(?m)^would free +2\.0 KB .*Full`).MatchString(out) || !regexp.MustCompile(`(?m)^would recycle +1\.0 KB .*Cache`).MatchString(out) {
			t.Error(out)
		}
	})
	pos(t, "--recycle real run => 'freed' for rule item, 'recycled' for detected item, split total", func(t *testing.T) {
		m := mixed
		m.DryRun = false
		out := render(m, clFlagSet{yes: true, all: true, recycle: true})
		has(t, out, "Total: freed 2.0 KB (deleted permanently) and recycled 1.0 KB in 4 files.")
		if !regexp.MustCompile(`(?m)^freed +2\.0 KB .*Full`).MatchString(out) || !regexp.MustCompile(`(?m)^recycled +1\.0 KB .*Cache`).MatchString(out) {
			t.Error(out)
		}
	})
	neg(t, "--recycle, rule items only => no 'recycle' word anywhere", func(t *testing.T) {
		if out := render(rep, clFlagSet{all: true, recycle: true}); strings.Contains(out, "recycle") {
			t.Error(out)
		}
	})
	real := rep
	real.DryRun = false
	pos(t, "real run => 'freed', no dry-run footer", func(t *testing.T) {
		out := render(real, clFlagSet{yes: true})
		has(t, out, "freed", "Total: freed")
		if strings.Contains(out, "Dry run") || strings.Contains(out, "would free") {
			t.Error(out)
		}
	})
	neg(t, "empty item (size 0, nothing counted) => not printed", func(t *testing.T) {
		if strings.Contains(render(rep, clFlagSet{}), "Nothing here") {
			t.Error("printed")
		}
	})
	neg(t, "without --verbose => paths not listed", func(t *testing.T) {
		if strings.Contains(render(rep, clFlagSet{}), `C:\p1`) {
			t.Error("listed")
		}
	})
	neg(t, "NotIncluded 0 => no footer", func(t *testing.T) {
		r := rep
		r.NotIncluded = 0
		if strings.Contains(render(r, clFlagSet{}), "not included") {
			t.Error("footer shown")
		}
	})
	pos(t, "clNotes of a clean item => empty string", func(t *testing.T) {
		if clNotes(&clItem{}) != "" {
			t.Error("not empty")
		}
	})
}

// ---- CV-CLEAN-T7 ----

// CV-QA-7: was TestCleanT7_EmbeddedRules.
func TestRules_CleanT7_EmbeddedRules(t *testing.T) {
	rs := embeddedRules(t)
	known := map[string]bool{"temp": true, "localappdata": true, "appdata": true, "windir": true, "programdata": true, "userprofile": true}
	varRe := regexp.MustCompile(`%([^%]+)%`)
	for _, r := range rs {
		r := r
		pos(t, "rule "+r.ID+" => valid, absolute paths, known variables, safe sub folders", func(t *testing.T) {
			if r.Name == "" || len(r.Paths) == 0 {
				t.Error("name or paths empty")
			}
			for _, p := range r.Paths {
				for _, m := range varRe.FindAllStringSubmatch(p, -1) {
					if !known[strings.ToLower(m[1])] {
						t.Errorf("unknown variable %s in %s", m[1], p)
					}
				}
				if !strings.HasPrefix(p, "%") {
					t.Errorf("path does not start with a variable: %s", p)
				}
				if strings.Contains(p, "..") || strings.HasSuffix(p, `\`) {
					t.Errorf("odd path %s", p)
				}
				if x, ok := clExpand(p); ok && !filepath.IsAbs(x) {
					t.Errorf("expanded path not absolute: %s", x)
				}
			}
			for _, e := range r.Each {
				if e == "" || strings.ContainsAny(e, `\/:`) || strings.Contains(e, "..") {
					t.Errorf("bad each entry %q", e)
				}
			}
			for _, e := range r.Exes {
				if !strings.HasSuffix(strings.ToLower(e), ".exe") {
					t.Errorf("exe %q", e)
				}
			}
			low := strings.ToLower(strings.Join(r.Paths, ";"))
			sys := strings.Contains(low, "%windir%") || strings.Contains(low, "%programdata%")
			if sys != r.Admin {
				t.Errorf("admin=%v but system path=%v", r.Admin, sys)
			}
		})
	}
	pos(t, "rule ids are unique and kinds valid (parse accepts the embedded file)", func(t *testing.T) {
		if _, err := clParseRules(clRulesJSON); err != nil {
			t.Error(err)
		}
	})
	pos(t, "required ids exist", func(t *testing.T) {
		have := map[string]bool{}
		for _, r := range rs {
			have[r.ID] = true
		}
		for _, id := range []string{"temp-user", "temp-windows", "windows-update", "thumbnails", "wer-user", "wer-system", "crash-dumps", "chrome", "edge", "firefox", "code", "discord", "slack"} {
			if !have[id] {
				t.Errorf("missing %s", id)
			}
		}
	})
	pos(t, "every rule path is allowed by the deny list (no rule targets a protected folder)", func(t *testing.T) {
		for _, r := range rs {
			for _, p := range r.Paths {
				base, ok := clExpand(p)
				if !ok {
					continue
				}
				subs := r.Each
				if len(subs) == 0 {
					subs = []string{""}
				}
				for _, s := range subs {
					if full := strings.ReplaceAll(filepath.Join(base, s), "*", "x"); clDenied(full) {
						t.Errorf("%s: %s", r.ID, full)
					}
				}
			}
		}
	})
	for _, bad := range []string{"cookies", "history", "login data", "web data", "passwords", "bookmarks", "favicons", "extensions\\"} {
		bad := bad
		neg(t, "no rule touches "+bad+" => none found", func(t *testing.T) {
			for _, r := range rs {
				for _, x := range append(append([]string{}, r.Paths...), r.Each...) {
					if strings.Contains(strings.ToLower(x), bad) {
						t.Errorf("%s: %s", r.ID, x)
					}
				}
			}
		})
	}
	neg(t, "not-safe rules name their cost in the rule name", func(t *testing.T) {
		for _, r := range rs {
			if !r.Safe && !strings.Contains(r.Name, "re-download") {
				t.Errorf("%s: not safe but no reason in name", r.ID)
			}
		}
	})
	neg(t, "browser and Electron rules all list an exe (never cleaned while running)", func(t *testing.T) {
		for _, r := range rs {
			if (strings.Contains(r.Name, "Electron") || strings.Contains(r.Name, "Chrome") || strings.Contains(r.Name, "Edge") || strings.Contains(r.Name, "Firefox")) && len(r.Exes) == 0 {
				t.Errorf("%s has no exes", r.ID)
			}
		}
	})
}

// ---- CV-CLEAN-T8 ----

func clFakeRecycle(t *testing.T, fail error) *[][]string {
	t.Helper()
	var calls [][]string
	old := clRecycleFn
	clRecycleFn = func(p []string) error {
		calls = append(calls, append([]string{}, p...))
		return fail
	}
	t.Cleanup(func() { clRecycleFn = old })
	return &calls
}

// CV-QA-7: was TestCleanT8_Recycle.
func TestClean_T8_Recycle(t *testing.T) {
	detectedTree := func(t *testing.T) (local, f string) {
		local, _ = clSandbox(t)
		f = filepath.Join(local, "App", "Cache", "f.bin")
		clWrite(t, f, "12345")
		return
	}
	pos(t, "--all --recycle --yes => detected files go to the recycler, not deleted by the tool", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		_, f := detectedTree(t)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true, all: true, recycle: true}, nil, clEnv{Elevated: true})
		if len(*calls) != 1 || (*calls)[0][0] != f || !clExists(f) {
			t.Errorf("calls=%v\n%s", *calls, buf.String())
		}
		if !strings.Contains(buf.String(), "recycled") {
			t.Error(buf.String())
		}
	})
	pos(t, "700 files => batches of 300, 300, 100", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		d := filepath.Join(t.TempDir(), "d")
		for i := 0; i < 700; i++ {
			clWrite(t, filepath.Join(d, fmt.Sprintf("f%03d", i)), "x")
		}
		it := &clItem{Paths: []string{d}, mode: "dir"}
		st := it.run(false, true, nil)
		if len(*calls) != 3 || len((*calls)[0]) != 300 || len((*calls)[1]) != 300 || len((*calls)[2]) != 100 || st.Files != 700 || st.Size != 700 {
			t.Errorf("batches=%d %+v", len(*calls), st)
		}
	})
	pos(t, "known rule with --recycle => deleted for real, recycler not used", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		clCleanWith(&bytes.Buffer{}, clFlagSet{yes: true, all: true, recycle: true}, rs, clEnv{Elevated: true})
		if len(*calls) != 0 || len(clFiles(root, "safe1")) != 0 {
			t.Errorf("calls=%v", *calls)
		}
	})
	pos(t, "junction child in recycle mode => link removed, not sent to recycler, target intact", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		root := t.TempDir()
		clWrite(t, filepath.Join(root, "target", "keep"), "x")
		clWrite(t, filepath.Join(root, "d", "a"), "x")
		clJunction(t, filepath.Join(root, "d", "jn"), filepath.Join(root, "target"))
		it := &clItem{Paths: []string{filepath.Join(root, "d")}, mode: "dir"}
		it.run(false, true, nil)
		if clExists(filepath.Join(root, "d", "jn")) || !clExists(filepath.Join(root, "target", "keep")) || len(*calls) != 1 || len((*calls)[0]) != 1 {
			t.Errorf("calls=%v", *calls)
		}
	})
	pos(t, "folder structure stays after recycle", func(t *testing.T) {
		clFakeRecycle(t, nil)
		_, f := detectedTree(t)
		clCleanWith(&bytes.Buffer{}, clFlagSet{yes: true, all: true, recycle: true}, nil, clEnv{})
		if !clExists(filepath.Dir(f)) {
			t.Error("folder removed")
		}
	})
	neg(t, "--recycle without --all => detected folders not scanned, recycler not called", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		_, f := detectedTree(t)
		clCleanWith(&bytes.Buffer{}, clFlagSet{yes: true, recycle: true}, nil, clEnv{})
		if len(*calls) != 0 || !clExists(f) {
			t.Errorf("calls=%v", *calls)
		}
	})
	neg(t, "clean --recycle without --all => exit 2 with the reason, nothing done", func(t *testing.T) {
		code, out := clChild(t, "clean", "--recycle --yes")
		if code != 2 || !strings.Contains(out, "--recycle applies only to detected folders (add --all") {
			t.Errorf("code=%d out=%s", code, out)
		}
	})
	pos(t, "--all --recycle --yes --json => totals.recycled_bytes added, bytes still the full total", func(t *testing.T) {
		clFakeRecycle(t, nil)
		detectedTree(t)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true, all: true, recycle: true, json: true}, nil, clEnv{Elevated: true})
		var r struct {
			Totals struct {
				Bytes    int64 `json:"bytes"`
				Recycled int64 `json:"recycled_bytes"`
			} `json:"totals"`
		}
		if err := json.Unmarshal(buf.Bytes(), &r); err != nil || r.Totals.Bytes != 5 || r.Totals.Recycled != 5 {
			t.Errorf("err=%v %+v\n%s", err, r, buf.String())
		}
	})
	neg(t, "detected folder of a running app => skipped with reason, files intact", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		_, f := detectedTree(t)
		old := clOwnerExesFn
		clOwnerExesFn = func(p string) []string {
			if strings.EqualFold(p, filepath.Dir(f)) {
				return []string{"cvtest-owner.exe"}
			}
			return nil
		}
		t.Cleanup(func() { clOwnerExesFn = old })
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{yes: true, all: true, recycle: true}, nil, clEnv{Elevated: true, Running: map[string]bool{"cvtest-owner.exe": true}})
		if len(*calls) != 0 || !clExists(f) || !strings.Contains(buf.String(), "cvtest-owner.exe is running") {
			t.Errorf("calls=%v\n%s", *calls, buf.String())
		}
	})
	neg(t, "dry run with --all --recycle => recycler not called, 'would recycle'", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		detectedTree(t)
		var buf bytes.Buffer
		clCleanWith(&buf, clFlagSet{all: true, recycle: true}, nil, clEnv{})
		if len(*calls) != 0 || !strings.Contains(buf.String(), "would recycle") {
			t.Errorf("calls=%v\n%s", *calls, buf.String())
		}
	})
	neg(t, "whitelisted file => not sent to recycler", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "keep.txt"), "x")
		clWrite(t, filepath.Join(d, "go.txt"), "x")
		it := &clItem{Paths: []string{d}, mode: "dir"}
		it.run(false, true, []string{filepath.Join(d, "keep.txt")})
		if len(*calls) != 1 || len((*calls)[0]) != 1 || filepath.Base((*calls)[0][0]) != "go.txt" {
			t.Errorf("calls=%v", *calls)
		}
	})
	neg(t, "recycler fails => Errors=1, message kept, nothing counted as freed", func(t *testing.T) {
		clFakeRecycle(t, errors.New("shell said no"))
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "12345")
		st := (&clItem{Paths: []string{d}, mode: "dir"}).run(false, true, nil)
		if st.Errors != 1 || st.Files != 0 || st.Size != 0 || len(st.Msgs) != 1 || !strings.Contains(st.Msgs[0], "shell said no") {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "recent file with age rule => not sent to recycler", func(t *testing.T) {
		calls := clFakeRecycle(t, nil)
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "fresh"), "x")
		(&clItem{Paths: []string{d}, mode: "dir", minAge: 3600e9}).run(false, true, nil)
		if len(*calls) != 0 {
			t.Errorf("calls=%v", *calls)
		}
	})
	t.Run("pos/real Recycle Bin (only when CLEANVIBE_TEST_RECYCLE=1) => files leave the folder", func(t *testing.T) {
		if os.Getenv("CLEANVIBE_TEST_RECYCLE") != "1" {
			t.Skip("set CLEANVIBE_TEST_RECYCLE=1 to send two temp files to the real Recycle Bin")
		}
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a.txt"), "recycle-test-a")
		clWrite(t, filepath.Join(d, "b.txt"), "recycle-test-b")
		st := (&clItem{Paths: []string{d}, mode: "dir"}).run(false, true, nil)
		if clExists(filepath.Join(d, "a.txt")) || clExists(filepath.Join(d, "b.txt")) || st.Files != 2 {
			t.Errorf("%+v", st)
		}
	})
}

// ---- CV-SCAN-T1 ----

// CV-QA-7: was TestScanT1_Detected.
func TestScan_T1_Detected(t *testing.T) {
	mkdirs := func(t *testing.T, root string, dirs ...string) {
		for _, d := range dirs {
			clWrite(t, filepath.Join(root, d, "f.bin"), "12345")
		}
	}
	names := func(items []*clItem, root string) string {
		var n []string
		for _, it := range items {
			n = append(n, strings.TrimPrefix(it.Name, root+`\`))
		}
		return strings.Join(n, "|")
	}
	pos(t, "Cache, Logs, Temp, GPUCache, Code Cache, CrashDumps, tmp in Local => all found", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Cache`, `A\Logs`, `B\Temp`, `B\GPUCache`, `C\Code Cache`, `C\CrashDumps`, `D\tmp`)
		if got := clDetectItems(nil, nil); len(got) != 7 {
			t.Errorf("%d: %s", len(got), names(got, local))
		}
	})
	pos(t, "folders in Roaming too", func(t *testing.T) {
		_, roam := clSandbox(t)
		mkdirs(t, roam, `App\Cache`)
		if got := clDetectItems(nil, nil); len(got) != 1 {
			t.Errorf("%d", len(got))
		}
	})
	pos(t, "name match ignores case (cAcHe, LOGS)", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\cAcHe`, `A\LOGS`)
		if got := clDetectItems(nil, nil); len(got) != 2 {
			t.Errorf("%d", len(got))
		}
	})
	pos(t, "spaces and unicode in the parent path", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `Mý App 文件\Cache`)
		if got := clDetectItems(nil, nil); len(got) != 1 || got[0].Size != 5 {
			t.Errorf("%d", len(got))
		}
	})
	pos(t, "found folder is not entered again (Cache\\Cache counted once, size includes both)", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Cache`, `A\Cache\Cache`)
		got := clDetectItems(nil, nil)
		if len(got) != 1 || got[0].Size != 10 {
			t.Errorf("%d %v", len(got), got)
		}
	})
	pos(t, "folder at depth 6 below the root => found", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `a\b\c\d\e\Cache`)
		if got := clDetectItems(nil, nil); len(got) != 1 {
			t.Errorf("%d", len(got))
		}
	})
	pos(t, "whitelisted file inside a detected folder => kept and not in the size", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Cache`)
		clWrite(t, filepath.Join(local, `A\Cache\keep.bin`), "123")
		got := clDetectItems(nil, []string{filepath.Join(local, `A\Cache\keep.bin`)})
		if len(got) != 1 || got[0].Size != 5 || got[0].Kept != 1 {
			t.Errorf("%+v", got[0].clStats)
		}
	})
	neg(t, "folder at depth 7 => not found", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `a\b\c\d\e\f\Cache`)
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "empty Cache folder (size 0) => not listed", func(t *testing.T) {
		local, _ := clSandbox(t)
		os.MkdirAll(filepath.Join(local, `A\Cache`), 0o755)
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "folder already covered by a rule path (equal) => not listed again", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Cache`)
		if got := clDetectItems([]string{filepath.Join(local, `A\Cache`)}, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "folder below a rule path => not listed again", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Sub\Cache`)
		if got := clDetectItems([]string{filepath.Join(local, `A`)}, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "folder named Packages => skipped with its content", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `Packages\X\Cache`)
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "similar names (Caches, MyCache, cache.txt as a file) => not found", func(t *testing.T) {
		local, _ := clSandbox(t)
		mkdirs(t, local, `A\Caches`, `A\MyCache`)
		clWrite(t, filepath.Join(local, `A\Cache`), "i am a file")
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "junction to a folder that has Cache => not entered", func(t *testing.T) {
		local, _ := clSandbox(t)
		other := t.TempDir()
		clWrite(t, filepath.Join(other, "Cache", "f"), "12345")
		clJunction(t, filepath.Join(local, "Lnk"), other)
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "junction that is itself named Cache => not listed", func(t *testing.T) {
		local, _ := clSandbox(t)
		other := t.TempDir()
		clWrite(t, filepath.Join(other, "f"), "12345")
		os.MkdirAll(filepath.Join(local, "A"), 0o755)
		clJunction(t, filepath.Join(local, `A\Cache`), other)
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
	neg(t, "LOCALAPPDATA and APPDATA unset => nothing found, current folder is not walked", func(t *testing.T) {
		clSetenv(t, "LOCALAPPDATA", "")
		clSetenv(t, "APPDATA", "")
		wd, _ := os.Getwd()
		os.Chdir(t.TempDir())
		defer os.Chdir(wd)
		clWrite(t, `Cache\f`, "x")
		if got := clDetectItems(nil, nil); len(got) != 0 {
			t.Errorf("%d", len(got))
		}
	})
}

// CV-QA-7: was TestScanT1_ScanItems.
func TestScan_T1_ScanItems(t *testing.T) {
	pos(t, "items are sorted by size, largest first", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		clWrite(t, filepath.Join(root, "unsafe1", "big"), strings.Repeat("x", 1000))
		items := clScanItems(rs, false, nil)
		for i := 1; i < len(items); i++ {
			if items[i].Size > items[i-1].Size {
				t.Errorf("not sorted: %d > %d", items[i].Size, items[i-1].Size)
			}
		}
		if items[0].ID != "unsafe1" {
			t.Errorf("first=%s", items[0].ID)
		}
	})
	pos(t, "scan only counts: every file is still there afterwards", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		clScanItems(rs, true, nil)
		if len(clFiles(root, "safe1", "unsafe1", "adm", "app")) != 4 {
			t.Error("scan deleted files")
		}
	})
	pos(t, "kind is safe or unsafe by the rule flag", func(t *testing.T) {
		clSandbox(t)
		rs := clRulesFor(t, t.TempDir())
		for _, it := range clScanItems(rs, false, nil) {
			if (it.ID == "unsafe1") != (it.Kind == "unsafe") {
				t.Errorf("%s: %s", it.ID, it.Kind)
			}
		}
	})
	neg(t, "rule whose paths do not exist => item with size 0, no error", func(t *testing.T) {
		clSandbox(t)
		rs, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["C:\\cv-no-such-dir-x"],"safe":true}]`))
		items := clScanItems(rs, false, nil)
		if len(items) != 1 || items[0].Size != 0 || items[0].Errors != 0 || len(items[0].Paths) != 0 {
			t.Errorf("%+v", items)
		}
	})
	neg(t, "rule path is a junction => item skipped as link, size 0, target not counted", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		clWrite(t, filepath.Join(root, "target", "big"), strings.Repeat("x", 1<<20))
		clJunction(t, filepath.Join(root, "jn"), filepath.Join(root, "target"))
		t.Setenv("CVT", root)
		rs, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["%CVT%\\jn"],"safe":true}]`))
		items := clScanItems(rs, false, nil)
		if items[0].Skip != "link" || items[0].Size != 0 {
			t.Errorf("skip=%q size=%d", items[0].Skip, items[0].Size)
		}
	})
	neg(t, "detected=false => detected folders are not looked for", func(t *testing.T) {
		local, _ := clSandbox(t)
		clWrite(t, filepath.Join(local, `A\Cache\f`), "x")
		if items := clScanItems(nil, false, nil); len(items) != 0 {
			t.Errorf("%d", len(items))
		}
	})
}

// ---- CV-SCAN-T2 ----

// CV-QA-7: was TestScanT2_Output.
func TestScan_T2_Output(t *testing.T) {
	items := []*clItem{
		{Name: "Big", Kind: "safe", clStats: clStats{Size: 5 << 20, Files: 10}},
		{Name: "Small", Kind: "unsafe", clStats: clStats{Size: 100, Files: 1, Locked: 1}},
		{Name: "Zero", Kind: "safe"},
		{Name: "Admin zero", Kind: "safe", Skip: "needs admin, run in an elevated terminal"},
		{Name: `C:\x\Cache`, Kind: "detected", clStats: clStats{Size: 2048, Files: 2}},
	}
	render := func(its []*clItem) string { var b bytes.Buffer; clRenderScan(&b, its, clEnv{}); return b.String() }
	pos(t, "line shows size, file count, kind and name", func(t *testing.T) {
		out := render(items)
		for _, s := range []string{"5.0 MB", "10 files", "safe", "Big", "unsafe", "detected", `C:\x\Cache`} {
			if !strings.Contains(out, s) {
				t.Errorf("missing %q:\n%s", s, out)
			}
		}
	})
	pos(t, "notes and skip reason are shown", func(t *testing.T) {
		out := render(items)
		if !strings.Contains(out, "1 locked") || !strings.Contains(out, "(needs admin") {
			t.Error(out)
		}
	})
	pos(t, "item with size 0 but a skip reason is still shown", func(t *testing.T) {
		if !strings.Contains(render(items), "Admin zero") {
			t.Error("hidden")
		}
	})
	neg(t, "item with size 0 and no skip reason => hidden", func(t *testing.T) {
		if strings.Contains(render(items), "Zero") && !strings.Contains(render(items), "Admin zero") {
			t.Error("shown")
		}
		if strings.Contains(strings.ReplaceAll(render(items), "Admin zero", ""), "Zero") {
			t.Error("shown")
		}
	})
	neg(t, "no items => no output", func(t *testing.T) {
		if render(nil) != "" {
			t.Error("output")
		}
	})
	pos(t, "clScanWith text mode lists detected folders and rules sorted by size", func(t *testing.T) {
		local, _ := clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		clWrite(t, filepath.Join(local, `App\Cache\f`), strings.Repeat("x", 100))
		var buf bytes.Buffer
		if err := clScanWith(&buf, clFlagSet{}, rs, clEnv{Elevated: true}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		if len(lines) != 5 || !strings.Contains(lines[0], "detected") {
			t.Errorf("%d lines:\n%s", len(lines), buf.String())
		}
	})
	pos(t, "clScanWith --json => one valid JSON object with items", func(t *testing.T) {
		clSandbox(t)
		rs := clRulesFor(t, t.TempDir())
		var buf bytes.Buffer
		clScanWith(&buf, clFlagSet{json: true}, rs, clEnv{})
		var m struct{ Items []map[string]any }
		if err := json.Unmarshal(buf.Bytes(), &m); err != nil || len(m.Items) != 4 {
			t.Errorf("err=%v n=%d\n%s", err, len(m.Items), buf.String())
		}
	})
	pos(t, "scan marks admin and running rules with their reason", func(t *testing.T) {
		clSandbox(t)
		rs := clRulesFor(t, t.TempDir())
		var buf bytes.Buffer
		clScanWith(&buf, clFlagSet{}, rs, clEnv{Running: map[string]bool{"cvtest-app.exe": true}})
		if !strings.Contains(buf.String(), "needs admin") || !strings.Contains(buf.String(), "cvtest-app.exe is running") {
			t.Error(buf.String())
		}
	})
	neg(t, "scan with no rules and no detected folders => --json gives items [] not null", func(t *testing.T) {
		clSandbox(t)
		var buf bytes.Buffer
		clScanWith(&buf, clFlagSet{json: true}, nil, clEnv{})
		if strings.TrimSpace(buf.String()) != `{"items":[]}` {
			t.Error(buf.String())
		}
	})
	neg(t, "scan never deletes", func(t *testing.T) {
		clSandbox(t)
		root := t.TempDir()
		rs := clRulesFor(t, root)
		clScanWith(&bytes.Buffer{}, clFlagSet{}, rs, clEnv{Elevated: true})
		if len(clFiles(root, "safe1", "unsafe1", "adm", "app")) != 4 {
			t.Error("files deleted by scan")
		}
	})
}

// CV-QA-7: was TestCleanT5_MachineFacts.
func TestClean_T5_MachineFacts(t *testing.T) {
	pos(t, "clEnvNow => process list found, keep file path under %APPDATA%\\CleanVibe", func(t *testing.T) {
		env := clEnvNow()
		if env.RunErr != nil || len(env.Running) == 0 {
			t.Errorf("%+v", env.RunErr)
		}
		_ = clElevated() // true or false, both are valid; must not panic
		if !strings.HasSuffix(clKeepFile(), `CleanVibe\keep.txt`) {
			t.Error(clKeepFile())
		}
	})
}
