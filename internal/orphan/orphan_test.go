package orphan

// CV-GO-7: moved from orphans_test.go, apps_owner_test.go and apps_owner_cases_test.go (main).
// Names lost the main aliases: newScoreCtx is NewCtx, Facts is Facts, Rec is Rec.

import (
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/snapshot"
)

func recText(r []Rec) string {
	var s []string
	for _, x := range r {
		s = append(s, x.Why)
	}
	return strings.Join(s, "|")
}

// CV-QA-7: was TestScoreFolder.
func TestOrphans_ScoreFolder(t *testing.T) {
	now := time.Now()
	old := now.Add(-200 * 24 * time.Hour)
	c := NewCtx([]AppInfo{
		{Name: "Live App", Publisher: "Acme Inc", Dir: `C:\Program Files\Live App`, Exes: []string{"live.exe"}},
		{Name: "Hosted Thing", Dir: `C:\Users\U\AppData\Local\Vendorz\Hosted`},
	}, []snapshot.Entry{{Name: "OldApp"}}, now)

	// AC1: no owner, old files only.
	recs, drop := c.ScoreFolder(`C:\U\Local\Zombie`, false, Facts{Newest: old})
	if drop || SumRecs(recs) != 3 || LevelOf(3) != LvGood || !strings.Contains(recText(recs), "untouched 90 days") {
		t.Errorf("AC1: %v drop=%v sum=%d", recs, drop, SumRecs(recs))
	}
	// AC2: holds another app's install folder.
	recs, _ = c.ScoreFolder(`C:\Users\U\AppData\Local\Vendorz`, false, Facts{Newest: old})
	if LevelOf(SumRecs(recs)) != LvBad || !strings.Contains(recText(recs), "still used by Hosted Thing") {
		t.Errorf("AC2: %v", recs)
	}
	// AC3: deny list and installed owner.
	for _, p := range []string{`C:\U\Local\Microsoft`, `C:\U\Local\Packages`, `C:\U\Local\Live App`, `C:\U\Local\live`} {
		if _, drop := c.ScoreFolder(p, false, Facts{}); !drop {
			t.Errorf("%s must be dropped", p)
		}
	}
	// Penalties.
	recs, _ = c.ScoreFolder(`C:\U\Roaming\Zombie`, true, Facts{Newest: now, HasExe: true})
	if got := SumRecs(recs); got != 1-3-1 {
		t.Errorf("penalties sum %d: %v", got, recs)
	}
	recs, _ = c.ScoreFolder(`C:\U\Local\Config`, false, Facts{Size: 60 << 20, HasData: true, Newest: now})
	if got := SumRecs(recs); got != 1-3-3 {
		t.Errorf("generic+data sum %d: %v", got, recs)
	}
	// ORPH-2 AC1/AC2: snapshot match adds +4, a still installed app does not.
	recs, _ = c.ScoreFolder(`C:\U\Local\OldApp`, false, Facts{Newest: now})
	if SumRecs(recs) != 5 || !strings.Contains(recText(recs), "belonged to OldApp (uninstalled)") {
		t.Errorf("snapshot: %v", recs)
	}
	recs, _ = c.ScoreFolder(`C:\U\Local\Zombie`, false, Facts{Newest: now})
	if strings.Contains(recText(recs), "belonged") {
		t.Errorf("no snapshot match expected: %v", recs)
	}
}

func recWhy(r []Rec, sub string) bool { return strings.Contains(recText(r), sub) }

