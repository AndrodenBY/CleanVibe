package orphan

import (
	"path/filepath"
	"strings"
)

// AppInfo is one installed app.
type AppInfo struct {
	Name, Publisher, Dir, Source string
	InstallDate                  string // raw registry InstallDate (YYYYMMDD), may be empty or malformed
	Size                         int64
	MSI                          bool     // uninstall key has WindowsInstaller=1 (CV-APPS-15)
	Exes                         []string // exe base names, filled lazily for the owner map
	Related                      []Related
}

// Related is a pointer on the system to an app: Kind is app-path, shortcut or service.
type Related struct{ Kind, Value string }

// Warnings returns short warning words for the table column.
func (a AppInfo) Warnings() string {
	for _, r := range a.Related {
		if r.Kind == "service" {
			return "service"
		}
	}
	return ""
}

// noiseWords are removed from names before they are compared.
var noiseWords = []string{"inc", "ltd", "llc", "corp", "corporation", "software", "x64", "x86", "64bit", "32bit"}

// NotOwned are folder names that belong to Windows or to nobody in particular.
var NotOwned = map[string]bool{
	"microsoft": true, "windows": true, "packages": true, "temp": true, "tmp": true, "programs": true,
	"commonfiles": true, "windowsapps": true, "downloads": true, "desktop": true, "history": true,
	"cache": true, "crashdumps": true, "d3dscache": true, "connecteddevicesplatform": true,
	"publishers": true, "virtualstore": true, "comms": true, "diagnostics": true, "placeholdertilelogofolder": true,
}

// NormName lower-cases a name, drops separators and noise words.
func NormName(s string) string {
	s = strings.ToLower(s)
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '_' || r == '-' || r == '.' || r == ',' || r == '(' || r == ')'
	})
	var b strings.Builder
	for _, w := range words {
		skip := false
		for _, n := range noiseWords {
			if w == n {
				skip = true
			}
		}
		if !skip {
			b.WriteString(w)
		}
	}
	return b.String()
}

// UnderOrEq reports whether p is root or below it. Case is ignored.
// ponytail: same code as underOrEq in main; CV-GO-8 (deny list) can make main use this one.
func UnderOrEq(p, root string) bool {
	p, root = strings.ToLower(clean(p)), strings.ToLower(clean(root))
	return p == root || strings.HasPrefix(p, root+`\`)
}

type ownerKey struct {
	tok string
	app string
}

// OwnerIndex maps name tokens (app name, publisher, exe name) to app names.
type OwnerIndex struct {
	keys     []ownerKey
	Exes     map[string][]string // app name -> exe names of its install folder
	aliases  []ownerKey          // first word of an app name; checked after the real names
	pathToks map[string]string   // tool names found on %PATH%; exact match only
}

// NewOwnerIndex builds the index from a list of apps.
func NewOwnerIndex(list []AppInfo) *OwnerIndex {
	ix := &OwnerIndex{Exes: map[string][]string{}}
	add := func(tok, app string) {
		if tok != "" {
			ix.keys = append(ix.keys, ownerKey{tok, app})
		}
	}
	for _, a := range list {
		ix.Exes[a.Name] = a.Exes
		add(NormName(a.Name), a.Name)
		add(NormName(a.Publisher), a.Name)
		for _, e := range a.Exes {
			add(NormName(strings.TrimSuffix(e, filepath.Ext(e))), a.Name)
		}
		// Short product name: name without a trailing version, e.g. "Git 2.4" -> "git".
		if f := strings.Fields(a.Name); len(f) > 1 {
			if t := NormName(f[0]); t != "" {
				ix.aliases = append(ix.aliases, ownerKey{t, a.Name})
			}
		}
	}
	return ix
}

// AddPathOwners lets %PATH% tool names own a folder by exact name only (never by substring).
func (ix *OwnerIndex) AddPathOwners(m map[string]string) {
	ix.pathToks = m
}

// Match returns the app for a folder name. exact reports an exact token match.
func (ix *OwnerIndex) Match(folder string) (app string, exact, ok bool) {
	t := NormName(folder)
	if t == "" || NotOwned[t] {
		return "", false, false
	}
	for _, k := range ix.all() {
		if k.tok == t { // any length: short names such as "go" match exactly only
			return k.app, true, true
		}
	}
	if tool, ok := ix.pathToks[t]; ok {
		return tool + " (on PATH)", true, true
	}
	if len(t) < 5 {
		return "", false, false
	}
	for _, k := range ix.all() {
		if len(k.tok) >= 5 && (strings.Contains(k.tok, t) || strings.Contains(t, k.tok)) {
			return k.app, false, true
		}
	}
	return "", false, false
}

// segments returns the first two path segments under an AppData root, or nil.
func segments(path string, roots []string) []string {
	for _, r := range roots {
		if r == "" || !UnderOrEq(path, r) || strings.EqualFold(clean(path), clean(r)) {
			continue
		}
		rp, err := rel(clean(r), clean(path))
		if err != nil {
			continue
		}
		s := strings.Split(rp, `\`)
		if len(s) > 2 {
			s = s[:2]
		}
		return s
	}
	return nil
}

// OwnerOf with explicit roots, most specific segment first. Exact beats contains.
func (ix *OwnerIndex) OwnerOf(path string, roots []string) (string, bool) {
	segs := segments(path, roots)
	var weak string
	for i := len(segs) - 1; i >= 0; i-- {
		if app, exact, ok := ix.Match(segs[i]); ok {
			if exact {
				return app, true
			}
			if weak == "" {
				weak = app
			}
		}
	}
	return weak, weak != ""
}

// all returns real names first, then first-word aliases, so a real name beats an alias.
func (ix *OwnerIndex) all() []ownerKey {
	return append(append([]ownerKey{}, ix.keys...), ix.aliases...)
}
