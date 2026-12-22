//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// CV-QA-7: was TestFindOrphans. CV-GO-7: the scoring tests moved to internal/orphan.
func TestOrphans_FindOrphans(t *testing.T) {
	root := t.TempDir()
	local, roaming := filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	oldT := time.Now().Add(-300 * 24 * time.Hour)
	mkOld := func(p string) {
		ttouch(t, filepath.Join(p, "Cache", "f.bin"))
		os.Chtimes(filepath.Join(p, "Cache", "f.bin"), oldT, oldT)
		os.Chtimes(filepath.Join(p, "Cache"), oldT, oldT)
		os.Chtimes(p, oldT, oldT)
	}
	mkOld(filepath.Join(local, "Zombie"))
	ttouch(t, filepath.Join(local, "Microsoft", "x.txt"))
	ttouch(t, filepath.Join(local, "Live App", "x.txt"))
	ttouch(t, filepath.Join(roaming, "Fresh", "app.dll"))
	mkOld(filepath.Join(local, "Vend", "Leftover")) // vendor folder: children are judged

	c := newScoreCtx([]appInfo{
		{Name: "Live App", Dir: `C:\Program Files\Live App`},
		{Name: "Other", Publisher: "Vend", Dir: `C:\Program Files\Other`},
	}, nil, time.Now())
	got := map[string]int{}
	for _, o := range c.findOrphans(local, roaming, lvWeak) {
		got[filepath.Base(o.Path)] = o.Level
	}
	if got["Zombie"] != lvStrong || got["Leftover"] != lvWeak {
		t.Errorf("want Zombie strong (1+2+2) and Leftover weak (vendor installed, CV-ORPH-9): %v", got)
	}
	for _, n := range []string{"Microsoft", "Live App", "Vend"} {
		if _, ok := got[n]; ok {
			t.Errorf("%s must not be listed: %v", n, got)
		}
	}
	// AC4: --min good hides weak/bad.
	for _, o := range c.findOrphans(local, roaming, lvGood) {
		if o.Level < lvGood {
			t.Errorf("below min: %+v", o)
		}
	}
	// AC5: a missing root is skipped; nothing is written or removed.
	if r := c.findOrphans(filepath.Join(root, "nope"), "", lvWeak); len(r) != 0 {
		t.Errorf("missing root: %v", r)
	}
	if _, err := os.Stat(filepath.Join(local, "Zombie")); err != nil {
		t.Error("report-only command touched a folder")
	}
}

// CV-QA-7: was TestParseOrphanArgs.
func TestOrphans_ParseOrphanArgs(t *testing.T) {
	if m, s, err := parseOrphanArgs([]string{"--min", "good", "--snapshot", "s.json"}); err != nil || m != lvGood || s != "s.json" {
		t.Errorf("%d %q %v", m, s, err)
	}
	if m, _, _ := parseOrphanArgs(nil); m != lvWeak {
		t.Errorf("default min %d", m)
	}
	for _, bad := range [][]string{{"--min", "great"}, {"--min"}, {"--delete"}} { // AC5
		if _, _, err := parseOrphanArgs(bad); err == nil {
			t.Errorf("%v should fail", bad)
		}
	}
}

// tree records path, size and file mod times of everything under root.
func tree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if info, e := d.Info(); e == nil {
			mt := ""
			if !d.IsDir() { // NTFS updates folder times lazily, so only file times are compared
				mt = info.ModTime().String()
			}
			b.WriteString(fmt.Sprintf("%s|%s|%d|%v\n", p, mt, info.Size(), d.IsDir()))
		}
		return nil
	})
	return b.String()
}

func setupTree(t *testing.T) (root, local, roaming string, now time.Time) {
	t.Helper()
	root = t.TempDir()
	local, roaming = filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	now = time.Now()
	old := now.Add(-400 * 24 * time.Hour)
	age := func(p string) {
		filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error { return nil })
		var all []string
		filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error { all = append(all, q); return nil })
		for i := len(all) - 1; i >= 0; i-- {
			os.Chtimes(all[i], old, old)
		}
	}
	ttouch(t, filepath.Join(local, "Strong", "Cache", "a.bin"))    // 1+2+2 = 5
	ttouch(t, filepath.Join(local, "GoodOne", "notes.json"))       // 1+2 = 3
	ttouch(t, filepath.Join(local, "WeakOne", "notes.txt"))        // fresh: 1
	ttouch(t, filepath.Join(local, "BadOne", "x.dll"))             // fresh + dll: -2
	ttouch(t, filepath.Join(local, "Microsoft", "Deep", "a.txt"))  // deny
	ttouch(t, filepath.Join(local, "Packages", "a.txt"))           // deny
	ttouch(t, filepath.Join(local, "loosefile.txt"))               // file: ignored
	ttouch(t, filepath.Join(roaming, "Ünï Prögramm 日本", "a.json")) // unicode + space, roaming
	for _, n := range []string{"Strong", "GoodOne"} {
		age(filepath.Join(local, n))
	}
	age(filepath.Join(roaming, "Ünï Prögramm 日本"))
	return
}

