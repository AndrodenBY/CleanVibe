//go:build windows

package main

import (
	"os"
	"regexp"
	"testing"
)

// docBlocks returns the contents of fenced blocks that start with the given tag.
func docBlocks(t *testing.T, file, tag string) []string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile("(?s)```"+tag+"\r?\n(.*?)```").FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	return out
}

// CV-QA-7: was TestDocRulesExamples.
func TestRules_DocRulesExamples(t *testing.T) { // CV-DOC-3 AC1, AC2, AC4
	good := docBlocks(t, "docs/rules.md", "json rules")
	bad := docBlocks(t, "docs/rules.md", "json invalid")
	if len(good) < 3 || len(bad) < 3 {
		t.Fatalf("doc has %d valid and %d invalid examples, want at least 3 each", len(good), len(bad))
	}
	for i, g := range good {
		if _, err := clParseRules([]byte(g)); err != nil {
			t.Errorf("valid example %d refused: %v\n%s", i+1, err, g)
		}
	}
	for i, b := range bad {
		if _, err := clParseRules([]byte(b)); err == nil {
			t.Errorf("invalid example %d accepted:\n%s", i+1, b)
		}
	}
}
