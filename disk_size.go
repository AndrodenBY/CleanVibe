//go:build windows

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetCompressedFileSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// allocSizeFn returns the bytes that p uses on disk. Tests replace it.
// The call reads metadata only: it does not download a cloud file that is online only.
var allocSizeFn = func(p string) (int64, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return 0, err
	}
	var high uint32
	low, _, err := procGetCompressedFileSize.Call(uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && err != syscall.Errno(0) { // INVALID_FILE_SIZE is also a valid low half
		return 0, err
	}
	return int64(high)<<32 | int64(uint32(low)), nil
}

const packedAttrs = windows.FILE_ATTRIBUTE_SPARSE_FILE | windows.FILE_ATTRIBUTE_COMPRESSED

// fileAttrs returns the attributes that the folder listing gave. Each call allocates: call it once per file.
func fileAttrs(fi fs.FileInfo) uint32 {
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return a.FileAttributes
	}
	return 0
}

// onDisk is the size that a delete of file p frees (CV-SCAN-6): the allocated size of a sparse or
// NTFS-compressed file, else the logical size, with no extra system call. An unreadable size is the logical size.
// Never use it for a space check or the Recycle Bin guard: those need the logical size.
func onDisk(p string, fi fs.FileInfo, attrs uint32) int64 {
	if attrs&packedAttrs != 0 {
		if n, err := allocSizeFn(p); err == nil {
			return n
		}
	}
	return fi.Size()
}

// diskSize is dirSize with onDisk sizes. Like WalkDir, it never enters a link, also when p is one.
func diskSize(p string) int64 {
	fi, err := os.Lstat(p)
	switch {
	case err != nil:
		return 0
	case fi.IsDir():
		return diskDir(p)
	case fi.Mode().IsRegular():
		scanTick(false)
		return onDisk(p, fi, fileAttrs(fi))
	}
	return 0
}

// diskDir builds a path only for a folder or a packed file. That pays for the attribute read of each file.
func diskDir(dir string) (n int64) {
	scanTick(true)
	ents, _ := os.ReadDir(dir) // ignored: like dirSize, count what can be read
	for _, e := range ents {
		if e.IsDir() {
			n += diskDir(filepath.Join(dir, e.Name()))
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		scanTick(false)
		fi, err := e.Info()
		if err != nil {
			continue
		}
		attrs, p := fileAttrs(fi), ""
		if attrs&packedAttrs != 0 {
			p = filepath.Join(dir, e.Name())
		}
		n += onDisk(p, fi, attrs)
	}
	return
}
