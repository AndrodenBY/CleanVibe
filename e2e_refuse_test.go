//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// refused runs a move that must fail with `want` in the output. The source stays byte-identical.
func refused(t *testing.T, e *e2eEnv, want string, env ...string) {
	t.Helper()
	before := e2eHash(t, e.src)
	out, code := e.move(env...)
	if code == 0 || !strings.Contains(out, want) {
		t.Fatalf("want refusal with %q, got code %d: %s", want, code, out)
	}
	if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before {
		t.Fatal("source changed")
	}
	if exists(e.src + ".cleanvibe-old") {
		t.Fatal("backup folder left behind")
	}
	for _, s := range e.states() {
		if s != "rolledback" {
			t.Fatalf("journal state %q after a refusal", s)
		}
	}
}

// CV-QA-7: was TestE2EMoveRefusals.
func TestMove_E2E_MoveRefusals(t *testing.T) {
	t.Run("app running", func(t *testing.T) {
		e := newE2E(t)
		e2eStartFake(t, e.src)
		refused(t, e, "running")
		if exists(e.dst) {
			t.Fatal("target was created")
		}
	})
	t.Run("target exists", func(t *testing.T) {
		e := newE2E(t)
		e2eWrite(t, filepath.Join(e.dst, "keep.txt"), "mine")
		refused(t, e, "already exists")
		if b, _ := os.ReadFile(filepath.Join(e.dst, "keep.txt")); string(b) != "mine" {
			t.Fatal("existing target changed")
		}
	})
	t.Run("target inside source", func(t *testing.T) {
		e := newE2E(t)
		e.dst = filepath.Join(e.src, "sub", "FakeApp")
		refused(t, e, "inside the source")
	})
	t.Run("source inside target", func(t *testing.T) {
		e := newE2E(t)
		e.dst = filepath.Dir(e.src)
		refused(t, e, "already exists")
	})
	t.Run("no free space", func(t *testing.T) {
		e := newE2E(t)
		refused(t, e, "not enough space", "CLEANVIBE_FAKE_FREE=1000")
		if exists(e.dst) {
			t.Fatal("target was created")
		}
	})
	t.Run("target not a drive letter", func(t *testing.T) {
		e := newE2E(t)
		e.dst = `\\server\share\FakeApp`
		refused(t, e, "local drive")
	})
}

// Protected folders are refused before any disk change. The test only passes them as the source.
// CV-QA-7: was TestE2EMoveProtected.
func TestMove_E2E_MoveProtected(t *testing.T) {
	win := os.Getenv("WINDIR")
	if win == "" {
		t.Skip("WINDIR not set")
	}
	for _, src := range []string{filepath.Join(win, "Fonts"), win, `C:\`} {
		e := newE2E(t)
		out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1"}, "move", src, e.dst)
		if code == 0 || !strings.Contains(out, "refusing") {
			t.Errorf("%s: code %d, %s", src, code, out)
		}
		if exists(e.dst) {
			t.Errorf("%s: target created", src)
		}
		if st := e.states(); len(st) != 0 {
			t.Errorf("%s: journal %v", src, st)
		}
	}
}
