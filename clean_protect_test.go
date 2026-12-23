//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// CV-CLEAN-23. Every folder variable points into a fixture: no test here can reach a real folder.

// protectEnv makes a fake profile with one file in each protected folder and returns the fixture root.
func protectEnv(t *testing.T) (root, prof string) {
	t.Helper()
	old := clOwnerExesFn
	clOwnerExesFn = func(string) []string { return nil }
	t.Cleanup(func() { clOwnerExesFn = old })
	root = t.TempDir()
	prof = filepath.Join(root, "Users", "me")
	for k, v := range map[string]string{
		"USERPROFILE": prof, "LOCALAPPDATA": filepath.Join(prof, `AppData\Local`), "APPDATA": filepath.Join(prof, `AppData\Roaming`),
		"PUBLIC": filepath.Join(root, `Users\Public`), "ProgramData": filepath.Join(root, "ProgramData"), "WINDIR": filepath.Join(root, "Windows"),
		"TEMP": filepath.Join(prof, `AppData\Local\Temp`), "ProgramFiles": filepath.Join(root, "Program Files"),
		"ProgramFiles(x86)": filepath.Join(root, "Program Files (x86)"), "ProgramW6432": filepath.Join(root, "Program Files"),
		"CLEANVIBE_HOME": filepath.Join(root, "cvhome"),
	} {
		clSetenv(t, k, v)
	}
	for _, d := range []string{`Documents`, `Desktop`, `Downloads`, `.ssh`, `AppData\Local`, `AppData\Roaming`, `..\..\ProgramData`, `..\Public`} {
		clWrite(t, filepath.Join(prof, d, "sub.dir", "deep.txt"), "12345")
		clWrite(t, filepath.Join(prof, d, "top.txt"), "123")
	}
	return root, prof
}

