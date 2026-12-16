//go:build windows

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed rules.json
var clRulesJSON []byte

// clRule is one cleaner rule. Kind: "dir" = contents of each folder, "glob" = each match is deleted
// with its content, "walk" = files below each folder (folders stay).
type clRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Paths       []string `json:"paths"`
	Each        []string `json:"each,omitempty"` // sub folders added to every path
	Safe        bool     `json:"safe"`
	Admin       bool     `json:"admin"`
	Exes        []string `json:"exes,omitempty"`
	MinAgeHours float64  `json:"min_age_hours,omitempty"`
	Chromium    bool     `json:"chromium,omitempty"` // paths end in \*; each child folder with a Chromium signature gets the standard cache folders
}

func clParseRules(b []byte) ([]clRule, error) {
	var rs []clRule
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range rs {
		switch {
		case r.ID == "":
			return nil, fmt.Errorf("rule %q has no id", r.Name)
		case seen[r.ID]:
			return nil, fmt.Errorf("rule %q: duplicate id", r.ID)
		case r.Name == "" || len(r.Paths) == 0:
			return nil, fmt.Errorf("rule %q needs a name and paths", r.ID)
		case r.Kind != "dir" && r.Kind != "glob" && r.Kind != "walk":
			return nil, fmt.Errorf("rule %q: unknown kind %q", r.ID, r.Kind)
		}
		seen[r.ID] = true
	}
	return rs, nil
}

// clMerge adds user rules; a user rule with an existing id replaces it.
func clMerge(base, user []clRule) []clRule {
	idx := map[string]int{}
	for i, r := range base {
		idx[r.ID] = i
	}
	for _, r := range user {
		if i, ok := idx[r.ID]; ok {
			base[i] = r
		} else {
			base = append(base, r)
		}
	}
	return base
}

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
func clExpand(s string) (string, bool) {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			return b.String(), true
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			return "", false
		}
		v := os.Getenv(s[i+1 : i+1+j])
		if v == "" {
			return "", false
		}
		b.WriteString(s[:i])
		b.WriteString(v)
		s = s[i+j+2:]
	}
}

// units expands paths x each, variables and wildcards into the existing paths to process.
func (r clRule) units() []string {
	if r.Chromium {
		out := []string{}
		for _, a := range r.clChromiumApps() {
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
			if strings.ContainsAny(full, "*?") {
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
