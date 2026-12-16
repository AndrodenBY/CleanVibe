//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// noiseWords are removed from names before they are compared.
var noiseWords = []string{"inc", "ltd", "llc", "corp", "corporation", "software", "x64", "x86", "64bit", "32bit"}

// notOwned are folder names that belong to Windows or to nobody in particular.
var notOwned = map[string]bool{
	"microsoft": true, "windows": true, "packages": true, "temp": true, "tmp": true, "programs": true,
	"commonfiles": true, "windowsapps": true, "downloads": true, "desktop": true, "history": true,
	"cache": true, "crashdumps": true, "d3dscache": true, "connecteddevicesplatform": true,
	"publishers": true, "virtualstore": true, "comms": true, "diagnostics": true, "placeholdertilelogofolder": true,
}

// normName lower-cases a name, drops separators and noise words.
func normName(s string) string {
	s = strings.ToLower(s)
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '_' || r == '-' || r == '.' || r == ',' || r == '(' || r == ')'
	})
	var b strings.Builder
	for _, w := range words {
		skip := false
		for _, n := range noiseWords {
			if w == n {
				skip = true
			}
		}
		if !skip {
			b.WriteString(w)
		}
	}
	return b.String()
}

type ownerKey struct {
	tok string
	app string
}

// ownerIndex maps name tokens (app name, publisher, exe name) to app names.
type ownerIndex struct {
	keys     []ownerKey
	exes     map[string][]string // app name -> exe names of its install folder
	aliases  []ownerKey          // first word of an app name; checked after the real names
	pathToks map[string]string   // tool names found on %PATH%; exact match only
}

func newOwnerIndex(list []appInfo) *ownerIndex {
	ix := &ownerIndex{exes: map[string][]string{}}
	add := func(tok, app string) {
		if tok != "" {
			ix.keys = append(ix.keys, ownerKey{tok, app})
		}
	}
	for _, a := range list {
		ix.exes[a.Name] = a.Exes
		add(normName(a.Name), a.Name)
		add(normName(a.Publisher), a.Name)
		for _, e := range a.Exes {
			add(normName(strings.TrimSuffix(e, filepath.Ext(e))), a.Name)
		}
		// Short product name: name without a trailing version, e.g. "Git 2.4" -> "git".
		if f := strings.Fields(a.Name); len(f) > 1 {
			if t := normName(f[0]); t != "" {
				ix.aliases = append(ix.aliases, ownerKey{t, a.Name})
			}
		}
	}
	return ix
}

// match returns the app for a folder name. exact reports an exact token match.
func (ix *ownerIndex) match(folder string) (app string, exact, ok bool) {
	t := normName(folder)
	if t == "" || notOwned[t] {
		return "", false, false
	}
	for _, k := range ix.all() {
		if k.tok == t && (len(t) >= 3) {
			return k.app, true, true
		}
	}
	if tool, ok := ix.pathToks[t]; ok {
		return tool + " (on PATH)", true, true
	}
	if len(t) < 5 {
		return "", false, false
	}
	for _, k := range ix.all() {
		if len(k.tok) >= 5 && (strings.Contains(k.tok, t) || strings.Contains(t, k.tok)) {
			return k.app, false, true
		}
	}
	return "", false, false
}

// segments returns the first two path segments under an AppData root, or nil.
func segments(path string, roots []string) []string {
	for _, r := range roots {
		if r == "" || !underOrEq(path, r) || strings.EqualFold(filepath.Clean(path), filepath.Clean(r)) {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(r), filepath.Clean(path))
		if err != nil {
			continue
		}
		s := strings.Split(rel, `\`)
		if len(s) > 2 {
			s = s[:2]
		}
		return s
	}
	return nil
}

func appDataRoots() []string { return []string{os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")} }

// ownerOf with explicit roots, most specific segment first. Exact beats contains.
func (ix *ownerIndex) ownerOf(path string, roots []string) (string, bool) {
	segs := segments(path, roots)
	var weak string
	for i := len(segs) - 1; i >= 0; i-- {
		if app, exact, ok := ix.match(segs[i]); ok {
			if exact {
				return app, true
			}
			if weak == "" {
				weak = app
			}
		}
	}
	return weak, weak != ""
}

var (
	ownerOnce sync.Once
	ownerIx   *ownerIndex
)

// sharedOwnerIndex builds the index once from the real installed apps.
func sharedOwnerIndex() *ownerIndex {
	ownerOnce.Do(func() {
		list := ownerListFn()
		for i := range list {
			list[i].Exes = exeNames(list[i].Dir)
		}
		ownerIx = newOwnerIndex(list)
		ownerIx.addPathOwners(pathOwners())
	})
	return ownerIx
}

// exeNames lists the exe base names in a folder (top level only).
func exeNames(dir string) (out []string) {
	ents, _ := os.ReadDir(dir) // ignored: unreadable folder counts as empty
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			out = append(out, e.Name())
		}
	}
	return
}

// ownerOf says which installed app owns a folder under %LOCALAPPDATA% or %APPDATA%.
// Other commands (scan, clean, orphans) call this. It builds the app index once.
func ownerOf(path string) (app string, ok bool) {
	if path == "" {
		return "", false
	}
	return sharedOwnerIndex().ownerOf(path, appDataRoots())
}

var ownerListFn = func() []appInfo { return append(append(installedApps(), offDriveAppsFn()...), extraAppsFn()...) }

// all returns real names first, then first-word aliases, so a real name beats an alias.
func (ix *ownerIndex) all() []ownerKey {
	return append(append([]ownerKey{}, ix.keys...), ix.aliases...)
}
