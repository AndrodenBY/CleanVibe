//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cleanvibe/internal/vdf"
	"golang.org/x/sys/windows/registry"
)

// steamLibraries returns library folders from the text of libraryfolders.vdf.
func steamLibraries(text string) (libs []string) {
	root, _ := vdf.Parse(text)["libraryfolders"].(vdf.Tree) // ignored: bad file gives nil map, loop is empty
	for k, v := range root {
		switch x := v.(type) {
		case vdf.Tree: // new format: "0" { "path" "D:\\Games" ... }
			if p := x.Str("path"); p != "" {
				libs = append(libs, filepath.Clean(p))
			}
		case string: // old format: "1" "D:\\Games"
			if _, err := strconv.Atoi(k); err == nil && strings.ContainsAny(x, `\/`) {
				libs = append(libs, filepath.Clean(x))
			}
		}
	}
	return
}

// steamGame parses one appmanifest_*.acf.
func steamGame(text, library string) (a appInfo, ok bool) {
	st, _ := vdf.Parse(text)["appstate"].(vdf.Tree) // ignored: bad file gives nil map, caller checks fields
	name, dir := st.Str("name"), st.Str("installdir")
	if name == "" || dir == "" || strings.ContainsAny(dir, `\/`) || dir == ".." {
		return a, false
	}
	size, _ := strconv.ParseInt(st.Str("sizeondisk"), 10, 64) // ignored: bad number gives 0, size is only shown
	return appInfo{Name: name, Dir: filepath.Join(library, "steamapps", "common", dir), Source: "steam", Size: size}, true
}

// steamGames lists games in all libraries whose folder exists on the system drive.
func steamGames(steamPath string, sc scope) (res []appInfo) {
	libs := []string{steamPath}
	if b, err := os.ReadFile(filepath.Join(steamPath, "steamapps", "libraryfolders.vdf")); err == nil {
		libs = append(libs, steamLibraries(string(b))...)
	}
	seen := map[string]bool{}
	for _, l := range libs {
		if seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		files, _ := filepath.Glob(filepath.Join(l, "steamapps", "appmanifest_*.acf")) // ignored: only a bad pattern errors, the pattern is fixed
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if a, ok := steamGame(string(b), l); ok && sc.okDir(a.Dir) {
				res = append(res, a)
			}
		}
	}
	return
}

func steamRoot() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, _ := k.GetStringValue("SteamPath") // ignored: missing value gives "", handled below
	return filepath.FromSlash(p)
}
