//go:build windows

package main

import "testing"

// CV-QA-7: was TestOwnerOf.
func TestApps_OwnerOf(t *testing.T) {
	ix := newOwnerIndex([]appInfo{
		{Name: "Visual Studio Code", Publisher: "Microsoft Corporation", Exes: []string{"Code.exe"}},
		{Name: "Google Chrome", Publisher: "Google LLC", Exes: []string{"chrome.exe"}},
		{Name: "Codec Pack", Publisher: "Acme Inc"},
		{Name: "Notepad++ 8.6", Exes: []string{"notepad++.exe"}},
	})
	roots := []string{`C:\U\AppData\Local`, `C:\U\AppData\Roaming`}
	cases := []struct {
		path, want string
		ok         bool
	}{
		{`C:\U\AppData\Local\Code\Cache`, "Visual Studio Code", true},           // AC1
		{`C:\U\AppData\Roaming\Google\Chrome\User Data`, "Google Chrome", true}, // AC2
		{`C:\U\AppData\Local\Code`, "Visual Studio Code", true},                 // exe name wins
		{`C:\U\AppData\Local\Codex`, "", false},                                 // AC3: short, no contains
		{`C:\U\AppData\Local\Microsoft\Windows`, "", false},                     // AC4 deny list
		{`C:\U\Other\Code`, "", false},                                          // outside roots
		{`C:\U\AppData\Local`, "", false},                                       // the root itself
		{``, "", false},                                                         // empty
		{`C:\U\AppData\Roaming\notepad++\config.xml`, "Notepad++ 8.6", true},    // symbols are dropped
		{`C:\U\AppData\Local\Acme Software\Foo`, "Codec Pack", true},            // publisher, noise word removed
	}
	for _, c := range cases {
		got, ok := ix.ownerOf(c.path, roots)
		if got != c.want || ok != c.ok {
			t.Errorf("ownerOf(%q) = %q,%v want %q,%v", c.path, got, ok, c.want, c.ok)
		}
	}
	if _, ok := ownerOf(""); ok {
		t.Error("empty path must have no owner")
	}
}
