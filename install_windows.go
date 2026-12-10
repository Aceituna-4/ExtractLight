//go:build windows

package main

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const installedMessage = "ExtractLight está instalado y listo para usarse desde el menú contextual de archivos comprimidos compatibles."

// La integración vive en el perfil del usuario (HKCU): no requiere administrador.
// Las rutas del menú (shellBase, menuKey y las entradas) están en modes.go.
const uninstKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ExtractLight`

var (
	advapi32          = syscall.NewLazyDLL("advapi32.dll")
	pRegCreateKeyExW  = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	pRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	pRegDeleteTreeW   = advapi32.NewProc("RegDeleteTreeW")
	pRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	pRegCloseKey      = advapi32.NewProc("RegCloseKey")
	pSHChangeNotifyFn = syscall.NewLazyDLL("shell32.dll").NewProc("SHChangeNotify")
	pSHGetFolderPathW = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetFolderPathW")
)

const (
	hkcu     = 0x80000001
	keyWrite = 0x20006
	keyRead  = 0x20019
	regSZ    = 1
	regDWORD = 4
)

// regSet escribe un valor de texto; name == "" escribe el valor predeterminado.
func regSet(path, name, value string) error {
	var h uintptr
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return fmt.Errorf("no se pudo crear HKCU\\%s (código %d)", path, r)
	}
	defer pRegCloseKey.Call(h)
	data, _ := syscall.UTF16FromString(value)
	var namePtr uintptr
	if name != "" {
		namePtr = uintptr(unsafe.Pointer(u16(name)))
	}
	r, _, _ = pRegSetValueExW.Call(h, namePtr, 0, regSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != 0 {
		return fmt.Errorf("no se pudo escribir HKCU\\%s (código %d)", path, r)
	}
	return nil
}

// regSetDWORD escribe un valor numérico (REG_DWORD).
func regSetDWORD(path, name string, value uint32) error {
	var h uintptr
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return fmt.Errorf("no se pudo crear HKCU\\%s (código %d)", path, r)
	}
	defer pRegCloseKey.Call(h)
	r, _, _ = pRegSetValueExW.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, regDWORD, uintptr(unsafe.Pointer(&value)), 4)
	if r != 0 {
		return fmt.Errorf("no se pudo escribir HKCU\\%s (código %d)", path, r)
	}
	return nil
}

func regDelete(path string) { pRegDeleteTreeW.Call(hkcu, uintptr(unsafe.Pointer(u16(path)))) }

func regExists(path string) bool {
	var h uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, keyRead, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return false
	}
	pRegCloseKey.Call(h)
	return true
}

// regGetString lee un REG_SZ para poder verificar también las rutas de icono
// que Explorer utilizará, no solo la existencia de las claves del menú.
func regGetString(path, name string) (string, error) {
	var h uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, keyRead, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return "", fmt.Errorf("no se pudo abrir HKCU\\%s (código %d)", path, r)
	}
	defer pRegCloseKey.Call(h)

	var namePtr uintptr
	if name != "" {
		namePtr = uintptr(unsafe.Pointer(u16(name)))
	}
	var kind, size uint32
	r, _, _ = pRegQueryValueExW.Call(h, namePtr, 0, uintptr(unsafe.Pointer(&kind)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return "", fmt.Errorf("no se pudo leer HKCU\\%s\\%s (código %d)", path, name, r)
	}
	if kind != regSZ {
		return "", fmt.Errorf("HKCU\\%s\\%s no es REG_SZ", path, name)
	}
	units := make([]uint16, (size+1)/2)
	if len(units) == 0 {
		return "", nil
	}
	readSize := size
	r, _, _ = pRegQueryValueExW.Call(h, namePtr, 0, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&units[0])), uintptr(unsafe.Pointer(&readSize)))
	if r != 0 {
		return "", fmt.Errorf("no se pudo leer el valor HKCU\\%s\\%s (código %d)", path, name, r)
	}
	return syscall.UTF16ToString(units), nil
}

// regGetDWORD lee un valor numérico; se usa para seguir la preferencia de tema.
func regGetDWORD(path, name string) (uint32, bool) {
	var h uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, keyRead, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return 0, false
	}
	defer pRegCloseKey.Call(h)
	var kind, size, value uint32
	size = 4
	r, _, _ = pRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(u16(name))), 0,
		uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&value)), uintptr(unsafe.Pointer(&size)))
	if r != 0 || kind != regDWORD {
		return 0, false
	}
	return value, true
}

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return filepath.Join(base, "Programs", "ExtractLight")
}

func installedExe() string { return filepath.Join(installDir(), "ExtractLight.exe") }

// desktopDir pregunta la carpeta de escritorio real: %USERPROFILE%\Desktop deja
// de ser correcto cuando OneDrive redirige las carpetas conocidas.
func desktopDir() string {
	buf := make([]uint16, 260)
	r, _, _ := pSHGetFolderPathW.Call(0, 0x0010, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return syscall.UTF16ToString(buf)
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "Desktop")
}

// desktopLink apunta al escritorio que ve el usuario, no a una ruta fija.
func desktopLink() string { return filepath.Join(desktopDir(), "ExtractLight.lnk") }

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

func refreshShell() { pSHChangeNotifyFn.Call(0x08000000, 0, 0, 0) } // SHCNE_ASSOCCHANGED

// psLiteral codifica un literal como cadena PowerShell sin interpolación.
func psLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// createShortcut usa el componente estándar de Windows Script Host para crear .lnk.
// El script se pasa codificado en UTF-16LE, por lo que las rutas con espacios o tildes
// no se interpretan como parte de comandos.
func createShortcut(link, target, description string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	script := "$ErrorActionPreference='Stop';" +
		"$w=New-Object -ComObject WScript.Shell;" +
		"$s=$w.CreateShortcut(" + psLiteral(link) + ");" +
		"$s.TargetPath=" + psLiteral(target) + ";" +
		"$s.WorkingDirectory=" + psLiteral(filepath.Dir(target)) + ";" +
		"$s.Description=" + psLiteral(description) + ";" +
		"$s.IconLocation=" + psLiteral(target+",0") + ";" +
		"$s.Save()"
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[i*2:], u)
	}
	encoded := base64.StdEncoding.EncodeToString(buf)
	cmd := hidden(exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("no se pudo crear el acceso directo %s: %v %s", filepath.Base(link), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyExecutable(src, dst string, report func(int, string)) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el instalador: %w", err)
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".installing"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("no se pudo preparar la carpeta de instalación: %w", err)
	}
	buf := make([]byte, 256*1024)
	var copied int64
	for {
		n, readErr := in.Read(buf)
		if n > 0 {
			written, writeErr := out.Write(buf[:n])
			copied += int64(written)
			if writeErr != nil {
				out.Close()
				os.Remove(tmp)
				return writeErr
			}
			if written != n {
				out.Close()
				os.Remove(tmp)
				return io.ErrShortWrite
			}
			pct := 10
			if st.Size() > 0 {
				pct += int(copied * 60 / st.Size())
			}
			if report != nil {
				report(pct, "Copiando archivos de ExtractLight...")
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			os.Remove(tmp)
			return readErr
		}
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	// En Windows no se puede sustituir un EXE que siga abierto. Se informa del
	// error real en vez de mostrar una instalación completada que no se hizo.
	if _, err := os.Stat(dst); err == nil {
		backup := dst + ".previous"
		_ = os.Remove(backup)
		if err := os.Rename(dst, backup); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("cierra ExtractLight antes de actualizarlo y vuelve a intentarlo: %w", err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Rename(backup, dst)
			os.Remove(tmp)
			return err
		}
		_ = os.Remove(backup)
	} else if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// removeMenuKeys elimina el menú actual y los restos de versiones anteriores.
func removeMenuKeys() {
	for _, ext := range archiveExtensions {
		for _, p := range menuLegacyPaths(ext) {
			regDelete(p)
		}
	}
}

func removeOldVersion() {
	removeMenuKeys()
	regDelete(`Software\Microsoft\Windows\CurrentVersion\Uninstall\ExtraeloFacil`)
	_ = os.RemoveAll(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "ExtraeloFacil"))
}

// registerShellMenu registra un único elemento "ExtractLight" por extensión con
// sus seis acciones en un submenú (subclaves shell anidadas). Todo lo que se escribe
// sale de menuRegistryValues, la misma lista que usa la verificación.
func registerShellMenu() error {
	exe := installedExe()
	for _, ext := range archiveExtensions {
		for _, p := range menuLegacyPaths(ext) {
			regDelete(p) // sin claves duplicadas ni antiguas
		}
		for _, v := range menuRegistryValues(ext, exe) {
			var err error
			if v.dword {
				n, _ := strconv.ParseUint(v.value, 10, 32)
				err = regSetDWORD(v.path, v.name, uint32(n))
			} else {
				err = regSet(v.path, v.name, v.value)
			}
			if err != nil {
				return err
			}
		}
		if err := verifyShellMenu(ext, exe); err != nil {
			return err
		}
	}
	refreshShell()
	return nil
}

// verifyShellMenu comprueba que existen las seis acciones registradas.
func verifyShellMenu(ext, exe string) error {
	wantIcon := exe + ",0"
	rootIcon, err := regGetString(menuRoot(ext), "Icon")
	if err != nil || rootIcon != wantIcon {
		return fmt.Errorf("el icono principal de ExtractLight no quedó registrado correctamente para %s", ext)
	}
	for _, it := range menuItems {
		verb := menuRoot(ext) + `\shell\` + it.key
		if !regExists(menuCommandPath(ext, it)) {
			return fmt.Errorf("no se registró la acción «%s» de ExtractLight para %s", it.label, ext)
		}
		icon, err := regGetString(verb, "Icon")
		if err != nil || icon != wantIcon {
			return fmt.Errorf("el icono de la acción «%s» no quedó registrado correctamente para %s", it.label, ext)
		}
	}
	return nil
}

func installWithProgress(createDesktopShortcut bool, report func(int, string)) error {
	update := func(p int, s string) {
		if report != nil {
			report(p, s)
		}
	}
	update(3, "Preparando la instalación...")
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !embeddedAppIconAvailable() {
		return fmt.Errorf("el ejecutable no contiene el icono de ExtractLight. Vuelve a compilar con build_windows.bat para generar los recursos de Windows")
	}
	if err := os.MkdirAll(installDir(), 0o755); err != nil {
		return fmt.Errorf("no se pudo crear la carpeta de instalación: %w", err)
	}
	update(8, "Preparando la carpeta de ExtractLight...")
	if !strings.EqualFold(filepath.Clean(self), filepath.Clean(installedExe())) {
		if err := copyExecutable(self, installedExe(), report); err != nil {
			return err
		}
	}
	removeOldVersion()
	if createDesktopShortcut {
		update(82, "Creando el acceso directo del escritorio...")
		if err := createShortcut(desktopLink(), installedExe(), "ExtractLight"); err != nil {
			return err
		}
	}
	update(88, "Integrando ExtractLight en el menú contextual...")
	if err := registerShellMenu(); err != nil {
		return err
	}
	update(95, "Registrando ExtractLight en Aplicaciones instaladas...")
	quoted := `"` + installedExe() + `"`
	metadata := []struct{ name, value string }{
		{"DisplayName", appName},
		{"DisplayIcon", quoted + ",0"},
		{"DisplayVersion", appVersion},
		{"Publisher", appName},
		{"InstallLocation", installDir()},
		{"UninstallString", quoted + " desinstalar"},
		{"NoModify", "1"},
		{"NoRepair", "1"},
	}
	for _, item := range metadata {
		if err := regSet(uninstKey, item.name, item.value); err != nil {
			return err
		}
	}
	if _, err := os.Stat(installedExe()); err != nil {
		return fmt.Errorf("el ejecutable no aparece en la carpeta de instalación: %w", err)
	}
	for _, ext := range archiveExtensions {
		if err := verifyShellMenu(ext, installedExe()); err != nil {
			return fmt.Errorf("verificación final: %w", err)
		}
	}
	update(100, "Instalación completada.")
	return nil
}

func install() error { return installWithProgress(false, nil) }

func uninstall() error {
	removeMenuKeys()
	regDelete(uninstKey)
	if m := acceptedMarker(); m != "" {
		_ = os.RemoveAll(filepath.Dir(m))
	}
	refreshShell()
	_ = os.Remove(desktopLink())
	cmd := exec.Command("cmd", "/c", "ping 127.0.0.1 -n 4 >nul & rmdir /s /q \""+installDir()+"\"")
	return hidden(cmd).Start()
}

func installOrUninstallInteractive() {
	self, _ := os.Executable()
	if strings.EqualFold(filepath.Clean(self), filepath.Clean(installedExe())) {
		showInstalledHome()
		return
	}
	showInstallerWizard()
}
