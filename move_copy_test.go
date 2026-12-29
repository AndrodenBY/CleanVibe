//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var bg = context.Background()

// CV-QA-7: was TestT3_P1_RobocopyExitCodes.
func TestMove_T3_P1_RobocopyExitCodes(t *testing.T) {
	for c, want := range map[int]bool{0: true, 1: true, 2: true, 3: true, 4: false, 5: false, 6: false, 7: false, 8: false, 9: false, 16: false, -1: false} {
		if robocopyOK(c) != want {
			t.Errorf("robocopyOK(%d) != %v", c, want)
		}
	}
}

// CV-QA-7: was TestT3_P2_ArgsAdminAndNot.
func TestMove_T3_P2_ArgsAdminAndNot(t *testing.T) {
	for _, admin := range []bool{true, false} {
		a := strings.Join(robocopyArgs(`C:\s`, `D:\d`, admin), " ")
		contains(t, a, `C:\s D:\d`, "/E", "/DCOPY:DAT", "/R:1", "/W:1", "/XJ")
		if admin && !strings.Contains(a, "/COPYALL") || !admin && !strings.Contains(a, "/COPY:DATS") {
			t.Errorf("admin=%v: %s", admin, a)
		}
		if admin == strings.Contains(a, "/COPY:DATS") {
			t.Errorf("wrong copy flag for admin=%v: %s", admin, a)
		}
	}
}

// CV-QA-7: was TestT3_P3_NestedAndSpecialNames.
func TestMove_T3_P3_NestedAndSpecialNames(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "ünï app & 100%"), filepath.Join(root, "out", "копия")
	for _, d := range []string{"with space", "a&b", "100%PATH%", "нет", `x\y\z`, "empty ü"} {
		os.MkdirAll(filepath.Join(src, d), 0o755)
		if !strings.HasPrefix(d, "empty") {
			os.WriteFile(filepath.Join(src, d, "ф i&l e %1.txt"), []byte(d), 0o644)
		}
	}
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	sameTree(t, src, dst)
	if b, err := os.ReadFile(filepath.Join(dst, "нет", "ф i&l e %1.txt")); err != nil || string(b) != "нет" {
		t.Fatalf("content: %v %q", err, b)
	}
}

// CV-QA-7: was TestT3_P4_AttributesAndTimes.
func TestMove_T3_P4_AttributesAndTimes(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "app"), filepath.Join(root, "out")
	mkApp(t, src)
	hidden, ro, a := filepath.Join(src, "hidden.txt"), filepath.Join(src, "ro.txt"), filepath.Join(src, "sub", "a.txt")
	os.WriteFile(hidden, []byte("h"), 0o644)
	os.WriteFile(ro, []byte("r"), 0o644)
	old := time.Date(2015, 3, 4, 5, 6, 7, 0, time.UTC)
	os.Chtimes(a, old, old)
	setAttr(t, hidden, windows.FILE_ATTRIBUTE_HIDDEN)
	setAttr(t, ro, windows.FILE_ATTRIBUTE_READONLY)
	t.Cleanup(func() {
		setAttr(t, ro, windows.FILE_ATTRIBUTE_NORMAL)
		setAttr(t, filepath.Join(dst, "ro.txt"), windows.FILE_ATTRIBUTE_NORMAL)
	})
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dst, "sub", "a.txt")); err != nil || !st.ModTime().Equal(old) {
		t.Fatalf("mtime lost: %v", err)
	}
	if getAttr(filepath.Join(dst, "hidden.txt"))&windows.FILE_ATTRIBUTE_HIDDEN == 0 || getAttr(filepath.Join(dst, "ro.txt"))&windows.FILE_ATTRIBUTE_READONLY == 0 {
		t.Fatal("attributes lost")
	}
	if !exists(filepath.Join(dst, "empty")) {
		t.Fatal("empty folder lost")
	}
}

// CV-QA-7: was TestT3_P5_LongPath.
func TestMove_T3_P5_LongPath(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "app"), filepath.Join(root, "out")
	long := src
	for _, c := range "defgh" {
		long = filepath.Join(long, strings.Repeat(string(c), 60))
	}
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(long, "long.txt"), []byte("L"), 0o644)
	if len(filepath.Join(long, "long.txt")) < 300 {
		t.Fatal("path too short for the test")
	}
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, strings.TrimPrefix(filepath.Join(long, "long.txt"), src))); err != nil {
		t.Fatal(err)
	}
}

func aclOf(p string) string {
	out, _ := exec.Command("icacls", p).CombinedOutput()
	var keep []string
	for _, l := range strings.Split(strings.ReplaceAll(string(out), p, ""), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "processed") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "|")
}

