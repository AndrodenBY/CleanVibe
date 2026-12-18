package rules

// CV-GO-7: moved from clean_rules_test.go, clean_t2_test.go and fuzz_clean_test.go (main).
// Expand gets a fake getenv; it ignores case, like Windows environment names.

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func pos(t *testing.T, name string, f func(t *testing.T)) { t.Helper(); t.Run("pos/"+name, f) }
func neg(t *testing.T, name string, f func(t *testing.T)) { t.Helper(); t.Run("neg/"+name, f) }

// fakeEnv returns a getenv over m. Names ignore case.
func fakeEnv(m map[string]string) func(string) string {
	return func(k string) string {
		for n, v := range m {
			if strings.EqualFold(n, k) {
				return v
			}
		}
		return ""
	}
}

// CV-QA-7: was TestExpand.
func TestRules_Expand(t *testing.T) { // CV-CLEAN-2 AC2
	env := fakeEnv(map[string]string{"CVFOO": `C:\x`, "CVNONE": ""})
	if got, ok := Expand(`%CVFOO%\a`, env); !ok || got != `C:\x\a` {
		t.Errorf("%q %v", got, ok)
	}
	if _, ok := Expand(`%CVNONE%\a`, env); ok {
		t.Error("unset var must drop the path")
	}
	if _, ok := Expand(`%CVFOO\a`, env); ok {
		t.Error("unbalanced % must drop the path")
	}
}

