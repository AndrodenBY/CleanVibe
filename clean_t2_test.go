//go:build windows

package main

// Unit tests for CV-CLEAN-T2 (rules), T3 (running apps), T4 (locked files, freed size), T6 (age, reuse).

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// CV-QA-7: was TestCleanT2_ParseRules.
func TestClean_T2_ParseRules(t *testing.T) {
	ok := func(name, js string, n int) {
		pos(t, name+" => parsed", func(t *testing.T) {
			rs, err := clParseRules([]byte(js))
			if err != nil || len(rs) != n {
				t.Errorf("n=%d err=%v", len(rs), err)
			}
		})
	}
	bad := func(name, js, want string) {
		neg(t, name+" => error", func(t *testing.T) {
			_, err := clParseRules([]byte(js))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err=%v want %q", err, want)
			}
		})
	}
	ok("one dir rule", `[{"id":"a","name":"A","kind":"dir","paths":["x"]}]`, 1)
	ok("glob rule", `[{"id":"a","name":"A","kind":"glob","paths":["x"]}]`, 1)
	ok("walk rule", `[{"id":"a","name":"A","kind":"walk","paths":["x"]}]`, 1)
	ok("empty list", `[]`, 0)
	ok("all optional fields", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"each":["y"],"safe":true,"admin":true,"exes":["a.exe"],"min_age_hours":1.5}]`, 1)
	ok("unknown extra field ignored", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"future":1}]`, 1)
	ok("unicode and spaces in id, name and path", `[{"id":"ü 1","name":"Ñame 文件","kind":"dir","paths":["C:\\a b\\ü"]}]`, 1)
	ok("two rules, different ids", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"b","name":"B","kind":"dir","paths":["x"]}]`, 2)
	bad("invalid JSON", `not json`, "invalid")
	bad("truncated JSON", `[{"id":"a"`, "unexpected")
	bad("object instead of array", `{"id":"a"}`, "cannot unmarshal")
	bad("UTF-8 BOM in front", "\xef\xbb\xbf[]", "invalid")
	bad("empty input", ``, "unexpected")
	bad("unknown kind", `[{"id":"zz","name":"A","kind":"regex","paths":["x"]}]`, "zz")
	bad("empty kind", `[{"id":"zz","name":"A","kind":"","paths":["x"]}]`, "unknown kind")
	bad("kind in upper case", `[{"id":"zz","name":"A","kind":"DIR","paths":["x"]}]`, "unknown kind")
	bad("missing id", `[{"name":"A","kind":"dir","paths":["x"]}]`, "no id")
	bad("missing name", `[{"id":"a","kind":"dir","paths":["x"]}]`, "needs a name")
	bad("empty paths", `[{"id":"a","name":"A","kind":"dir","paths":[]}]`, "needs a name")
	bad("missing paths", `[{"id":"a","name":"A","kind":"dir"}]`, "needs a name")
	bad("duplicate id", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"a","name":"B","kind":"dir","paths":["y"]}]`, "duplicate id")
	bad("wrong type for safe", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"safe":"yes"}]`, "cannot unmarshal")
	bad("one bad rule among good ones rejects the file", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"b","name":"B","kind":"nope","paths":["x"]}]`, `"b"`)
}

// CV-QA-7: was TestCleanT2_Expand.
func TestClean_T2_Expand(t *testing.T) {
	t.Setenv("CVA", `C:\a`)
	t.Setenv("CVB", `D:\b c`)
	t.Setenv("CVEMPTY", "")
	cases := []struct {
		in, want string
		ok       bool
	}{
		{`%CVA%\x`, `C:\a\x`, true}, {`%cva%\x`, `C:\a\x`, true}, {`%CVA%%CVB%`, `C:\aD:\b c`, true},
		{`pre\%CVA%\mid\%CVB%\end`, `pre\C:\a\mid\D:\b c\end`, true}, {`no vars here`, `no vars here`, true}, {``, ``, true},
		{`%CVNOPE_X%\a`, ``, false}, {`%CVEMPTY%\a`, ``, false}, {`%CVA\a`, ``, false}, {`%%`, ``, false}, {`%CVA%\%CVNOPE_X%`, ``, false},
	}
	for _, c := range cases {
		c := c
		name := fmt.Sprintf("%q => %q/%v", c.in, c.want, c.ok)
		if c.ok {
			pos(t, name, func(t *testing.T) {
				if got, ok := clExpand(c.in); !ok || got != c.want {
					t.Errorf("%q %v", got, ok)
				}
			})
		} else {
			neg(t, name, func(t *testing.T) {
				if _, ok := clExpand(c.in); ok {
					t.Error("expected failure")
				}
			})
		}
	}
}