// CV-QA-7: was TestOrphansCmdLevelsAndSafety.
func TestOrphans_CmdLevelsAndSafety(t *testing.T) {
	oldI := installedAppsFn
	t.Cleanup(func() { installedAppsFn = oldI })
	installedAppsFn = func() []appInfo { return []appInfo{{Name: "Unrelated", Dir: `C:\PF\Unrelated`}} }
	root, local, roaming, _ := setupTree(t)
	before := tree(t, root)
	run := func(args ...string) string {
		var w bytes.Buffer
		if err := orphansCmd(args, &w, local, roaming); err != nil {
			t.Fatal(err)
		}
		return w.String()
	}
	has := func(out, name string) bool { return strings.Contains(out, name) }
	weak := run() // default min weak
	bad := run("--min", "bad")
	good := run("--min", "good")
	strong := run("--min", "strong")
	for _, c := range []struct {
		name                       string
		inBad, inWeak, inGood, inS bool
	}{
		{"BadOne", true, false, false, false},
		{"WeakOne", true, true, false, false},
		{"GoodOne", true, true, true, false},
		{"Strong", true, true, true, true},
		{"Ünï Prögramm 日本", true, true, true, false}, // +1 +2 -1 = 2 good
	} {
		t.Run("P13_"+c.name, func(t *testing.T) {
			if has(bad, c.name) != c.inBad || has(weak, c.name) != c.inWeak || has(good, c.name) != c.inGood || has(strong, c.name) != c.inS {
				t.Errorf("bad=%v weak=%v good=%v strong=%v", has(bad, c.name), has(weak, c.name), has(good, c.name), has(strong, c.name))
			}
		})
	}
	t.Run("N1_deny_never_listed", func(t *testing.T) {
		for _, o := range []string{bad, weak, good, strong} {
			if has(o, "Microsoft") || has(o, "Packages") || has(o, "Deep") || has(o, "loosefile") {
				t.Errorf("deny-listed or file listed: %s", o)
			}
		}
	})
	t.Run("P15_sorted_P18_format", func(t *testing.T) {
		i, j := strings.Index(bad, "Strong"), strings.Index(bad, "BadOne")
		if i < 0 || j < 0 || i > j {
			t.Errorf("highest score first: %s", bad)
		}
		for _, s := range []string{"+5 strong", "no installed app matches", "+2 untouched 90 days", "only cache, log or temp folders", "-3 contains exe or dll", "Nothing was changed.", "4 folders at level bad"} {
			if !has(bad, s) && s != "4 folders at level bad" {
				t.Errorf("missing %q", s)
			}
		}
		if !has(bad, "5 folders at level bad or higher") {
			t.Errorf("count line: %s", bad)
		}
	})
	t.Run("N9_tree_unchanged", func(t *testing.T) {
		if after := tree(t, root); after != before {
			t.Errorf("orphans changed the tree\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})
	t.Run("N5_N6_missing_and_empty_roots", func(t *testing.T) {
		var w bytes.Buffer
		if err := orphansCmd(nil, &w, filepath.Join(root, "nope"), ""); err != nil || !strings.Contains(w.String(), "0 folders") {
			t.Errorf("%v %q", err, w.String())
		}
		empty := t.TempDir()
		w.Reset()
		if err := orphansCmd(nil, &w, empty, empty); err != nil || !strings.Contains(w.String(), "0 folders") {
			t.Errorf("%v %q", err, w.String())
		}
	})
	t.Run("N4_bad_args", func(t *testing.T) {
		for _, a := range [][]string{{"--min", "great"}, {"--min"}, {"--snapshot"}, {"--delete"}, {"--yes"}} {
			var w bytes.Buffer
			if err := orphansCmd(a, &w, local, roaming); err == nil || !strings.Contains(err.Error(), "usage") || w.Len() != 0 {
				t.Errorf("%v: err=%v out=%q", a, err, w.String())
			}
		}
	})
}

// CV-QA-7: was TestVendorFolders.
func TestOrphans_VendorFolders(t *testing.T) { // P14, N1 (children of denied folders)
	root := t.TempDir()
	local := filepath.Join(root, "Local")
	ttouch(t, filepath.Join(local, "Pubco", "Leftover", "a.txt"))
	ttouch(t, filepath.Join(local, "Pubco", "Hosted", "a.txt"))
	ttouch(t, filepath.Join(local, "Microsoft", "Child", "a.txt"))
	ttouch(t, filepath.Join(local, "Pubco", "loose.txt"))
	c := newScoreCtx([]appInfo{{Name: "Hosted", Publisher: "Pubco", Dir: `C:\PF\Hosted`}, {Name: "Pubco Suite", Publisher: "Pubco", Dir: `C:\PF\Suite`}}, nil, time.Now())
	got := map[string]bool{}
	for _, p := range c.candidates(local) {
		got[filepath.Base(p)] = true
	}
	if !got["Leftover"] || !got["Hosted"] || got["Pubco"] || got["Microsoft"] || got["Child"] || got["loose.txt"] {
		t.Errorf("candidates: %v", got)
	}
	// Hosted is owned by an app: dropped when scored.
	if _, drop := c.ScoreFolder(filepath.Join(local, "Pubco", "Hosted"), false, folderFacts{}); !drop {
		t.Error("owned product folder must be dropped")
	}
}

// CV-QA-7: was TestGatherFactsCases.
func TestOrphans_GatherFactsCases(t *testing.T) { // P17, N7, N8
	root := t.TempDir()
	d := filepath.Join(root, "f")
	twrite(t, filepath.Join(d, "Cache", "a.bin"), "12345")
	twrite(t, filepath.Join(d, "logs", "b.log"), "123")
	f := gatherFacts(d)
	if f.Size != 8 || f.HasExe || f.HasData || !f.OnlyCache || f.Newest.IsZero() {
		t.Errorf("%+v", f)
	}
	twrite(t, filepath.Join(d, "keep.txt"), "x")
	if gatherFacts(d).OnlyCache {
		t.Error("a normal top-level file means not cache-only")
	}
	for ext, field := range map[string]string{".EXE": "exe", ".dll": "exe", ".sqlite": "db", ".db": "db", ".sqlite3": "db", ".txt": ""} {
		p := filepath.Join(root, "g"+ext)
		twrite(t, filepath.Join(p, "x"+ext), "1")
		g := gatherFacts(p)
		if (field == "exe") != g.HasExe || (field == "db") != g.HasData {
			t.Errorf("%s: %+v", ext, g)
		}
	}
	if g := gatherFacts(filepath.Join(root, "missing")); g.Size != 0 || g.OnlyCache {
		t.Errorf("missing: %+v", g)
	}
	t.Run("N7_junction_not_followed", func(t *testing.T) {
		target := filepath.Join(root, "target")
		twrite(t, filepath.Join(target, "big.exe"), "zzzzzzzzzz")
		j := filepath.Join(root, "h", "link")
		tmkdir(t, root, "h")
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, target).CombinedOutput(); err != nil {
			t.Skipf("cannot create a junction here: %s", out)
		}
		if g := gatherFacts(filepath.Join(root, "h")); g.HasExe || g.Size != 0 {
			t.Errorf("junction followed: %+v", g)
		}
		if _, err := os.Stat(filepath.Join(target, "big.exe")); err != nil {
			t.Error("target damaged")
		}
	})
	t.Run("N8_walk_cap", func(t *testing.T) {
		old := walkCap
		t.Cleanup(func() { walkCap = old })
		walkCap = 10
		w := filepath.Join(root, "many")
		for i := 0; i < 60; i++ {
			twrite(t, filepath.Join(w, fmt.Sprintf("f%02d.txt", i)), "1")
		}
		if g := gatherFacts(w); g.Size > 10 || g.Size == 0 {
			t.Errorf("cap not applied: %+v", g)
		}
	})
}

// CV-QA-7: was TestOrphansCmdSnapshotEndToEnd.
func TestOrphans_CmdSnapshotEndToEnd(t *testing.T) { // P3, P4, N4, N5, N6, N8
	oldI := installedAppsFn
	t.Cleanup(func() { installedAppsFn = oldI })
	root := t.TempDir()
	local, roaming := filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	ttouch(t, filepath.Join(local, "OldApp", "a.txt"))
	ttouch(t, filepath.Join(local, "Second Gone", "a.txt"))
	ttouch(t, filepath.Join(local, "Other", "a.txt"))
	snap := filepath.Join(root, "snap.json")
	before := []appInfo{
		{Name: "OldApp", Dir: `C:\PF\OldApp`}, {Name: "Second Gone", Dir: `C:\PF\Second`}, {Name: "Keeper", Dir: `C:\PF\Keeper`},
	}
	if err := writeSnapshot(snap, before); err != nil {
		t.Fatal(err)
	}
	snapBytes, _ := os.ReadFile(snap)
	installedAppsFn = func() []appInfo { return before[2:] } // two apps were uninstalled
	var w bytes.Buffer
	if err := orphansCmd([]string{"--snapshot", snap, "--min", "bad"}, &w, local, roaming); err != nil {
		t.Fatal(err)
	}
	out := w.String()
	if !strings.Contains(out, "belonged to OldApp (uninstalled)") || !strings.Contains(out, "belonged to Second Gone (uninstalled)") {
		t.Errorf("both folders need the bonus: %s", out)
	}
	if strings.Count(out, "belonged to") != 2 {
		t.Errorf("Other must have no bonus: %s", out)
	}
	if after, _ := os.ReadFile(snap); !bytes.Equal(after, snapBytes) {
		t.Error("N8: snapshot changed")
	}
	w.Reset()
	orphansCmd([]string{"--min", "bad"}, &w, local, roaming)
	if strings.Contains(w.String(), "belonged") {
		t.Error("N7: bonus without --snapshot")
	}
	twrite(t, filepath.Join(root, "bad.json"), "{{")
	for _, f := range []string{filepath.Join(root, "bad.json"), filepath.Join(root, "missing.json")} {
		w.Reset()
		if err := orphansCmd([]string{"--snapshot", f}, &w, local, roaming); err == nil || w.Len() != 0 {
			t.Errorf("%s: err=%v out=%q", f, err, w.String())
		}
	}
}
