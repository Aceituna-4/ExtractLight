//go:build linux

package main

import (
	"os"
	"syscall"
)

// Linux version: only used to test the engine without Windows.
func enableSparse(f *os.File) bool { return true }

func punchHole(f *os.File, off, end int64) error {
	// FALLOC_FL_PUNCH_HOLE | FALLOC_FL_KEEP_SIZE
	_, _, e := syscall.Syscall6(syscall.SYS_FALLOCATE, f.Fd(), 3, uintptr(off), uintptr(end-off), 0, 0)
	if e != 0 {
		return e
	}
	return nil
}
