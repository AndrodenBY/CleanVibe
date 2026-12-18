package snapshot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CV-GO-7: moved from apps_snapshot_cases_test.go (main). twrite/tmkdir became os.WriteFile/os.Mkdir.

// CV-QA-7: was TestSnapshotCases.
func TestApps_SnapshotCases(t *testing.T) {
	dir := t.TempDir()
	list := []Entry{{Name: "Prögramm Ünï 日本", Publisher: "Müller", Dir: `C:\Apps\Ünï X`, Source: "registry"}, {Name: "B", Dir: `C:\B`, Source: "folder"}}
	t.Run("P1_P4", func(t *testing.T) {
		f := filepath.Join(dir, "a.json")
		if err := Write(f, list); err != nil {
			t.Fatal(err)
		}
		got, err := Load(f)
		if err != nil || len(got) != 2 || got[0] != (Entry{"Prögramm Ünï 日本", "Müller", `C:\Apps\Ünï X`, "registry"}) {
			t.Errorf("%v %+v", err, got)
		}
	})
	t.Run("P3_empty", func(t *testing.T) {
		f := filepath.Join(dir, "e.json")
		if err := Write(f, nil); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f)
		if strings.TrimSpace(string(b)) != "[]" {
			t.Errorf("file: %q", b)
		}
		if got, err := Load(f); err != nil || len(got) != 0 {
			t.Errorf("%v %v", got, err)
		}
	})
	t.Run("N1_corrupt", func(t *testing.T) {
		f := filepath.Join(dir, "bad.json")
		os.WriteFile(f, []byte(`{"not":"a list"`), 0o644)
		if _, err := Load(f); err == nil || !strings.Contains(err.Error(), "bad.json") {
			t.Errorf("error should name the file: %v", err)
		}
		os.WriteFile(f, []byte(`{"not":"a list"}`), 0o644)
		if _, err := Load(f); err == nil {
			t.Error("object instead of list must fail")
		}
	})
	t.Run("N2_missing", func(t *testing.T) {
		if _, err := Load(filepath.Join(dir, "nope.json")); err == nil {
			t.Error("want error")
		}
	})
	t.Run("N3_unwritable_keeps_old_file", func(t *testing.T) {
		if err := Write(filepath.Join(dir, "no", "such", "x.json"), list); err == nil {
			t.Error("missing folder must fail")
		}
		f := filepath.Join(dir, "keep.json")
		os.WriteFile(f, []byte("[]"), 0o644)
		os.Mkdir(filepath.Join(dir, "keep.json.tmp"), 0o755) // a folder where the temp file must go
		if err := Write(f, list); err == nil {
			t.Error("blocked temp file must fail")
		}
		if b, _ := os.ReadFile(f); string(b) != "[]" {
			t.Errorf("old file changed: %q", b)
		}
	})
	t.Run("N4_path_is_folder", func(t *testing.T) {
		d := filepath.Join(dir, "adir")
		os.Mkdir(d, 0o755)
		if err := Write(d, list); err == nil {
			t.Error("want error")
		}
		if _, err := os.Stat(d + ".tmp"); err == nil {
			t.Error(".tmp left behind")
		}
	})
}

// CV-QA-7: was TestUninstalledSinceCases.
func TestApps_UninstalledSinceCases(t *testing.T) {
	a := []Entry{{Name: "A", Dir: `C:\A`}, {Name: "B", Dir: `C:\B`}}
	if g := UninstalledSince(a, a[:1]); len(g) != 1 || g[0].Name != "B" { // P5
		t.Errorf("%v", g)
	}
	if g := UninstalledSince(a, []Entry{{Name: "A", Dir: `c:\a`}, {Name: "B", Dir: `C:\b`}}); len(g) != 0 { // P6
		t.Errorf("case: %v", g)
	}
	if len(UninstalledSince(a, a)) != 0 || len(UninstalledSince(nil, a)) != 0 || len(UninstalledSince(a, nil)) != 2 { // N7
		t.Error("equal, empty-old and empty-now cases")
	}
}
