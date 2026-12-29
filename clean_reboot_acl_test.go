//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// CV-CLEAN-22: only SYSTEM, Administrators and TrustedInstaller may control a folder above a queued file.

const (
	aclTI   = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
	aclUser = "S-1-5-21-1-2-3-1001"
)

func aclIcacls(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v %s", err, out)
	}
}

// aclCheckSDDL runs the check on a descriptor in text form. A test cannot give a folder to another owner without admin.
func aclCheckSDDL(t *testing.T, sddl string) (bool, error) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatalf("%s: %v", sddl, err)
	}
	return clSDCanSwap(sd)
}

func TestClean_RebootACLUserFolder(t *testing.T) { // AC1
	if bad, err := clNonAdminCanSwap(t.TempDir()); err != nil || !bad {
		t.Errorf("a folder of the current user: bad=%v err=%v, want true", bad, err)
	}
	const admins = "O:SYD:(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	for _, sid := range []string{aclUser, "WD", "BU", "AU", "CO", "S-1-5-80-1-2-3-4-5"} {
		if bad, err := aclCheckSDDL(t, admins+"(A;OICI;FA;;;"+sid+")"); err != nil || !bad {
			t.Errorf("full control for %s: bad=%v err=%v, want true", sid, bad, err)
		}
	}
	// Each listed right alone is enough. Read, execute and "add file" are not.
	for mask, want := range map[string]bool{
		"0x40": true, "0x10000": true, "0x40000": true, "0x80000": true, "0x40000000": true, "0x10000000": true,
		"0x1200a9": false, "0x100026": false,
	} {
		if bad, err := aclCheckSDDL(t, admins+"(A;;"+mask+";;;"+aclUser+")"); err != nil || bad != want {
			t.Errorf("right %s: bad=%v err=%v, want %v", mask, bad, err, want)
		}
	}
}

func TestClean_RebootACLOwner(t *testing.T) { // AC2
	for sddl, want := range map[string]bool{
		"O:" + aclUser + "D:(A;;FA;;;SY)": true,
		"D:(A;;FA;;;SY)":                  true, // no owner
		"O:SYD:NO_ACCESS_CONTROL":         true, // no DACL: everyone has full access
		"O:SYD:(A;;FA;;;SY)":              false,
		"O:BAD:(A;;FA;;;BA)":              false,
		"O:" + aclTI + "D:(A;;FA;;;" + aclTI + ")(D;;FA;;;" + aclUser + ")": false, // a deny entry gives nothing
	} {
		if bad, err := aclCheckSDDL(t, sddl); err != nil || bad != want {
			t.Errorf("%s: bad=%v err=%v, want %v", sddl, bad, err, want)
		}
	}
}

