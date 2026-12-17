//go:build windows

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// appInfo is one app shown by `apps`. Source: registry | uninstaller | icon | msi | folder | steam.
type appInfo struct {
	Name, Publisher, Dir, Source string
	InstallDate                  string // raw registry InstallDate (YYYYMMDD), may be empty or malformed
	Size                         int64
	MSI                          bool     // uninstall key has WindowsInstaller=1 (CV-APPS-15)
	Exes                         []string // exe base names, filled lazily for the owner map
	Related                      []related
}

// rawEntry is one uninstall key, read only.
type rawEntry struct {
	Key, Name, Publisher, InstallLocation, UninstallString, DisplayIcon, Parent, ReleaseType, InstallDate string
	System, MSI                                                                                           bool
}

// scope says where an app may live.
type scope struct {
	Drive string   // "C:"
	Win   string   // %WINDIR%
	Roots []string // folders that are never an app folder (Program Files itself)
}

func defaultScope() scope {
	d := os.Getenv("SystemDrive")
	if d == "" {
		d = "C:"
	}
	s := scope{Drive: d, Win: os.Getenv("WINDIR")}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramData", "LOCALAPPDATA", "APPDATA", "USERPROFILE"} {
		if p := os.Getenv(v); p != "" {
			s.Roots = append(s.Roots, p)
		}
	}
	return s
}

var (
	kbRe   = regexp.MustCompile(`(?i)^KB\d+|\(KB\d+\)`)
	guidRe = regexp.MustCompile(`\{[0-9A-Fa-f-]{36}\}`)

	iconIdxRe = regexp.MustCompile(`^\s*-?\d+\s*$`)
)

// isSystemEntry reports updates, hidden components and nameless keys.
func isSystemEntry(e rawEntry) bool {
	if e.Name == "" || e.System || e.Parent != "" || kbRe.MatchString(e.Name) {
		return true
	}
	switch strings.ToLower(e.ReleaseType) {
	case "update", "hotfix", "security update", "update rollup", "service pack":
		return true
	}
	return false
}

// cmdPath extracts the file path from a command line or icon string
// (`"C:\x\u.exe" /S`, `C:\x\u.exe /S`, `C:\x\x.exe,0`).
func cmdPath(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : i+1]
		}
	} else if i := strings.Index(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4]
	}
	if i := strings.LastIndex(s, ","); i > 0 && iconIdxRe.MatchString(s[i+1:]) {
		s = s[:i]
	}
	return strings.Trim(s, `"' `)
}

func (sc scope) okDir(d string) bool {
	if d == "" || !strings.EqualFold(filepath.VolumeName(d), sc.Drive) || len(d) <= 3 {
		return false
	}
	if sc.Win != "" && underOrEq(d, sc.Win) {
		return false
	}
	for _, r := range sc.Roots {
		if strings.EqualFold(filepath.Clean(d), filepath.Clean(r)) {
			return false
		}
	}
	if strings.Contains(strings.ToLower(d), `\common files`) || strings.Contains(strings.ToLower(d), `\package cache`) {
		return false
	}
	st, err := os.Stat(d)
	return err == nil && st.IsDir()
}

// shortestExeFolder picks the shortest folder that holds an exe (BCU MsiInfoAdder rule).
func shortestExeFolder(paths []string, sc scope) string {
	best := ""
	for _, p := range paths {
		if !strings.EqualFold(filepath.Ext(p), ".exe") {
			continue
		}
		d := filepath.Dir(p)
		if !sc.okDir(d) {
			continue
		}
		if best == "" || len(d) < len(best) || (len(d) == len(best) && strings.ToLower(d) < strings.ToLower(best)) {
			best = d
		}
	}
	return best
}

// productGUID returns the upper-case MSI product code of an entry, or "".
func productGUID(e rawEntry) string {
	if !e.MSI && !strings.Contains(strings.ToLower(e.UninstallString), "msiexec") {
		return ""
	}
	if g := guidRe.FindString(e.Key); g != "" {
		return strings.ToUpper(g)
	}
	return strings.ToUpper(guidRe.FindString(e.UninstallString))
}

// resolveDir tries the sources in order and returns the first valid folder.
// msi maps an upper-case product code to its component file paths (may be nil).
func resolveDir(e rawEntry, msi map[string][]string, sc scope) (dir, src string) {
	if d := strings.TrimRight(e.InstallLocation, `\/`); sc.okDir(d) {
		return d, "registry"
	}
	if p := cmdPath(e.UninstallString); p != "" {
		if d := filepath.Dir(p); sc.okDir(d) && !strings.Contains(strings.ToLower(filepath.Base(p)), "msiexec") {
			return d, "uninstaller"
		}
	}
	if p := cmdPath(e.DisplayIcon); p != "" {
		if d := filepath.Dir(p); sc.okDir(d) {
			return d, "icon"
		}
	}
	if g := productGUID(e); g != "" {
		if d := shortestExeFolder(msi[g], sc); d != "" {
			return d, "msi"
		}
	}
	return "", ""
}

