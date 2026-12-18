package main

func init() {
	muts = append(muts,
		mut{"M17 norm keeps case", "clean_safe.go", "return strings.ToLower(filepath.Clean(p))\n}\n\n// clLong", "return filepath.Clean(p)\n}\n\n// clLong"},
		mut{"M18 norm keeps long-path prefix", "clean_safe.go", "p = strings.TrimPrefix(p, `\\\\?\\`)\n\tif strings.Contains(p, \"~\")", "if strings.Contains(p, \"~\")"},
		mut{"M19 exact folder (profile) not denied", "clean_safe.go", "(p == e || strings.HasPrefix(e, p+`\\`))", "(false || strings.HasPrefix(e, p+`\\`))"},
		mut{"M20 parent of protected folder not denied", "clean_safe.go", "(p == e || strings.HasPrefix(e, p+`\\`))", "(p == e || false)"},
		mut{"M21 Windows allow list inverted", "clean_safe.go", "if underOrEq(p, filepath.Join(w, a)) {\n\t\t\t\treturn false", "if underOrEq(p, filepath.Join(w, a)) {\n\t\t\t\treturn true"},
		mut{"M22 unset variable expands to empty", "internal/rules/rules.go", "if v == \"\" {\n\t\t\treturn \"\", false", "if v == \"\" && false {\n\t\t\treturn \"\", false"},
		mut{"M23 user rule does not replace same id", "internal/rules/rules.go", "base[i] = r\n", "_ = i\n"},
		mut{"M24 free space equal to need accepted wrongly", "move_space.go", "free < need", "free <= need"},
		mut{"M25 links inside source not rejected", "move_copy.go", "!d.IsDir() && !d.Type().IsRegular()", "false"},
		mut{"M26 rollback ignores junction at source", "move_journal.go", "if isJunction(r.Src) {\n\t\t// A junction left", "if false && isJunction(r.Src) {\n\t\t// A junction left"},
		mut{"M27 recovery does not finish linked move", "move_journal.go", "if isJunction(r.Src) && junctionTo(r.Src, r.Dst) && (", "if false && isJunction(r.Src) && junctionTo(r.Src, r.Dst) && ("},
		mut{"M28 keep list ignored", "clean_safe.go", "if clKept(p, o.Keep) {", "if false && clKept(p, o.Keep) {"},
	)
}
