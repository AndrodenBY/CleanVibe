//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Replaced in tests: keep list, "folder in use" test and the Recycle Bin call.
var (
	orphanKeepFn = func() []string { return clLoadKeep(clKeepFile()) }
	orphanBusyFn = orphanFolderBusy
)

// splitCleanFlags takes --clean, --yes and --include-userdata out of args. The rest goes to parseOrphanArgs.
func splitCleanFlags(args []string) (clean, yes, userdata bool, rest []string, err error) {
	for _, a := range args {
		switch a {
		case "--clean":
			clean = true
		case "--yes":
			yes = true
		case "--include-userdata":
			userdata = true
		default:
			rest = append(rest, a)
		}
	}
	if (yes || userdata) && !clean {
		err = fmt.Errorf("--yes and --include-userdata work only with --clean. %s", orphansUsage)
	}
	return
}

// orphanFolderBusy reports a running program whose exe file is inside p.
func orphanFolderBusy(p string) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true // cannot tell: treat as in use
	}
	defer windows.CloseHandle(snap)
	pe := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if e != nil {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		e = windows.QueryFullProcessImageName(h, 0, &buf[0], &n)
		windows.CloseHandle(h)
		if e == nil && underOrEq(windows.UTF16ToString(buf[:n]), p) {
			return true
		}
	}
	return false
}

// orphanVerdict says why a folder must not be recycled, or "" when it may.
func orphanVerdict(o orphan, keep []string, userdata bool) string {
	fi, err := os.Lstat(o.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "missing"
	case err != nil:
		return "cannot read: " + err.Error()
	case clIsLink(fi) || !fi.IsDir():
		return "link or not a folder, not followed"
	case o.Level < lvGood:
		return "below good, not touched"
	case o.Class != clsCache && o.Class != clsConfig && !userdata:
		return "user data, add --include-userdata" // an empty or unknown class counts as userdata
	case clDenied(o.Path):
		return "deny list"
	case clKept(o.Path, keep):
		return "keep list"
	case orphanBusyFn(o.Path):
		return "in use"
	}
	return ""
}

// orphanQuota says why the Recycle Bin cannot hold o ("" when it can). Dry runs do not ask the shell.
func orphanQuota(o orphan, yes bool) string {
	if !yes {
		return ""
	}
	if _, sk := recycleGuard([]clBatched{{filepath.Clean(o.Path), o.Size}}); len(sk) > 0 {
		return sk[0].why
	}
	return ""
}

// orphanTotals holds the numbers of the last line of orphans --clean.
type orphanTotals struct {
	Folders int   `json:"folders"` // recycled, or would be recycled in a dry run
	Bytes   int64 `json:"bytes"`   // on-disk size of those folders
	Skipped int   `json:"skipped"`
	Failed  int   `json:"failed"`
}

// orphansClean prints one result line per folder, and with yes sends the good ones to the Recycle Bin.
func orphansClean(w io.Writer, res []orphan, yes, userdata bool) {
	keep := orphanKeepFn()
	var done, skipped, failed int
	var bytes int64
	items := []orphanJSON{}
	for _, o := range res {
		verb, note := "would recycle", ""
		j := orphanToJSON(o)
		if why := orphanVerdict(o, keep, userdata); why != "" {
			verb, note = "skipped", " ("+why+")"
			j.SkipReason = why
			skipped++
		} else if sk := orphanQuota(o, yes); sk != "" {
			verb, note = "skipped", " ("+sk+")"
			j.SkipReason = sk
			skipped++
		} else if yes {
			if err := clRecycleFn([]string{filepath.Clean(o.Path)}); err != nil {
				verb, note = "failed", " ("+err.Error()+")"
				j.Error = err.Error()
				failed++
			} else {
				verb = "recycled"
				done++
				bytes += o.disk()
			}
		} else {
			done++
			bytes += o.disk()
		}
		j.Result = strings.ReplaceAll(verb, " ", "_")
		items = append(items, j)
		fmt.Fprintf(w, "%-13s %10s  %s%s\n", verb, human(o.disk()), o.Path, note)
		fmt.Fprintf(w, "              %s / %s\n", o.Evidence, o.Class)
		var why []string
		for _, r := range o.Recs {
			why = append(why, fmt.Sprintf("%+d %s", r.Pts, r.Why))
		}
		fmt.Fprintf(w, "              %s\n", strings.Join(why, "; "))
	}
	if jsonOrphans != nil {
		jsonOrphans.Items, jsonOrphans.Totals = items, &orphanTotals{done, bytes, skipped, failed}
	}
	word := "would recycle"
	if yes {
		word = "recycled"
	}
	fmt.Fprintf(w, "\n%s %d folders (%s). Skipped: %d. Failed: %d.\n", word, done, human(bytes), skipped, failed)
	if !yes {
		fmt.Fprintln(w, "Dry run, nothing changed. Add --yes to send them to the Recycle Bin.")
	}
}
