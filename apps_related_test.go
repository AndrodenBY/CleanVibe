//go:build windows

package main

import (
	"encoding/binary"
	"testing"
)

// fakeLnk builds a minimal .lnk with a LinkInfo block (local base path + suffix).
func fakeLnk(base, suffix string) []byte {
	hdr := make([]byte, 0x4C)
	binary.LittleEndian.PutUint32(hdr, 0x4C)
	binary.LittleEndian.PutUint32(hdr[0x14:], 2) // HasLinkInfo only
	li := make([]byte, 28)
	baseOff := uint32(len(li))
	li = append(li, append([]byte(base), 0)...)
	sufOff := uint32(len(li))
	li = append(li, append([]byte(suffix), 0)...)
	binary.LittleEndian.PutUint32(li, uint32(len(li)))
	binary.LittleEndian.PutUint32(li[4:], 28)
	binary.LittleEndian.PutUint32(li[8:], 1)
	binary.LittleEndian.PutUint32(li[16:], baseOff)
	binary.LittleEndian.PutUint32(li[24:], sufOff)
	return append(hdr, li...)
}

// CV-QA-7: was TestParseLnk.
func TestApps_ParseLnk(t *testing.T) {
	if got := parseLnk(fakeLnk(`C:\Apps\X`, `\x.exe`)); got != `C:\Apps\X\x.exe` { // AC3
		t.Errorf("got %q", got)
	}
	for _, bad := range [][]byte{nil, {1, 2, 3}, make([]byte, 0x4C), fakeLnk("a", "b")[:0x4C+10]} { // AC4
		if got := parseLnk(bad); got != "" {
			t.Errorf("corrupt lnk gave %q", got)
		}
	}
}

// CV-QA-7: was TestAttachRelated.
func TestApps_AttachRelated(t *testing.T) {
	list := []appInfo{{Name: "X", Dir: `C:\Apps\X`}, {Name: "Y", Dir: `C:\Apps\Y`}}
	attachRelated(list, []relRec{
		{"service", "xsvc", `C:\Apps\X\svc.exe`},   // AC1
		{"shortcut", "X", `c:\apps\x\x.exe`},       // case-insensitive
		{"service", "other", `C:\Windows\foo.exe`}, // elsewhere: ignored
		{"service", "empty", ``},                   // AC4
		{"app-path", "xx", `C:\Apps\XX\xx.exe`},    // sibling with same prefix: ignored
	})
	if len(list[0].Related) != 2 || len(list[1].Related) != 0 {
		t.Fatalf("related: %+v", list)
	}
	if list[0].warnings() != "service" || list[1].warnings() != "" {
		t.Errorf("warnings: %q %q", list[0].warnings(), list[1].warnings())
	}
	if got := cmdPath(`"C:\Apps\X\svc.exe" -run`); got != `C:\Apps\X\svc.exe` {
		t.Errorf("image path: %q", got)
	}
}
