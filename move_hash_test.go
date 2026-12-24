//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// CV-MOVE-24: move --verify-hash.

// hashPlan prepares a copy move and restores the two hooks that isolate does not know.
func hashPlan(t *testing.T) (src, dst string) {
	t.Helper()
	isolate(t)
	crossVol(t)
	oH, oC := verifyHash, copyTreeFn
	t.Cleanup(func() { verifyHash, copyTreeFn = oH, oC })
	verifyHash = false
	_, src, dst = plan(t)
	return src, dst
}

// afterCopy runs fn between the real copy and the verify step.
func afterCopy(fn func(src, dst string)) {
	copyTreeFn = func(ctx context.Context, src, dst string, total int64) error {
		err := copyTree(bg, src, dst, total)
		fn(src, dst)
		return err
	}
}

// flipByte changes one byte of sub\a.txt in the copy and restores its time.
func flipByte(t *testing.T) func(src, dst string) {
	return func(_, dst string) {
		p := filepath.Join(dst, "sub", "a.txt")
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		b[0] ^= 1
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, st.ModTime(), st.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
}

func wantRolledBack(t *testing.T, src, dst string) {
	t.Helper()
	if exists(dst) || isJunction(src) || !intact(src) || exists(src+".cleanvibe-old") || lastState(t) != stRolledBack {
		t.Fatalf("not rolled back: state %s, target exists %v", lastState(t), exists(dst))
	}
}

// AC1: without the flag, a changed byte with the same size and time passes (known limit).
func TestMove_Hash_OffMissesChangedByte(t *testing.T) {
	src, dst := hashPlan(t)
	afterCopy(flipByte(t))
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil || lastState(t) != stDone || strings.Contains(out, "SHA-256") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "sub", "a.txt")); string(b) == "hello" {
		t.Fatal("the hook did not damage the copy, so the test proves nothing")
	}
}

// AC2
func TestMove_Hash_FindsChangedByte(t *testing.T) {
	src, dst := hashPlan(t)
	verifyHash = true
	afterCopy(flipByte(t))
	err := move(src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "content differs", `sub\a.txt`)
	if strings.Contains(err.Error(), "b.bin") {
		t.Fatalf("names a good file: %v", err)
	}
	wantRolledBack(t, src, dst)
}

// AC2 with --json: stdout holds one object, with the error and the state.
func TestMove_Hash_JSONMismatch(t *testing.T) {
	src, dst := hashPlan(t)
	afterCopy(flipByte(t))
	var w bytes.Buffer
	code, err := moveJSON(&w, []string{"--verify-hash", src, dst})
	var r moveReport
	if jerr := json.Unmarshal(w.Bytes(), &r); jerr != nil {
		t.Fatalf("%v: %s", jerr, w.String())
	}
	if code != 1 || err == nil || r.State != stRolledBack || !strings.Contains(r.Error, `content differs: sub\a.txt`) {
		t.Fatalf("(%d, %v) %s", code, err, w.String())
	}
	wantRolledBack(t, src, dst)
}

// AC3
func TestMove_Hash_GoodCopy(t *testing.T) {
	src, dst := hashPlan(t)
	verifyHash = true
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "content verified: SHA-256 of 2 files is equal", "moved. ")
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone || exists(src+".cleanvibe-old") {
		t.Fatal("move not completed")
	}
}

// AC4
func TestMove_Hash_SameDrive(t *testing.T) {
	src, dst := hashPlan(t)
	sameVolume = func(a, b string) bool { return true }
	verifyHash = true
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err != nil || !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatalf("move not completed: %v", err)
	}
	contains(t, out, "nothing is copied and no hash is computed")
}

// AC5: read access is denied on one side after the copy.
func TestMove_Hash_UnreadableFile(t *testing.T) {
	for _, side := range []string{"source", "target"} {
		t.Run(side, func(t *testing.T) {
			src, dst := hashPlan(t)
			verifyHash = true
			f := filepath.Join(src, "sub", "a.txt")
			afterCopy(func(src, dst string) {
				p := f
				if side == "target" {
					p = filepath.Join(dst, "sub", "a.txt")
				}
				if out, err := exec.Command("icacls", p, "/deny", "*S-1-1-0:(RD)").CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				if _, err := os.ReadFile(p); err == nil {
					t.Fatal("the file is still readable, so the test proves nothing")
				}
			})
			err := move(src, dst)
			exec.Command("icacls", f, "/remove:d", "*S-1-1-0").Run() // wantRolledBack reads the source
			if err == nil {
				t.Fatal("expected error")
			}
			contains(t, err.Error(), "content verification failed", `cannot read sub\a.txt`)
			wantRolledBack(t, src, dst)
		})
	}
}

