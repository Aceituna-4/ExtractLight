//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	ofnHideReadOnly  = 0x00000004
	ofnNoChangeDir   = 0x00000008
	ofnPathMustExist = 0x00000800
	ofnFileMustExist = 0x00001000
	ofnExplorer      = 0x00080000
)

var (
	comdlg32          = syscall.NewLazyDLL("comdlg32.dll")
	pGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
)

// openFileNameW mirrors the Windows OPENFILENAMEW structure.
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// utf16Filter builds the double-null terminated file dialog filter list.
func utf16Filter(parts ...string) []uint16 {
	var out []uint16
	for _, part := range parts {
		out = append(out, utf16.Encode([]rune(part))...)
		out = append(out, 0)
	}
	return append(out, 0)
}

func chooseArchiveFile(initialDir string) (string, bool) {
	titlePtr := u16(tr("convert.choose_source_title"))
	dirPtr := u16(initialDir)
	filter := utf16Filter(
		tr("convert.filter.archives")+" (*.rar;*.zip;*.7z;*.tar;*.gz;*.tgz;*.bz2;*.xz;*.zst)",
		"*.rar;*.zip;*.7z;*.tar;*.gz;*.tgz;*.tbz2;*.txz;*.bz2;*.xz;*.zst",
		tr("convert.filter.all")+" (*.*)",
		"*.*",
	)
	buf := make([]uint16, 4096)
	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   titlePtr,
		flags:        ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnHideReadOnly,
	}
	if initialDir != "" {
		ofn.lpstrInitialDir = dirPtr
	}
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(dirPtr)
	runtime.KeepAlive(filter)
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// saveArchiveFile asks for a save location. initialDir sets the starting
// folder and defaultName is prefilled in the file name box.
func saveArchiveFile(title, initialDir, defaultName string, filterParts []string, defExt string) (string, bool) {
	filter := utf16Filter(filterParts...)
	titlePtr := u16(title)
	dirPtr := u16(initialDir)
	defExtPtr := u16(defExt)
	buf := make([]uint16, 4096)
	name := utf16.Encode([]rune(defaultName))
	if len(name) >= len(buf) {
		return "", false
	}
	copy(buf, name)
	ofn := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFilter:     &filter[0],
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: dirPtr,
		lpstrTitle:      titlePtr,
		lpstrDefExt:     defExtPtr,
		flags:           ofnExplorer | ofnPathMustExist | ofnNoChangeDir | ofnHideReadOnly,
	}
	r, _, _ := pGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(dirPtr)
	runtime.KeepAlive(defExtPtr)
	runtime.KeepAlive(filter)
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func hasConvertExt(name string, format ConvertFormat) bool {
	lower := strings.ToLower(name)
	if format == ConvertTGZ {
		return strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
	}
	return strings.HasSuffix(lower, format.Ext())
}

func convertDefExt(format ConvertFormat) string {
	if format == ConvertTGZ {
		return "gz"
	}
	return strings.TrimPrefix(format.Ext(), ".")
}

func chooseConvertOutput(src string, format ConvertFormat) (string, bool) {
	dir := filepath.Dir(src)
	defaultName := archiveStem(filepath.Base(src)) + format.Ext()
	filter := []string{format.Label(), "*" + format.Ext()}
	dest, ok := saveArchiveFile(tr("convert.save_title"), dir, defaultName, filter, convertDefExt(format))
	if !ok || dest == "" {
		return "", false
	}
	if !hasConvertExt(dest, format) {
		dest += format.Ext()
	}
	return dest, true
}

func chooseConvertFormat(src string) (ConvertFormat, bool) {
	var chosen ConvertFormat
	picked := false
	buttons := make([]brandButton, 0, len(convertFormats)+1)
	for i, f := range convertFormats {
		buttons = append(buttons, brandButton{id: 20 + i, label: f.Label()})
	}
	buttons = append(buttons, brandButton{id: idCancel, label: tr("button.cancel")})
	showBrandDialog(brandDialogSpec{
		title:   tr("convert.title"),
		heading: tr("convert.format.heading"),
		body:    tr("convert.format.body", filepath.Base(src)),
		buttons: buttons,
		columns: 2,
		width:   560,
		height:  340,
		onClick: func(id int) bool {
			if i := id - 20; i >= 0 && i < len(convertFormats) {
				chosen, picked = convertFormats[i], true
			}
			return true
		},
	})
	return chosen, picked
}

// showConverter is the in-app converter section. It returns when the user
// closes it from the first dialog.
func showConverter() {
	initialDir := ""
	for {
		choose := false
		showBrandDialog(brandDialogSpec{
			title:   tr("convert.title"),
			heading: tr("convert.heading"),
			body:    tr("convert.body"),
			hint:    tr("convert.hint"),
			buttons: []brandButton{
				{id: 20, label: tr("convert.choose_source")},
				{id: idCancel, label: tr("button.cancel")},
			},
			width:  640,
			height: 252,
			onClick: func(id int) bool {
				if id == 20 {
					choose = true
				}
				return true
			},
		})
		if !choose {
			return
		}
		src, ok := chooseArchiveFile(initialDir)
		if !ok || src == "" {
			continue
		}
		initialDir = filepath.Dir(src)
		src = resolveSourceFile(src)
		format, ok := chooseConvertFormat(src)
		if !ok {
			continue
		}
		dest, ok := chooseConvertOutput(src, format)
		if !ok || dest == "" {
			continue
		}
		if absSrc, err := filepath.Abs(src); err == nil {
			if absDst, err := filepath.Abs(dest); err == nil && samePath(absSrc, absDst) {
				showError(appName, tr("err.convert_same"))
				continue
			}
		}
		overwrite := false
		if _, err := os.Stat(dest); err == nil {
			if !askYesNo(appName, tr("convert.confirm_replace", filepath.Base(dest))) {
				continue
			}
			overwrite = true
		} else if !os.IsNotExist(err) {
			showError(appName, err.Error())
			continue
		}
		pass, ok := requestSourcePassword(src)
		if !ok {
			continue
		}
		convertAndReport(src, dest, format, pass, overwrite)
	}
}
