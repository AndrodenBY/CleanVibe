//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Hooks for tests (production values never change).
var (
	finalPathFn = finalPathOf
	volumeKey   = volumeOf
)

// finalPathOf returns the real path of an EXISTING path: junctions and symlinks resolved,
// 8.3 names expanded, no \\?\ prefix.
func finalPathOf(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(u, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err == nil && int(n) > len(buf) {
		buf = make([]uint16, n)
		n, err = windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	}
	if err != nil {
		return "", err
	}
	s := windows.UTF16ToString(buf[:n])
	if strings.HasPrefix(s, `\\?\Volume{`) {
		// Mount-point folder with no drive letter: keep the path as typed.
		return filepath.Clean(strings.TrimPrefix(p, `\\?\`)), nil
	}
	if strings.HasPrefix(s, `\\?\UNC\`) {
		return `\\` + s[len(`\\?\UNC\`):], nil
	}
	return strings.TrimPrefix(s, `\\?\`), nil
}

func notFound(err error) bool {
	for _, e := range []error{windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND, windows.ERROR_INVALID_NAME,
		windows.ERROR_BAD_NETPATH, windows.ERROR_BAD_NET_NAME, windows.ERROR_INVALID_DRIVE, windows.ERROR_NOT_READY} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// finalPath resolves the longest existing part of p and appends the rest (the target of a move
// does not exist yet). A path with no existing part stays as typed. Any other error (for example
// access denied) is returned: the caller must refuse.
func finalPath(p string) (string, error) {
	rest := ""
	for cur := filepath.Clean(p); ; {
		s, err := finalPathFn(cur)
		if err == nil {
			return filepath.Join(s, rest), nil
		}
		if !notFound(err) {
			return "", fmt.Errorf("cannot resolve path %s: %w", p, err)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(strings.TrimPrefix(p, `\\?\`)), nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// canonOrRaw is for the fixed env roots: when they cannot be resolved, compare them as written.
func canonOrRaw(p string) string {
	if s, err := finalPath(p); err == nil {
		return s
	}
	return filepath.Clean(p)
}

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
