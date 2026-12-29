//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"cleanvibe/internal/safefs"
)

// corralRoot builds a root with n dlls (ProductName Foo), a bin folder with a file, and one unrelated app folder.
func corralRoot(t *testing.T, n int) (root string, items []string) {
	t.Helper()
	root = t.TempDir()
	now := time.Now().Add(-time.Hour)
	m := map[string]string{}
	items = dump(t, root, "f", n, ".dll", now)
	prods(items, "Foo", m)
	ttouch(t, filepath.Join(root, "bin", "tool.txt"))
	tcreated(t, filepath.Join(root, "bin"), now)
	items = append(items, "bin")
	ttouch(t, filepath.Join(root, "Other", "Other.exe"))
	corralEnv(t, nil, m)
	sort.Strings(items)
	return
}

func runCorral(args ...string) (string, error) {
	var b bytes.Buffer
	err := corralCmd(args, &b)
	return b.String(), err
}

func corralStates(t *testing.T) []string {
	t.Helper()
	rs, err := loadCorrals()
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, r := range rs {
		s = append(s, r.State)
	}
	return s
}

func allIn(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, n := range names {
		if !exists(filepath.Join(dir, n)) {
			t.Errorf("%s missing in %s", n, dir)
		}
	}
}

func noneIn(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, n := range names {
		if exists(filepath.Join(dir, n)) {
			t.Errorf("%s is still in %s", n, dir)
		}
	}
}

func resetCorrals(t *testing.T) {
	t.Helper()
	os.Remove(corralsPath())
	os.Remove(corralsPath() + ".bak")
}

// AC1 + AC6: all items under <root>\<App>\, none at the root, journal is corrals.json with every item and state done.
func TestCorral_YesMovesAllItems(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 6)
	out, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	if err != nil {
		t.Fatal(err, out)
	}
	allIn(t, filepath.Join(root, "Foo"), items)
	noneIn(t, root, items)
	if !exists(filepath.Join(root, "Other", "Other.exe")) {
		t.Error("unrelated folder touched")
	}
	rs, _ := loadCorrals()
	if len(rs) != 1 || rs[0].State != stDone || len(rs[0].Items) != len(items) || rs[0].Root == "" || rs[0].Name != "Foo" {
		t.Fatalf("journal %+v", rs)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(journalPath()), "corrals.json")); err != nil {
		t.Error("no corrals.json")
	}
	if exists(journalPath()) {
		t.Error("corral wrote moves.json")
	}
	// second write goes through WriteJSONAtomic: .bak holds the previous generation
	if !exists(corralsPath() + ".bak") {
		t.Error("no .bak: not written with WriteJSONAtomic")
	}
}

func TestCorral_DryRunIsDefault(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 4)
	out, err := runCorral("--cluster", "Foo", "--root", root)
	if err != nil || !strings.Contains(out, "dry run") {
		t.Fatalf("out %q err %v", out, err)
	}
	noneIn(t, filepath.Join(root, "Foo"), items)
	allIn(t, root, items)
	if exists(corralsPath()) {
		t.Error("dry run wrote a journal")
	}
}

// AC2: --undo puts every item back at its old path.
func TestCorral_UndoRestores(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 5)
	if out, err := runCorral("--cluster", "Foo", "--root", root, "--yes"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := runCorral("--undo"); err != nil {
		t.Fatal(err, out)
	}
	allIn(t, root, items)
	if exists(filepath.Join(root, "Foo")) {
		t.Error("empty target folder left")
	}
	if !exists(filepath.Join(root, "bin", "tool.txt")) {
		t.Error("folder content lost")
	}
	if s := corralStates(t); len(s) != 1 || s[0] != stUndone {
		t.Errorf("states %v", s)
	}
}

// AC3: one item locked mid-run: moved items go back, journal ends rolledback.
func TestCorral_LockedItemRollsBack(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 5)
	last := items[len(items)-1] // "bin" sorts first, the last dll is moved last
	f, err := os.Open(filepath.Join(root, last))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() // Go opens without share-delete, so the rename fails
	out, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	if err == nil {
		t.Fatalf("expected failure, out %s", out)
	}
	allIn(t, root, items)
	if exists(filepath.Join(root, "Foo")) {
		t.Error("target folder left")
	}
	if s := corralStates(t); len(s) != 1 || s[0] != stRolledBack {
		t.Errorf("states %v", s)
	}
}

