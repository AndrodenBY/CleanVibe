//go:build windows

package safefs

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

var winAllow = []string{"Temp", "SoftwareDistribution", "SoftwareDistribution.old", "Minidump", "Prefetch", "Logs", "LiveKernelReports", "memory.dmp"}

// denyTable holds the protected roots in the Norm form. CV-CLEAN-17: built once, not per file.
type denyTable struct {
	exact []string // denied, with every parent
	trees []string // denied as whole trees (Program Files, .ssh)
	win   string   // denied as a tree except allow; "" when WINDIR is unusable
	allow []string // WINDIR subfolders from winAllow
}

var denyTab atomic.Pointer[denyTable]

// ResetDeny drops the table: the next Denied call reads the env vars again.
func ResetDeny() { denyTab.Store(nil) }

func denyRoots() *denyTable {
	if t := denyTab.Load(); t != nil {
		return t
	}
	t := buildDeny()
	denyTab.Store(t)
	return t
}

func buildDeny() *denyTable {
	env := func(k string) string { return Norm(os.Getenv(k)) }     // same form as p: 8.3 expanded
	valid := func(s string) bool { return s != "." && len(s) > 3 } // empty, "." or a drive root never goes in
	t := &denyTable{}
	prof := env("USERPROFILE")
	exact := []string{env("SystemDrive") + `\`, env("PUBLIC"), env("ProgramData"), env("APPDATA"), env("LOCALAPPDATA"), filepath.Dir(env("LOCALAPPDATA"))}
	if valid(prof) {
		exact = append(exact, prof)
		for _, s := range []string{"Documents", "Desktop", "Downloads", "Pictures", "Videos", "Music", "OneDrive", "AppData"} {
			exact = append(exact, strings.ToLower(filepath.Join(prof, s)))
		}
		t.trees = append(t.trees, strings.ToLower(filepath.Join(prof, ".ssh"))) // CV-CLEAN-23
	}
	for _, e := range exact {
		if valid(e) {
			t.exact = append(t.exact, e)
		}
	}
	for _, k := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if r := env(k); valid(r) {
			t.trees = append(t.trees, r)
		}
	}
	if w := env("WINDIR"); valid(w) {
		t.win = w
		for _, a := range winAllow {
			t.allow = append(t.allow, strings.ToLower(filepath.Join(w, a)))
		}
	}
	return t
}

// normUnder: p is root or below it. Both are already in the Norm form, so nothing is copied.
func normUnder(p, root string) bool {
	return strings.HasPrefix(p, root) && (len(p) == len(root) || p[len(root)] == '\\')
}

// Denied: true when deleting p could remove a protected folder.
// Exact folders and their parents are denied; Program Files, .ssh and Windows are denied as whole trees
// (Windows keeps a short allow list).
func Denied(p string) bool {
	if !filepath.IsAbs(p) {
		return true
	}
	p = Norm(p)
	if len(p) <= 3 { // drive root
		return true
	}
	t := denyRoots()
	for _, e := range t.exact {
		if normUnder(e, p) { // p is e or a parent of e
			return true
		}
	}
	for _, r := range t.trees {
		if normUnder(p, r) {
			return true
		}
	}
	if t.win != "" && normUnder(p, t.win) {
		for _, a := range t.allow {
			if normUnder(p, a) {
				return false
			}
		}
		return true
	}
	return false
}

// Norm gives one comparable form: the Long form in lower case.
func Norm(p string) string {
	return strings.ToLower(Long(p))
}

// Long removes the \\?\ prefix, turns 8.3 short names into long names and cleans the path. Unlike
// FinalPath it does not follow a junction. A part that does not exist stays as typed.
func Long(p string) string {
	p = strings.TrimPrefix(p, `\\?\`)
	if strings.Contains(p, "~") {
		p = long(p) // ponytail: one syscall per path with ~; add a cache if profiles with 8.3 names are slow
	}
	return filepath.Clean(p)
}

// long expands 8.3 names in the longest existing part of p.
func long(p string) string {
	rest := ""
	for cur := filepath.Clean(p); ; {
		if u, err := windows.UTF16PtrFromString(cur); err == nil {
			buf := make([]uint16, 1024)
			if n, err := windows.GetLongPathName(u, &buf[0], uint32(len(buf))); err == nil && n > 0 && int(n) <= len(buf) {
				return filepath.Join(windows.UTF16ToString(buf[:n]), rest)
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// Kept reports that p is a path of the keep list or below one.
func Kept(p string, keep []string) bool {
	for _, k := range keep {
		if UnderOrEq(p, k) {
			return true
		}
	}
	return false
}
