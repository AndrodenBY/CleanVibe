//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CV-CORRAL-1: `corral --scan` finds loose items in an app root that belong together.
// It reads only. No file is created, changed or removed, and no index is written (D10, D14).

// Seams for tests.
var (
	versionInfoFn = fileVersionInfo
	corralRootsFn = corralRoots
)

// burstGap: items created within this gap of a cluster's creation times join it.
const burstGap = 5 * time.Minute

var (
	spillExts   = map[string]bool{".exe": true, ".dll": true, ".pak": true, ".asar": true}
	genericDirs = map[string]bool{"bin": true, "lib": true, "resources": true, "locales": true, "plugins": true, "_internal": true}
)

type spillItem struct {
	Name    string
	Created time.Time
	Product string // from VersionInfo, "" when unknown
}

type corralCluster struct {
	Name    string // "" = unknown
	Score   int
	Reasons []string
	Items   []spillItem
}

// corralJSON is the object that --json prints (CV-CORRAL-5). It is nil in text mode.
var corralJSON map[string]any

// corralSet sets one field of the --json object. It does nothing in text mode.
func corralSet(key string, v any) {
	if corralJSON != nil {
		corralJSON[key] = v
	}
}

// corralNote prints one line to w. With --json the line goes into "warnings" instead.
func corralNote(w io.Writer, format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	if corralJSON == nil {
		fmt.Fprintln(w, s)
		return
	}
	s = strings.TrimPrefix(strings.TrimSpace(s), "warning: ")
	corralJSON["warnings"] = dedupe(append(corralJSON["warnings"].([]string), s))
}

// corralFindRoots calls corralRootsFn and keeps its notes about roots.txt for --json.
func corralFindRoots(w io.Writer) []string {
	if corralJSON == nil {
		return corralRootsFn(w)
	}
	var b bytes.Buffer
	roots := corralRootsFn(&b)
	for l := range strings.Lines(b.String()) {
		corralNote(w, "%s", l)
	}
	return roots
}

type corralJSONCluster struct {
	Root    string   `json:"root"`
	Name    string   `json:"name"` // "(unknown)" as in the text, so --cluster accepts it
	Score   int      `json:"score"`
	Items   []string `json:"items"` // a folder ends with a backslash
	Reasons []string `json:"reasons"`
}

type corralJSONMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// corralCmd runs corral. With --json it prints one object to w, also when the command fails.
func corralCmd(args []string, w io.Writer) error {
	if !slices.Contains(args, "--json") {
		return corralRun(args, w)
	}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" })
	corralJSON = map[string]any{"warnings": []string{}}
	defer func() { corralJSON = nil }()
	switch { // every field of the command is present, also after an early error
	case slices.Contains(args, "--cluster"):
		corralSet("dry_run", true)
		corralSet("moves", []corralJSONMove{})
	case len(args) > 0 && args[0] == "--scan":
		corralSet("clusters", []corralJSONCluster{})
	case len(args) > 0 && args[0] == "--heal":
		corralSet("healed", []healChange{})
		fallthrough
	case len(args) > 0 && args[0] == "--undo":
		corralSet("id", "")
		corralSet("state", "")
	}
	err := corralRun(args, io.Discard)
	if err != nil {
		corralSet("error", err.Error())
	}
	if werr := json.NewEncoder(w).Encode(corralJSON); err == nil {
		err = werr
	}
	return err
}

func corralRun(args []string, w io.Writer) error {
	if len(args) >= 1 && args[0] == "--undo" {
		if len(args) > 2 {
			return errors.New(corralUsage)
		}
		id := ""
		if len(args) == 2 {
			id = args[1]
		}
		return corralUndo(id, w)
	}
	if len(args) >= 1 && args[0] == "--heal" {
		if len(args) > 2 {
			return errors.New(corralUsage)
		}
		id := ""
		if len(args) == 2 {
			id = args[1]
		}
		return corralHeal(id, w)
	}
	if len(args) != 1 || args[0] != "--scan" {
		return corralMove(args, w)
	}
	roots := corralFindRoots(w)
	if len(roots) == 0 {
		corralNote(w, "no app roots found (see roots.txt)")
	}
	found := []corralJSONCluster{}
	for _, r := range roots {
		cl, err := scanRoot(r)
		switch {
		case err != nil:
			corralNote(w, "root %s skipped: cannot be read", r)
		case len(cl) == 0:
			fmt.Fprintf(w, "root %s: no root dump found\n", r)
		default:
			fmt.Fprintf(w, "root %s: %d cluster(s)\n", r, len(cl))
			for _, c := range cl {
				name := c.Name
				if name == "" {
					name = "(unknown)"
				}
				fmt.Fprintf(w, "  [score %d] %s: %d item(s)\n      reasons: %s\n      items: %s\n", c.Score, name, len(c.Items), strings.Join(c.Reasons, "; "), itemList(c.Items))
				j := corralJSONCluster{Root: r, Name: name, Score: c.Score, Reasons: c.Reasons}
				for _, it := range c.Items {
					j.Items = append(j.Items, it.Name)
				}
				found = append(found, j)
			}
		}
	}
	corralSet("clusters", found)
	return nil
}

