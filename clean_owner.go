//go:build windows

package main

// clOwnerFn is replaced in tests.
var clOwnerFn = ownerOf

// clOwner returns the first owning app of the paths. A panic in the lookup gives "".
func clOwner(paths []string) (app string) {
	defer func() {
		if recover() != nil {
			app = ""
		}
	}()
	for _, p := range paths {
		if a, ok := clOwnerFn(p); ok {
			return a
		}
	}
	return ""
}

// clSetOwners fills Owner on every item. Scan only: clean does not need it.
func clSetOwners(items []*clItem) {
	for _, it := range items {
		it.Owner = clOwner(it.Paths)
	}
}

// clOwnerExesFn returns the exe names of the installed app that owns the folder. Tests replace it.
var clOwnerExesFn = func(path string) []string {
	app, ok := ownerOf(path)
	if !ok {
		return nil
	}
	return sharedOwnerIndex().Exes[app]
}

// clOwnerExes is clOwnerExesFn with a guard: a panic in the lookup gives no names.
func clOwnerExes(path string) (exes []string) {
	defer func() {
		if recover() != nil {
			exes = nil
		}
	}()
	return clOwnerExesFn(path)
}
