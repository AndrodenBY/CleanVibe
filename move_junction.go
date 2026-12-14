//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const ioReparseTagMountPoint = 0xA0000003

// isJunction reports whether p is a reparse point (junction or symlink).
func isJunction(p string) bool {
	ptr, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	a, err := windows.GetFileAttributes(ptr)
	return err == nil && a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// makeJunction creates link as a directory junction to target. No shell is used.
func makeJunction(link, target string) (err error) {
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	if st, e := os.Stat(target); e != nil || !st.IsDir() {
		return fmt.Errorf("junction target %s is not a directory", target)
	}
	if err = os.Mkdir(link, 0o755); err != nil { // fails if link exists: nothing is touched
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(link) // only the empty dir we made
		}
	}()
	sub := utf16.Encode([]rune(`\??\` + target))
	prn := utf16.Encode([]rune(target))
	pb := make([]byte, 0, 2*(len(sub)+len(prn)+2))
	for _, s := range [][]uint16{sub, prn} {
		for _, c := range s {
			pb = binary.LittleEndian.AppendUint16(pb, c)
		}
		pb = append(pb, 0, 0)
	}
	buf := binary.LittleEndian.AppendUint32(nil, ioReparseTagMountPoint)
	buf = binary.LittleEndian.AppendUint16(buf, uint16(8+len(pb))) // ReparseDataLength
	buf = binary.LittleEndian.AppendUint16(buf, 0)                 // Reserved
	buf = binary.LittleEndian.AppendUint16(buf, 0)                 // SubstituteNameOffset
	buf = binary.LittleEndian.AppendUint16(buf, uint16(2*len(sub)))
	buf = binary.LittleEndian.AppendUint16(buf, uint16(2*len(sub)+2)) // PrintNameOffset
	buf = binary.LittleEndian.AppendUint16(buf, uint16(2*len(prn)))
	buf = append(buf, pb...)

	lp, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(lp, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", link, err)
	}
	defer windows.CloseHandle(h)
	var n uint32
	if err = windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &buf[0], uint32(len(buf)), nil, 0, &n, nil); err != nil {
		return fmt.Errorf("create junction %s -> %s: %w", link, target, err)
	}
	return nil
}