// protectFiles lists all files below root.
func protectFiles(t *testing.T, root string) (fs []string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			fs = append(fs, strings.TrimPrefix(p, root))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func protectClean(t *testing.T, r clRule) string {
	t.Helper()
	r.ID, r.Name = "user", "User rule"
	var b bytes.Buffer
	if err := clCleanWith(&b, clFlagSet{yes: true, all: true}, []clRule{r}, clEnv{}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// protectCheck runs "rules --check" on one rule.
func protectCheck(t *testing.T, r clRule) (string, error) {
	t.Helper()
	r.ID, r.Name = "user", "User rule"
	js, err := json.Marshal([]clRule{r})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	err = rulesWith(&b, []string{"--check", writeRules(t, string(js))}, "")
	return b.String(), err
}

// protectRefused: the rule deletes nothing, clean says why, and the check reports an error.
func protectRefused(t *testing.T, root string, r clRule) {
	t.Helper()
	before := protectFiles(t, root)
	out := protectClean(t, r)
	if after := protectFiles(t, root); !slices.Equal(before, after) {
		t.Errorf("deleted: %d files before, %d after", len(before), len(after))
	}
	if !strings.Contains(out, "protected") {
		t.Errorf("clean does not say protected:\n%s", out)
	}
	if out, err := protectCheck(t, r); err == nil || !strings.Contains(out, "error") || !strings.Contains(out, "protected") {
		t.Errorf("check: %v\n%s", err, out)
	}
}

func TestClean_ProtectContents(t *testing.T) { // AC1, AC2
	for _, kind := range []string{"dir", "glob", "walk"} {
		for _, p := range []string{`%USERPROFILE%\Documents\*`, `%USERPROFILE%\Desktop\*.*`, `%USERPROFILE%\Downloads\*`, `%PROGRAMDATA%\*`,
			`%APPDATA%\*`, `%LOCALAPPDATA%\*.*`, `%PUBLIC%\*`, `%USERPROFILE%\*`, `%USERPROFILE%\.ssh\*`} {
			t.Run(kind+" "+p, func(t *testing.T) {
				root, _ := protectEnv(t)
				protectRefused(t, root, clRule{Kind: kind, Paths: []string{p}})
			})
		}
	}
}

func TestClean_ProtectOtherSpellings(t *testing.T) { // AC8
	for _, p := range []string{`%USERPROFILE%\DOCUMENTS\*`, `%USERPROFILE%/documents/*`, `%USERPROFILE%\x\..\Documents\*`,
		`\\?\%USERPROFILE%\documents\*`, `%USERPROFILE%\Documents.\*`, `%USERPROFILE%\Document[s]\*`, `%USERPROFILE%\Doc*\*`,
		`%USERPROFILE%\*\*`, `%USERPROFILE%\Documents\*\*`, `%USERPROFILE%\Documents\**`, `%USERPROFILE%\Documents\?*`,
		`%CVJ%\*`, `%CVJP%\Documents\*`, `%CVSHORT%\*`} {
		t.Run(p, func(t *testing.T) {
			root, prof := protectEnv(t)
			docs := filepath.Join(prof, "Documents")
			links := t.TempDir() // outside root: WalkDir must not meet the links
			clJunction(t, filepath.Join(links, "j"), docs)
			clJunction(t, filepath.Join(links, "jp"), prof)
			t.Setenv("CVJ", filepath.Join(links, "j"))
			t.Setenv("CVJP", filepath.Join(links, "jp"))
			if strings.Contains(p, "CVSHORT") {
				t.Setenv("CVSHORT", clShort(t, docs))
			}
			protectRefused(t, root, clRule{Kind: "dir", Paths: []string{p}})
		})
	}
	t.Run("each", func(t *testing.T) {
		root, _ := protectEnv(t)
		protectRefused(t, root, clRule{Kind: "dir", Paths: []string{`%USERPROFILE%\Documents`}, Each: []string{"*"}})
	})
}

func TestClean_ProtectSSH(t *testing.T) { // AC3
	for _, p := range []string{`%USERPROFILE%\.ssh`, `%USERPROFILE%\.SSH\sub.dir`, `%USERPROFILE%\.ssh\top.txt`, `%USERPROFILE%\.ssh\*.txt`} {
		for _, kind := range []string{"dir", "glob", "walk"} {
			t.Run(kind+" "+p, func(t *testing.T) {
				root, _ := protectEnv(t)
				before := protectFiles(t, root)
				out := protectClean(t, clRule{Kind: kind, Paths: []string{p}})
				if after := protectFiles(t, root); !slices.Equal(before, after) || !strings.Contains(out, "protected") {
					t.Errorf("%d files before, %d after\n%s", len(before), len(after), out)
				}
			})
		}
	}
}

func TestClean_ProtectNamedChildAllowed(t *testing.T) { // AC4
	root, prof := protectEnv(t)
	gone := []string{`Downloads\x\a.bin`, `Downloads\b.tmp`, `AppData\Local\App1\Cache\c`, `AppData\Local\App2\Cache\d`, `Documents\work\bin\e`}
	for _, f := range append(gone, `AppData\Local\App1\data`, `Documents\work\src\f`) {
		clWrite(t, filepath.Join(prof, f), "x")
	}
	want := slices.DeleteFunc(protectFiles(t, root), func(f string) bool {
		return slices.ContainsFunc(gone, func(g string) bool { return strings.HasSuffix(f, `\`+g) })
	})
	for _, r := range []clRule{
		{Kind: "dir", Paths: []string{`%USERPROFILE%\Downloads\x`, `%LOCALAPPDATA%\*\Cache`}},
		{Kind: "glob", Paths: []string{`%USERPROFILE%\Downloads\*.tmp`}},
		{Kind: "dir", Paths: []string{`%USERPROFILE%\Documents\work\bin\*`}},
		{Kind: "glob", Paths: []string{`%USERPROFILE%\Documents\work\bin\*`}},
	} {
		if out, err := protectCheck(t, r); err != nil {
			t.Errorf("%v: %v\n%s", r.Paths, err, out)
		}
		if out := protectClean(t, r); strings.Contains(out, "protected") {
			t.Errorf("%v refused:\n%s", r.Paths, out)
		}
	}
	if got := protectFiles(t, root); !slices.Equal(got, want) {
		t.Errorf("left:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestClean_ProtectBuiltinsUnchanged(t *testing.T) { // AC5: passes on the code before CV-CLEAN-23 too
	_, prof := protectEnv(t)
	local, roam := filepath.Join(prof, `AppData\Local`), filepath.Join(prof, `AppData\Roaming`)
	mkChromium(t, filepath.Join(roam, "Foo"))
	mkChromium(t, filepath.Join(local, "Bar"))
	rules, err := clParseRules(clRulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	// One folder per path x each: a pattern becomes one name that it matches ("*" is "x1", "go-buil?" is "go-build").
	want := map[string][]string{"chromium-universal-cache": {}}
	for _, r := range rules {
		if r.Chromium {
			for _, d := range []string{filepath.Join(roam, "Foo"), filepath.Join(local, "Bar")} {
				for _, c := range []string{"Cache", "Code Cache", "GPUCache", `Crashpad\reports`} {
					want[r.ID] = append(want[r.ID], filepath.Join(d, c))
				}
			}
			continue
		}
		subs := r.Each
		if len(subs) == 0 {
			subs = []string{""}
		}
		for _, p := range r.Paths {
			x, _ := clExpand(p)
			for _, s := range subs {
				f := strings.NewReplacer("*", "x1", "?", "d", "[0-9a-f]", "0", "[0-9]", "0").Replace(filepath.Join(x, s))
				clWrite(t, filepath.Join(f, "f"), "x")
				if !slices.Contains(want[r.ID], f) { // %TEMP% is %LOCALAPPDATA%\Temp here
					want[r.ID] = append(want[r.ID], f)
				}
			}
		}
	}
	got := map[string][]string{}
	for _, it := range clScanItems(rules, false, nil) {
		got[it.ID] = append(got[it.ID], it.Paths...)
		if it.Denied != 0 || it.Files+it.Recent == 0 { // Recent: the Temp rules keep new files
			t.Errorf("%s: %+v", it.ID, it.clStats)
		}
	}
	for id, w := range want {
		g := got[id]
		slices.Sort(g)
		slices.Sort(w)
		if len(w) == 0 || !slices.Equal(g, w) {
			t.Errorf("%s:\n got %q\nwant %q", id, g, w)
		}
	}
}

func TestRules_ChromiumFieldKnown(t *testing.T) { // AC6
	if _, is := clCheckRules([]byte(`[{"id":"c","name":"C","kind":"dir","paths":["%APPDATA%\\*"],"chromium":true}]`)); len(is) != 0 {
		t.Error(issuesText(is))
	}
	var b bytes.Buffer
	if err := rulesWith(&b, []string{"--check", "rules.json"}, ""); err != nil || !strings.HasPrefix(b.String(), "ok:") {
		t.Errorf("%v\n%s", err, b.String())
	}
}

// A refused path does not hide the other rules of the user file: clean still runs them.
func TestRules_ProtectedPathKeepsUserRules(t *testing.T) {
	protectEnv(t)
	f := writeRules(t, `[{"id":"bad","name":"B","kind":"dir","paths":["%USERPROFILE%\\Documents\\*"]},`+rule("good")+`]`)
	var b bytes.Buffer
	if err := rulesWith(&b, nil, f); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); !strings.Contains(s, "protected") || !strings.Contains(s, "\ngood ") || strings.Contains(s, "is ignored until") {
		t.Error(s)
	}
}

func TestClean_TotalsReclaimedQueued(t *testing.T) { // AC7
	oldT, oldR := clTruncateFn, clRebootFn
	clTruncateFn = func(*os.Root, string) error { return nil }
	clRebootFn = func(string) error { return nil }
	t.Cleanup(func() { clTruncateFn, clRebootFn = oldT, oldR })
	root, prof := protectEnv(t)
	var rules []clRule
	for _, n := range []string{"a", "b"} {
		d := filepath.Join(prof, "work", n)
		for _, f := range []string{"x.log", "y.bin"} { // y.bin: queued only
			clWrite(t, filepath.Join(d, f), "12345")
			clLock(t, filepath.Join(d, f))
		}
		rules = append(rules, clRule{ID: n, Name: n, Kind: "dir", Paths: []string{d}, Safe: true})
	}
	var b bytes.Buffer
	if err := clCleanWith(&b, clFlagSet{yes: true, json: true, reclaim: true, onReboot: true}, rules, clEnv{Elevated: true}); err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Items  []struct{ Reclaimed, Queued int }
		Totals struct{ Reclaimed, Queued int }
	}
	if err := json.Unmarshal(b.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	sum := struct{ Reclaimed, Queued int }{}
	for _, it := range rep.Items {
		sum.Reclaimed += it.Reclaimed
		sum.Queued += it.Queued
	}
	if sum.Reclaimed != 2 || sum.Queued != 4 || rep.Totals != sum {
		t.Errorf("items %+v, totals %+v\n%s", sum, rep.Totals, strings.ReplaceAll(b.String(), root, ""))
	}
}
