//go:build windows

package main

import (
	"fmt"
	"path/filepath"

	"cleanvibe/internal/safefs"
)

// needBytes is the space a copy of n bytes needs: n plus 5 percent.
func needBytes(n int64) int64 { return n + n/20 }

func nearestExisting(p string) string { return safefs.NearestExisting(p) }

// checkSpace fails when the drive of dst cannot hold size bytes plus 5 percent.
func checkSpace(dst string, size int64) error {
	free, err := safefs.Opts.FreeBytes(dst)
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
