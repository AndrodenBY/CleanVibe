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
			_ = r.units()
		}
	})
}

// CV-QA-7: was FuzzExpand.
func FuzzRules_Expand(f *testing.F) {
	for _, s := range []string{"", "%", "%%", "%TEMP%", `%TEMP%\x`, "%NOPE%", "a%b", "%TEMP%%TEMP%", "%\x00%"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out, ok := clExpand(s)
		if !ok && out != "" {
			t.Fatalf("not ok but output %q", out)
		}
		if !strings.Contains(s, "%") && (!ok || out != s) {
			t.Fatalf("no variable: %q -> %q,%v", s, out, ok)
		}
	})
}

// mangle gives equal spellings of the same path: \\?\ prefix, case, trailing slashes, doubled slashes, forward slashes.
func mangle(p string, mode uint8) string {
	switch mode % 6 {
	case 1:
		return `\\?\` + p
	case 2:
		return strings.ToUpper(p)
	case 3:
		return strings.ToLower(p) + `\\`
	case 4:
		return strings.ReplaceAll(p, `\`, `/`)
	case 5:
		return strings.ReplaceAll(p, `\`, `\\`)
	}
	return p
}

// FuzzClean_DenyList: a path inside a denied tree, or an exact protected folder, is never allowed.
// CV-QA-7: was FuzzDenyList.
func FuzzClean_DenyList(f *testing.F) {
	for i := uint8(0); i < 6; i++ {
		f.Add("x", i, uint8(0))
		f.Add(`a\b\c`, i, uint8(1))
		f.Add(`system32`, i, uint8(2))
	}
	f.Add("..", uint8(0), uint8(0))
	f.Add("a~1", uint8(1), uint8(0))
	f.Fuzz(func(t *testing.T, suffix string, mode, which uint8) {
		deny := func(p string) bool { return clDenied(p) }
		_ = deny(suffix) // no panic on anything
		_ = clNorm(suffix)
		if strings.ContainsAny(suffix, "..:*?\"<>|\x00/~") || strings.HasPrefix(suffix, " ") {
			return // could leave the tree or change the meaning of the path
		}
		for _, p := range strings.Split(suffix, `\`) {
			if p == "" || strings.HasSuffix(p, " ") {
				return
			}
		}
		roots := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("WINDIR"),
			os.Getenv("USERPROFILE"), filepath.Dir(os.Getenv("LOCALAPPDATA")), os.Getenv("SystemDrive") + `\`}
		root := roots[int(which)%len(roots)]
		if root == "" || root == `\` {
			t.Skip()
		}
		exact := int(which)%len(roots) >= 3 // these are denied as exact folders only, not as trees
		p := mangle(root, mode)
		if !exact || suffix == "" {
			if !deny(p) {
				t.Fatalf("root %q (mode %d) allowed", root, mode)
			}
		}
		if exact || suffix == "" {
			return
		}
		inside := mangle(root+`\`+suffix, mode)
		if int(which)%len(roots) == 2 { // WINDIR keeps an allow list of first folders
			first := strings.ToLower(strings.SplitN(suffix, `\`, 2)[0])
			for _, a := range clWinAllow {
				if first == strings.ToLower(a) {
					return
				}
			}
		}
		if !deny(inside) {
			t.Fatalf("inside %q allowed", inside)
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

// FuzzClean_CanonicalUnderOrEq: spelling (prefix, case, slashes) never changes the answer of clUnder.
func FuzzClean_CanonicalUnderOrEq(f *testing.F) {
	for i := uint8(0); i < 6; i++ {
		f.Add(`C:\Windows`, "System32", i, i+1)
		f.Add(`C:\PROGRA~1`, "x", i, uint8(0)) // 8.3 seed
		f.Add(`C:\Users\x`, `a\b`, i, i)
	}
	f.Fuzz(func(t *testing.T, root, sub string, m1, m2 uint8) {
		_ = clCanonUnder(root, sub) // no panic
		if strings.ContainsAny(root+sub, "..:*?\"<>|\x00/~") && !strings.HasPrefix(root, `C:\`) {
			return
		}
		if strings.ContainsAny(sub, "..*?\"<>|\x00/~:") || sub == "" || strings.HasPrefix(sub, `\`) || strings.HasSuffix(sub, `\`) ||
			strings.Contains(sub, `\\`) || strings.HasSuffix(sub, " ") || strings.ContainsAny(root, "~\x00") {
			return
		}
		if len(root) < 4 || root[1] != ':' || root[2] != '\\' || strings.HasSuffix(root, " ") || strings.HasSuffix(root, `\`) || strings.Contains(root, `\\`) {
			return
		}
		if !clCanonUnder(mangle(root+`\`+sub, m1), mangle(root, m2)) {
			t.Fatalf("%q not under %q", root+`\`+sub, root)
		}
		if clCanonUnder(mangle(root, m1), mangle(root+`\`+sub, m2)) {
			t.Fatalf("parent %q under child", root)
		}
	})
}
