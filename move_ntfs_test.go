//go:build windows

package main

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// CV-MOVE-19: the target volume must be NTFS. Refusal comes before any copy, folder or journal write.

func fakeFS(t *testing.T, name string, err error) {
	t.Helper()
	o := fsNameOf
	fsNameOf = func(string) (string, error) { return name, err }
	t.Cleanup(func() { fsNameOf = o })
}

func TestMove19_P1_NTFSPasses(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	for _, n := range []string{"NTFS", "ntfs"} {
		fakeFS(t, n, nil)
		if err := preflight(src, dst); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}

func TestMove19_N1_NonNTFSRefused(t *testing.T) {
	for _, n := range []string{"exFAT", "FAT32", "ReFS"} {
		isolate(t)
		_, src, dst := plan(t)
		fakeFS(t, n, nil)
		if err := preflight(src, dst); err == nil || !strings.Contains(err.Error(), "NTFS required, got "+n) {
			t.Errorf("%s: preflight %v", n, err)
		}
		if err := move(src, dst); err == nil || exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
			t.Errorf("%s: move not refused cleanly: %v", n, err)
		}
	}
}

func TestMove19_N2_QueryFailureRefused(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	fakeFS(t, "", windows.ERROR_NOT_READY)
	err := move(src, dst)
	if err == nil || !errors.Is(err, windows.ERROR_NOT_READY) || !strings.Contains(err.Error(), "file system") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || !intact(src) || len(readJournal(t)) != 0 {
		t.Fatal("state changed")
	}
}

// The real query on a temp folder (this machine's temp drive must be NTFS for the other tests anyway).
func TestMove19_P2_RealQueryOnTemp(t *testing.T) {
	n, err := volumeFSName(t.TempDir())
	if err != nil || n == "" {
		t.Fatalf("%q %v", n, err)
	}
}