// CV-QA-7: was TestScoreRules.
func TestOrphans_ScoreRules(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	c := NewCtx([]AppInfo{
		{Name: "Big Editor Pro", Publisher: "Pubco", Dir: `C:\PF\Big Editor Pro`, Exes: []string{"bigeditor.exe"}},
		{Name: "Hosted", Dir: `C:\U\Local\Vendorz\Hosted`},
		{Name: "Foo", Dir: `C:\U\Local\FooHome`},
	}, nil, now)
	score := func(p string, roam bool, f Facts) ([]Rec, bool) { return c.ScoreFolder(p, roam, f) }
	p := `C:\U\Local\Zombie`
	if r, d := score(p, false, Facts{}); d || !recWhy(r, "+1") && !recWhy(r, "no installed app matches") { // P1
		t.Errorf("P1 %v", r)
	}
	cases := []struct {
		id    string
		path  string
		roam  bool
		f     Facts
		sum   int
		reasn string
	}{
		{"P2_91d", p, false, Facts{Newest: now.Add(-91 * 24 * time.Hour)}, 3, "untouched 90 days"},
		{"P3_90d", p, false, Facts{Newest: now.Add(-90 * 24 * time.Hour)}, 1, ""},
		{"P3_0time", p, false, Facts{}, 1, ""},
		{"P4", p, false, Facts{Newest: now, OnlyCache: true}, 3, "only cache"},
		{"P5", p, false, Facts{Newest: now, HasExe: true}, -2, "contains exe or dll"},
		{"P6_over", p, false, Facts{Newest: now, HasData: true, Size: 50<<20 + 1}, -2, "user data"},
		{"P6_exact", p, false, Facts{Newest: now, HasData: true, Size: 50 << 20}, 1, ""},
		{"P6_nodata", p, false, Facts{Newest: now, Size: 500 << 20}, 1, ""},
		{"P7", p, true, Facts{Newest: now}, 0, "Roaming"},
		{"P8a", `C:\U\Local\Data`, false, Facts{Newest: now}, -2, "generic name"},
		{"P8b", `C:\U\Local\Config`, false, Facts{Newest: now}, -2, "generic name"},
		{"P8c", `C:\U\Local\Users`, false, Facts{Newest: now}, -2, "generic name"},
		{"P9", `C:\U\Local\Big Editor Pro Backup`, false, Facts{Newest: now}, -5, "similar to installed app Big Editor Pro"},
		{"P10", `C:\U\Local\FooHome`, false, Facts{Newest: now}, -6, "still used by Foo"},
		{"P11", `C:\U\Local\Vendorz`, false, Facts{Newest: now}, -6, "still used by Hosted"},
		{"P16", `C:\U\Local\Prögramm Ünï 日本`, false, Facts{Newest: now.Add(-200 * 24 * time.Hour)}, 3, "untouched"},
		{"all_bad", p, true, Facts{Newest: now, HasExe: true, HasData: true, Size: 99 << 20}, -6, ""},
	}
	for _, k := range cases {
		t.Run(k.id, func(t *testing.T) {
			r, drop := score(k.path, k.roam, k.f)
			if drop || SumRecs(r) != k.sum || (k.reasn != "" && !recWhy(r, k.reasn)) {
				t.Errorf("sum %d drop=%v recs=%v want %d %q", SumRecs(r), drop, r, k.sum, k.reasn)
			}
			if k.id == "P9" && recWhy(r, "no installed app matches") {
				t.Error("similar match must not get +1")
			}
		})
	}
	t.Run("P12_levels", func(t *testing.T) {
		for sum, want := range map[int]int{-9: LvBad, -1: LvBad, 0: LvWeak, 1: LvWeak, 2: LvGood, 4: LvGood, 5: LvStrong, 99: LvStrong} {
			if LevelOf(sum) != want {
				t.Errorf("LevelOf(%d) = %d want %d", sum, LevelOf(sum), want)
			}
		}
	})
	t.Run("N1_N2_dropped", func(t *testing.T) {
		for _, n := range []string{"Microsoft", "Packages", "Temp", "Windows", "WindowsApps", "Programs", "cache", "Inc Software",
			"Big Editor Pro", "BIG EDITOR PRO", "bigeditor", "Pubco"} {
			if _, drop := score(`C:\U\Local\`+n, false, Facts{}); !drop {
				t.Errorf("%s must be dropped", n)
			}
		}
	})
}

// CV-QA-7: was TestOrphanSnapshot.
func TestOrphans_OrphanSnapshot(t *testing.T) {
	now := time.Now()
	gone := []snapshot.Entry{{Name: "OldApp"}, {Name: "Ünï Tool 日本"}, {Name: "ab"}, {Name: "Still Here"}}
	c := NewCtx([]AppInfo{{Name: "Still Here", Dir: `C:\PF\Still Here`}}, gone[:3], now)
	for id, tc := range map[string]struct {
		name string
		want bool
	}{
		"P1": {"OldApp", true}, "P2a": {"old_app", true}, "P2b": {"OLD APP", true}, "P5": {"Ünï Tool 日本", true},
		"N2": {"ab", false}, "N3": {"Different", false},
	} {
		t.Run(id, func(t *testing.T) {
			r, drop := c.ScoreFolder(`C:\U\Local\`+tc.name, false, Facts{Newest: now})
			if drop {
				t.Fatal("dropped")
			}
			if recWhy(r, "belonged to") != tc.want {
				t.Errorf("%v", r)
			}
			if tc.want && SumRecs(r) != 5 {
				t.Errorf("sum %d", SumRecs(r))
			}
		})
	}
	t.Run("N1_still_installed", func(t *testing.T) { // owner exists: dropped, so no bonus either
		if _, drop := c.ScoreFolder(`C:\U\Local\Still Here`, false, Facts{}); !drop {
			t.Error("installed app folder must be dropped")
		}
	})
	t.Run("N7_without_snapshot", func(t *testing.T) {
		c2 := NewCtx(nil, nil, now)
		if r, _ := c2.ScoreFolder(`C:\U\Local\OldApp`, false, Facts{Newest: now}); recWhy(r, "belonged") {
			t.Error("no snapshot, no bonus")
		}
	})
}

// CV-QA-7: was TestOwnerOf.
func TestApps_OwnerOf(t *testing.T) {
	ix := NewOwnerIndex([]AppInfo{
		{Name: "Visual Studio Code", Publisher: "Microsoft Corporation", Exes: []string{"Code.exe"}},
		{Name: "Google Chrome", Publisher: "Google LLC", Exes: []string{"chrome.exe"}},
		{Name: "Codec Pack", Publisher: "Acme Inc"},
		{Name: "Notepad++ 8.6", Exes: []string{"notepad++.exe"}},
	})
	roots := []string{`C:\U\AppData\Local`, `C:\U\AppData\Roaming`}
	cases := []struct {
		path, want string
		ok         bool
	}{
		{`C:\U\AppData\Local\Code\Cache`, "Visual Studio Code", true},           // AC1
		{`C:\U\AppData\Roaming\Google\Chrome\User Data`, "Google Chrome", true}, // AC2
		{`C:\U\AppData\Local\Code`, "Visual Studio Code", true},                 // exe name wins
		{`C:\U\AppData\Local\Codex`, "", false},                                 // AC3: short, no contains
		{`C:\U\AppData\Local\Microsoft\Windows`, "", false},                     // AC4 deny list
		{`C:\U\Other\Code`, "", false},                                          // outside roots
		{`C:\U\AppData\Local`, "", false},                                       // the root itself
		{``, "", false},                                                         // empty
		{`C:\U\AppData\Roaming\notepad++\config.xml`, "Notepad++ 8.6", true},    // symbols are dropped
		{`C:\U\AppData\Local\Acme Software\Foo`, "Codec Pack", true},            // publisher, noise word removed
	}
	for _, c := range cases {
		got, ok := ix.OwnerOf(c.path, roots)
		if got != c.want || ok != c.ok {
			t.Errorf("ownerOf(%q) = %q,%v want %q,%v", c.path, got, ok, c.want, c.ok)
		}
	}
	// CV-GO-7: main ownerOf("") is still checked in TestApps_OwnerPackageFunc; here the index gets the empty path.
	if _, ok := ix.OwnerOf("", roots); ok {
		t.Error("empty path must have no owner")
	}
}

// CV-QA-7: was TestOwnerCases.
func TestApps_OwnerCases(t *testing.T) {
	L, R := `C:\U\AppData\Local`, `C:\U\AppData\Roaming`
	roots := []string{L, R}
	ix := NewOwnerIndex([]AppInfo{
		{Name: "Visual Studio Code", Publisher: "Microsoft Corporation", Exes: []string{"Code.exe"}},
		{Name: "Foobar Studio", Publisher: "Acme"},
		{Name: "Foobar"},
		{Name: "Zeta Tool", Publisher: "Acme"},
		{Name: "Prögramm Ünï 日本", Publisher: "Müller GmbH"},
		{Name: "Big Editor Pro 2", Publisher: "Pubco Inc", Exes: []string{"bigeditor.exe"}},
		{Name: "Codec Pack"},
		{Name: "", Publisher: "", Exes: nil},
		{Name: "My_App-Name.x64 Software"},
	})
	cases := []struct {
		id, path, want string
	}{
		{"P1", L + `\Visual Studio Code\x`, "Visual Studio Code"},
		{"P2", L + `\VISUAL studio CODE`, "Visual Studio Code"},
		{"P3", R + `\Pubco`, "Big Editor Pro 2"},
		{"P4", L + `\bigeditor\Cache`, "Big Editor Pro 2"},
		{"P5", L + `\Acme\Foobar`, "Foobar"},
		{"P6", L + `\Big Editor Pro 2 Beta Files`, "Big Editor Pro 2"},
		{"P7a", L + `\my app name`, "My_App-Name.x64 Software"},
		{"P7b", L + `\Prögramm_Ünï-日本`, "Prögramm Ünï 日本"},
		{"P8", L + `\Pubco Software`, "Big Editor Pro 2"},
		{"P9", R + `\Code\User`, "Visual Studio Code"},
		{"P10", L + `\Foobar`, "Foobar"},
		{"P11", L + `\Acme`, "Foobar Studio"},
		{"P7c", R + `\müller`, "Prögramm Ünï 日本"},
		{"N1", L + `\Nothing Matches Here`, ""},
		{"N2", `C:\U\Documents\Code`, ""},
		{"N3a", L, ""},
		{"N3b", R + `\`, ""},
		{"N4a", L + `\Microsoft\Vault`, ""},
		{"N4b", L + `\Packages\x`, ""},
		{"N4c", L + `\Temp`, ""},
		{"N4d", L + `\Cache`, ""},
		{"N5", ``, ""},
		{"N6", L + `\Code2x`, ""},
		{"N6b", L + `\Cod`, ""},
		{"N7", L + `\Inc Software`, ""},
		{"N7b", L + `\x64`, ""},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			got, ok := ix.OwnerOf(c.path, roots)
			if got != c.want || ok != (c.want != "") {
				t.Errorf("ownerOf(%q) = %q,%v want %q", c.path, got, ok, c.want)
			}
		})
	}
	t.Run("N9", func(t *testing.T) {
		if got, ok := NewOwnerIndex(nil).OwnerOf(L+`\Anything`, roots); ok || got != "" {
			t.Error("empty index must not match")
		}
	})
}

// CV-ORPH-9 AC1, AC2, AC3, AC7: a folder inside the folder of an installed vendor.
func TestOrphans_ScoreVendorChild(t *testing.T) {
	now := time.Now()
	old := now.Add(-200 * 24 * time.Hour)
	list := []AppInfo{{Name: "Adobe Photoshop 2025", Publisher: "Adobe"}, {Name: "Local", Publisher: "WPEngine, Inc."}}
	p := `C:\U\Roaming\Adobe\CameraRaw`
	c := NewCtx(list, nil, now)
	for _, f := range []Facts{{Newest: old}, {Newest: old, OnlyCache: true}} {
		for _, roam := range []bool{true, false} {
			r, drop := c.ScoreFolder(p, roam, f)
			if drop || LevelOf(SumRecs(r)) >= LvGood || !recWhy(r, "inside Adobe, a folder of an installed vendor (Adobe Photoshop 2025)") {
				t.Errorf("drop=%v %v", drop, r)
			}
		}
	}
	gone := NewCtx(list, []snapshot.Entry{{Name: "CameraRaw"}}, now)
	if r, _ := gone.ScoreFolder(p, true, Facts{Newest: old}); LevelOf(SumRecs(r)) < LvGood || recWhy(r, "installed vendor") {
		t.Errorf("snapshot match: %v", r)
	}
	// The app named Local does not own everything under AppData\Local.
	if r, _ := c.ScoreFolder(`C:\U\Local\Zombie`, false, Facts{Newest: old}); SumRecs(r) != 3 {
		t.Errorf("no vendor: %v", r)
	}
}

// CV-ORPH-9 AC6: short names match exactly, never by substring.
func TestOrphans_MatchShortNames(t *testing.T) {
	ix := NewOwnerIndex([]AppInfo{{Name: "Go Programming Language", Exes: []string{"go.exe"}}, {Name: "Django Studio"}})
	if app, exact, ok := ix.Match("go"); app != "Go Programming Language" || !exact || !ok {
		t.Errorf("go: %q %v %v", app, exact, ok)
	}
	for _, n := range []string{"g", "o", "dj", "gox", "ogo"} {
		if app, _, ok := ix.Match(n); ok {
			t.Errorf("%s must have no owner, got %q", n, app)
		}
	}
}
