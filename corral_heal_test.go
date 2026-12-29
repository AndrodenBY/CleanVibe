//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows/registry"
)

func TestCorral_HealRepoint(t *testing.T) { // AC5
	items := []corralItem{{From: `D:\Apps\foo.exe`, To: `D:\Apps\Foo\foo.exe`}, {From: `D:\Apps\bin`, To: `D:\Apps\Foo\bin`}}
	for _, c := range []struct{ in, want string }{
		{`"D:\Apps\foo.exe" /SILENT`, `"D:\Apps\Foo\foo.exe" /SILENT`},
		{`d:\apps\FOO.exe,0`, `D:\Apps\Foo\foo.exe,0`},
		{`"D:\Apps\bin\u.exe",2`, `"D:\Apps\Foo\bin\u.exe",2`},
		{`D:\Apps\bin`, `D:\Apps\Foo\bin`},
		{`D:\Apps\foo.exe /LOG="D:\Apps\bin\l.txt"`, `D:\Apps\Foo\foo.exe /LOG="D:\Apps\Foo\bin\l.txt"`},
		{`D:\Apps\foo.exe2`, ``},     // other file
		{`D:\Apps\binary\x.exe`, ``}, // other folder
		{`X:D:\Apps\foo.exe`, ``},    // not at a path start
		{`MsiExec.exe /X{1-2}`, ``},  // no path
	} {
		got, ok := repoint(c.in, items)
		if c.want == "" {
			if ok {
				t.Errorf("%q changed to %q", c.in, got)
			}
		} else if !ok || got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

// healSetup builds a finished corral of root\app.exe into root\App\, a shortcut to it, a shortcut
// to another app, and two uninstall entries that point to it.
func healSetup(t *testing.T) (root, appLnk, otherLnk, uninst string, rec corralRecord) {
	t.Helper()
	uninst = isolate(t)
	root = safefs.Long(t.TempDir()) // as in a record of corral, which resolves its root
	lnks := t.TempDir()
	o := healLnkDirs
	healLnkDirs = func() []string { return []string{lnks} }
	t.Cleanup(func() { healLnkDirs = o })
	from, to := filepath.Join(root, "app.exe"), filepath.Join(root, "App", "app.exe")
	other := filepath.Join(root, "Other", "o.exe")
	ttouch(t, from)
	ttouch(t, other)
	appLnk, otherLnk = filepath.Join(lnks, "App.lnk"), filepath.Join(lnks, "Other.lnk")
	for l, tg := range map[string]string{appLnk: from, otherLnk: other} {
		if err := setLnk(l, tg, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	for name, vals := range map[string]map[string]string{
		"App":  {"InstallLocation": root, "UninstallString": `"` + from + `" /SILENT`, "DisplayIcon": from + ",0"},
		"Ro":   {"DisplayIcon": from},
		"Else": {"DisplayIcon": other},
	} {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, uninst+`\`+name, registry.ALL_ACCESS)
		if err != nil {
			t.Fatal(err)
		}
		for n, v := range vals {
			k.SetStringValue(n, v)
		}
		k.Close()
		t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, uninst+`\`+name) })
	}
	rec = corralRecord{ID: "t1", State: stDone, Root: root, Name: "App", NewTarget: true, Items: []corralItem{{From: from, To: to}}}
	if err := rec.save(); err != nil {
		t.Fatal(err)
	}
	return
}

func regVal(t *testing.T, key, name string) string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

func TestCorral_HealAC1toAC6(t *testing.T) {
	root, appLnk, otherLnk, uninst, rec := healSetup(t)
	from, to := rec.Items[0].From, rec.Items[0].To
	oldApp, _ := os.ReadFile(appLnk)
	oldOther, _ := os.ReadFile(otherLnk)
	// AC4: the Ro entry is read-only.
	o := healSetReg
	healSetReg = func(hive, key, name string, typ uint32, val string) error {
		if strings.HasSuffix(key, `\Ro`) {
			return errors.New("access denied")
		}
		return o(hive, key, name, typ, val)
	}
	t.Cleanup(func() { healSetReg = o })

	var b bytes.Buffer
	if err := corralHeal("", &b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	// AC1
	if got, _ := os.ReadFile(appLnk); !strings.EqualFold(parseLnk(got), to) {
		t.Fatalf("shortcut points to %q, want %q\n%s", parseLnk(got), to, out)
	}
	// AC3
	if got, _ := os.ReadFile(otherLnk); !bytes.Equal(got, oldOther) {
		t.Error("shortcut to another app changed")
	}
	// AC4: warning, and the rest went on.
	if !strings.Contains(out, `\Ro DisplayIcon not changed: access denied`) {
		t.Errorf("no warning for the read-only entry:\n%s", out)
	}
	app := uninst + `\App`
	for n, want := range map[string]string{"InstallLocation": root, "UninstallString": `"` + to + `" /SILENT`, "DisplayIcon": to + ",0"} {
		if got := regVal(t, app, n); got != want { // AC5: quotes, arguments and index kept
			t.Errorf("%s = %q, want %q", n, got, want)
		}
	}
	if got := regVal(t, uninst+`\Ro`, "DisplayIcon"); got != from {
		t.Errorf("read-only entry changed to %q", got)
	}
	if got := regVal(t, uninst+`\Else`, "DisplayIcon"); strings.Contains(got, `\App\`) {
		t.Errorf("other entry changed to %q", got)
	}
	// AC1, AC6: old values are in corrals.json, the failed one is not.
	rs, _ := loadCorrals()
	h := rs[0].Heal
	if len(h) != 3 {
		t.Fatalf("journal has %d heal values, want 3: %+v", len(h), h)
	}
	for _, c := range h {
		if c.Kind == "lnk" && !strings.EqualFold(c.Old, from) {
			t.Errorf("journal lnk old target %q, want %q", c.Old, from)
		}
		if strings.HasSuffix(c.Path, `\Ro`) {
			t.Error("failed change is in the journal")
		}
	}

	// AC2
	b.Reset()
	if err := corralUndo("", &b); err != nil {
		t.Fatal(err, b.String())
	}
	if got, _ := os.ReadFile(appLnk); !bytes.Equal(got, oldApp) {
		t.Error("shortcut not restored exactly")
	}
	for n, want := range map[string]string{"InstallLocation": root, "UninstallString": `"` + from + `" /SILENT`, "DisplayIcon": from + ",0"} {
		if got := regVal(t, app, n); got != want {
			t.Errorf("after undo %s = %q, want %q", n, got, want)
		}
	}
	if !exists(from) || strings.Contains(b.String(), "warning") {
		t.Errorf("undo:\n%s", b.String())
	}
}

func TestCorral_HealNoRecord(t *testing.T) {
	isolate(t)
	if err := corralHeal("", &bytes.Buffer{}); err == nil {
		t.Error("heal without a finished corral did not fail")
	}
}
