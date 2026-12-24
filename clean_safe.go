//go:build windows

package main

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// clOpts drives one delete walk. The same walk runs for scan (Dry) and clean.
type clOpts struct {
	Dry       bool
	Cutoff    time.Time // files modified after this stay; zero = no filter
	Keep      []string  // whitelist: a path keeps itself and everything below
	FilesOnly bool      // walk mode: delete files, keep folders
	Reclaim   bool      // locked file: truncate to zero bytes
	OnReboot  bool      // locked file: queue deletion at restart
	Recycle   bool      // send files to the Recycle Bin instead of deleting
	batch     []clBatched
	dirs      map[string]fs.FileInfo // identity of each folder that has files in batch
	holes     map[string]int64       // batched file: logical minus on-disk size, when they differ
	top       *[]clPart              // when set, the walk of a root puts its largest children here
}

type clBatched struct {
	path string
	size int64 // logical: the quota guard needs the larger number (CV-SCAN-6)
}

// clPart is one direct child of an item, with the bytes that the item counts in it.
type clPart struct {
	Path string `json:"path"`
	Size int64  `json:"bytes"`
}

// clAddTop keeps the three largest children in top, largest first. A child of 0 bytes is left out:
// that covers links and folders that cannot be read.
func clAddTop(top *[]clPart, p string, size int64) {
	i := 0
	for i < len(*top) && (*top)[i].Size >= size {
		i++
	}
	if size > 0 && i < 3 {
		*top = slices.Insert(*top, i, clPart{p, size})
		*top = (*top)[:min(len(*top), 3)]
	}
}

type clStats struct {
	Size      int64    `json:"bytes"`
	Files     int      `json:"files"`
	Locked    int      `json:"locked"`
	Reclaimed int      `json:"reclaimed,omitempty"`
	Queued    int      `json:"queued,omitempty"`
	Errors    int      `json:"errors"`
	Recent    int      `json:"recent"`
	Kept      int      `json:"kept"`
	Denied    int      `json:"denied"`
	Links     int      `json:"links"`
	Msgs      []string `json:"messages,omitempty"`
}

func (a *clStats) add(b clStats) {
	a.Size += b.Size
	a.Files += b.Files
	a.Locked += b.Locked
	a.Reclaimed += b.Reclaimed
	a.Queued += b.Queued
	a.Errors += b.Errors
	a.Recent += b.Recent
	a.Kept += b.Kept
	a.Denied += b.Denied
	a.Links += b.Links
	a.Msgs = append(a.Msgs, b.Msgs...)
}

// clIsLink reports a junction, symlink or other reparse point.
// Go 1.27 reports a junction as ModeIrregular; the attribute check is the backstop.
func clIsLink(fi fs.FileInfo) bool { return clLinkAttrs(fi, fileAttrs(fi)) }

func clLinkAttrs(fi fs.FileInfo, attrs uint32) bool {
	return fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func clLockedErr(err error) bool {
	var e syscall.Errno
	return errors.As(err, &e) && (e == 32 || e == 33 || e == 5) // sharing, lock, access denied
}

func (st *clStats) fail(p string, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case clLockedErr(err):
		st.Locked++
	default:
		st.Errors++
		if len(st.Msgs) < 5 {
			st.Msgs = append(st.Msgs, p+": "+err.Error())
		}
	}
}

// CV-CLEAN-18: a real run never goes back to a path that it has checked. Every step names one child of an
// opened folder (os.Root), so a folder that is swapped for a junction during the walk changes nothing.

var errClSwapped = errors.New("the folder was replaced during the clean, skipped")

