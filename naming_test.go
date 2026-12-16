package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var testNameRe = regexp.MustCompile(`^(Test|Fuzz)(Move|Clean|Apps|Orphans|Corral|Scan|Rules|CLI|Shared)_[A-Za-z0-9]`)

// CV-QA-7 AC-T: every top-level Test and Fuzz function starts with a feature prefix,
// so `go test -run '^Test<Feature>_'` finds all tests of a feature.
// Parses the source (no `go test -list` child process). See docs/testing.md.
func TestShared_TestNamesHaveFeaturePrefix(t *testing.T) {
	files, _ := filepath.Glob("*_test.go")
	if len(files) == 0 {
		t.Fatal("no test files found")
	}
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Name.Name == "TestMain" {
				continue
			}
			n := fd.Name.Name
			if (strings.HasPrefix(n, "Test") || strings.HasPrefix(n, "Fuzz")) && !testNameRe.MatchString(n) {
				t.Errorf("%s: %s needs the name Test<Feature>_<Case> (features: Move Clean Apps Orphans Corral Scan Rules CLI Shared)", f, n)
			}
		}
	}
}
