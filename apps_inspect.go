//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CV-APPS-12: `inspect <app>` shows every folder of one app by role and size. Read only.

const (
	rolProgram  = "Program"
	rolShared   = "Shared data"
	rolSettings = "Settings and saves"
	rolCache    = "Disposable cache"
	rolLow      = "Low-integrity data"
)

var inspectRoleOrder = []string{rolProgram, rolShared, rolSettings, rolCache, rolLow}

type inspectFolder struct {
	Role, Path, Note string
	Size             int64
	Cleanable        bool // only a folder of data class cache; everything else is protected
}

// matchApps returns the apps a query names. One exact name wins over partial matches.
func matchApps(list []appInfo, q string) (hits []appInfo) {
	t := normName(q)
	if t == "" {
		return nil
	}
	var exact []appInfo
	for _, a := range list {
		n := normName(a.Name)
		if n == t {
			exact = append(exact, a)
		} else if strings.Contains(n, t) {
			hits = append(hits, a)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return hits
}

type inspectCtx struct {
	ix *ownerIndex
	a  appInfo
}

func (c inspectCtx) owned(root string, dotted bool) (out []inspectFolder) {
	if root == "" {
		return nil
	}
	ents, _ := os.ReadDir(root) // ignored: a missing root has no folders
	pub := normName(c.a.Publisher)
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		name := e.Name()
		if dotted {
			if !strings.HasPrefix(name, ".") {
				continue
			}
			name = name[1:]
		}
		if app, exact, ok := c.ix.Match(name); ok && app == c.a.Name {
			f := inspectFolder{Path: p}
			if !exact {
				f.Note = "similar name"
			}
			out = append(out, f)
		} else if pub != "" && normName(name) == pub { // Vendor\Product
			out = append(out, c.owned(p, false)...)
		}
	}
	return
}

// inspectFolders collects every folder of one app, with role and size.
func inspectFolders(ix *ownerIndex, a appInfo) (res []inspectFolder) {
	c := inspectCtx{ix, a}
	res = append(res, inspectFolder{Role: rolProgram, Path: a.Dir, Size: a.Size})
	add := func(role string, fs []inspectFolder, roaming bool) {
		for _, f := range fs {
			facts := gatherFacts(f.Path)
			f.Size = facts.Disk
			f.Role = role
			if cls := classify(f.Path, roaming, facts); cls == clsCache {
				f.Role, f.Cleanable = rolCache, true
			} else if role == rolLow {
				f.Role = rolLow
			} else {
				f.Role = rolSettings
			}
			res = append(res, f)
		}
	}
	shared := c.owned(os.Getenv("ProgramData"), false)
	paths := make([]string, len(shared))
	for i := range shared {
		paths[i] = shared[i].Path
	}
	for i, n := range dirSizes(paths) {
		shared[i].Role, shared[i].Size = rolShared, n
	}
	res = append(res, shared...)
	local := os.Getenv("LOCALAPPDATA")
	add(rolSettings, c.owned(local, false), false)
	add(rolSettings, c.owned(os.Getenv("APPDATA"), false), true)
	if local != "" {
		add(rolLow, c.owned(filepath.Join(filepath.Dir(local), "LocalLow"), false), false)
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		add(rolSettings, c.owned(home, true), false)
		add(rolSettings, c.owned(filepath.Join(home, "Documents"), false), false)
		add(rolSettings, c.owned(filepath.Join(home, "Documents", "My Games"), false), false)
	}
	return
}

func inspectCmd(args []string, w io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: cleanvibe inspect <app>")
	}
	list := ownerListFn()
	for i := range list {
		list[i].Exes = exeNames(list[i].Dir)
	}
	fillSizes(list)
	hits := matchApps(list, args[0])
	switch {
	case len(hits) == 0:
		return fmt.Errorf("no installed app matches %q (see `cleanvibe apps`)", args[0])
	case len(hits) > 1:
		fmt.Fprintf(w, "%q matches %d apps. Be exact:\n", args[0], len(hits))
		for _, a := range hits {
			fmt.Fprintf(w, "  %-40.40s  %s\n", a.Name, a.Dir)
		}
		return fmt.Errorf("%d apps match %q", len(hits), args[0])
	}
	a := hits[0]
	attachRelated(hits, collectRelatedFn())
	a = hits[0]
	fmt.Fprintf(w, "%s  (%s)\n", a.Name, a.Source)
	folders := inspectFolders(newOwnerIndex(list), a)
	for _, role := range inspectRoleOrder {
		var n int
		var sum int64
		for _, f := range folders {
			if f.Role == role {
				n++
				sum += f.Size
			}
		}
		if n == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s  %s\n", role, human(sum))
		for _, f := range folders {
			if f.Role != role {
				continue
			}
			rate := "Protected"
			if f.Cleanable {
				rate = "Cleanable"
			}
			fmt.Fprintf(w, "%10s  %-9s  %s", human(f.Size), rate, f.Path)
			if f.Note != "" {
				fmt.Fprintf(w, "  (%s)", f.Note)
			}
			fmt.Fprintln(w)
		}
	}
	if len(a.Related) > 0 {
		fmt.Fprintln(w, "\nPointers into the program folder")
		for _, r := range a.Related {
			fmt.Fprintf(w, "            %s: %s\n", r.Kind, r.Value)
		}
	}
	return nil
}
