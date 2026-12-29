//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// CV-ORPH-10.

type orphansJSONOut struct {
	DryRun   *bool         `json:"dry_run"`
	MinLevel string        `json:"min_level"`
	Items    []orphanJSON  `json:"items"`
	Totals   *orphanTotals `json:"totals"`
	Error    string        `json:"error"`
}

// parseOrphans fails when out is not exactly one JSON object with an items list.
func parseOrphans(t *testing.T, out string) (r orphansJSONOut) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, out)
	}
	if r.Items == nil {
		t.Errorf("items is not a list: %s", out)
	}
	return
}

func orphansJSONRun(t *testing.T, local, roaming string, args ...string) (orphansJSONOut, string, error) {
	t.Helper()
	out, err := runClean(t, local, roaming, append(args, "--json")...)
	r := parseOrphans(t, out)
	if errText(err) != r.Error {
		t.Errorf("error field %q, returned error %v", r.Error, err)
	}
	return r, out, err
}

func itemNamed(t *testing.T, r orphansJSONOut, name string) orphanJSON {
	t.Helper()
	for _, i := range r.Items {
		if filepath.Base(i.Path) == name {
			return i
		}
	}
	t.Fatalf("%s is not in %+v", name, r.Items)
	return orphanJSON{}
}

// AC1: the raw keys and the values of the report, with the same facts as the text.
func TestOrphans_JSON_Report(t *testing.T) {
	root, local, roaming, _ := cleanSetup(t)
	twrite(t, filepath.Join(local, "Strong", "Cache", "b.bin"), "12345") // fresh, so no "untouched" points
	before := tree(t, root)
	r, out, err := orphansJSONRun(t, local, roaming, "--min", "bad")
	if err != nil || r.MinLevel != "bad" || r.DryRun != nil || r.Totals != nil || len(r.Items) != 5 {
		t.Fatalf("%v %s", err, out)
	}
	var raw struct{ Items []map[string]any }
	json.Unmarshal([]byte(out), &raw) // parsed above
	for _, it := range raw.Items {
		for _, k := range []string{"score", "level", "evidence", "class", "bytes", "path", "reasons"} {
			if _, ok := it[k]; !ok {
				t.Errorf("no %q in %v", k, it)
			}
		}
		if _, ok := it["result"]; ok || len(it) != 7 {
			t.Errorf("report item has other keys: %v", it)
		}
	}
	s := itemNamed(t, r, "Strong")
	if s.Class != clsCache || s.Evidence != evUnmatched || s.Bytes != dirSize(s.Path) || s.Path != filepath.Join(local, "Strong") {
		t.Errorf("%+v", s)
	}
	text, _ := runClean(t, local, roaming, "--min", "bad")
	for _, i := range r.Items {
		sum := 0
		for _, x := range i.Reasons {
			sum += x.Points
			if !strings.Contains(text, x.Text) {
				t.Errorf("reason %q is not in the text", x.Text)
			}
		}
		f := strings.Fields(lineOf(text, i.Path))
		if sum != i.Score || len(i.Reasons) == 0 || len(f) < 4 || f[1] != i.Level || f[2] != i.Evidence || f[3] != i.Class {
			t.Errorf("%+v differs from the text %v", i, f)
		}
	}
	if tree(t, root) != before {
		t.Error("the report changed something")
	}
}

// AC2
func TestOrphans_JSON_Home(t *testing.T) {
	_, local, roaming, _ := cleanSetup(t)
	installedAppsFn = func() []appInfo { return []appInfo{{Name: "Android Studio"}} }
	t.Setenv("PATH", "") // a gradle on PATH (the GitHub runner has one) also owns .gradle
	home := homeFixture(t, ".gradle", ".oldtool", ".ssh", "Documents")
	clSetenv(t, "USERPROFILE", home)
	out, err := runClean(t, local, roaming, "--home", "--json")
	parseOrphans(t, out)
	var r struct{ Items []homeJSON }
	if e := json.Unmarshal([]byte(out), &r); e != nil || err != nil || len(r.Items) != 3 {
		t.Fatalf("%v %v %s", e, err, out)
	}
	want := map[string]homeJSON{
		".gradle":  {"owned", 5, filepath.Join(home, ".gradle"), "Android Studio"},
		".oldtool": {"unmatched", 5, filepath.Join(home, ".oldtool"), ""},
		".ssh":     {"protected", 5, filepath.Join(home, ".ssh"), ""},
	}
	for _, i := range r.Items {
		if i != want[filepath.Base(i.Path)] {
			t.Errorf("%+v", i)
		}
	}
	if !strings.Contains(out, `"path":`) || !strings.Contains(out, `"bytes":5`) || !strings.Contains(out, `"class":"owned"`) {
		t.Error(out)
	}
}

