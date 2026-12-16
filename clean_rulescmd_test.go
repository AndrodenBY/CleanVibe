//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRules(t *testing.T, s string) string {
	p := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func issuesText(is []clIssue) string {
	var s []string
	for _, i := range is {
		s = append(s, i.Msg)
	}
	return strings.Join(s, "\n")
}

const okRule = `{"id":"%s","name":"N","kind":"dir","paths":["%%TEMP%%\\x"],"safe":true}`

func rule(id string) string { return strings.Replace(okRule, "%s", id, 1) }

// CV-QA-7: was TestRulesCmd.
func TestRules_Cmd(t *testing.T) { // CV-CLEAN-10
	missing := filepath.Join(t.TempDir(), "none.json")
	t.Run("AC1 list built-in and user, admin marked", func(t *testing.T) {
		p := writeRules(t, "["+rule("mine")+"]")
		var w bytes.Buffer
		if err := rulesWith(&w, nil, p); err != nil {
			t.Fatal(err)
		}
		out := w.String()
		base, _ := clParseRules(clRulesJSON)
		adminSeen := false
		for _, r := range base {
			if !strings.Contains(out, r.ID) {
				t.Errorf("built-in %s not listed", r.ID)
			}
			adminSeen = adminSeen || r.Admin
		}
		if adminSeen && !strings.Contains(out, " admin ") {
			t.Error("admin rule not marked")
		}
		if !strings.Contains(out, "mine") || !strings.Contains(out, "user ") || !strings.Contains(out, "built-in") {
			t.Error(out)
		}
	})
	t.Run("AC2 user rule replaces built-in id once", func(t *testing.T) {
		base, _ := clParseRules(clRulesJSON)
		id := base[0].ID
		var w bytes.Buffer
		rulesWith(&w, nil, writeRules(t, "["+rule(id)+"]"))
		n := 0
		for _, l := range strings.Split(w.String(), "\n") {
			if strings.HasPrefix(l, id+" ") {
				n++
				if !strings.Contains(l, "user, replaces built-in") {
					t.Error(l)
				}
			}
		}
		if n != 1 {
			t.Errorf("id listed %d times", n)
		}
	})
	t.Run("AC3 malformed user file: line, ignored, built-in still listed", func(t *testing.T) {
		p := writeRules(t, "[\n  {\"id\": \"a\",\n   \"name\" \"x\"}\n]")
		var w bytes.Buffer
		if err := rulesWith(&w, nil, p); err != nil {
			t.Fatal(err)
		}
		out := w.String()
		if !strings.Contains(out, "line 3") || !strings.Contains(out, "ignored") || !strings.Contains(out, "built-in") {
			t.Error(out)
		}
	})
	t.Run("AC4 duplicate id", func(t *testing.T) {
		_, is := clCheckRules([]byte("[" + rule("a") + "," + rule("b") + "," + rule("a") + "]"))
		if s := issuesText(is); !strings.Contains(s, `rule 3 (id "a"): duplicate id, rule 1`) {
			t.Error(s)
		}
	})
	t.Run("AC5 unknown kind", func(t *testing.T) {
		rs, is := clCheckRules([]byte(`[{"id":"k","name":"N","kind":"deep","paths":["x"]}]`))
		if s := issuesText(is); rs != nil || !strings.Contains(s, `"k"`) || !strings.Contains(s, `"deep"`) || !strings.Contains(s, "dir, glob or walk") {
			t.Error(s)
		}
	})
	t.Run("AC6 missing id, name, paths: all listed", func(t *testing.T) {
		_, is := clCheckRules([]byte(`[{"kind":"dir"},{"id":"q","kind":"dir"}]`))
		s := issuesText(is)
		for _, want := range []string{"rule 1: no id", "rule 1: no name", "rule 1: no paths", `rule 2 (id "q"): no name`, `rule 2 (id "q"): no paths`} {
			if !strings.Contains(s, want) {
				t.Errorf("missing %q in\n%s", want, s)
			}
		}
	})
	t.Run("AC7 unknown field is only a warning", func(t *testing.T) {
		rs, is := clCheckRules([]byte(`[{"id":"w","name":"N","kind":"dir","paths":["x"],"pahts":["y"]}]`))
		if len(rs) != 1 || clErrors(is) != 0 || len(is) != 1 || !is[0].Warn || !strings.Contains(is[0].Msg, "pahts") {
			t.Errorf("%v %v", rs, is)
		}
	})
	t.Run("AC8 not a list, wrong type, empty file", func(t *testing.T) {
		for in, want := range map[string]string{
			`{"id":"a"}`:                "list of rules",
			``:                          "list of rules",
			"[\n{\"id\":1}\n]":          "line 2",
			`[{"id":"a","paths":"x"}]`:  "rule 1, field paths",
			`[{"id":"a","safe":"yes"}]`: "rule 1, field safe",
		} {
			rs, is := clCheckRules([]byte(in))
			if rs != nil || clErrors(is) != 1 || !strings.Contains(issuesText(is), want) {
				t.Errorf("%q: %v", in, issuesText(is))
			}
		}
	})
	t.Run("AC9 check ok and check bad", func(t *testing.T) {
		var w bytes.Buffer
		if err := rulesWith(&w, []string{"--check", writeRules(t, "["+rule("a")+"]")}, missing); err != nil || !strings.Contains(w.String(), "ok: 1 rules") {
			t.Errorf("%v %q", err, w.String())
		}
		w.Reset()
		err := rulesWith(&w, []string{"--check", writeRules(t, `[{"id":"a"}]`)}, missing)
		if err == nil || !strings.Contains(w.String(), "error") {
			t.Errorf("%v %q", err, w.String())
		}
	})
	t.Run("AC10 check with no or missing file", func(t *testing.T) {
		var w bytes.Buffer
		if err := rulesWith(&w, []string{"--check"}, missing); err == nil || !strings.Contains(err.Error(), "needs a file name") {
			t.Error(err)
		}
		if err := rulesWith(&w, []string{"--check", missing}, missing); err == nil || !strings.Contains(err.Error(), "cannot read") {
			t.Error(err)
		}
		if err := rulesWith(&w, []string{"--bogus"}, missing); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Error(err)
		}
	})
	t.Run("AC11 json", func(t *testing.T) {
		var w bytes.Buffer
		if err := rulesWith(&w, []string{"--json"}, writeRules(t, "["+rule("mine")+"]")); err != nil {
			t.Fatal(err)
		}
		var m struct{ Rules []map[string]any }
		if err := json.Unmarshal(w.Bytes(), &m); err != nil || len(m.Rules) < 2 || m.Rules[len(m.Rules)-1]["source"] != "user" {
			t.Errorf("%v\n%s", err, w.String())
		}
	})
	t.Run("embedded rules check clean", func(t *testing.T) {
		if _, is := clCheckRules(clRulesJSON); clErrors(is) != 0 {
			t.Error(issuesText(is))
		}
	})
}
