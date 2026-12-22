//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tbig(t *testing.T, p string, n int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tage(p string) {
	old := time.Now().Add(-400 * 24 * time.Hour)
	var all []string
	filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error { all = append(all, q); return nil })
	for i := len(all) - 1; i >= 0; i-- {
		os.Chtimes(all[i], old, old)
	}
}

// classOf builds one folder with the files, ages it and returns its class from gatherFacts + classify.
func classOf(t *testing.T, rel string, files map[string]int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), rel)
	os.MkdirAll(dir, 0o755)
	for f, n := range files {
		tbig(t, filepath.Join(dir, f), n)
	}
	return classify(dir, false, gatherFacts(dir))
}

func TestOrphans_SaveMarkers(t *testing.T) { // CV-ORPH-8 AC-T, AC1, AC3
	for _, tc := range []struct {
		name  string
		files map[string]int
		want  string
	}{
		{"unreal SaveGames slot", map[string]int{`Saved\SaveGames\slot1.sav`: 1}, clsUserdata},
		{"Saves folder", map[string]int{`Saves\a.dat`: 1}, clsUserdata},
		{"Save folder", map[string]int{`Save\a.dat`: 1}, clsUserdata},
		{"rpgsave file", map[string]int{`file1.rpgsave`: 1}, clsUserdata},
		{"ess file", map[string]int{`x.ess`: 1}, clsUserdata},
		{"skse file", map[string]int{`x.skse`: 1}, clsUserdata},
		{"save ext at depth 3", map[string]int{`a\b\x.sav`: 1}, clsUserdata},
		{"save ext at depth 4 is an unknown type (CV-ORPH-9)", map[string]int{`a\b\c\x.sav`: 1, `settings.json`: 1}, clsUserdata},
		{"Profiles with profile file", map[string]int{`Profiles\player.profile`: 1}, clsUserdata},
		{"Profiles with unrelated file", map[string]int{`Profiles\readme.json`: 1, `settings.json`: 1}, clsConfig},
		{"wallet.dat", map[string]int{`wallet.dat`: 1}, clsUserdata},
		{"kdbx", map[string]int{`vault.kdbx`: 1}, clsUserdata},
		{"big sqlite", map[string]int{`data.sqlite`: 70 << 10}, clsUserdata},
		{"big db", map[string]int{`data.db`: 70 << 10}, clsUserdata},
		{"small sqlite", map[string]int{`data.sqlite`: 10 << 10, `settings.json`: 1}, clsConfig},
		{"big cookies.sqlite", map[string]int{`cookies.sqlite`: 70 << 10, `settings.json`: 1}, clsConfig},
		{"big cache.db", map[string]int{`cache.db`: 70 << 10, `settings.json`: 1}, clsConfig},
		{"big sentry.db", map[string]int{`sentry.db`: 70 << 10, `settings.json`: 1}, clsConfig},
		{"big sqlite in Cache dir", map[string]int{`Cache\data.sqlite`: 70 << 10, `settings.json`: 1}, clsConfig},
		{"big db in Logs dir", map[string]int{`Logs\data.db`: 70 << 10, `settings.json`: 1}, clsConfig},
		{"only cache and logs", map[string]int{`Cache\a.bin`: 1, `Logs\a.log`: 1}, clsCache},
	} {
		if got := classOf(t, "App", tc.files); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
}

func TestOrphans_SaveMarkersLinkNotFollowed(t *testing.T) { // CV-ORPH-8: no link traversal
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "elsewhere", "Saves", "x.sav"))
	app := tmkdir(t, root, "App")
	ttouch(t, filepath.Join(app, "Cache", "a.bin"))
	if out, err := exec_mklink(filepath.Join(app, "Link"), filepath.Join(root, "elsewhere")); err != nil {
		t.Skip("mklink failed:", out)
	}
	if f := gatherFacts(app); f.HasMarker {
		t.Error("marker found through a junction")
	}
}

func TestOrphans_LocalLow(t *testing.T) { // CV-ORPH-8 AC2, AC4
	setup := func(t *testing.T) (local, roaming string, rec *[]string) {
		_, local, roaming, rec = cleanSetup(t)
		low := filepath.Join(filepath.Dir(local), "LocalLow")
		ttouch(t, filepath.Join(low, "Studio", "Game", "prefs.dat"))
		ttouch(t, filepath.Join(low, "Studio", "LogGame", "Player.log"))
		ttouch(t, filepath.Join(low, "Studio", "LogGame", "Crashes", "c.dmp"))
		tage(low)
		return
	}
	t.Run("player data is userdata, log-only is cache", func(t *testing.T) {
		local, roaming, _ := setup(t)
		out, err := runClean(t, local, roaming)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{`Game`, `LogGame`} {
			if !strings.Contains(out, w) {
				t.Fatalf("missing %s\n%s", w, out)
			}
		}
		if !strings.Contains(out, "userdata") || !strings.Contains(out, "cache") {
			t.Error(out)
		}
	})
	t.Run("clean skips userdata, recycles log-only", func(t *testing.T) {
		local, roaming, rec := setup(t)
		if _, err := runClean(t, local, roaming, "--clean", "--yes"); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(*rec, "|")
		if !strings.Contains(got, "LogGame") || strings.Contains(got, `Studio\Game`) {
			t.Errorf("rec=%v", *rec)
		}
	})
	t.Run("include-userdata recycles player data", func(t *testing.T) {
		local, roaming, rec := setup(t)
		if _, err := runClean(t, local, roaming, "--clean", "--yes", "--include-userdata"); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(*rec, "|"); !strings.Contains(got, `Studio\Game`) || !strings.Contains(got, "LogGame") {
			t.Errorf("rec=%v", *rec)
		}
	})
	t.Run("no LocalLow folder is fine", func(t *testing.T) {
		_, local, roaming, _ := cleanSetup(t)
		if _, err := runClean(t, local, roaming); err != nil {
			t.Fatal(err)
		}
	})
}

func TestOrphans_SaveMarkersCleanGating(t *testing.T) { // CV-ORPH-8 AC1, AC3, AC4
	for _, f := range []string{`CoolGame\Saved\SaveGames\slot1.sav`, `Vault\vault.kdbx`, `Coin\wallet.dat`} {
		app := strings.Split(f, `\`)[0]
		t.Run(f, func(t *testing.T) {
			_, local, roaming, rec := cleanSetup(t)
			ttouch(t, filepath.Join(local, f))
			tage(filepath.Join(local, app))
			if _, err := runClean(t, local, roaming, "--clean", "--yes"); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(*rec, "|"), `\Local\`+app) {
				t.Errorf("recycled without flag: %v", *rec)
			}
			*rec = nil
			if _, err := runClean(t, local, roaming, "--clean", "--yes", "--include-userdata"); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(*rec, "|"), `\Local\`+app) {
				t.Errorf("not recycled with flag: %v", *rec)
			}
		})
	}
}
