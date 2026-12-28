package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"cleanvibe/internal/safefs"
)

// runGuardedJournal runs all tests with the in-process journal in a temp folder.
// It fails the run if the real journal file changes (content or modification time).
func runGuardedJournal(m *testing.M) int {
	real := safefs.DefaultJournalPath()
	snap := func() (string, int64) {
		b, err := os.ReadFile(real)
		if err != nil {
			return "", -1
		}
		st, _ := os.Stat(real)
		return string(b), st.ModTime().UnixNano()
	}
	c0, t0 := snap()
	dir, err := os.MkdirTemp("", "cvjournal")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	jp := filepath.Join(dir, "moves.json")
	safefs.Opts.JournalPath = func() string { return jp }
	rootsFile = func() string { return filepath.Join(dir, "roots.txt") } // never the real roots file
	extraAppsFn = func() []appInfo { return nil }                        // no scan of the real drives
	code := m.Run()
	safefs.Opts.JournalPath = safefs.DefaultJournalPath
	if c1, t1 := snap(); t0 != -1 && (c0 != c1 || t0 != t1) {
		fmt.Fprintf(os.Stderr, "FAIL: tests changed the real journal %s\n", real)
		return 1
	}
	return code
}

// CV-QA-7: was TestJournalPathHome.
func TestMove_JournalPathHome(t *testing.T) {
	t.Setenv("CLEANVIBE_HOME", `C:\x`)
	clSetenv(t, "LOCALAPPDATA", `C:\other`)
	if got := safefs.DefaultJournalPath(); got != `C:\x\moves.json` {
		t.Fatalf("home set: %s", got)
	}
	t.Setenv("CLEANVIBE_HOME", "")
	if got := safefs.DefaultJournalPath(); got != `C:\other\cleanvibe\moves.json` {
		t.Fatalf("home unset: %s", got)
	}
}

// The guard only catches a change if the test run can see it: unit tests must never use the default path.
// CV-QA-7: was TestJournalPathIsTempInTests.
func TestMove_JournalPathIsTempInTests(t *testing.T) {
	if p := journalPath(); p == safefs.DefaultJournalPath() {
		t.Fatalf("tests use the real journal path %s", p)
	}
}
