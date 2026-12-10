//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	fsctlSetSparse   = 0x000900C4
	fsctlSetZeroData = 0x000980C8
)

var pDeviceIoControl = syscall.NewLazyDLL("kernel32.dll").NewProc("DeviceIoControl")

// enableSparse marca el archivo como disperso (solo NTFS/ReFS).
func enableSparse(f *os.File) bool {
	var ret uint32
	r, _, _ := pDeviceIoControl.Call(f.Fd(), fsctlSetSparse, 0, 0, 0, 0, uintptr(unsafe.Pointer(&ret)), 0)
	return r != 0
}

// punchHole devuelve al disco el rango [off, end) del archivo.
func punchHole(f *os.File, off, end int64) error {
	z := struct{ off, end int64 }{off, end}
	var ret uint32
	r, _, e := pDeviceIoControl.Call(f.Fd(), fsctlSetZeroData,
		uintptr(unsafe.Pointer(&z)), unsafe.Sizeof(z), 0, 0, uintptr(unsafe.Pointer(&ret)), 0)
	if r == 0 {
		return fmt.Errorf("FSCTL_SET_ZERO_DATA: %v", e)
	}
	return nil
}
