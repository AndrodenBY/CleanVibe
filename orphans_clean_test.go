//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cleanSetup fakes the installed apps, the keep list, the busy test and the Recycle Bin.
func cleanSetup(t *testing.T) (root, local, roaming string, recycled *[]string) {
	t.Helper()
	oldI, oldK, oldB, oldR := installedAppsFn, orphanKeepFn, orphanBusyFn, clRecycleFn
	t.Cleanup(func() { installedAppsFn, orphanKeepFn, orphanBusyFn, clRecycleFn = oldI, oldK, oldB, oldR })
	installedAppsFn = func() []appInfo { return []appInfo{{Name: "Unrelated", Dir: `C:\PF\Unrelated`}} }
	orphanKeepFn = func() []string { return nil }
	orphanBusyFn = func(string) bool { return false }
	recycled = &[]string{}
	clRecycleFn = func(p []string) error { *recycled = append(*recycled, p...); return nil }
	root, local, roaming, _ = setupTree(t)
	return
}

func runClean(t *testing.T, local, roaming string, args ...string) (string, error) {
	var w bytes.Buffer
	err := orphansCmd(args, &w, local, roaming)
	return w.String(), err
}

// CV-QA-7: was TestOrphansClean.
func TestOrphans_Clean(t *testing.T) { // CV-ORPH-3
	t.Run("AC1 dry run: would recycle, nothing changes", func(t *testing.T) {
		root, local, roaming, rec := cleanSetup(t)
		before := tree(t, root)
		out, err := runClean(t, local, roaming, "--clean")
		if err != nil || !strings.Contains(out, "would recycle") || !strings.Contains(out, "Dry run") || len(*rec) != 0 || tree(t, root) != before {
			t.Errorf("%v rec=%v\n%s", err, *rec, out)
		}
	})
	t.Run("AC2+AC3+AC9 yes: only good or higher, with summary", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		out, err := runClean(t, local, roaming, "--clean", "--yes", "--min", "bad")
		got := strings.Join(*rec, "|")
		if err != nil || len(*rec) != 3 || !strings.Contains(got, "Strong") || !strings.Contains(got, "GoodOne") || !strings.Contains(got, "Ünï") {
			t.Fatalf("%v rec=%v\n%s", err, *rec, out)
		}
		for _, bad := range []string{"WeakOne", "BadOne", "Microsoft", "Packages"} {
			if strings.Contains(got, bad) || strings.Contains(out, bad) {
				t.Errorf("%s touched or listed:\n%s", bad, out)
			}
		}
		if !strings.Contains(out, "recycled 3 folders") || !strings.Contains(out, "Skipped: 0. Failed: 0.") || !strings.Contains(out, "recycled ") {
			t.Error(out)
		}
	})
	t.Run("AC3 below good given to the clean step is skipped", func(t *testing.T) {
		_, local, _, rec := cleanSetup(t)
		var w bytes.Buffer
		orphansClean(&w, []orphan{{Path: filepath.Join(local, "WeakOne"), Level: lvWeak, Class: clsCache}}, true, false)
		if len(*rec) != 0 || !strings.Contains(w.String(), "skipped") || !strings.Contains(w.String(), "below good") {
			t.Error(w.String())
		}
	})
	t.Run("AC4 deny list and keep list", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		clSetenv(t, "PUBLIC", filepath.Join(local, "GoodOne")) // a protected folder
		orphanKeepFn = func() []string { return []string{filepath.Join(local, "Strong")} }
		out, err := runClean(t, local, roaming, "--clean", "--yes")
		if err != nil || len(*rec) != 1 || !strings.Contains((*rec)[0], "Ünï") {
			t.Fatalf("%v rec=%v\n%s", err, *rec, out)
		}
		if !strings.Contains(out, "(deny list)") || !strings.Contains(out, "(keep list)") || !strings.Contains(out, "Skipped: 2") {
			t.Error(out)
		}
	})
	t.Run("AC5 in use", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		orphanBusyFn = func(p string) bool { return strings.HasSuffix(p, "Strong") }
		out, _ := runClean(t, local, roaming, "--clean", "--yes")
		if len(*rec) != 2 || !strings.Contains(out, "(in use)") {
			t.Errorf("rec=%v\n%s", *rec, out)
		}
	})
	t.Run("AC6 missing folder", func(t *testing.T) {
		_, local, _, rec := cleanSetup(t)
		var w bytes.Buffer
		res := []orphan{{Path: filepath.Join(local, "Gone"), Level: lvStrong, Class: clsCache}, {Path: filepath.Join(local, "GoodOne"), Level: lvGood, Class: clsConfig}}
		orphansClean(&w, res, true, false)
		if len(*rec) != 1 || !strings.Contains(w.String(), "(missing)") {
			t.Errorf("rec=%v\n%s", *rec, w.String())
		}
	})
	t.Run("AC7 link is not followed", func(t *testing.T) {
		_, local, _, rec := cleanSetup(t)
		target := t.TempDir()
		link := filepath.Join(local, "LinkOne")
		if out, err := exec_mklink(link, target); err != nil {
			t.Skip("cannot make a junction: ", out)
		}
		var w bytes.Buffer
		orphansClean(&w, []orphan{{Path: link, Level: lvStrong, Class: clsCache}}, true, false)
		if _, err := os.Stat(target); err != nil || len(*rec) != 0 || !strings.Contains(w.String(), "not followed") {
			t.Errorf("rec=%v\n%s", *rec, w.String())
		}
	})
	t.Run("AC8 one failure does not stop the others", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		clRecycleFn = func(p []string) error {
			if strings.HasSuffix(p[0], "GoodOne") {
				return errors.New("boom")
			}
			*rec = append(*rec, p...)
			return nil
		}
		out, err := runClean(t, local, roaming, "--clean", "--yes")
		if err != nil || len(*rec) != 2 || !strings.Contains(out, "failed") || !strings.Contains(out, "boom") || !strings.Contains(out, "Failed: 1.") {
			t.Errorf("%v rec=%v\n%s", err, *rec, out)
		}
	})
	t.Run("AC10 yes without clean is an error", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		out, err := runClean(t, local, roaming, "--yes")
		if err == nil || out != "" || len(*rec) != 0 {
			t.Errorf("%v %q", err, out)
		}
	})
	t.Run("busy default sees a running exe inside the folder", func(t *testing.T) {
		exe, _ := os.Executable()
		if !orphanFolderBusy(filepath.Dir(exe)) || orphanFolderBusy(t.TempDir()) {
			t.Error("busy test wrong")
		}
	})
}

