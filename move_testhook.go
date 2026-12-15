//go:build windows

package main

import (
	"os"
	"strconv"
)

// Test hooks for the end-to-end tests. They read three environment variables.
// The cost is one os.Getenv per journal write and one per start. No hook does
// anything when the variables are unset, so production behaviour does not change.
//
//	CLEANVIBE_CRASH_AT=before-<state>|after-<state>  exit with code 3 at that journal step
//	CLEANVIBE_FORCE_COPY=1                           treat every target as another drive (copy path)
//	CLEANVIBE_FAKE_FREE=<bytes>                      report this many free bytes on the target drive
func init() {
	if os.Getenv("CLEANVIBE_FORCE_COPY") != "" {
		sameVolume = func(a, b string) bool { return false }
	}
	if v := os.Getenv("CLEANVIBE_FAKE_FREE"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			freeBytes = func(string) (int64, error) { return n, nil }
		}
	}
}

// crashAt stops the process at a named journal step (see CLEANVIBE_CRASH_AT).
func crashAt(step string) {
	if os.Getenv("CLEANVIBE_CRASH_AT") == step {
		os.Exit(3)
	}
}