func TestClean_RebootACLSystemFolders(t *testing.T) { // AC3, read only
	win, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	for d := win; ; d = filepath.Dir(d) {
		if bad, err := clNonAdminCanSwap(d); err != nil || bad {
			t.Errorf("%s: bad=%v err=%v, want accepted", d, bad, err)
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	// The permissions that Windows Setup gives to Windows\Temp.
	if bad, err := aclCheckSDDL(t, "O:SYG:SYD:PAI(A;OICIIO;GA;;;CO)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;CI;0x100026;;;BU)"); err != nil || bad {
		t.Errorf("default Windows Temp: bad=%v err=%v, want accepted", bad, err)
	}
	// Only an admin can read the permissions of Temp itself.
	tmp := filepath.Join(win, "Temp")
	// The image of the GitHub runner runs "icacls %SystemRoot%\Temp /grant Users:f" (actions/runner-images,
	// Configure-System.ps1). Every user can swap a file there, so on such a PC the check must refuse (CV-CI-7).
	if sd, err := windows.GetNamedSecurityInfo(tmp, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION); err == nil &&
		regexp.MustCompile(`\(A;[^;]*;FA;;;(BU|WD)\)`).MatchString(sd.String()) {
		if bad, err := clNonAdminCanSwap(tmp); err != nil || !bad {
			t.Errorf("%s gives all users full control (%s): bad=%v err=%v, want refused", tmp, sd, bad, err)
		}
		return
	}
	if bad, err := clNonAdminCanSwap(tmp); errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Logf("%s: permissions not readable without admin, not checked", tmp)
	} else if err != nil || bad {
		t.Errorf("%s: bad=%v err=%v, want accepted", tmp, bad, err)
	}
}

func TestClean_RebootACLInheritOnly(t *testing.T) { // AC4
	for ace, want := range map[string]bool{
		"(A;OICIIO;GA;;;CO)":           false,
		"(A;OICIIO;SDGXGWGR;;;AU)":     false, // the root of C: has this entry
		"(XA;OICIIO;FA;;;AU;(1 == 1))": false,
		"(A;OICI;SDGXGWGR;;;AU)":       true,
	} {
		if bad, err := aclCheckSDDL(t, "O:SYD:(A;;FA;;;SY)"+ace); err != nil || bad != want {
			t.Errorf("%s: bad=%v err=%v, want %v", ace, bad, err, want)
		}
	}
}

// aclReboot runs the item over dir, outside the profile, with a fake reboot queue.
func aclReboot(t *testing.T, dir string, check func(string) (bool, error)) (clStats, []string) {
	t.Helper()
	_, q := fakeLockFns(t)
	clUserRoot = func() string { return filepath.Join(dir, "elsewhere") }
	old := clWritableFn
	clWritableFn = check
	t.Cleanup(func() { clWritableFn = old })
	st := (&clItem{Paths: []string{dir}, mode: "dir", onReboot: true}).run(false, false, nil)
	return st, *q
}

// aclNoBackup runs clNonAdminCanSwap without the backup and restore privileges. An elevated process can have
// them enabled, and then Windows lets it read every descriptor, so no folder is unreadable (CV-CI-7).
func aclNoBackup(t *testing.T, d string) (bool, error) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.ImpersonateSelf(windows.SecurityImpersonation); err != nil {
		t.Fatal(err)
	}
	defer windows.RevertToSelf()
	var tok windows.Token
	if err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, true, &tok); err != nil {
		t.Fatal(err)
	}
	defer tok.Close()
	for _, n := range []string{"SeBackupPrivilege", "SeRestorePrivilege"} {
		tp := windows.Tokenprivileges{PrivilegeCount: 1} // attribute 0: disabled
		if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(n), &tp.Privileges[0].Luid); err != nil {
			t.Fatal(err)
		}
		if err := windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	return clNonAdminCanSwap(d)
}

func TestClean_RebootACLUnreadable(t *testing.T) { // AC5
	if _, err := clNonAdminCanSwap(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing folder: want an error")
	}
	// OWNER RIGHTS without "read permissions" takes that right from the owner too.
	dir := t.TempDir()
	aclIcacls(t, dir, "/inheritance:r", "/grant:r", "*S-1-3-4:(OI)(CI)(RD,WD,AD,X,DC,RA,WA,S,DE)")
	if bad, err := aclNoBackup(t, dir); err == nil {
		acl, _ := exec.Command("icacls", dir).CombinedOutput()
		priv, _ := exec.Command("whoami", "/priv").CombinedOutput()
		t.Errorf("unreadable permissions: bad=%v, want an error\n%s\n%s", bad, acl, priv)
	}
	unknown := func(string) (bool, error) {
		return aclCheckSDDL(t, "O:SYD:(A;;FA;;;SY)(XA;;FR;;;AU;(1 == 1))")
	}
	if _, err := unknown(""); err == nil {
		t.Error("callback allow entry: want an error")
	}
	for name, check := range map[string]func(string) (bool, error){"unreadable": func(string) (bool, error) { return aclNoBackup(t, dir) }, "unknown entry": unknown} {
		if st, q := aclReboot(t, filepath.Dir(lockedFile(t, 5)), check); len(q) != 0 || st.Queued != 0 || st.Locked != 1 {
			t.Errorf("%s: queue=%v %+v", name, q, st)
		}
	}
}

func TestClean_RebootACLRefusedMessage(t *testing.T) { // AC6
	p := lockedFile(t, 5)
	other := filepath.Join(filepath.Dir(p), "z-other.log") // comes after locked.log
	if err := os.WriteFile(other, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, q := aclReboot(t, filepath.Dir(p), clNonAdminCanSwap)
	if len(q) != 0 || st.Locked != 1 || st.Files != 1 {
		t.Errorf("queue=%v %+v", q, st)
	}
	if len(st.Msgs) != 1 || !strings.Contains(st.Msgs[0], "on-reboot refused "+p) || !strings.Contains(st.Msgs[0], "can be changed by non-admin users") {
		t.Errorf("messages: %q", st.Msgs)
	}
	if _, err := os.Lstat(other); !os.IsNotExist(err) {
		t.Errorf("the other file was not deleted: %v", err)
	}
}
