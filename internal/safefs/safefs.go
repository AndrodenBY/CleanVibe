//go:build windows

// Package safefs is the safety core: the deny list, the path canon and the journal I/O (CV-GO-8).
// guard_test.go fails when code outside this package gets a new os.Remove, os.RemoveAll or os.Rename.
package safefs

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Options holds the functions that tests replace. Production values never change.
type Options struct {
	JournalPath func() string                              // path of moves.json
	FreeBytes   func(p string) (int64, error)              // free space on the drive of p
	FinalPath   func(p string) (string, error)             // real path of an existing path, see finalPathOf
	MoveFileEx  func(from, to *uint16, flags uint32) error // replaces the journal file
}

// Opts is what the program uses.
var Opts = Options{JournalPath: DefaultJournalPath, FreeBytes: freeBytes, FinalPath: finalPathOf, MoveFileEx: windows.MoveFileEx}

// NearestExisting walks up from p to the first folder that exists.
func NearestExisting(p string) string {
	for {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		up := filepath.Dir(p)
		if up == p {
			return p
		}
		p = up
	}
}

func freeBytes(p string) (int64, error) {
	ptr, err := windows.UTF16PtrFromString(NearestExisting(p))
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &avail, &total, &free); err != nil {
		return 0, err
	}
	return int64(avail), nil
}
