//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func embeddedRules(t *testing.T) []clRule {
	t.Helper()
	rs, err := clParseRules(clRulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// CV-QA-7: was TestEmbeddedRulesValid.
func TestRules_EmbeddedRulesValid(t *testing.T) { // CV-CLEAN-2 AC1, CV-CLEAN-7 AC1
	rs := embeddedRules(t)
	byID := map[string]clRule{}
	for _, r := range rs {
		byID[r.ID] = r
	}
	for _, id := range []string{"chrome", "edge", "firefox", "thumbnails", "wer-user", "wer-system", "windows-update", "temp-user"} {
		if _, ok := byID[id]; !ok {
			t.Errorf("missing rule %s", id)
		}
	}
	el := 0
	for _, r := range rs {
		if strings.Contains(r.Name, "Electron") {
			el++
		}
	}
	if el < 6 {
		t.Errorf("only %d Electron rules", el)
	}
}

// CV-QA-7: was TestRuleSafety.
func TestRules_RuleSafety(t *testing.T) { // CV-CLEAN-7 AC2-AC5
	for _, r := range embeddedRules(t) {
		for _, p := range r.Paths {
			low := strings.ToLower(p)
			if strings.Contains(low, `%windir%`) || strings.Contains(low, `%programdata%`) {
				if !r.Admin {
					t.Errorf("%s: path %s needs admin flag", r.ID, p)
				}
			}
			for _, bad := range []string{"cookies", "history", "login data", "web data"} {
				for _, x := range append([]string{p}, r.Each...) {
					if strings.Contains(strings.ToLower(x), bad) {
						t.Errorf("%s: forbidden %q in %s", r.ID, bad, x)
					}
				}
			}
			base, ok := clExpand(p)
			if !ok {
				continue
			}
			subs := r.Each
			if len(subs) == 0 {
				subs = []string{""}
			}
			for _, s := range subs {
				full := strings.ReplaceAll(filepath.Join(base, s), "*", "x")
				if clDenied(full) {
					t.Errorf("%s: path is denied by the deny list: %s", r.ID, full)
				}
			}
		}
		for _, e := range r.Exes {
			if !strings.HasSuffix(strings.ToLower(e), ".exe") {
				t.Errorf("%s: exe %q", r.ID, e)
			}
		}
	}
}

// CV-QA-7: was TestUnitsGlobAndEach.
func TestRules_UnitsGlobAndEach(t *testing.T) { // CV-CLEAN-2 AC3
	root := t.TempDir()
	for _, p := range []string{`User Data\Default\Cache`, `User Data\Profile 1\Cache`, `User Data\Profile 2\Other`} {
		os.MkdirAll(filepath.Join(root, p), 0o755)
	}
	t.Setenv("CVR", root)
	r := clRule{Paths: []string{`%CVR%\User Data\Default`, `%CVR%\User Data\Profile *`, `%CVUNSET%\x`}, Each: []string{"Cache", "Missing"}}
	if u := clUnits(r); len(u) != 2 {
		t.Errorf("units = %v", u)
	}
}

// CV-QA-7: was TestUserRulesFileBadIsWarning.
func TestRules_UserRulesFileBadIsWarning(t *testing.T) {
	app := t.TempDir()
	clSetenv(t, "APPDATA", app)
	os.MkdirAll(filepath.Join(app, "CleanVibe"), 0o755)
	os.WriteFile(filepath.Join(app, "CleanVibe", "rules.json"), []byte(`[{"id":"q","name":"Q","kind":"bad","paths":["x"]}]`), 0o644)
	rules, warn, err := clLoadRules()
	if err != nil || warn == nil || len(rules) < 10 {
		t.Errorf("err=%v warn=%v n=%d", err, warn, len(rules))
	}
}
