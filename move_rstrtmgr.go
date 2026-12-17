//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CV-MOVE-21: name the process that holds a file inside src. Called only after the rename
// probe failed and the process scan found nothing, so a successful move never loads rstrtmgr.dll.
// It never calls RmShutdown: CleanVibe only reports, it does not close anything.

const maxRMFiles = 512

type rmHolder struct {
	PID     uint32
	App     string
	Service string
}

// rmHolders is a variable so tests can replace the Restart Manager call.
var rmHolders = restartManagerHolders

// lockHolders returns "\n  [PID] App (Service)" lines for the holders, or "" when there are none or Restart Manager fails.
func lockHolders(src string) string {
	return holdersText(rmBinaries(src, maxRMFiles))
}

// lockHoldersOf is lockHolders for a list of items (CV-CORRAL-4): a file is asked about as is,
// whatever its extension; a folder adds its binaries.
func lockHoldersOf(paths []string) string {
	var files []string
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			files = append(files, p)
		} else {
			files = append(files, rmBinaries(p, maxRMFiles)...)
		}
	}
	if len(files) > maxRMFiles {
		files = files[:maxRMFiles]
	}
	return holdersText(files)
}

func holdersText(files []string) string {
	if len(files) == 0 {
		return ""
	}
	hs, err := rmHolders(files)
	if err != nil || len(hs) == 0 {
		return "" // not an error: Restart Manager does not see directory handles (for example a cmd.exe cwd)
	}
	var b strings.Builder
	b.WriteString("\n  held by:")
	for _, h := range hs {
		fmt.Fprintf(&b, "\n  [%d] %s", h.PID, h.App)
		if h.Service != "" {
			fmt.Fprintf(&b, " (%s)", h.Service)
		}
	}
	return b.String()
}

// rmBinaries lists up to max .exe/.dll/.ocx/.cpl files under dir: top level, then bin\, then the rest.
func rmBinaries(dir string, max int) []string {
	var files []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // ignored: unreadable entries are skipped
		if err == nil && !d.IsDir() {
			switch strings.ToLower(filepath.Ext(p)) {
			case ".exe", ".dll", ".ocx", ".cpl":
				files = append(files, p)
			}
		}
		return nil
	})
	rank := func(p string) int {
		switch d := strings.ToLower(filepath.Dir(p)); {
		case d == strings.ToLower(dir):
			return 0
		case d == strings.ToLower(filepath.Join(dir, "bin")):
			return 1
		}
		return 2
	}
	sort.SliceStable(files, func(i, j int) bool { return rank(files[i]) < rank(files[j]) })
	if len(files) > max {
		files = files[:max]
	}
	return files
}

type rmUniqueProcess struct {
	PID       uint32
	StartTime windows.Filetime
}

type rmProcessInfo struct {
	Process     rmUniqueProcess
	AppName     [256]uint16
	ServiceName [64]uint16
	AppType     int32
	AppStatus   uint32
	SessionID   uint32
	Restartable int32
}

func restartManagerHolders(files []string) ([]rmHolder, error) {
	dll := windows.NewLazySystemDLL("rstrtmgr.dll")
	start, reg, list, end := dll.NewProc("RmStartSession"), dll.NewProc("RmRegisterResources"), dll.NewProc("RmGetList"), dll.NewProc("RmEndSession")
	var h uint32
	key := make([]uint16, 33) // CCH_RM_SESSION_KEY + 1
	if r, _, _ := start.Call(uintptr(unsafe.Pointer(&h)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return nil, fmt.Errorf("RmStartSession: %w", windows.Errno(r))
	}
	defer end.Call(uintptr(h)) // ignored: nothing to do if closing the session fails
	ptrs := make([]*uint16, 0, len(files))
	for _, f := range files {
		if p, err := windows.UTF16PtrFromString(f); err == nil {
			ptrs = append(ptrs, p)
		}
	}
	if len(ptrs) == 0 {
		return nil, nil
	}
	if r, _, _ := reg.Call(uintptr(h), uintptr(len(ptrs)), uintptr(unsafe.Pointer(&ptrs[0])), 0, 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("RmRegisterResources: %w", windows.Errno(r))
	}
	var info []rmProcessInfo
	need, have, reasons := uint32(0), uint32(0), uint32(0)
	for try := 0; try < 4; try++ {
		var p *rmProcessInfo
		if len(info) > 0 {
			p = &info[0]
		}
		r, _, _ := list.Call(uintptr(h), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&have)), uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&reasons)))
		if r == 0 {
			break
		}
		if windows.Errno(r) != windows.ERROR_MORE_DATA {
			return nil, fmt.Errorf("RmGetList: %w", windows.Errno(r))
		}
		info, have = make([]rmProcessInfo, need), need
	}
	var out []rmHolder
	for i := 0; i < int(have) && i < len(info); i++ {
		out = append(out, rmHolder{info[i].Process.PID, windows.UTF16ToString(info[i].AppName[:]), windows.UTF16ToString(info[i].ServiceName[:])})
	}
	return out, nil
}
