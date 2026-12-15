//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// related is one thing outside the app folder that points into it.
type related struct{ Kind, Value string } // Kind: app-path | shortcut | service

// relRec is a pointer found on the system: Kind, a label, and the path it points to.
type relRec struct{ Kind, Label, Target string }

var pctRe = regexp.MustCompile(`%([^%]+)%`)

func expandEnvPct(s string) string {
	return pctRe.ReplaceAllStringFunc(s, func(m string) string {
		if v := os.Getenv(m[1 : len(m)-1]); v != "" {
			return v
		}
		return m
	})
}

// parseLnk returns the local target path of a .lnk file, or "" for corrupt or non-local links.
func parseLnk(b []byte) string {
	if len(b) < 0x4C || binary.LittleEndian.Uint32(b) != 0x4C {
		return ""
	}
	flags := binary.LittleEndian.Uint32(b[0x14:])
	off := 0x4C
	if flags&1 != 0 { // LinkTargetIDList
		if off+2 > len(b) {
			return ""
		}
		off += 2 + int(binary.LittleEndian.Uint16(b[off:]))
	}
	if flags&2 == 0 || off+28 > len(b) { // LinkInfo
		return ""
	}
	li := b[off:]
	size := int(binary.LittleEndian.Uint32(li))
	if size < 28 || size > len(li) || binary.LittleEndian.Uint32(li[8:])&1 == 0 {
		return ""
	}
	li = li[:size]
	cstr := func(o uint32) string {
		if int(o) >= len(li) {
			return ""
		}
		s := li[o:]
		if i := bytes.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return string(s)
	}
	return cstr(binary.LittleEndian.Uint32(li[16:])) + cstr(binary.LittleEndian.Uint32(li[24:]))
}

// attachRelated adds every record that points inside an app folder to that app.
func attachRelated(list []appInfo, recs []relRec) {
	for _, r := range recs {
		if r.Target == "" {
			continue
		}
		for i := range list {
			if underOrEq(r.Target, list[i].Dir) {
				list[i].Related = append(list[i].Related, related{r.Kind, r.Label + " -> " + r.Target})
				break
			}
		}
	}
}

// warnings returns short warning words for the table column.
func (a appInfo) warnings() string {
	for _, r := range a.Related {
		if r.Kind == "service" {
			return "service"
		}
	}
	return ""
}

// collectRelated reads App Paths keys, Start Menu shortcuts and services. Read only.
func collectRelated() (recs []relRec) {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, base := range []string{`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths`} {
			eachSub(root, base, func(name string, k registry.Key) {
				def, _, _ := k.GetStringValue("") // ignored: missing value gives "", checked below
				if p := cmdPath(expandEnvPct(def)); p != "" {
					recs = append(recs, relRec{"app-path", name, p})
				}
				if p, _, _ := k.GetStringValue("Path"); p != "" { // ignored: missing value gives ""
					recs = append(recs, relRec{"app-path", name + " (Path)", strings.Split(expandEnvPct(p), ";")[0]})
				}
			})
		}
	}
	eachSub(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services`, func(name string, k registry.Key) {
		if img, _, _ := k.GetStringValue("ImagePath"); img != "" { // ignored: missing value gives ""
			recs = append(recs, relRec{"service", name, cmdPath(expandEnvPct(img))})
		}
	})
	for _, d := range []string{
		filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`),
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`),
	} {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".lnk") {
				if b, err := os.ReadFile(p); err == nil {
					if t := parseLnk(b); t != "" {
						recs = append(recs, relRec{"shortcut", strings.TrimSuffix(e.Name(), ".lnk"), t})
					}
				}
			}
			return nil
		})
	}
	return
}

func eachSub(root registry.Key, path string, fn func(name string, k registry.Key)) {
	parent, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	subs, _ := parent.ReadSubKeyNames(-1) // ignored: read-only scan, no names means no results
	parent.Close()                        // ignored: closing a read-only registry key
	for _, s := range subs {
		if k, err := registry.OpenKey(root, path+`\`+s, registry.QUERY_VALUE); err == nil {
			fn(s, k)
			k.Close() // ignored: closing a read-only registry key
		}
	}
}
