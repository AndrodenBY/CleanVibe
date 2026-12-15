//go:build windows && !crashtest

package main

// Release build: the test hooks do nothing. The real ones are in move_testhook.go
// (-tags crashtest). The binary ignores CLEANVIBE_CRASH_AT, CLEANVIBE_FORCE_COPY
// and CLEANVIBE_FAKE_FREE.
func crashAt(string) {}
