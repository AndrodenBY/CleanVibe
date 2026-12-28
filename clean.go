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
	"sync"
	"time"
)

// clItem is one rule (or one detected folder) with its scan numbers and, after a real run, its result.
type clItem struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // safe | unsafe | detected
	Admin bool     `json:"admin,omitempty"`
	Exes  []string `json:"exes,omitempty"`
	Owner string   `json:"owner,omitempty"` // installed app that owns the folder (scan only)
	Paths []string `json:"paths"`
	Skip  string   `json:"skipped,omitempty"`
	clStats
	Largest []clPart `json:"largest,omitempty"` // scan --details only, for an item of clDetailsMin or more

	top               []clPart // the largest direct children of all paths, from the dry walk
	mode              string
	reclaim, onReboot bool // locked files: truncate now, delete on reboot
	minAge            time.Duration
}

// clEnv holds the machine facts a run needs. Tests replace it.
type clEnv struct {
	Running  map[string]bool
	RunErr   error
	Elevated bool
	Keep     []string
}

// clWalks counts delete walks (one per path). A dry clean must not add walks beyond the scan.
var clWalks int
var clWalksMu sync.Mutex // clDetectItems measures in a pool

// scanItems builds items from rules and, when detected is true, the name-based search.
// Every path is walked once in dry mode: that gives size and file count.
// others are rules left out by --only or --skip: they are not measured, but their folders stay theirs, so the
// Chromium rule and the detected search never take them over (and lose the running-app or age check of the rule).
func clScanItems(rules []clRule, detected bool, keep []string, others ...clRule) []*clItem {
	var items []*clItem
	var all []string
	if detected || slices.ContainsFunc(rules, func(r clRule) bool { return r.Chromium }) {
		for _, r := range others {
			all = append(all, clUnits(r)...)
		}
	}
	for _, r := range rules {
		scanMark("other")
		if r.Chromium { // one item per verified app, so the running check is per app
			for _, a := range clChromiumApps(r) {
				var ps []string
				for _, p := range a.Paths {
					if !clUnder(p, all) { // a per-app rule listed earlier wins
						ps = append(ps, p)
					}
				}
				if len(ps) == 0 {
					continue
				}
				it := &clItem{ID: r.ID, Name: r.Name + ": " + a.Name, Kind: "unsafe", Exes: a.Exes, mode: r.Kind, Paths: ps}
				if r.Safe {
					it.Kind = "safe"
				}
				if a.Busy != "" { // an anchor file is held open: the app runs even if its exe is unknown
					it.Skip = a.Name + " is running (" + filepath.Base(a.Busy) + " is locked), close it and try again"
				}
				all = append(all, ps...)
				it.measure(keep)
				items = append(items, it)
			}
			scanMark("rule " + r.ID)
			continue
		}
		it := &clItem{ID: r.ID, Name: r.Name, Kind: "unsafe", Admin: r.Admin, Exes: r.Exes, mode: r.Kind,
			minAge: time.Duration(r.MinAgeHours * float64(time.Hour)), Paths: clUnits(r)}
		if r.Safe {
			it.Kind = "safe"
		}
		all = append(all, it.Paths...)
		it.measure(keep)
		items = append(items, it)
		scanMark("rule " + r.ID)
	}
	if detected {
		items = append(items, clDetectItems(all, keep)...)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	return items
}

func clUnder(p string, known []string) bool {
	for _, k := range known {
		if underOrEq(p, k) {
			return true
		}
	}
	return false
}

func (it *clItem) opts(dry bool, keep []string) *clOpts {
	o := &clOpts{Dry: dry, Keep: keep, FilesOnly: it.mode == "walk", Reclaim: it.reclaim, OnReboot: it.onReboot}
	if it.minAge > 0 {
		o.Cutoff = time.Now().Add(-it.minAge)
	}
	return o
}

// run walks every path of the item. Dry counts, otherwise deletes (or recycles when recycle is true).
func (it *clItem) run(dry, recycle bool, keep []string) clStats {
	var st clStats
	links := 0
	for _, p := range it.Paths {
		if it.runPath(p, dry, recycle, keep, &st) {
			links++
		}
	}
	if links > 0 && links == len(it.Paths) {
		it.Skip = "link"
	}
	return st
}

// runPath walks one path of the item. It returns true when p is a root link, which is left alone.
func (it *clItem) runPath(p string, dry, recycle bool, keep []string, st *clStats) (link bool) {
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	var par *os.Root
	if !dry { // CV-CLEAN-18: opened before the deny check, so a swap after the check has no effect
		if par, err = os.OpenRoot(filepath.Dir(p)); err != nil {
			st.fail(p, err)
			return false
		}
		defer par.Close()
	}
	bad, err := clDeniedReal(p) // CV-CLEAN-11: lexical and real path, once per root
	if !bad && !dry {           // the folder that is open, not the one the path leads to now
		var real string
		real, err = clRootPath(par)
		bad = err != nil || clDenied(filepath.Join(real, filepath.Base(p)))
	}
	if bad {
		if err != nil {
			st.Errors++
			st.Msgs = append(st.Msgs, p+": "+err.Error())
		} else {
			st.Denied++
			if len(st.Msgs) < 5 {
				st.Msgs = append(st.Msgs, p+": protected folder, not cleaned")
			}
		}
		return false
	}
	if clIsLink(fi) && it.mode != "glob" { // never enter or delete through a root link
		st.Links++
		return true
	}
	if it.mode != "glob" && !fi.IsDir() { // dir and walk rules work on folders only
		return false
	}
	clWalksMu.Lock()
	clWalks++
	clWalksMu.Unlock()
	o := it.opts(dry, keep)
	o.Recycle = recycle
	if dry {
		o.top = &it.top
	}
	o.eat(par, p, fi, st, it.mode == "glob")
	o.flush(st)
	return false
}

func (it *clItem) measure(keep []string) { it.clStats = it.run(true, false, keep) }

// clDetectNames are the folder names clDetectItems matches, lower case.
// ponytail: name-based heuristic, depth <= 6; add per-app rules if it over/under-matches
var clDetectNames = map[string]bool{"cache": true, "code cache": true, "gpucache": true, "dawncache": true,
	"shadercache": true, "crashpad": true, "crashdumps": true, "logs": true, "temp": true, "tmp": true}

// detectItems finds Cache/Logs/Temp-like folders by name. Links are never entered.
func clDetectItems(known []string, keep []string) []*clItem {
	isKnown := map[string]bool{} // measured by a rule: not searched, every hit below is covered too
	for _, k := range known {
		isKnown[strings.ToLower(filepath.Clean(k))] = true
	}
	// walk lists the matching folders under the folder p (p included), in name order: the order of filepath.WalkDir.
	var walk func(p string, d fs.DirEntry, base int) []string
	walk = func(p string, d fs.DirEntry, base int) []string {
		if fi, e := d.Info(); e != nil || isKnown[strings.ToLower(p)] || clIsLink(fi) || strings.Count(p, `\`)-base > 6 || strings.EqualFold(d.Name(), "Packages") {
			return nil
		}
		if clDetectNames[strings.ToLower(d.Name())] {
			return []string{p}
		}
		scanTick(true)
		ents, _ := os.ReadDir(p) // ignored: like WalkDir, search what can be read
		dirs := slices.DeleteFunc(ents, func(e fs.DirEntry) bool {
			if e.Type().IsRegular() {
				scanTick(false)
			}
			return !e.IsDir()
		})
		lists := make([][]string, len(dirs))
		fanOut(len(dirs), func(i int) { lists[i] = walk(filepath.Join(p, dirs[i].Name()), dirs[i], base) })
		return slices.Concat(lists...)
	}
	var found []*clItem
	seen := map[string]bool{}
	for ri, root := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")} {
		if root == "" || clUnder(root, known) {
			continue
		}
		// CV-SCAN-4, CV-SCAN-5: the subfolders of every level run in parallel. Lists are joined in name order,
		// which is the order of one WalkDir over root. Like WalkDir, a root link is not entered.
		if fi, err := os.Lstat(root); err != nil || clIsLink(fi) || !fi.IsDir() {
			continue
		}
		ents, _ := os.ReadDir(root) // ignored: like WalkDir, an unreadable root gives nothing
		base := strings.Count(root, `\`)
		lists := make([][]string, len(ents))
		fanOut(len(ents), func(i int) {
			// CV-CLEAN-21: Go keeps found fuzz inputs in %LOCALAPPDATA%\go-build\fuzz\<import path>, and a
			// package may be named cache or logs. The rule go-build-cache covers the part that is a cache.
			if !ents[i].IsDir() || ri == 0 && strings.EqualFold(ents[i].Name(), "go-build") {
				return
			}
			lists[i] = walk(filepath.Join(root, ents[i].Name()), ents[i], base)
		})
		for _, list := range lists {
			for _, p := range list {
				k := strings.ToLower(p)
				if !seen[k] {
					seen[k] = true
					found = append(found, &clItem{ID: "detected", Name: p, Kind: "detected", Paths: []string{p}, mode: "dir"})
				}
			}
		}
	}
	scanMark("detect: find folders")
	// CV-SCAN-4: owner lookup and measure in the pool, keep the walk order.
	// Exes of the owning app: clPlan skips the folder while that app runs (shared index, built once, read-only).
	pool(len(found), func(i int) {
		found[i].Exes = clOwnerExes(found[i].Name)
		found[i].measure(keep)
	})
	scanMark("detect: measure and owner programs")
	var out []*clItem
	for _, it := range found {
		if it.Size > 0 {
			out = append(out, it)
		}
	}
	return out
}

// plan marks items that must not run, with the reason.
func clPlan(items []*clItem, env clEnv) {
	for _, it := range items {
		if it.Skip != "" {
			continue
		}
		var run []string
		for _, e := range it.Exes {
			if env.Running[strings.ToLower(e)] {
				run = append(run, e)
			}
		}
		switch {
		case it.Admin && !env.Elevated:
			it.Skip = "needs admin, run in an elevated terminal"
		case len(it.Exes) > 0 && env.RunErr != nil:
			it.Skip = "cannot list processes: " + env.RunErr.Error()
		case len(run) > 0:
			it.Skip = strings.Join(run, ", ") + " is running, close it and try again"
		}
	}
}

type clReport struct {
	DryRun bool      `json:"dry_run"`
	Items  []*clItem `json:"items"`
	Totals struct {
		Bytes     int64 `json:"bytes"`
		Recycled  int64 `json:"recycled_bytes,omitempty"` // part of Bytes sent to the Recycle Bin
		Files     int   `json:"files"`
		Locked    int   `json:"locked"`
		Errors    int   `json:"errors"`
		Skipped   int   `json:"skipped"`
		Reclaimed int   `json:"reclaimed,omitempty"`
		Queued    int   `json:"queued,omitempty"`
	} `json:"totals"`
	NotIncluded int `json:"not_included,omitempty"`
}

type clFlagSet struct {
	yes, all, json, verbose, recycle, reclaim, onReboot bool
	details                                             bool   // scan only
	only, skip                                          string // comma-separated rule ids, "" = flag not given
}

// clDetectedID is the id that stands for all detected folders in --only and --skip.
const clDetectedID = "detected"

// picks tells if --only and --skip leave the rule id in the run. --skip is applied after --only.
func (f clFlagSet) picks(id string) bool {
	return (f.only == "" || slices.Contains(strings.Split(f.only, ","), id)) && !slices.Contains(strings.Split(f.skip, ","), id)
}

// checkIDs refuses an id in --only or --skip that is no rule.
func (f clFlagSet) checkIDs(rules []clRule) error {
	for _, x := range [][2]string{{"--only", f.only}, {"--skip", f.skip}} {
		for _, id := range strings.Split(x[1], ",") {
			if id != "" && id != clDetectedID && !slices.ContainsFunc(rules, func(r clRule) bool { return r.ID == id }) {
				return fmt.Errorf("%s: unknown rule id %q (\"cleanvibe rules\" lists the ids)", x[0], id)
			}
		}
	}
	return nil
}

func clFlags(args []string) (f clFlagSet, err error) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--only", "--skip":
			if i++; i == len(args) || strings.HasPrefix(args[i], "--") {
				return f, fmt.Errorf("%s needs one or more rule ids, separated by commas", a)
			}
			dst := &f.only
			if a == "--skip" {
				dst = &f.skip
			}
			for _, id := range strings.Split(args[i], ",") {
				if id = strings.TrimSpace(id); id == "" {
					return f, fmt.Errorf("%s: empty rule id in %q", a, args[i])
				}
				*dst = strings.TrimPrefix(*dst+","+id, ",")
			}
		case "--yes":
			f.yes = true
		case "--all":
			f.all = true
		case "--json":
			f.json = true
		case "--details":
			f.details = true
		case "--verbose":
			f.verbose = true
		case "--recycle":
			f.recycle = true
		case "--reclaim":
			f.reclaim = true
		case "--on-reboot":
			f.onReboot = true
		default:
			err = fmt.Errorf("unknown flag %q", a)
		}
	}
	return
}

func clEnvNow() clEnv {
	r, err := clProcesses()
	return clEnv{Running: r, RunErr: err, Elevated: clElevated(), Keep: clLoadKeep(clKeepFile())}
}

// execute runs the plan: dry run only counts, a real run deletes and replaces counters with real results.
func clExecute(items []*clItem, f clFlagSet, env clEnv) clReport {
	rep := clReport{DryRun: !f.yes, Items: []*clItem{}}
	for _, it := range items {
		if it.Skip == "" && f.yes {
			it.reclaim, it.onReboot = f.reclaim, f.onReboot && env.Elevated
			it.clStats = it.run(false, clRecycles(it, f), env.Keep)
		}
		if it.Skip != "" {
			rep.Totals.Skipped++
			continue
		}
		rep.Items = append(rep.Items, it)
		rep.Totals.Bytes += it.Size
		if clRecycles(it, f) {
			rep.Totals.Recycled += it.Size
		}
		rep.Totals.Files += it.Files
		rep.Totals.Locked += it.Locked
		rep.Totals.Errors += it.Errors
		rep.Totals.Reclaimed += it.Reclaimed
		rep.Totals.Queued += it.Queued
	}
	for _, it := range items {
		if it.Skip != "" {
			rep.Items = append(rep.Items, it)
		}
	}
	return rep
}

// clRecycles tells if the item goes to the Recycle Bin. Only detected folders do: rules always delete.
func clRecycles(it *clItem, f clFlagSet) bool { return f.recycle && it.Kind == "detected" }

func clRenderClean(w io.Writer, rep clReport, f clFlagSet) {
	free, recycle := "would free", "would recycle"
	if !rep.DryRun {
		free, recycle = "freed", "recycled"
	}
	for _, it := range rep.Items {
		if it.Skip != "" {
			fmt.Fprintf(w, "%-13s %10s  %s: %s\n", "skipped", "-", it.Name, it.Skip)
			continue
		}
		if it.Size == 0 && it.Files == 0 && it.Locked == 0 && it.Errors == 0 && it.Denied == 0 {
			continue
		}
		verb := free
		if clRecycles(it, f) {
			verb = recycle
		}
		fmt.Fprintf(w, "%-13s %10s  %6d files  %s%s\n", verb, human(it.Size), it.Files, it.Name, clNotes(it))
		if f.verbose {
			for _, p := range it.Paths {
				fmt.Fprintf(w, "%-13s %10s  %6s        %s\n", "", "", "", p)
			}
		}
		for _, m := range it.Msgs {
			fmt.Fprintf(w, "    error: %s\n", m)
		}
	}
	t := rep.Totals
	sum := free + " " + human(t.Bytes)
	if t.Recycled > 0 {
		sum = fmt.Sprintf("%s %s (deleted permanently) and %s %s", free, human(t.Bytes-t.Recycled), recycle, human(t.Recycled))
	}
	fmt.Fprintf(w, "\nTotal: %s in %d files. Locked: %d. Errors: %d. Skipped: %d.\n", sum, t.Files, t.Locked, t.Errors, t.Skipped)
	if rep.NotIncluded > 0 {
		fmt.Fprintf(w, "%d not-safe rules and all detected folders are not included. Use --all.\n", rep.NotIncluded)
	}
	if rep.DryRun {
		fmt.Fprintln(w, "Dry run, nothing deleted. Use --yes to clean.")
	}
}

func clNotes(it *clItem) string {
	var n []string
	for _, x := range []struct {
		c int
		s string
	}{{it.Locked, "locked"}, {it.Reclaimed, "reclaimed"}, {it.Queued, "queued for reboot"}, {it.Errors, "errors"}, {it.Recent, "recent kept"}, {it.Kept, "whitelisted"}, {it.Denied, "denied"}, {it.Links, "links"}} {
		if x.c > 0 {
			n = append(n, fmt.Sprintf("%d %s", x.c, x.s))
		}
	}
	if len(n) == 0 {
		return ""
	}
	return "  [" + strings.Join(n, ", ") + "]"
}

func clUsage(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	usage()
}

// lockIf takes the instance lock for destructive runs (--yes) and fails fast when a move, undo
// or other cleanup holds it. Dry runs get a no-op, so they never block.
func lockIf(yes bool) (func(), error) {
	if !yes {
		return func() {}, nil
	}
	return acquireLock()
}

func cleanCmd(args []string) error {
	f, err := clFlags(args)
	if err == nil && f.details {
		err = fmt.Errorf("--details applies only to scan")
	}
	if err == nil && f.recycle && !f.all {
		err = fmt.Errorf("--recycle applies only to detected folders (add --all, or omit --recycle because built-in rules always delete permanently)")
	}
	if err == nil && f.recycle && !f.picks(clDetectedID) {
		err = fmt.Errorf("--recycle applies only to detected folders, and --only or --skip leaves them out (built-in rules always delete permanently)")
	}
	if err != nil {
		clUsage(err)
	}
	rules, warn, err := clLoadRules()
	if err != nil {
		return err
	}
	if warn != nil {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	if err := f.checkIDs(rules); err != nil {
		clUsage(err)
	}
	unlock, err := lockIf(f.yes)
	if err != nil {
		return err
	}
	defer unlock()
	return clCleanWith(os.Stdout, f, rules, clEnvNow())
}

// clCleanWith runs clean for the given rules and machine facts (tests inject both).
func clCleanWith(w io.Writer, f clFlagSet, rules []clRule, env clEnv) error {
	if err := clNeedAdmin(f, env); err != nil {
		return err
	}
	var use, others []clRule
	var refused []*clItem // named in --only, but not safe
	refuse := func(id, name, kind string) {
		refused = append(refused, &clItem{ID: id, Name: name, Kind: kind, Paths: []string{}, Skip: "not safe, needs --all"})
	}
	notIncl := 0
	for _, r := range rules {
		switch {
		case !f.picks(r.ID):
			others = append(others, r)
		case r.Safe || f.all:
			use = append(use, r)
		case f.only != "":
			others = append(others, r)
			refuse(r.ID, r.Name, "unsafe")
		default:
			notIncl++
		}
	}
	if f.only != "" && !f.all && f.picks(clDetectedID) {
		refuse(clDetectedID, "Detected folders", "detected")
	}
	items := append(clScanItems(use, f.all && f.picks(clDetectedID), env.Keep, others...), refused...)
	clPlan(items, env)
	rep := clExecute(items, f, env)
	if !f.all {
		rep.NotIncluded = notIncl
	}
	if f.json {
		return json.NewEncoder(w).Encode(rep)
	}
	clRenderClean(w, rep, f)
	return nil
}

func clRenderScan(w io.Writer, items []*clItem, env clEnv) {
	for _, it := range items {
		if it.Size == 0 && it.Skip == "" {
			continue
		}
		note := clNotes(it)
		if it.Skip != "" {
			note += "  (" + it.Skip + ")"
		}
		owner := it.Owner
		if owner == "" {
			owner = "-"
		}
		fmt.Fprintf(w, "%10s  %6d files  %-8s  %s%s  owner: %s\n", human(it.Size), it.Files, it.Kind, it.Name, note, owner)
		for _, c := range it.Largest {
			fmt.Fprintf(w, "    %10s  %s\n", human(c.Size), c.Path)
		}
	}
}

func scanCmd(args []string) error {
	f, err := clFlags(args)
	if err != nil || f.yes || f.all || f.verbose || f.recycle || f.reclaim || f.onReboot {
		if err == nil {
			err = fmt.Errorf("scan accepts only --json, --details, --only and --skip")
		}
		clUsage(err)
	}
	rules, warn, err := clLoadRules()
	if err != nil {
		return err
	}
	if warn != nil {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	if err := f.checkIDs(rules); err != nil {
		clUsage(err)
	}
	return clScanWith(os.Stdout, f, rules, clEnvNow())
}

// clDetailsMin is the size from which scan --details lists the largest children of an item.
const clDetailsMin = 1 << 30

func clScanWith(w io.Writer, f clFlagSet, rules []clRule, env clEnv) error {
	var use, others []clRule
	for _, r := range rules {
		if f.picks(r.ID) {
			use = append(use, r)
		} else {
			others = append(others, r)
		}
	}
	items := clScanItems(use, f.picks(clDetectedID), env.Keep, others...)
	clPlan(items, env)
	scanMark("other")
	clSetOwners(items)
	scanMark("owner names")
	for _, it := range items {
		if f.details && it.Size >= clDetailsMin {
			it.Largest = it.top
		}
	}
	if items == nil {
		items = []*clItem{}
	}
	if f.json {
		return json.NewEncoder(w).Encode(map[string]any{"items": items})
	}
	clRenderScan(w, items, env)
	scanMark("output")
	return nil
}
