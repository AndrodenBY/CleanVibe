//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"
)

// CV-MOVE-26. The e2e tests run the real cleanvibe.exe and parse its stdout alone.

// runSplit runs cleanvibe.exe and returns stdout, stderr and the exit code.
func (e *e2eEnv) runSplit(env []string, args ...string) (string, string, int) {
	e.t.Helper()
	c := exec.Command(e2eBinary(e.t), args...)
	c.Env = append(append(os.Environ(), "CLEANVIBE_HOME=", "LOCALAPPDATA="+e.local), env...)
	var o, x bytes.Buffer
	c.Stdout, c.Stderr = &o, &x
	err := c.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		e.t.Fatal(err)
	}
	return o.String(), x.String(), c.ProcessState.ExitCode()
}

// runJSON parses stdout into v. It fails when stdout is not exactly one JSON value.
func (e *e2eEnv) runJSON(v any, env []string, args ...string) (string, int) {
	e.t.Helper()
	out, errOut, code := e.runSplit(env, args...)
	if err := json.Unmarshal([]byte(out), v); err != nil {
		e.t.Fatalf("%v: stdout is not one JSON value: %v\nstdout: %s\nstderr: %s", args, err, out, errOut)
	}
	return out, code
}

func (e *e2eEnv) journalFile() string { return filepath.Join(e.local, "cleanvibe", "moves.json") }

func (e *e2eEnv) writeJournal(v any) {
	e.t.Helper()
	b, _ := json.Marshal(v)
	e2eWrite(e.t, e.journalFile(), string(b))
}

func hasPart(list []string, part string) bool {
	return strings.Contains(strings.Join(list, "\n"), part)
}

var forceCopy = []string{"CLEANVIBE_FORCE_COPY=1"}

// AC1
func TestMove_JSON_DryRun(t *testing.T) {
	e := newE2E(t)
	var r moveReport
	out, code := e.runJSON(&r, nil, "move", "--dry-run", "--json", e.src, e.dst)
	if code != 0 || !r.DryRun || !strings.EqualFold(r.Source, safefs.Long(e.src)) || !strings.EqualFold(r.Target, safefs.Long(e.dst)) || r.Mode != "rename" ||
		r.Size == nil || *r.Size != dirSize(e.src) || len(r.Steps) != 4 || r.State != "" || r.Error != "" {
		t.Fatalf("same drive (%d): %s", code, out)
	}
	if !strings.Contains(out, `"blockers":[]`) || !strings.Contains(out, `"warnings":[]`) {
		t.Fatalf("empty lists must be []: %s", out)
	}
	r = moveReport{}
	if err := os.Link(filepath.Join(e.src, "data.txt"), filepath.Join(e.src, "link.txt")); err != nil {
		t.Fatal(err)
	}
	h := e2eHash(t, e.src)
	out, code = e.runJSON(&r, forceCopy, "move", e.src, e.dst, "--json", "--dry-run")
	if code != 0 || r.Mode != "copy" || len(r.Steps) != 4 || r.Needed <= *r.Size || r.Free <= 0 {
		t.Fatalf("copy (%d): %s", code, out)
	}
	// a driver file blocks; --force turns the blocker into a warning
	e2eWrite(t, filepath.Join(e.src, "drv.sys"), "x")
	r = moveReport{}
	out, code = e.runJSON(&r, nil, "move", "--dry-run", "--json", e.src, e.dst)
	if code != 1 || !hasPart(r.Blockers, "drv.sys") || !strings.Contains(r.Error, "not safe to move") {
		t.Fatalf("blocked (%d): %s", code, out)
	}
	r = moveReport{}
	out, code = e.runJSON(&r, nil, "move", "--dry-run", "--force", "--json", e.src, e.dst)
	if code != 0 || !hasPart(r.Blockers, "drv.sys") || !hasPart(r.Warnings, "drv.sys") || r.Error != "" {
		t.Fatalf("forced (%d): %s", code, out)
	}
	os.Remove(filepath.Join(e.src, "drv.sys"))
	if e2eHash(t, e.src) != h || exists(e.dst) || exists(e.journalFile()) {
		t.Fatal("dry run changed something")
	}
}

