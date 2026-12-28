//go:build windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows/registry"
)

// CV-APPS-17. All folders, the journal and the uninstall key are temporary.

const reportOddName = "Odd | `App` <b> \r\nx_y_z" // AC5

// reportFixture gives every part more than reportMax rows. state is all that a run must leave as it is.
func reportFixture(t *testing.T) (state func() string) {
	t.Helper()
	uninst := isolate(t)
	root := t.TempDir()
	for _, v := range []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE", "PROGRAMDATA", "WINDIR", "TEMP", "TMP"} {
		clSetenv(t, v, mkdir(t, filepath.Join(root, v)))
	}
	for _, r := range giantRules {
		if r.Env != "" {
			t.Setenv(r.Env, "")
		}
	}
	local := os.Getenv("LOCALAPPDATA")

	oi, oo, ol, og, oe, ow, ox, ok := installedAppsFn, offCFn, listServicesFn, giantSizeFn, readEntriesFn, clOwnerFn, clOwnerExesFn, uninstallKeys
	t.Cleanup(func() {
		installedAppsFn, offCFn, listServicesFn, giantSizeFn, readEntriesFn, clOwnerFn, clOwnerExesFn, uninstallKeys = oi, oo, ol, og, oe, ow, ox, ok
	})
	uninstallKeys = append(uninstallKeys[:0:0], uninstallKeys[0])
	uninstallKeys[0].root, uninstallKeys[0].path = registry.CURRENT_USER, uninst
	odd := filepath.Join(root, "apps", "tick`_dir_") // legal on NTFS
	mk(t, filepath.Join(odd, "o.exe"), 900<<10)
	reg := filepath.Join(root, "apps", "RegApp")
	mk(t, filepath.Join(reg, "r.exe"), 800<<10)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninst+`\App`, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	k.SetStringValue("DisplayName", "RegApp")
	k.SetStringValue("InstallLocation", reg)
	k.Close()
	installedAppsFn = func() []appInfo {
		return append(registryApps(defaultScope()), appInfo{Name: reportOddName, Dir: odd})
	}
	offCFn = func(string) bool { return false }
	listServicesFn = func() []svcEntry { return nil }
	clOwnerFn = func(string) (string, bool) { return "", false }
	clOwnerExesFn = func(string) []string { return nil }

	for i := 1; i <= 12; i++ { // detected caches that are orphans too, and per-user apps
		mk(t, filepath.Join(local, fmt.Sprintf("Zzqx%02d", i), "Cache", "f.bin"), i*20<<10)
		mk(t, filepath.Join(local, "Programs", fmt.Sprintf("Tool%02d", i), "a.exe"), i*20<<10)
	}
	sizes := map[string]int64{}
	for i, r := range giantRules {
		if b := giantBaseFn(r.Base); b != "" {
			sizes[mkdir(t, filepath.Join(b, r.Rel))] = int64(i+1) << 30
		}
	}
	giantSizeFn = func(p string) int64 { return sizes[p] }

	kept := rec(filepath.Join(root, "kept"), filepath.Join(root, "kept-to"), stDone, false)
	kept.KeepBackup = true
	mk(t, filepath.Join(kept.Old, "k.bin"), 10)
	recs := []*record{kept}
	for i := 1; i <= 11; i++ { // undo would repair these
		recs = append(recs, rec(filepath.Join(root, fmt.Sprintf("m%02d", i)), filepath.Join(root, "to", fmt.Sprint(i)), stCopying, true))
	}
	for i, r := range recs {
		r.ID = fmt.Sprint("r", i)
		if err := r.save(); err != nil {
			t.Fatal(err)
		}
	}
	return func() string {
		k, err := registry.OpenKey(registry.CURRENT_USER, uninst+`\App`, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		st, err := k.Stat()
		if err != nil {
			t.Fatal(err)
		}
		loc, _, _ := k.GetStringValue("InstallLocation")
		journal, _ := os.ReadFile(journalPath())
		return tree(t, root) + tree(t, filepath.Dir(journalPath())) + string(journal) + loc + st.ModTime().String()
	}
}

type reportSection struct {
	title, text string
	head        []string
	rows        [][]string
}

