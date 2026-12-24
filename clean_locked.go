//go:build windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Replaced in tests so they never touch a real locked file or the reboot queue.
var (
	clTruncateFn = clTruncate
	clRebootFn   = clQueueDelete
	clUserRoot   = func() string { return os.Getenv("USERPROFILE") }
	clWritableFn = clNonAdminCanSwap
)

// clTruncate empties the file name in the opened folder par. It opens first and empties after the identity
// check, because os.Root follows a relative symlink that stays inside par.
func clTruncate(par *os.Root, name string) error {
	want, err := par.Lstat(name)
	if err != nil {
		return err
	}
	f, err := par.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if got, err := f.Stat(); err != nil {
		return err
	} else if !os.SameFile(want, got) {
		return errClSwapped
	}
	return f.Truncate(0)
}

// clQueueDelete asks Windows to delete p at the next restart. Needs admin.
func clQueueDelete(p string) error {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(u, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}

// clNeedAdmin refuses a real --on-reboot run from a non-elevated terminal, before anything is deleted.
func clNeedAdmin(f clFlagSet, env clEnv) error {
	if f.yes && f.onReboot && !env.Elevated {
		return errors.New("--on-reboot needs admin: run in an elevated terminal. Nothing was deleted or queued")
	}
	return nil
}

// clRebootTarget returns the real path to queue for p, or why p must not be queued:
// regular files only, no reparse point above it, and (outside %USERPROFILE%) no folder
// above it that a non-admin can rename or delete. That stops a junction swap that SYSTEM
// would follow at boot.
func clRebootTarget(p string, fi fs.FileInfo) (string, error) {
	if !fi.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	for d := filepath.Dir(filepath.Clean(p)); ; d = filepath.Dir(d) {
		if dfi, err := os.Lstat(d); err == nil && clIsLink(dfi) {
			return "", errors.New("a parent folder is a junction or symlink: " + d)
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	fp, err := finalPath(p)
	if err != nil {
		return "", err
	}
	if root := clUserRoot(); root != "" && underOrEq(fp, canonOrRaw(root)) {
		return fp, nil
	}
	for d := filepath.Dir(fp); ; d = filepath.Dir(d) {
		if bad, err := clWritableFn(d); err != nil || bad {
			return "", errors.New("a parent folder can be changed by non-admin users: " + d)
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return fp, nil
}

// clNonAdminCanSwap: true when an account other than SYSTEM, Administrators or TrustedInstaller owns
// folder d, or has a right that can rename or delete it or its children (see clSDCanSwap).
// An owner or DACL that cannot be read is an error: the caller refuses.
func clNonAdminCanSwap(d string) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(d, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	return clSDCanSwap(sd)
}

// clTrustedSID: true for the accounts that already control the whole PC.
func clTrustedSID(sid *windows.SID) bool {
	switch sid.String() {
	case "S-1-5-18", // SYSTEM
		"S-1-5-32-544", // Administrators
		"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464": // TrustedInstaller
		return true
	}
	return false
}

// clSDCanSwap is the check of clNonAdminCanSwap on a security descriptor. The owner counts, because an
// owner can always change the DACL. Deny entries are ignored: that can only refuse more.
func clSDCanSwap(sd *windows.SECURITY_DESCRIPTOR) (bool, error) {
	owner, _, err := sd.Owner()
	if err != nil {
		return false, err
	}
	if owner == nil || !clTrustedSID(owner) {
		return true, nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return false, err
	}
	if dacl == nil {
		return true, nil // no DACL: everyone has full access
	}
	// DELETE_CHILD, DELETE, WRITE_DAC, WRITE_OWNER, GENERIC_WRITE, GENERIC_ALL
	const swap = 0x40 | 0x10000 | 0x40000 | 0x80000 | 0x40000000 | 0x10000000
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return false, err
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		switch ace.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			if ace.Mask&swap != 0 && !clTrustedSID((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
				return true, nil
			}
		case windows.ACCESS_DENIED_ACE_TYPE, 0x6, 0xA, 0xC: // deny: plain, object, callback, callback object
		default:
			return false, fmt.Errorf("unknown permission entry type %d", ace.Header.AceType)
		}
	}
	return false, nil
}

// clReclaimable: true for a log-like file name that --reclaim may empty (.log .txt .out .old .etl,
// or a rotated log such as x.log.1 / x.log.2024-01-01). Anything else (a SQLite or LevelDB file,
// an mmap cache) can be corrupted by truncation while its program holds it open.
func clReclaimable(name string) bool {
	n := strings.ToLower(filepath.Base(name))
	for _, ext := range []string{".log", ".txt", ".out", ".old", ".etl"} {
		if strings.HasSuffix(n, ext) {
			return true
		}
	}
	i := strings.LastIndex(n, ".log.")
	return i >= 0 && i+5 < len(n) && strings.Trim(n[i+5:], "0123456789-_.") == ""
}

// locked handles a file that cannot be deleted because it is in use.
// Reclaim empties it now, for log-like files only (clReclaimable). OnReboot queues its deletion. When neither works it counts as locked.
func (o *clOpts) locked(par *os.Root, p string, fi fs.FileInfo, st *clStats) {
	done, size := false, onDisk(p, fi, fileAttrs(fi)) // read before the file is emptied
	if o.Reclaim && clReclaimable(p) && clTruncateFn(par, filepath.Base(p)) == nil {
		st.Reclaimed++
		st.Size += size
		done = true
	}
	if o.OnReboot {
		fp, err := clRebootTarget(p, fi)
		if err == nil { // CV-CLEAN-18: the path must still lead into the folder that was listed
			if real, e := clRootPath(par); e != nil {
				err = e
			} else if clNorm(filepath.Dir(fp)) != clNorm(real) {
				err = errClSwapped
			}
		}
		if err != nil {
			if len(st.Msgs) < 5 {
				st.Msgs = append(st.Msgs, "on-reboot refused "+p+": "+err.Error())
			}
		} else if clRebootFn(fp) == nil {
			st.Queued++
			done = true
		}
	}
	if !done {
		st.Locked++
	}
}
