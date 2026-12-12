//go:build windows

package main

import (
	"unsafe"
)

var pGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")

func freeSpace(dir string) (int64, bool) {
	var avail, total, free uint64
	r, _, _ := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(u16(dir))),
		uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0, false
	}
	return int64(avail), true
}
