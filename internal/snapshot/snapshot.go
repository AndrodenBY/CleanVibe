// Package snapshot saves and compares lists of installed apps (apps --snapshot, orphans --snapshot).
package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Entry is one app in a snapshot file.
type Entry struct{ Name, Publisher, Dir, Source string }

// Write saves the list as JSON. It writes <path>.tmp first, so a failure keeps the old file.
func Write(path string, list []Entry) error {
	if list == nil {
		list = []Entry{} // an empty list is saved as [], not null
	}
	b, err := json.MarshalIndent(list, "", "  ")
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

// Load reads a snapshot file. A file that is not a snapshot gives an error that names the file.
func Load(path string) ([]Entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s []Entry
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: not a snapshot: %w", path, err)
	}
	return s, nil
}

// UninstalledSince returns apps in old whose folder is not in now.
// ponytail: matches by folder; an update that renames the folder (versioned folders) shows as uninstalled.
func UninstalledSince(old, now []Entry) (gone []Entry) {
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