// AC3
func TestOrphans_JSON_Clean(t *testing.T) {
	t.Run("dry run", func(t *testing.T) {
		root, local, roaming, rec := cleanSetup(t)
		before := tree(t, root)
		orphanKeepFn = func() []string { return []string{filepath.Join(local, "Strong")} }
		r, out, err := orphansJSONRun(t, local, roaming, "--clean")
		if err != nil || r.DryRun == nil || !*r.DryRun || r.MinLevel != "good" || len(r.Items) != 3 || r.Totals.Folders != 2 || r.Totals.Skipped != 1 {
			t.Fatalf("%v %s", err, out)
		}
		if i := itemNamed(t, r, "Strong"); i.Result != "skipped" || i.SkipReason != "keep list" || len(i.Reasons) == 0 || i.Level != "strong" {
			t.Errorf("%+v", i)
		}
		if i := itemNamed(t, r, "GoodOne"); i.Result != "would_recycle" || i.SkipReason != "" {
			t.Errorf("%+v", i)
		}
		if len(*rec) != 0 || tree(t, root) != before {
			t.Error("--json without --yes changed something")
		}
	})
	t.Run("yes", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		ttouch(t, filepath.Join(local, "GameX", "Saves", "slot1.dat"))
		tage(filepath.Join(local, "GameX"))
		clRecycleFn = func(p []string) error {
			if strings.HasSuffix(p[0], "GoodOne") {
				return errors.New("boom")
			}
			*rec = append(*rec, p...)
			return nil
		}
		r, out, err := orphansJSONRun(t, local, roaming, "--clean", "--yes")
		if err != nil || r.DryRun == nil || *r.DryRun || len(*rec) != 2 || len(r.Items) != 4 {
			t.Fatalf("%v rec=%v %s", err, *rec, out)
		}
		if i := itemNamed(t, r, "GameX"); i.Result != "skipped" || i.SkipReason != "user data, add --include-userdata" {
			t.Errorf("%+v", i)
		}
		if i := itemNamed(t, r, "GoodOne"); i.Result != "failed" || i.Error != "boom" {
			t.Errorf("%+v", i)
		}
		s := itemNamed(t, r, "Strong")
		if want := (orphanTotals{2, s.Bytes + itemNamed(t, r, "Ünï Prögramm 日本").Bytes, 1, 1}); s.Result != "recycled" || *r.Totals != want {
			t.Errorf("%+v %+v", s, *r.Totals)
		}
	})
	t.Run("bin full", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		old := recycleCapFn
		t.Cleanup(func() { recycleCapFn = old })
		recycleCapFn = func(string) (int64, int64, error) { return 0, 0, errRecycleOff }
		r, out, _ := orphansJSONRun(t, local, roaming, "--clean", "--yes")
		if i := itemNamed(t, r, "Strong"); len(*rec) != 0 || i.Result != "skipped" || !strings.Contains(i.SkipReason, "turned off") {
			t.Errorf("rec=%v %s", *rec, out)
		}
	})
}

// AC4
func TestOrphans_JSON_Empty(t *testing.T) {
	_, _, _, _ = cleanSetup(t)
	empty := t.TempDir()
	clSetenv(t, "USERPROFILE", empty)
	for _, a := range [][]string{{}, {"--home"}, {"--clean"}, {"--clean", "--yes"}} {
		if _, out, err := orphansJSONRun(t, empty, empty, a...); err != nil || !strings.Contains(out, `"items":[]`) {
			t.Errorf("%v: %v %s", a, err, out)
		}
	}
}

// AC5: every abort gives one object with the error, and nothing is recycled.
func TestOrphans_JSON_Abort(t *testing.T) {
	for _, a := range [][]string{{"--clean", "--yes"}, {"--yes"}, {"--clean", "--yes", "--bogus"}, {"--home", "--clean", "--yes"}, {"--min"}, {"--snapshot", "missing.json"}} {
		t.Run(strings.Join(a, " "), func(t *testing.T) {
			root, local, roaming, rec := cleanSetup(t)
			rootsEnv(t, `Q:\Apps`)
			old := volumeOnline
			t.Cleanup(func() { volumeOnline = old })
			volumeOnline = func(string) bool { return false }
			before := tree(t, root)
			_, textErr := runClean(t, local, roaming, a...)
			r, out, err := orphansJSONRun(t, local, roaming, a...)
			if err == nil || textErr == nil || err.Error() != textErr.Error() || len(r.Items) != 0 || len(*rec) != 0 || tree(t, root) != before {
				t.Errorf("err=%v text err=%v rec=%v %s", err, textErr, *rec, out)
			}
			if a[0] == "--clean" && (r.DryRun == nil || *r.DryRun) {
				t.Errorf("dry_run must be false: %s", out)
			}
			if jsonOrphans != nil {
				t.Error("JSON mode stays on after the command")
			}
		})
	}
}

