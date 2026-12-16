//go:build windows

package main

import (
	"path/filepath"
	"testing"
)

const testVDF = `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"apps" { "10" "123" }
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
	}
}`

// CV-QA-7: was TestSteamLibraries.
func TestApps_SteamLibraries(t *testing.T) { // AC1
	libs := steamLibraries(testVDF)
	got := map[string]bool{}
	for _, l := range libs {
		got[l] = true
	}
	if len(libs) != 2 || !got[`C:\Program Files (x86)\Steam`] || !got[`D:\SteamLibrary`] {
		t.Errorf("libs = %v", libs)
	}
}

// CV-QA-7: was TestSteamGame.
func TestApps_SteamGame(t *testing.T) { // AC2
	acf := `"AppState"
{
	"appid"		"10"
	"name"		"Counter \"Strike\""
	"installdir"		"Counter-Strike"
	"SizeOnDisk"		"123456"
}`
	a, ok := steamGame(acf, `C:\Lib`)
	if !ok || a.Name != `Counter "Strike"` || a.Dir != `C:\Lib\steamapps\common\Counter-Strike` || a.Size != 123456 {
		t.Errorf("%+v %v", a, ok)
	}
	if _, ok := steamGame(`"AppState" { "name" "X" "installdir" "..\\evil" }`, `C:\Lib`); ok {
		t.Error("installdir with a path separator must be refused")
	}
	if _, ok := steamGame(`garbage {{{`, `C:\Lib`); ok { // AC4
		t.Error("broken manifest must be skipped")
	}
}

// CV-QA-7: was TestSteamGames.
func TestApps_SteamGames(t *testing.T) { // AC3, AC4
	root := t.TempDir()
	sc := tscope(root)
	lib := filepath.Join(root, "Steam")
	tmkdir(t, lib, "steamapps", "common", "Game1")
	twrite(t, filepath.Join(lib, "steamapps", "appmanifest_1.acf"), `"AppState" { "name" "Game1" "installdir" "Game1" "SizeOnDisk" "5" }`)
	twrite(t, filepath.Join(lib, "steamapps", "appmanifest_2.acf"), `"AppState" { "name" "Gone" "installdir" "Gone" }`)
	twrite(t, filepath.Join(lib, "steamapps", "appmanifest_3.acf"), `not a manifest`)
	got := steamGames(lib, sc)
	if len(got) != 1 || got[0].Name != "Game1" || got[0].Source != "steam" {
		t.Errorf("got %+v", got)
	}
	if got := steamGames(filepath.Join(root, "nosteam"), sc); len(got) != 0 {
		t.Errorf("missing steam: %+v", got)
	}
	other := scope{Drive: "Z:", Win: sc.Win}
	if got := steamGames(lib, other); len(got) != 0 {
		t.Errorf("other drive: %+v", got)
	}
}
