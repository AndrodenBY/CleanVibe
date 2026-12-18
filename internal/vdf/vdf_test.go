package vdf

import "testing"

// CV-GO-7: parser cases taken from the Steam tests in main, so this package is covered on any OS.
func TestApps_VDFParse(t *testing.T) {
	v := Parse(`// comment
"LibraryFolders"
{
	"0" { "path" "C:\\Program Files (x86)\\Steam" "apps" { "10" "123" } }
	"1" "D:\\Old"
	"q" "say \"hi\"\tnow\n"
	"brace" "{"
}`)
	root, ok := v["libraryfolders"].(Tree)
	if !ok {
		t.Fatalf("keys are not lower-cased or block missing: %v", v)
	}
	if p := root["0"].(Tree).Str("path"); p != `C:\Program Files (x86)\Steam` {
		t.Errorf("path = %q", p)
	}
	if _, ok := root["0"].(Tree)["apps"].(Tree); !ok {
		t.Error("nested block lost")
	}
	if s := root.Str("1"); s != `D:\Old` {
		t.Errorf("old format = %q", s)
	}
	if s := root.Str("q"); s != "say \"hi\"\tnow\n" {
		t.Errorf("escapes = %q", s)
	}
	if s := root.Str("brace"); s != "{" {
		t.Errorf("quoted brace = %q", s)
	}
	if root.Str("0") != "" || root.Str("missing") != "" {
		t.Error("Str of a block or a missing key must be empty")
	}
	for _, bad := range []string{``, `"a" {`, `}}}`, `"a" "b`, `"a"`, `garbage {{{`} {
		_ = Parse(bad) // must not panic
	}
}

// CV-GO-7: parser half of FuzzApps_VDF (main), same seeds.
func FuzzApps_VDFParse(f *testing.F) {
	for _, s := range []string{
		``, `"libraryfolders" { "0" { "path" "D:\\Games" } "1" "E:\\Lib" }`,
		`"AppState" { "name" "X" "installdir" "X" "SizeOnDisk" "12" }`,
		`"a" {`, `}}}`, `"a" "b`, "\"\x00\"", `"a" { "b" { "c" { } } }`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { _ = Parse(s).Str("a") })
}
