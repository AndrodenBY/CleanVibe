//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// clIssue is one problem found in a rules file.
type clIssue struct {
	Warn bool   `json:"warning,omitempty"`
	Msg  string `json:"message"`
}

var clKnownFields = map[string]bool{"id": true, "name": true, "kind": true, "paths": true, "each": true,
	"safe": true, "admin": true, "exes": true, "min_age_hours": true, "chromium": true}

// lineCol turns a byte offset into a 1-based line and column.
func lineCol(b []byte, off int64) (line, col int) {
	line, col = 1, 1
	for i := int64(0); i < off && i < int64(len(b)); i++ {
		if b[i] == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return
}

// clCheckRules parses a rules file and lists every problem. Rules come back only when the loader accepts the file:
// a path that would empty a protected folder is an error here, but the other paths and rules still run.
func clCheckRules(b []byte) (rules []clRule, issues []clIssue) {
	bad := func(f string, a ...any) { issues = append(issues, clIssue{Msg: fmt.Sprintf(f, a...)}) }
	if t := strings.TrimSpace(string(b)); !strings.HasPrefix(t, "[") {
		bad("the file must be a list of rules: [ { ... }, { ... } ]")
		return nil, issues
	}
	var rs []clRule
	if err := json.Unmarshal(b, &rs); err != nil {
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		switch {
		case errors.As(err, &se):
			l, c := lineCol(b, se.Offset)
			bad("line %d, column %d: bad JSON: %s", l, c, se.Error())
		case errors.As(err, &te):
			l, c := lineCol(b, te.Offset)
			field := te.Field
			if i, f, ok := strings.Cut(field, "."); ok {
				if n, e := strconv.Atoi(i); e == nil {
					field = fmt.Sprintf("rule %d, field %s", n+1, f)
				}
			}
			bad("line %d, column %d: %s must be %s, not %s", l, c, field, te.Type, te.Value)
		default:
			bad("bad JSON: %v", err)
		}
		return nil, issues
	}
	var raw []map[string]json.RawMessage
	json.Unmarshal(b, &raw) // same bytes parsed above: cannot fail
	first := map[string]int{}
	for i, r := range rs {
		n := i + 1
		who := fmt.Sprintf("rule %d", n)
		if r.ID != "" {
			who = fmt.Sprintf("rule %d (id %q)", n, r.ID)
		}
		for k := range raw[i] {
			if !clKnownFields[k] {
				issues = append(issues, clIssue{Warn: true, Msg: fmt.Sprintf("%s: unknown field %q is ignored", who, k)})
			}
		}
		switch {
		case r.ID == "":
			bad("%s: no id", who)
		case first[r.ID] > 0:
			bad("%s: duplicate id, rule %d has it too", who, first[r.ID])
		default:
			first[r.ID] = n
		}
		if r.Name == "" {
			bad("%s: no name", who)
		}
		if len(r.Paths) == 0 {
			bad("%s: no paths", who)
		}
		if r.Kind != "dir" && r.Kind != "glob" && r.Kind != "walk" {
			bad("%s: unknown kind %q, use dir, glob or walk", who, r.Kind)
		}
	}
	if clErrors(issues) == 0 {
		rules = rs
	}
	for i, r := range rs {
		for _, d := range clEmptiedBy(r) {
			bad("rule %d (id %q): a path would empty the protected folder %s", i+1, r.ID, d)
		}
	}
	return rules, issues
}

// clEmptiedBy lists the protected folders that the paths of r would empty. A Chromium rule takes only cache folders.
func clEmptiedBy(r clRule) (out []string) {
	if r.Chromium {
		return nil
	}
	subs := r.Each
	if len(subs) == 0 {
		subs = []string{""}
	}
	for _, p := range r.Paths {
		base, ok := clExpand(p)
		if !ok {
			continue
		}
		for _, s := range subs {
			if d := clEmptied(filepath.Join(base, s)); d != "" {
				out = append(out, d)
			}
		}
	}
	return out
}

func clErrors(is []clIssue) (n int) {
	for _, i := range is {
		if !i.Warn {
			n++
		}
	}
	return
}

type clRuleLine struct {
	clRule
	Source string `json:"source"`
}

func rulesCmd(args []string) error {
	return rulesWith(os.Stdout, args, filepath.Join(os.Getenv("APPDATA"), "CleanVibe", "rules.json"))
}

func printIssues(w io.Writer, file string, is []clIssue) {
	for _, i := range is {
		kind := "error"
		if i.Warn {
			kind = "warning"
		}
		fmt.Fprintf(w, "%s: %s: %s\n", file, kind, i.Msg)
	}
}

const rulesUsage = "usage: cleanvibe rules [--json] | cleanvibe rules --check <file>"

// rulesWith lists built-in and user rules, or checks one file. userFile is the user rules path.
func rulesWith(w io.Writer, args []string, userFile string) error {
	asJSON, check := false, ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--check":
			if i+1 >= len(args) {
				return fmt.Errorf("--check needs a file name. %s", rulesUsage)
			}
			i++
			check = args[i]
		default:
			return fmt.Errorf("unknown argument %q. %s", args[i], rulesUsage)
		}
	}
	if check != "" {
		b, err := os.ReadFile(check)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", check, err)
		}
		rs, is := clCheckRules(b)
		printIssues(w, check, is)
		if n := clErrors(is); n > 0 {
			return fmt.Errorf("%s has %d errors", check, n)
		}
		fmt.Fprintf(w, "ok: %d rules in %s\n", len(rs), check)
		return nil
	}
	base, err := clParseRules(clRulesJSON)
	if err != nil {
		return fmt.Errorf("embedded rules.json: %w", err)
	}
	var lines []clRuleLine
	idx := map[string]int{}
	for _, r := range base {
		idx[r.ID] = len(lines)
		lines = append(lines, clRuleLine{r, "built-in"})
	}
	if b, e := os.ReadFile(userFile); e == nil {
		user, is := clCheckRules(b)
		printIssuesTo := w
		if asJSON {
			printIssuesTo = os.Stderr
		}
		printIssues(printIssuesTo, userFile, is)
		if user == nil && clErrors(is) > 0 {
			fmt.Fprintf(printIssuesTo, "%s is ignored until the errors are fixed.\n", userFile)
		}
		for _, r := range user {
			if i, ok := idx[r.ID]; ok {
				lines[i] = clRuleLine{r, "user, replaces built-in"}
			} else {
				idx[r.ID] = len(lines)
				lines = append(lines, clRuleLine{r, "user"})
			}
		}
	}
	if asJSON {
		return json.NewEncoder(w).Encode(map[string]any{"rules": lines})
	}
	for _, l := range lines {
		safe, admin := "unsafe", ""
		if l.Safe {
			safe = "safe"
		}
		if l.Admin {
			admin = "admin"
		}
		fmt.Fprintf(w, "%-22s %-5s %-6s %-5s %-24s %s\n", l.ID, l.Kind, safe, admin, l.Source, l.Name)
	}
	fmt.Fprintf(w, "\n%d rules. \"admin\" rules run only in an elevated terminal.\n", len(lines))
	return nil
}
