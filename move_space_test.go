//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"cleanvibe/internal/safefs"
)

// CV-QA-7: was TestT1_P1_NeedBytes.
func TestMove_T1_P1_NeedBytes(t *testing.T) {
	for in, want := range map[int64]int64{0: 0, 1: 1, 1000: 1050, 20: 21} {
		if got := needBytes(in); got != want {
			t.Errorf("needBytes(%d) = %d, want %d", in, got, want)
		}
	}
}

// CV-QA-7: was TestT1_P2_NearestExistingSelf.
func TestMove_T1_P2_NearestExistingSelf(t *testing.T) {
	root := t.TempDir()
	if got := nearestExisting(root); got != root {
		t.Fatalf("got %s", got)
	}
}

// CV-QA-7: was TestT1_P3_NearestExistingAncestor.
func TestMove_T1_P3_NearestExistingAncestor(t *testing.T) {
	root := t.TempDir()
	if got := nearestExisting(filepath.Join(root, "a", "b", "c")); got != root {
		t.Fatalf("got %s", got)
	}
}

// CV-QA-7: was TestT1_P4_NearestExistingSkipsFile.
func TestMove_T1_P4_NearestExistingSkipsFile(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "f.txt")
	os.WriteFile(f, nil, 0o644)
	if got := nearestExisting(filepath.Join(f, "x", "y")); got != root {
		t.Fatalf("got %s", got)
	}
}

// CV-QA-7: was TestT1_P5_ExactFitPasses.
func TestMove_T1_P5_ExactFitPasses(t *testing.T) {
	isolate(t)
	fakeFree(t, 1050)
	if err := checkSpace(t.TempDir(), 1000); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT1_P6_ZeroSizePasses.
func TestMove_T1_P6_ZeroSizePasses(t *testing.T) {
	isolate(t)
	fakeFree(t, 0)
	if err := checkSpace(t.TempDir(), 0); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT1_P7_RealDriveSmallSize.
func TestMove_T1_P7_RealDriveSmallSize(t *testing.T) {
	if err := checkSpace(t.TempDir(), 1000); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT1_N1_OneByteShort.
func TestMove_T1_N1_OneByteShort(t *testing.T) {
	isolate(t)
	fakeFree(t, 1049)
	root := t.TempDir()
	err := checkSpace(root, 1000)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "not enough space", "need 1.0 KB", "free 1.0 KB", filepath.VolumeName(root))
}

// CV-QA-7: was TestT1_N2_FreeSpaceReadError.
func TestMove_T1_N2_FreeSpaceReadError(t *testing.T) {
	isolate(t)
	safefs.Opts.FreeBytes = func(string) (int64, error) { return 0, errors.New("boom") }
	err := checkSpace(t.TempDir(), 1)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "cannot read free space", "boom")
}

// CV-QA-7: was TestT1_N3_ImpossibleSize.
func TestMove_T1_N3_ImpossibleSize(t *testing.T) {
	if err := checkSpace(t.TempDir(), 1<<60); err == nil {
		t.Fatal("expected error")
	}
}

// CV-QA-7: was TestT1_N4_MoveRefusedNothingChanged.
func TestMove_T1_N4_MoveRefusedNothingChanged(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 100)
	_, src, dst := plan(t)
	err := move(src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "not enough space")
	if exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}