func reportRun(t *testing.T) ([]reportSection, error) {
	t.Helper()
	var w bytes.Buffer
	err := reportCmd(nil, &w)
	var res []reportSection
	for _, p := range strings.Split(w.String(), "\n## ")[1:] {
		s := reportSection{text: p}
		s.title, _, _ = strings.Cut(p, "\n")
		for _, l := range strings.Split(p, "\n") {
			if !strings.HasPrefix(l, "|") {
				continue
			}
			c := mdCells(l)
			if s.head == nil {
				s.head = c
			}
			if len(c) != len(s.head) || !strings.HasSuffix(l, "|") {
				t.Errorf("%s: bad row %q", s.title, l)
			}
			s.rows = append(s.rows, c)
		}
		if len(s.rows) > 0 {
			s.rows = s.rows[2:] // header and separator
		}
		res = append(res, s)
	}
	return res, err
}

// mdCells reads a table line as Markdown does: a backslash before punctuation is an escape.
func mdCells(l string) (cells []string) {
	rs := []rune(l)
	cur := ""
	for i := 0; i < len(rs); i++ {
		switch {
		case rs[i] == '\\' && i+1 < len(rs) && (unicode.IsPunct(rs[i+1]) || unicode.IsSymbol(rs[i+1])):
			i++
			cur += string(rs[i])
		case rs[i] == '|':
			cells = append(cells, strings.TrimSpace(cur))
			cur = ""
		default:
			cur += string(rs[i])
		}
	}
	return cells[1:]
}

func reportTitles(ss []reportSection) (out []string) {
	for _, s := range ss {
		out = append(out, s.title)
	}
	return
}

// AC1, AC2, AC5 and AC6 on one healthy run.
func TestShared_ReportPage(t *testing.T) {
	state := reportFixture(t)
	fakeFree(t, 5<<30)
	before := state()
	ss, err := reportRun(t)
	if err != nil {
		t.Fatal(err) // findings of doctor are no failure of the report
	}
	if state() != before { // AC6
		t.Errorf("the report changed something:\n%s\n---\n%s", before, state())
	}
	if exists(lockPath()) || lockFile != nil {
		t.Error("the report took the lock")
	}

	want := []string{"Space on C:", "Cleanable items", "Apps on C:", "Hidden giants", "Orphans", "Move health"}
	if got := reportTitles(ss); !slices.Equal(got, want) {
		t.Fatalf("parts %q, want %q", got, want)
	}
	if r := ss[0].rows; len(r) != 1 || r[0][1] != "5.0 GB" || !strings.HasSuffix(r[0][2], "B") || r[0][2] == "0 B" {
		t.Errorf("space: %q", r)
	}
	for i, cmd := range []string{"scan", "apps --on-c", "apps --on-c", "orphans", "doctor"} { // AC2
		s := ss[i+1]
		if len(s.rows) != reportMax || !strings.Contains(s.text, "All rows: `cleanvibe "+cmd+"`") || strings.Contains(s.text, "left out: 0") {
			t.Errorf("%s: %d rows\n%s", s.title, len(s.rows), s.text)
		}
	}
	if !strings.Contains(ss[4].rows[0][3], "Zzqx12") { // the largest first
		t.Errorf("orphans: %q", ss[4].rows)
	}
	for _, r := range ss[5].rows { // problems before the kept backup
		if r[0] == dgKept {
			t.Errorf("kept backup is shown before a problem: %q", ss[5].rows)
		}
	}
	// AC5: the odd name and path come back whole, on one line
	if r := ss[2].rows[0]; r[2] != strings.NewReplacer("\r", " ", "\n", " ").Replace(reportOddName) || !strings.HasSuffix(r[3], "\\tick`_dir_") {
		t.Errorf("odd app: %q", r)
	}
}