// CV-QA-7: was TestCleanT2_Units.
func TestClean_T2_Units(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{`UD\Default\Cache`, `UD\Profile 1\Cache`, `UD\Profile 2\Cache`, `UD\Profile 3\Other`, `sp ace\ünï\Cache`} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	clWrite(t, filepath.Join(root, `UD\Profile file`), "x")
	t.Setenv("CVR", root)
	n := func(r clRule) int { return len(r.units()) }
	pos(t, "glob 'Profile *' + each => every matching profile", func(t *testing.T) {
		if got := (clRule{Paths: []string{`%CVR%\UD\Default`, `%CVR%\UD\Profile *`}, Each: []string{"Cache"}}).units(); len(got) != 3 {
			t.Errorf("%v", got)
		}
	})
	pos(t, "each with two subs => both that exist", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\UD\Profile 3`}, Each: []string{"Other", "Cache"}}); got != 1 {
			t.Errorf("%d", got)
		}
	})
	pos(t, "no each => the paths themselves", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\UD\Default`, `%CVR%\UD\Profile 1`}}); got != 2 {
			t.Errorf("%d", got)
		}
	})
	pos(t, "spaces and unicode in path => found", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\sp ace\ünï\Cache`}}); got != 1 {
			t.Errorf("%d", got)
		}
	})
	pos(t, "same path twice, different case => once", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\UD\Default`, strings.ToUpper(root) + `\ud\default`}}); got != 1 {
			t.Errorf("%d", got)
		}
	})
	pos(t, "'?' wildcard", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\UD\Profile ?`}}); got != 3 {
			t.Errorf("%d", got)
		}
	})
	neg(t, "unknown %VAR% => path dropped", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVNOPE_Y%\UD`}}); got != 0 {
			t.Errorf("%d", got)
		}
	})
	neg(t, "one unknown %VAR% among good paths => only the good one", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVNOPE_Y%\UD`, `%CVR%\UD`}}); got != 1 {
			t.Errorf("%d", got)
		}
	})
	neg(t, "path that does not exist => dropped", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\missing`}}); got != 0 {
			t.Errorf("%d", got)
		}
	})
	neg(t, "glob without match => nothing", func(t *testing.T) {
		if got := n(clRule{Paths: []string{`%CVR%\UD\Nothing *`}}); got != 0 {
			t.Errorf("%d", got)
		}
	})
	neg(t, "units of a rule with no paths exist => empty list, not nil (JSON [])", func(t *testing.T) {
		if got := (clRule{Paths: []string{`%CVR%\missing`}}).units(); got == nil {
			t.Error("nil slice")
		}
	})
}

