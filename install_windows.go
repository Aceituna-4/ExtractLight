//go:build windows

package main

import (
	"encoding/base64"
	"encoding/binary"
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

// The integration lives in the user profile (HKCU), so it needs no admin
// rights. Menu paths (shellBase, menuKey and entries) are defined in modes.go.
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

// regSet writes a string value; name == "" writes the default value.
func regSet(path, name, value string) error {
	var h uintptr
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return errorf("err.reg_create", path, r)
	}
	defer pRegCloseKey.Call(h)
	data, _ := syscall.UTF16FromString(value)
	var namePtr uintptr
	if name != "" {
		namePtr = uintptr(unsafe.Pointer(u16(name)))
	}
	r, _, _ = pRegSetValueExW.Call(h, namePtr, 0, regSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != 0 {
		return errorf("err.reg_write", path, r)
	}
	return nil
}

// regSetDWORD writes a numeric value (REG_DWORD).
func regSetDWORD(path, name string, value uint32) error {
	var h uintptr
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return errorf("err.reg_create", path, r)
	}
	defer pRegCloseKey.Call(h)
	r, _, _ = pRegSetValueExW.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, regDWORD, uintptr(unsafe.Pointer(&value)), 4)
	if r != 0 {
		return errorf("err.reg_write", path, r)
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

// regGetString reads a REG_SZ so the icon paths Explorer will use can be
// verified, not just the existence of the menu keys.
func regGetString(path, name string) (string, error) {
	var h uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkcu, uintptr(unsafe.Pointer(u16(path))), 0, keyRead, uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return "", errorf("err.reg_open", path, r)
	}
	defer pRegCloseKey.Call(h)

	var namePtr uintptr
	if name != "" {
		namePtr = uintptr(unsafe.Pointer(u16(name)))
	}
	var kind, size uint32
	r, _, _ = pRegQueryValueExW.Call(h, namePtr, 0, uintptr(unsafe.Pointer(&kind)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return "", errorf("err.reg_read", path, name, r)
	}
	if kind != regSZ {
		return "", errorf("err.reg_type", path, name)
	}
	units := make([]uint16, (size+1)/2)
	if len(units) == 0 {
		return "", nil
	}
	readSize := size
	r, _, _ = pRegQueryValueExW.Call(h, namePtr, 0, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&units[0])), uintptr(unsafe.Pointer(&readSize)))
	if r != 0 {
		return "", errorf("err.reg_value", path, name, r)
	}
	return syscall.UTF16ToString(units), nil
}

// regGetDWORD reads a numeric value; it is used to follow the theme preference.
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

// desktopDir asks Windows for the real desktop folder: %USERPROFILE%\Desktop is
// wrong when OneDrive redirects the known folders.
func desktopDir() string {
	buf := make([]uint16, 260)
	r, _, _ := pSHGetFolderPathW.Call(0, 0x0010, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return syscall.UTF16ToString(buf)
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "Desktop")
}

// desktopLink points to the desktop the user actually sees, not to a fixed path.
func desktopLink() string { return filepath.Join(desktopDir(), "ExtractLight.lnk") }

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

func refreshShell() { pSHChangeNotifyFn.Call(0x08000000, 0, 0, 0) } // SHCNE_ASSOCCHANGED

// psLiteral encodes a literal as a PowerShell string without interpolation.
func psLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// createShortcut uses the standard Windows Script Host component to create a
// .lnk. The script is passed as UTF-16LE, so paths with spaces or accents are
// never interpreted as commands.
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
		return errorf("err.shortcut", filepath.Base(link), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyExecutable(src, dst string, report func(int, string)) error {
	in, err := os.Open(src)
	if err != nil {
		return errorf("err.open_self", err)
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
		return errorf("err.prepare_folder", err)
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
				report(pct, tr("install.copying"))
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
	// Windows cannot replace an EXE that is still running. Report the real
	// error instead of showing a completed installation that did not happen.
	if _, err := os.Stat(dst); err == nil {
		backup := dst + ".previous"
		_ = os.Remove(backup)
		if err := os.Rename(dst, backup); err != nil {
			os.Remove(tmp)
			return errorf("err.close_running", err)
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

// removeMenuKeys removes the current menu and leftover keys from older versions.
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

// registerShellMenu registers one "ExtractLight" item per extension with its
// six actions in a submenu (nested shell keys). Everything written comes from
// menuRegistryValues, the same list verification uses.
func registerShellMenu() error {
	exe := installedExe()
	for _, ext := range archiveExtensions {
		for _, p := range menuLegacyPaths(ext) {
			regDelete(p) // no duplicate or stale keys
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

// verifyShellMenu checks that the six registered actions exist.
func verifyShellMenu(ext, exe string) error {
	wantIcon := exe + ",0"
	rootIcon, err := regGetString(menuRoot(ext), "Icon")
	if err != nil || rootIcon != wantIcon {
		return errorf("err.root_icon", ext)
	}
	for _, it := range menuItems {
		verb := menuRoot(ext) + `\shell\` + it.key
		if !regExists(menuCommandPath(ext, it)) {
			return errorf("err.action_missing", tr(it.labelKey), ext)
		}
		icon, err := regGetString(verb, "Icon")
		if err != nil || icon != wantIcon {
			return errorf("err.action_icon", tr(it.labelKey), ext)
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
	update(3, tr("install.preparing"))
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !embeddedAppIconAvailable() {
		return errorf("err.no_icon")
	}
	if err := os.MkdirAll(installDir(), 0o755); err != nil {
		return errorf("err.mkdir", err)
	}
	update(8, tr("install.folder"))
	if !strings.EqualFold(filepath.Clean(self), filepath.Clean(installedExe())) {
		if err := copyExecutable(self, installedExe(), report); err != nil {
			return err
		}
	}
	removeOldVersion()
	// 1.6.0 renamed the warning marker. Rename an acceptance made by 1.5.x
	// during the upgrade, not on the next destructive extraction.
	acceptedMarker()
	if createDesktopShortcut {
		update(82, tr("install.shortcut"))
		if err := createShortcut(desktopLink(), installedExe(), "ExtractLight"); err != nil {
			return err
		}
	}
	update(88, tr("install.menu"))
	if err := registerShellMenu(); err != nil {
		return err
	}
	update(95, tr("install.register"))
	quoted := `"` + installedExe() + `"`
	metadata := []struct{ name, value string }{
		{"DisplayName", appName},
		{"DisplayIcon", quoted + ",0"},
		{"DisplayVersion", appVersion},
		{"Publisher", appName},
		{"InstallLocation", installDir()},
		{"UninstallString", quoted + " uninstall"},
		{"NoModify", "1"},
		{"NoRepair", "1"},
	}
	for _, item := range metadata {
		if err := regSet(uninstKey, item.name, item.value); err != nil {
			return err
		}
	}
	if _, err := os.Stat(installedExe()); err != nil {
		return errorf("err.exe_missing", err)
	}
	for _, ext := range archiveExtensions {
		if err := verifyShellMenu(ext, installedExe()); err != nil {
			return errorf("err.final_check", err)
		}
	}
	update(100, tr("install.done"))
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