// AC3: each row of the page is a row of the single command, and the counts agree.
func TestShared_ReportEqualsCommands(t *testing.T) {
	reportFixture(t)
	ss, err := reportRun(t)
	if err != nil {
		t.Fatal(err)
	}
	rules, _, err := clLoadRules()
	if err != nil {
		t.Fatal(err)
	}
	var scan, onC, orph bytes.Buffer
	if err := errors.Join(clScanWith(&scan, clFlagSet{}, rules, clEnvNow()), appsCmd([]string{"--on-c"}, &onC),
		orphansCmd(nil, &orph, os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"))); err != nil {
		t.Fatal(err)
	}
	doc, derr := captureStdout(true, func() error { return doctor(nil) })
	if derr == nil {
		t.Error("the fixture must have doctor findings")
	}
	apps, giants, _ := strings.Cut(strings.ReplaceAll(onC.String(), "\r\n", "  "), "Hidden giants") // the odd name breaks its line in the text
	// a line of the command holds every cell of one of these columns
	for i, c := range []struct {
		out  string
		cols []int
	}{{scan.String(), []int{0, 1, 2}}, {apps, []int{0, 1, 3}}, {giants, []int{0, 1, 2, 3}}, {orph.String(), []int{0, 1, 2, 3}}, {strings.Join(doc, "\n"), []int{0, 1}}} {
		s := ss[i+1]
		if len(s.rows) == 0 {
			t.Errorf("%s: no rows", s.title)
		}
		for _, r := range s.rows {
			if !slices.ContainsFunc(strings.Split(c.out, "\n"), func(l string) bool {
				return !slices.ContainsFunc(c.cols, func(n int) bool { return !strings.Contains(l, r[n]) })
			}) {
				t.Errorf("%s: %q is not in\n%s", s.title, r, c.out)
			}
		}
	}
	for i, n := range []int{strings.Count(scan.String(), "owner:"), len(stowaways()), strings.Count(giants, os.Getenv("USERPROFILE")) + strings.Count(giants, os.Getenv("LOCALAPPDATA")) + strings.Count(giants, os.Getenv("PROGRAMDATA")),
		strings.Count(orph.String(), os.Getenv("LOCALAPPDATA")), len(doc)} {
		if want := fmt.Sprintf("left out: %d.", n-reportMax); !strings.Contains(ss[i+1].text, want) {
			t.Errorf("%s: want %q\n%s", ss[i+1].title, want, ss[i+1].text)
		}
	}
}

// AC4 and AC6: one part fails, the others are the same as before, and nothing is repaired.
func TestShared_ReportFailedPart(t *testing.T) {
	state := reportFixture(t)
	good, err := reportRun(t)
	if err != nil {
		t.Fatal(err)
	}
	journal, _ := os.ReadFile(journalPath())
	free := safefs.Opts.FreeBytes
	for _, c := range []struct {
		name string
		part int
		msg  string
		set  func()
	}{
		{"moves.json", 5, "is damaged", func() { os.WriteFile(journalPath(), []byte("{broken"), 0o644) }},
		{"corrals.json", 5, "is damaged", func() { os.WriteFile(corralsPath(), []byte("{broken"), 0o644) }},
		{"free space", 0, "no drive", func() { safefs.Opts.FreeBytes = func(string) (int64, error) { return 0, errors.New("no drive") } }},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				os.WriteFile(journalPath(), journal, 0o644)
				os.Remove(corralsPath())
				safefs.Opts.FreeBytes = free
			}()
			c.set()
			before := state()
			ss, err := reportRun(t)
			if err == nil || len(ss) != len(good) { // main turns the error into exit code 1
				t.Fatalf("err=%v, %d parts", err, len(ss))
			}
			for i, s := range ss {
				if i == c.part {
					if !strings.Contains(s.text, "**Error:**") || !strings.Contains(s.text, c.msg) || len(s.rows) > 0 {
						t.Errorf("failed part: %s", s.text)
					}
				} else if i > 0 && s.text != good[i].text || strings.Contains(s.text, "**Error:**") { // free space moves by itself
					t.Errorf("part changed:\n%s\n---\n%s", good[i].text, s.text)
				}
			}
			if state() != before || exists(lockPath()) {
				t.Error("the report changed something")
			}
		})
	}
}

// AC5
func TestShared_ReportCell(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\me`:     `C:\Users\me`,
		`C:\.cargo`:       `C:\\.cargo`,
		"a|b`c\r\nd":      "a\\|b\\`c  d",
		`x\|y`:            `x\\\|y`,
		`<Distro> _a_ ü日`: `\<Distro> \_a\_ ü日`,
	} {
		if got := mdCell(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

type reportBadWriter struct{}

func (reportBadWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// `cleanvibe report > file` on a full drive must not end with exit code 0.
func TestShared_ReportWriteError(t *testing.T) {
	reportFixture(t)
	if err := reportCmd(nil, reportBadWriter{}); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("err = %v", err)
	}
}

// The real program: dispatch, usage line and exit code. A refused argument starts no scan.
func TestCLI_Report(t *testing.T) {
	if r := runCLI(t, true, "report", "--bad"); r.code != 1 || r.out != "" || !strings.Contains(r.err, "usage: cleanvibe report") {
		t.Errorf("%+v", r)
	}
	if r := runCLI(t, true); r.code != 2 || !strings.Contains(r.out, "cleanvibe report ") {
		t.Errorf("%+v", r)
	}
}
