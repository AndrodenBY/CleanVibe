// Package rules parses, merges and expands cleaner rules. It reads no file and no environment:
// main passes the embedded rules.json bytes and os.Getenv in.
package rules

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Rule is one cleaner rule. Kind: "dir" = contents of each folder, "glob" = each match is deleted
// with its content, "walk" = files below each folder (folders stay).
type Rule struct {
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

// Parse reads a JSON rule list and checks ids, names, paths and kinds.
func Parse(b []byte) ([]Rule, error) {
	var rs []Rule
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

// Merge adds user rules; a user rule with an existing id replaces it.
func Merge(base, user []Rule) []Rule {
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

// Expand replaces %NAME% with getenv(NAME). ok=false when a variable is unset or empty, or a % is unbalanced.
func Expand(s string, getenv func(string) string) (string, bool) {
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
		v := getenv(s[i+1 : i+1+j])
		if v == "" {
			return "", false
		}
		b.WriteString(s[:i])
		b.WriteString(v)
		s = s[i+j+2:]
	}
}
