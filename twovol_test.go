//go:build windows && twovol

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// CV-CI-6: real two-volume tests. scripts/twovol.ps1 creates the second volume and sets
// CLEANVIBE_TWOVOL to its drive (for example "X:"). Without it every test skips.
// Run: scripts/twovol.ps1 (elevated). Everything lives in temp folders on both volumes.

// twoVol returns a fresh folder on the second volume, removed at test end.
func twoVol(t *testing.T) string {
	t.Helper()
	d := os.Getenv("CLEANVIBE_TWOVOL")
	if d == "" {
		t.Skip("CLEANVIBE_TWOVOL not set: run scripts/twovol.ps1")
	}
	root := filepath.Join(d+`\`, "cvtwovol-"+strings.NewReplacer(`/`, "_", `\`, "_").Replace(t.Name()))
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	return root
}

func twoVolGUID(t *testing.T) string {
	t.Helper()
	root, _ := windows.UTF16PtrFromString(os.Getenv("CLEANVIBE_TWOVOL") + `\`)
	var name [windows.MAX_PATH]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &name[0], uint32(len(name))); err != nil {
		t.Fatal(err)
	}
	return windows.UTF16ToString(name[:])
}

// AC2: real move to the second volume (no test hook: the volumes really differ), then undo.
func TestMove_TwoVol_MoveAndUndo(t *testing.T) {
	e := newE2E(t)
	e.dst = filepath.Join(twoVol(t), "FakeApp")
	before := e2eHash(t, e.src)
	out, code := e.runBin(e2ePlainBinary(t), nil, "move", e.src, e.dst)
	if code != 0 {
		t.Fatalf("move failed (%d): %s", code, out)
	}
	if !strings.Contains(out, "[2/4] copying") {
		t.Fatalf("copy path not used: %s", out)
	}
	if !isJunction(e.src) || !e2eIsPlainDir(e.dst) {
		t.Fatal("source is not a junction or target is not a plain folder")
	}
	if e2eHash(t, e.dst) != before {
		t.Fatal("target is missing files or differs")
	}
	if got := e2eRunFake(t, e.src); got != "hello-data|deep-data" {
		t.Fatalf("fake app via the junction printed %q", got)
	}
	if out, code := e.runBin(e2ePlainBinary(t), nil, "undo", e.src); code != 0 {
		t.Fatalf("undo failed (%d): %s", code, out)
	}
	if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before || exists(e.dst) {
		t.Fatal("undo did not restore the folder")
	}
}

// Negative: a refused move (target exists) changes nothing on either volume.
func TestMove_TwoVol_TargetExistsRefused(t *testing.T) {
	e := newE2E(t)
	e.dst = filepath.Join(twoVol(t), "FakeApp")
	e2eWrite(t, filepath.Join(e.dst, "keep.txt"), "keep")
	before := e2eHash(t, e.src)
	out, code := e.runBin(e2ePlainBinary(t), nil, "move", e.src, e.dst)
	if code == 0 {
		t.Fatalf("move into an existing target was accepted: %s", out)
	}
	if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before || !exists(filepath.Join(e.dst, "keep.txt")) {
		t.Fatal("a refused move changed something")
	}
}

// Hard links across volumes: the move warns and the copies are separate files (no link survives).
func TestMove_TwoVol_HardLinkCount(t *testing.T) {
	e := newE2E(t)
	e.dst = filepath.Join(twoVol(t), "FakeApp")
	if err := os.Link(filepath.Join(e.src, "data.txt"), filepath.Join(e.src, "data-link.txt")); err != nil {
		t.Skip("no hard links here:", err)
	}
	if n, _, _ := hardLinks(e.src); n != 2 {
		t.Fatalf("source: %d hard-linked files, want 2", n)
	}
	out, code := e.runBin(e2ePlainBinary(t), nil, "move", e.src, e.dst)
	if code != 0 {
		t.Fatalf("move failed (%d): %s", code, out)
	}
	if !strings.Contains(out, "2 hard-linked files will be copied as full files") {
		t.Fatalf("no hard link warning: %s", out)
	}
	if n, _, _ := hardLinks(e.dst); n != 0 {
		t.Fatalf("target still has %d hard-linked files, want 0", n)
	}
	a, _ := os.ReadFile(filepath.Join(e.dst, "data-link.txt"))
	if string(a) != "hello-data" {
		t.Fatalf("link copy holds %q", a)
	}
}

// CV-MOVE-10 AC3: a target under a mount-point folder of the second volume takes the copy path
// and the files land on that volume.
func TestMove_TwoVol_MountPointTarget(t *testing.T) {
	e := newE2E(t)
	twoVol(t) // skips without the second volume
	mnt := filepath.Join(t.TempDir(), "mnt")
	if err := os.MkdirAll(mnt, 0o755); err != nil {
		t.Fatal(err)
	}
	guid := twoVolGUID(t)
	if out, err := exec.Command("mountvol", mnt, guid).CombinedOutput(); err != nil {
		t.Fatalf("mountvol: %v %s", err, out)
	}
	t.Cleanup(func() { exec.Command("mountvol", mnt, "/D").Run() })
	t.Cleanup(func() { os.RemoveAll(filepath.Join(os.Getenv("CLEANVIBE_TWOVOL")+`\`, "FakeApp")) })
	e.dst = filepath.Join(mnt, "FakeApp")
	before := e2eHash(t, e.src)
	out, code := e.runBin(e2ePlainBinary(t), nil, "move", e.src, e.dst)
	if code != 0 {
		t.Fatalf("move failed (%d): %s", code, out)
	}
	if !strings.Contains(out, "[2/4] copying") {
		t.Fatalf("mount-point target did not take the copy path: %s", out)
	}
	if e2eHash(t, filepath.Join(os.Getenv("CLEANVIBE_TWOVOL")+`\`, "FakeApp")) != before {
		t.Fatal("files are not on the second volume")
	}
	if out, code := e.runBin(e2ePlainBinary(t), nil, "undo", e.src); code != 0 {
		t.Fatalf("undo failed (%d): %s", code, out)
	}
	if !e2eIsPlainDir(e.src) || e2eHash(t, e.src) != before {
		t.Fatal("undo did not restore the folder")
	}
}

// The non-admin copy arguments (/COPY:DATS) work across two real volumes. The test itself is elevated,
// so it runs robocopy with the non-admin arguments by hand.
func TestMove_TwoVol_NonAdminCopyArgs(t *testing.T) {
	e := newE2E(t)
	dst := filepath.Join(twoVol(t), "copy")
	args := robocopyArgs(e.src, dst, false)
	if !strings.Contains(strings.Join(args, " "), "/COPY:DATS") {
		t.Fatalf("args %v lack /COPY:DATS", args)
	}
	out, err := exec.Command("robocopy", args...).CombinedOutput()
	if ee, ok := err.(*exec.ExitError); (err != nil && !ok) || (ok && !robocopyOK(ee.ExitCode())) {
		t.Fatalf("robocopy failed: %v %s", err, out)
	}
	if e2eHash(t, dst) != e2eHash(t, e.src) {
		t.Fatal("copy differs from the source")
	}
}

// CV-CLEAN-12 step 1: small Recycle Bin quota on the second volume.
// The guard must skip a file bigger than the quota. The test also sends it to the real shell and
// logs what happens (the experiment the CV-CLEAN-12 ticket asked for).
func TestClean_TwoVol_SmallQuotaGuard(t *testing.T) {
	dir := twoVol(t)
	vol := os.Getenv("CLEANVIBE_TWOVOL")
	g := twoVolGUID(t)
	key := recycleKey + strings.TrimSuffix(strings.TrimPrefix(g, `\\?\Volume`), `\`)
	k, existed, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		t.Skip("cannot write HKCU:", err)
	}
	// Explorer creates the key itself when the new volume appears, so it usually exists.
	// The volume is the temporary one, but restore what was there anyway.
	old, _, oldErr := k.GetIntegerValue("MaxCapacity")
	t.Cleanup(func() {
		switch {
		case !existed:
			registry.DeleteKey(registry.CURRENT_USER, key)
		case oldErr == nil:
			if r, err := registry.OpenKey(registry.CURRENT_USER, key, registry.SET_VALUE); err == nil {
				r.SetDWordValue("MaxCapacity", uint32(old))
				r.Close()
			}
		default:
			if r, err := registry.OpenKey(registry.CURRENT_USER, key, registry.SET_VALUE); err == nil {
				r.DeleteValue("MaxCapacity")
				r.Close()
			}
		}
	})
	if err := k.SetDWordValue("MaxCapacity", 1); err != nil { // 1 MB
		k.Close()
		t.Fatal(err)
	}
	k.Close()

	big := filepath.Join(dir, "big.bin")
	small := filepath.Join(dir, "small.txt")
	if err := os.WriteFile(big, make([]byte, 5<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	e2eWrite(t, small, "tiny")

	// The test init() fakes an unlimited bin; this test needs the real one.
	oldCap := recycleCapFn
	recycleCapFn = recycleCapacity
	t.Cleanup(func() { recycleCapFn = oldCap })

	capB, _, err := recycleCapacity(vol)
	if err != nil || capB != 1<<20 {
		t.Fatalf("recycleCapacity = %d, %v; want 1 MB", capB, err)
	}
	ok, skipped := recycleGuard([]clBatched{{big, 5 << 20}, {small, 4}})
	if len(skipped) != 1 || skipped[0].path != big || !strings.Contains(skipped[0].why, "too big") {
		t.Fatalf("big file not skipped: skipped=%v", skipped)
	}
	if len(ok) != 1 || ok[0].path != small {
		t.Fatalf("small file not allowed: ok=%v", ok)
	}
	// Experiment: what does the real shell do with the oversized file? Log only.
	_, usedBefore, _ := recycleCapacity(vol)
	rerr := clRecycle([]string{big})
	_, usedAfter, uerr := recycleCapacity(vol)
	t.Logf("real SHFileOperation on a 5 MB file with a 1 MB quota: err=%v, file still exists=%v, bin bytes before=%d after=%d (read err %v)",
		rerr, exists(big), usedBefore, usedAfter, uerr)
}
