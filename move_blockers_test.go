//go:build windows

package main

import (
	"strings"
	"testing"
)

const bdir = `C:\Apps\Game`

func TestMove_13BlockersTable(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		svcs  []svcEntry
		want  string // substring of the one expected message, "" = none
	}{
		{"AC1 sys file", []string{`bin\x.exe`, `drv\Foo.SYS`}, nil, `drv\Foo.SYS`},
		{"AC2 stopped auto service", nil, []svcEntry{{"MySvc", `"C:\Apps\Game\svc.exe" -k`, 2}}, "service MySvc"},
		{"AC2 boot service", nil, []svcEntry{{"Boot", `\??\C:\Apps\Game\b.sys`, 0}}, "service Boot"},
		{"AC3 appx manifest", []string{"AppxManifest.xml"}, nil, "AppxManifest.xml"},
		{"AC3 appx blockmap", []string{`x\appxblockmap.xml`}, nil, "appxblockmap.xml"},
		{"AC3 EAC folder", []string{`EasyAntiCheat\`, `EasyAntiCheat\a.dll`}, nil, `EasyAntiCheat\`},
		{"AC3 battleye exe", []string{`BEService.exe`, `BattlEye\`}, nil, "BattlEye"},
		{"AC3 vanguard exe", []string{`vanguard.exe`}, nil, "vanguard.exe"},
		{"AC4 ordinary folder", []string{`a.exe`, `data\x.dat`, `lib\y.dll`}, nil, ""},
		{"AC4 manual service", []string{"a.exe"}, []svcEntry{{"M", `C:\Apps\Game\a.exe`, 3}}, ""},
		{"AC4 disabled service", nil, []svcEntry{{"D", `C:\Apps\Game\a.exe`, 4}}, ""},
		{"service elsewhere", nil, []svcEntry{{"E", `C:\Other\a.exe`, 2}}, ""},
		{"service in sibling with same prefix", nil, []svcEntry{{"P", `C:\Apps\GameX\a.exe`, 2}}, ""},
		{"vanguard as plain file is no blocker", []string{`vanguard.txt`, `vanguard.dll`}, nil, ""},
		{"sys as a folder name is no blocker", []string{`x.sys\`}, nil, ""},
	}
	for _, c := range cases {
		got := blockersOf(bdir, c.files, c.svcs)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: want none, got %v", c.name, got)
			}
			continue
		}
		if len(got) == 0 || !strings.Contains(strings.ToLower(strings.Join(got, "\n")), strings.ToLower(c.want)) {
			t.Errorf("%s: want %q in %v", c.name, c.want, got)
		}
	}
}

// fake installs fake file and service lists for moveBlockers.
func fake(t *testing.T, files []string, svcs []svcEntry) {
	of, osv := listFilesFn, listServicesFn
	listFilesFn = func(string) []string { return files }
	listServicesFn = func() []svcEntry { return svcs }
	t.Cleanup(func() { listFilesFn, listServicesFn, forceMove = of, osv, false })
}

func TestMove_13PreflightRefusesAndForceWarns(t *testing.T) {
	_, src, dst := plan(t)
	src2, _ := finalPath(src)
	fake(t, []string{`drv\a.sys`}, []svcEntry{{"AutoSvc", src2 + `\svc.exe`, 2}})

	err := preflight(src, dst) // AC1 + AC2 through the real preflight
	if err == nil || !strings.Contains(err.Error(), "a.sys") || !strings.Contains(err.Error(), "AutoSvc") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("want refusal naming file and service, got %v", err)
	}

	forceMove = true // AC5
	out := captureOut(func() {
		if err := preflight(src, dst); err != nil {
			t.Fatalf("force: %v", err)
		}
	})
	if strings.Count(out, "warning (--force)") != 2 || !strings.Contains(out, "a.sys") || !strings.Contains(out, "AutoSvc") {
		t.Fatalf("each blocker must print as a warning, got %q", out)
	}
}

// Boot (0) and system (1) services refuse even with --force; nothing prints as a warning.
func TestMove_13HardBlockerIgnoresForce(t *testing.T) {
	_, src, dst := plan(t)
	src2, _ := finalPath(src)
	for _, img := range []string{src2 + `\drv\x.sys`, `\??\` + src2 + `\drv\x.sys`, `"` + src2 + `\svc.exe" -k`} {
		for _, start := range []uint32{0, 1} {
			fake(t, []string{`drv\x.sys`}, []svcEntry{{"BootSvc", img, start}})
			forceMove = true
			var err error
			out := captureOut(func() { err = preflight(src, dst) })
			if err == nil || !strings.Contains(err.Error(), "BootSvc") || !strings.Contains(err.Error(), "--force cannot override") {
				t.Errorf("Start=%d %s: want hard refusal with --force, got %v", start, img, err)
			}
			if strings.Contains(out, "warning (--force)") {
				t.Errorf("Start=%d: hard refusal must not print warnings, got %q", start, out)
			}
		}
	}
}

// An auto (2) service refuses by default and passes with --force and a warning.
func TestMove_13AutoServiceIsSoftBlocker(t *testing.T) {
	_, src, dst := plan(t)
	src2, _ := finalPath(src)
	fake(t, nil, []svcEntry{{"AutoSvc", src2 + `\svc.exe`, 2}})
	if err := preflight(src, dst); err == nil || strings.Contains(err.Error(), "cannot override") {
		t.Fatalf("want soft refusal, got %v", err)
	}
	forceMove = true
	out := captureOut(func() {
		if err := preflight(src, dst); err != nil {
			t.Fatalf("force: %v", err)
		}
	})
	if !strings.Contains(out, "warning (--force)") || !strings.Contains(out, "AutoSvc") {
		t.Fatalf("want warning, got %q", out)
	}
}

func TestMove_13PreflightOrdinaryFolderProceeds(t *testing.T) {
	_, src, dst := plan(t)
	src2, _ := finalPath(src)
	fake(t, []string{`a.exe`}, []svcEntry{{"Manual", src2 + `\a.exe`, 3}}) // AC4
	if err := preflight(src, dst); err != nil {
		t.Fatal(err)
	}
}

func TestMove_13RealScanOnTempFolder(t *testing.T) {
	_, src, _ := plan(t)
	if b := moveBlockers(src); len(b) != 0 {
		t.Fatalf("plain temp folder: %v", b)
	}
}
