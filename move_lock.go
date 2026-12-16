//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const lockBusyMsg = "another cleanvibe move or undo is running"

// lockFile is the open lock handle of this process (nil when not held).
var lockFile *os.File

// lockPath sits next to the journal, so tests that redirect journalPath stay isolated.
func lockPath() string {
	return filepath.Join(filepath.Dir(journalPath()), "cleanvibe.lock")
}

// acquireLock takes an exclusive LockFileEx on cleanvibe.lock and returns the release func.
// Windows frees the lock if the process dies. A nested call in the same process is a no-op
// (move and undo call recoverMoves, which also locks).
func acquireLock() (func(), error) {
	if lockFile != nil {
		return func() {}, nil
	}
	p := lockPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, fmt.Errorf("cannot write journal: no lock file: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("cannot write journal: no lock file: %w", err)
	}
	ol := new(windows.Overlapped)
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol)
	if err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, errors.New(lockBusyMsg)
		}
		return nil, fmt.Errorf("cannot lock %s: %w", p, err)
	}
	lockFile = f
	return func() {
		windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol) // ignored: closing the handle frees the lock anyway
		f.Close()
		lockFile = nil
	}, nil
}
