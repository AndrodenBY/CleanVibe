//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"

	"cleanvibe/internal/vdf"

	"cleanvibe/internal/safefs"
)

// CV-QA-7: was FuzzVDF.
func FuzzApps_VDF(f *testing.F) {
	for _, s := range []string{
		``, `"libraryfolders" { "0" { "path" "D:\\Games" } "1" "E:\\Lib" }`,
		`"AppState" { "name" "X" "installdir" "X" "SizeOnDisk" "12" }`,
		`"a" {`, `}}}`, `"a" "b`, "\"\x00\"", `"a" { "b" { "c" { } } }`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_ = vdf.Parse(s)
		_ = steamLibraries(s)
		if a, ok := steamGame(s, `C:\lib`); ok && (a.Name == "" || a.Dir == "") {
			t.Fatalf("ok with empty fields: %+v", a)
		}
	})
}

func fuzzFile(t *testing.T, data []byte) string {
	p := filepath.Join(t.TempDir(), "f.json")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// CV-QA-7: was FuzzJournalReader.
func FuzzMove_JournalReader(f *testing.F) {
	for _, s := range []string{``, `[]`, `null`, `[{"id":"1","src":"a","dst":"b","state":"done","pid":1}]`, `[{"reg":[{}]}]`, `{`, `[1,2]`} {
		f.Add([]byte(s))
	}
	old := safefs.Opts.JournalPath
	f.Cleanup(func() { safefs.Opts.JournalPath = old })
	f.Fuzz(func(t *testing.T, b []byte) {
		p := fuzzFile(t, b)
		safefs.Opts.JournalPath = func() string { return p }
		rs, err := loadJournal()
		if err != nil && rs != nil {
			t.Fatal("records returned with an error")
		}
		for i := range rs {
			_ = rs[i].final()
		}
	})
}

// CV-QA-7: was FuzzSnapshotReader.
func FuzzApps_SnapshotReader(f *testing.F) {
	for _, s := range []string{``, `[]`, `null`, `[{"name":"a","dir":"C:\\a"}]`, `[{}]`, `{`, `"x"`} {
		f.Add([]byte(s), []byte(s))
	}
	f.Fuzz(func(t *testing.T, a, b []byte) {
		x, err1 := loadSnapshot(fuzzFile(t, a))
		y, err2 := loadSnapshot(fuzzFile(t, b))
		if err1 == nil && err2 == nil {
			_ = uninstalledSince(x, y)
		}
	})
}
