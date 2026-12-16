//go:build windows

package main

// Unit tests for CV-CLEAN-T1 (safety: deny list, whitelist, links, files).
// Subtest names: "pos/<case> => <result>" for valid input, "neg/<case> => <result>" for refusals.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func pos(t *testing.T, name string, f func(t *testing.T)) { t.Helper(); t.Run("pos/"+name, f) }
func neg(t *testing.T, name string, f func(t *testing.T)) { t.Helper(); t.Run("neg/"+name, f) }

func clShortName(p string) string {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 1024)
	n, err := windows.GetShortPathName(u, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func clRun(d, mode string, keep []string, dry bool) clStats {
	it := &clItem{Paths: []string{d}, mode: mode}
	return it.run(dry, false, keep)
}

// CV-QA-7: was TestCleanT1_DenyList.
func TestClean_T1_DenyList(t *testing.T) {
	prof, win := os.Getenv("USERPROFILE"), os.Getenv("WINDIR")
	pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
	local, roam := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	denied := []struct{ name, p string }{
		{"drive root C:\\", `C:\`}, {"drive root lower case", `c:\`}, {"drive without slash", `C:`}, {"drive with forward slash", `C:/`},
		{"other drive D:\\", `D:\`},
		{"profile root", prof}, {"profile root upper case", strings.ToUpper(prof)}, {"profile root lower case", strings.ToLower(prof)},
		{"profile root trailing slash", prof + `\`}, {"profile root trailing dot", prof + `\.`},
		{"Users folder (parent of profile)", filepath.Dir(prof)},
		{"Documents", filepath.Join(prof, "Documents")}, {"Desktop", filepath.Join(prof, "Desktop")},
		{"Downloads", filepath.Join(prof, "Downloads")}, {"Pictures", filepath.Join(prof, "Pictures")},
		{"Videos", filepath.Join(prof, "Videos")}, {"Music", filepath.Join(prof, "Music")},
		{"OneDrive", filepath.Join(prof, "OneDrive")}, {"AppData", filepath.Dir(local)},
		{"AppData\\Local", local}, {"AppData\\Roaming", roam},
		{"ProgramData", os.Getenv("ProgramData")}, {"Public", os.Getenv("PUBLIC")},
		{"Windows", win}, {"Windows lower case", strings.ToLower(win)}, {"Windows upper case", strings.ToUpper(win)},
		{"Windows trailing slash", win + `\`}, {"System32", filepath.Join(win, "System32")},
		{"System32 forward slashes", filepath.ToSlash(filepath.Join(win, "System32"))},
		{"System32 deep file", filepath.Join(win, `System32\drivers\etc\hosts`)},
		{"System32 reached through Temp\\..", filepath.Join(win, `Temp\..\System32`)},
		{"\\\\?\\ prefix on Windows", `\\?\` + win}, {"\\\\?\\ prefix lower case", `\\?\` + strings.ToLower(filepath.Join(win, "system32"))},
		{"Program Files", pf}, {"Program Files child", filepath.Join(pf, "Some App")},
		{"Program Files (x86)", pf86}, {"Program Files upper case", strings.ToUpper(pf)},
		{"relative path", `foo\bar`}, {"dot", `.`}, {"empty string", ``},
	}
	if s := clShortName(prof); s != "" && !strings.EqualFold(s, prof) {
		denied = append(denied, struct{ name, p string }{"profile root as 8.3 name", s})
	}
	if s := clShortName(pf); s != "" && !strings.EqualFold(s, pf) {
		denied = append(denied, struct{ name, p string }{"Program Files as 8.3 name", s},
			struct{ name, p string }{"Program Files child under 8.3 name", filepath.Join(s, "X")})
	}
	for _, c := range denied {
		if c.p == "" && c.name != "empty string" {
			continue // variable not set on this machine
		}
		c := c
		neg(t, c.name+" => denied", func(t *testing.T) {
			if !clDenied(c.p) {
				t.Errorf("not denied: %q", c.p)
			}
		})
	}
	tmp := t.TempDir()
	odd := filepath.Join(tmp, "sp ace ünï")
	os.MkdirAll(odd, 0o755)
	allowed := []struct{ name, p string }{
		{"Windows\\Temp", filepath.Join(win, "Temp")}, {"Windows\\TEMP file, upper case", filepath.Join(win, `TEMP\x.tmp`)},
		{"SoftwareDistribution\\Download", filepath.Join(win, `SoftwareDistribution\Download`)},
		{"Minidump", filepath.Join(win, "Minidump")}, {"Logs\\CBS", filepath.Join(win, `Logs\CBS`)},
		{"memory.dmp", filepath.Join(win, "memory.dmp")}, {"LiveKernelReports", filepath.Join(win, "LiveKernelReports")},
		{"AppData\\Local\\Temp", filepath.Join(local, "Temp")}, {"AppData\\Local\\TEMP upper case", filepath.Join(local, "TEMP")},
		{"Roaming\\Code\\Cache", filepath.Join(roam, `Code\Cache`)},
		{"child of Downloads (only the folder itself is protected)", filepath.Join(prof, `Downloads\x`)},
		{"t.TempDir()", tmp}, {"path with spaces and unicode", odd}, {"\\\\?\\ prefix on an allowed path", `\\?\` + odd},
		{"allowed path with forward slashes", filepath.ToSlash(odd)},
	}
	for _, c := range allowed {
		c := c
		pos(t, c.name+" => not denied", func(t *testing.T) {
			if clDenied(c.p) {
				t.Errorf("denied: %q", c.p)
			}
		})
	}
}

// CV-QA-7: was TestCleanT1_DenyStopsDelete.
func TestClean_T1_DenyStopsDelete(t *testing.T) {
	// Dry runs only: the deny list must refuse before anything is counted.
	for _, p := range []string{`C:\`, os.Getenv("USERPROFILE"), os.Getenv("WINDIR"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		p := p
		neg(t, "dir rule on "+p+" => denied, 0 files", func(t *testing.T) {
			for _, mode := range []string{"dir", "walk", "glob"} {
				st := clRun(p, mode, nil, true)
				if st.Denied != 1 || st.Files != 0 || st.Size != 0 {
					t.Errorf("%s: %+v", mode, st)
				}
			}
		})
	}
}

func clKeepTree(t *testing.T) (root, d string) {
	root = t.TempDir()
	d = filepath.Join(root, "t")
	for _, f := range []string{`a.txt`, `sub\b.txt`, `keepdir\x\y.txt`, `keeper.txt`, `ünï code\f.txt`, `with space\g.txt`} {
		clWrite(t, filepath.Join(d, f), "x")
	}
	return
}

// CV-QA-7: was TestCleanT1_Whitelist.
func TestClean_T1_Whitelist(t *testing.T) {
	all := []string{`a.txt`, `sub\b.txt`, `keepdir\x\y.txt`, `keeper.txt`, `ünï code\f.txt`, `with space\g.txt`}
	cases := []struct {
		name  string
		keep  func(root string) string
		stays []string
	}{
		{"keep one file", func(r string) string { return r + `\t\sub\b.txt` }, []string{`sub\b.txt`}},
		{"keep a folder keeps its subtree", func(r string) string { return r + `\t\keepdir` }, []string{`keepdir\x\y.txt`}},
		{"match is case-insensitive", func(r string) string { return strings.ToUpper(r) + `\T\SUB\B.TXT` }, []string{`sub\b.txt`}},
		{"trailing slash on folder", func(r string) string { return r + `\t\keepdir\` }, []string{`keepdir\x\y.txt`}},
		{"forward slashes", func(r string) string { return filepath.ToSlash(r) + `/t/keepdir` }, []string{`keepdir\x\y.txt`}},
		{"unicode folder name", func(r string) string { return r + `\t\ünï code` }, []string{`ünï code\f.txt`}},
		{"folder name with space", func(r string) string { return r + `\t\with space` }, []string{`with space\g.txt`}},
		{"%VAR% in keep line", func(r string) string { return `%CVKEEP%\t\sub` }, []string{`sub\b.txt`}},
		{"comments, blank lines and trailing spaces ignored", func(r string) string { return "# note\n\n   \n" + r + `\t\sub\b.txt   ` }, []string{`sub\b.txt`}},
		{"keep the whole target", func(r string) string { return r + `\t` }, all},
	}
	for _, c := range cases {
		c := c
		pos(t, c.name+" => listed files stay, others deleted", func(t *testing.T) {
			root, d := clKeepTree(t)
			t.Setenv("CVKEEP", root)
			kf := filepath.Join(root, "keep.txt")
			os.WriteFile(kf, []byte(c.keep(root)+"\n"), 0o644)
			st := clRun(d, "dir", clLoadKeep(kf), false)
			stay := map[string]bool{}
			for _, s := range c.stays {
				stay[s] = true
			}
			for _, f := range all {
				if got := clExists(filepath.Join(d, f)); got != stay[f] {
					t.Errorf("%s: exists=%v want %v", f, got, stay[f])
				}
			}
			if st.Kept < 1 {
				t.Errorf("Kept=%d", st.Kept)
			}
		})
	}
	negs := []struct {
		name string
		keep func(root string) string
	}{
		{"name that only shares a prefix (keep 'kee' vs keeper.txt, keepdir)", func(r string) string { return r + `\t\kee` }},
		{"keep line for a path that does not exist", func(r string) string { return r + `\t\nothing\here` }},
		{"keep line for a sibling folder", func(r string) string { return r + `\other` }},
		{"keep line with an unset variable is dropped", func(r string) string { return `%CVUNSET_X%\t` }},
		{"empty keep file", func(r string) string { return "" }},
	}
	for _, c := range negs {
		c := c
		neg(t, c.name+" => nothing kept, all deleted", func(t *testing.T) {
			root, d := clKeepTree(t)
			kf := filepath.Join(root, "keep.txt")
			os.WriteFile(kf, []byte(c.keep(root)), 0o644)
			st := clRun(d, "dir", clLoadKeep(kf), false)
			for _, f := range all {
				if clExists(filepath.Join(d, f)) {
					t.Errorf("%s was not deleted", f)
				}
			}
			if st.Kept != 0 {
				t.Errorf("Kept=%d", st.Kept)
			}
		})
	}
	neg(t, "keep file does not exist => no whitelist, all deleted", func(t *testing.T) {
		root, d := clKeepTree(t)
		if k := clLoadKeep(filepath.Join(root, "missing.txt")); k != nil {
			t.Fatalf("keep=%v", k)
		}
		clRun(d, "dir", nil, false)
		if clExists(filepath.Join(d, "a.txt")) {
			t.Error("a.txt not deleted")
		}
	})
	pos(t, "keep entry written as 8.3 short name still protects the long name", func(t *testing.T) {
		root, d := clKeepTree(t)
		short := clShortName(filepath.Join(d, "keepdir"))
		if short == "" || strings.EqualFold(short, filepath.Join(d, "keepdir")) {
			t.Skip("8.3 names are disabled on this volume")
		}
		clRun(d, "dir", []string{short}, false)
		if !clExists(filepath.Join(d, `keepdir\x\y.txt`)) {
			t.Error("kept folder was deleted")
		}
		_ = root
	})
}

// CV-QA-7: was TestCleanT1_Links.
func TestClean_T1_Links(t *testing.T) {
	mk := func(t *testing.T) (root, target string) {
		root = t.TempDir()
		target = filepath.Join(root, "target")
		clWrite(t, filepath.Join(target, "keep.txt"), "x")
		clWrite(t, filepath.Join(target, "deep", "keep2.txt"), "x")
		return
	}
	intact := func(t *testing.T, target string) {
		t.Helper()
		if !clExists(filepath.Join(target, "keep.txt")) || !clExists(filepath.Join(target, `deep\keep2.txt`)) {
			t.Fatal("junction target content was deleted")
		}
	}
	pos(t, "junction as child => link removed, target intact", func(t *testing.T) {
		root, target := mk(t)
		clWrite(t, filepath.Join(root, "d", "a.txt"), "x")
		clJunction(t, filepath.Join(root, "d", "jn"), target)
		st := clRun(filepath.Join(root, "d"), "dir", nil, false)
		intact(t, target)
		if clExists(filepath.Join(root, "d", "jn")) || clExists(filepath.Join(root, "d", "a.txt")) || st.Links != 1 || st.Files != 1 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "junction nested 3 levels deep => link removed, target intact", func(t *testing.T) {
		root, target := mk(t)
		os.MkdirAll(filepath.Join(root, "d", "a", "b"), 0o755)
		clJunction(t, filepath.Join(root, "d", "a", "b", "jn"), target)
		st := clRun(filepath.Join(root, "d"), "dir", nil, false)
		intact(t, target)
		if clExists(filepath.Join(root, "d", "a")) || st.Links != 1 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "dangling junction (target deleted) as child => link removed", func(t *testing.T) {
		root, target := mk(t)
		os.MkdirAll(filepath.Join(root, "d"), 0o755)
		clJunction(t, filepath.Join(root, "d", "jn"), target)
		os.RemoveAll(target)
		st := clRun(filepath.Join(root, "d"), "dir", nil, false)
		if clExists(filepath.Join(root, "d", "jn")) || st.Links != 1 || st.Errors != 0 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "glob rule match that is a junction => link removed, target intact", func(t *testing.T) {
		root, target := mk(t)
		j := filepath.Join(root, "jn")
		clJunction(t, j, target)
		it := &clItem{Paths: []string{j}, mode: "glob"}
		st := it.run(false, false, nil)
		intact(t, target)
		if clExists(j) || st.Links != 1 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "dir symlink as child => link removed, target intact", func(t *testing.T) {
		root, target := mk(t)
		os.MkdirAll(filepath.Join(root, "d"), 0o755)
		if err := os.Symlink(target, filepath.Join(root, "d", "sl")); err != nil {
			t.Skip("symlink needs developer mode or admin: ", err)
		}
		st := clRun(filepath.Join(root, "d"), "dir", nil, false)
		intact(t, target)
		if clExists(filepath.Join(root, "d", "sl")) || st.Links != 1 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "file symlink as child => link removed, target file intact", func(t *testing.T) {
		root, target := mk(t)
		os.MkdirAll(filepath.Join(root, "d"), 0o755)
		if err := os.Symlink(filepath.Join(target, "keep.txt"), filepath.Join(root, "d", "fl")); err != nil {
			t.Skip("symlink needs developer mode or admin: ", err)
		}
		clRun(filepath.Join(root, "d"), "dir", nil, false)
		intact(t, target)
		if clExists(filepath.Join(root, "d", "fl")) {
			t.Error("file symlink not removed")
		}
	})
	for _, mode := range []string{"dir", "walk"} {
		mode := mode
		neg(t, mode+" rule whose root is a junction => skipped, nothing touched", func(t *testing.T) {
			root, target := mk(t)
			j := filepath.Join(root, "jn")
			clJunction(t, j, target)
			it := &clItem{Paths: []string{j}, mode: mode}
			st := it.run(false, false, nil)
			intact(t, target)
			if !clExists(j) || it.Skip != "link" || st.Links != 1 || st.Files != 0 {
				t.Errorf("skip=%q %+v", it.Skip, st)
			}
		})
	}
	neg(t, "dir rule whose root is a dir symlink => skipped, nothing touched", func(t *testing.T) {
		root, target := mk(t)
		sl := filepath.Join(root, "sl")
		if err := os.Symlink(target, sl); err != nil {
			t.Skip("symlink needs developer mode or admin: ", err)
		}
		it := &clItem{Paths: []string{sl}, mode: "dir"}
		it.run(false, false, nil)
		intact(t, target)
		if it.Skip != "link" || !clExists(sl) {
			t.Errorf("skip=%q", it.Skip)
		}
	})
	neg(t, "dry run with junction child => nothing removed", func(t *testing.T) {
		root, target := mk(t)
		clWrite(t, filepath.Join(root, "d", "a.txt"), "x")
		clJunction(t, filepath.Join(root, "d", "jn"), target)
		st := clRun(filepath.Join(root, "d"), "dir", nil, true)
		intact(t, target)
		if !clExists(filepath.Join(root, "d", "jn")) || !clExists(filepath.Join(root, "d", "a.txt")) || st.Links != 1 {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "scan size does not count junction target", func(t *testing.T) {
		root, target := mk(t)
		clWrite(t, filepath.Join(root, "d", "a.txt"), "abc")
		clJunction(t, filepath.Join(root, "d", "jn"), target)
		if st := clRun(filepath.Join(root, "d"), "dir", nil, true); st.Size != 3 || st.Files != 1 {
			t.Errorf("%+v", st)
		}
	})
}

// CV-QA-7: was TestCleanT1_Files.
func TestClean_T1_Files(t *testing.T) {
	pos(t, "read-only file => deleted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "ro.txt"), "x")
		os.Chmod(filepath.Join(d, "ro.txt"), 0o444)
		if st := clRun(d, "dir", nil, false); clExists(filepath.Join(d, "ro.txt")) || st.Files != 1 || st.Errors != 0 {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "read-only file in nested folder => file and folder deleted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		f := filepath.Join(d, "a", "b", "ro.txt")
		clWrite(t, f, "x")
		os.Chmod(f, 0o444)
		clRun(d, "dir", nil, false)
		if clExists(filepath.Join(d, "a")) {
			t.Error("nested folder left")
		}
	})
	pos(t, "hidden and system file => deleted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		f := filepath.Join(d, "h.txt")
		clWrite(t, f, "x")
		u, _ := windows.UTF16PtrFromString(f)
		windows.SetFileAttributes(u, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM)
		clRun(d, "dir", nil, false)
		if clExists(f) {
			t.Error("hidden file left")
		}
	})
	pos(t, "dir rule => contents deleted, top folder stays", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "s", "f"), "x")
		clRun(d, "dir", nil, false)
		if !clExists(d) || clExists(filepath.Join(d, "s")) {
			t.Error("wrong result")
		}
	})
	pos(t, "empty folder => no files, no error, folder stays", func(t *testing.T) {
		d := t.TempDir()
		if st := clRun(d, "dir", nil, false); !reflect.DeepEqual(st, clStats{}) || !clExists(d) {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "empty sub folders are removed in dir mode", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		os.MkdirAll(filepath.Join(d, "a", "b"), 0o755)
		clRun(d, "dir", nil, false)
		if clExists(filepath.Join(d, "a")) {
			t.Error("empty folder left")
		}
	})
	pos(t, "unicode and space in names => deleted and counted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "Mï Dir ü")
		clWrite(t, filepath.Join(d, "ñame with space", "файл 文件.txt"), "12345")
		if st := clRun(d, "dir", nil, false); st.Size != 5 || st.Files != 1 || clExists(filepath.Join(d, "ñame with space")) {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "path 40 levels deep => deleted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		p := d
		for i := 0; i < 40; i++ {
			p = filepath.Join(p, "lvl")
		}
		clWrite(t, filepath.Join(p, "f"), "x")
		if st := clRun(d, "dir", nil, false); st.Files != 1 || clExists(filepath.Join(d, "lvl")) {
			t.Errorf("%+v", st)
		}
	})
	pos(t, "walk rule => files deleted, folders stay", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "s", "f"), "x")
		clRun(d, "walk", nil, false)
		if clExists(filepath.Join(d, "s", "f")) || !clExists(filepath.Join(d, "s")) {
			t.Error("wrong result")
		}
	})
	pos(t, "glob rule => matched file and matched folder tree deleted", func(t *testing.T) {
		root := t.TempDir()
		clWrite(t, filepath.Join(root, "x.dmp"), "x")
		clWrite(t, filepath.Join(root, "tree", "f"), "x")
		it := &clItem{Paths: []string{filepath.Join(root, "x.dmp"), filepath.Join(root, "tree")}, mode: "glob"}
		it.run(false, false, nil)
		if clExists(filepath.Join(root, "x.dmp")) || clExists(filepath.Join(root, "tree")) {
			t.Error("glob matches left")
		}
	})
	neg(t, "dry run => nothing deleted, sizes counted", func(t *testing.T) {
		d := filepath.Join(t.TempDir(), "d")
		clWrite(t, filepath.Join(d, "s", "f"), "1234")
		if st := clRun(d, "dir", nil, true); st.Size != 4 || st.Files != 1 || !clExists(filepath.Join(d, "s", "f")) {
			t.Errorf("%+v", st)
		}
	})
	neg(t, "root path does not exist => no error, no stats, no walk", func(t *testing.T) {
		clWalks = 0
		if st := clRun(filepath.Join(t.TempDir(), "nope"), "dir", nil, false); st.Errors != 0 || !reflect.DeepEqual(st, clStats{}) || clWalks != 0 {
			t.Errorf("%+v walks=%d", st, clWalks)
		}
	})
	for _, mode := range []string{"dir", "walk"} {
		mode := mode
		neg(t, mode+" rule whose root is a file => file untouched (CV-CLEAN-B2)", func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "afile.txt")
			clWrite(t, f, "x")
			st := clRun(f, mode, nil, false)
			if !clExists(f) || st.Files != 0 {
				t.Errorf("file deleted by %s rule: %+v", mode, st)
			}
		})
	}
	neg(t, "Program Files as dir root, dry run => denied, nothing counted", func(t *testing.T) {
		st := clRun(os.Getenv("ProgramFiles"), "dir", nil, true)
		if st.Denied != 1 {
			t.Errorf("%+v", st)
		}
	})
}
