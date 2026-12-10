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

// collectBatch reúne en un solo proceso todos los archivos seleccionados.
//
// Cuando se eligen varios .rar y se pulsa una opción del menú, Explorer arranca un
// proceso por archivo. Cada proceso apunta su archivo en una cola; solo el primero
// (el líder) sigue adelante, espera a que dejen de llegar archivos y los extrae
// todos juntos. Los demás terminan enseguida.
func collectBatch(mode string, files []string) ([]string, bool) {
	queue := filepath.Join(os.TempDir(), "ExtractLight-"+mode+".cola")

	// Una cola vieja (de un fallo anterior) no debe mezclarse con esta selección.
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
		return files, true // sin cola: se trabaja con lo recibido
	}

	h, _, errno := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16("Local\\ExtractLight-"+mode))))
	if h == 0 {
		return files, true
	}
	if errno == syscall.Errno(183) { // ERROR_ALREADY_EXISTS: ya hay un líder
		pCloseHandle.Call(h)
		return nil, false
	}

	// Somos el líder: esperar a que la cola deje de crecer.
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
	pCloseHandle.Call(h) // libera al siguiente lote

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
