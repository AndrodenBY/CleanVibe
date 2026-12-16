//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	binOnce sync.Once
	binPath string
	binErr  error
)

// cliBin returns the binary under test. CV_TEST_BIN overrides it (coverage build).
func cliBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("CV_TEST_BIN"); p != "" {
		return p
	}
	if testing.Short() {
		t.Skip("builds and runs the binary, skipped with -short")
	}
	binOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cvbin")
		if err != nil {
			binErr = err
			return
		}
		binPath = filepath.Join(dir, "cleanvibe.exe")
		if out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
			binErr = err
			t.Logf("%s", out)
		}
	})
	if binErr != nil {
		t.Fatal(binErr)
	}
	return binPath
}

type cliRes struct {
	out, err string
	code     int
}

// runCLI runs the binary with APPDATA and LOCALAPPDATA in a temp folder when sandbox is true.
func runCLI(t *testing.T, sandbox bool, args ...string) cliRes {
	t.Helper()
	c := exec.Command(cliBin(t), args...)
	c.Env = append(os.Environ(), "CLEANVIBE_HOME="+t.TempDir()) // never the real journal
	if sandbox {
		d := t.TempDir()
		c.Env = append(c.Env, "APPDATA="+d, "LOCALAPPDATA="+d)
	}
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	err := c.Run()
	r := cliRes{out: o.String(), err: e.String()}
	if ee, ok := err.(*exec.ExitError); ok {
		r.code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return r
}

func wantUsage(t *testing.T, r cliRes) {
	t.Helper()
	if r.code != 2 {
		t.Errorf("exit = %d, want 2", r.code)
	}
	all := r.out + r.err
	for _, w := range []string{"scan", "clean", "apps", "orphans", "move", "undo"} {
		if !strings.Contains(all, "cleanvibe "+w) {
			t.Errorf("usage lacks %q:\n%s", w, all)
		}
	}
}

// CV-QA-7: was TestCLI_Usage.
func TestCLI_Usage(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"-h"}, {"bogus"}, {"move"}, {"move", "a"}, {"move", "a", "b", "c"}} {
		t.Run("neg/"+strings.Join(args, "_")+" => exit 2 + usage", func(t *testing.T) {
			wantUsage(t, runCLI(t, true, args...))
		})
	}
}

// CV-QA-7: was TestCLI_RunsOnThisMachine.
func TestCLI_RunsOnThisMachine(t *testing.T) {
	for _, args := range [][]string{{"scan"}, {"clean"}, {"apps"}, {"orphans"}} {
		t.Run("pos/"+args[0]+" => exit 0 + output", func(t *testing.T) {
			t.Parallel() // CV-GO-10: own CLEANVIBE_HOME per call, dry-run only
			r := runCLI(t, false, args...)
			if r.code != 0 || strings.TrimSpace(r.out) == "" {
				t.Errorf("code=%d out=%q err=%q", r.code, r.out, r.err)
			}
			if args[0] == "clean" && !strings.Contains(r.out, "Dry run") {
				t.Errorf("clean must be a dry run:\n%s", r.out)
			}
		})
	}
	t.Run("pos/scan --json => valid JSON", func(t *testing.T) {
		t.Parallel()
		r := runCLI(t, false, "scan", "--json")
		if r.code != 0 || !json.Valid([]byte(r.out)) {
			t.Errorf("code=%d out=%.200q", r.code, r.out)
		}
	})
	t.Run("pos/undo temp APPDATA => exit 0", func(t *testing.T) {
		t.Parallel()
		if r := runCLI(t, true, "undo"); r.code != 0 {
			t.Errorf("code=%d err=%q", r.code, r.err)
		}
	})
}

// CV-QA-7: was TestCLI_BadArgs.
func TestCLI_BadArgs(t *testing.T) {
	for _, args := range [][]string{
		{"scan", "--bad"}, {"clean", "--bad"}, {"apps", "--bad"}, {"orphans", "--bad"},
		{"orphans", "--min", "nope"}, {"undo", "a", "b"},
	} {
		t.Run("neg/"+strings.Join(args, "_")+" => exit != 0", func(t *testing.T) {
			r := runCLI(t, true, args...)
			if r.code == 0 {
				t.Fatalf("exit 0, want failure; out=%q", r.out)
			}
			if !strings.Contains(r.err+r.out, "usage") && !strings.Contains(r.err, "error:") {
				t.Errorf("no error text: out=%q err=%q", r.out, r.err)
			}
		})
	}
}

// CV-QA-7: was TestCLI_MoveMissingSource.
func TestCLI_MoveMissingSource(t *testing.T) {
	d := t.TempDir()
	dst := filepath.Join(d, "dst")
	r := runCLI(t, true, "move", filepath.Join(d, "nope"), dst)
	if r.code != 1 || !strings.Contains(r.err, "error:") {
		t.Errorf("code=%d err=%q", r.code, r.err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("destination was created")
	}
}
