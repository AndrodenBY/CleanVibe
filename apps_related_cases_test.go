//go:build windows

package main

import (
	"encoding/binary"
	"testing"
)

// lnk builds a .lnk: optional IDList of idLen bytes, then a LinkInfo block.
func lnk(flags uint32, idLen int, liFlags uint32, base, suffix string, baseOff, sufOff int64, sizeDelta int) []byte {
	hdr := make([]byte, 0x4C)
	binary.LittleEndian.PutUint32(hdr, 0x4C)
	binary.LittleEndian.PutUint32(hdr[0x14:], flags)
	out := hdr
	if flags&1 != 0 {
		id := make([]byte, 2+idLen)
		binary.LittleEndian.PutUint16(id, uint16(idLen))
		out = append(out, id...)
	}
	li := make([]byte, 28)
	bo := uint32(len(li))
	li = append(li, append([]byte(base), 0)...)
	so := uint32(len(li))
	li = append(li, append([]byte(suffix), 0)...)
	if baseOff >= 0 {
		bo = uint32(baseOff)
	}
	if sufOff >= 0 {
		so = uint32(sufOff)
	}
	binary.LittleEndian.PutUint32(li, uint32(len(li)+sizeDelta))
	binary.LittleEndian.PutUint32(li[4:], 28)
	binary.LittleEndian.PutUint32(li[8:], liFlags)
	binary.LittleEndian.PutUint32(li[16:], bo)
	binary.LittleEndian.PutUint32(li[24:], so)
	return append(out, li...)
}

// CV-QA-7: was TestLnkCases.
func TestApps_LnkCases(t *testing.T) {
	good := lnk(2, 0, 1, `C:\Apps\X`, `\x.exe`, -1, -1, 0)
	cases := []struct {
		id   string
		b    []byte
		want string
	}{
		{"P1", good, `C:\Apps\X\x.exe`},
		{"P2", lnk(3, 17, 1, `C:\Apps\Y`, `\y.exe`, -1, -1, 0), `C:\Apps\Y\y.exe`},
		{"P2b", lnk(2, 0, 1, `C:\Prögramm`, ``, -1, -1, 0), `C:\Prögramm`},
		{"N1a", nil, ""},
		{"N1b", []byte{1, 2, 3}, ""},
		{"N1c", make([]byte, 0x4C), ""},
		{"N2", append([]byte{0x4D, 0, 0, 0}, good[4:]...), ""},
		{"N3a", lnk(0, 0, 1, `C:\a`, `\b`, -1, -1, 0), ""},
		{"N3b", lnk(2, 0, 0, `C:\a`, `\b`, -1, -1, 0), ""},
		{"N4", lnk(2, 0, 1, `C:\a`, `\b`, -1, -1, 500), ""},
		{"N5a", lnk(2, 0, 1, `C:\a`, `\b`, 5000, -1, 0), `\b`},
		{"N5b", lnk(2, 0, 1, `C:\a`, `\b`, 5000, 5000, 0), ""},
		{"N5c", idOverrun(), ""},
		{"N5d", good[:len(good)-4], ""},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			if got := parseLnk(c.b); got != c.want {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

// CV-QA-7: was TestAttachCases.
func TestApps_AttachCases(t *testing.T) {
	mk := func() []appInfo {
		return []appInfo{{Name: "X", Dir: `C:\Apps\X`}, {Name: "XX", Dir: `C:\Apps\XX`}, {Name: "Spc", Dir: `C:\Apps\Ünï Spc`}}
	}
	t.Run("P3_P4_P5", func(t *testing.T) {
		l := mk()
		attachRelated(l, []relRec{
			{"service", "s1", `C:\Apps\X\svc.exe`}, {"shortcut", "X", `c:\apps\x\sub\x.exe`},
			{"app-path", "x.exe", `C:\APPS\X`}, {"app-path", "u", `C:\Apps\Ünï Spc\u.exe`},
		})
		if len(l[0].Related) != 3 || l[0].Related[0].Kind != "service" || l[0].Related[2].Kind != "app-path" {
			t.Errorf("X: %+v", l[0].Related)
		}
		if len(l[2].Related) != 1 || l[2].Warnings() != "" || l[0].Warnings() != "service" {
			t.Errorf("warnings or unicode: %+v %q %q", l[2].Related, l[2].Warnings(), l[0].Warnings())
		}
	})
	t.Run("N6_N7_N10", func(t *testing.T) {
		l := mk()
		attachRelated(l, []relRec{{"service", "e", ""}, {"service", "w", `C:\Windows\a.exe`}, {"service", "p", `C:\Apps\XXX\a.exe`}})
		for _, a := range l {
			if len(a.Related) != 0 {
				t.Errorf("%s got %+v", a.Name, a.Related)
			}
		}
		attachRelated(nil, nil)
		attachRelated(l, nil)
	})
	t.Run("N9", func(t *testing.T) {
		if (appInfo{Related: []related{{Kind: "shortcut", Value: "a"}, {Kind: "app-path", Value: "b"}}}).Warnings() != "" {
			t.Error("only services warn")
		}
	})
}

// CV-QA-7: was TestExpandAndReal.
func TestApps_ExpandAndReal(t *testing.T) {
	t.Setenv("CVTESTVAR", `C:\Zed`)
	if got := expandEnvPct(`%CVTESTVAR%\bin;%NOPE_UNSET_VAR%`); got != `C:\Zed\bin;%NOPE_UNSET_VAR%` { // P6, N8
		t.Errorf("got %q", got)
	}
	if got := expandEnvPct(`no vars`); got != `no vars` {
		t.Errorf("got %q", got)
	}
	if got := cmdPath(`"C:\Apps\X\svc.exe" -run`); got != `C:\Apps\X\svc.exe` { // P7
		t.Errorf("got %q", got)
	}
	_ = collectRelated() // P8: read only, must not panic
}

// idOverrun is a lnk whose IDList size field points far beyond the data.
func idOverrun() []byte {
	b := lnk(3, 0, 1, `C:\a`, `\b`, -1, -1, 0)
	binary.LittleEndian.PutUint16(b[0x4C:], 60000)
	return b
}
