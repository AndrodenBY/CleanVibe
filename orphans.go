//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	orph "cleanvibe/internal/orphan"
)

// CV-GO-7: scoring lives in internal/orphan. These names keep the main call sites unchanged.
type (
	orphanRec   = orph.Rec
	folderFacts = orph.Facts
)

// scoreCtx adds the disk walks of main (candidates, findOrphans) to the pure scoring context.
type scoreCtx struct{ *orph.Ctx }

func newScoreCtx(list []appInfo, gone []snapEntry, now time.Time) *scoreCtx {
	return &scoreCtx{orph.NewCtx(list, gone, now)}
}

const (
	lvBad    = orph.LvBad
	lvWeak   = orph.LvWeak
	lvGood   = orph.LvGood
	lvStrong = orph.LvStrong
)

var (
	levelNames = orph.LevelNames
	levelOf    = orph.LevelOf
	sumRecs    = orph.SumRecs
)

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
	whyGone     = orph.WhyGone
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
	case f.HasOther:
		return clsUserdata // may be a document (CV-ORPH-9)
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

// cacheDirs are exact folder names whose files are cache or logs, whatever their type.
var cacheDirs = map[string]bool{"log": true, "logs": true, "temp": true, "tmp": true, "crash": true, "crashes": true, "crashpad": true, "crashdumps": true, "crashreports": true}

// inCacheDir reports whether a file at rel sits below a cache, log or temp folder.
func inCacheDir(rel string) bool {
	dirs := strings.Split(strings.ToLower(rel), "\\")
	for _, d := range dirs[:len(dirs)-1] {
		if cacheDirs[d] || strings.Contains(d, "cache") {
			return true
		}
	}
	return false
}

var walkCap = 20000 // var so a test can lower it

