//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pathCase builds old cache folders under fake Local/Roaming roots, a fake PATH with the given exes,
// and returns the orphans report. No real PATH, registry or user folder is touched.
func pathCase(t *testing.T, exes []string, dirs []string, pathFn func(bin string) string) string {
	t.Helper()
	root := t.TempDir()
	local, roaming, bin := filepath.Join(root, "Local"), filepath.Join(root, "Roaming"), filepath.Join(root, "bin")
	for _, e := range exes {
		ttouch(t, filepath.Join(bin, e))
	}
	old := time.Now().Add(-400 * 24 * time.Hour)
	for _, d := range dirs { // "L:name" local, "R:name" roaming
		base := local
		if d[0] == 'R' {
			base = roaming
		}
		f := filepath.Join(base, d[2:], "Cache", "a.bin")
		ttouch(t, f)
		for _, p := range []string{f, filepath.Dir(f), filepath.Dir(filepath.Dir(f))} {
			os.Chtimes(p, old, old)
		}
	}
	oldI, oldO := installedAppsFn, offDriveAppsFn
	t.Cleanup(func() { installedAppsFn, offDriveAppsFn = oldI, oldO })
	installedAppsFn = func() []appInfo { return nil }
	offDriveAppsFn = func() []appInfo { return nil }
	t.Setenv("PATH", pathFn(bin))
	var buf bytes.Buffer
	if err := orphansCmd([]string{"--min", "bad"}, &buf, local, roaming); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func justBin(bin string) string { return bin }

func TestOrphans_PathOwnerUv(t *testing.T) {
	dirs := []string{"L:uv", "R:uv", "L:ZzLeftover"}
	out := pathCase(t, []string{"uv.exe"}, dirs, justBin)
	if strings.Contains(out, `Local\uv`) || strings.Contains(out, `Roaming\uv`) {
		t.Errorf("uv folders listed although uv.exe is on PATH:\n%s", out)
	}
	if !strings.Contains(out, "ZzLeftover") {
		t.Errorf("unrelated folder must still be listed:\n%s", out)
	}
	// negative: without uv.exe on PATH the same folders are listed
	out = pathCase(t, []string{"other.exe"}, dirs, justBin)
	if !strings.Contains(out, `Local\uv`) || !strings.Contains(out, `Roaming\uv`) {
		t.Errorf("uv folders must be listed without uv.exe:\n%s", out)
	}
}

func TestOrphans_PathOwnerNode(t *testing.T) {
	dirs := []string{"L:npm-cache", "R:npm", "L:ZzLeftover"}
	for _, exe := range []string{"node.exe", "npm.cmd"} {
		out := pathCase(t, []string{exe}, dirs, justBin)
		if strings.Contains(out, "npm-cache") || strings.Contains(out, `Roaming\npm`) {
			t.Errorf("%s: npm folders listed:\n%s", exe, out)
		}
	}
	out := pathCase(t, []string{"other.exe"}, dirs, justBin)
	if !strings.Contains(out, "npm-cache") || !strings.Contains(out, `Roaming\npm`) {
		t.Errorf("npm folders must be listed without node on PATH:\n%s", out)
	}
}

func TestOrphans_PathOwnerShortNamesExact(t *testing.T) {
	dirs := []string{"L:Google", "L:foobar", "L:foo", "L:go-build", "L:ZzLeftover"}
	out := pathCase(t, []string{"foo.exe", "go.exe"}, dirs, justBin)
	for _, want := range []string{"Google", "foobar", "ZzLeftover"} {
		if !strings.Contains(out, want) {
			t.Errorf("%s must not be claimed by foo.exe or go.exe:\n%s", want, out)
		}
	}
	if strings.Contains(out, `Local\foo `) || strings.Contains(out, `Local\foo\n`) || strings.Contains(out, "go-build") {
		t.Errorf("exact tool folders foo and go-build must be owned:\n%s", out)
	}
}

func TestOrphans_PathOwnerBadSegments(t *testing.T) {
	dirs := []string{"L:uv", "L:ZzLeftover"}
	out := pathCase(t, []string{"uv.exe"}, dirs, func(bin string) string {
		l := []string{``, `E:\bin`, `Z:\nope\sub`, bin, strings.ToUpper(bin), `\\no-such-host\share`, ``, `"C:\bad`}
		return strings.Join(l, string(os.PathListSeparator))
	})
	if strings.Contains(out, `Local\uv`) || !strings.Contains(out, "ZzLeftover") {
		t.Errorf("bad segments must be skipped and good ones kept:\n%s", out)
	}
}

func TestOrphans_PathOwnerSkipsWindowsDir(t *testing.T) {
	win := t.TempDir()
	ttouch(t, filepath.Join(win, "System32", "uv.exe"))
	clSetenv(t, "WINDIR", win)
	t.Setenv("PATH", filepath.Join(win, "System32"))
	if m := pathOwners(); len(m) != 0 {
		t.Errorf("Windows folders must be skipped, got %v", m)
	}
	t.Setenv("PATH", "")
	if m := pathOwners(); len(m) != 0 {
		t.Errorf("empty PATH gives no owners, got %v", m)
	}
}

func TestOrphans_PathOwnerFolderNames(t *testing.T) {
	root := t.TempDir()
	shims := filepath.Join(root, "scoop", "shims")
	cargo := filepath.Join(root, ".cargo", "bin")
	ttouch(t, filepath.Join(shims, "x.exe"))
	ttouch(t, filepath.Join(cargo, "cargo.exe"))
	t.Setenv("PATH", shims+string(os.PathListSeparator)+cargo)
	m := pathOwners()
	for _, k := range []string{"scoop", "cargo", "rustup"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing owner %q in %v", k, m)
		}
	}
	if _, ok := m["google"]; ok {
		t.Error("unexpected owner google")
	}
}
