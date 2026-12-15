//go:build windows

package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// Replaced in tests so they never touch a real locked file or the reboot queue.
var (
	clTruncateFn = func(p string) error { return os.Truncate(p, 0) }
	clRebootFn   = clQueueDelete
)

// clQueueDelete asks Windows to delete p at the next restart. Needs admin.
func clQueueDelete(p string) error {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(u, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}

// clWarnReboot says why --on-reboot does nothing when the process is not elevated.
func clWarnReboot(w io.Writer, f clFlagSet, env clEnv) {
	if !f.yes || !f.onReboot || env.Elevated {
		return
	}
	if f.json {
		w = os.Stderr
	}
	fmt.Fprintln(w, "--on-reboot needs admin: run in an elevated terminal. Nothing was queued.")
}

// locked handles a file that cannot be deleted because it is in use.
// Reclaim empties it now. OnReboot queues its deletion. When neither works it counts as locked.
func (o *clOpts) locked(p string, fi fs.FileInfo, st *clStats) {
	done := false
	if o.Reclaim && clTruncateFn(p) == nil {
		st.Reclaimed++
		st.Size += fi.Size()
		done = true
	}
	if o.OnReboot && clRebootFn(p) == nil {
		st.Queued++
		done = true
	}
	if !done {
		st.Locked++
	}
}