// AC2
func TestMove_JSON_MoveAndUndo(t *testing.T) {
	for _, c := range []struct {
		mode string
		env  []string
	}{{"rename", nil}, {"copy", forceCopy}} {
		t.Run(c.mode, func(t *testing.T) {
			e := newE2E(t)
			h := e2eHash(t, e.src)
			var r moveReport
			out, code := e.runJSON(&r, c.env, "move", "--json", e.src, e.dst)
			if code != 0 || r.State != stDone || r.Mode != c.mode || r.DryRun || r.Error != "" || r.Warnings == nil ||
				!strings.EqualFold(r.Source, safefs.Long(e.src)) || !strings.EqualFold(r.Target, safefs.Long(e.dst)) || !isJunction(e.src) {
				t.Fatalf("move (%d): %s", code, out)
			}
			r = moveReport{}
			out, code = e.runJSON(&r, c.env, "undo", e.src, "--json")
			if code != 0 || r.State != stUndone || r.Error != "" || r.Warnings == nil ||
				!strings.EqualFold(r.Source, safefs.Long(e.src)) || !strings.EqualFold(r.Target, safefs.Long(e.dst)) {
				t.Fatalf("undo (%d): %s", code, out)
			}
			if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != h || exists(e.dst) {
				t.Fatal("undo did not restore the folder")
			}
		})
	}
}

// AC3
func TestMove_JSON_UndoList(t *testing.T) {
	e := newE2E(t)
	var l []undoEntry
	if out, code := e.runJSON(&l, nil, "undo", "--json"); code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty journal (%d): %q", code, out)
	}
	e.writeJournal([]record{{ID: "1", Src: `C:\a`, Dst: `D:\a`, State: stDone, Time: "t"},
		{ID: "2", Src: `C:\b`, Dst: `D:\b`, State: stUndone, Retired: "x"}})
	out, code := e.runJSON(&l, nil, "undo", "--json")
	if code != 0 || len(l) != 2 || l[0].Source != `C:\a` || l[0].Target != `D:\a` || l[0].State != stDone || l[0].ID != "1" || l[1].State != stRetired {
		t.Fatalf("(%d) %s", code, out)
	}
}

// AC2 + AC3 after a crash: recovery runs first and its messages are warnings of the record.
func TestMove_JSON_UndoAfterCrash(t *testing.T) {
	for _, c := range []struct{ step, state string }{{"after-renamed", stRolledBack}, {"undo-unlinked", stDone}} {
		t.Run(c.step, func(t *testing.T) {
			e := newE2E(t)
			args := []string{"move", "--json", e.src, e.dst}
			if strings.HasPrefix(c.step, "undo") {
				if out, code := e.move(); code != 0 {
					t.Fatal(out)
				}
				args = []string{"undo", "--json", e.src}
			}
			crash := func() {
				t.Helper()
				if _, x, code := e.runSplit(append([]string{"CLEANVIBE_CRASH_AT=" + c.step}, forceCopy...), args...); code != 3 {
					t.Fatalf("crash hook did not fire (%d): %s", code, x)
				}
			}
			crash()
			var l []undoEntry
			out, code := e.runJSON(&l, forceCopy, "undo", "--json")
			if code != 0 || len(l) != 1 || l[0].State != c.state || !hasPart(l[0].Warnings, "recovering unfinished move "+l[0].Source) {
				t.Fatalf("list (%d): %s", code, out)
			}
			crash()
			var r moveReport
			out, code = e.runJSON(&r, forceCopy, "undo", e.src, "--json")
			if !hasPart(r.Warnings, "recovering unfinished move") {
				t.Fatalf("recovery is not in warnings (%d): %s", code, out)
			}
			if c.state == stDone && (code != 0 || r.State != stUndone) || c.state != stDone && (code != 1 || r.Error == "") {
				t.Fatalf("undo (%d): %s", code, out)
			}
			if !e2eIsPlainDir(e.src) || exists(e.dst) {
				t.Fatal("the folder is not back")
			}
		})
	}
}

