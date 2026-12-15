//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// vdf is a parsed Valve key-value tree. A value is a string or a nested vdf.
type vdf map[string]any

// parseVDF reads Valve KeyValues text. Keys are lower-cased. It never fails; bad input gives a partial tree.
func parseVDF(s string) vdf {
	toks := vdfTokens(s)
	pos := 0
	var block func() vdf
	block = func() vdf {
		m := vdf{}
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

// vdfTokens splits into quoted strings (with \\ and \" escapes) and the braces { }.
// Braces are returned as the bare token "{" or "}"; a quoted brace is kept as `"{"` by adding a marker.
func vdfTokens(s string) (out []string) {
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

func (v vdf) str(k string) string {
	s, _ := v[k].(string) // ignored: missing or wrong type gives ""
	return strings.TrimSuffix(s, "\x00")
}

// steamLibraries returns library folders from the text of libraryfolders.vdf.
func steamLibraries(text string) (libs []string) {
	root, _ := parseVDF(text)["libraryfolders"].(vdf) // ignored: bad file gives nil map, loop is empty
	for k, v := range root {
		switch x := v.(type) {
		case vdf: // new format: "0" { "path" "D:\\Games" ... }
			if p := x.str("path"); p != "" {
				libs = append(libs, filepath.Clean(p))
			}
		case string: // old format: "1" "D:\\Games"
			if _, err := strconv.Atoi(k); err == nil && strings.ContainsAny(x, `\/`) {
				libs = append(libs, filepath.Clean(x))
			}
		}
	}
	return
}

// steamGame parses one appmanifest_*.acf.
func steamGame(text, library string) (a appInfo, ok bool) {
	st, _ := parseVDF(text)["appstate"].(vdf) // ignored: bad file gives nil map, caller checks fields
	name, dir := st.str("name"), st.str("installdir")
	if name == "" || dir == "" || strings.ContainsAny(dir, `\/`) || dir == ".." {
		return a, false
	}
	size, _ := strconv.ParseInt(st.str("sizeondisk"), 10, 64) // ignored: bad number gives 0, size is only shown
	return appInfo{Name: name, Dir: filepath.Join(library, "steamapps", "common", dir), Source: "steam", Size: size}, true
}

// steamGames lists games in all libraries whose folder exists on the system drive.
func steamGames(steamPath string, sc scope) (res []appInfo) {
	libs := []string{steamPath}
	if b, err := os.ReadFile(filepath.Join(steamPath, "steamapps", "libraryfolders.vdf")); err == nil {
		libs = append(libs, steamLibraries(string(b))...)
	}
	seen := map[string]bool{}
	for _, l := range libs {
		if seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		files, _ := filepath.Glob(filepath.Join(l, "steamapps", "appmanifest_*.acf")) // ignored: only a bad pattern errors, the pattern is fixed
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if a, ok := steamGame(string(b), l); ok && sc.okDir(a.Dir) {
				res = append(res, a)
			}
		}
	}
	return
}

func steamRoot() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, _ := k.GetStringValue("SteamPath") // ignored: missing value gives "", handled below
	return filepath.FromSlash(p)
}
