//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"testing"
)

// CV-QA-7: was TestFolderApps.
func TestApps_FolderApps(t *testing.T) {
	root := t.TempDir()
	games := filepath.Join(root, "Games")
	for i := 0; i < 3; i++ {
		ttouch(t, filepath.Join(games, "Foo", fmt.Sprintf("f%d.exe", i)))
	}
	for i := 0; i < 41; i++ {
		ttouch(t, filepath.Join(games, "Big", fmt.Sprintf("b%d.exe", i)))
	}
	ttouch(t, filepath.Join(games, "Empty", "readme.txt"))
	ttouch(t, filepath.Join(games, "Bar", "bin", "bar.exe"))
	ttouch(t, filepath.Join(games, "Known", "k.exe"))
	ttouch(t, filepath.Join(games, "Common Files", "c.exe"))
	ttouch(t, filepath.Join(games, "Microsoft Thing", "m.exe"))

	got := map[string]bool{}
	for _, a := range folderApps([]string{games, filepath.Join(root, "missing")}, []string{filepath.Join(games, "Known")}) {
		if a.Source != "folder" {
			t.Errorf("source %q", a.Source)
		}
		got[a.Name] = true
	}
	for _, n := range []string{"Foo", "Bar"} { // AC1, AC3
		if !got[n] {
			t.Errorf("%s should be listed", n)
		}
	}
	for _, n := range []string{"Big", "Empty", "Known", "Common Files", "Microsoft Thing"} { // AC2, AC4
		if got[n] {
			t.Errorf("%s must not be listed", n)
		}
	}
	if len(got) != 2 { // AC5: missing root gave no error
		t.Errorf("got %v", got)
	}
}