// AC4: a process runs from the root: nothing moves and no journal is written.
func TestCorral_RunningAppRefuses(t *testing.T) {
	resetCorrals(t)
	root := t.TempDir()
	startPing(t, root)
	items := dump(t, root, "f", 4, ".dll", time.Now().Add(-time.Hour))
	m := map[string]string{"ping.exe": "Foo"}
	prods(items, "Foo", m)
	corralEnv(t, nil, m)
	out, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	if err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("err %v out %s", err, out)
	}
	allIn(t, root, append(items, "ping.exe"))
	if exists(corralsPath()) {
		t.Error("journal written for a refused run")
	}
}

// Crash simulated: record is "moving" with a dead PID and half the items moved. Recovery finishes the rollback.
func TestCorral_RecoverHalfMoved(t *testing.T) {
	resetCorrals(t)
	root := t.TempDir()
	var its []corralItem
	var names []string
	for _, n := range []string{"a.dll", "b.dll", "c.dll", "d.dll"} {
		ttouch(t, filepath.Join(root, n))
		names = append(names, n)
		its = append(its, corralItem{From: filepath.Join(root, n), To: filepath.Join(root, "Foo", n)})
	}
	os.MkdirAll(filepath.Join(root, "Foo"), 0o755)
	for _, it := range its[:2] {
		if err := os.Rename(it.From, it.To); err != nil {
			t.Fatal(err)
		}
	}
	c := &corralRecord{ID: "x1", State: stMoving, Root: root, Name: "Foo", NewTarget: true, PID: 0x7ffffff0, Items: its}
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
	if err := recoverCorrals(); err != nil {
		t.Fatal(err)
	}
	allIn(t, root, names)
	if exists(filepath.Join(root, "Foo")) {
		t.Error("target left")
	}
	if s := corralStates(t); len(s) != 1 || s[0] != stRolledBack {
		t.Errorf("states %v", s)
	}
}

// AC7: a spilled folder named like the target. Items go through .cleanvibe-corral-<id>; undo restores the folder.
func TestCorral_StagingForSameName(t *testing.T) {
	resetCorrals(t)
	root := t.TempDir()
	now := time.Now().Add(-time.Hour)
	items := dump(t, root, "f", 4, ".dll", now)
	m := map[string]string{}
	prods(items, "Foo", m)
	ttouch(t, filepath.Join(root, "plugins", "p.txt"))
	tcreated(t, filepath.Join(root, "plugins"), now)
	items = append(items, "plugins")
	corralEnv(t, nil, m)
	if out, err := runCorral("--cluster", "Foo", "--into", "plugins", "--root", root, "--yes"); err != nil {
		t.Fatal(err, out)
	}
	allIn(t, filepath.Join(root, "plugins"), items)
	if !exists(filepath.Join(root, "plugins", "plugins", "p.txt")) {
		t.Error("spilled folder content lost")
	}
	if g, _ := filepath.Glob(filepath.Join(root, ".cleanvibe-corral-*")); len(g) != 0 {
		t.Errorf("staging left: %v", g)
	}
	rs, _ := loadCorrals()
	if rs[0].Stage == "" || !strings.Contains(rs[0].Stage, ".cleanvibe-corral-"+rs[0].ID) {
		t.Errorf("record has no stage: %+v", rs[0])
	}
	if out, err := runCorral("--undo"); err != nil {
		t.Fatal(err, out)
	}
	allIn(t, root, items)
	if !exists(filepath.Join(root, "plugins", "p.txt")) || exists(filepath.Join(root, "plugins", "plugins")) {
		t.Error("undo did not restore the folder")
	}
}