// CV-QA-7: was TestT3_P6_DACLPreserved.
func TestMove_T3_P6_DACLPreserved(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "app"), filepath.Join(root, "out")
	mkApp(t, src)
	f := filepath.Join(src, "sub", "a.txt")
	before := aclOf(f)
	if out, err := exec.Command("icacls", f, "/grant", "*S-1-5-32-545:(R)").CombinedOutput(); err != nil {
		t.Skip("icacls /grant failed:", string(out))
	}
	want := aclOf(f)
	if want == before {
		t.Skip("icacls did not change the ACL")
	}
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	if got := aclOf(filepath.Join(dst, "sub", "a.txt")); got != want {
		t.Fatalf("ACL differs:\n got  %s\n want %s", got, want)
	}
}

// CV-QA-7: was TestT3_P7_OwnerPreserved.
func TestMove_T3_P7_OwnerPreserved(t *testing.T) {
	if !elevated() {
		t.Skip("owner and audit copy (/COPYALL) needs an elevated process; run the tests as admin to cover it")
	}
	root := t.TempDir()
	src, dst := filepath.Join(root, "app"), filepath.Join(root, "out")
	mkApp(t, src)
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	owner := func(p string) string {
		// Not Get-Acl: powershell.exe under pwsh 7 inherits its PSModulePath and cannot load the module (CV-CI-7).
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		sid, _, err := sd.Owner()
		if err != nil {
			t.Fatal(err)
		}
		return sid.String()
	}
	if a, b := owner(filepath.Join(src, "sub", "a.txt")), owner(filepath.Join(dst, "sub", "a.txt")); a == "" || a != b {
		t.Fatalf("owner %q vs %q", a, b)
	}
}

// CV-QA-7: was TestT3_P8_EmptySource.
func TestMove_T3_P8_EmptySource(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "app"), filepath.Join(root, "out")
	os.MkdirAll(src, 0o755)
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	if m, err := listTree(dst); err != nil || len(m) != 0 {
		t.Fatalf("want empty folder, got %v %v", m, err)
	}
}

// CV-QA-7: was TestT3_P9_VerifyEqualTrees.
func TestMove_T3_P9_VerifyEqualTrees(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	mkApp(t, a)
	mkApp(t, b)
	if err := verifyCopy(a, b); err != nil {
		t.Fatal(err)
	}
}

// CV-QA-7: was TestT3_P10_FindLinkNone.
func TestMove_T3_P10_FindLinkNone(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a")
	mkApp(t, a)
	if l := findLink(a); l != "" {
		t.Fatalf("got %s", l)
	}
}

// CV-QA-7: was TestT3_P11_TailTrims.
func TestMove_T3_P11_TailTrims(t *testing.T) {
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, fmt.Sprint("line", i))
	}
	got := strings.Split(tail(strings.Join(lines, "\n"), 15), "\n")
	if len(got) != 15 || got[0] != "line15" || got[14] != "line29" {
		t.Fatalf("got %v", got)
	}
	if tail("a\nb\n", 15) != "a\nb" {
		t.Fatal("short input changed")
	}
}

// CV-QA-7: was TestT3_P12_ListTreeCaseInsensitive.
func TestMove_T3_P12_ListTreeCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Sub"), 0o755)
	os.WriteFile(filepath.Join(root, "Sub", "A.TXT"), []byte("abc"), 0o644)
	m, err := listTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if m["sub"].size != -1 || m[`sub\a.txt`].size != 3 || len(m) != 2 {
		t.Fatalf("got %v", m)
	}
}

// CV-QA-7: was TestT3_N1_VerifyMissingAndSize.
func TestMove_T3_N1_VerifyMissingAndSize(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	mkApp(t, a)
	mkApp(t, b)
	os.WriteFile(filepath.Join(b, "sub", "a.txt"), []byte("hello!!"), 0o644)
	os.Remove(filepath.Join(b, "sub", "deep", "b.bin"))
	err := verifyCopy(a, b)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "size differs", "a.txt", "missing in copy", "b.bin")
}

// CV-QA-7: was TestT3_N2_VerifyExtraFile.
func TestMove_T3_N2_VerifyExtraFile(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	mkApp(t, a)
	mkApp(t, b)
	os.WriteFile(filepath.Join(b, "extra.txt"), nil, 0o644)
	err := verifyCopy(a, b)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "extra in copy", "extra.txt")
}

// CV-QA-7: was TestT3_N3_DiffCappedAtFive.
func TestMove_T3_N3_DiffCappedAtFive(t *testing.T) {
	a := map[string]treeEntry{}
	for i := 0; i < 8; i++ {
		a[fmt.Sprintf("f%d", i)] = treeEntry{size: 1}
	}
	d := diffTrees(a, map[string]treeEntry{})
	if len(d) != 5 || d[0] != "missing in copy: f0" || d[4] != "missing in copy: f4" {
		t.Fatalf("got %v", d)
	}
}