// AC5 with the real program: warnings on stderr, one object on stdout, the same exit code as the text.
// All folders are temporary.
func TestOrphans_JSON_ExeOfflineRoot(t *testing.T) {
	m, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	drive := ""
	for c := 'Z'; c >= 'D'; c-- {
		if m&(1<<uint(c-'A')) == 0 {
			drive = string(c) + ":"
			break
		}
	}
	if drive == "" {
		t.Skip("no free drive letter")
	}
	e := newE2E(t)
	home := t.TempDir()
	e2eWrite(t, filepath.Join(home, "roots.txt"), drive+`\Apps`)
	folder := filepath.Join(e.local, "Zzqx Leftover", "Cache", "a.bin")
	e2eWrite(t, folder, "12345")
	tage(e.local)
	env := []string{"CLEANVIBE_HOME=" + home, "APPDATA=" + t.TempDir()}

	out, errOut, code := e.runSplit(env, "orphans", "--clean", "--json")
	r := parseOrphans(t, out)
	if code != 0 || r.DryRun == nil || !*r.DryRun || itemNamed(t, r, "Zzqx Leftover").Result != "would_recycle" || !strings.Contains(errOut, drive+`\Apps skipped`) {
		t.Errorf("dry run (%d): %s\n%s", code, out, errOut)
	}
	_, _, textCode := e.runSplit(env, "orphans", "--clean", "--yes")
	out, errOut, code = e.runSplit(env, "orphans", "--clean", "--yes", "--json")
	r = parseOrphans(t, out)
	if code != 1 || code != textCode || !strings.Contains(r.Error, "offline") || !strings.Contains(errOut, "offline") || len(r.Items) != 0 {
		t.Errorf("abort (%d, text %d): %s\n%s", code, textCode, out, errOut)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Error("the abort changed the folder:", err)
	}
}

// AC6: the whole text of the three modes, as it was before --json.
func TestOrphans_JSON_TextUnchanged(t *testing.T) {
	_, _, _, _ = cleanSetup(t)
	root := t.TempDir()
	local := filepath.Join(root, "Local")
	twrite(t, filepath.Join(local, "Strong", "Cache", "a.bin"), "12345")
	twrite(t, filepath.Join(local, "GameX", "Saves", "s.dat"), "123")
	tage(root)
	home := homeFixture(t, ".oldtool")
	clSetenv(t, "USERPROFILE", home)
	strong, game := filepath.Join(local, "Strong"), filepath.Join(local, "GameX")
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, " +5 strong unmatched cache           5 B  <S>\n" +
			"                                  +1 no installed app matches; +2 untouched 90 days; +2 only cache, log or temp folders\n" +
			" +3 good   unmatched userdata        3 B  <G>\n" +
			"                                  +1 no installed app matches; +2 untouched 90 days\n" +
			"2 folders at level weak or higher. Nothing was changed.\n"},
		{[]string{"--clean"}, "would recycle        5 B  <S>\n" +
			"              unmatched / cache\n" +
			"              +1 no installed app matches; +2 untouched 90 days; +2 only cache, log or temp folders\n" +
			"skipped              3 B  <G> (user data, add --include-userdata)\n" +
			"              unmatched / userdata\n" +
			"              +1 no installed app matches; +2 untouched 90 days\n" +
			"\n" +
			"would recycle 1 folders (5 B). Skipped: 1. Failed: 0.\n" +
			"Dry run, nothing changed. Add --yes to send them to the Recycle Bin.\n"},
		{[]string{"--clean", "--yes"}, "recycled             5 B  <S>\n" +
			"              unmatched / cache\n" +
			"              +1 no installed app matches; +2 untouched 90 days; +2 only cache, log or temp folders\n" +
			"skipped              3 B  <G> (user data, add --include-userdata)\n" +
			"              unmatched / userdata\n" +
			"              +1 no installed app matches; +2 untouched 90 days\n" +
			"\n" +
			"recycled 1 folders (5 B). Skipped: 1. Failed: 0.\n"},
		{[]string{"--home"}, "unmatched         5 B  .oldtool               -\n" +
			"1 folders. Report only: nothing was changed. Protected and unmatched folders are never offered for deletion.\n"},
	} {
		var w bytes.Buffer
		if err := orphansCmd(c.args, &w, local, ""); err != nil {
			t.Fatal(err)
		}
		got := strings.NewReplacer(strong, "<S>", game, "<G>").Replace(w.String())
		if got != c.want {
			t.Errorf("%v:\ngot  %q\nwant %q", c.args, got, c.want)
		}
	}
}
