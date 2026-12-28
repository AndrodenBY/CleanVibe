//go:build windows

package safefs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// denyVars are the env vars buildDeny reads.
var denyVars = []string{"USERPROFILE", "SystemDrive", "PUBLIC", "ProgramData", "APPDATA", "LOCALAPPDATA",
	"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "WINDIR"}

// setenv is t.Setenv for a variable the deny table reads (CV-CLEAN-17): the table is rebuilt now,
// and again after the old value comes back.
func setenv(t testing.TB, k, v string) {
	t.Helper()
	t.Cleanup(ResetDeny) // registered before t.Setenv, so it runs after t.Setenv restores k
	t.Setenv(k, v)
	ResetDeny()
}

func TestClean_DenyTableFollowsSetenv(t *testing.T) { // CV-CLEAN-17 AC3
	real := os.Getenv("LOCALAPPDATA")
	a, b := t.TempDir(), t.TempDir()
	if !Denied(real) {
		t.Fatal("real LOCALAPPDATA not denied")
	}
	t.Run("set", func(t *testing.T) {
		setenv(t, "LOCALAPPDATA", a)
		if !Denied(a) || Denied(b) {
			t.Fatalf("after set to a: a=%v b=%v", Denied(a), Denied(b))
		}
		setenv(t, "LOCALAPPDATA", b)
		if Denied(a) || !Denied(b) {
			t.Fatalf("after set to b: a=%v b=%v", Denied(a), Denied(b))
		}
	})
	if Denied(b) || !Denied(real) {
		t.Errorf("table not rebuilt after restore: b=%v real=%v", Denied(b), Denied(real))
	}
}

func TestClean_DenyTableSkipsEmptyEnv(t *testing.T) { // CV-CLEAN-17 AC4
	for _, v := range []string{"", ".", `C:\`, "C:"} {
		t.Run(v, func(t *testing.T) {
			for _, k := range denyVars {
				setenv(t, k, v)
			}
			tab := denyRoots()
			for _, r := range append(append(append([]string{tab.win}, tab.exact...), tab.trees...), tab.allow...) {
				if r != "" && (len(r) <= 3 || strings.HasPrefix(r, ".")) {
					t.Errorf("table holds %q", r)
				}
			}
			for _, p := range []string{`C:\`, `D:\`, `C:`, "relative", "", "."} {
				if !Denied(p) {
					t.Errorf("%q allowed with env %q", p, v)
				}
			}
			if Denied(`C:\cvtest\a`) { // nothing else is protected: the table is empty, not broken
				t.Errorf("plain path denied with env %q", v)
			}
		})
	}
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
		deny := func(p string) bool { return Denied(p) }
		_ = deny(suffix) // no panic on anything
		_ = Norm(suffix)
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
			for _, a := range winAllow {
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

// FuzzClean_CanonicalUnderOrEq: spelling (prefix, case, slashes) never changes the answer of clUnder.
func FuzzClean_CanonicalUnderOrEq(f *testing.F) {
	for i := uint8(0); i < 6; i++ {
		f.Add(`C:\Windows`, "System32", i, i+1)
		f.Add(`C:\PROGRA~1`, "x", i, uint8(0)) // 8.3 seed
		f.Add(`C:\Users\x`, `a\b`, i, i)
	}
	f.Fuzz(func(t *testing.T, root, sub string, m1, m2 uint8) {
		_ = canonUnder(root, sub) // no panic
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
		if !canonUnder(mangle(root+`\`+sub, m1), mangle(root, m2)) {
			t.Fatalf("%q not under %q", root+`\`+sub, root)
		}
		if canonUnder(mangle(root, m1), mangle(root+`\`+sub, m2)) {
			t.Fatalf("parent %q under child", root)
		}
	})
}
