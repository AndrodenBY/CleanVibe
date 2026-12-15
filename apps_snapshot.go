//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// snapEntry is one app in a snapshot file.
type snapEntry struct{ Name, Publisher, Dir, Source string }

func toSnap(list []appInfo) []snapEntry {
	out := make([]snapEntry, 0, len(list))
	for _, a := range list {
		out = append(out, snapEntry{a.Name, a.Publisher, a.Dir, a.Source})
	}
	return out
}

// writeSnapshot saves the list as JSON. It writes <path>.tmp first, so a failure keeps the old file.
func writeSnapshot(path string, list []appInfo) error {
	b, err := json.MarshalIndent(toSnap(list), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp) // ignored: best-effort cleanup of the temp file, the rename error is returned
		return err
	}
	return nil
}

func loadSnapshot(path string) ([]snapEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s []snapEntry
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: not a snapshot: %w", path, err)
	}
	return s, nil
}

// uninstalledSince returns apps in old whose folder is not in now.
// ponytail: matches by folder; an update that renames the folder (versioned folders) shows as uninstalled.
func uninstalledSince(old, now []snapEntry) (gone []snapEntry) {
	have := map[string]bool{}
	for _, n := range now {
		have[strings.ToLower(n.Dir)] = true
	}
	for _, o := range old {
		if !have[strings.ToLower(o.Dir)] {
			gone = append(gone, o)
		}
	}
	return
}
