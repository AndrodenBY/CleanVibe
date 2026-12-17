//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// CV-APPS-11: `apps --on-c` lists non-OS apps on C: by size with a move-safety tier.
// SYSTEM-BOUND comes from moveBlockers (CV-MOVE-13); there is no second blocker list.

const onCUsage = "usage: cleanvibe apps --on-c [--json]"

// runtimeRe matches runtimes that other software needs (never listed as an app to move).
var runtimeRe = regexp.MustCompile(`(?i)visual c\+\+|vc_?redist|\.net (core|runtime|desktop|framework|sdk)|microsoft \.net|aspnet|windows desktop runtime`)

type stowaway struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
	Tier string `json:"tier"`
	Kind string `json:"kind"`
	Note string `json:"note,omitempty"`
	Size int64  `json:"size"`
}

// offCFn reports whether dir is a junction that leads to a volume other than C: (0 B on C:). Seam for tests.
var offCFn = func(dir string) bool {
	if !isJunction(dir) {
		return false
	}
	t, err := finalPath(dir)
	return err == nil && !strings.EqualFold(filepath.VolumeName(t), defaultScope().Drive)
}

// squirrelRoot returns the Squirrel app root for dir (the folder with Update.exe and app-<ver>), or "".
func squirrelRoot(dir string) string {
	for _, c := range []string{dir, filepath.Dir(dir)} {
		if _, err := os.Stat(filepath.Join(c, "Update.exe")); err == nil && hasAppDir(c) {
			return c
		}
	}
	return ""
}

func hasAppDir(root string) bool {
	es, _ := os.ReadDir(root) // ignored: unreadable means no app-<ver> found
	for _, e := range es {
		if e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "app-") {
			return true
		}
	}
	return false
}

// perUserApps finds installs with no (or a thin) registry entry:
// %LOCALAPPDATA%\Programs\* and Squirrel roots %LOCALAPPDATA%\<App>.
func perUserApps() (out []appInfo) {
	la := os.Getenv("LOCALAPPDATA")
	if la == "" {
		return
	}
	add := func(d string) { out = append(out, appInfo{Name: filepath.Base(d), Dir: d, Source: "per-user"}) }
	if es, err := os.ReadDir(filepath.Join(la, "Programs")); err == nil {
		for _, e := range es {
			if e.IsDir() {
				add(filepath.Join(la, "Programs", e.Name()))
			}
		}
	}
	es, _ := os.ReadDir(la) // ignored: unreadable means no Squirrel roots
	for _, e := range es {
		if d := filepath.Join(la, e.Name()); e.IsDir() && squirrelRoot(d) == d {
			add(d)
		}
	}
	return
}

func electronUpdater(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "resources", "app-update.yml"))
	return err == nil
}

// classifyTier gives the tier of one app folder.
func classifyTier(dir string) (tier, note string) {
	if _, err := os.ReadDir(dir); err != nil {
		return "unknown", "cannot read the folder: " + err.Error()
	}
	if b := moveBlockers(dir); len(b) > 0 {
		return "SYSTEM-BOUND", strings.Join(b, "; ")
	}
	if squirrelRoot(dir) == dir {
		return "CAUTION", "Squirrel app: move the whole " + dir + " folder, not app-<version>. An update may replace the junction (see `doctor`)"
	}
	if electronUpdater(dir) {
		return "CAUTION", "self-updating (Electron updater): an update may replace the junction (see `doctor`)"
	}
	return "SAFE", ""
}

// installKind labels how the app was installed (CV-APPS-15). Report only: it never changes the tier.
func installKind(dir string, msi bool) string {
	switch {
	case squirrelRoot(dir) == dir:
		return "squirrel"
	case electronUpdater(dir):
		return "electron"
	case msi:
		return "msi"
	}
	return "win32"
}

func stowaways() []stowaway {
	var res []stowaway
	seen := map[string]bool{}
	for _, a := range append(installedAppsFn(), perUserApps()...) {
		if runtimeRe.MatchString(a.Name) || runtimeRe.MatchString(strings.ReplaceAll(filepath.Base(a.Dir), "_", " ")) {
			continue
		}
		dir := a.Dir
		if r := squirrelRoot(dir); r != "" {
			dir = r // the unit to move is the app root
		}
		k := strings.ToLower(filepath.Clean(dir))
		if seen[k] || offCFn(dir) {
			continue
		}
		seen[k] = true
		tier, note := classifyTier(dir)
		res = append(res, stowaway{a.Name, dir, tier, installKind(dir, a.MSI), note, 0})
	}
	dirs := make([]string, len(res))
	for i := range res {
		dirs[i] = res[i].Dir
	}
	for i, n := range dirSizes(dirs) {
		res[i].Size = n
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].Size > res[j].Size })
	return res
}

func onCCmd(args []string, w io.Writer) error {
	if len(args) == 1 && args[0] == "--json" {
		return jsonOnC(w)
	}
	if len(args) > 0 {
		return fmt.Errorf("unknown argument %q. %s", args[0], onCUsage)
	}
	for _, s := range stowaways() {
		fmt.Fprintf(w, "%10s  %-12s  %-8s  %-40.40s  %s\n", human(s.Size), s.Tier, s.Kind, s.Name, s.Dir)
		if s.Note != "" {
			fmt.Fprintf(w, "            %s\n", s.Note)
		}
	}
	printGiants(w, giants())
	return nil
}
