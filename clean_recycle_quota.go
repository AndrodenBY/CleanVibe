//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// recycleCapFn returns the Recycle Bin capacity and the bytes already used for one volume ("C:").
// Tests replace it. An error means "unknown": the guard then refuses to recycle (fail closed).
var recycleCapFn = recycleCapacity

// errRecycleOff means the volume has "Delete files immediately" (NukeOnDelete) set: the shell would delete for good.
var errRecycleOff = errors.New("the Recycle Bin is turned off")

type recycleSkip struct {
	path string
	size int64
	why  string
}

// recycleGuard splits items into those the Recycle Bin can hold and those it cannot.
// SHFileOperation deletes permanently when an item does not fit, so a doubtful item is skipped, never sent.
func recycleGuard(items []clBatched) (ok []clBatched, skipped []recycleSkip) {
	type vol struct {
		free int64
		err  error
		cap  int64
	}
	vols := map[string]*vol{}
	for _, it := range items {
		name := filepath.VolumeName(it.path)
		v := vols[name]
		if v == nil {
			c, used, err := recycleCapFn(name)
			v = &vol{free: c - used, err: err, cap: c}
			vols[name] = v
		}
		switch {
		case errors.Is(v.err, errRecycleOff):
			skipped = append(skipped, recycleSkip{it.path, it.size, "the Recycle Bin is turned off on drive " + name + " (Delete files immediately); nothing was deleted"})
		case v.err != nil:
			skipped = append(skipped, recycleSkip{it.path, it.size, "cannot read the Recycle Bin capacity: " + v.err.Error()})
		case it.size > v.cap:
			skipped = append(skipped, recycleSkip{it.path, it.size, fmt.Sprintf("too big for the Recycle Bin (%s, capacity %s)", human(it.size), human(v.cap))})
		case it.size > v.free:
			skipped = append(skipped, recycleSkip{it.path, it.size, "not enough free space in the Recycle Bin"})
		default:
			v.free -= it.size
			ok = append(ok, it)
		}
	}
	return
}

var (
	procSHQueryRecycleBin = syscall.NewLazyDLL("shell32.dll").NewProc("SHQueryRecycleBinW")
)

const recycleKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`

// recycleCapacity reads the bin limit (registry MaxCapacity in MB, else Windows' default of 10% of the volume)
// and the bytes in the bin (SHQueryRecycleBin). "Delete files immediately" (NukeOnDelete) gives errRecycleOff.
func recycleCapacity(vol string) (capacity, used int64, err error) {
	root := vol + `\`
	guid, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, 0, err
	}
	var name [windows.MAX_PATH]uint16
	if err = windows.GetVolumeNameForVolumeMountPoint(guid, &name[0], uint32(len(name))); err != nil {
		return 0, 0, err
	}
	// \\?\Volume{guid}\  ->  {guid}
	s := windows.UTF16ToString(name[:])
	g := s[len(`\\?\Volume`) : len(s)-1]
	var total uint64
	if err = windows.GetDiskFreeSpaceEx(guid, nil, &total, nil); err != nil {
		return 0, 0, err
	}
	capacity = int64(total / 10)
	if k, e := registry.OpenKey(registry.CURRENT_USER, recycleKey+g, registry.QUERY_VALUE); e == nil {
		defer k.Close()
		if n, _, e := k.GetIntegerValue("NukeOnDelete"); e == nil && n == 1 {
			return 0, 0, errRecycleOff
		}
		if mb, _, e := k.GetIntegerValue("MaxCapacity"); e == nil {
			capacity = int64(mb) << 20
		} else if e != registry.ErrNotExist {
			return 0, 0, e
		}
	} else if e != registry.ErrNotExist {
		return 0, 0, e
	}
	var info struct {
		cb       uint32
		size     int64
		numItems int64
	}
	info.cb = uint32(unsafe.Sizeof(info))
	p, _ := windows.UTF16PtrFromString(root)
	if r, _, _ := procSHQueryRecycleBin.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&info))); r != 0 {
		return 0, 0, fmt.Errorf("SHQueryRecycleBin error 0x%x", r)
	}
	return capacity, info.size, nil
}