// CV-QA-7: was TestCleanT2_MergeAndUserFile.
func TestClean_T2_MergeAndUserFile(t *testing.T) {
	mk := func(js string) []clRule {
		r, err := clParseRules([]byte(js))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := func(id, name string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"kind":"dir","paths":["x"]}`, id, name)
	}
	pos(t, "user rule with an existing id => replaces it, same position", func(t *testing.T) {
		m := clMerge(mk("["+r("a", "A")+","+r("b", "B")+"]"), mk("["+r("a", "A2")+"]"))
		if len(m) != 2 || m[0].Name != "A2" || m[1].Name != "B" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "user rule with a new id => appended", func(t *testing.T) {
		m := clMerge(mk("["+r("a", "A")+"]"), mk("["+r("b", "B")+"]"))
		if len(m) != 2 || m[1].ID != "b" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "empty user list => base unchanged", func(t *testing.T) {
		if m := clMerge(mk("["+r("a", "A")+"]"), nil); len(m) != 1 || m[0].Name != "A" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "id match is exact (case differs => new rule)", func(t *testing.T) {
		if m := clMerge(mk("["+r("a", "A")+"]"), mk("["+r("A", "A2")+"]")); len(m) != 2 {
			t.Errorf("%+v", m)
		}
	})
	userFile := func(t *testing.T, content string, write bool) ([]clRule, error, error) {
		app := t.TempDir()
		clSetenv(t, "APPDATA", app)
		if write {
			os.MkdirAll(filepath.Join(app, "CleanVibe"), 0o755)
			os.WriteFile(filepath.Join(app, "CleanVibe", "rules.json"), []byte(content), 0o644)
		}
		return clLoadRules()
	}
	pos(t, "no user file => embedded rules, no warning", func(t *testing.T) {
		rs, warn, err := userFile(t, "", false)
		if err != nil || warn != nil || len(rs) < 20 {
			t.Errorf("n=%d warn=%v err=%v", len(rs), warn, err)
		}
	})
	pos(t, "valid user file => merged, no warning", func(t *testing.T) {
		rs, warn, err := userFile(t, "["+r("my-own", "Mine")+","+r("temp-user", "Override")+"]", true)
		found, over := false, false
		for _, x := range rs {
			found = found || x.ID == "my-own"
			over = over || (x.ID == "temp-user" && x.Name == "Override")
		}
		if err != nil || warn != nil || !found || !over {
			t.Errorf("found=%v over=%v warn=%v", found, over, warn)
		}
	})
	for name, js := range map[string]string{
		"invalid JSON": `{{{`, "unknown kind": `[{"id":"q","name":"Q","kind":"bad","paths":["x"]}]`,
		"duplicate id inside user file": "[" + r("q", "1") + "," + r("q", "2") + "]",
	} {
		js := js
		neg(t, "user file: "+name+" => warning, embedded rules still returned", func(t *testing.T) {
			rs, warn, err := userFile(t, js, true)
			if err != nil || warn == nil || len(rs) < 20 {
				t.Errorf("n=%d warn=%v err=%v", len(rs), warn, err)
			}
		})
	}
	neg(t, "embedded rules.json with a bad rule would be an error (parse of the same bytes)", func(t *testing.T) {
		if _, err := clParseRules(append([]byte(`[{"id":"x","name":"X","kind":"zzz","paths":["p"]},`), clRulesJSON[1:]...)); err == nil {
			t.Error("accepted")
		}
	})
}

// CV-QA-7: was TestCleanT3_PlanRunning.
func TestClean_T3_PlanRunning(t *testing.T) {
	mk := func(exes ...string) *clItem { return &clItem{Name: "N", Exes: exes} }
	run := func(it *clItem, env clEnv) string { clPlan([]*clItem{it}, env); return it.Skip }
	running := map[string]bool{"foo.exe": true, "bar.exe": true}
	pos(t, "exe not running => runs", func(t *testing.T) {
		if s := run(mk("baz.exe"), clEnv{Running: running, Elevated: true}); s != "" {
			t.Error(s)
		}
	})
	pos(t, "rule without exes and empty process list => runs", func(t *testing.T) {
		if s := run(mk(), clEnv{Elevated: true}); s != "" {
			t.Error(s)
		}
	})
	pos(t, "process list failed but rule has no exes => runs", func(t *testing.T) {
		if s := run(mk(), clEnv{RunErr: errors.New("boom"), Elevated: true}); s != "" {
			t.Error(s)
		}
	})
	pos(t, "admin rule and elevated => runs", func(t *testing.T) {
		it := mk()
		it.Admin = true
		if s := run(it, clEnv{Elevated: true}); s != "" {
			t.Error(s)
		}
	})
	neg(t, "exe running => skipped and named", func(t *testing.T) {
		if s := run(mk("foo.exe"), clEnv{Running: running, Elevated: true}); !strings.Contains(s, "foo.exe is running") {
			t.Error(s)
		}
	})
	neg(t, "exe name in other case => skipped", func(t *testing.T) {
		if s := run(mk("FOO.EXE"), clEnv{Running: running, Elevated: true}); !strings.Contains(s, "FOO.EXE is running") {
			t.Error(s)
		}
	})
	neg(t, "two exes running => both named", func(t *testing.T) {
		if s := run(mk("foo.exe", "bar.exe", "baz.exe"), clEnv{Running: running, Elevated: true}); !strings.Contains(s, "foo.exe, bar.exe") || strings.Contains(s, "baz") {
			t.Error(s)
		}
	})
	neg(t, "process list failed, rule has exes => skipped (cannot list processes)", func(t *testing.T) {
		if s := run(mk("foo.exe"), clEnv{RunErr: errors.New("boom"), Elevated: true}); !strings.Contains(s, "cannot list processes: boom") {
			t.Error(s)
		}
	})
	neg(t, "admin rule, not elevated => skipped (needs admin)", func(t *testing.T) {
		it := mk()
		it.Admin = true
		if s := run(it, clEnv{}); !strings.Contains(s, "needs admin") {
			t.Error(s)
		}
	})
	neg(t, "admin rule whose exe also runs, not elevated => admin reason first", func(t *testing.T) {
		it := mk("foo.exe")
		it.Admin = true
		if s := run(it, clEnv{Running: running}); !strings.Contains(s, "needs admin") {
			t.Error(s)
		}
	})
	neg(t, "item already skipped (link) => reason kept", func(t *testing.T) {
		it := mk("foo.exe")
		it.Skip = "link"
		if s := run(it, clEnv{Running: running}); s != "link" {
			t.Error(s)
		}
	})
	pos(t, "real process list contains this test process, lower case", func(t *testing.T) {
		m, err := clProcesses()
		exe, _ := os.Executable()
		if err != nil || !m[strings.ToLower(filepath.Base(exe))] {
			t.Errorf("err=%v", err)
		}
		for k := range m {
			if k != strings.ToLower(k) {
				t.Fatalf("key not lower case: %s", k)
			}
		}
	})
	neg(t, "a real run skips the running app's files", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "f"), "x")
		it := &clItem{Name: "N", Exes: []string{"foo.exe"}, Paths: []string{d}, mode: "dir"}
		items := []*clItem{it}
		env := clEnv{Running: running, Elevated: true}
		clPlan(items, env)
		clExecute(items, clFlagSet{yes: true}, env)
		if !clExists(filepath.Join(d, "f")) {
			t.Error("file of a running app was deleted")
		}
	})
}

// CV-QA-7: was TestCleanT4_ErrorClassAndStats.
func TestClean_T4_ErrorClassAndStats(t *testing.T) {
	for _, c := range []struct {
		name   string
		err    error
		locked bool
	}{
		{"errno 32 sharing violation", syscall.Errno(32), true}, {"errno 33 lock violation", syscall.Errno(33), true},
		{"errno 5 access denied", syscall.Errno(5), true},
		{"PathError wrapping errno 32", &fs.PathError{Op: "remove", Path: "x", Err: syscall.Errno(32)}, true},
		{"errno 2 not found", syscall.Errno(2), false}, {"errno 3 path not found", syscall.Errno(3), false},
		{"errno 145 directory not empty", syscall.Errno(145), false}, {"plain error", errors.New("x"), false}, {"nil", nil, false},
	} {
		c := c
		if c.locked {
			pos(t, c.name+" => locked", func(t *testing.T) {
				if !clLockedErr(c.err) {
					t.Error("not locked")
				}
			})
		} else {
			neg(t, c.name+" => not locked", func(t *testing.T) {
				if clLockedErr(c.err) {
					t.Error("locked")
				}
			})
		}
	}
	pos(t, "fail(): locked error => Locked++, no message", func(t *testing.T) {
		var st clStats
		st.fail("p", syscall.Errno(32))
		if st.Locked != 1 || st.Errors != 0 || len(st.Msgs) != 0 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "fail(): not-exist error => ignored", func(t *testing.T) {
		var st clStats
		st.fail("p", fs.ErrNotExist)
		st.fail("p", &fs.PathError{Err: syscall.Errno(2)})
		if st.Locked+st.Errors != 0 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "fail(): 10 other errors => Errors=10, only 5 messages kept", func(t *testing.T) {
		var st clStats
		for i := 0; i < 10; i++ {
			st.fail("p", errors.New("boom"))
		}
		if st.Errors != 10 || len(st.Msgs) != 5 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "add(): sums every counter", func(t *testing.T) {
		a := clStats{Size: 1, Files: 2, Locked: 3, Errors: 4, Recent: 5, Kept: 6, Denied: 7, Links: 8, Msgs: []string{"a"}}
		a.add(a)
		if a.Size != 2 || a.Files != 4 || a.Locked != 6 || a.Errors != 8 || a.Recent != 10 || a.Kept != 12 || a.Denied != 14 || a.Links != 16 || len(a.Msgs) != 2 {
			t.Errorf("%+v", a)
		}
	})
}

// CV-QA-7: was TestCleanT4_LockedAndFreed.
func TestClean_T4_LockedAndFreed(t *testing.T) {
	pos(t, "3 files => freed is the sum, deleted=3, locked=0", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "12345")
		clWrite(t, filepath.Join(d, "b"), "123")
		clWrite(t, filepath.Join(d, "s", "c"), "1")
		if st := clRun(d, "dir", nil, false); st.Size != 9 || st.Files != 3 || st.Locked != 0 || st.Errors != 0 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "empty files => deleted, size 0, counted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "")
		if st := clRun(d, "dir", nil, false); st.Size != 0 || st.Files != 1 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "one locked file among two => locked=1, freed excludes it, other deleted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "12345")
		clWrite(t, filepath.Join(d, "b"), "123")
		clLock(t, filepath.Join(d, "a"))
		st := clRun(d, "dir", nil, false)
		if st.Locked != 1 || st.Files != 1 || st.Size != 3 || !clExists(filepath.Join(d, "a")) || clExists(filepath.Join(d, "b")) || st.Errors != 0 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "every file locked => freed 0, locked = file count, no panic", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		for _, f := range []string{"a", "b", "c"} {
			clWrite(t, filepath.Join(d, f), "x")
			clLock(t, filepath.Join(d, f))
		}
		if st := clRun(d, "dir", nil, false); st.Size != 0 || st.Files != 0 || st.Locked != 3 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "locked file in a sub folder => folder stays, no error counted for it", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "s", "a"), "x")
		clWrite(t, filepath.Join(d, "s", "b"), "x")
		clLock(t, filepath.Join(d, "s", "a"))
		st := clRun(d, "dir", nil, false)
		if !clExists(filepath.Join(d, "s", "a")) || clExists(filepath.Join(d, "s", "b")) || st.Errors != 0 || st.Locked != 1 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "locked file in dry run => counted as would-delete, no error", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "12")
		clLock(t, filepath.Join(d, "a"))
		if st := clRun(d, "dir", nil, true); st.Locked != 0 || st.Files != 1 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "item totals show locked count in the output", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "a"), "12")
		clLock(t, filepath.Join(d, "a"))
		it := &clItem{Name: "Locked thing", Paths: []string{d}, mode: "dir"}
		it.clStats = it.run(false, false, nil)
		rep := clExecute([]*clItem{it}, clFlagSet{yes: true}, clEnv{})
		_ = rep
		if got := clNotes(it); !strings.Contains(got, "1 locked") {
			t.Errorf("%q", got)
		}
	})
}

// CV-QA-7: was TestCleanT6_AgeAndReuse.
func TestClean_T6_AgeAndReuse(t *testing.T) {
	setAge := func(p string, age time.Duration) {
		tm := time.Now().Add(-age)
		os.Chtimes(p, tm, tm)
	}
	tree := func(t *testing.T) string {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "new"), "1234")
		clWrite(t, filepath.Join(d, "old"), "12")
		clWrite(t, filepath.Join(d, "mid"), "123")
		setAge(filepath.Join(d, "old"), 48*time.Hour)
		setAge(filepath.Join(d, "mid"), 45*time.Minute)
		setAge(filepath.Join(d, "new"), time.Minute)
		return d
	}
	pos(t, "min_age 1h => old file counted and deleted, newer kept", func(t *testing.T) {
		d := tree(t)
		it := &clItem{Paths: []string{d}, mode: "dir", minAge: time.Hour}
		it.measure(nil)
		if it.Size != 2 || it.Files != 1 || it.Recent != 2 {
			t.Errorf("dry %+v", it.clStats)
		}
		it.run(false, false, nil)
		if clExists(filepath.Join(d, "old")) || !clExists(filepath.Join(d, "new")) || !clExists(filepath.Join(d, "mid")) {
			t.Error("real run wrong")
		}
	})
	pos(t, "min_age 30 minutes (fraction of an hour) => 45 min old file deleted, 1 min old kept", func(t *testing.T) {
		d := tree(t)
		r, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["` + strings.ReplaceAll(d, `\`, `\\`) + `"],"min_age_hours":0.5}]`))
		items := clScanItems(r, false, nil)
		items[0].run(false, false, nil)
		if clExists(filepath.Join(d, "mid")) || clExists(filepath.Join(d, "old")) || !clExists(filepath.Join(d, "new")) {
			t.Error("wrong files deleted")
		}
	})
	pos(t, "no min_age => a just-written file is deleted", func(t *testing.T) {
		d := tree(t)
		clRun(d, "dir", nil, false)
		if clExists(filepath.Join(d, "new")) {
			t.Error("new file kept without age rule")
		}
	})
	neg(t, "file dated in the future => kept as recent", func(t *testing.T) {
		d := tree(t)
		f := filepath.Join(d, "future")
		clWrite(t, f, "123456")
		fut := time.Now().Add(24 * time.Hour)
		os.Chtimes(f, fut, fut)
		it := &clItem{Paths: []string{d}, mode: "dir", minAge: time.Hour}
		it.run(false, false, nil)
		if !clExists(f) {
			t.Error("future file deleted")
		}
	})
	neg(t, "folder that holds only a recent file => folder stays", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "sub", "fresh"), "x")
		it := &clItem{Paths: []string{d}, mode: "dir", minAge: time.Hour}
		it.run(false, false, nil)
		if !clExists(filepath.Join(d, "sub", "fresh")) {
			t.Error("fresh file or its folder deleted")
		}
	})
	neg(t, "recent files are not in the dry-run size", func(t *testing.T) {
		d := tree(t)
		it := &clItem{Paths: []string{d}, mode: "walk", minAge: time.Hour}
		it.measure(nil)
		if it.Size != 2 {
			t.Errorf("%d", it.Size)
		}
	})
	pos(t, "dry clean does one walk per path (scan sizes reused), real run adds one per path", func(t *testing.T) {
		root := t.TempDir()
		clSetenv(t, "LOCALAPPDATA", filepath.Join(root, "l"))
		clSetenv(t, "APPDATA", filepath.Join(root, "r"))
		t.Setenv("CVT", root)
		clWrite(t, filepath.Join(root, "one", "a"), "x")
		clWrite(t, filepath.Join(root, "two", "b"), "x")
		rs, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["%CVT%\\one"],"safe":true},{"id":"b","name":"B","kind":"dir","paths":["%CVT%\\two"],"safe":true}]`))
		var sb strings.Builder
		clWalks = 0
		clCleanWith(&sb, clFlagSet{}, rs, clEnv{Elevated: true})
		if clWalks != 2 {
			t.Errorf("dry run walks=%d, want 2", clWalks)
		}
		clWalks = 0
		clCleanWith(&sb, clFlagSet{yes: true}, rs, clEnv{Elevated: true})
		if clWalks != 4 {
			t.Errorf("real run walks=%d, want 4 (scan + delete)", clWalks)
		}
	})
}
