//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// CV-MOVE-27: wrong starting states are refused before anything changes.

// movedApp puts the sample app at dst with a done copy record. The caller makes the link at src.
func movedApp(t *testing.T) (root, src, dst string) {
	t.Helper()
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	root = t.TempDir()
	src, dst = filepath.Join(root, "App"), filepath.Join(root, "drive d", "Long App Name")
	mkApp(t, dst)
	if err := rec(src, dst, stDone, false).save(); err != nil {
		t.Fatal(err)
	}
	return
}

func link(t *testing.T, src, target string) {
	t.Helper()
	if err := makeJunction(src, target); err != nil {
		t.Fatal(err)
	}
}

// undoRefused runs undo, wants an error, and checks that the link, the target and the journal did not change.
func undoRefused(t *testing.T, src, dst string) string {
	t.Helper()
	jb, _ := os.ReadFile(journalPath())
	tgt, ok := readJunction(src)
	err := undo([]string{src})
	if err == nil {
		t.Fatal("undo did not refuse")
	}
	if ja, _ := os.ReadFile(journalPath()); string(ja) != string(jb) {
		t.Fatalf("journal changed:\n%s", ja)
	}
	if now, okNow := readJunction(src); !isJunction(src) || now != tgt || okNow != ok {
		t.Fatalf("link changed: %q -> %q", tgt, now)
	}
	if !intact(dst) {
		t.Fatal("the recorded target changed")
	}
	return err.Error()
}

// AC1 (audit M5): the junction points to a newer copy on another place.
func TestMove_Precheck_N1_UndoJunctionElsewhere(t *testing.T) {
	for _, same := range []bool{false, true} {
		t.Run(map[bool]string{false: "copy", true: "same drive"}[same], func(t *testing.T) {
			root, src, dst := movedApp(t)
			r := readJournal(t)[0]
			r.Same = same
			if err := r.save(); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(root, "drive e", "App")
			mkApp(t, other)
			os.WriteFile(filepath.Join(other, "new.txt"), []byte("new"), 0o644)
			link(t, src, other)
			contains(t, undoRefused(t, src, dst), other, dst)
			if !intact(other) || !exists(filepath.Join(other, "new.txt")) {
				t.Fatal("the folder in use changed")
			}
		})
	}
}