// gatherFacts walks a folder once, with a file count cap.
func gatherFacts(p string) (f folderFacts) {
	n := 0
	filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			f.HasOther = true // not seen, so not known to be settings or cache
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
			f.HasOther = true
			return nil // WalkDir does not follow links. SkipDir here would skip the files after the link.
		}
		info, e := d.Info()
		rel, _ := filepath.Rel(p, q)
		if q != p && strings.Count(rel, `\`) < markerDepth && e == nil && isMarker(rel, d, info.Size()) {
			f.HasMarker = true
		}
		if e == nil {
			if info.ModTime().After(f.Newest) {
				f.Newest = info.ModTime()
			}
			if !d.IsDir() {
				f.Size += info.Size()
				f.Disk += onDisk(q, info, fileAttrs(info))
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
				// isMarker judges databases down to markerDepth only.
				if strings.Count(rel, "\\") >= markerDepth && !inCacheDir(rel) {
					f.HasOther = true
				}
			case ".log", ".tmp", ".dmp", ".cache":
			default:
				if !inCacheDir(rel) {
					f.HasOther = true
				}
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
	Size     int64  // logical: the Recycle Bin guard needs it
	Holes    int64  // logical minus on-disk size
	Evidence string // evMatched or evUnmatched
	Class    string // clsCache, clsConfig or clsUserdata
}

// disk is the size to show: what a delete frees (CV-SCAN-6).
func (o orphan) disk() int64 { return o.Size - o.Holes }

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
		if c.Vendor[normName(e.Name())] && !c.AppTok[normName(e.Name())] {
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
			if _, deny := c.ScoreFolder(p, r.roam, folderFacts{}); deny {
				continue // cheap check first: skip the walk
			}
			f := gatherFacts(p)
			recs, drop := c.ScoreFolder(p, r.roam, f)
			if drop {
				continue
			}
			if lv := levelOf(sumRecs(recs)); lv >= min {
				res = append(res, orphan{p, recs, lv, f.Size, f.Size - f.Disk, evidenceOf(recs), classify(p, r.roam, f)})
			}
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return sumRecs(res[i].Recs) > sumRecs(res[j].Recs) })
	return
}

const orphansUsage = "usage: cleanvibe orphans [--json] [--home] [--min bad|weak|good|strong] [--snapshot <file>] [--clean [--yes] [--include-userdata] [--allow-offline-roots]]  (--home audits %USERPROFILE% folders, report only; report only unless --clean; --clean --yes sends folders of level good or higher to the Recycle Bin, but skips class userdata unless --include-userdata)"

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

// orphansReport is the JSON object of orphans, orphans --home and orphans --clean (CV-ORPH-10).
type orphansReport struct {
	DryRun   *bool         `json:"dry_run,omitempty"`   // --clean only
	MinLevel string        `json:"min_level,omitempty"` // lowest level listed; absent with --home
	Items    any           `json:"items"`               // []orphanJSON, or []homeJSON with --home
	Totals   *orphanTotals `json:"totals,omitempty"`    // --clean only
	Error    string        `json:"error,omitempty"`
}

type orphanJSON struct {
	Score      int          `json:"score"`
	Level      string       `json:"level"`    // bad | weak | good | strong
	Evidence   string       `json:"evidence"` // matched | unmatched
	Class      string       `json:"class"`    // cache | config | userdata
	Bytes      int64        `json:"bytes"`    // on disk, as in the text
	Path       string       `json:"path"`
	Reasons    []reasonJSON `json:"reasons"`
	Result     string       `json:"result,omitempty"` // --clean only: would_recycle | recycled | skipped | failed
	SkipReason string       `json:"skip_reason,omitempty"`
	Error      string       `json:"error,omitempty"` // why the folder failed
}

type reasonJSON struct {
	Points int    `json:"points"`
	Text   string `json:"text"`
}

// jsonOrphans is the object that --json prints. It is nil in text mode.
var jsonOrphans *orphansReport

func orphanToJSON(o orphan) orphanJSON {
	j := orphanJSON{Score: sumRecs(o.Recs), Level: levelNames[o.Level], Evidence: o.Evidence, Class: o.Class,
		Bytes: o.disk(), Path: o.Path, Reasons: []reasonJSON{}}
	for _, r := range o.Recs {
		j.Reasons = append(j.Reasons, reasonJSON{r.Pts, r.Why})
	}
	return j
}

// orphansCmd runs orphans. With --json it prints one object to w, also when the command fails.
func orphansCmd(args []string, w io.Writer, local, roaming string) error {
	args, asJSON := cutJSON(args)
	if !asJSON {
		return orphansRun(args, w, local, roaming)
	}
	rep := &orphansReport{Items: []orphanJSON{}}
	if slices.Contains(args, "--clean") {
		dry := !slices.Contains(args, "--yes")
		rep.DryRun, rep.Totals = &dry, &orphanTotals{}
	}
	jsonOrphans = rep
	defer func() { jsonOrphans = nil }()
	err := orphansRun(args, io.Discard, local, roaming)
	rep.Error = errText(err)
	if werr := json.NewEncoder(w).Encode(rep); err == nil {
		err = werr
	}
	return err
}

func orphansRun(args []string, w io.Writer, local, roaming string) error {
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
		return fmt.Errorf("--home is a report on its own and takes no other flag than --json. %s", orphansUsage)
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
	c.Ix.AddPathOwners(pathOwners())
	if home {
		dir := os.Getenv("USERPROFILE")
		rows := homeAudit(c.Ix, c.Apps, dir)
		if jsonOrphans != nil {
			jsonOrphans.Items = homeToJSON(rows, dir)
			return nil
		}
		printHomeAudit(w, rows)
		return nil
	}
	res := c.findOrphans(local, roaming, min)
	if jsonOrphans != nil {
		jsonOrphans.MinLevel = levelNames[min]
	}
	if clean {
		orphansClean(w, res, yes, userdata)
		return nil
	}
	if jsonOrphans != nil {
		items := []orphanJSON{}
		for _, o := range res {
			items = append(items, orphanToJSON(o))
		}
		jsonOrphans.Items = items
		return nil
	}
	for _, o := range res {
		fmt.Fprintf(w, "%+3d %-6s %-9s %-8s %10s  %s\n", sumRecs(o.Recs), levelNames[o.Level], o.Evidence, o.Class, human(o.disk()), o.Path)
		var why []string
		for _, r := range o.Recs {
			why = append(why, fmt.Sprintf("%+d %s", r.Pts, r.Why))
		}
		fmt.Fprintf(w, "                                  %s\n", strings.Join(why, "; "))
	}
	fmt.Fprintf(w, "%d folders at level %s or higher. Nothing was changed.\n", len(res), levelNames[min])
	return nil
}
