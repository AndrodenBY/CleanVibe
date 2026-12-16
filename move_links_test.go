//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linkedApp(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "app")
	mkApp(t, src)
	orig := filepath.Join(src, "sub", "deep", "b.bin") // 5000 bytes
	if err := os.Link(orig, filepath.Join(src, "b-link.bin")); err != nil {
		t.Skip("hard links not supported here:", err)
	}
	return src
}

// CV-QA-7: was TestHardLinksCounted.
func TestMove_HardLinksCounted(t *testing.T) {
	linked, extra, unknown := hardLinks(linkedApp(t))
	if linked != 2 || extra != 5000 || unknown != 0 {
		t.Fatalf("got linked=%d extra=%d unknown=%d", linked, extra, unknown)
	}
}

// CV-QA-7: was TestHardLinksNoneIsSilent.
func TestMove_HardLinksNoneIsSilent(t *testing.T) {
	src := filepath.Join(t.TempDir(), "app")
	mkApp(t, src)
	if l, e, u := hardLinks(src); l != 0 || e != 0 || u != 0 {
		t.Fatalf("got %d %d %d", l, e, u)
	}
	isolate(t)
	crossVol(t)
	fakeFree(t, 0)
	out := captureOut(func() { moveCtx(t.Context(), src, filepath.Join(t.TempDir(), "dst")) })
	if strings.Contains(out, "hard") {
		t.Fatalf("unexpected warning: %s", out)
	}
}

// CV-QA-7: was TestMoveWarnsAboutHardLinks.
func TestMove_WarnsAboutHardLinks(t *testing.T) {
	src := linkedApp(t)
	isolate(t)
	crossVol(t)
	fakeFree(t, 0)
	out := captureOut(func() { moveCtx(t.Context(), src, filepath.Join(t.TempDir(), "dst")) })
	if !strings.Contains(out, "2 hard-linked files") {
		t.Fatalf("no warning: %s", out)
	}
}

// CV-QA-7: was TestHardLinkExtraInSpaceCheck.
func TestMove_HardLinkExtraInSpaceCheck(t *testing.T) {
	src := linkedApp(t)
	isolate(t)
	crossVol(t)
	fakeFree(t, needBytes(dirSize(src))) // enough without the extra bytes
	err := moveCtx(t.Context(), src, filepath.Join(t.TempDir(), "dst"))
	if err == nil || !strings.Contains(err.Error(), "not enough space") {
		t.Fatalf("want space error, got %v", err)
	}
}

// CV-QA-7: was TestHardLinkProbeFailureDoesNotBlock.
func TestMove_HardLinkProbeFailureDoesNotBlock(t *testing.T) {
	src := linkedApp(t)
	old := fileLinks
	defer func() { fileLinks = old }()
	fileLinks = func(string) (uint32, linkKey, error) { return 0, linkKey{}, errors.New("denied") }
	if l, e, u := hardLinks(src); l != 0 || e != 0 || u != 3 {
		t.Fatalf("got %d %d %d", l, e, u)
	}
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	dst := filepath.Join(t.TempDir(), "dst")
	out := captureOut(func() {
		if err := moveCtx(t.Context(), src, dst); err != nil && !strings.Contains(err.Error(), "link") {
			t.Log(err) // copy may reject the link later; the probe itself must not
		}
	})
	if !strings.Contains(out, "could not check 3 files") || !strings.Contains(out, "[1/4]") {
		t.Fatalf("probe blocked or silent: %s", out)
	}
}