// exec_mklink makes a junction with mklink (no admin needed).
func exec_mklink(link, target string) (string, error) {
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	return string(out), err
}

// CV-QA-7: was TestClassify.
func TestOrphans_Classify(t *testing.T) { // CV-ORPH-5 AC-T, AC1, AC2, AC4
	big := folderFacts{HasData: true, Size: 60 << 20}
	for _, tc := range []struct {
		name    string
		path    string
		roaming bool
		f       folderFacts
		want    string
	}{
		{"cache only", `C:\L\App`, false, folderFacts{OnlyCache: true}, clsCache},
		{"cache in roaming stays cache", `C:\R\App`, true, folderFacts{OnlyCache: true}, clsCache},
		{"settings file", `C:\L\App`, false, folderFacts{HasConfig: true}, clsConfig},
		{"roaming", `C:\R\App`, true, folderFacts{}, clsConfig},
		{"saves folder inside", `C:\L\App`, false, folderFacts{OnlyCache: true, HasSaves: true}, clsUserdata},
		{"folder itself named Saves", `C:\L\Saves`, false, folderFacts{OnlyCache: true}, clsUserdata},
		{"folder named Profile, roaming", `C:\R\profile`, true, folderFacts{}, clsUserdata},
		{"big database", `C:\L\App`, false, folderFacts{OnlyCache: true, HasData: big.HasData, Size: big.Size}, clsUserdata},
		{"small database is not userdata", `C:\L\App`, false, folderFacts{HasData: true, Size: 1 << 20, HasConfig: true}, clsConfig},
		{"walk truncated", `C:\L\App`, false, folderFacts{OnlyCache: true, Truncated: true}, clsUserdata},
		{"undecidable (empty facts)", `C:\L\App`, false, folderFacts{}, clsUserdata},
	} {
		if got := classify(tc.path, tc.roaming, tc.f); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
	if evidenceOf([]orphanRec{{Pts: 4, Why: whyGone + "X (uninstalled)"}}) != evMatched || evidenceOf([]orphanRec{{Pts: 1, Why: "no installed app matches"}}) != evUnmatched {
		t.Error("evidence")
	}
}

// CV-QA-7: was TestGatherFactsClassFlags.
func TestOrphans_GatherFactsClassFlags(t *testing.T) {
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "A", "Saves", "s1.dat"))
	ttouch(t, filepath.Join(root, "B", "settings.json"))
	ttouch(t, filepath.Join(root, "C", "Cache", "x.bin"))
	if f := gatherFacts(filepath.Join(root, "A")); !f.HasSaves {
		t.Error("A should have saves")
	}
	if f := gatherFacts(filepath.Join(root, "B")); f.HasSaves || !f.HasConfig {
		t.Errorf("B %+v", f)
	}
	if f := gatherFacts(filepath.Join(root, "C")); f.HasSaves || f.HasConfig || !f.OnlyCache {
		t.Errorf("C %+v", f)
	}
}

