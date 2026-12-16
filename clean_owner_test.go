//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func fakeOwner(t *testing.T, fn func(string) (string, bool)) {
	old := clOwnerFn
	clOwnerFn = fn
	t.Cleanup(func() { clOwnerFn = old })
}

func ownerRender(its []*clItem) string {
	var b bytes.Buffer
	clRenderScan(&b, its, clEnv{})
	return b.String()
}

// CV-QA-7: was TestScanOwner.
func TestScan_Owner(t *testing.T) { // CV-SCAN-3
	t.Run("AC1 owned detected folder shows app", func(t *testing.T) {
		it := &clItem{Name: `C:\x\Foo\Cache`, Kind: "detected", Paths: []string{`C:\x\Foo\Cache`}}
		it.Size = 10
		fakeOwner(t, func(string) (string, bool) { return "Foo App", true })
		clSetOwners([]*clItem{it})
		if out := ownerRender([]*clItem{it}); !strings.Contains(out, "owner: Foo App") {
			t.Error(out)
		}
	})
	t.Run("AC2 first path with an owner wins", func(t *testing.T) {
		it := &clItem{Paths: []string{`C:\a`, `C:\b`, `C:\c`}}
		fakeOwner(t, func(p string) (string, bool) { return "B", p == `C:\b` || p == `C:\c` })
		clSetOwners([]*clItem{it})
		if it.Owner != "B" {
			t.Errorf("owner %q", it.Owner)
		}
	})
	t.Run("AC3 json has owner only when known", func(t *testing.T) {
		a := &clItem{ID: "a", Paths: []string{"A"}}
		b := &clItem{ID: "b", Paths: []string{"B"}}
		fakeOwner(t, func(p string) (string, bool) { return "Owner", p == "A" })
		clSetOwners([]*clItem{a, b})
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if !strings.Contains(string(ja), `"owner":"Owner"`) || strings.Contains(string(jb), "owner") {
			t.Errorf("%s %s", ja, jb)
		}
	})
	t.Run("AC4 unknown owner prints dash", func(t *testing.T) {
		it := &clItem{Name: "N", Kind: "safe", Paths: []string{"P"}}
		it.Size = 5
		fakeOwner(t, func(string) (string, bool) { return "", false })
		clSetOwners([]*clItem{it})
		if out := ownerRender([]*clItem{it}); !strings.Contains(out, "owner: -") {
			t.Error(out)
		}
	})
	t.Run("AC5 panic in ownerOf does not break scan", func(t *testing.T) {
		fakeOwner(t, func(string) (string, bool) { panic("boom") })
		local, _ := clSandbox(t)
		rs := clRulesFor(t, t.TempDir())
		clWrite(t, local+`\App\Cache\f`, "xxxx")
		var buf bytes.Buffer
		if err := clScanWith(&buf, clFlagSet{}, rs, clEnv{Elevated: true}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), "detected") || strings.Contains(buf.String(), "Foo") || !strings.Contains(buf.String(), "owner: -") {
			t.Error(buf.String())
		}
	})
	t.Run("AC6 no paths: dash, lookup not called", func(t *testing.T) {
		called := false
		fakeOwner(t, func(string) (string, bool) { called = true; return "X", true })
		it := &clItem{}
		clSetOwners([]*clItem{it})
		if called || it.Owner != "" {
			t.Error("called or owner set")
		}
	})
}
