//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	orph "cleanvibe/internal/orphan"
)

// CV-GO-7: the owner index, normName and the deny list of names live in internal/orphan.
type ownerIndex = orph.OwnerIndex

var (
	notOwned      = orph.NotOwned
	normName      = orph.NormName
	newOwnerIndex = orph.NewOwnerIndex
)

func appDataRoots() []string { return []string{os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")} }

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
		ownerIx.AddPathOwners(pathOwners())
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
	return sharedOwnerIndex().OwnerOf(path, appDataRoots())
}

var ownerListFn = func() []appInfo { return append(append(installedApps(), offDriveAppsFn()...), extraAppsFn()...) }
