//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func detailsOut(t *testing.T, dirs ...string) string {
	oi, oc := installedAppsFn, collectRelatedFn
	t.Cleanup(func() { installedAppsFn, collectRelatedFn = oi, oc })
	installedAppsFn = func() []appInfo {
		var l []appInfo
		for _, d := range dirs {
			l = append(l, appInfo{Name: filepath.Base(d), Dir: d, Source: "folder", Size: 1})
		}
		return l
	}
	collectRelatedFn = func() []relRec { return nil }
	var w bytes.Buffer
	if err := appsCmd([]string{"--details"}, &w); err != nil {
		t.Fatal(err)
	}
	return w.String()
}

func TestApps_MoveStatusDetails(t *testing.T) {
	root := t.TempDir()
	bad, ok := filepath.Join(root, "Bad"), filepath.Join(root, "Ok")
	for _, d := range []string{bad, ok} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]string{bad: {`drv\a.sys`}, ok: {`a.exe`}}
	of, osv := listFilesFn, listServicesFn
	t.Cleanup(func() { listFilesFn, listServicesFn = of, osv })
	listFilesFn = func(d string) []string { return files[d] }
	listServicesFn = func() []svcEntry { return []svcEntry{{"BootSvc", ok + `\x.sys`, 0}, {"Man", bad + `\m.exe`, 3}} }

	out := detailsOut(t, bad, ok)
	lines := strings.Split(out, "\n")
	var badMove, okMove string
	for i, l := range lines {
		if strings.HasSuffix(l, bad) && i+1 < len(lines) {
			badMove = lines[i+1]
		}
		if strings.HasSuffix(l, ok) && i+1 < len(lines) {
			okMove = lines[i+1]
		}
	}
	if !strings.Contains(badMove, "blocked:") || !strings.Contains(badMove, `drv\a.sys`) { // AC1
		t.Errorf("bad: %q", badMove)
	}
	if !strings.Contains(okMove, "blocked:") || !strings.Contains(okMove, "service BootSvc") { // AC1 service
		t.Errorf("ok-with-service: %q", okMove)
	}
	if strings.Contains(badMove, "Man") { // manual service is no blocker
		t.Errorf("manual service listed: %q", badMove)
	}
}

func TestApps_MoveStatusMovableAndUnknown(t *testing.T) {
	root := t.TempDir()
	ok := filepath.Join(root, "Ok")
	if err := os.MkdirAll(ok, 0o755); err != nil {
		t.Fatal(err)
	}
	of, osv := listFilesFn, listServicesFn
	t.Cleanup(func() { listFilesFn, listServicesFn = of, osv })
	listFilesFn = func(string) []string { return []string{`a.exe`, `data\x.dat`} }
	listServicesFn = func() []svcEntry { return nil }

	if got := moveStatus(ok, nil); got != "movable" { // AC2
		t.Errorf("got %q", got)
	}
	if got := moveStatus(filepath.Join(root, "missing"), nil); !strings.HasPrefix(got, "unknown") { // AC3
		t.Errorf("got %q", got)
	}
	out := detailsOut(t, filepath.Join(root, "missing"), ok) // AC3: apps still finishes
	if !strings.Contains(out, "move: unknown") || !strings.Contains(out, "move: movable") {
		t.Errorf("out: %q", out)
	}
}

func TestApps_MoveStatusOnlyWithDetails(t *testing.T) {
	oi, oc, osv := installedAppsFn, collectRelatedFn, listServicesFn
	t.Cleanup(func() { installedAppsFn, collectRelatedFn, listServicesFn = oi, oc, osv })
	installedAppsFn = func() []appInfo { return []appInfo{{Name: "A", Dir: t.TempDir(), Size: 1}} }
	collectRelatedFn = func() []relRec { return nil }
	called := false
	listServicesFn = func() []svcEntry { called = true; return nil }
	var w bytes.Buffer
	if err := appsCmd(nil, &w); err != nil || called || strings.Contains(w.String(), "move:") {
		t.Errorf("plain apps ran checks: called=%v out=%q err=%v", called, w.String(), err)
	}
}