// AC4
func TestMove_JSON_Doctor(t *testing.T) {
	e := newE2E(t)
	var d doctorReport
	if out, code := e.runJSON(&d, nil, "doctor", "--json"); code != 0 || !strings.Contains(out, `"findings":[]`) || d.Error != "" {
		t.Fatalf("clean (%d): %s", code, out)
	}
	free := ""
	for c := 'Z'; c > 'D' && free == ""; c-- {
		if !driveOnline(string(c) + `:\x`) {
			free = string(c) + `:\x`
		}
	}
	if free == "" {
		t.Skip("no free drive letter")
	}
	old := e.src + ".cleanvibe-old"
	e2eWrite(t, filepath.Join(old, "f"), "x")
	if err := os.MkdirAll(e.dst, 0o755); err != nil {
		t.Fatal(err)
	}
	link := e.src + "-link"
	if err := makeJunction(link, e.dst); err != nil {
		t.Fatal(err)
	}
	e.writeJournal([]record{{ID: "1", Src: e.src, Dst: free, State: stDone},
		{ID: "2", Src: link, Dst: e.dst, Old: old, State: stDone}})
	root := filepath.Join(e.local, "root")
	b, _ := json.Marshal([]corralRecord{{ID: "c1", State: stDone, Root: root, Name: "N", Items: []corralItem{{From: filepath.Join(root, "a"), To: filepath.Join(root, "N", "a")}}}})
	e2eWrite(t, filepath.Join(e.local, "cleanvibe", "corrals.json"), string(b))
	d = doctorReport{}
	out, code := e.runJSON(&d, nil, "doctor", "--json", "--purge-old")
	if code != 1 || len(d.Findings) != 3 || d.Error != "doctor found 3 problem(s)" || len(d.WouldRemove) != 1 || d.WouldRemove[0] != old {
		t.Fatalf("(%d) %s", code, out)
	}
	for i, w := range []findingJSON{{dgOffline, e.src, free, "offline"}, {dgLeftover, link, e.dst, "leftover backup"},
		{dgCorral, root, filepath.Join(root, "N"), "corral c1"}} {
		g := d.Findings[i]
		if g.Kind != w.Kind || g.Source != w.Source || g.Target != w.Target || !strings.Contains(g.Message, w.Message) {
			t.Errorf("finding %d: %+v", i, g)
		}
	}
	d = doctorReport{}
	if out, code = e.runJSON(&d, nil, "doctor", "--purge-old", "--yes", "--json"); code != 1 || len(d.Removed) != 1 || exists(old) {
		t.Fatalf("purge (%d): %s", code, out)
	}
}

// AC4: --resolve reports like a move.
func TestMove_JSON_DoctorResolve(t *testing.T) {
	e := newE2E(t)
	if out, code := e.run(nil, "move", e.src, e.dst); code != 0 {
		t.Fatal(out)
	}
	if err := os.Remove(e.src); err != nil { // junction only
		t.Fatal(err)
	}
	if err := os.CopyFS(e.src, os.DirFS(e.dst)); err != nil {
		t.Fatal(err)
	}
	e2eWrite(t, filepath.Join(e.dst, "only-old.txt"), "x")
	e2eWrite(t, filepath.Join(e.dst, "data.txt"), "newer and longer")
	var r moveReport
	out, code := e.runJSON(&r, nil, "doctor", "--resolve", e.src, "--re-move", "--json")
	if code != 1 || !r.DryRun || r.State != stDone || !strings.Contains(r.Error, "only-old.txt") {
		t.Fatalf("refused (%d): %s", code, out)
	}
	r = moveReport{}
	out, code = e.runJSON(&r, nil, "doctor", "--resolve", e.src, "--re-move", "--force", "--json")
	if code != 0 || !r.DryRun || len(r.Steps) != 1 || len(r.Warnings) != 2 || !hasPart(r.Warnings, "only-old.txt") || !hasPart(r.Warnings, "data.txt") {
		t.Fatalf("plan (%d): %s", code, out)
	}
	r = moveReport{}
	out, code = e.runJSON(&r, nil, "doctor", "--resolve", e.src, "--re-move", "--force", "--yes", "--json")
	if code != 0 || r.DryRun || r.State != stDone || !isJunction(e.src) {
		t.Fatalf("re-move (%d): %s", code, out)
	}
}

