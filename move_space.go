//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// needBytes is the space a copy of n bytes needs: n plus 5 percent.
func needBytes(n int64) int64 { return n + n/20 }

// nearestExisting walks up from p to the first folder that exists.
func nearestExisting(p string) string {
	for {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		up := filepath.Dir(p)
		if up == p {
			return p
		}
		p = up
	}
}

// freeBytes is a var so tests can fake a full drive.
var freeBytes = func(p string) (int64, error) {
	ptr, err := windows.UTF16PtrFromString(nearestExisting(p))
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &avail, &total, &free); err != nil {
		return 0, err
	}
	return int64(avail), nil
}

// checkSpace fails when the drive of dst cannot hold size bytes plus 5 percent.
func checkSpace(dst string, size int64) error {
	free, err := freeBytes(dst)
	if err != nil {
		return fmt.Errorf("cannot read free space of %s: %w", dst, err)
	}
	need := needBytes(size)
	jsonMove.space(need, free)
	if free < need {
		return fmt.Errorf("not enough space on %s: need %s (size + 5%%), free %s",
			filepath.VolumeName(dst), human(need), human(free))
	}
	return nil
}
