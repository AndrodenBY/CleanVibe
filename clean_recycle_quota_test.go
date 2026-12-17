//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Real tests never read the real Recycle Bin: default to "unlimited". Tests below override it.
func init() {
	recycleCapFn = func(string) (int64, int64, error) { return 1 << 60, 0, nil }
}

func fakeCap(t *testing.T, capacity, used int64, err error) {
	t.Helper()
	old := recycleCapFn
	recycleCapFn = func(string) (int64, int64, error) { return capacity, used, err }
	t.Cleanup(func() { recycleCapFn = old })
}

// CV-QA-7: was TestRecycleGuard.
func TestClean_RecycleGuard(t *testing.T) {
	items := func(sizes ...int64) []clBatched {
		var r []clBatched
		for i, s := range sizes {
			r = append(r, clBatched{`C:\` + string(rune('a'+i)), s})
		}
		return r
	}
	t.Run("AC1 fits: all pass, nothing skipped", func(t *testing.T) {
		fakeCap(t, 100, 0, nil)
		ok, sk := recycleGuard(items(10, 20))
		if len(ok) != 2 || len(sk) != 0 {
			t.Fatal(ok, sk)
		}
	})
	t.Run("AC2 item bigger than capacity: skipped with reason", func(t *testing.T) {
		fakeCap(t, 100, 0, nil)
		ok, sk := recycleGuard(items(101))
		if len(ok) != 0 || len(sk) != 1 || !strings.Contains(sk[0].why, "too big for the Recycle Bin") {
			t.Fatal(ok, sk)
		}
	})
	t.Run("AC3 capacity unreadable: fail closed", func(t *testing.T) {
		fakeCap(t, 0, 0, errors.New("boom"))
		ok, sk := recycleGuard(items(1))
		if len(ok) != 0 || len(sk) != 1 || !strings.Contains(sk[0].why, "boom") {
			t.Fatal(ok, sk)
		}
	})
	t.Run("AC3 bin disabled (capacity 0): skipped", func(t *testing.T) {
		fakeCap(t, 0, 0, nil)
		if ok, sk := recycleGuard(items(1)); len(ok) != 0 || len(sk) != 1 {
			t.Fatal(ok, sk)
		}
	})
	t.Run("bin turned off (NukeOnDelete): skipped, says so", func(t *testing.T) {
		fakeCap(t, 0, 0, errRecycleOff)
		ok, sk := recycleGuard(items(1))
		want := "the Recycle Bin is turned off on drive C: (Delete files immediately); nothing was deleted"
		if len(ok) != 0 || len(sk) != 1 || sk[0].why != want {
			t.Fatal(ok, sk)
		}
	})
	t.Run("AC4 each fits, total does not: overflow skipped", func(t *testing.T) {
		fakeCap(t, 100, 0, nil)
		ok, sk := recycleGuard(items(60, 60, 30))
		if len(ok) != 2 || ok[0].size != 60 || ok[1].size != 30 || len(sk) != 1 || sk[0].size != 60 {
			t.Fatal(ok, sk)
		}
		if !strings.Contains(sk[0].why, "not enough free space") {
			t.Fatal(sk[0].why)
		}
	})
	t.Run("AC4 used space counts against the batch", func(t *testing.T) {
		fakeCap(t, 100, 90, nil)
		if ok, sk := recycleGuard(items(20)); len(ok) != 0 || len(sk) != 1 {
			t.Fatal(ok, sk)
		}
	})
}

// CV-QA-7: was TestCleanFlushSkipsTooBig.
func TestClean_FlushSkipsTooBig(t *testing.T) { // AC1 + AC4 through flush
	calls := clFakeRecycle(t, nil)
	fakeCap(t, 100, 0, nil)
	o := &clOpts{Recycle: true}
	o.batch = []clBatched{{`C:\a`, 40}, {`C:\b`, 70}, {`C:\c`, 50}}
	var st clStats
	o.flush(&st)
	if len(*calls) != 1 || len((*calls)[0]) != 2 || (*calls)[0][0] != `C:\a` || (*calls)[0][1] != `C:\c` {
		t.Fatal(*calls)
	}
	if st.Files != 2 || st.Size != 90 || st.Errors != 1 || len(st.Msgs) != 1 || !strings.Contains(st.Msgs[0], `C:\b`) {
		t.Fatalf("%+v", st)
	}
}

// CV-QA-7: was TestCleanFlushFailsClosed.
func TestClean_FlushFailsClosed(t *testing.T) { // AC3
	calls := clFakeRecycle(t, nil)
	fakeCap(t, 0, 0, errors.New("no registry"))
	o := &clOpts{Recycle: true}
	o.batch = []clBatched{{`C:\a`, 1}}
	var st clStats
	o.flush(&st)
	if len(*calls) != 0 || st.Files != 0 || st.Errors != 1 {
		t.Fatal(*calls, st)
	}
}

// CV-QA-7: was TestOrphansCleanQuotaLines.
func TestClean_OrphansCleanQuotaLines(t *testing.T) {
	cleanSetup(t)
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "f"), make([]byte, 50), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name         string
		capacity     int64
		err          error
		wantRecycled bool
		wantText     string
	}{
		{"fits", 1000, nil, true, "recycled "},
		{"too big", 10, nil, false, "too big for the Recycle Bin"},
		{"unreadable", 0, errors.New("nope"), false, "nope"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			old := clRecycleFn
			clRecycleFn = func(p []string) error { got = append(got, p...); return nil }
			t.Cleanup(func() { clRecycleFn = old })
			fakeCap(t, c.capacity, 0, c.err)
			var w bytes.Buffer
			orphansClean(&w, []orphan{{Path: d, Size: 50, Level: lvGood, Class: clsCache}}, true, false)
			if (len(got) == 1) != c.wantRecycled || !strings.Contains(w.String(), c.wantText) {
				t.Fatalf("got=%v\n%s", got, w.String())
			}
			if _, err := os.Stat(filepath.Join(d, "f")); err != nil {
				t.Fatal("folder must still exist")
			}
			if !c.wantRecycled && !strings.Contains(w.String(), "Skipped: 1") {
				t.Fatal(w.String())
			}
		})
	}
}

// Read-only check of the real shell/registry calls on the system drive.
// CV-QA-7: was TestRecycleCapacityReal.
func TestClean_RecycleCapacityReal(t *testing.T) {
	c, u, err := recycleCapacity(os.Getenv("SystemDrive"))
	if errors.Is(err, errRecycleOff) {
		t.Skip("Recycle Bin is turned off on the system drive")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("capacity=%d used=%d", c, u)
	if c < 0 || u < 0 {
		t.Fatal(c, u)
	}
}
