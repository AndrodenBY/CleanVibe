//go:build windows

package main

import (
	"strings"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// volumeKey is replaced in tests (the production value never changes).
var volumeKey = volumeOf

// The path canon is in internal/safefs (CV-GO-8).

func finalPath(p string) (string, error) { return safefs.FinalPath(p) }
func canonOrRaw(p string) string         { return safefs.CanonOrRaw(p) }

// volumeOf returns the id of the volume that holds p (the volume GUID path of the mount root,
// so a mount-point folder differs from its parent drive).
func volumeOf(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(nearestExisting(p))
	if err != nil {
		return "", err
	}
	root := make([]uint16, 1024)
	if err := windows.GetVolumePathName(u, &root[0], uint32(len(root))); err != nil {
		return "", err
	}
	guid := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(&root[0], &guid[0], uint32(len(guid))); err != nil {
		return "", err
	}
	return strings.ToLower(windows.UTF16ToString(guid)), nil
}

// defaultSameVolume: true only when both paths are on the same volume. When a volume cannot be
// read the answer is false, so the copy path (with its space check) is used.
func defaultSameVolume(a, b string) bool {
	ka, e1 := volumeKey(a)
	kb, e2 := volumeKey(b)
	return e1 == nil && e2 == nil && ka == kb
}
