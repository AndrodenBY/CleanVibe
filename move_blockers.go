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

// forceMove is set by `move --force`: soft blockers print as warnings and the move goes on.
// Hard blockers (boot/system services) still refuse.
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

// blockersOf is the pure rule set, hard blockers first. files are paths relative to dir; a folder ends with `\`.
func blockersOf(dir string, files []string, svcs []svcEntry) []string {
	return append(hardBlockersOf(dir, svcs), softBlockersOf(dir, files, svcs)...)
}

// hardBlockersOf lists boot (0) and system (1) services with their image under dir.
// Early boot cannot follow a junction to another volume, so --force cannot override these.
func hardBlockersOf(dir string, svcs []svcEntry) (out []string) {
	for _, s := range svcs {
		if s.Start <= 1 && s.ImagePath != "" && underOrEq(imagePathExe(s.ImagePath), dir) {
			out = append(out, fmt.Sprintf("service %s starts at boot (Start=%d) from %s, even if stopped now", s.Name, s.Start, imagePathExe(s.ImagePath)))
		}
	}
	return
}

// softBlockersOf lists the blockers --force can override.
func softBlockersOf(dir string, files []string, svcs []svcEntry) (out []string) {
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
		if s.Start == 2 && s.ImagePath != "" && underOrEq(imagePathExe(s.ImagePath), dir) {
			out = append(out, fmt.Sprintf("service %s starts automatically (Start=2) from %s, even if stopped now", s.Name, imagePathExe(s.ImagePath)))
		}
	}
	return
}

// checkMoveable always refuses hard blockers. It refuses soft blockers unless forceMove:
// then it prints them as warnings.
func checkMoveable(dir string) error {
	svcs := listServicesFn()
	if h := hardBlockersOf(dir, svcs); len(h) > 0 {
		return fmt.Errorf("this folder cannot be moved:\n  %s\n--force cannot override this: Windows loads the service before it can follow a junction to another drive", strings.Join(h, "\n  "))
	}
	b := softBlockersOf(dir, listFilesFn(dir), svcs)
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
