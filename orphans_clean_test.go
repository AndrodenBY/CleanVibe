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