// readEntries reads every uninstall key with read-only access.
func readEntries() (out []rawEntry) {
	for _, u := range uninstallKeys {
		parent, err := registry.OpenKey(u.root, u.path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		subs, _ := parent.ReadSubKeyNames(-1) // ignored: read-only scan
		parent.Close()                        // ignored: closing a read-only registry key
		for _, s := range subs {
			k, err := registry.OpenKey(u.root, u.path+`\`+s, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			str := func(n string) string { v, _, _ := k.GetStringValue(n); return v }  // ignored: missing value gives ""
			num := func(n string) uint64 { v, _, _ := k.GetIntegerValue(n); return v } // ignored: missing value gives 0
			out = append(out, rawEntry{
				Key: s, Name: str("DisplayName"), Publisher: str("Publisher"),
				InstallLocation: str("InstallLocation"), UninstallString: str("UninstallString"),
				DisplayIcon: str("DisplayIcon"), Parent: str("ParentKeyName"), ReleaseType: str("ReleaseType"), InstallDate: str("InstallDate"),
				System: num("SystemComponent") == 1, MSI: num("WindowsInstaller") == 1,
			})
			k.Close() // ignored: closing a read-only registry key
		}
	}
	return
}

// msiPaths returns component file paths for the wanted product codes (upper case keys).
func msiPaths(want map[string]bool) map[string][]string {
	out := map[string][]string{}
	if len(want) == 0 {
		return out
	}
	dll := windows.NewLazySystemDLL("msi.dll")
	enumComp, enumCli, getPath := dll.NewProc("MsiEnumComponentsW"), dll.NewProc("MsiEnumClientsW"), dll.NewProc("MsiGetComponentPathW")
	if enumComp.Find() != nil || enumCli.Find() != nil || getPath.Find() != nil {
		return out
	}
	for i := uint32(0); ; i++ {
		var comp [39]uint16
		if r, _, _ := enumComp.Call(uintptr(i), uintptr(unsafe.Pointer(&comp[0]))); r != 0 {
			break
		}
		for j := uint32(0); ; j++ {
			var prod [39]uint16
			if r, _, _ := enumCli.Call(uintptr(unsafe.Pointer(&comp[0])), uintptr(j), uintptr(unsafe.Pointer(&prod[0]))); r != 0 {
				break
			}
			p := strings.ToUpper(syscall.UTF16ToString(prod[:]))
			if !want[p] {
				continue
			}
			var buf [520]uint16
			n := uint32(len(buf))
			if st, _, _ := getPath.Call(uintptr(unsafe.Pointer(&prod[0])), uintptr(unsafe.Pointer(&comp[0])), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); int32(st) > 0 {
				out[p] = append(out[p], syscall.UTF16ToString(buf[:]))
			}
		}
	}
	return out
}

// registryApps lists installed apps from the uninstall keys, one per folder.
func registryApps(sc scope) (res []appInfo) {
	ents := readEntriesFn()
	// Pass 1: cheap sources. Pass 2: MSI lookup only for entries still without a folder.
	want := map[string]bool{}
	dirs := make([][2]string, len(ents))
	for i, e := range ents {
		if isSystemEntry(e) {
			continue
		}
		d, s := resolveDir(e, nil, sc)
		dirs[i] = [2]string{d, s}
		if d == "" {
			if g := productGUID(e); g != "" {
				want[g] = true
			}
		}
	}
	msi := msiPathsFn(want)
	seen := map[string]bool{}
	for i, e := range ents {
		if isSystemEntry(e) {
			continue
		}
		d, s := dirs[i][0], dirs[i][1]
		if d == "" {
			d, s = resolveDir(e, msi, sc)
		}
		if d == "" || seen[strings.ToLower(d)] {
			continue
		}
		seen[strings.ToLower(d)] = true
		res = append(res, appInfo{Name: e.Name, Publisher: e.Publisher, Dir: d, Source: s, InstallDate: e.InstallDate, MSI: e.MSI})
	}
	return
}

// Seams so tests can run without the real registry or msi.dll.
var (
	readEntriesFn = readEntries
	msiPathsFn    = msiPaths
)

// offDriveApps lists registry apps that live off the system drive (D:, E:, ...).
// `apps` never shows them. The owner index and orphans use them so their AppData
// folders are not taken for orphans.
func offDriveApps(sc scope) (res []appInfo) {
	for _, e := range readEntriesFn() {
		if isSystemEntry(e) {
			continue
		}
		if d, _ := resolveDir(e, nil, sc); d != "" {
			continue // system drive: `apps` lists it
		}
		if d := offDriveDir(e, sc); d != "" {
			res = append(res, appInfo{Name: e.Name, Publisher: e.Publisher, Dir: d, Source: "registry"})
		}
	}
	return
}

// offDriveDir returns the first folder of the entry that sits on another drive, or "".
// The folder need not exist: the name still owns its AppData.
func offDriveDir(e rawEntry, sc scope) string {
	cands := []string{strings.TrimRight(e.InstallLocation, `\/`)}
	for _, s := range []string{e.UninstallString, e.DisplayIcon} {
		if p := cmdPath(s); p != "" && !strings.Contains(strings.ToLower(filepath.Base(p)), "msiexec") {
			cands = append(cands, filepath.Dir(p))
		}
	}
	for _, d := range cands {
		if v := filepath.VolumeName(d); len(v) == 2 && v[1] == ':' && unicode.IsLetter(rune(v[0])) && !strings.EqualFold(v, sc.Drive) && len(d) > 3 {
			return d
		}
	}
	return ""
}

var offDriveAppsFn = func() []appInfo { return offDriveApps(defaultScope()) }

// fillSizes sets Size for every app that has none (registry EstimatedSize missing), in the pool.
func fillSizes(list []appInfo) {
	var at []int
	var dirs []string
	for i := range list {
		if list[i].Size == 0 {
			at = append(at, i)
			dirs = append(dirs, list[i].Dir)
		}
	}
	for j, n := range dirSizes(dirs) {
		list[at[j]].Size = n
	}
}