// CV-QA-7: was TestOrphansCleanUserdata.
func TestOrphans_CleanUserdata(t *testing.T) { // CV-ORPH-5
	t.Run("AC1 matched cache recycled, labels printed", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		snap := filepath.Join(t.TempDir(), "snap.json")
		if err := writeSnapshot(snap, []appInfo{{Name: "Strong", Dir: `C:\PF\Strong`}}); err != nil {
			t.Fatal(err)
		}
		out, err := runClean(t, local, roaming, "--clean", "--yes", "--snapshot", snap)
		if err != nil || !strings.Contains(strings.Join(*rec, "|"), "Strong") || !strings.Contains(out, "matched / cache") {
			t.Errorf("%v rec=%v\n%s", err, *rec, out)
		}
	})
	t.Run("AC2 saves skipped with reason; AC4 undecidable too", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		ttouch(t, filepath.Join(local, "GameX", "Saves", "slot1.dat"))
		ttouch(t, filepath.Join(local, "Mystery", "blob.bin"))
		for _, n := range []string{"GameX", "Mystery"} {
			old := time.Now().Add(-400 * 24 * time.Hour)
			filepath.WalkDir(filepath.Join(local, n), func(q string, d os.DirEntry, err error) error { os.Chtimes(q, old, old); return nil })
		}
		out, err := runClean(t, local, roaming, "--clean", "--yes")
		got := strings.Join(*rec, "|")
		if err != nil || strings.Contains(got, "GameX") || strings.Contains(got, "Mystery") || len(*rec) != 3 {
			t.Fatalf("%v rec=%v\n%s", err, *rec, out)
		}
		if !strings.Contains(out, "user data, add --include-userdata") || !strings.Contains(out, "unmatched / userdata") {
			t.Error(out)
		}
	})
	t.Run("AC3 include-userdata recycles them", func(t *testing.T) {
		_, local, roaming, rec := cleanSetup(t)
		ttouch(t, filepath.Join(local, "GameX", "Saves", "slot1.dat"))
		old := time.Now().Add(-400 * 24 * time.Hour)
		filepath.WalkDir(filepath.Join(local, "GameX"), func(q string, d os.DirEntry, err error) error { os.Chtimes(q, old, old); return nil })
		out, err := runClean(t, local, roaming, "--clean", "--yes", "--include-userdata")
		if err != nil || !strings.Contains(strings.Join(*rec, "|"), "GameX") || len(*rec) != 4 {
			t.Errorf("%v rec=%v\n%s", err, *rec, out)
		}
	})
	t.Run("empty class is treated as userdata", func(t *testing.T) {
		_, local, _, rec := cleanSetup(t)
		var w bytes.Buffer
		orphansClean(&w, []orphan{{Path: filepath.Join(local, "GoodOne"), Level: lvGood}}, true, false)
		if len(*rec) != 0 || !strings.Contains(w.String(), "user data") {
			t.Error(w.String())
		}
	})
	t.Run("include-userdata without clean is an error", func(t *testing.T) {
		_, local, roaming, _ := cleanSetup(t)
		if _, err := runClean(t, local, roaming, "--include-userdata"); err == nil {
			t.Error("want error")
		}
	})
}

// orph9Setup fakes three installed apps and writes the given files, 200 days old, under Roaming.
func orph9Setup(t *testing.T, files ...string) (local, roaming string, rec *[]string) {
	t.Helper()
	_, _, _, rec = cleanSetup(t)
	installedAppsFn = func() []appInfo {
		return []appInfo{
			{Name: "Adobe Photoshop 2025", Publisher: "Adobe", Dir: `C:\PF\Adobe\PS`},
			{Name: "Go Programming Language", Publisher: "https://go.dev", Dir: `C:\PF\Go`, Exes: []string{"go.exe"}},
			{Name: "Visual Studio Community 2022", Publisher: "Microsoft", Dir: `C:\PF\VS`},
		}
	}
	root := t.TempDir()
	local, roaming = filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	for _, f := range files {
		ttouch(t, filepath.Join(root, f))
	}
	tage(root)
	return
}

