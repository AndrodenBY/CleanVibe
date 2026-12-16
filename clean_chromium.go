//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Caches of a Chromium profile folder. Never Local Storage, IndexedDB, Session Storage or Cookies.
var clChromiumCaches = []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache",
	"DawnWebGPUCache", "GrShaderCache", "ShaderCache", `Crashpad\reports`}

// Profile markers: a folder needs at least 2.
var clChromiumMarkers = []string{"Local State", "Preferences", "Local Storage", "Network"}

// Cache structure: at least 1 must exist (disk cache layout of Chromium, not just a folder called Cache).
var clChromiumShape = []string{`Cache\Cache_Data`, `Cache\index`, `Code Cache\js`, `Code Cache\wasm`, `GPUCache\index`, `GPUCache\data_0`}

// clIsChromium reports whether dir (a real folder, not a link) has a Chromium signature.
func clIsChromium(dir string) bool {
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() || clIsLink(fi) {
		return false
	}
	has := func(names []string) (n int) {
		for _, m := range names {
			if _, err := os.Lstat(filepath.Join(dir, m)); err == nil {
				n++
			}
		}
		return
	}
	return has(clChromiumMarkers) >= 2 && has(clChromiumShape) >= 1
}

// clChromiumApp is one verified app folder with its cache folders and the program names to check.
type clChromiumApp struct {
	Name  string
	Paths []string
	Exes  []string
}

// clChromiumApps looks at first-level folders of every path (they must end in "\*" style roots: only the
// direct children are checked). ponytail: the exe guess is the folder name; add a lookup via ownerOf if apps differ.
func (r clRule) clChromiumApps() []clChromiumApp {
	var out []clChromiumApp
	seen := map[string]bool{}
	for _, p := range r.Paths {
		root, ok := clExpand(strings.TrimSuffix(p, `\*`))
		if !ok || !strings.HasSuffix(p, `\*`) || strings.ContainsAny(root, "*?") {
			continue
		}
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			dir := filepath.Join(root, e.Name())
			if !e.IsDir() || seen[strings.ToLower(dir)] || !clIsChromium(dir) {
				continue
			}
			seen[strings.ToLower(dir)] = true
			a := clChromiumApp{Name: e.Name(), Exes: []string{e.Name() + ".exe"}}
			if n := strings.ReplaceAll(e.Name(), " ", ""); n != e.Name() {
				a.Exes = append(a.Exes, n+".exe")
			}
			a.Exes = append(a.Exes, clOwnerExes(dir)...)
			for _, c := range clChromiumCaches {
				sub := filepath.Join(dir, c)
				if _, err := os.Lstat(sub); err == nil {
					a.Paths = append(a.Paths, sub)
				}
			}
			if len(a.Paths) > 0 {
				out = append(out, a)
			}
		}
	}
	return out
}
