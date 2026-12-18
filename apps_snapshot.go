//go:build windows

package main

import "cleanvibe/internal/snapshot"

// snapEntry is one app in a snapshot file (CV-GO-7: the code lives in internal/snapshot).
type snapEntry = snapshot.Entry

var (
	loadSnapshot     = snapshot.Load
	uninstalledSince = snapshot.UninstalledSince
)

func toSnap(list []appInfo) []snapEntry {
	out := make([]snapEntry, 0, len(list))
	for _, a := range list {
		out = append(out, snapEntry{Name: a.Name, Publisher: a.Publisher, Dir: a.Dir, Source: a.Source})
	}
	return out
}

// writeSnapshot saves the list as JSON. It writes <path>.tmp first, so a failure keeps the old file.
func writeSnapshot(path string, list []appInfo) error { return snapshot.Write(path, toSnap(list)) }
