//go:build windows

package main

import (
	"strings"
	"testing"
)

// CV-E2E-4: kill the real binary at each journal step, then run "undo" with no argument.
// The app folder must end fully moved or fully restored. Data is never lost.
// CV-QA-7: was TestE2ECrashRecovery.
func TestMove_E2E_CrashRecovery(t *testing.T) {
	steps := []struct {
		name string
		env  []string // extra env besides CLEANVIBE_CRASH_AT
	}{}
	for _, s := range []string{"probe-renamed", "before-copied", "after-copied", "before-renamed", "after-renamed",
		"before-linked", "after-linked", "before-done", "after-done"} {
		steps = append(steps, struct {
			name string
			env  []string
		}{"copy/" + s, []string{"CLEANVIBE_FORCE_COPY=1"}})
	}
	for _, s := range []string{"before-linked", "after-linked", "before-done", "after-done"} {
		steps = append(steps, struct {
			name string
			env  []string
		}{"same/" + s, nil})
	}
	for _, c := range steps {
		c := c
		t.Run(c.name, func(t *testing.T) {
			e := newE2E(t)
			e.register()
			h := e2eHash(t, e.src)
			step := c.name[strings.Index(c.name, "/")+1:]
			out, code := e.run(append([]string{"CLEANVIBE_CRASH_AT=" + step}, c.env...), "move", e.src, e.dst)
			if code != 3 {
				t.Fatalf("crash hook did not fire (code %d): %s", code, out)
			}
			out, code = e.run(nil, "undo") // recovery
			if code != 0 {
				t.Fatalf("recovery failed (%d): %s", code, out)
			}
			// CV-FIX-2: a crash right before the "linked" state leaves a junction. Recovery finishes the move.
			fail := t.Fatalf
			if exists(e.src + ".cleanvibe-old") {
				fail("backup left behind")
			}
			switch {
			case e2eIsPlainDir(e.src): // fully restored
				if e2eHash(t, e.src) != h {
					t.Fatal("restored folder differs")
				}
				if exists(e.dst) {
					t.Fatal("target left behind")
				}
				if got := e.installLoc(); !strings.EqualFold(got, e.src) {
					t.Fatalf("registry %q after restore", got)
				}
			case isJunction(e.src): // fully moved
				if e2eHash(t, e.dst) != h {
					t.Fatal("moved folder differs")
				}
				if got := e2eRunFake(t, e.src); got != "hello-data|deep-data" {
					t.Fatalf("app prints %q", got)
				}
				if got := e.installLoc(); !strings.EqualFold(got, e.src) {
					fail("registry %q after finish, want it unchanged", got)
				}
			default:
				t.Fatal("source is neither a plain folder nor a junction")
			}
			for _, s := range e.states() {
				if s != "done" && s != "rolledback" {
					fail("journal left in state %q", s)
				}
			}
		})
	}
}
