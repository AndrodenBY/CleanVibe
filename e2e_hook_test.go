//go:build windows

package main

import "testing"

// The release binary must ignore the test hook variables. The crashtest binary must obey them.
// CV-QA-7: was TestE2E_HooksOffInReleaseBinary.
func TestMove_E2E_HooksOffInReleaseBinary(t *testing.T) {
	e := newE2E(t)
	e.register()
	// Plain binary: crash, forced copy and fake free space are all ignored, so the move works.
	out, code := e.runBin(e2ePlainBinary(t), []string{
		"CLEANVIBE_CRASH_AT=before-done", "CLEANVIBE_FAKE_FREE=1",
	}, "move", e.src, e.dst)
	if code != 0 {
		t.Fatalf("plain binary obeyed a test hook: code %d\n%s", code, out)
	}
}

// CV-QA-7: was TestE2E_HooksOnInCrashtestBinary.
func TestMove_E2E_HooksOnInCrashtestBinary(t *testing.T) {
	e := newE2E(t)
	e.register()
	out, code := e.run([]string{"CLEANVIBE_FORCE_COPY=1", "CLEANVIBE_CRASH_AT=before-done"}, "move", e.src, e.dst)
	if code != 3 {
		t.Fatalf("crashtest binary did not crash: code %d\n%s", code, out)
	}
}
