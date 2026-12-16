//go:build windows

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Caches of a Chromium profile folder. Never Local Storage, IndexedDB, Session Storage or Cookies.
var clChromiumCaches = []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache",
	"DawnWebGPUCache", "GrShaderCache", "ShaderCache", `Crashpad\reports`}

// Profile markers: a folder needs at least 2.
var clChromiumMarkers = []string{"Local State", "Preferences", "Local Storage", "Network"}

// Cache structure: at least 1 must exist (disk cache layout of Chromium, not just a folder called Cache).
var clChromiumShape = []string{`Cache\Cache_Data`, `Cache\index`, `Code Cache\js`, `Code Cache\wasm`, `GPUCache\index`, `GPUCache\data_0`}

// Chromium disk-cache magic numbers (little-endian on disk): Blockfile kIndexMagic 0xC103CAC3 and
// SimpleCache kSimpleInitialMagicNumber 0xFCFB6D1BA7725C30.
// ponytail: constants taken from net/disk_cache (disk_format.h, simple_entry_format.h), not re-checked against a Chromium checkout.
var (
	clBlockfileMagic   = []byte{0xC3, 0xCA, 0x03, 0xC1}
	clSimpleCacheMagic = []byte{0x30, 0x5C, 0x72, 0xA7, 0x1B, 0x6D, 0xFB, 0xFC}
	// Standalone web browsers: never entered, not even through EBWebView.
	clBrowserNames  = map[string]bool{"bravesoftware": true, "mozilla": true, "vivaldi": true, "arc": true, "opera software": true}
	clBrowserPrefix = []string{`google\chrome`, `microsoft\edge`}
)

// clHasMagic reports whether the file starts with magic (regular file, not a link).
func clHasMagic(path string, magic []byte) bool {
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(magic))
	_, err = io.ReadFull(f, b)
	return err == nil && bytes.Equal(b, magic)
}

// clCacheMagic reports whether dir is a Chromium disk cache: top-level index with a Blockfile or SimpleCache
// magic, or a *_0 entry file with the SimpleCache magic. index-dir\the-real-index is not read (Pickle header).
func clCacheMagic(dir string) bool {
	idx := filepath.Join(dir, "index")
	if clHasMagic(idx, clBlockfileMagic) || clHasMagic(idx, clSimpleCacheMagic) {
		return true
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for n, e := range ents {
		if n >= 64 { // ponytail: 64 entries at most; a cache whose only *_0 entry comes later is not verified
			break
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_0") && clHasMagic(filepath.Join(dir, e.Name()), clSimpleCacheMagic) {
			return true
		}
	}
	return false
}

// clCacheVerified checks the cache folder sub, or the folder inside it that holds the disk cache.
func clCacheVerified(sub string) bool {
	for _, d := range []string{"", "Cache_Data", "js", "wasm"} {
		if clCacheMagic(filepath.Join(sub, d)) {
			return true
		}
	}
	return false
}

// clBusy probes the anchor files of the profile folders with share mode 0 and returns the first one that
// another process holds open (ERROR_SHARING_VIOLATION), else "".
func clBusy(dirs ...string) string {
	for _, d := range dirs {
		for _, a := range []string{"LOCK", "Local State", `Network\Cookies`, `GPUCache\data_1`} {
			p := filepath.Join(d, a)
			if _, err := os.Lstat(p); err != nil {
				continue
			}
			u, err := windows.UTF16PtrFromString(p)
			if err != nil {
				continue
			}
			h, err := windows.CreateFile(u, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
			if err == nil {
				windows.CloseHandle(h)
			} else if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
				return p
			}
		}
	}
	return ""
}

// clBrowserRoot reports whether rel (path below the root) belongs to a standalone web browser.
func clBrowserRoot(rel string) bool {
	l := strings.ToLower(rel)
	if clBrowserNames[strings.SplitN(l, `\`, 2)[0]] {
		return true
	}
	for _, p := range clBrowserPrefix {
		if l == p || strings.HasPrefix(l, p+`\`) {
			return true
		}
	}
	return false
}

// clIsChromium reports whether dir (a real folder, not a link) has a Chromium signature.
func clIsChromium(dir string) bool { return clChromiumSig(dir, dir) }

// clChromiumSig: the profile folder holds the cache layout. Marker names may be in profile or in extra
// (EBWebView keeps Local State one level above Default).
func clChromiumSig(profile, extra string) bool {
	for _, d := range []string{profile, extra} {
		if fi, err := os.Lstat(d); err != nil || !fi.IsDir() || clIsLink(fi) {
			return false
		}
	}
	has := func(names []string, dirs ...string) (n int) {
		for _, m := range names {
			for _, d := range dirs {
				if _, err := os.Lstat(filepath.Join(d, m)); err == nil {
					n++
					break
				}
			}
		}
		return
	}
	return has(clChromiumMarkers, profile, extra) >= 2 && has(clChromiumShape, profile) >= 1
}

// clChromiumApp is one verified app folder with its cache folders and the program names to check.
type clChromiumApp struct {
	Name  string
	Paths []string
	Exes  []string
	Busy  string // anchor file held open by another process: the app runs, skip all its caches
}

// clChromiumApps looks at first-level folders of every path (they must end in "\*" style roots: only the
// direct children are checked). Below %LOCALAPPDATA% it also looks at <app>\EBWebView\Default (WebView2).
// ponytail: the exe guess is the folder name; add a lookup via ownerOf if apps differ.
func (r clRule) clChromiumApps() []clChromiumApp {
	var out []clChromiumApp
	seen := map[string]bool{}
	local, _ := clExpand(`%LOCALAPPDATA%`)
	for _, p := range r.Paths {
		root, ok := clExpand(strings.TrimSuffix(p, `\*`))
		if !ok || !strings.HasSuffix(p, `\*`) || strings.ContainsAny(root, "*?") {
			continue
		}
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		isLocal := local != "" && strings.EqualFold(filepath.Clean(root), filepath.Clean(local))
		for _, e := range ents {
			dir := filepath.Join(root, e.Name())
			if fi, err := e.Info(); !e.IsDir() || clBrowserRoot(e.Name()) || err != nil || clIsLink(fi) {
				continue
			}
			type cand struct{ profile, extra string }
			cands := []cand{{dir, dir}}
			if isLocal {
				eb := filepath.Join(dir, "EBWebView")
				cands = append(cands, cand{filepath.Join(eb, "Default"), eb})
			}
			for _, c := range cands {
				if seen[strings.ToLower(c.profile)] || !clChromiumSig(c.profile, c.extra) {
					continue
				}
				seen[strings.ToLower(c.profile)] = true
				a := clChromiumApp{Name: e.Name(), Exes: []string{e.Name() + ".exe"}}
				if n := strings.ReplaceAll(e.Name(), " ", ""); n != e.Name() {
					a.Exes = append(a.Exes, n+".exe")
				}
				a.Exes = append(a.Exes, clOwnerExes(dir)...)
				verified := false
				var found []string
				for _, cn := range clChromiumCaches {
					sub := filepath.Join(c.profile, cn)
					if _, err := os.Lstat(sub); err != nil {
						continue
					}
					if cn == `Crashpad\reports` { // dumps: listed once the app has a verified cache
						found = append(found, sub)
					} else if clCacheVerified(sub) {
						verified = true
						found = append(found, sub)
					}
				}
				if !verified {
					continue
				}
				a.Paths = found
				a.Busy = clBusy(c.profile, c.extra)
				out = append(out, a)
			}
		}
	}
	return out
}