// CV-QA-7: was TestUserRulesMerge.
func TestRules_UserRulesMerge(t *testing.T) { // CV-CLEAN-2 AC4, AC5
	base, _ := Parse([]byte(`[{"id":"a","name":"A","kind":"dir","paths":["x"],"safe":true}]`))
	user, err := Parse([]byte(`[{"id":"a","name":"A2","kind":"glob","paths":["y"]},{"id":"b","name":"B","kind":"walk","paths":["z"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	m := Merge(base, user)
	if len(m) != 2 || m[0].Name != "A2" || m[1].ID != "b" {
		t.Errorf("%+v", m)
	}
	for _, bad := range []string{`[{"id":"a","name":"A","kind":"regex","paths":["x"]}]`, `not json`, `[{"name":"A","kind":"dir","paths":["x"]}]`,
		`[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"a","name":"A","kind":"dir","paths":["x"]}]`} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := Parse([]byte(`[{"id":"zz","name":"A","kind":"regex","paths":["x"]}]`)); err == nil || !strings.Contains(err.Error(), "zz") {
		t.Errorf("error must name the rule: %v", err)
	}
}

// CV-QA-7: was TestCleanT2_ParseRules.
func TestClean_T2_ParseRules(t *testing.T) {
	ok := func(name, js string, n int) {
		pos(t, name+" => parsed", func(t *testing.T) {
			rs, err := Parse([]byte(js))
			if err != nil || len(rs) != n {
				t.Errorf("n=%d err=%v", len(rs), err)
			}
		})
	}
	bad := func(name, js, want string) {
		neg(t, name+" => error", func(t *testing.T) {
			_, err := Parse([]byte(js))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err=%v want %q", err, want)
			}
		})
	}
	ok("one dir rule", `[{"id":"a","name":"A","kind":"dir","paths":["x"]}]`, 1)
	ok("glob rule", `[{"id":"a","name":"A","kind":"glob","paths":["x"]}]`, 1)
	ok("walk rule", `[{"id":"a","name":"A","kind":"walk","paths":["x"]}]`, 1)
	ok("empty list", `[]`, 0)
	ok("all optional fields", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"each":["y"],"safe":true,"admin":true,"exes":["a.exe"],"min_age_hours":1.5}]`, 1)
	ok("unknown extra field ignored", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"future":1}]`, 1)
	ok("unicode and spaces in id, name and path", `[{"id":"ü 1","name":"Ñame 文件","kind":"dir","paths":["C:\\a b\\ü"]}]`, 1)
	ok("two rules, different ids", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"b","name":"B","kind":"dir","paths":["x"]}]`, 2)
	bad("invalid JSON", `not json`, "invalid")
	bad("truncated JSON", `[{"id":"a"`, "unexpected")
	bad("object instead of array", `{"id":"a"}`, "cannot unmarshal")
	bad("UTF-8 BOM in front", "\xef\xbb\xbf[]", "invalid")
	bad("empty input", ``, "unexpected")
	bad("unknown kind", `[{"id":"zz","name":"A","kind":"regex","paths":["x"]}]`, "zz")
	bad("empty kind", `[{"id":"zz","name":"A","kind":"","paths":["x"]}]`, "unknown kind")
	bad("kind in upper case", `[{"id":"zz","name":"A","kind":"DIR","paths":["x"]}]`, "unknown kind")
	bad("missing id", `[{"name":"A","kind":"dir","paths":["x"]}]`, "no id")
	bad("missing name", `[{"id":"a","kind":"dir","paths":["x"]}]`, "needs a name")
	bad("empty paths", `[{"id":"a","name":"A","kind":"dir","paths":[]}]`, "needs a name")
	bad("missing paths", `[{"id":"a","name":"A","kind":"dir"}]`, "needs a name")
	bad("duplicate id", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"a","name":"B","kind":"dir","paths":["y"]}]`, "duplicate id")
	bad("wrong type for safe", `[{"id":"a","name":"A","kind":"dir","paths":["x"],"safe":"yes"}]`, "cannot unmarshal")
	bad("one bad rule among good ones rejects the file", `[{"id":"a","name":"A","kind":"dir","paths":["x"]},{"id":"b","name":"B","kind":"nope","paths":["x"]}]`, `"b"`)
}

// CV-QA-7: was TestCleanT2_Expand.
func TestClean_T2_Expand(t *testing.T) {
	env := fakeEnv(map[string]string{"CVA": `C:\a`, "CVB": `D:\b c`, "CVEMPTY": ""})
	cases := []struct {
		in, want string
		ok       bool
	}{
		{`%CVA%\x`, `C:\a\x`, true}, {`%cva%\x`, `C:\a\x`, true}, {`%CVA%%CVB%`, `C:\aD:\b c`, true},
		{`pre\%CVA%\mid\%CVB%\end`, `pre\C:\a\mid\D:\b c\end`, true}, {`no vars here`, `no vars here`, true}, {``, ``, true},
		{`%CVNOPE_X%\a`, ``, false}, {`%CVEMPTY%\a`, ``, false}, {`%CVA\a`, ``, false}, {`%%`, ``, false}, {`%CVA%\%CVNOPE_X%`, ``, false},
	}
	for _, c := range cases {
		c := c
		name := fmt.Sprintf("%q => %q/%v", c.in, c.want, c.ok)
		if c.ok {
			pos(t, name, func(t *testing.T) {
				if got, ok := Expand(c.in, env); !ok || got != c.want {
					t.Errorf("%q %v", got, ok)
				}
			})
		} else {
			neg(t, name, func(t *testing.T) {
				if _, ok := Expand(c.in, env); ok {
					t.Error("expected failure")
				}
			})
		}
	}
}

// CV-QA-7: was the merge half of TestCleanT2_MergeAndUserFile.
func TestClean_T2_Merge(t *testing.T) {
	mk := func(js string) []Rule {
		r, err := Parse([]byte(js))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := func(id, name string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"kind":"dir","paths":["x"]}`, id, name)
	}
	pos(t, "user rule with an existing id => replaces it, same position", func(t *testing.T) {
		m := Merge(mk("["+r("a", "A")+","+r("b", "B")+"]"), mk("["+r("a", "A2")+"]"))
		if len(m) != 2 || m[0].Name != "A2" || m[1].Name != "B" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "user rule with a new id => appended", func(t *testing.T) {
		m := Merge(mk("["+r("a", "A")+"]"), mk("["+r("b", "B")+"]"))
		if len(m) != 2 || m[1].ID != "b" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "empty user list => base unchanged", func(t *testing.T) {
		if m := Merge(mk("["+r("a", "A")+"]"), nil); len(m) != 1 || m[0].Name != "A" {
			t.Errorf("%+v", m)
		}
	})
	pos(t, "id match is exact (case differs => new rule)", func(t *testing.T) {
		if m := Merge(mk("["+r("a", "A")+"]"), mk("["+r("A", "A2")+"]")); len(m) != 2 {
			t.Errorf("%+v", m)
		}
	})
}

// CV-QA-7: was FuzzExpand.
func FuzzRules_Expand(f *testing.F) {
	for _, s := range []string{"", "%", "%%", "%TEMP%", `%TEMP%\x`, "%NOPE%", "a%b", "%TEMP%%TEMP%", "%\x00%"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out, ok := Expand(s, os.Getenv)
		if !ok && out != "" {
			t.Fatalf("not ok but output %q", out)
		}
		if !strings.Contains(s, "%") && (!ok || out != s) {
			t.Fatalf("no variable: %q -> %q,%v", s, out, ok)
		}
	})
}