// AC2: the same folder written in another form is not refused.
func TestMove_Precheck_P1_UndoOtherSpelling(t *testing.T) {
	for _, c := range []struct {
		name string
		junc func(*testing.T, string) string
		dst  func(*testing.T, string) string
	}{
		{"case in junction", func(_ *testing.T, p string) string { return strings.ToUpper(p) }, nil},
		{"8.3 in junction", short8, nil},
		{"trailing backslash in junction", func(_ *testing.T, p string) string { return p + `\.` }, nil},
		{"prefix in junction", func(_ *testing.T, p string) string { return `\\?\` + p }, nil},
		{"8.3 in journal", nil, short8},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, src, dst := movedApp(t)
			target := dst
			if c.junc != nil {
				target = c.junc(t, dst)
			}
			if c.dst != nil {
				r := readJournal(t)[0]
				r.Dst = c.dst(t, dst)
				if err := r.save(); err != nil {
					t.Fatal(err)
				}
			}
			if strings.HasPrefix(target, `\\?\`) { // mklink writes the prefix to the print name only
				if b, err := exec.Command("cmd", "/c", "mklink", "/J", src, target).CombinedOutput(); err != nil {
					t.Fatalf("mklink: %v %s", err, b)
				}
			} else {
				link(t, src, target)
			}
			if err := undo([]string{src}); err != nil {
				t.Fatal(err)
			}
			if !intact(src) || exists(dst) || lastState(t) != stUndone {
				t.Fatal("undo did not restore the folder")
			}
		})
	}
}

// AC2: a junction made through the volume GUID path has no drive letter in it.
func TestMove_Precheck_P2_UndoVolumeGUIDTarget(t *testing.T) {
	_, src, dst := movedApp(t)
	root, _ := windows.UTF16PtrFromString(filepath.VolumeName(dst) + `\`)
	var g [windows.MAX_PATH]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &g[0], uint32(len(g))); err != nil {
		t.Skip("no volume GUID:", err)
	}
	guid := strings.TrimPrefix(windows.UTF16ToString(g[:]), `\\?\`) // Volume{...}\
	sub := `\??\` + guid + dst[len(filepath.VolumeName(dst))+1:]
	u, _ := windows.UTF16FromString(sub)
	var b []byte
	for _, v := range []uint16{0, uint16(2 * (len(u) - 1)), uint16(2 * len(u)), 0} { // substitute name, empty print name
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	for _, v := range append(u, 0) {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	setReparse(t, src, ioReparseTagMountPoint, nil, b)
	if !intactThrough(src) {
		t.Fatal("setup: Windows does not follow the junction")
	}
	if err := undo([]string{src}); err != nil {
		t.Fatal(err)
	}
	if !intact(src) || exists(dst) {
		t.Fatal("undo did not restore the folder")
	}
}

// AC3 (audit M4): the space check measures the parent of the source, never the junction itself.
func TestMove_Precheck_P3_UndoMeasuresSourceDrive(t *testing.T) {
	_, src, dst := movedApp(t)
	link(t, src, dst)
	var asked []string
	safefs.Opts.FreeBytes = func(p string) (int64, error) { asked = append(asked, p); return 0, nil }
	contains(t, undoRefused(t, src, dst), "not enough space")
	if len(asked) != 1 || asked[0] != filepath.Dir(src) {
		t.Fatalf("measured %q, want only %q", asked, filepath.Dir(src))
	}
}

// AC4 (audit M8): an old backup folder stops a move to another drive before the copy.
func TestMove_Precheck_N2_LeftoverBackup(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	mkApp(t, old)
	var err error
	out := captureOut(func() { err = move(src, dst) })
	if err == nil {
		t.Fatal("move did not refuse")
	}
	contains(t, err.Error(), safefs.Long(old))
	if strings.Contains(err.Error(), "in use") || strings.Contains(out, "copying") {
		t.Fatalf("wrong refusal: %v\n%s", err, out)
	}
	if !intact(src) || !intact(old) || exists(filepath.Dir(dst)) || len(readJournal(t)) != 0 {
		t.Fatal("something changed")
	}
}

// AC4: a move on the same drive uses no backup folder, so it is not blocked.
func TestMove_Precheck_P4_LeftoverBackupSameDrive(t *testing.T) {
	isolate(t)
	fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	mkApp(t, old)
	if err := moveDryRun(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	if !junctionTo(src, safefs.Long(dst)) || !intact(dst) || !intact(old) {
		t.Fatal("the move is not complete or the old backup changed")
	}
}

// AC5: the dry run reports the same problem with the same words.
func TestMove_Precheck_N3_LeftoverBackupDryRun(t *testing.T) {
	isolate(t)
	crossVol(t)
	fakeFree(t, 1<<40)
	fakeRM(t, nil, nil)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	mkApp(t, old)
	dry, real := moveDryRun(src, dst), move(src, dst)
	if dry == nil || real == nil || dry.Error() != real.Error() {
		t.Fatalf("dry run %v, real run %v", dry, real)
	}
	contains(t, dry.Error(), safefs.Long(old))
	if !intact(src) || !intact(old) || exists(filepath.Dir(dst)) || len(readJournal(t)) != 0 {
		t.Fatal("something changed")
	}
}

// AC6: undo refuses when it cannot find out where the junction points.
func TestMove_Precheck_N4_UndoTargetUnreadable(t *testing.T) {
	t.Run("target is gone", func(t *testing.T) {
		root, src, dst := movedApp(t)
		gone := filepath.Join(root, "drive e")
		os.Mkdir(gone, 0o755)
		link(t, src, gone)
		os.Remove(gone)
		contains(t, undoRefused(t, src, dst), gone, dst)
	})
	t.Run("access denied", func(t *testing.T) {
		root, src, dst := movedApp(t)
		other := filepath.Join(root, "drive e")
		os.Mkdir(other, 0o755)
		link(t, src, other)
		o := safefs.Opts.FinalPath
		t.Cleanup(func() { safefs.Opts.FinalPath = o })
		safefs.Opts.FinalPath = func(string) (string, error) { return "", windows.ERROR_ACCESS_DENIED }
		contains(t, undoRefused(t, src, dst), other, dst)
	})
	t.Run("unknown link type", func(t *testing.T) {
		_, src, dst := movedApp(t)
		setReparse(t, src, 0x00001234, []byte("CleanVibe-test-1"), []byte("data"))
		contains(t, undoRefused(t, src, dst), src, dst)
	})
}

func intactThrough(p string) bool {
	b, err := os.ReadFile(filepath.Join(p, "sub", "a.txt"))
	return err == nil && string(b) == "hello"
}

// setReparse makes the folder p a reparse point. guid is needed for tags that are not from Microsoft.
func setReparse(t *testing.T, p string, tag uint32, guid, data []byte) {
	t.Helper()
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	b := binary.LittleEndian.AppendUint32(nil, tag)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(data)))
	b = append(append(append(b, 0, 0), guid...), data...)
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &b[0], uint32(len(b)), nil, 0, &n, nil); err != nil {
		t.Fatal("set reparse point:", err)
	}
}
