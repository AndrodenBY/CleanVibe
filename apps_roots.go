//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Seams so tests can run with a fake drive list and no real disks.
var (
	logicalDrivesFn = windows.GetLogicalDrives
	fixedDrivesFn   = fixedDrives
	volumeOnline    = func(vol string) bool { _, err := os.Stat(vol + `\`); return err == nil }
	// extraAppsFn feeds the owner index and orphans with apps found on other drives and roots.
	extraAppsFn = func() []appInfo { return rootApps(os.Stderr) }
)

// driveStdFolders are scanned on every fixed drive.
var driveStdFolders = []string{"Apps", "Games", "Programs", "Portable"}

// rootsFile (a var, like journalPath, so the test guard can redirect it) is the user's list of app roots, one path per line like keep.txt.
// CLEANVIBE_HOME, when set, replaces %APPDATA%\CleanVibe (tests never read the real file).
var rootsFile = defaultRootsFile

func defaultRootsFile() string {
	if h := os.Getenv("CLEANVIBE_HOME"); h != "" {
		return filepath.Join(h, "roots.txt")
	}
	return filepath.Join(os.Getenv("APPDATA"), "CleanVibe", "roots.txt")
}

// badRoot says why p may not be a root ("" when it may). OS and system folders are refused.
func badRoot(p string) string {
	if !filepath.IsAbs(p) {
		return "not an absolute path"
	}
	if vn := filepath.VolumeName(p); strings.EqualFold(p, vn+`\`) || strings.EqualFold(p, vn) {
		return "drive root"
	}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "USERPROFILE"} {
		if e := os.Getenv(v); e != "" && strings.EqualFold(p, filepath.Clean(e)) {
			return "system folder"
		}
	}
	if w := os.Getenv("WINDIR"); w != "" && underOrEq(p, w) {
		return "Windows folder"
	}
	return ""
}

// readRoots returns the valid roots of the roots file. Refused lines are reported to w and ignored.
func readRoots(w io.Writer) (roots []string) {
	f, err := os.Open(rootsFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		x, ok := clExpand(l)
		if !ok {
			fmt.Fprintf(w, "roots file: line ignored (unknown variable): %s\n", l)
			continue
		}
		x = filepath.Clean(x)
		if why := badRoot(x); why != "" {
			fmt.Fprintf(w, "roots file: refused %s (%s), line ignored\n", x, why)
			continue
		}
		if k := strings.ToLower(x); !seen[k] {
			seen[k] = true
			roots = append(roots, x)
		}
	}
	return
}

// fixedDrives lists "D:"-style names of fixed drives. Removable and network drives are left out.
func fixedDrives() (ds []string) {
	m, _ := logicalDrivesFn() // ignored: on error no drives are listed
	for i := 0; i < 26; i++ {
		if m&(1<<uint(i)) == 0 {
			continue
		}
		d := string(rune('A'+i)) + ":"
		p, _ := windows.UTF16PtrFromString(d + `\`) // ignored: no NUL in the name
		if driveType(p) == windows.DRIVE_FIXED {
			ds = append(ds, d)
		}
	}
	return
}

// rootApps finds unregistered apps in the standard folders of the other fixed drives and in the roots file.
// A drive or root that is missing, unreadable or not fixed gets one message and is skipped.
func rootApps(w io.Writer) []appInfo {
	var roots []string
	for _, d := range fixedDrivesFn() {
		if strings.EqualFold(d, defaultScope().Drive) {
			continue // the system drive is covered by folderRoots
		}
		if _, err := os.ReadDir(d + `\`); err != nil {
			fmt.Fprintf(w, "drive %s skipped: cannot be read\n", d)
			continue
		}
		for _, n := range driveStdFolders {
			roots = append(roots, d+`\`+n)
		}
	}
	for _, r := range readRoots(w) {
		p, _ := windows.UTF16PtrFromString(filepath.VolumeName(r) + `\`) // ignored: no NUL in the name
		if driveType(p) != windows.DRIVE_FIXED {
			fmt.Fprintf(w, "root %s skipped: not on a fixed drive\n", r)
		} else if _, err := os.ReadDir(r); err != nil {
			fmt.Fprintf(w, "root %s skipped: not found or cannot be read\n", r)
		} else {
			roots = append(roots, r)
		}
	}
	return folderApps(roots, nil)
}

// offlineRoots lists roots of the roots file whose volume is not reachable now.
func offlineRoots() (off []string) {
	for _, r := range readRoots(io.Discard) {
		if !volumeOnline(filepath.VolumeName(r)) {
			off = append(off, r)
		}
	}
	return
}