func itemList(it []spillItem) string {
	var n []string
	for i, x := range it {
		if i == 6 {
			n = append(n, fmt.Sprintf("... +%d more", len(it)-6))
			break
		}
		n = append(n, x.Name)
	}
	return strings.Join(n, ", ")
}

// corralRoots: the roots file plus the standard folders of every fixed drive that exist.
func corralRoots(w io.Writer) (roots []string) {
	seen := map[string]bool{}
	add := func(p string) {
		if st, err := os.Stat(p); err == nil && st.IsDir() && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			roots = append(roots, p)
		}
	}
	for _, r := range readRoots(w) {
		add(r)
	}
	for _, d := range fixedDrivesFn() {
		for _, n := range driveStdFolders {
			add(d + `\` + n)
		}
	}
	return
}

// ownerDirs are the folders that registry entries claim: InstallLocation, uninstaller and icon folder.
// msi maps a lower-case file path to the entry name that owns it.
func ownerDirs() (dirs map[string]string, msi map[string]string) {
	dirs, msi = map[string]string{}, map[string]string{}
	ents := readEntriesFn()
	want, byGUID := map[string]bool{}, map[string]string{}
	for _, e := range ents {
		if isSystemEntry(e) {
			continue
		}
		cands := []string{e.InstallLocation}
		for _, f := range []string{e.UninstallString, e.DisplayIcon} {
			if p := cmdPath(f); p != "" && !strings.Contains(strings.ToLower(filepath.Base(p)), "msiexec") {
				cands = append(cands, filepath.Dir(p))
			}
		}
		for _, c := range cands {
			if k := strings.ToLower(canonOrRaw(strings.TrimRight(c, `\/`))); c != "" && dirs[k] == "" {
				dirs[k] = e.Name
			}
		}
		if g := productGUID(e); g != "" {
			want[g], byGUID[g] = true, e.Name
		}
	}
	for g, paths := range msiPathsFn(want) {
		for _, p := range paths {
			msi[strings.ToLower(canonOrRaw(p))] = byGUID[g]
		}
	}
	return
}

// immune: a subfolder that is an app of its own is never part of a spill (Gate 0).
func immune(dir, name string, owners, msi map[string]string) bool {
	d := strings.ToLower(canonOrRaw(dir))
	for o := range owners {
		if o == d || strings.HasPrefix(o, d+`\`) {
			return true // own registry Uninstall hit
		}
	}
	for p := range msi {
		if strings.HasPrefix(p, d+`\`) {
			return true
		}
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "unins*.exe")); len(m) > 0 {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, name+".exe"))
	return err == nil
}

func createdAt(e os.DirEntry) time.Time {
	if fi, err := e.Info(); err == nil {
		if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
			return time.Unix(0, d.CreationTime.Nanoseconds())
		}
		return fi.ModTime()
	}
	return time.Time{}
}

// scanRoot returns the clusters of loose items in root, best score first. Read only.
func scanRoot(root string) ([]corralCluster, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	owners, msi := ownerDirs()
	rootOwner := owners[strings.ToLower(canonOrRaw(root))]

	var items []spillItem
	hasGeneric, hasUnins, hasApp := false, false, false
	for _, e := range ents {
		p := filepath.Join(root, e.Name())
		n := strings.ToLower(e.Name())
		if e.IsDir() {
			imm := immune(p, e.Name(), owners, msi)
			hasApp = hasApp || imm
			if genericDirs[n] && !imm {
				hasGeneric = true
				items = append(items, spillItem{Name: e.Name() + `\`, Created: createdAt(e)})
			}
			continue
		}
		if strings.HasPrefix(n, "unins") && strings.HasSuffix(n, ".exe") {
			hasUnins = true
		}
		if spillExts[filepath.Ext(n)] {
			items = append(items, spillItem{Name: e.Name(), Created: createdAt(e)})
		}
	}
	if rootOwner != "" && !hasApp {
		return nil, nil // the root is one app's own install folder (e.g. C:\msys64): its launchers and uninstaller are not a spill
	}
	// CV-CORRAL-4: an owned root that also holds other apps is a container (D:\Apps) whose installer
	// wrote InstallLocation = root. The owner names the loose items.
	// Group: MSI component, then root owner, then ProductName; the rest by creation time.
	groups := map[string]*corralCluster{}
	owner := map[string]string{} // group key -> signal
	var loose []spillItem
	put := func(it spillItem, key, name, why string) {
		g := groups[key]
		if g == nil {
			g = &corralCluster{Name: name}
			groups[key] = g
			owner[key] = why
		}
		g.Items = append(g.Items, it)
	}
	for _, it := range items {
		p := strings.ToLower(canonOrRaw(filepath.Join(root, strings.TrimSuffix(it.Name, `\`))))
		if a, ok := msi[p]; ok {
			put(it, "msi:"+a, a, "msi")
		} else if rootOwner != "" {
			put(it, "own", rootOwner, "own")
		} else if x := strings.ToLower(filepath.Ext(it.Name)); x != ".exe" && x != ".dll" { // folders, .pak, .asar have no version resource
			loose = append(loose, it)
		} else if pn, _, _ := versionInfoFn(filepath.Join(root, it.Name)); pn != "" {
			it.Product = pn
			put(it, "pe:"+strings.ToLower(pn), pn, "pe")
		} else {
			put(it, "unknown", "", "unknown")
		}
	}
	// Unversioned items (.pak, .asar, generic folders) join the named cluster nearest in creation time.
	for _, it := range loose {
		best, bestGap := "", burstGap+1
		for k, g := range groups {
			if k == "unknown" {
				continue
			}
			for _, o := range g.Items {
				if d := absDur(it.Created.Sub(o.Created)); d < bestGap {
					best, bestGap = k, d
				}
			}
		}
		if best != "" {
			groups[best].Items = append(groups[best].Items, it)
			groups[best].Reasons = append(groups[best].Reasons, "created within minutes of "+it.Name)
		} else {
			put(it, "unknown", "", "unknown")
		}
	}

	var out []corralCluster
	for k, g := range groups {
		if len(g.Items) < 2 {
			continue // one loose file is a portable app, not a spill
		}
		g.Reasons = dedupe(g.Reasons)
		switch owner[k] {
		case "msi":
			g.Score += 3
			g.Reasons = append(g.Reasons, "MSI component paths of "+g.Name)
		case "own":
			g.Score += 3
			g.Reasons = append(g.Reasons, "registry entry "+g.Name+" claims the root")
		case "pe":
			g.Score += 2
			g.Reasons = append(g.Reasons, "same ProductName "+g.Name)
		default:
			g.Reasons = append(g.Reasons, "no readable version resource")
		}
		if hasGeneric {
			g.Score++
			g.Reasons = append(g.Reasons, "generic folders at the root (bin, lib, locales ...)")
		}
		if hasUnins && owner[k] != "unknown" {
			g.Score++
			g.Reasons = append(g.Reasons, "loose unins*.exe at the root")
		}
		if len(g.Reasons) > 0 && g.Score > 0 && burst(g.Items) {
			g.Score++
			g.Reasons = append(g.Reasons, "creation times in one burst")
		}
		sort.Slice(g.Items, func(i, j int) bool { return g.Items[i].Name < g.Items[j].Name })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func burst(it []spillItem) bool {
	lo, hi := it[0].Created, it[0].Created
	for _, x := range it {
		if x.Created.Before(lo) {
			lo = x.Created
		}
		if x.Created.After(hi) {
			hi = x.Created
		}
	}
	return hi.Sub(lo) <= burstGap
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func dedupe(s []string) (o []string) {
	seen := map[string]bool{}
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			o = append(o, x)
		}
	}
	return
}

// fileVersionInfo returns the ProductName and CompanyName of a PE file.
// An error (unreadable file, no version resource) means unknown.
func fileVersionInfo(path string) (product, company string, err error) {
	dll := windows.NewLazySystemDLL("version.dll")
	getSize, getInfo, query := dll.NewProc("GetFileVersionInfoSizeW"), dll.NewProc("GetFileVersionInfoW"), dll.NewProc("VerQueryValueW")
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", "", err
	}
	sz, _, e := getSize.Call(uintptr(unsafe.Pointer(p)), 0)
	if sz == 0 {
		return "", "", fmt.Errorf("no version resource: %v", e)
	}
	buf := make([]byte, sz)
	if r, _, e := getInfo.Call(uintptr(unsafe.Pointer(p)), 0, sz, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return "", "", e
	}
	get := func(block, key string) string {
		bp, _ := windows.UTF16PtrFromString(`\StringFileInfo\` + block + `\` + key)
		var v *uint16
		var n uint32
		if r, _, _ := query.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(bp)), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
			return ""
		}
		return strings.TrimSpace(windows.UTF16PtrToString(v))
	}
	blocks := []string{"040904b0", "040904E4", "000004b0"}
	tp, _ := windows.UTF16PtrFromString(`\VarFileInfo\Translation`)
	var tv *uint16
	var tn uint32
	if r, _, _ := query.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(tp)), uintptr(unsafe.Pointer(&tv)), uintptr(unsafe.Pointer(&tn))); r != 0 && tn >= 4 {
		w := (*[2]uint16)(unsafe.Pointer(tv))
		blocks = append([]string{fmt.Sprintf("%04x%04x", w[0], w[1])}, blocks...)
	}
	for _, b := range blocks {
		if product = get(b, "ProductName"); product != "" {
			return product, get(b, "CompanyName"), nil
		}
	}
	return "", "", errors.New("no ProductName")
}
