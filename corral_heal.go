//go:build windows

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// CV-CORRAL-3: corral --heal [<id>] repoints Desktop and Start Menu shortcuts and the uninstall
// entry values (InstallLocation, UninstallString, DisplayIcon) of a finished corral. It reads the
// items from the corral journal entry only (D11), never from a new scan. Every old value goes into
// the same record in corrals.json before anything changes, so corral --undo restores it.

// healChange is one value heal changed.
type healChange struct {
	Kind string `json:"kind"`           // "lnk" or "reg"
	Path string `json:"path"`           // .lnk file, or Hive\Key of the uninstall entry
	Name string `json:"name,omitempty"` // registry value name
	Type uint32 `json:"type,omitempty"` // registry value type (REG_SZ or REG_EXPAND_SZ)
	Old  string `json:"old"`            // lnk: old target; reg: old value
	New  string `json:"new"`            // lnk: new target; reg: new value
	Data string `json:"data,omitempty"` // lnk: the whole old .lnk file, base64
}

var healValues = []string{"InstallLocation", "UninstallString", "DisplayIcon"}

// healLnkDirs is a var so tests can point it at a temp folder.
var healLnkDirs = func() (ds []string) {
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop, windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
		if d, err := windows.KnownFolderPath(id, 0); err == nil {
			ds = append(ds, d)
		}
	}
	return
}

