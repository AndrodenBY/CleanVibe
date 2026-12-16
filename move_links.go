//go:build windows

package main

import (
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"
)

type linkKey struct {
	vol, hi, lo uint32
}

// fileLinks returns the link count and identity of a file. It is a var so tests can fake a failure.
var fileLinks = func(path string) (n uint32, k linkKey, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, k, err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return 0, k, err
	}
	defer windows.CloseHandle(h)
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		return 0, k, err
	}
	return fi.NumberOfLinks, linkKey{fi.VolumeSerialNumber, fi.FileIndexHigh, fi.FileIndexLow}, nil
}

// hardLinks walks root once. linked counts files with more than one link, extra is the
// bytes robocopy writes beyond one copy per file (each further name in the tree is a full copy),
// unknown counts files whose handle could not be opened. It never fails: a check must not block a move.
func hardLinks(root string) (linked int, extra int64, unknown int) {
	seen := map[linkKey]bool{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return nil // ignored: findLink and copy report unreadable entries
		}
		n, k, err := fileLinks(p)
		if err != nil {
			unknown++
			return nil
		}
		if n > 1 {
			linked++
			if seen[k] {
				if info, err := d.Info(); err == nil {
					extra += info.Size()
				}
			}
			seen[k] = true
		}
		return nil
	})
	return
}