// lateCancel is cancelled from the n-th call of Err on.
type lateCancel struct {
	context.Context
	calls atomic.Int32
	n     int32
}

func (c *lateCancel) Err() error {
	if c.calls.Add(1) >= c.n {
		return context.Canceled
	}
	return nil
}

// AC6: a cancel before, or at different points of, the hashing.
func TestMove_Hash_Cancel(t *testing.T) {
	for _, n := range []int32{1, 2, 3, 4} { // two files: at least 4 calls while they are hashed
		src, dst := hashPlan(t)
		verifyHash = true
		afterCopy(func(_, _ string) {})
		err := moveCtx(&lateCancel{Context: bg, n: n}, src, dst)
		if err == nil {
			t.Fatal("expected error")
		}
		contains(t, err.Error(), "cancelled, target removed")
		wantRolledBack(t, src, dst)
	}
}

// AC6: a process that dies before the "copied" state is written is repaired like a stop in the copy.
func TestMove_Hash_E2E_Crash(t *testing.T) {
	e := newE2E(t)
	h := e2eHash(t, e.src)
	out, code := e.run(append([]string{"CLEANVIBE_CRASH_AT=before-copied"}, forceCopy...), "move", "--verify-hash", e.src, e.dst)
	if code != 3 || !strings.Contains(out, "content verified") {
		t.Fatalf("(%d) %s", code, out)
	}
	if out, code = e.run(nil, "undo"); code != 0 || !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != h || exists(e.dst) {
		t.Fatalf("not repaired (%d): %s", code, out)
	}
}

// AC7
func TestMove_Hash_ParseArgs(t *testing.T) {
	for _, c := range []struct {
		args, pos string
		want      bool
	}{
		{"--verify-hash a b", "a b", true},
		{"a --verify-hash b", "a b", true},
		{"a b --verify-hash", "a b", true},
		{"--verify-hash -- a -b", "a -b", true},
		{"-- a --verify-hash", "a --verify-hash", false},
		{"a b", "a b", false},
	} {
		m, err := parseMoveArgs(strings.Fields(c.args))
		if err != nil || m.verifyHash != c.want || strings.Join(m.pos, " ") != c.pos {
			t.Errorf("%s: %+v, %v", c.args, m, err)
		}
	}
	if _, err := parseMoveArgs([]string{"--verify-hashes", "a", "b"}); err == nil {
		t.Error("a misspelled flag was accepted")
	}
}

// The real binary: the flag with --dry-run and --json, stdout is one object.
func TestMove_Hash_E2E_JSON(t *testing.T) {
	e := newE2E(t)
	const step, note = "content of every file (SHA-256)", "no hash is computed"
	var r moveReport
	out, code := e.runJSON(&r, forceCopy, "move", e.src, "--verify-hash", e.dst, "--dry-run", "--json")
	if code != 0 || !hasPart(r.Steps, step) || exists(e.dst) || exists(e.journalFile()) {
		t.Fatalf("dry run, copy (%d): %s", code, out)
	}
	r = moveReport{}
	out, code = e.runJSON(&r, forceCopy, "move", e.src, e.dst, "--dry-run", "--json")
	if code != 0 || hasPart(r.Steps, step) {
		t.Fatalf("dry run without the flag (%d): %s", code, out)
	}
	r = moveReport{}
	out, code = e.runJSON(&r, nil, "move", "--dry-run", "--json", "--verify-hash", e.src, e.dst)
	if code != 0 || !hasPart(r.Warnings, note) || hasPart(r.Steps, step) || exists(e.dst) {
		t.Fatalf("dry run, same drive (%d): %s", code, out)
	}
	stdout, stderr, code := e.runSplit(forceCopy, "move", "--json", "--verify-hash", e.src, e.dst)
	r = moveReport{}
	if err := json.Unmarshal([]byte(stdout), &r); err != nil || code != 0 || r.State != stDone || r.Error != "" || !isJunction(e.src) {
		t.Fatalf("move (%d, %v): %s", code, err, stdout)
	}
	contains(t, stderr, "content verified: SHA-256 of 4 files is equal")
	// undo copies back without hashing: the flag belongs to move
	if out, code := e.run(forceCopy, "undo", e.src); code != 0 || strings.Contains(out, "SHA-256") || !e2eIsPlainDir(e.src) {
		t.Fatalf("undo (%d): %s", code, out)
	}
}