// clOpenDir opens the folder name in par, and only the folder itself. os.Root refuses a junction, but it
// follows a relative symlink that stays inside par: the identity check refuses that.
// Take both identities from Root: os.Lstat(path) loads the file ID later, by path.
func clOpenDir(par *os.Root, name string) (*os.Root, error) {
	want, err := par.Lstat(name)
	if err != nil {
		return nil, err
	}
	scanTick(true)
	dir, err := par.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	got, err := dir.Stat(".")
	if err == nil && !os.SameFile(want, got) {
		err = errClSwapped
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

// clRootPath returns the real path of an opened folder, in the form of finalPath.
func clRootPath(r *os.Root) (string, error) {
	f, err := r.Open(".")
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	if int(n) > len(buf) {
		return "", windows.ERROR_INSUFFICIENT_BUFFER
	}
	s := windows.UTF16ToString(buf[:n])
	if strings.HasPrefix(s, `\\?\Volume{`) { // mount-point folder with no drive letter: the path as typed
		return filepath.Clean(r.Name()), nil
	}
	if u, ok := strings.CutPrefix(s, `\\?\UNC\`); ok {
		return `\\` + u, nil
	}
	return strings.TrimPrefix(s, `\\?\`), nil
}

// clRecycleFn is replaced in tests so they never touch the real Recycle Bin.
var clRecycleFn = clRecycle

func (o *clOpts) skip(p string, st *clStats) bool {
	if clDenied(p) {
		st.Denied++
		return true
	}
	if clKept(p, o.Keep) {
		st.Kept++
		return true
	}
	return false
}

// eat deletes (or, in Dry mode, counts) p. A link is removed as a link and never entered.
// self=false keeps p itself (used for the top folder of a "dir" or "walk" rule).
// par is the opened folder that holds p. A dry run works by path and passes nil.
func (o *clOpts) eat(par *os.Root, p string, fi fs.FileInfo, st *clStats, self bool) {
	if o.skip(p, st) {
		return
	}
	top := o.top
	o.top = nil // only for the root: the levels below do not record
	attrs := fileAttrs(fi)
	switch {
	case clLinkAttrs(fi, attrs):
		st.Links++
		if !o.Dry {
			if err := par.Remove(filepath.Base(p)); err != nil {
				st.fail(p, err)
			}
		}
	case fi.IsDir():
		var dir *os.Root
		var ents []fs.DirEntry
		var err error
		if o.Dry {
			scanTick(true)
			ents, err = os.ReadDir(p)
		} else if dir, err = clOpenDir(par, filepath.Base(p)); err == nil {
			defer dir.Close()
			ents, err = fs.ReadDir(dir.FS(), ".")
		}
		if err != nil {
			st.fail(p, err)
			return
		}
		for _, e := range ents {
			cfi, err := e.Info()
			if err != nil {
				st.fail(p, err)
				continue
			}
			child, before := filepath.Join(p, e.Name()), st.Size
			o.eat(dir, child, cfi, st, true)
			if top != nil {
				clAddTop(top, child, st.Size-before)
			}
		}
		if self && !o.FilesOnly && !o.Dry && !o.Recycle {
			dir.Close()
			par.Remove(filepath.Base(p)) // fails when something stays inside: that is fine
		}
	default:
		scanTick(false)
		if !o.Cutoff.IsZero() && fi.ModTime().After(o.Cutoff) {
			st.Recent++
			return
		}
		size := onDisk(p, fi, attrs) // read before the delete
		switch {
		case o.Dry:
		case o.Recycle:
			if err := o.queue(par, p, fi, size); err != nil {
				st.fail(p, err)
			}
			return
		default:
			if err := par.Remove(filepath.Base(p)); err != nil {
				if clLockedErr(err) && (o.Reclaim || o.OnReboot) {
					o.locked(par, p, fi, st)
				} else {
					st.fail(p, err)
				}
				return
			}
		}
		st.Size += size
		st.Files++
		if top != nil { // the root is a file (glob rule): it has no children, so it competes itself
			clAddTop(top, p, size)
		}
	}
}

// queue adds p to the Recycle Bin batch and notes which folder it is in. size is its size on disk.
func (o *clOpts) queue(par *os.Root, p string, fi fs.FileInfo, size int64) error {
	d := filepath.Dir(p)
	if o.dirs[d] == nil {
		id, err := par.Stat(".")
		if err != nil {
			return err
		}
		if o.dirs == nil {
			o.dirs = map[string]fs.FileInfo{}
		}
		o.dirs[d] = id
	}
	if h := fi.Size() - size; h != 0 {
		if o.holes == nil {
			o.holes = map[string]int64{}
		}
		o.holes[p] = h
	}
	o.batch = append(o.batch, clBatched{p, fi.Size()})
	return nil
}

// swapped: the folder of p is no longer the folder that was listed.
func (o *clOpts) swapped(p string) bool {
	d := filepath.Dir(p)
	want := o.dirs[d]
	if want == nil { // not queued by the walk
		return false
	}
	now, err := os.Stat(d)
	return err != nil || !os.SameFile(want, now)
}

// flush sends queued files to the Recycle Bin (Recycle mode only).
func (o *clOpts) flush(st *clStats) {
	for len(o.batch) > 0 {
		n := min(len(o.batch), 300)
		part, skipped := recycleGuard(o.batch[:n])
		o.batch = o.batch[n:]
		for _, s := range skipped { // CV-CLEAN-12: never let the shell delete for good
			st.Errors++
			st.Msgs = append(st.Msgs, "skipped "+s.path+": "+s.why)
		}
		// The shell takes paths only. A swap after this check and before the shell opens the path is not seen.
		part = slices.DeleteFunc(part, func(b clBatched) bool {
			bad := o.swapped(b.path)
			if bad {
				st.fail(b.path, errClSwapped)
			}
			return bad
		})
		if len(part) == 0 {
			continue
		}
		paths := make([]string, len(part))
		for i, b := range part {
			paths[i] = b.path
		}
		if err := clRecycleFn(paths); err != nil {
			st.Errors++
			st.Msgs = append(st.Msgs, "recycle: "+err.Error())
			continue
		}
		for _, b := range part {
			st.Size += b.size - o.holes[b.path]
			st.Files++
		}
	}
}

// ---- deny list ----

var clWinAllow = []string{"Temp", "SoftwareDistribution", "SoftwareDistribution.old", "Minidump", "Prefetch", "Logs", "LiveKernelReports", "memory.dmp"}

// clDenyTable holds the protected roots in the clNorm form. CV-CLEAN-17: built once, not per file.
type clDenyTable struct {
	exact []string // denied, with every parent
	trees []string // denied as whole trees (Program Files, .ssh)
	win   string   // denied as a tree except allow; "" when WINDIR is unusable
	allow []string // WINDIR subfolders from clWinAllow
}

var clDenyTab atomic.Pointer[clDenyTable]

// clResetDeny drops the table: the next clDenied call reads the env vars again.
func clResetDeny() { clDenyTab.Store(nil) }

func clDenyRoots() *clDenyTable {
	if t := clDenyTab.Load(); t != nil {
		return t
	}
	t := clBuildDeny()
	clDenyTab.Store(t)
	return t
}

func clBuildDeny() *clDenyTable {
	env := func(k string) string { return clNorm(os.Getenv(k)) }   // same form as p: 8.3 expanded
	valid := func(s string) bool { return s != "." && len(s) > 3 } // empty, "." or a drive root never goes in
	t := &clDenyTable{}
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
		for _, a := range clWinAllow {
			t.allow = append(t.allow, strings.ToLower(filepath.Join(w, a)))
		}
	}
	return t
}

// clNormUnder: p is root or below it. Both are already in the clNorm form, so nothing is copied.
func clNormUnder(p, root string) bool {
	return strings.HasPrefix(p, root) && (len(p) == len(root) || p[len(root)] == '\\')
}

// clDenied: true when deleting p could remove a protected folder.
// Exact folders and their parents are denied; Program Files, .ssh and Windows are denied as whole trees
// (Windows keeps a short allow list).
func clDenied(p string) bool {
	if !filepath.IsAbs(p) {
		return true
	}
	p = clNorm(p)
	if len(p) <= 3 { // drive root
		return true
	}
	t := clDenyRoots()
	for _, e := range t.exact {
		if clNormUnder(e, p) { // p is e or a parent of e
			return true
		}
	}
	for _, r := range t.trees {
		if clNormUnder(p, r) {
			return true
		}
	}
	if t.win != "" && clNormUnder(p, t.win) {
		for _, a := range t.allow {
			if clNormUnder(p, a) {
				return false
			}
		}
		return true
	}
	return false
}

// clCanonUnder: p is root or below it, both in the clNorm form.
func clCanonUnder(p, root string) bool { return underOrEq(clNorm(p), clNorm(root)) }

// clDeniedReal denies p when its lexical path or its real path (ancestor junctions and symlinks
// resolved, a leaf link followed) is denied. An error means the real path is unknown: the caller skips.
func clDeniedReal(p string) (bool, error) {
	if clDenied(p) {
		return true, nil
	}
	fp, err := finalPath(p)
	if err != nil {
		return true, err
	}
	return clDenied(fp), nil
}

// clEmptied returns the protected folder that the expanded pattern full would empty, or "" (CV-CLEAN-23).
// A last part such as * or *.* names every child, so the folder above it must not be denied. This check needs
// the pattern: after the expansion, a child looks like a path that the user named.
// ponytail: only parts made of * ? and . count as "every name"; a class such as [^.]* or a list a*, b*, ... is not seen.
func clEmptied(full string) string {
	base := full
	for {
		l := filepath.Base(base)
		if !strings.Contains(l, "*") || strings.Trim(l, "*?.") != "" || l[0] == '.' { // .* names dot files only
			break
		}
		base = filepath.Dir(base)
	}
	if base == full {
		return ""
	}
	dirs := []string{base}
	if strings.ContainsAny(base[len(filepath.VolumeName(base)):], "*?[") { // the test that Glob itself uses
		dirs, _ = filepath.Glob(base) // ignored: a bad pattern matches nothing in clUnits too
	}
	for _, d := range dirs {
		if bad, _ := clDeniedReal(d); bad { // also bad when the real path is unknown
			return d
		}
	}
	return ""
}

// clNorm gives one comparable form: no \\?\ prefix, 8.3 short names turned into long names, cleaned, lower case.
func clNorm(p string) string {
	p = strings.TrimPrefix(p, `\\?\`)
	if strings.Contains(p, "~") {
		p = clLong(p) // ponytail: one syscall per path with ~; add a cache if profiles with 8.3 names are slow
	}
	return strings.ToLower(filepath.Clean(p))
}

// clLong expands 8.3 names in the longest existing part of p.
func clLong(p string) string {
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

// ---- whitelist ----

func clKeepFile() string { return filepath.Join(os.Getenv("APPDATA"), "CleanVibe", "keep.txt") }

// clLoadKeep reads one path per line; blank lines and # comments are ignored.
func clLoadKeep(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	var keep []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if x, ok := clExpand(l); ok {
			keep = append(keep, filepath.Clean(x))
		}
	}
	return keep
}

func clKept(p string, keep []string) bool {
	for _, k := range keep {
		if clCanonUnder(p, k) {
			return true
		}
	}
	return false
}

// ---- processes and privileges ----

func clProcesses() (map[string]bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	pe := windows.ProcessEntry32{}
	pe.Size = uint32(unsafe.Sizeof(pe))
	m := map[string]bool{}
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		m[strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))] = true
	}
	return m, nil
}

func clElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }
