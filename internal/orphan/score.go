// Package orphan scores AppData folders that may have lost their app. It reads no disk:
// main gathers the folder facts and the app list and passes them in.
package orphan

import (
	"path/filepath"
	"strings"
	"time"

	"cleanvibe/internal/snapshot"
)

// Rec is one scored reason. A folder's score is the sum of its records.
type Rec struct {
	Pts int
	Why string
}

// Facts are the cheap facts read from one folder.
type Facts struct {
	Size      int64 // logical: the scoring limits use it
	Disk      int64 // on disk, for display only (CV-SCAN-6)
	Newest    time.Time
	HasExe    bool // .exe or .dll inside
	HasData   bool // .db / .sqlite inside
	OnlyCache bool // every top-level entry is cache, log or temp like
	HasConfig bool // settings file (.json .ini .cfg .conf .xml .yaml .yml .toml) inside
	HasSaves  bool // a folder named save, saves, profile or documents inside
	Truncated bool // the walk hit walkCap, so the facts are incomplete
	HasMarker bool // a save-game or vault marker within markerDepth (CV-ORPH-8)
	HasOther  bool // a file that is not a known settings, cache or log type, or that could not be read (CV-ORPH-9)
}

// WhyGone starts the reason of a snapshot match.
const WhyGone = "belonged to "

// Levels of a score.
const (
	LvBad = iota
	LvWeak
	LvGood
	LvStrong
)

// LevelNames are the names of the levels, by level.
var LevelNames = []string{"bad", "weak", "good", "strong"}

// LevelOf maps a score to a level.
func LevelOf(sum int) int {
	switch {
	case sum < 0:
		return LvBad
	case sum <= 1:
		return LvWeak
	case sum <= 4:
		return LvGood
	}
	return LvStrong
}

// SumRecs adds the points of the records.
func SumRecs(r []Rec) (n int) {
	for _, x := range r {
		n += x.Pts
	}
	return
}

// appDataRoots are the names of the folders that hold the vendor folders. They are never a vendor.
var appDataRoots = map[string]bool{"local": true, "locallow": true, "roaming": true}

var genericNames = map[string]bool{"data": true, "config": true, "settings": true, "users": true, "install": true}

// Ctx holds what is known once for all folders.
type Ctx struct {
	Ix     *OwnerIndex
	Apps   []AppInfo        // installed apps (folders, for the "still used" test)
	gone   []snapshot.Entry // apps in a snapshot that are no longer installed
	now    time.Time
	Vendor map[string]bool // normalised publisher names
	AppTok map[string]bool // normalised app names and exe names
}

// NewCtx builds the context from the installed apps and the apps gone since a snapshot.
func NewCtx(list []AppInfo, gone []snapshot.Entry, now time.Time) *Ctx {
	c := &Ctx{Ix: NewOwnerIndex(list), Apps: list, gone: gone, now: now, Vendor: map[string]bool{}, AppTok: map[string]bool{}}
	for _, a := range list {
		c.AppTok[NormName(a.Name)] = true
		for _, e := range a.Exes {
			c.AppTok[NormName(strings.TrimSuffix(e, filepath.Ext(e)))] = true
		}
		if t := NormName(a.Publisher); len(t) >= 3 {
			c.Vendor[t] = true
		}
	}
	return c
}

// ScoreFolder returns the records for a folder, or drop=true when it must never be listed.
func (c *Ctx) ScoreFolder(path string, roaming bool, f Facts) (recs []Rec, drop bool) {
	name := base(path)
	tok := NormName(name)
	if tok == "" || NotOwned[tok] {
		return nil, true // deny list: system folders
	}
	app, exact, owned := c.Ix.Match(name)
	if owned && exact {
		return nil, true // an installed app owns it: not an orphan
	}
	if owned {
		recs = append(recs, Rec{-5, "similar to installed app " + app})
	} else {
		recs = append(recs, Rec{1, "no installed app matches"})
	}
	for _, a := range c.Apps {
		if UnderOrEq(a.Dir, path) {
			recs = append(recs, Rec{-7, "still used by " + a.Name})
			break
		}
	}
	gone := false
	for _, g := range c.gone {
		if gt := NormName(g.Name); gt != "" && len(gt) >= 3 && gt == tok {
			recs = append(recs, Rec{4, WhyGone + g.Name + " (uninstalled)"})
			gone = true
			break
		}
	}
	// CV-ORPH-9: Vendor\Child belongs to the vendor, unless a snapshot proves that the child's app is gone.
	// Exact match only: "unity" must not match "Visual Studio Community".
	if parent := base(clean(path + "\\..")); !gone && !appDataRoots[NormName(parent)] {
		if app, exact, _ := c.Ix.Match(parent); exact {
			recs = append(recs, Rec{-5, "inside " + parent + ", a folder of an installed vendor (" + app + ")"})
		}
	}
	if !f.Newest.IsZero() && c.now.Sub(f.Newest) > 90*24*time.Hour {
		recs = append(recs, Rec{2, "untouched 90 days"})
	}
	if f.OnlyCache {
		recs = append(recs, Rec{2, "only cache, log or temp folders"})
	}
	if f.HasExe {
		recs = append(recs, Rec{-3, "contains exe or dll"})
	}
	if f.HasData && f.Size > 50<<20 {
		recs = append(recs, Rec{-3, "may hold user data (database, over 50 MB)"})
	}
	if roaming {
		recs = append(recs, Rec{-1, "Roaming (settings live here)"})
	}
	if genericNames[tok] {
		recs = append(recs, Rec{-3, "generic name"})
	}
	return recs, false
}
