//go:build windows

package main

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// junctionTo reports whether link is a junction that points at target, and target exists.
func junctionTo(link, target string) bool {
	t, ok := readJunction(link)
	if !ok || !exists(target) {
		return false
	}
	abs, err := filepath.Abs(target)
	return err == nil && strings.EqualFold(filepath.Clean(t), filepath.Clean(abs))
}

// readJunction returns the target path of a junction (mount point reparse tag).
func readJunction(p string) (string, bool) {
	ptr, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	h, err := windows.CreateFile(ptr, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]byte, 16*1024)
	var n uint32
	if windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil) != nil || n < 16 {
		return "", false
	}
	if binary.LittleEndian.Uint32(buf) != ioReparseTagMountPoint {
		return "", false
	}
	off, ln := int(binary.LittleEndian.Uint16(buf[8:]))+16, int(binary.LittleEndian.Uint16(buf[10:])) // substitute name
	if off+ln > int(n) || ln%2 != 0 {
		return "", false
	}
	u := make([]uint16, ln/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(buf[off+2*i:])
	}
	return strings.TrimPrefix(string(utf16.Decode(u)), `\??\`), true
}
