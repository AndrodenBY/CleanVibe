//go:build windows

package main

import (
	"strings"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows/registry"
)

type uninstallRoot struct {
	Hive string
	Root registry.Key
	Path string
}

// uninstallRoots is a var so tests can point it at a temp key.
var uninstallRoots = []uninstallRoot{
	{"HKLM", registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{"HKLM", registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{"HKCU", registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
}

func hiveKey(h string) registry.Key {
	if h == "HKCU" {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

// findInstallLocations lists uninstall entries whose InstallLocation is dir (read only).
func findInstallLocations(dir string) (out []regChange) {
	dir = safefs.Norm(dir)
	for _, u := range uninstallRoots {
		parent, err := registry.OpenKey(u.Root, u.Path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		subs, _ := parent.ReadSubKeyNames(-1) // ignored: no names means nothing to rewrite
		parent.Close()                        // ignored: closing a read-only registry key
		for _, s := range subs {
			k, err := registry.OpenKey(u.Root, u.Path+`\`+s, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			loc, _, _ := k.GetStringValue("InstallLocation")      // ignored: missing value gives "", entry is skipped
			k.Close()                                             // ignored: closing a read-only registry key
			if safefs.Norm(strings.TrimRight(loc, `\/`)) == dir { // an installer can write 8.3 names
				out = append(out, regChange{u.Hive, u.Path + `\` + s, loc})
			}
		}
	}
	return
}

// setInstallLocation is a var so tests can simulate a read-only key.
var setInstallLocation = func(c regChange, val string) error {
	k, err := registry.OpenKey(hiveKey(c.Hive), c.Key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("InstallLocation", val)
}

// regRestore writes the saved InstallLocation values back (only where the value is still dst).
func regRestore(r *record) (warn []error) {
	for _, c := range r.Reg {
		k, err := registry.OpenKey(hiveKey(c.Hive), c.Key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		cur, _, _ := k.GetStringValue("InstallLocation") // ignored: missing value gives "", compared below
		k.Close()                                        // ignored: closing a read-only registry key
		if !strings.EqualFold(strings.TrimRight(cur, `\/`), r.Dst) {
			continue
		}
		if err := setInstallLocation(c, c.Value); err != nil {
			warn = append(warn, err)
		}
	}
	return
}
