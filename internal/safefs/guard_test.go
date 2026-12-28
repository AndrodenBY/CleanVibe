package safefs

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// allowed holds each use of os.Remove, os.RemoveAll and os.Rename outside this package: "<file> <function> <call>"
// and the count. It is exact: a new use in a listed function fails too, and so does an entry that is not used.
var allowed = map[string]int{
	"corral_move.go doRenames Remove":            1,
	"corral_move.go doRenames Rename":            1,
	"corral_move.go revertCorral Remove":         1,
	"corral_move.go revertCorral Rename":         1,
	"internal/snapshot/snapshot.go Write Remove": 1,
	"internal/snapshot/snapshot.go Write Rename": 1,
	"move.go moveCtx RemoveAll":                  1,
	"move.go moveCtx Rename":                     1,
	"move.go moveSame Rename":                    1,
	"move.go probeRename Rename":                 2,
	"move.go removeUndone RemoveAll":             1,
	"move.go undoMoveCtx Remove":                 1,
	"move.go undoMoveCtx RemoveAll":              2,
	"move.go undoMoveCtx Rename":                 1,
	"move.go var RemoveAll":                      1,
	"move_copy.go copyVerified RemoveAll":        3,
	"move_doctor.go doctor RemoveAll":            1,
	"move_doctor.go resolveClobbered RemoveAll":  2,
	"move_doctor.go resolveClobbered Rename":     2,
	"move_journal.go recoverUndo RemoveAll":      1,
	"move_journal.go rollback Remove":            2,
	"move_journal.go rollback RemoveAll":         1,
	"move_journal.go rollback Rename":            2,
	"move_junction.go makeJunction Remove":       1,
	"scripts/mutation/main.go main RemoveAll":    1,
}

// deleteUses finds the uses in all production code under root. It resolves import aliases, and it also counts
// a use without a call (f = os.RemoveAll). Build tags are ignored, so every file counts.
// ponytail: the three os functions only (CV-GO-8). Methods of os.Root and direct Windows calls are not seen.
func deleteUses(root string) (map[string]int, error) {
	uses := map[string]int{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "internal/safefs" || rel != "." && strings.HasPrefix(d.Name(), ".") { // .git, .claude/worktrees
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		names := map[string]bool{} // the names of package os in this file
		for _, im := range f.Imports {
			switch {
			case im.Path.Value != `"os"` && im.Path.Value != "`os`":
			case im.Name == nil:
				names["os"] = true
			case im.Name.Name == ".": // the calls then have no package name
				uses[rel+" import . os"]++
			default:
				names[im.Name.Name] = true
			}
		}
		for _, decl := range f.Decls {
			fn := "var"
			if fd, ok := decl.(*ast.FuncDecl); ok {
				fn = fd.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok {
					x, ok := s.X.(*ast.Ident)
					if ok && names[x.Name] && slices.Contains([]string{"Remove", "RemoveAll", "Rename"}, s.Sel.Name) {
						uses[fmt.Sprintf("%s %s %s", rel, fn, s.Sel.Name)]++
					}
				}
				return true
			})
		}
		return nil
	})
	return uses, err
}

// CV-GO-8 AC2: a new delete or rename outside this package fails here.
func TestShared_DeletesOnlyInSafefs(t *testing.T) {
	uses, err := deleteUses(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range slices.Sorted(maps.Keys(uses)) {
		if uses[k] > allowed[k] {
			t.Errorf("%s: %d uses, %d allowed. Use package safefs, or add the use to the allow list after a review.", k, uses[k], allowed[k])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(allowed)) {
		if uses[k] < allowed[k] {
			t.Errorf("%s: %d uses, %d allowed. Lower the allow list.", k, uses[k], allowed[k])
		}
	}
}

// The guard sees a call in another package, an import alias, a dot import and a function value, and it skips tests.
func TestShared_GuardSeesEachForm(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"internal/x/a.go":      "package x\nimport \"os\"\nfunc A() { os.RemoveAll(`a`); os.RemoveAll(`b`); os.Open(`c`) }",
		"internal/x/b.go":      "package x\nimport q \"os\"\nvar B = q.Rename",
		"c.go":                 "//go:build crashtest\n\npackage main\nimport . \"os\"\nfunc C() { Remove(`a`) }",
		"internal/safefs/d.go": "package safefs\nimport \"os\"\nfunc D() { os.Remove(`a`) }",
		"e_test.go":            "package main\nimport \"os\"\nfunc E() { os.Remove(`a`) }",
		"f.go":                 "package main\ntype o struct{}\nfunc (o) Remove(string) {}\nfunc F(os o) { os.Remove(`a`) }",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := deleteUses(root)
	want := map[string]int{"internal/x/a.go A RemoveAll": 2, "internal/x/b.go var Rename": 1, "c.go import . os": 1}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}
