//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"unsafe"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// runningUnder lists processes (exe or loaded module) and running services under dir.
// Processes that deny access are skipped.
func runningUnder(dir string) []string {
	dir = safefs.Long(dir) // once here: procHit compares it with each module of each process
	var out []string
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer windows.CloseHandle(snap)
		pe := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
		for e := windows.Process32First(snap, &pe); e == nil; e = windows.Process32Next(snap, &pe) {
			if int(pe.ProcessID) == os.Getpid() || pe.ProcessID == 0 {
				continue
			}
			if hit := procHit(pe.ProcessID, dir); hit != "" {
				out = append(out, fmt.Sprintf("process %s (PID %d): %s", windows.UTF16ToString(pe.ExeFile[:]), pe.ProcessID, hit))
			}
		}
	}
	return append(out, servicesUnder(dir)...)
}

func procHit(pid uint32, dir string) string {
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
		buf, n := make([]uint16, 1024), uint32(1024)
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil && underOrEq(windows.UTF16ToString(buf[:n]), dir) {
			windows.CloseHandle(h)
			return windows.UTF16ToString(buf[:n])
		}
		windows.CloseHandle(h)
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPMODULE|windows.TH32CS_SNAPMODULE32, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	me := windows.ModuleEntry32{Size: uint32(unsafe.Sizeof(windows.ModuleEntry32{}))}
	for e := windows.Module32First(snap, &me); e == nil; e = windows.Module32Next(snap, &me) {
		if p := windows.UTF16ToString(me.ExePath[:]); underOrEq(p, dir) {
			return p
		}
	}
	return ""
}

// imagePathExe returns the exe path of a service ImagePath value:
// quotes, arguments, %VARS% and the driver forms `\??\`, `\SystemRoot\` and
// a path relative to the Windows folder (`System32\drivers\x.sys`) are handled.
func imagePathExe(s string) string {
	s = strings.TrimSpace(expandPct(s))
	if strings.HasPrefix(s, `"`) {
		if i := strings.Index(s[1:], `"`); i >= 0 {
			s = s[1 : i+1]
		} else {
			s = strings.Trim(s, `"`)
		}
	} else if i := strings.Index(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4] // path may contain spaces: cut after ".exe"
	}
	s = strings.TrimPrefix(s, `\??\`)
	switch {
	case len(s) > 12 && strings.EqualFold(s[:12], `\SystemRoot\`):
		return os.Getenv("SystemRoot") + s[11:]
	case s != "" && !strings.HasPrefix(s, `\`) && !(len(s) > 1 && s[1] == ':'):
		return os.Getenv("SystemRoot") + `\` + s // the kernel resolves a relative driver path from the Windows folder
	}
	return s
}

// expandPct expands %VAR% (the form used in registry values) with the process environment.
func expandPct(s string) string {
	out, err := registry.ExpandString(s)
	if err != nil {
		return s
	}
	return out
}

func servicesUnder(dir string) (out []string) {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return
	}
	names, _ := root.ReadSubKeyNames(-1) // ignored: read-only scan
	root.Close()                         // ignored: closing a read-only registry key
	var scm windows.Handle
	scm, _ = windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT) // ignored: nil scm means services are not checked
	if scm != 0 {
		defer windows.CloseServiceHandle(scm)
	}
	for _, n := range names {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		img, _, _ := k.GetStringValue("ImagePath") // ignored: missing value gives ""
		k.Close()                                  // ignored: closing a read-only registry key
		if img == "" || !underOrEq(imagePathExe(img), dir) {
			continue
		}
		if serviceRunning(scm, n) {
			out = append(out, fmt.Sprintf("service %s: %s", n, imagePathExe(img)))
		}
	}
	return
}

// serviceRunning is true unless the service is known to be stopped.
func serviceRunning(scm windows.Handle, name string) bool {
	if scm == 0 {
		return true
	}
	p, _ := windows.UTF16PtrFromString(name) // ignored: name has no NUL, so this cannot fail
	h, err := windows.OpenService(scm, p, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return true
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if windows.QueryServiceStatus(h, &st) != nil {
		return true
	}
	return st.CurrentState != windows.SERVICE_STOPPED
}

// checkNotRunning fails with the list of blockers under dir.
func checkNotRunning(dir string) error {
	if b := runningUnder(dir); len(b) > 0 {
		jsonMove.block(b...)
		return fmt.Errorf("app is running, close it and retry:\n  %s", strings.Join(b, "\n  "))
	}
	return nil
}
