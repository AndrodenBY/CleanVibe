//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

const maxExes = 40

var binNames = []string{"bin", "x64", "win64", "app"}

// skipNames are folders that are never an app by themselves.
var skipNames = map[string]bool{
	"common files": true, "windowsapps": true, "modifiablewindowsapps": true, "internet explorer": true,
	"windows nt": true, "windows defender": true, "windowspowershell": true, "$recycle.bin": true,
	"system volume information": true, "uninstall information": true, "installshield installation information": true,
}

// countExes counts .exe files in dir and in its bin-like sub-folders.
func countExes(dir string) (n int) {
	count := func(d string) {
		ents, _ := os.ReadDir(d) // ignored: unreadable folder is skipped
		for _, e := range ents {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
				n++
			}
		}
	}
	count(dir)
	for _, b := range binNames {
		count(filepath.Join(dir, b))
	}
	return
}

// folderApps lists children of roots that look like apps (1..40 exe files) and are not already known.
// known holds the folders of registry apps; a child equal to, holding, or inside one is skipped.
func folderApps(roots []string, known []string) (res []appInfo) {
	seen := map[string]bool{}
	for _, r := range roots {
		ents, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := e.Name()
			if !e.IsDir() || skipNames[strings.ToLower(name)] || strings.HasPrefix(strings.ToLower(name), "microsoft") || strings.HasPrefix(strings.ToLower(name), "windows") {
				continue
			}
			dir := filepath.Join(r, name)
			if seen[strings.ToLower(dir)] || isKnown(dir, known) {
				continue
			}
			if n := countExes(dir); n < 1 || n > maxExes {
				continue
			}
			seen[strings.ToLower(dir)] = true
			res = append(res, appInfo{Name: name, Dir: dir, Source: "folder"})
		}
	}
	return
}

func isKnown(dir string, known []string) bool {
	for _, k := range known {
		if underOrEq(dir, k) || underOrEq(k, dir) {
			return true
		}
	}
	return false
}

// folderRoots are the places where unregistered apps usually live on the system drive.
func folderRoots(sc scope) (r []string) {
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if p := os.Getenv(v); p != "" {
			r = append(r, p)
		}
	}
	for _, n := range []string{"Apps", "Programs", "Games", "Portable", "PortableApps"} {
		r = append(r, sc.Drive+`\`+n)
	}
	return
}
