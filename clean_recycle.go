//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var procSHFileOperation = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

type clShFileOp struct {
	Hwnd    uintptr
	Func    uint32
	From    *uint16
	To      *uint16
	Flags   uint16
	Aborted int32
	Maps    uintptr
	Title   *uint16
}

// clRecycle sends full file paths to the Recycle Bin (one call, silent, no prompts).
func clRecycle(paths []string) error {
	var buf []uint16
	for _, p := range paths {
		buf = append(buf, utf16.Encode([]rune(p))...)
		buf = append(buf, 0)
	}
	buf = append(buf, 0)
	const foDelete, allowUndo, noConfirm, silent, noErrUI = 3, 0x40, 0x10, 0x4, 0x400
	op := clShFileOp{Func: foDelete, From: &buf[0], Flags: allowUndo | noConfirm | silent | noErrUI}
	r, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op))) // ignored: LastErr from Call is not used, the return code r is checked
	if r != 0 {
		return fmt.Errorf("SHFileOperation error 0x%x", r)
	}
	if op.Aborted != 0 {
		return fmt.Errorf("SHFileOperation aborted")
	}
	return nil
}
