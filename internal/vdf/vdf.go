// Package vdf parses Valve KeyValues text (libraryfolders.vdf, appmanifest_*.acf).
package vdf

import "strings"

// Tree is a parsed Valve key-value tree. A value is a string or a nested Tree.
type Tree map[string]any

// Parse reads Valve KeyValues text. Keys are lower-cased. It never fails; bad input gives a partial tree.
func Parse(s string) Tree {
	toks := tokens(s)
	pos := 0
	var block func() Tree
	block = func() Tree {
		m := Tree{}
		for pos < len(toks) {
			t := toks[pos]
			pos++
			if t == "}" {
				return m
			}
			if t == "{" {
				continue
			}
			key := strings.ToLower(t)
			if pos >= len(toks) {
				break
			}
			if toks[pos] == "{" {
				pos++
				m[key] = block()
			} else {
				m[key] = toks[pos]
				pos++
			}
		}
		return m
	}
	return block()
}

// tokens splits into quoted strings (with \\ and \" escapes) and the braces { }.
// Braces are returned as the bare token "{" or "}"; a quoted brace is kept as `"{"` by adding a marker.
func tokens(s string) (out []string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '{' || c == '}':
			out = append(out, string(c))
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '"':
			var b strings.Builder
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					switch s[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(s[i])
					}
					continue
				}
				b.WriteByte(s[i])
			}
			v := b.String()
			if v == "{" || v == "}" {
				v += "\x00" // a quoted brace is data, not structure
			}
			out = append(out, v)
		}
	}
	return
}

// Str returns the string value of key k, or "" when it is missing or a block.
func (v Tree) Str(k string) string {
	s, _ := v[k].(string) // ignored: missing or wrong type gives ""
	return strings.TrimSuffix(s, "\x00")
}
