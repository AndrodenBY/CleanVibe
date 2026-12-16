//go:build windows

package main

import (
	"os"
	"strings"
)

// CV-APPS-7: moveability line for `apps --details`. Read only, no move is started.

// moveStatus is "movable", "blocked: <reasons>" or "unknown" (folder cannot be read).
// svcs is read once by the caller: the registry scan is the slow part.
func moveStatus(dir string, svcs []svcEntry) string {
	if _, err := os.ReadDir(dir); err != nil {
		return "unknown (" + err.Error() + ")"
	}
	b := blockersOf(dir, listFilesFn(dir), svcs)
	if len(b) == 0 {
		return "movable"
	}
	return "blocked: " + strings.Join(b, "; ")
}
