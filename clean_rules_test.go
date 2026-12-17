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

// CV-QA-7: was TestExpand.
func TestRules_Expand(t *testing.T) { // CV-CLEAN-2 AC2
	t.Setenv("CVFOO", `C:\x`)
	t.Setenv("CVNONE", "")
	if got, ok := clExpand(`%CVFOO%\a`); !ok || got != `C:\x\a` {
		t.Errorf("%q %v", got, ok)
	}
	if _, ok := clExpand(`%CVNONE%\a`); ok {
		t.Error("unset var must drop the path")
	}
	if _, ok := clExpand(`%CVFOO\a`); ok {
		t.Error("unbalanced % must drop the path")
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
	if u := r.units(); len(u) != 2 {
		t.Errorf("units = %v", u)
	}
}

// CV-QA-7: was TestUserRulesMerge.
func TestRules_UserRulesMerge(t *testing.T) { // CV-CLEAN-2 AC4, AC5
	base, _ := clParseRules([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["x"],"safe":true}]`))
	user, err := clParseRules([]byte(`[{"id":"a","name":"A2","kind":"glob","paths":["y"]},{"id":"b","name":"B","kind":"walk","paths":["z"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	m := clMerge(base, user)
	if len(m) != 2 || m[0].Name != "A2" || m[1].ID != "b" {
		t.Errorf("%+v", m)
	}
	for _, bad := range []string{`[{"id":"a","name":"A","kind":"regex","paths":["x"]}]`, `not json`, `[{"name":"A","kind":"dir","paths":["x"]}]`,
		`[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"a","name":"A","kind":"dir","paths":["x"]}]`} {
		if _, err := clParseRules([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := clParseRules([]byte(`[{"id":"zz","name":"A","kind":"regex","paths":["x"]}]`)); err == nil || !strings.Contains(err.Error(), "zz") {
		t.Errorf("error must name the rule: %v", err)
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
