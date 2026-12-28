//go:build windows && crashtest

package main

import (
	"os"
	"strconv"
	"time"

	"cleanvibe/internal/safefs"
)

// Test hooks for the end-to-end tests. They read three environment variables.
// This file builds only with -tags crashtest. The release build uses
// move_testhook_off.go and ignores these variables.
//
//	CLEANVIBE_CRASH_AT=before-<state>|after-<state>  exit with code 3 at that journal step, or at "probe-renamed" (between the two probe renames)
//	                                                 undo steps: before-/after-undoing, undo-unlinked, undo-copied, before-/after-restored, undo-moved, before-/after-undone
//	CLEANVIBE_HOLD_AT=before-<state>|after-<state>   sleep 5 minutes at that step (lock stays held)
//	CLEANVIBE_FORCE_COPY=1                          treat every target as another drive (copy path)
//	CLEANVIBE_FAKE_FREE=<bytes>                      report this many free bytes on the target drive
func init() {
	if os.Getenv("CLEANVIBE_FORCE_COPY") != "" {
		sameVolume = func(a, b string) bool { return false }
	}
	if v := os.Getenv("CLEANVIBE_FAKE_FREE"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			safefs.Opts.FreeBytes = func(string) (int64, error) { return n, nil }
		}
	}
}

// crashAt stops the process at a named journal step (see CLEANVIBE_CRASH_AT).
func crashAt(step string) {
	if os.Getenv("CLEANVIBE_CRASH_AT") == step {
		os.Exit(3)
	}
	if os.Getenv("CLEANVIBE_HOLD_AT") == step {
		time.Sleep(5 * time.Minute) // keeps the lock held until the test kills the process
	}
}
