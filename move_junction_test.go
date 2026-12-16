//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// CV-QA-7: was TestT6_P1_SpecialNames.
func TestMove_T6_P1_SpecialNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"plain", "a&b", "100%PATH%x", "c^d e", `x & echo hacked`, "ünï", "(paren) [br]"} {
		target, link := filepath.Join(root, "t "+name), filepath.Join(root, "l "+name)
		os.MkdirAll(target, 0o755)
		os.WriteFile(filepath.Join(target, "f.txt"), []byte(name), 0o644)
		if err := makeJunction(link, target); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b, err := os.ReadFile(filepath.Join(link, "f.txt")); err != nil || string(b) != name {
			t.Fatalf("%s: read through link: %v %q", name, err, b)
		}
		if !isJunction(link) {
			t.Fatalf("%s: isJunction false", name)
		}
	}
	if exists(filepath.Join(root, "hacked")) {
		t.Fatal("shell text was executed")
	}
}

// CV-QA-7: was TestT6_P2_IsJunctionPlainFileMissing.
func TestMove_T6_P2_IsJunctionPlainFileMissing(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "f")
	os.WriteFile(f, nil, 0o644)
	for _, p := range []string{root, f, filepath.Join(root, "missing"), "bad\x00name"} {
		if isJunction(p) {
			t.Errorf("isJunction(%q) = true", p)
		}
	}
}

// CV-QA-7: was TestT6_P3_RemoveKeepsTarget.
func TestMove_T6_P3_RemoveKeepsTarget(t *testing.T) {
	root := t.TempDir()
	target, link := filepath.Join(root, "t"), filepath.Join(root, "l")
	mkApp(t, target)
	if err := makeJunction(link, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if exists(link) || !intact(target) {
		t.Fatal("link not removed or target damaged")
	}
}

// CV-QA-7: was TestT6_P4_UnicodeTarget.
func TestMove_T6_P4_UnicodeTarget(t *testing.T) {
	root := t.TempDir()
	target, link := filepath.Join(root, "цель ü"), filepath.Join(root, "ссылка")
	mkApp(t, target)
	if err := makeJunction(link, target); err != nil {
		t.Fatal(err)
	}
	if !intact(target) {
		t.Fatal("target")
	}
	if b, err := os.ReadFile(filepath.Join(link, "sub", "a.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("%v %q", err, b)
	}
}

// CV-QA-7: was TestT6_N1_ExistingFolderUntouched.
func TestMove_T6_N1_ExistingFolderUntouched(t *testing.T) {
	root := t.TempDir()
	target, link := filepath.Join(root, "t"), filepath.Join(root, "l")
	os.MkdirAll(target, 0o755)
	os.MkdirAll(link, 0o755)
	os.WriteFile(filepath.Join(link, "keep"), []byte("k"), 0o644)
	if err := makeJunction(link, target); err == nil {
		t.Fatal("expected error")
	}
	if !exists(filepath.Join(link, "keep")) || isJunction(link) {
		t.Fatal("existing folder changed")
	}
}

// CV-QA-7: was TestT6_N2_TargetMissingNoLeftover.
func TestMove_T6_N2_TargetMissingNoLeftover(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "l")
	if err := makeJunction(link, filepath.Join(root, "nope")); err == nil || exists(link) {
		t.Fatalf("err=%v exists=%v", err, exists(link))
	}
}

// CV-QA-7: was TestT6_N3_TargetIsFile.
func TestMove_T6_N3_TargetIsFile(t *testing.T) {
	root := t.TempDir()
	f, link := filepath.Join(root, "f"), filepath.Join(root, "l")
	os.WriteFile(f, nil, 0o644)
	if err := makeJunction(link, f); err == nil || exists(link) {
		t.Fatalf("err=%v exists=%v", err, exists(link))
	}
}

// CV-QA-7: was TestT6_N4_LinkParentMissing.
func TestMove_T6_N4_LinkParentMissing(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "t")
	os.MkdirAll(target, 0o755)
	link := filepath.Join(root, "no", "parent", "l")
	if err := makeJunction(link, target); err == nil || exists(filepath.Join(root, "no")) {
		t.Fatalf("err=%v", err)
	}
}

// CV-QA-7: was TestT6_N5_NulInName.
func TestMove_T6_N5_NulInName(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "t")
	os.MkdirAll(target, 0o755)
	if err := makeJunction(filepath.Join(root, "a\x00b"), target); err == nil {
		t.Fatal("expected error")
	}
	if exists(filepath.Join(root, "a")) {
		t.Fatal("folder made")
	}
}

// CV-QA-7: was TestT6_N6_LinkIsExistingFile.
func TestMove_T6_N6_LinkIsExistingFile(t *testing.T) {
	root := t.TempDir()
	target, link := filepath.Join(root, "t"), filepath.Join(root, "l")
	os.MkdirAll(target, 0o755)
	os.WriteFile(link, []byte("data"), 0o644)
	if err := makeJunction(link, target); err == nil {
		t.Fatal("expected error")
	}
	if b, _ := os.ReadFile(link); string(b) != "data" {
		t.Fatal("file changed")
	}
}
