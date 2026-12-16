//go:build windows

package main

import (
	"fmt"
	"golang.org/x/sys/windows/registry"
	"io"
	"os"
	"strings"
	"time"
)

var uninstallKeys = []struct {
	root registry.Key
	path string
}{
	{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
}

// eachUninstall calls fn for every uninstall entry, opened with write access when possible.
func eachUninstall(fn func(k registry.Key, name, loc string)) {
	for _, u := range uninstallKeys {
		parent, err := registry.OpenKey(u.root, u.path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		subs, _ := parent.ReadSubKeyNames(-1) // ignored: read-only scan, no names means no results
		parent.Close()                        // ignored: closing a read-only registry key
		for _, s := range subs {
			k, err := registry.OpenKey(u.root, u.path+`\`+s, registry.QUERY_VALUE|registry.SET_VALUE)
			if err != nil {
				if k, err = registry.OpenKey(u.root, u.path+`\`+s, registry.QUERY_VALUE); err != nil {
					continue
				}
			}
			name, _, _ := k.GetStringValue("DisplayName")    // ignored: missing value gives "", entry is skipped
			loc, _, _ := k.GetStringValue("InstallLocation") // ignored: missing value gives ""
			fn(k, name, strings.TrimRight(loc, `\/`))
			k.Close() // ignored: closing a read-only registry key
		}
	}
}

// installedApps is the one list every command uses: registry apps, then
// unregistered folders, then Steam games. Sizes and related paths are not filled here.
func installedApps() []appInfo {
	sc := defaultScope()
	list := registryApps(sc)
	add := func(more []appInfo) {
		var known []string
		for _, a := range list {
			known = append(known, a.Dir)
		}
		for _, a := range more {
			dup := false
			for _, k := range known {
				if strings.EqualFold(k, a.Dir) {
					dup = true
				}
			}
			if !dup {
				list = append(list, a)
			}
		}
	}
	var known []string
	for _, a := range list {
		known = append(known, a.Dir)
	}
	add(folderApps(folderRoots(sc), known))
	if sp := steamRootFn(); sp != "" {
		add(steamGames(sp, sc))
	}
	return list
}

const appsUsage = "usage: cleanvibe apps [--details] [--drives] [--snapshot <file>] | apps --recent [N] [--days D] | apps --on-c [--json]"

func parseAppsArgs(args []string) (details bool, snap string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--details":
			details = true
		case "--snapshot":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return false, "", fmt.Errorf("--snapshot needs a file. %s", appsUsage)
			}
			i++
			snap = args[i]
		default:
			return false, "", fmt.Errorf("unknown argument %q. %s", args[i], appsUsage)
		}
	}
	return
}

func apps() error { return appsCmd(os.Args[2:], os.Stdout) }

func appsCmd(args []string, w io.Writer) error {
	if len(args) > 0 && args[0] == "--recent" {
		return recentCmd(args[1:], w, time.Now())
	}
	if len(args) > 0 && args[0] == "--on-c" {
		return onCCmd(args[1:], w)
	}
	drives := false
	var rest []string
	for _, a := range args {
		if a == "--drives" {
			drives = true
		} else {
			rest = append(rest, a)
		}
	}
	details, snap, err := parseAppsArgs(rest)
	if err != nil {
		return err
	}
	list := installedAppsFn()
	if drives { // other fixed drives and the roots file
		var known []string
		for _, a := range list {
			known = append(known, a.Dir)
		}
		for _, a := range rootApps(w) {
			if !isKnown(a.Dir, known) {
				list = append(list, a)
			}
		}
	}
	recs := collectRelatedFn()
	attachRelated(list, recs)
	for i := range list {
		if list[i].Size == 0 {
			list[i].Size = dirSize(list[i].Dir)
		}
	}
	var svcs []svcEntry
	if details {
		svcs = listServicesFn() // read once: the registry scan is the slow part
	}
	for _, a := range list {
		fmt.Fprintf(w, "%10s  %-40.40s  %-11s  %-8s  %s\n", human(a.Size), a.Name, a.Source, a.warnings(), a.Dir)
		if details {
			fmt.Fprintf(w, "            move: %s\n", moveStatus(a.Dir, svcs))
			for _, r := range a.Related {
				fmt.Fprintf(w, "            %s: %s\n", r.Kind, r.Value)
			}
		}
	}
	if snap != "" {
		if err := writeSnapshot(snap, list); err != nil {
			return fmt.Errorf("snapshot not saved: %w", err)
		}
		fmt.Fprintf(w, "snapshot of %d apps saved to %s\n", len(list), snap)
	}
	return nil
}

// Seams so tests can run without the real system.
var (
	steamRootFn      = steamRoot
	installedAppsFn  = installedApps
	collectRelatedFn = collectRelated
)