// CV-ORPH-9 AC1, AC2, AC4, AC6: the main regression test (audit O1, O2, O6), through the real command.
func TestOrphans_CleanKeepsOwnedData(t *testing.T) {
	local, roaming, rec := orph9Setup(t,
		`Roaming\Adobe\CameraRaw\Settings\my.json`, // vendor installed
		`Roaming\Adobe\Bridge\Cache\a.bin`,         // vendor installed, cache only
		`LocalLow\Adobe\Viewer\Cache\a.bin`,        // same rule under LocalLow
		`Roaming\MyWork\thesis.docx`,               // no owner, a document
		`Roaming\go\env.json`,                      // owned by a 2-character name
		`Roaming\Zombie\settings.json`,             // AC7: no owner, settings only
		`LocalLow\Unity\Caches\Cache\a.bin`,        // AC7: "unity" is only a part of "Community"
	)
	out, err := runClean(t, local, roaming, "--clean", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(*rec, "|")
	if len(*rec) != 2 || !strings.Contains(got, `Roaming\Zombie`) || !strings.Contains(got, `Unity\Caches`) {
		t.Errorf("only Zombie and Unity\\Caches may be recycled: %v\n%s", *rec, out)
	}
	if !strings.Contains(lineOf(out, "MyWork"), "user data, add --include-userdata") {
		t.Errorf("MyWork needs the user data reason:\n%s", out)
	}
	all, err := runClean(t, local, roaming, "--min", "bad")
	if err != nil || strings.Contains(all, `Roaming\go`) || strings.Count(all, "installed vendor") != 3 {
		t.Errorf("go must not be listed, three folders need the vendor record: %v\n%s", err, all)
	}
}

// CV-ORPH-9 AC3: a snapshot that shows the child's own app as uninstalled lifts the vendor penalty.
func TestOrphans_CleanVendorChildGone(t *testing.T) {
	local, roaming, rec := orph9Setup(t, `Roaming\Adobe\CameraRaw\s.json`, `Roaming\Adobe\Bridge\s.json`)
	snap := filepath.Join(t.TempDir(), "snap.json")
	if err := writeSnapshot(snap, []appInfo{{Name: "CameraRaw", Dir: `C:\PF\Adobe\CR`}}); err != nil {
		t.Fatal(err)
	}
	out, err := runClean(t, local, roaming, "--clean", "--yes", "--snapshot", snap)
	if err != nil || len(*rec) != 1 || !strings.HasSuffix((*rec)[0], `Adobe\CameraRaw`) {
		t.Errorf("%v rec=%v\n%s", err, *rec, out)
	}
}

// CV-ORPH-9 AC4, AC5: the class of a Roaming folder comes from its content.
func TestOrphans_ClassifyRoamingContent(t *testing.T) {
	for _, tc := range []struct {
		files string // separated by |
		want  string
	}{
		{`a.docx`, clsUserdata}, {`a.jpg`, clsUserdata}, {`a.xmp`, clsUserdata}, {`a.txt`, clsUserdata}, {`a.MD`, clsUserdata},
		{`noextension`, clsUserdata},
		{`settings.json|deep\er\still\x.docx`, clsUserdata},
		{`settings.json|a\b\c\notes.db`, clsUserdata}, // below the depth that isMarker reads
		{`Templates\letter.dotx`, clsUserdata},        // "temp" is only a part of the name
		{`Blog\post.md`, clsUserdata},
		{`a.json|b.INI|c.cfg|d.conf|e.xml|f.yaml|g.yml|h.toml`, clsConfig},
		{`a.json|run.log|x.tmp|c.dmp|Cache\f_0001|Logs\old.txt`, clsConfig},
		{`Cache\a.bin|GPUCache\b|Logs\c.txt`, clsCache},
	} {
		dir := filepath.Join(t.TempDir(), "App")
		for _, f := range strings.Split(tc.files, "|") {
			ttouch(t, filepath.Join(dir, f))
		}
		if got := classify(dir, true, gatherFacts(dir)); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.files, got, tc.want)
		}
	}
}

// CV-ORPH-9 AC4: a file symlink must not hide the files after it.
func TestOrphans_ClassifyFileAfterSymlink(t *testing.T) {
	dir := t.TempDir()
	twrite(t, filepath.Join(dir, "z.docx"), "12345")
	if err := os.Symlink(filepath.Join(dir, "z.docx"), filepath.Join(dir, "a.json")); err != nil {
		t.Skip("cannot make a symlink: ", err)
	}
	if f := gatherFacts(dir); f.Size != 5 || classify(dir, true, f) != clsUserdata {
		t.Errorf("%+v", f)
	}
}