// CV-QA-7: was TestT3_N4_VerifyFailureRemovesTarget.
func TestMove_T3_N4_VerifyFailureRemovesTarget(t *testing.T) {
	isolate(t)
	verifyFn = func(a, b string) error { return errors.New("injected verify failure") }
	_, src, dst := plan(t)
	err := copyVerified(bg, src, dst)
	if err == nil || !strings.Contains(err.Error(), "injected") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || !intact(src) {
		t.Fatal("target left behind or source damaged")
	}
}

// CV-QA-7: was TestT3_N5_LinkInsideRefused.
func TestMove_T3_N5_LinkInsideRefused(t *testing.T) {
	_, src, dst := plan(t)
	other := filepath.Join(filepath.Dir(src), "other")
	os.MkdirAll(other, 0o755)
	if err := makeJunction(filepath.Join(src, "sub", "lnk"), other); err != nil {
		t.Fatal(err)
	}
	err := copyVerified(bg, src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "lnk")
	if exists(dst) || !exists(filepath.Join(other)) {
		t.Fatal("state changed")
	}
}

// CV-QA-7: was TestT3_N6_RobocopyFailureReported.
func TestMove_T3_N6_RobocopyFailureReported(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "out")
	err := copyVerified(bg, filepath.Join(root, "missing"), dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "robocopy failed")
	if exists(dst) {
		t.Fatal("target left behind")
	}
}

// CV-QA-7: was TestT3_N7_ListTreeMissingRoot.
func TestMove_T3_N7_ListTreeMissingRoot(t *testing.T) {
	if _, err := listTree(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error")
	}
}

// CV-QA-7: was TestT3_N8_VerifyMissingTargetFolder.
func TestMove_T3_N8_VerifyMissingTargetFolder(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	mkApp(t, a)
	if err := verifyCopy(a, filepath.Join(root, "nope")); err == nil {
		t.Fatal("expected error")
	}
}

// AC3: a copied file with another time fails verify.
// CV-QA-7: was TestMove11_N1_VerifyTimeDiffers.
func TestMove_11_N1_VerifyTimeDiffers(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	mkApp(t, a)
	mkApp(t, b)
	now := time.Now()
	for _, d := range []string{a, b} { // same times first, so only the one change below differs
		os.Chtimes(filepath.Join(d, "sub", "a.txt"), now, now)
		os.Chtimes(filepath.Join(d, "sub", "deep", "b.bin"), now, now)
	}
	if err := verifyCopy(a, b); err != nil {
		t.Fatal(err)
	}
	h := now.Add(-time.Hour)
	os.Chtimes(filepath.Join(b, "sub", "a.txt"), h, h)
	err := verifyCopy(a, b)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "time differs", "a.txt")
}

// AC3: on a time difference copyVerified removes the target and keeps the source.
// CV-QA-7: was TestMove11_N2_CopyVerifiedRemovesTargetOnTimeDiff.
func TestMove_11_N2_CopyVerifiedRemovesTargetOnTimeDiff(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	verifyFn = func(a, b string) error {
		h := time.Now().Add(-time.Hour)
		os.Chtimes(filepath.Join(b, "sub", "a.txt"), h, h)
		return verifyCopy(a, b)
	}
	err := copyVerified(bg, src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "time differs")
	if _, e := os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("target not removed")
	}
	if _, e := os.Stat(filepath.Join(src, "sub", "a.txt")); e != nil {
		t.Fatal("source touched")
	}
}

// AC4: a real robocopy keeps file times, and folder times are not compared.
// CV-QA-7: was TestMove11_P1_RealCopyPassesAndFolderTimeIgnored.
func TestMove_11_P1_RealCopyPassesAndFolderTimeIgnored(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(src, "sub", "a.txt"), old, old)
	if err := copyVerified(bg, src, dst); err != nil {
		t.Fatal(err)
	}
	h := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(dst, "sub"), h, h) // folder time differs
	if err := verifyCopy(src, dst); err != nil {
		t.Fatalf("folder time caused a failure: %v", err)
	}
}

// Robocopy copies alternate data streams. copyVerified keeps them, and verify fails when the copy lacks one.
func TestMove_ADS_CopiedAndVerified(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	mkApp(t, src)
	f := filepath.Join(src, "sub", "a.txt")
	if err := os.WriteFile(f+":extra", []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyVerified(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	if s, err := fileStreams(filepath.Join(dst, "sub", "a.txt")); err != nil || s != ":extra:6" {
		t.Fatalf("copy streams %q, %v", s, err)
	}
	if err := os.Remove(filepath.Join(dst, "sub", "a.txt") + ":extra"); err != nil {
		t.Fatal(err)
	}
	err := verifyCopy(src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "data streams differ", "a.txt")
}
