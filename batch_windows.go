//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var pCreateMutexW = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
var pCloseHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("CloseHandle")

// collectBatch gathers every selected file into a single process.
//
// When several .rar files are selected and a menu action is chosen, Explorer
// starts one process per file. Each process appends its file to a queue; only
// the first one (the leader) continues, waits until files stop arriving and
// extracts them all together. The rest exit immediately.
func collectBatch(mode string, files []string) ([]string, bool) {
	queue := filepath.Join(os.TempDir(), "ExtractLight-"+mode+".queue")

	// A stale queue (from an earlier crash) must not mix with this selection.
	if st, err := os.Stat(queue); err == nil && time.Since(st.ModTime()) > 30*time.Second {
		os.Remove(queue)
	}
	if f, err := os.OpenFile(queue, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		for _, name := range files {
			abs, _ := filepath.Abs(name)
			f.WriteString(abs + "\n")
		}
		f.Close()
	} else {
		return files, true // no queue: work with what we were given
	}

	h, _, errno := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16("Local\\ExtractLight-"+mode))))
	if h == 0 {
		return files, true
	}
	if errno == syscall.Errno(183) { // ERROR_ALREADY_EXISTS: a leader is running
		pCloseHandle.Call(h)
		return nil, false
	}

	// We are the leader: wait until the queue stops growing.
	var last int64 = -1
	stable := 0
	for i := 0; i < 40 && stable < 3; i++ {
		time.Sleep(250 * time.Millisecond)
		st, err := os.Stat(queue)
		if err != nil {
			break
		}
		if st.Size() == last {
			stable++
		} else {
			stable = 0
			last = st.Size()
		}
	}

	data, _ := os.ReadFile(queue)
	os.Remove(queue)
	pCloseHandle.Call(h) // release the next batch

	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !seen[strings.ToLower(line)] {
			seen[strings.ToLower(line)] = true
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = files
	}
	return out, true
}
