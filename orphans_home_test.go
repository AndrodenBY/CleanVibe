//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func homeFixture(t *testing.T, dirs ...string) string {
	home := t.TempDir()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(home, d, "f.txt"), []byte("12345"), 0o644)
	}
	return home
}

func homeRows(rows []homeRow) map[string]homeRow {
	m := map[string]homeRow{}
	for _, r := range rows {
		m[r.Name] = r
	}
	return m
}

// AC1: owned by an app; negative: same folder without the app is unmatched.
func TestOrphans_HomeOwned(t *testing.T) {
	home := homeFixture(t, ".gradle", "Documents")
	apps := []appInfo{{Name: "Android Studio"}}
	got := homeRows(homeAudit(newOwnerIndex(apps), apps, home))
	if r := got[".gradle"]; r.Class != "owned" || r.Owner != "Android Studio" {
		t.Errorf("AC1: %+v", r)
	}
	if _, ok := got["Documents"]; ok {
		t.Error("standard folder must not be listed")
	}
	if r := homeRows(homeAudit(newOwnerIndex(nil), nil, home))[".gradle"]; r.Class != "unmatched" {
		t.Errorf("AC1 negative: %+v", r)
	}
}

// AC2: unmatched, with size.
func TestOrphans_HomeUnmatched(t *testing.T) {
	home := homeFixture(t, ".oldtool")
	r := homeRows(homeAudit(newOwnerIndex(nil), nil, home))[".oldtool"]
	if r.Class != "unmatched" || r.Size != 5 {
		t.Errorf("AC2: %+v", r)
	}
	var b bytes.Buffer
	printHomeAudit(&b, []homeRow{r})
	if !strings.Contains(b.String(), "5 B") || !strings.Contains(b.String(), "nothing was changed") {
		t.Errorf("AC2 output: %q", b.String())
	}
}

// AC3: protected never becomes owned or unmatched, even when an app name matches; nothing is deleted.
func TestOrphans_HomeProtected(t *testing.T) {
	names := []string{".ssh", ".aws", ".azure", ".kube", ".gnupg", ".config", ".git", ".github", "source", "repos"}
	home := homeFixture(t, names...)
	apps := []appInfo{{Name: "ssh"}, {Name: "Source"}}
	got := homeRows(homeAudit(newOwnerIndex(apps), apps, home))
	for _, n := range names {
		if got[n].Class != "protected" {
			t.Errorf("AC3: %s is %+v", n, got[n])
		}
		if _, err := os.Stat(filepath.Join(home, n, "f.txt")); err != nil {
			t.Errorf("%s changed: %v", n, err)
		}
	}
	if isHomeProtected(".oldtool") || isHomeProtected("gitops") {
		t.Error("AC3 negative: only listed names are protected")
	}
}

// --home takes no other flag, so it cannot combine with --clean.
func TestOrphans_HomeRejectsClean(t *testing.T) {
	var b bytes.Buffer
	for _, a := range [][]string{{"--home", "--clean"}, {"--home", "--min", "good"}} {
		if err := orphansCmd(a, &b, "", ""); err == nil {
			t.Errorf("%v must fail", a)
		}
	}
}
