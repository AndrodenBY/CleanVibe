//go:build windows

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// corralEnv fakes registry, MSI and version resources. products maps a lower-case file name to its ProductName.
func corralEnv(t *testing.T, ents []rawEntry, products map[string]string) {
	t.Helper()
	oe, om, ov := readEntriesFn, msiPathsFn, versionInfoFn
	t.Cleanup(func() { readEntriesFn, msiPathsFn, versionInfoFn = oe, om, ov })
	readEntriesFn = func() []rawEntry { return ents }
	msiPathsFn = func(map[string]bool) map[string][]string { return nil }
	versionInfoFn = func(p string) (string, string, error) {
		if pn, ok := products[strings.ToLower(filepath.Base(p))]; ok {
			return pn, "Co", nil
		}
		return "", "", os.ErrNotExist
	}
}

func tcreated(t *testing.T, p string, when time.Time) {
	t.Helper()
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	ft := windows.NsecToFiletime(when.UnixNano())
	if err := windows.SetFileTime(h, &ft, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func dump(t *testing.T, root, prefix string, n int, ext string, when time.Time) (names []string) {
	for i := 0; i < n; i++ {
		p := filepath.Join(root, prefix+string(rune('a'+i%26))+string(rune('a'+i/26))+ext)
		ttouch(t, p)
		tcreated(t, p, when)
		names = append(names, filepath.Base(p))
	}
	return
}

func prods(names []string, pn string, m map[string]string) {
	for _, n := range names {
		if strings.HasSuffix(n, ".exe") || strings.HasSuffix(n, ".dll") {
			m[strings.ToLower(n)] = pn
		}
	}
}

// AC1 + AC-T: bin, locales and 40 files with one ProductName give one cluster with that name and reasons.
func TestCorral_OneDumpOneCluster(t *testing.T) {
	root := t.TempDir()
	now := time.Now().Add(-time.Hour)
	m := map[string]string{}
	prods(dump(t, root, "f", 40, ".dll", now), "Obsidian", m)
	for _, d := range []string{"bin", "locales"} {
		tmkdir(t, root, d)
		tcreated(t, filepath.Join(root, d), now)
	}
	corralEnv(t, nil, m)
	cl, err := scanRoot(root)
	if err != nil || len(cl) != 1 {
		t.Fatalf("clusters %v err %v", cl, err)
	}
	c := cl[0]
	if c.Name != "Obsidian" || len(c.Items) != 42 || c.Score < 3 || !strings.Contains(strings.Join(c.Reasons, "|"), "ProductName") || !strings.Contains(strings.Join(c.Reasons, "|"), "generic folders") {
		t.Errorf("bad cluster %+v", c)
	}
}

// AC2 (negative): proper app folders only, nothing is reported. Loose single exe (portable app) too.
func TestCorral_OnlyAppFoldersReportsNothing(t *testing.T) {
	root := t.TempDir()
	for _, a := range []string{"A", "B"} {
		ttouch(t, filepath.Join(root, a, a+".exe"))
		ttouch(t, filepath.Join(root, a, "x.dll"))
		tmkdir(t, root, a, "locales")
	}
	ttouch(t, filepath.Join(root, "portable.exe"))
	corralEnv(t, nil, map[string]string{"portable.exe": "P"})
	if cl, err := scanRoot(root); err != nil || len(cl) != 0 {
		t.Errorf("got %v err %v", cl, err)
	}
	var b bytes.Buffer
	corralRootsFn = func(io.Writer) []string { return []string{root} }
	t.Cleanup(func() { corralRootsFn = corralRoots })
	if err := corralCmd([]string{"--scan"}, &b); err != nil || !strings.Contains(b.String(), "no root dump found") {
		t.Errorf("out %q err %v", b.String(), err)
	}
}

// AC3: two dumps with different ProductName are two clusters. Unversioned items join the dump created nearest in time.
func TestCorral_TwoProductsTwoClusters(t *testing.T) {
	root := t.TempDir()
	t0 := time.Now().Add(-48 * time.Hour)
	t1 := time.Now().Add(-time.Hour)
	m := map[string]string{}
	prods(dump(t, root, "a", 5, ".dll", t0), "Alpha", m)
	prods(dump(t, root, "b", 5, ".exe", t1), "Beta", m)
	p := filepath.Join(root, "beta.pak")
	ttouch(t, p)
	tcreated(t, p, t1)
	q := filepath.Join(root, "alpha.asar")
	ttouch(t, q)
	tcreated(t, q, t0)
	corralEnv(t, nil, m)
	cl, _ := scanRoot(root)
	if len(cl) != 2 {
		t.Fatalf("got %+v", cl)
	}
	got := map[string]int{}
	for _, c := range cl {
		got[c.Name] = len(c.Items)
	}
	if got["Alpha"] != 6 || got["Beta"] != 6 {
		t.Errorf("sizes %v", got)
	}
}

// AC4: missing version resource or unreadable file: items are listed as unknown, the scan completes.
func TestCorral_UnknownItemsListed(t *testing.T) {
	root := t.TempDir()
	dump(t, root, "u", 3, ".dll", time.Now())
	corralEnv(t, nil, nil) // every version query fails
	var b bytes.Buffer
	corralRootsFn = func(io.Writer) []string { return []string{root, filepath.Join(root, "missing")} }
	t.Cleanup(func() { corralRootsFn = corralRoots })
	if err := corralCmd([]string{"--scan"}, &b); err != nil {
		t.Fatal(err)
	}
	if o := b.String(); !strings.Contains(o, "(unknown): 3 item(s)") || !strings.Contains(o, "missing skipped") {
		t.Errorf("out %q", o)
	}
}

// AC4: the real version API reads a system exe and fails on a file without a version resource.
func TestCorral_RealVersionInfo(t *testing.T) {
	if pn, _, err := fileVersionInfo(filepath.Join(os.Getenv("WINDIR"), "System32", "cmd.exe")); err != nil || pn == "" {
		t.Errorf("cmd.exe: %q %v", pn, err)
	}
	f := filepath.Join(t.TempDir(), "x.exe")
	ttouch(t, f)
	if pn, _, err := fileVersionInfo(f); err == nil || pn != "" {
		t.Errorf("plain file: %q %v", pn, err)
	}
	if _, _, err := fileVersionInfo(f + ".nope"); err == nil {
		t.Error("missing file must fail")
	}
}

// AC5: the scan creates, changes and removes nothing under the root.
func TestCorral_ScanChangesNothing(t *testing.T) {
	root := t.TempDir()
	m := map[string]string{}
	prods(dump(t, root, "f", 5, ".dll", time.Now()), "Obsidian", m)
	tmkdir(t, root, "bin")
	ttouch(t, filepath.Join(root, "S", "S.exe"))
	snap := func() (s []string) {
		filepath.Walk(root, func(p string, fi os.FileInfo, _ error) error {
			s = append(s, p+"|"+fi.ModTime().String()+"|"+string(rune(fi.Size())))
			return nil
		})
		return
	}
	before := snap()
	corralEnv(t, nil, m)
	for i := 0; i < 2; i++ {
		scanRoot(root)
	}
	if a := snap(); strings.Join(a, "\n") != strings.Join(before, "\n") {
		t.Errorf("tree changed:\n%v\n%v", before, a)
	}
}

// AC6: a subfolder with a registry hit, a unins*.exe or a self-named exe is never clustered; a plain generic folder is.
func TestCorral_SiblingImmunity(t *testing.T) {
	root := t.TempDir()
	reg := tmkdir(t, root, "bin") // generic name, but registered below
	ttouch(t, filepath.Join(reg, "tool.dll"))
	un := tmkdir(t, root, "lib")
	ttouch(t, filepath.Join(un, "unins000.exe"))
	self := tmkdir(t, root, "plugins")
	ttouch(t, filepath.Join(self, "plugins.exe"))
	plain := tmkdir(t, root, "locales")
	m := map[string]string{}
	now := time.Now()
	prods(dump(t, root, "f", 3, ".dll", now), "Spill", m)
	corralEnv(t, []rawEntry{{Name: "BinApp", InstallLocation: reg}}, m)
	cl, _ := scanRoot(root)
	if len(cl) != 1 {
		t.Fatalf("got %+v", cl)
	}
	var names []string
	for _, it := range cl[0].Items {
		names = append(names, it.Name)
	}
	j := strings.Join(names, ",")
	for _, bad := range []string{`bin\`, `lib\`, `plugins\`} {
		if strings.Contains(j, bad) {
			t.Errorf("%s clustered: %s", bad, j)
		}
	}
	if !strings.Contains(j, `locales\`) {
		t.Errorf("plain generic folder %s missing: %s", plain, j)
	}
}

// msys64 case: a root that is one app's own install folder (registry InstallLocation or uninstaller == root)
// is not a spill, even with launcher exes, uninstall.exe and one creation burst.
func TestCorral_OwnInstallRootIsNotSpill(t *testing.T) {
	for _, e := range []rawEntry{
		{Name: "MSYS2", InstallLocation: "ROOT"},
		{Name: "MSYS2", UninstallString: `"ROOT\uninstall.exe"`},
	} {
		root := t.TempDir()
		m := map[string]string{}
		now := time.Now().Add(-time.Hour)
		for _, n := range []string{"msys2", "mingw64", "ucrt64", "clang64", "uninstall"} {
			p := filepath.Join(root, n+".exe")
			ttouch(t, p)
			tcreated(t, p, now)
			m[n+".exe"] = "MSYS2"
		}
		e.InstallLocation = strings.ReplaceAll(e.InstallLocation, "ROOT", root)
		e.UninstallString = strings.ReplaceAll(e.UninstallString, "ROOT", root)
		corralEnv(t, []rawEntry{e}, m)
		if cl, err := scanRoot(root); err != nil || len(cl) != 0 {
			t.Errorf("%+v: got %+v err %v", e, cl, err)
		}
		// Same files, no registry entry for the root: they are a dump.
		corralEnv(t, nil, m)
		if cl, _ := scanRoot(root); len(cl) != 1 {
			t.Errorf("without entry: got %+v", cl)
		}
	}
}

// MSI signal: component paths in the root name the cluster, beating ProductName.
func TestCorral_MsiPathsNameCluster(t *testing.T) {
	root := t.TempDir()
	names := dump(t, root, "f", 4, ".dll", time.Now())
	corralEnv(t, []rawEntry{{Key: "{11111111-1111-1111-1111-111111111111}", Name: "MsiApp", MSI: true}}, map[string]string{"fa.dll": "Other"})
	msiPathsFn = func(map[string]bool) map[string][]string {
		var p []string
		for _, n := range names {
			p = append(p, filepath.Join(root, n))
		}
		return map[string][]string{"{11111111-1111-1111-1111-111111111111}": p}
	}
	cl, _ := scanRoot(root)
	if len(cl) != 1 || cl[0].Name != "MsiApp" {
		t.Errorf("got %+v", cl)
	}
}

func TestCorral_NeedsScanFlag(t *testing.T) {
	if err := corralCmd(nil, &bytes.Buffer{}); err == nil {
		t.Error("no flag must fail")
	}
	if err := corralCmd([]string{"--yes"}, &bytes.Buffer{}); err == nil {
		t.Error("--yes does not exist yet")
	}
}

// CV-CORRAL-4 AC1: a container root claimed by one entry (InstallLocation = root) is scanned when a
// subfolder is an app of its own. The entry names the loose items, the app folder stays out.
func TestCorral_OwnedContainerRootReportsSpill(t *testing.T) {
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "Blender", "blender.exe"))
	ttouch(t, filepath.Join(root, "app.exe"))
	ttouch(t, filepath.Join(root, "unins000.exe"))
	tmkdir(t, root, "locales")
	corralEnv(t, []rawEntry{{Name: "SpilledApp", InstallLocation: root}}, nil)
	cl, err := scanRoot(root)
	if err != nil || len(cl) != 1 {
		t.Fatalf("got %+v err %v", cl, err)
	}
	var names []string
	for _, it := range cl[0].Items {
		names = append(names, it.Name)
	}
	if j := strings.Join(names, ","); cl[0].Name != "SpilledApp" || j != `app.exe,locales\,unins000.exe` {
		t.Errorf("cluster %q items %s", cl[0].Name, j)
	}
	if !strings.Contains(strings.Join(cl[0].Reasons, "|"), "registry entry SpilledApp claims the root") || cl[0].Score < 3 {
		t.Errorf("score %d reasons %v", cl[0].Score, cl[0].Reasons)
	}
	var b bytes.Buffer
	corralRootsFn = func(io.Writer) []string { return []string{root} }
	t.Cleanup(func() { corralRootsFn = corralRoots })
	if err := corralCmd([]string{"--scan"}, &b); err != nil || !strings.Contains(b.String(), "SpilledApp: 3 item(s)") {
		t.Errorf("out %q err %v", b.String(), err)
	}
}

// CV-CORRAL-4 AC2: an owned root with subfolders but none immune (msys64: usr, etc) is still skipped.
func TestCorral_OwnedRootWithoutAppFolderIsSkipped(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"msys2.exe", "mingw64.exe", "uninstall.exe"} {
		ttouch(t, filepath.Join(root, n))
	}
	ttouch(t, filepath.Join(root, "usr", "bin", "bash.exe"))
	tmkdir(t, root, "etc")
	corralEnv(t, []rawEntry{{Name: "MSYS2", InstallLocation: root}}, nil)
	if cl, err := scanRoot(root); err != nil || len(cl) != 0 {
		t.Errorf("got %+v err %v", cl, err)
	}
}
