//go:build windows

package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// orphanRec is one scored reason. A folder's score is the sum of its records.
type orphanRec struct {
	Pts int
	Why string
}

// folderFacts are the cheap facts read from one folder.
type folderFacts struct {
	Size      int64
	Newest    time.Time
	HasExe    bool // .exe or .dll inside
	HasData   bool // .db / .sqlite inside
	OnlyCache bool // every top-level entry is cache, log or temp like
	HasConfig bool // settings file (.json .ini .cfg .conf .xml .yaml .yml .toml) inside
	HasSaves  bool // a folder named save, saves, profile or documents inside
	Truncated bool // the walk hit walkCap, so the facts are incomplete
	HasMarker bool // a save-game or vault marker within markerDepth (CV-ORPH-8)
}

const markerDepth = 3

var saveDirs = map[string]bool{"savegames": true, "saves": true, "save": true}
var saveExts = map[string]bool{".sav": true, ".save": true, ".rpgsave": true, ".ess": true, ".skse": true}
var notVaultDB = map[string]bool{"cookies.sqlite": true, "cache.db": true, "sentry.db": true}

// isMarker reports whether an entry at rel (relative to the candidate, depth <= markerDepth) marks user data.
func isMarker(rel string, d fs.DirEntry, size int64) bool {
	name := strings.ToLower(d.Name())
	if d.IsDir() {
		return saveDirs[name]
	}
	ext := filepath.Ext(name)
	if saveExts[ext] || name == "wallet.dat" || ext == ".kdbx" {
		return true
	}
	dirs := strings.Split(strings.ToLower(filepath.Dir(rel)), `\`)
	if (ext == ".sqlite" || ext == ".db") && size > 64<<10 && !notVaultDB[name] {
		for _, x := range dirs {
			if strings.Contains(x, "cache") || strings.Contains(x, "log") {
				return false
			}
		}
		return true
	}
	// Profiles\<save or profile file>
	return dirs[len(dirs)-1] == "profiles" && (strings.Contains(name, "save") || strings.Contains(name, "profile"))
}

// isLocalLow reports whether a path sits under AppData\LocalLow (Unity's player data).
func isLocalLow(p string) bool {
	for _, x := range strings.Split(p, `\`) {
		if strings.EqualFold(x, "LocalLow") {
			return true
		}
	}
	return false
}

// Evidence and data class labels. An undecidable class counts as userdata.
const (
	evMatched   = "matched" // an uninstalled snapshot entry matches the folder
	evUnmatched = "unmatched"
	clsCache    = "cache"
	clsConfig   = "config"
	clsUserdata = "userdata"
	whyGone     = "belonged to "
)

var saveNames = map[string]bool{"save": true, "saves": true, "profile": true, "documents": true}

// classify returns the data class of a folder from facts already gathered.
func classify(path string, roaming bool, f folderFacts) string {
	switch {
	case f.HasMarker:
		return clsUserdata
	case isLocalLow(path) && !f.OnlyCache:
		return clsUserdata // Unity player data unless only logs, crashes or caches
	case f.HasSaves || saveNames[strings.ToLower(filepath.Base(path))]:
		return clsUserdata
	case f.HasData && f.Size > 50<<20:
		return clsUserdata
	case f.Truncated:
		return clsUserdata // not all of it was seen
	case f.OnlyCache:
		return clsCache
	case roaming || f.HasConfig:
		return clsConfig
	}
	return clsUserdata // cannot decide
}

func evidenceOf(recs []orphanRec) string {
	for _, r := range recs {
		if strings.HasPrefix(r.Why, whyGone) {
			return evMatched
		}
	}
	return evUnmatched
}

const (
	lvBad = iota
	lvWeak
	lvGood
	lvStrong
)

var levelNames = []string{"bad", "weak", "good", "strong"}

func levelOf(sum int) int {
	switch {
	case sum < 0:
		return lvBad
	case sum <= 1:
		return lvWeak
	case sum <= 4:
		return lvGood
	}
	return lvStrong
}

func sumRecs(r []orphanRec) (n int) {
	for _, x := range r {
		n += x.Pts
	}
	return
}

var genericNames = map[string]bool{"data": true, "config": true, "settings": true, "users": true, "install": true}

// scoreCtx holds what is known once for all folders.
type scoreCtx struct {
	ix     *ownerIndex
	apps   []appInfo   // installed apps (folders, for the "still used" test)
	gone   []snapEntry // apps in a snapshot that are no longer installed
	now    time.Time
	vendor map[string]bool // normalised publisher names
	appTok map[string]bool // normalised app names and exe names
}

func newScoreCtx(list []appInfo, gone []snapEntry, now time.Time) *scoreCtx {
	c := &scoreCtx{ix: newOwnerIndex(list), apps: list, gone: gone, now: now, vendor: map[string]bool{}, appTok: map[string]bool{}}
	for _, a := range list {
		c.appTok[normName(a.Name)] = true
		for _, e := range a.Exes {
			c.appTok[normName(strings.TrimSuffix(e, filepath.Ext(e)))] = true
		}
		if t := normName(a.Publisher); len(t) >= 3 {
			c.vendor[t] = true
		}
	}
	return c
}

// scoreFolder returns the records for a folder, or drop=true when it must never be listed.
func (c *scoreCtx) scoreFolder(path string, roaming bool, f folderFacts) (recs []orphanRec, drop bool) {
	name := filepath.Base(path)
	tok := normName(name)
	if tok == "" || notOwned[tok] {
		return nil, true // deny list: system folders
	}
	app, exact, owned := c.ix.match(name)
	if owned && exact {
		return nil, true // an installed app owns it: not an orphan
	}
	if owned {
		recs = append(recs, orphanRec{-5, "similar to installed app " + app})
	} else {
		recs = append(recs, orphanRec{1, "no installed app matches"})
	}
	for _, a := range c.apps {
		if underOrEq(a.Dir, path) {
			recs = append(recs, orphanRec{-7, "still used by " + a.Name})
			break
		}
	}
	for _, g := range c.gone {
		if gt := normName(g.Name); gt != "" && len(gt) >= 3 && gt == tok {
			recs = append(recs, orphanRec{4, whyGone + g.Name + " (uninstalled)"})
			break
		}
	}
	if !f.Newest.IsZero() && c.now.Sub(f.Newest) > 90*24*time.Hour {
		recs = append(recs, orphanRec{2, "untouched 90 days"})
	}
	if f.OnlyCache {
		recs = append(recs, orphanRec{2, "only cache, log or temp folders"})
	}
	if f.HasExe {
		recs = append(recs, orphanRec{-3, "contains exe or dll"})
	}
	if f.HasData && f.Size > 50<<20 {
		recs = append(recs, orphanRec{-3, "may hold user data (database, over 50 MB)"})
	}
	if roaming {
		recs = append(recs, orphanRec{-1, "Roaming (settings live here)"})
	}
	if genericNames[tok] {
		recs = append(recs, orphanRec{-3, "generic name"})
	}
	return recs, false
}

var walkCap = 20000 // var so a test can lower it

// gatherFacts walks a folder once, with a file count cap.
func gatherFacts(p string) (f folderFacts) {
	n := 0
	filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n > walkCap {
			f.Truncated = true
			return filepath.SkipAll
		}
		if d.IsDir() && q != p && saveNames[strings.ToLower(d.Name())] {
			f.HasSaves = true
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return filepath.SkipDir // junctions and links: never follow
		}
		info, e := d.Info()
		if rel, _ := filepath.Rel(p, q); q != p && strings.Count(rel, `\`) < markerDepth && e == nil && isMarker(rel, d, info.Size()) {
			f.HasMarker = true
		}
		if e == nil {
			if info.ModTime().After(f.Newest) {
				f.Newest = info.ModTime()
			}
			if !d.IsDir() {
				f.Size += info.Size()
			}
		}
		if !d.IsDir() {
			switch strings.ToLower(filepath.Ext(q)) {
			case ".json", ".ini", ".cfg", ".conf", ".xml", ".yaml", ".yml", ".toml":
				f.HasConfig = true
			case ".exe", ".dll":
				f.HasExe = true
			case ".db", ".sqlite", ".sqlite3":
				f.HasData = true
			}
		}
		return nil
	})
	ents, _ := os.ReadDir(p) // ignored: unreadable folder counts as empty, scoring only
	f.OnlyCache = len(ents) > 0
	for _, e := range ents {
		l := strings.ToLower(e.Name())
		if !(strings.Contains(l, "cache") || strings.Contains(l, "log") || strings.Contains(l, "temp") || strings.Contains(l, "tmp") || strings.Contains(l, "crash")) {
			f.OnlyCache = false
		}
	}
	return
}

type orphan struct {
	Path     string
	Recs     []orphanRec
	Level    int
	Size     int64
	Evidence string // evMatched or evUnmatched
	Class    string // clsCache, clsConfig or clsUserdata
}

// candidates lists the folders to judge under a root. A vendor folder (the publisher of an
// installed app) is replaced by its children, so `Vendor\Product` is judged, not the vendor.
func (c *scoreCtx) candidates(root string) (out []string) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		// Deny-listed folders are skipped with all their children.
		if t := normName(e.Name()); t == "" || notOwned[t] {
			continue
		}
		if c.vendor[normName(e.Name())] && !c.appTok[normName(e.Name())] {
			sub, _ := os.ReadDir(p) // ignored: unreadable folder counts as empty, scoring only
			for _, s := range sub {
				if s.IsDir() {
					out = append(out, filepath.Join(p, s.Name()))
				}
			}
			continue
		}
		out = append(out, p)
	}
	return
}

// lowCandidates lists Vendor\App folders under LocalLow, where Unity stores player data.
func lowCandidates(root string) (out []string) {
	vs, _ := os.ReadDir(root)
	for _, v := range vs {
		if t := normName(v.Name()); !v.IsDir() || t == "" || notOwned[t] {
			continue
		}
		as, _ := os.ReadDir(filepath.Join(root, v.Name()))
		for _, a := range as {
			if a.IsDir() {
				out = append(out, filepath.Join(root, v.Name(), a.Name()))
			}
		}
	}
	return
}

// findOrphans scores every candidate under the roots and returns those at or above min.
func (c *scoreCtx) findOrphans(local, roaming string, min int) (res []orphan) {
	roots := []string{local, roaming}
	if local != "" {
		roots = append(roots, filepath.Join(filepath.Dir(local), "LocalLow"))
	}
	for i, root := range roots {
		if root == "" {
			continue
		}
		r := struct {
			path string
			roam bool
		}{root, i == 1}
		cands := c.candidates(r.path)
		if i == 2 {
			cands = lowCandidates(r.path)
		}
		for _, p := range cands {
			if _, deny := c.scoreFolder(p, r.roam, folderFacts{}); deny {
				continue // cheap check first: skip the walk
			}
			f := gatherFacts(p)
			recs, drop := c.scoreFolder(p, r.roam, f)
			if drop {
				continue
			}
			if lv := levelOf(sumRecs(recs)); lv >= min {
				res = append(res, orphan{p, recs, lv, f.Size, evidenceOf(recs), classify(p, r.roam, f)})
			}
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return sumRecs(res[i].Recs) > sumRecs(res[j].Recs) })
	return
}

const orphansUsage = "usage: cleanvibe orphans [--home] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes] [--include-userdata] [--allow-offline-roots]]  (--home audits %USERPROFILE% folders, report only; report only unless --clean; --clean --yes sends folders of level good or higher to the Recycle Bin, but skips class userdata unless --include-userdata)"

func parseOrphanArgs(args []string) (min int, snap string, err error) {
	min = lvWeak
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--min", "--snapshot":
			if i+1 >= len(args) {
				return 0, "", fmt.Errorf("%s needs a value. %s", args[i], orphansUsage)
			}
			i++
			if args[i-1] == "--snapshot" {
				snap = args[i]
				continue
			}
			min = -1
			for n, l := range levelNames {
				if l == args[i] {
					min = n
				}
			}
			if min < 0 {
				return 0, "", fmt.Errorf("unknown level %q. %s", args[i], orphansUsage)
			}
		default:
			return 0, "", fmt.Errorf("unknown argument %q. %s", args[i], orphansUsage)
		}
	}
	return
}

// orphans prints AppData folders that have lost their app. It never changes anything.
func orphans() error {
	return orphansCmd(os.Args[2:], os.Stdout, os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"))
}

func orphansCmd(args []string, w io.Writer, local, roaming string) error {
	allowOffline, home := false, false
	var kept []string
	for _, a := range args {
		if a == "--allow-offline-roots" {
			allowOffline = true
		} else if a == "--home" {
			home = true
		} else {
			kept = append(kept, a)
		}
	}
	clean, yes, userdata, args, err := splitCleanFlags(kept)
	if err != nil {
		return err
	}
	if home && (clean || len(args) > 0 || len(kept) > 1 || allowOffline) {
		return fmt.Errorf("--home is a report on its own and takes no other flag. %s", orphansUsage)
	}
	min, snap, err := parseOrphanArgs(args)
	if err != nil {
		return err
	}
	if clean && yes && !allowOffline {
		if off := offlineRoots(); len(off) > 0 {
			return fmt.Errorf("nothing was recycled: root %s from %s is on an offline volume, so its apps cannot own AppData folders. Reconnect the drive or edit the file, or add --allow-offline-roots", strings.Join(off, ", "), rootsFile())
		}
	}
	unlock, err := lockIf(clean && yes)
	if err != nil {
		return err
	}
	defer unlock()
	list := installedAppsFn()
	var gone []snapEntry
	if snap != "" {
		old, err := loadSnapshot(snap)
		if err != nil {
			return err
		}
		gone = uninstalledSince(old, toSnap(list))
	}
	for i := range list {
		list[i].Exes = exeNames(list[i].Dir)
	}
	if clean && min < lvGood {
		min = lvGood // ponytail: clean acts on good or higher only; lower levels are never listed for deletion
	}
	// Off-drive apps (not shown by `apps`) still own their AppData folders.
	extra := append(offDriveAppsFn(), extraAppsFn()...)
	for i := range extra {
		extra[i].Exes = exeNames(extra[i].Dir)
	}
	c := newScoreCtx(append(list[:len(list):len(list)], extra...), gone, time.Now())
	c.ix.addPathOwners(pathOwners())
	if home {
		printHomeAudit(w, homeAudit(c.ix, c.apps, os.Getenv("USERPROFILE")))
		return nil
	}
	res := c.findOrphans(local, roaming, min)
	if clean {
		orphansClean(w, res, yes, userdata)
		return nil
	}
	for _, o := range res {
		fmt.Fprintf(w, "%+3d %-6s %-9s %-8s %10s  %s\n", sumRecs(o.Recs), levelNames[o.Level], o.Evidence, o.Class, human(o.Size), o.Path)
		var why []string
		for _, r := range o.Recs {
			why = append(why, fmt.Sprintf("%+d %s", r.Pts, r.Why))
		}
		fmt.Fprintf(w, "                                  %s\n", strings.Join(why, "; "))
	}
	fmt.Fprintf(w, "%d folders at level %s or higher. Nothing was changed.\n", len(res), levelNames[min])
	return nil
}