// Deny list (CV-MOVE-10): a root under WINDIR is refused before anything is written.
func TestCorral_DenyListRefuses(t *testing.T) {
	resetCorrals(t)
	root := filepath.Join(os.Getenv("WINDIR"), "cleanvibe-corral-nonexistent")
	var b bytes.Buffer
	err := corralDo(root, "Foo", corralCluster{Name: "Foo", Items: []spillItem{{Name: "a.dll"}, {Name: "b.dll"}}}, true, &b)
	if err == nil || !strings.Contains(err.Error(), "system path") || exists(corralsPath()) {
		t.Fatalf("err %v", err)
	}
}

// MSI-managed cluster: items move, then the warning is printed.
func TestCorral_MSIWarning(t *testing.T) {
	resetCorrals(t)
	root := t.TempDir()
	ttouch(t, filepath.Join(root, "a.dll"))
	ttouch(t, filepath.Join(root, "b.dll"))
	var b bytes.Buffer
	cl := corralCluster{Name: "Foo", Reasons: []string{"MSI component paths of Foo"}, Items: []spillItem{{Name: "a.dll"}, {Name: "b.dll"}}}
	if err := corralDo(root, "Foo", cl, true, &b); err != nil {
		t.Fatal(err)
	}
	contains(t, b.String(), "MSI paths still point")
	allIn(t, filepath.Join(root, "Foo"), []string{"a.dll", "b.dll"})
}

// Refuse: an existing destination is never overwritten; bad names are refused.
func TestCorral_RefusesCollisionAndBadName(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 4)
	ttouch(t, filepath.Join(root, "Foo", items[1]))
	if out, err := runCorral("--cluster", "Foo", "--root", root, "--yes"); err == nil {
		t.Fatalf("collision not refused: %s", out)
	}
	allIn(t, root, items)
	if _, err := runCorral("--cluster", "Foo", "--into", `..\x`, "--root", root, "--yes"); err == nil {
		t.Error("bad name accepted")
	}
}

// Undo refuses to overwrite when an old path exists again.
func TestCorral_UndoRefusesOverwrite(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 4)
	if _, err := runCorral("--cluster", "Foo", "--root", root, "--yes"); err != nil {
		t.Fatal(err)
	}
	ttouch(t, filepath.Join(root, items[1]))
	if _, err := runCorral("--undo"); err == nil {
		t.Fatal("undo overwrote")
	}
	if !exists(filepath.Join(root, "Foo", items[1])) {
		t.Error("item moved despite refusal")
	}
}

// CV-CORRAL-4 AC3: a locked dll fails the run, everything goes back, and the error names the holder.
// Restart Manager is asked about the failed item only, not the whole root.
func TestCorral_LockedItemNamesHolder(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 5)
	locked := filepath.Join(root, items[len(items)-1])
	lockOpen(t, locked) // Go opens without share-delete, so the rename fails
	var asked []string
	old := rmHolders
	rmHolders = func(files []string) ([]rmHolder, error) {
		asked = files
		return []rmHolder{{4242, "Locker App", ""}}, nil
	}
	t.Cleanup(func() { rmHolders = old })
	out, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	if err == nil || !strings.Contains(err.Error(), "[4242] Locker App") || !strings.Contains(err.Error(), "nothing was moved") {
		t.Fatalf("err %v out %s", err, out)
	}
	if len(asked) != 1 || !strings.EqualFold(asked[0], safefs.Long(locked)) {
		t.Errorf("asked about %v, want only %s", asked, locked)
	}
	allIn(t, root, items)
	if s := corralStates(t); len(s) != 1 || s[0] != stRolledBack {
		t.Errorf("states %v", s)
	}
}

// CV-CORRAL-4 AC4: no holder found: the error is the same as before, with no "held by" text.
func TestCorral_LockedItemNoHolderSameError(t *testing.T) {
	resetCorrals(t)
	root, items := corralRoot(t, 5)
	lockOpen(t, filepath.Join(root, items[len(items)-1]))
	fakeRM(t, nil, nil)
	_, err := runCorral("--cluster", "Foo", "--root", root, "--yes")
	if err == nil || strings.Contains(err.Error(), "held by") || !strings.HasSuffix(err.Error(), "(nothing was moved)") {
		t.Fatalf("err %v", err)
	}
	allIn(t, root, items)
}
