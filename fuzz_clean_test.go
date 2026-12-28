//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-QA-7: was FuzzRulesLoadMerge.
func FuzzRules_LoadMerge(f *testing.F) {
	for _, s := range []string{
		`[]`, `null`, `[{"id":"a","name":"A","kind":"dir","paths":["%TEMP%"],"safe":true}]`,
		`[{"id":"a","name":"A","kind":"x","paths":["p"]}]`, `[{"id":"a"},{"id":"a"}]`, `{`, ``, `[1]`,
	} {
		f.Add([]byte(s), []byte(s))
	}
	f.Fuzz(func(t *testing.T, a, b []byte) {
		base, _ := clParseRules(a)
		user, _ := clParseRules(b)
		n := len(base)
		m := clMerge(base, user)
		if len(m) < n {
			t.Fatalf("merge lost rules: %d < %d", len(m), n)
		}
		for _, r := range m {
			_ = clUnits(r)
		}
	})
}

// FuzzClean_ChromiumSignature: a folder with fewer than 2 markers never matches, whatever the names are.
// CV-QA-7: was FuzzChromiumSignature.
func FuzzClean_ChromiumSignature(f *testing.F) {
	f.Add("Local State", "Cache", uint8(0))
	f.Add("Preferences", "Cache\\Cache_Data", uint8(1))
	f.Add("..", "GPUCache", uint8(2))
	f.Add("Local Storage", "Code Cache\\js", uint8(3))
	f.Fuzz(func(t *testing.T, marker, shape string, n uint8) {
		dir := t.TempDir()
		for _, p := range []string{marker, shape} {
			if p == "" || strings.ContainsAny(p, "\x00:*?\"<>|") || filepath.IsAbs(p) || strings.Contains(p, "..") {
				return
			}
			os.MkdirAll(filepath.Join(dir, p), 0o755)
		}
		if n%2 == 1 && clIsChromium(dir) && len(clChromiumMarkers) > 0 {
			// markers present at most once from fuzz input: signature needs 2
			cnt := 0
			for _, m := range clChromiumMarkers {
				if _, err := os.Lstat(filepath.Join(dir, m)); err == nil {
					cnt++
				}
			}
			if cnt < 2 {
				t.Fatalf("matched with %d markers", cnt)
			}
		}
		_ = clIsChromium(dir)
	})
}
