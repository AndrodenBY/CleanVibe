//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"
)

// CV-QA-5: kills mutations that survived the first round.

// M24: the free-space compare is exact. Free equal to need passes. One byte less fails.
// CV-QA-7: was TestQA5_CheckSpaceBoundary.
func TestMove_QA5_CheckSpaceBoundary(t *testing.T) {
	old := safefs.Opts.FreeBytes
	defer func() { safefs.Opts.FreeBytes = old }()
	const size = 1000
	need := needBytes(size)
	for _, c := range []struct {
		name string
		free int64
		ok   bool
	}{
		{"pos/free == need => ok", need, true},
		{"pos/free > need => ok", need + 1, true},
		{"neg/free == need-1 => refused", need - 1, false},
		{"neg/free == size (no margin) => refused", size, false},
		{"neg/free == 0 => refused", 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			safefs.Opts.FreeBytes = func(string) (int64, error) { return c.free, nil }
			err := checkSpace(`D:\x`, size)
			if (err == nil) != c.ok {
				t.Errorf("free=%d need=%d err=%v", c.free, need, err)
			}
		})
	}
}

// M25: a junction inside the source stops a cross-volume copy. Nothing is copied.
// CV-QA-7: was TestQA5_CopyRefusesLinkInside.
func TestMove_QA5_CopyRefusesLinkInside(t *testing.T) {
	d := t.TempDir()
	src, dst, other := filepath.Join(d, "src"), filepath.Join(d, "dst"), filepath.Join(d, "other")
	for _, p := range []string{src, other} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(other, "secret.txt"), []byte("y"), 0o644)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(src, "link"), other).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction: %v %s", err, out)
	}
	err := copyVerified(context.Background(), src, dst)
	if err == nil || !strings.Contains(err.Error(), "link or special file") {
		t.Fatalf("err = %v", err)
	}
	if exists(dst) {
		t.Error("target was created")
	}
	if !exists(filepath.Join(other, "secret.txt")) {
		t.Error("link target was touched")
	}
}

// CV-QA-7: was TestQA5_CopyPlainTreeStillWorks.
func TestMove_QA5_CopyPlainTreeStillWorks(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "src"), filepath.Join(d, "dst")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("x"), 0o644)
	if err := copyVerified(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(dst, "sub", "a.txt")) {
		t.Error("file missing in target")
	}
}
