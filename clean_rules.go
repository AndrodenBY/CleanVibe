//go:build windows

package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cleanvibe/internal/rules"
)

//go:embed rules.json
var clRulesJSON []byte

// CV-GO-7: the rule type, parse and merge live in internal/rules.
type clRule = rules.Rule

var (
	clParseRules = rules.Parse
	clMerge      = rules.Merge
)

// clLoadRules loads embedded rules plus the optional user file. A bad user file gives a warning, not a failure.
func clLoadRules() (rules []clRule, warn error, err error) {
	rules, err = clParseRules(clRulesJSON)
	if err != nil {
		return nil, nil, fmt.Errorf("embedded rules.json: %w", err)
	}
	f := filepath.Join(os.Getenv("APPDATA"), "CleanVibe", "rules.json")
	b, e := os.ReadFile(f)
	if e != nil {
		return rules, nil, nil
	}
	user, e := clParseRules(b)
	if e != nil {
		return rules, fmt.Errorf("%s ignored: %w", f, e), nil
	}
	return clMerge(rules, user), nil, nil
}

// clExpand replaces %NAME% with the environment value. ok=false when a variable is unset.
func clExpand(s string) (string, bool) { return rules.Expand(s, os.Getenv) }

// clUnits expands paths x each, variables and wildcards into the existing paths to process.
func clUnits(r clRule) []string {
	if r.Chromium {
		out := []string{}
		for _, a := range clChromiumApps(r) {
			out = append(out, a.Paths...)
		}
		return out
	}
	subs := r.Each
	if len(subs) == 0 {
		subs = []string{""}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, p := range r.Paths {
		base, ok := clExpand(p)
		if !ok {
			continue
		}
		for _, s := range subs {
			full := filepath.Join(base, s)
			matches := []string{full}
			if d := clEmptied(full); d != "" {
				matches = []string{d} // the protected folder itself: runPath refuses and reports it
			} else if strings.ContainsAny(full, "*?") {
				matches, _ = filepath.Glob(full) // ignored: only a bad pattern errors, such a rule matches nothing
			}
			for _, m := range matches {
				k := strings.ToLower(m)
				if _, err := os.Lstat(m); err == nil && !seen[k] {
					seen[k] = true
					out = append(out, m)
				}
			}
		}
	}
	return out
}