// healSetReg is a var so tests can simulate a read-only HKLM entry.
var healSetReg = func(hive, key, name string, typ uint32, val string) error {
	k, err := registry.OpenKey(hiveKey(hive), key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if typ == registry.EXPAND_SZ {
		return k.SetExpandStringValue(name, val)
	}
	return k.SetStringValue(name, val)
}

// setLnk sets the target of a .lnk through the Windows Script Host and moves its working folder and
// icon from the from prefix to the to prefix. Values go in through the environment, never the command line.
func setLnk(lnk, target, from, to string) error {
	const ps = `$ErrorActionPreference='Stop'; $f=$env:CV_FROM; $t=$env:CV_TO
function Move-CvPrefix($v){ $l=$v
if($v -match '^[a-z]:\\.*~'){ try{ $d=$v; while($d -and -not [IO.Directory]::Exists($d)){ $d=[IO.Path]::GetDirectoryName($d) }
$l=[IO.Path]::GetFullPath($d)+$v.Substring($d.Length) }catch{} } # GetFullPath gives the long form of 8.3 names in a folder that exists
if($f -and $l.StartsWith($f,[StringComparison]::OrdinalIgnoreCase) -and ($l.Length -eq $f.Length -or '\,'.IndexOf($l[$f.Length]) -ge 0)){ $t + $l.Substring($f.Length) } else { $v } }
$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:CV_LNK); $s.TargetPath=$env:CV_TARGET
$s.WorkingDirectory=(Move-CvPrefix $s.WorkingDirectory); $s.IconLocation=(Move-CvPrefix $s.IconLocation); $s.Save()`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.Env = append(os.Environ(), "CV_LNK="+lnk, "CV_TARGET="+target, "CV_FROM="+from, "CV_TO="+to)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// movedTo maps a path inside a moved item to its new place.
func movedTo(p string, items []corralItem) (it corralItem, np string, ok bool) {
	p = safefs.Long(p)
	for _, it := range items {
		if underOrEq(p, it.From) {
			return it, it.To + p[len(safefs.Long(it.From)):], true
		}
	}
	return
}

// repoint replaces every moved path inside s and keeps quotes, arguments and ",index" (AC5).
// A match must start at the beginning, after a quote or a space, and end at the end, '\', '"', ',' or a space.
// The path in s can hold 8.3 names, so each possible end is tried and compared in the Norm form.
func repoint(s string, items []corralItem) (string, bool) {
	to := map[string]string{}
	for _, it := range items {
		to[safefs.Norm(it.From)] = it.To
	}
	var b strings.Builder
	changed := false
outer:
	for i := 0; i < len(s); {
		if i == 0 || s[i-1] == '"' || s[i-1] == ' ' {
			for e := i + 1; e <= len(s); e++ {
				if e < len(s) && strings.IndexByte(`\", `, s[e]) < 0 {
					continue
				}
				if np, ok := to[safefs.Norm(s[i:e])]; ok {
					b.WriteString(np)
					i, changed = e, true
					continue outer
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String(), changed
}

// healPlan finds what heal changes, reading only.
func healPlan(items []corralItem) (cs []healChange) {
	for _, d := range healLnkDirs() {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.EqualFold(filepath.Ext(p), ".lnk") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			if t := parseLnk(b); t != "" {
				if _, nt, ok := movedTo(t, items); ok && exists(nt) {
					cs = append(cs, healChange{Kind: "lnk", Path: p, Old: t, New: nt, Data: base64.StdEncoding.EncodeToString(b)})
				}
			}
			return nil
		})
	}
	for _, u := range uninstallRoots {
		eachSub(u.Root, u.Path, func(s string, k registry.Key) {
			for _, n := range healValues {
				v, typ, err := k.GetStringValue(n)
				if err != nil {
					continue
				}
				if nv, ok := repoint(v, items); ok {
					cs = append(cs, healChange{Kind: "reg", Path: u.Hive + `\` + u.Path + `\` + s, Name: n, Type: typ, Old: v, New: nv})
				}
			}
		})
	}
	return
}

// apply sets the change to New (undo false) or back to Old (undo true).
func (c healChange) apply(items []corralItem, undo bool) error {
	if c.Kind == "lnk" {
		if undo {
			b, err := base64.StdEncoding.DecodeString(c.Data)
			if err != nil {
				return err
			}
			return os.WriteFile(c.Path, b, 0o644)
		}
		it, _, _ := movedTo(c.Old, items)
		return setLnk(c.Path, c.New, safefs.Long(it.From), it.To)
	}
	hive, key, _ := strings.Cut(c.Path, `\`)
	v := c.New
	if undo {
		v = c.Old
	}
	return healSetReg(hive, key, c.Name, c.Type, v)
}

// current reads the value as it is now ("" when it cannot be read).
func (c healChange) current() string {
	if c.Kind == "lnk" {
		b, _ := os.ReadFile(c.Path) // ignored: unreadable gives "", which matches neither value
		return parseLnk(b)
	}
	hive, key, _ := strings.Cut(c.Path, `\`)
	k, err := registry.OpenKey(hiveKey(hive), key, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(c.Name) // ignored: missing value gives "", which matches neither value
	return v
}

func (c healChange) String() string {
	if c.Kind == "lnk" {
		return "shortcut " + c.Path
	}
	return c.Path + " " + c.Name
}

func corralHeal(id string, w io.Writer) error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverCorrals(); err != nil {
		return err
	}
	rs, err := loadCorrals()
	if err != nil {
		return err
	}
	var c *corralRecord
	for i := range rs {
		if rs[i].State == stDone && (id == "" || rs[i].ID == id) {
			c = &rs[i] // the latest done record when no id is given
		}
	}
	if c == nil {
		return errors.New("no finished corral to heal")
	}
	corralSet("id", c.ID)
	corralSet("state", c.State)
	plan := healPlan(c.Items)
	n := len(c.Heal)
	c.Heal = append(c.Heal, plan...)
	if err := c.save(); err != nil { // journal first: no old values saved, nothing changed
		return fmt.Errorf("cannot write journal, nothing changed: %w", err)
	}
	kept := c.Heal[:n]
	healed := []healChange{} // for --json, without the old .lnk bytes
	for _, h := range plan {
		if err := h.apply(c.Items, false); err != nil {
			corralNote(w, "warning: %s not changed: %v", h, err)
			continue
		}
		kept = append(kept, h)
		fmt.Fprintf(w, "healed %s: %s -> %s\n", h, h.Old, h.New)
		h.Data = ""
		healed = append(healed, h)
	}
	corralSet("healed", healed)
	if len(kept) != len(c.Heal) {
		c.Heal = kept
		if err := c.save(); err != nil {
			corralNote(w, "warning: could not write journal: %v", err)
		}
	}
	fmt.Fprintf(w, "%d value(s) healed for corral %s. Undo: cleanvibe corral --undo %s\n", len(kept)-n, c.ID, c.ID)
	for _, r := range collectRelated() {
		if r.Kind != "shortcut" {
			if _, _, ok := movedTo(r.Target, c.Items); ok {
				corralNote(w, "not fixed: %s %s -> %s", r.Kind, r.Label, r.Target)
			}
		}
	}
	fmt.Fprintln(w, "not checked: file associations, scheduled tasks")
	return nil
}

// unheal puts every healed value back, last change first. A value changed since heal is left alone.
func unheal(c *corralRecord, w io.Writer) {
	for i := len(c.Heal) - 1; i >= 0; i-- {
		h := c.Heal[i]
		switch cur := h.current(); {
		case strings.EqualFold(cur, h.Old):
		case !strings.EqualFold(cur, h.New):
			corralNote(w, "warning: %s changed since heal, left as is", h)
		default:
			if err := h.apply(c.Items, true); err != nil {
				corralNote(w, "warning: %s not restored: %v", h, err)
			}
		}
	}
}
