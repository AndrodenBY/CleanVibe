//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// CV-CORRAL-6: a locked journal is not a damaged journal, and a staged undo checks the old paths.

// lockExclusive opens p with share mode 0: nobody else can read it until the test ends or unlock runs.
func lockExclusive(t *testing.T, p string) (unlock func()) {
	t.Helper()
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(u, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := true
	unlock = func() {
		if open {
			windows.CloseHandle(h)
			open = false
		}
	}
	t.Cleanup(unlock)
	return
}

// corralNamed moves names (a trailing \ makes a folder with t.txt) from a new root into root\into.
func corralNamed(t *testing.T, into string, names ...string) (root string, rec corralRecord) {
	t.Helper()
	root = canonOrRaw(t.TempDir())
	var cl corralCluster
	for _, n := range names {
		if strings.HasSuffix(n, `\`) {
			ttouch(t, filepath.Join(root, n, "t.txt"))
		} else {
			ttouch(t, filepath.Join(root, n))
		}
		cl.Items = append(cl.Items, spillItem{Name: n})
	}
	var b bytes.Buffer
	if err := corralDo(root, into, cl, true, &b); err != nil {
		t.Fatal(err, b.String())
	}
	rs, err := loadCorrals()
	if err != nil {
		t.Fatal(err)
	}
	return root, rs[len(rs)-1]
}

// stagedCorral is a finished corral of names into root\bin, laid out by hand: the process check of a real
// one takes seconds per item. bin is a folder with t.txt, the other names are files.
func stagedCorral(t *testing.T, names ...string) (root string, rec corralRecord) {
	t.Helper()
	root = canonOrRaw(t.TempDir())
	target, stage := filepath.Join(root, "bin"), filepath.Join(root, ".cleanvibe-corral-x1")
	rec = corralRecord{ID: "x1", State: stDone, Root: root, Name: "bin", NewTarget: true, Stage: stage}
	for _, n := range names {
		to := filepath.Join(target, n)
		if n == "bin" {
			ttouch(t, filepath.Join(to, "t.txt"))
		} else {
			ttouch(t, to)
		}
		rec.Items = append(rec.Items, corralItem{From: filepath.Join(root, n), Via: filepath.Join(stage, n), To: to})
	}
	if err := rec.save(); err != nil {
		t.Fatal(err)
	}
	return
}

// corralTree lists every path under root.
func corralTree(t *testing.T, root string) string {
	t.Helper()
	var ps []string
	if err := filepath.Walk(root, func(p string, _ os.FileInfo, err error) error {
		ps = append(ps, p)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return strings.Join(ps, "\n")
}

// AC1: the .bak still says "moving". With the journal locked, every command stops and moves nothing.
func TestCorral_6AC1_LockedJournalStops(t *testing.T) {
	isolate(t)
	root, rec := corralNamed(t, "Foo", "a.dll", "b.dll")
	// A dead process wrote the record, so recovery would revert it if it saw the old state.
	rec.PID, rec.State = 0x7ffffff0, stMoving
	if err := rec.save(); err != nil {
		t.Fatal(err)
	}
	rec.State = stDone
	if err := rec.save(); err != nil {
		t.Fatal(err)
	}
	ttouch(t, filepath.Join(root, "c.dll"))
	before := corralTree(t, root)
	unlock := lockExclusive(t, corralsPath())
	if rs, err := loadCorrals(); err == nil {
		t.Errorf("loadCorrals used the backup: state %s", rs[0].State)
	} else if strings.Contains(err.Error(), "damaged") {
		t.Errorf("a locked journal is reported as damaged: %v", err)
	}
	var b bytes.Buffer
	for name, run := range map[string]func() error{
		"undo": func() error { return corralUndo("", &b) },
		"heal": func() error { return corralHeal("", &b) },
		"yes": func() error {
			return corralDo(root, "Bar", corralCluster{Items: []spillItem{{Name: "c.dll"}}}, true, &b)
		},
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), corralsPath()) {
			t.Errorf("%s: err %v, want a read error that names the journal", name, err)
		}
		if after := corralTree(t, root); after != before {
			t.Errorf("%s changed the root:\n%s\nwant\n%s", name, after, before)
		}
	}
	unlock()
	if s := corralStates(t); len(s) != 1 || s[0] != stDone {
		t.Errorf("states %v, want done", s)
	}
}

// AC2: damaged JSON still uses a valid .bak, and is an error without one.
func TestCorral_6AC2_DamagedJournalUsesBackup(t *testing.T) {
	isolate(t)
	corralNamed(t, "Foo", "a.dll", "b.dll")
	for _, bad := range []string{"", `[{"id":`} {
		if err := os.WriteFile(corralsPath(), []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		var rs []corralRecord
		var err error
		out := captureOut(func() { rs, err = loadCorrals() })
		if err != nil || len(rs) != 1 || rs[0].State != stMoving {
			t.Fatalf("journal %q: records %+v err %v", bad, rs, err)
		}
		contains(t, out, "is damaged", "using the backup")
	}
	os.WriteFile(corralsPath()+".bak", []byte("{"), 0o644)
	if _, err := loadCorrals(); err == nil || !strings.Contains(err.Error(), "no valid backup") {
		t.Errorf("err %v", err)
	}
}

// AC3: the undo of a staged corral refuses before the first change when an old path is not free.
func TestCorral_6AC3_StagedUndoRefuses(t *testing.T) {
	for _, c := range []struct{ name, path, want string }{
		{"new file at an old path", "x.exe", "x.exe"},
		// The old path of bin is the target folder. A file that is not an item keeps that folder in place.
		{"new file in the target", `bin\new.log`, "new.log"},
	} {
		t.Run(c.name, func(t *testing.T) {
			uninst := isolate(t)
			lnks := t.TempDir()
			o := healLnkDirs
			healLnkDirs = func() []string { return []string{lnks} }
			t.Cleanup(func() { healLnkDirs = o })
			root, rec := stagedCorral(t, "bin", "x.exe", "y.dll")
			lnk := filepath.Join(lnks, "X.lnk")
			ttouch(t, filepath.Join(root, "x.exe")) // a shortcut keeps no plain target path when the target does not exist
			if err := setLnk(lnk, filepath.Join(root, "x.exe"), "", ""); err != nil {
				t.Fatal(err)
			}
			os.Remove(filepath.Join(root, "x.exe"))
			k, _, err := registry.CreateKey(registry.CURRENT_USER, uninst+`\App`, registry.ALL_ACCESS)
			if err != nil {
				t.Fatal(err)
			}
			k.SetStringValue("DisplayIcon", filepath.Join(root, "x.exe"))
			k.Close()
			rec.Heal = healPlan(rec.Items) // corralHeal without its slow report of other registry entries
			for _, h := range rec.Heal {
				if err := h.apply(rec.Items, false); err != nil {
					t.Fatal(err)
				}
			}
			if err := rec.save(); err != nil {
				t.Fatal(err)
			}
			icon := regVal(t, uninst+`\App`, "DisplayIcon")
			oldLnk, _ := os.ReadFile(lnk)
			if icon != filepath.Join(root, "bin", "x.exe") || !strings.EqualFold(parseLnk(oldLnk), icon) {
				t.Fatalf("not healed: %+v", rec.Heal)
			}

			ttouch(t, filepath.Join(root, c.path))
			before := corralTree(t, root)
			err = corralUndo("", &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "nothing was changed") || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v", err)
			}
			if after := corralTree(t, root); after != before {
				t.Errorf("root changed:\n%s\nwant\n%s", after, before)
			}
			if got, _ := os.ReadFile(lnk); !bytes.Equal(got, oldLnk) {
				t.Error("shortcut changed")
			}
			if got := regVal(t, uninst+`\App`, "DisplayIcon"); got != icon {
				t.Errorf("registry changed to %q", got)
			}
			// The user removes the new file: undo works.
			os.Remove(filepath.Join(root, c.path))
			undoAll(t, root)
		})
	}
}

// undoAll runs undo and checks that bin\, x.exe and y.dll are back and nothing else is left.
func undoAll(t *testing.T, root string) {
	t.Helper()
	var b bytes.Buffer
	if err := corralUndo("", &b); err != nil {
		t.Fatal(err, b.String())
	}
	want := strings.Join([]string{root, filepath.Join(root, "bin"), filepath.Join(root, "bin", "t.txt"),
		filepath.Join(root, "x.exe"), filepath.Join(root, "y.dll")}, "\n")
	if got := corralTree(t, root); got != want {
		t.Errorf("after undo:\n%s\nwant\n%s", got, want)
	}
	if s := corralStates(t); s[len(s)-1] != stUndone {
		t.Errorf("states %v", s)
	}
}

// AC4: one item has the name of the target folder and nothing is in the way.
func TestCorral_6AC4_StagedUndoWorks(t *testing.T) {
	isolate(t)
	root, rec := corralNamed(t, "BIN", `bin\`, "x.exe", "y.dll") // other case than the item
	if !rec.staged() {
		t.Fatal("not a staged corral")
	}
	undoAll(t, root)
}

// A missing item is refused for a staged corral too (docs/corral.md).
func TestCorral_6AC3_StagedUndoMissingItem(t *testing.T) {
	isolate(t)
	root, rec := stagedCorral(t, "bin", "x.exe", "y.dll")
	os.Remove(rec.Items[1].To)
	before := corralTree(t, root)
	if err := corralUndo("", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("err %v", err)
	}
	if after := corralTree(t, root); after != before {
		t.Errorf("root changed:\n%s", after)
	}
}

// AC5: undo stopped after each of its steps, with the item that has the target's name first and last.
func TestCorral_6AC5_StagedUndoResumes(t *testing.T) {
	for _, names := range [][]string{{"bin", "x.exe", "y.dll"}, {"x.exe", "y.dll", "bin"}} {
		for stop := 0; stop <= 9; stop++ {
			t.Run(fmt.Sprintf("%s_first_stop%d", names[0], stop), func(t *testing.T) {
				isolate(t)
				root, rec := stagedCorral(t, names...)
				target, stage := filepath.Join(root, "bin"), rec.Stage
				steps := []func() error{func() error { return os.Mkdir(stage, 0o755) }}
				for _, it := range rec.Items {
					steps = append(steps, func() error { return os.Rename(it.To, it.Via) })
				}
				steps = append(steps, func() error { return os.Remove(target) })
				for _, it := range rec.Items {
					steps = append(steps, func() error { return os.Rename(it.Via, it.From) })
				}
				steps = append(steps, func() error { return os.Remove(stage) })
				for i, s := range steps[:stop] {
					if err := s(); err != nil {
						t.Fatal(i, err)
					}
				}
				undoAll(t, root)
			})
		}
	}
}

// AC5: a locked item makes the undo incomplete. After the lock is gone, undo finishes.
func TestCorral_6AC5_StagedUndoLockedThenFinishes(t *testing.T) {
	for _, locked := range []string{"x.exe", `bin\t.txt`} {
		t.Run(filepath.Base(locked), func(t *testing.T) {
			isolate(t)
			root, _ := stagedCorral(t, "bin", "x.exe", "y.dll")
			f, err := os.Open(filepath.Join(root, "bin", locked)) // no share-delete, so the rename fails
			if err != nil {
				t.Fatal(err)
			}
			err = corralUndo("", &bytes.Buffer{})
			f.Close()
			if err == nil || !strings.Contains(err.Error(), "undo incomplete") {
				t.Fatalf("err %v", err)
			}
			undoAll(t, root)
		})
	}
}

// AC3 + AC5: undo stopped with all items in the stage folder, then a new file took the target's name.
func TestCorral_6AC5_StagedUndoFileAtTargetPath(t *testing.T) {
	isolate(t)
	root, rec := stagedCorral(t, "bin", "x.exe", "y.dll")
	if err := os.Mkdir(rec.Stage, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, it := range rec.Items {
		if err := os.Rename(it.To, it.Via); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(root, "bin")
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	ttouch(t, bin)
	before := corralTree(t, root)
	if err := corralUndo("", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("err %v", err)
	}
	if after := corralTree(t, root); after != before {
		t.Errorf("root changed:\n%s\nwant\n%s", after, before)
	}
	os.Remove(bin)
	undoAll(t, root)
}