// AC5: one object with an error, and the exit code of the text run.
func TestMove_JSON_Errors(t *testing.T) {
	e := newE2E(t)
	h := e2eHash(t, e.src)
	damaged := newE2E(t)
	e2eWrite(t, damaged.journalFile(), "{broken")
	busy := newE2E(t)
	busy.startBin([]string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_HOLD_AT=before-" + stCopied}, "move", busy.src, busy.dst)
	busy.waitState(stCopying)
	none := e.src + "-none"
	for _, c := range []struct {
		name string
		e    *e2eEnv
		env  []string
		args []string
		code int
		want string
	}{
		{"move bad flag", e, nil, []string{"move", "--bogus", e.src, e.dst}, 2, "unknown flag"},
		{"move one path", e, nil, []string{"move", e.src}, 2, "usage:"},
		{"move no path", e, nil, []string{"move"}, 2, "usage:"},
		{"move missing source", e, nil, []string{"move", none, e.dst}, 1, "not a plain directory"},
		{"move no space", e, []string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_FAKE_FREE=1"}, []string{"move", e.src, e.dst}, 1, "not enough space"},
		{"dry run missing source", e, nil, []string{"move", "--dry-run", none, e.dst}, 1, "not a plain directory"},
		{"undo unknown", e, nil, []string{"undo", none}, 1, "no finished move"},
		{"undo two paths", e, nil, []string{"undo", none, none}, 1, "usage:"},
		{"doctor bad flag", e, nil, []string{"doctor", "--bogus"}, 1, "usage:"},
		{"doctor yes alone", e, nil, []string{"doctor", "--yes"}, 1, "--purge-old"},
		{"resolve unknown", e, nil, []string{"doctor", "--resolve", none, "--keep-c"}, 1, "no finished move"},
		{"resolve no action", e, nil, []string{"doctor", "--resolve", none}, 1, "usage:"},
		{"damaged move", damaged, nil, []string{"move", damaged.src, damaged.dst}, 1, "damaged"},
		{"damaged undo list", damaged, nil, []string{"undo"}, 1, "damaged"},
		{"damaged undo", damaged, nil, []string{"undo", damaged.src}, 1, "damaged"},
		{"damaged doctor", damaged, nil, []string{"doctor"}, 1, "damaged"},
		{"busy move", busy, nil, []string{"move", busy.src, busy.dst}, 1, lockBusyMsg},
		{"busy undo list", busy, nil, []string{"undo"}, 1, lockBusyMsg},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, plain := c.e.runSplit(c.env, c.args...)
			var o map[string]any
			out, code := c.e.runJSON(&o, c.env, append([]string{c.args[0], "--json"}, c.args[1:]...)...)
			msg, _ := o["error"].(string)
			if code != plain || code != c.code || !strings.Contains(msg, c.want) {
				t.Errorf("exit %d, text run %d, want %d: %s", code, plain, c.code, out)
			}
		})
	}
	if e2eHash(t, e.src) != h || exists(e.dst) {
		t.Error("a refused command changed something")
	}
}

// AC5: a running app is a blocker, for move and for undo.
func TestMove_JSON_RunningApp(t *testing.T) {
	e := newE2E(t)
	e2eStartFake(t, e.src)
	var r moveReport
	if out, code := e.runJSON(&r, nil, "move", "--json", e.src, e.dst); code != 1 || !hasPart(r.Blockers, "fakeapp.exe") || !strings.Contains(r.Error, "running") {
		t.Fatalf("(%d) %s", code, out)
	}
}

func TestMove_JSON_CutFlag(t *testing.T) {
	a, ok := cutJSON([]string{"--json", "x", "--", "--json"})
	if !ok || strings.Join(a, " ") != "x -- --json" {
		t.Errorf("%q %v", a, ok)
	}
	if _, ok = cutJSON([]string{"--", "--json"}); ok {
		t.Error("--json after -- is a path")
	}
}

// More text than a pipe buffer holds must not block, and os.Stdout must come back on each path.
func TestMove_JSON_CaptureStdout(t *testing.T) {
	old, oldErr := os.Stdout, os.Stderr
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	os.Stderr = null
	defer func() { os.Stderr = oldErr }()
	const n = 20000
	boom := errors.New("boom")
	msgs, err := captureStdout(true, func() error {
		for i := 0; i < n; i++ {
			fmt.Println("recovering", i, strings.Repeat("x", 100))
		}
		return boom
	})
	if err != boom || len(msgs) != n || os.Stdout != old {
		t.Fatalf("%v, %d messages, stdout restored %v", err, len(msgs), os.Stdout == old)
	}
	msgs, _ = captureStdout(false, func() error {
		fmt.Print("  copied 1\nwarning: a\n  b\nplain\n  c\nnote: d")
		return nil
	})
	if strings.Join(msgs, "|") != "a\n  b|d" {
		t.Fatalf("%q", msgs)
	}
	func() {
		defer func() { recover() }()
		captureStdout(true, func() error { panic("x") })
	}()
	if os.Stdout != old {
		t.Fatal("stdout not restored after a panic")
	}
}
