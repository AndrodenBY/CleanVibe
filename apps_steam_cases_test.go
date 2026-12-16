//go:build windows

package main

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func sorted(s []string) []string { sort.Strings(s); return s }

// CV-QA-7: was TestVDFCases.
func TestApps_VDFCases(t *testing.T) {
	cases := []struct {
		id, text string
		want     []string
	}{
		{"P1", `"libraryfolders" { "0" { "path" "C:\\Steam" } "1" { "path" "D:\\Lib Ünï" } }`, []string{`C:\Steam`, `D:\Lib Ünï`}},
		{"P2", `"libraryfolders" { "0" "C:\\Steam" "1" "D:\\Games" "contentstatsid" "123" }`, []string{`C:\Steam`, `D:\Games`}},
		{"P3", "// comment\n\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\"C:\\\\S\"\n\t\t\"apps\"\n\t\t{\n\t\t\t\"1\" \"2\"\n\t\t}\n\t}\n}", []string{`C:\S`}},
		{"P10", `"LibraryFolders" { "0" { "PATH" "C:\\S" } }`, []string{`C:\S`}},
		{"N1", ``, nil},
		{"N2a", `"libraryfolders" { "0" { "path" "C:\\unterminated`, nil},
		{"N2b", `"libraryfolders" { "0" { "path" "C:\\S" } } } }`, []string{`C:\S`}},
		{"N2c", `{{{`, nil},
		{"N2d", `"libraryfolders"`, nil},
		{"N3", `"other" { "0" { "path" "C:\\S" } }`, nil},
		{"N3b", `"libraryfolders" { "0" { "nopath" "x" } }`, nil},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			got := sorted(steamLibraries(c.text))
			if c.id == "N2a" { // partial result is allowed; no panic is the rule
				return
			}
			if strings.Join(got, "|") != strings.Join(sorted(c.want), "|") {
				t.Errorf("got %v want %v", got, c.want)
			}
		})
	}
}

// CV-QA-7: was TestACFCases.
func TestApps_ACFCases(t *testing.T) {
	good := func(extra string) string {
		return `"AppState" { "appid" "1" "name" "Gäme \"Ünï\"" "installdir" "Dir X" ` + extra + ` }`
	}
	t.Run("P4_P5", func(t *testing.T) {
		a, ok := steamGame(good(`"SizeOnDisk" "999"`), `C:\L`)
		if !ok || a.Name != `Gäme "Ünï"` || a.Dir != `C:\L\steamapps\common\Dir X` || a.Size != 999 || a.Source != "steam" {
			t.Errorf("%+v %v", a, ok)
		}
	})
	t.Run("P6", func(t *testing.T) {
		if a, ok := steamGame(good(``), `C:\L`); !ok || a.Size != 0 {
			t.Errorf("%+v %v", a, ok)
		}
		if a, ok := steamGame(good(`"SizeOnDisk" "notanumber"`), `C:\L`); !ok || a.Size != 0 {
			t.Errorf("bad size: %+v %v", a, ok)
		}
	})
	for id, txt := range map[string]string{
		"N4a": ``, "N4b": `garbage`, "N4c": `"AppState"`,
		"N5a": `"AppState" { "installdir" "X" }`, "N5b": `"AppState" { "name" "X" }`,
		"N6a": `"AppState" { "name" "X" "installdir" "a\\b" }`, "N6b": `"AppState" { "name" "X" "installdir" "a/b" }`,
		"N6c": `"AppState" { "name" "X" "installdir" ".." }`, "N6d": `"AppState" { "name" "X" "installdir" "" }`,
	} {
		t.Run(id, func(t *testing.T) {
			if _, ok := steamGame(txt, `C:\L`); ok {
				t.Error("must be refused")
			}
		})
	}
	t.Run("N10", func(t *testing.T) {
		a, ok := steamGame(`"AppState" { "name" "{" "installdir" "X" }`, `C:\L`)
		if !ok || a.Name != "{" || !strings.HasSuffix(a.Dir, `\X`) {
			t.Errorf("%+v %v", a, ok)
		}
	})
}

func esc(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }

// CV-QA-7: was TestSteamGamesCases.
func TestApps_SteamGamesCases(t *testing.T) {
	root := t.TempDir()
	sc := tscope(root)
	main := filepath.Join(root, "Steam")
	lib2 := filepath.Join(root, "Lib2")
	game := func(lib, id, name, dir string, mkdir bool) {
		if mkdir {
			tmkdir(t, lib, "steamapps", "common", dir)
		}
		twrite(t, filepath.Join(lib, "steamapps", "appmanifest_"+id+".acf"), `"AppState" { "name" "`+name+`" "installdir" "`+dir+`" "SizeOnDisk" "10" }`)
	}
	game(main, "1", "One", "One", true)
	game(main, "2", "Two", "Two", true)
	game(lib2, "3", "Three Ünï", "Three", true)
	game(lib2, "4", "Missing", "Missing", false)
	twrite(t, filepath.Join(lib2, "steamapps", "appmanifest_5.acf"), "junk")
	twrite(t, filepath.Join(lib2, "steamapps", "appmanifest_6.acf"), "")
	t.Run("P9_main_without_vdf", func(t *testing.T) {
		if got := names(steamGames(main, sc)); !got["One"] || !got["Two"] || len(got) != 2 {
			t.Errorf("%v", got)
		}
	})
	twrite(t, filepath.Join(main, "steamapps", "libraryfolders.vdf"),
		`"libraryfolders" { "0" { "path" "`+esc(main)+`" } "1" { "path" "`+esc(lib2)+`" } "2" { "path" "`+esc(strings.ToUpper(lib2))+`" } }`)
	t.Run("P7_P8_N4_N7", func(t *testing.T) {
		got := names(steamGames(main, sc))
		if len(got) != 3 || !got["One"] || !got["Two"] || !got["Three Ünï"] {
			t.Errorf("%v", got)
		}
		n := 0
		for _, g := range steamGames(main, sc) {
			if g.Name == "Three Ünï" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("library twice must list the game once, got %d", n)
		}
	})
	t.Run("N8_other_drive", func(t *testing.T) {
		if got := steamGames(main, scope{Drive: "Q:", Win: sc.Win}); len(got) != 0 {
			t.Errorf("%v", got)
		}
	})
	t.Run("N9_no_steam", func(t *testing.T) {
		if got := steamGames(filepath.Join(root, "none"), sc); len(got) != 0 {
			t.Errorf("%v", got)
		}
	})
	t.Run("empty_vdf", func(t *testing.T) {
		twrite(t, filepath.Join(main, "steamapps", "libraryfolders.vdf"), "")
		if got := names(steamGames(main, sc)); len(got) != 2 {
			t.Errorf("%v", got)
		}
	})
}
