//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// CV-MOVE-13: preflight moveability blockers. A folder with one of these breaks when it
// lives on another drive (boot-time drivers and services start before the junction target
// is usable, AppX packages are bound to their path, anti-cheat refuses redirected paths).

// forceMove is set by `move --force`: blockers print as warnings and the move goes on.
var forceMove bool

// svcEntry is one service as read from the registry: Start 0=boot 1=system 2=auto 3=manual 4=disabled.
type svcEntry struct {
	Name, ImagePath string
	Start           uint32
}

// Hooks for tests (production values never change).
var (
	listServicesFn = listServices
	listFilesFn    = listFiles
)

// antiCheat holds lower-case name parts matched against folder and .exe names.
var antiCheat = []string{"easyanticheat", "battleye", "vanguard"}

// moveBlockers returns one message per reason dir should not be moved. It only reads.
func moveBlockers(dir string) []string {
	return blockersOf(dir, listFilesFn(dir), listServicesFn())
}

// blockersOf is the pure rule set. files are paths relative to dir; a folder ends with `\`.
func blockersOf(dir string, files []string, svcs []svcEntry) (out []string) {
	for _, f := range files {
		isDir := strings.HasSuffix(f, `\`)
		base := strings.ToLower(filepath.Base(strings.TrimSuffix(f, `\`)))
		switch {
		case !isDir && strings.HasSuffix(base, ".sys"):
			out = append(out, fmt.Sprintf("driver file %s (a .sys file cannot load from another drive at boot)", f))
		case !isDir && (base == "appxmanifest.xml" || base == "appxblockmap.xml"):
			out = append(out, fmt.Sprintf("packaged (AppX) app: %s (the package is bound to its install path)", f))
		case isDir || strings.HasSuffix(base, ".exe"):
			for _, n := range antiCheat {
				if strings.Contains(base, n) {
					out = append(out, fmt.Sprintf("anti-cheat component %s (it refuses redirected paths)", f))
					break
				}
			}
		}
	}
	for _, s := range svcs {
		if s.Start <= 2 && s.ImagePath != "" && underOrEq(imagePathExe(s.ImagePath), dir) {
			out = append(out, fmt.Sprintf("service %s starts at boot/automatically (Start=%d) from %s, even if stopped now", s.Name, s.Start, imagePathExe(s.ImagePath)))
		}
	}
	return
}

// checkMoveable refuses when blockers exist, unless forceMove: then it prints them as warnings.
func checkMoveable(dir string) error {
	b := moveBlockers(dir)
	if len(b) == 0 {
		return nil
	}
	if forceMove {
		for _, m := range b {
			fmt.Println("warning (--force):", m)
		}
		return nil
	}
	return fmt.Errorf("this folder is not safe to move:\n  %s\nuse --force to move it anyway", strings.Join(b, "\n  "))
}

func listFiles(dir string) (out []string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // ignored: unreadable parts are skipped
		if err != nil || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p) // ignored: p is under dir
		if d.IsDir() {
			rel += `\`
		}
		out = append(out, rel)
		return nil
	})
	return
}

func listServices() (out []svcEntry) {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	names, _ := root.ReadSubKeyNames(-1) // ignored: read-only scan
	root.Close()                         // ignored: closing a read-only registry key
	for _, n := range names {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		img, _, _ := k.GetStringValue("ImagePath") // ignored: missing value gives ""
		start, _, err := k.GetIntegerValue("Start")
		k.Close() // ignored: closing a read-only registry key
		if err == nil && img != "" {
			out = append(out, svcEntry{n, img, uint32(start)})
		}
	}
	return
}
