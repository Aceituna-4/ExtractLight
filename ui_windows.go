//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	uxtheme  = syscall.NewLazyDLL("uxtheme.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pPostMessageW       = user32.NewProc("PostMessageW")
	pSendMessageW       = user32.NewProc("SendMessageW")
	pSetWindowTextW     = user32.NewProc("SetWindowTextW")
	pGetWindowTextW     = user32.NewProc("GetWindowTextW")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pMessageBoxW        = user32.NewProc("MessageBoxW")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pLoadImageW         = user32.NewProc("LoadImageW")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pMoveWindow         = user32.NewProc("MoveWindow")
	pAdjustWindowRect   = user32.NewProc("AdjustWindowRect")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pSetFocus           = user32.NewProc("SetFocus")
	pIsDialogMessageW   = user32.NewProc("IsDialogMessageW")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pFillRect           = user32.NewProc("FillRect")
	pDrawTextW          = user32.NewProc("DrawTextW")
	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkColor         = gdi32.NewProc("SetBkColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pSHBrowseForFolderW = shell32.NewProc("SHBrowseForFolderW")
	pShellExecuteW      = shell32.NewProc("ShellExecuteW")
	pSHGetPathFromIDW   = shell32.NewProc("SHGetPathFromIDListW")
	pOleInitialize      = ole32.NewProc("OleInitialize")
	pCoTaskMemFree      = ole32.NewProc("CoTaskMemFree")
	pSetWindowTheme     = uxtheme.NewProc("SetWindowTheme")
	pGetProcAddress     = kernel32.NewProc("GetProcAddress")
	pDwmSetWindowAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
	pSetDpiAwareness    = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
)

const (
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmCtlColorStatic = 0x0138
	wmCtlColorEdit   = 0x0133
	wmPaint          = 0x000F
	wmSetIcon        = 0x0080
	wmApp            = 0x8000
	wmSetFont        = 0x0030
	wmEraseBkgnd     = 0x0014

	wsExTopmost       = 0x00000008
	wsExControlParent = 0x00010000
	swpNoSize         = 0x0001
	swpNoMove         = 0x0002
	swpNoZOrder       = 0x0004
	swpNoActivate     = 0x0010
	swpFrameChanged   = 0x0020
	wsOverlapped      = 0x00000000
	wsCaption         = 0x00C00000
	wsSysMenu         = 0x00080000
	wsVisible         = 0x10000000
	wsChild           = 0x40000000
	wsTabStop         = 0x00010000
	wsClipChildren    = 0x02000000
	bsPushButton      = 0x00000000
	bsDefaultButton   = 0x00000001
	bsAutoCheckBox    = 0x00000003
	ssLeft            = 0x00000000
	ssRight           = 0x00000002
	ssEndEllipsis     = 0x00004000
	swHide            = 0
	swShow            = 5

	// idCancel is the identifier IsDialogMessage uses for Esc.
	idCancel = 2

	imageIcon = 1
	lrShared  = 0x00008000

	dtLeft       = 0x0000
	dtVCenter    = 0x0004
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0200

	dwmUseImmersiveDark = 20
)

// ---- Theme ---------------------------------------------------------------

type uiTheme struct {
	dark                                       bool
	canvas, divider, text, soft, muted, accent uintptr
	accentSoft, warning, track                 uintptr
}

func rgb(r, g, b uint32) uintptr { return uintptr(r | (g << 8) | (b << 16)) }

var lightTheme = uiTheme{
	canvas:     rgb(0xF3, 0xF3, 0xF3),
	divider:    rgb(0xE0, 0xE0, 0xE0),
	text:       rgb(0x1A, 0x1A, 0x1A),
	soft:       rgb(0x4F, 0x4F, 0x4F),
	muted:      rgb(0x6D, 0x6D, 0x6D),
	accent:     rgb(0x25, 0x71, 0x4A),
	accentSoft: rgb(0x9C, 0xCF, 0xB2),
	warning:    rgb(0x9A, 0x51, 0x07),
	track:      rgb(0xDD, 0xDD, 0xDD),
}

var darkTheme = uiTheme{
	dark:       true,
	canvas:     rgb(0x20, 0x20, 0x20),
	divider:    rgb(0x36, 0x36, 0x36),
	text:       rgb(0xF2, 0xF2, 0xF2),
	soft:       rgb(0xC2, 0xC2, 0xC2),
	muted:      rgb(0x9A, 0x9A, 0x9A),
	accent:     rgb(0x9B, 0xE0, 0x7A),
	accentSoft: rgb(0x5A, 0x8A, 0x63),
	warning:    rgb(0xF0, 0xB2, 0x6B),
	track:      rgb(0x3A, 0x3A, 0x3A),
}

// currentTheme follows the Windows app preference: a native utility should not
// impose its own light or dark mode.
func currentTheme() uiTheme {
	light := true
	if v, ok := regGetDWORD(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme"); ok {
		light = v != 0
	}
	if light {
		return lightTheme
	}
	return darkTheme
}

// ---- DPI -----------------------------------------------------------------

var (
	uiOnce  sync.Once
	uiScale = 1.0
)

// ensureUI declares DPI awareness before creating the first window; without it
// Windows scales the result and the interface looks blurry.
//
// System DPI (not per monitor) is declared on purpose: all measurements are
// computed once with the system DPI, so on a monitor with a different scale
// Windows scales the whole window instead of leaving the controls small.
func ensureUI() {
	uiOnce.Do(func() {
		pSetDpiAwareness.Call(^uintptr(1)) // SYSTEM_AWARE
		dpi, _, _ := pGetDpiForSystem.Call()
		if dpi == 0 {
			dpi = 96
		}
		uiScale = float64(dpi) / 96
	})
}

func px(v int) int { return int(math.Round(float64(v) * uiScale)) }

// prepareUI is called at startup, before any window exists: the folder dialog
// must also be created with DPI awareness already set.
func prepareUI() { ensureUI() }

// outerSize turns the desired client area into the outer window size,
// counting the border and title bar.
func outerSize(w, h int, style uintptr) (int, int) {
	r := winRect{0, 0, int32(px(w)), int32(px(h))}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	return int(r.right - r.left), int(r.bottom - r.top)
}

// ---- Base types ----------------------------------------------------------

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winPoint struct{ x, y int32 }
type winRect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc       uintptr
	erase     int32
	rcPaint   winRect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func setText(h uintptr, s string) {
	if h != 0 {
		pSetWindowTextW.Call(h, uintptr(unsafe.Pointer(u16(s))))
	}
}

func child(class, text string, style uintptr, x, y, w, h int, parent, id, inst, font uintptr) uintptr {
	r, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		style, uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)), parent, id, inst, 0)
	if font != 0 && r != 0 {
		pSendMessageW.Call(r, wmSetFont, font, 1)
	}
	return r
}

func makeFont(pixelHeight, weight int) uintptr {
	font, _, _ := pCreateFontW.Call(
		uintptr(-pixelHeight), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))),
	)
	return font
}

func appIcon(inst uintptr) uintptr {
	h, _, _ := pLoadImageW.Call(inst, 1, imageIcon, 64, 64, lrShared)
	return h
}

func appIconSmall(inst uintptr) uintptr {
	h, _, _ := pLoadImageW.Call(inst, 1, imageIcon, 16, 16, lrShared)
	return h
}

func embeddedAppIconAvailable() bool {
	inst, _, _ := pGetModuleHandleW.Call(0)
	return inst != 0 && appIcon(inst) != 0 && appIconSmall(inst) != 0
}

// applyWindowTheme paints the title bar to match the content: without it, a
// dark window keeps a white bar and looks patched up. The frame does not
// redraw by itself: the non-client area must be recalculated.
func applyWindowTheme(hwnd uintptr, t uiTheme) {
	dark := uint32(1)
	if !t.dark {
		dark = 0
	}
	pDwmSetWindowAttr.Call(hwnd, dwmUseImmersiveDark, uintptr(unsafe.Pointer(&dark)), 4)
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	// Dark mode for common controls is an API with no public name;
	// without this call, a dark window keeps light buttons and checkboxes.
	setAppThemeMode(t.dark)
	if t.dark {
		allowDarkControl(hwnd)
	}
}

var uxOrdinals sync.Map

// uxthemeOrdinal resolves a uxtheme function exported by ordinal only.
func uxthemeOrdinal(ordinal uint16) uintptr {
	if v, ok := uxOrdinals.Load(ordinal); ok {
		return v.(uintptr)
	}
	dll, err := syscall.LoadLibrary("uxtheme.dll")
	if err != nil {
		return 0
	}
	addr, _, _ := pGetProcAddress.Call(uintptr(dll), uintptr(ordinal))
	uxOrdinals.Store(ordinal, addr)
	return addr
}

// setAppThemeMode(135 = SetPreferredAppMode) decides whether controls are drawn
// light or dark. 2 = ForceDark, 3 = ForceLight.
func setAppThemeMode(dark bool) {
	addr := uxthemeOrdinal(135)
	if addr == 0 {
		return
	}
	mode := uintptr(3)
	if dark {
		mode = 2
	}
	syscall.SyscallN(addr, mode)
}

// allowDarkControl(133 = AllowDarkModeForWindow) enables the dark theme for a
// specific window or control.
func allowDarkControl(h uintptr) {
	if h == 0 {
		return
	}
	if addr := uxthemeOrdinal(133); addr != 0 {
		syscall.SyscallN(addr, h, 1)
	}
}

// styleControls applies the dark theme to native controls (buttons, edit boxes,
// checkboxes) when needed.
func styleControls(t uiTheme, handles ...uintptr) {
	if !t.dark {
		return
	}
	for _, h := range handles {
		if h != 0 {
			allowDarkControl(h)
			pSetWindowTheme.Call(h, uintptr(unsafe.Pointer(u16("DarkMode_Explorer"))), 0)
		}
	}
}

// ---- Painting ------------------------------------------------------------

func fill(hdc uintptr, r winRect, color uintptr) {
	brush, _, _ := pCreateSolidBrush.Call(color)
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush)
	pDeleteObject.Call(brush)
}

// textIn draws one line inside a rectangle with alignment and ellipsis.
func textIn(hdc uintptr, x, y, w, h int, s string, flags uintptr) {
	units, err := syscall.UTF16FromString(s)
	if err != nil || len(units) == 0 {
		return
	}
	r := winRect{int32(x), int32(y), int32(x + w), int32(y + h)}
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&units[0])), ^uintptr(0),
		uintptr(unsafe.Pointer(&r)), flags|dtSingleLine|dtVCenter|dtNoPrefix)
}

// ---- Progress window -----------------------------------------------------

// formatDuration turns seconds into mm:ss or h:mm:ss.
func formatDuration(seconds float64) string {
	s := int(seconds + 0.5)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s%3600)/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// runWithProgress shows progress in its own window. The bar is a thin track:
// the filled part is what has been processed and, in destructive mode, the part
// in another shade is the space already returned to disk.
func runWithProgress(title string, destructive bool, work func(*Progress) error) error {
	ensureUI()
	theme := currentTheme()
	p := &Progress{Destructive: destructive}
	name := strings.TrimPrefix(title, appName+" - ")

	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	icon := appIcon(inst)
	smallIcon := appIconSmall(inst)
	brandFont := makeFont(px(13), 600)
	titleFont := makeFont(px(17), 600)
	bodyFont := makeFont(px(13), 400)
	smallFont := makeFont(px(12), 400)
	numberFont := makeFont(px(15), 600)
	buttonFont := makeFont(px(13), 600)
	bg, _, _ := pCreateSolidBrush.Call(theme.canvas)

	var hwnd, nameLabel, statusLabel, statsLabel, safetyLabel, percentLabel, cancelButton uintptr
	var barRect winRect
	fin := make(chan error, 1)

	// State for the speed and remaining time calculation.
	var rate, lastDone int64
	var lastSample time.Time

	layout := func() {
		var client winRect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
		cw, ch := int(client.right), int(client.bottom)
		left, right := px(24), cw-px(24)
		barRect = winRect{int32(left), int32(px(126)), int32(right), int32(px(126) + px(6))}
		pMoveWindow.Call(nameLabel, uintptr(left), uintptr(px(70)), uintptr(right-left), uintptr(px(24)), 1)
		pMoveWindow.Call(statusLabel, uintptr(left), uintptr(px(98)), uintptr(right-left-px(72)), uintptr(px(20)), 1)
		pMoveWindow.Call(percentLabel, uintptr(right-px(70)), uintptr(px(96)), uintptr(px(70)), uintptr(px(22)), 1)
		pMoveWindow.Call(statsLabel, uintptr(left), uintptr(px(142)), uintptr(right-left), uintptr(px(18)), 1)
		pMoveWindow.Call(safetyLabel, uintptr(left), uintptr(px(168)), uintptr(right-left), uintptr(px(18)), 1)
		pMoveWindow.Call(cancelButton, uintptr(right-px(104)), uintptr(ch-px(20)-px(30)), uintptr(px(104)), uintptr(px(30)), 1)
	}

	proc := syscall.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
			if hdc == 0 {
				return 0
			}
			var client winRect
			pGetClientRect.Call(h, uintptr(unsafe.Pointer(&client)))
			fill(hdc, client, theme.canvas)
			fill(hdc, winRect{0, int32(px(56)), client.right, int32(px(56) + 1)}, theme.divider)

			pSetBkMode.Call(hdc, 1) // TRANSPARENT
			pSetTextColor.Call(hdc, theme.text)
			pSelectObject.Call(hdc, brandFont)
			textIn(hdc, px(24), px(16), px(240), px(24), appName, dtLeft)

			// Bar: track, processed part and, on top, what has been returned to disk.
			fill(hdc, barRect, theme.track)
			width := float64(barRect.right - barRect.left)
			total := p.Total.Load()
			if total > 0 {
				done := clamp01f(float64(p.Done.Load()) / float64(total))
				if done > 0 {
					fill(hdc, winRect{barRect.left, barRect.top, barRect.left + int32(width*done+0.5), barRect.bottom}, theme.accent)
				}
				if destructive {
					freed := clamp01f(float64(p.Freed.Load()) / float64(total))
					if freed > done {
						freed = done
					}
					if freed > 0 {
						fill(hdc, winRect{barRect.left, barRect.top, barRect.left + int32(width*freed+0.5), barRect.bottom}, theme.accentSoft)
					}
				}
			} else if !p.Cancel.Load() {
				// The total is not known yet: a short band moves along the track.
				seg := width * 0.22
				phase := float64(time.Now().UnixMilli()%1500) / 1500
				x := phase*(width+seg) - seg
				fill(hdc, winRect{barRect.left + int32(x), barRect.top, barRect.left + int32(x+seg), barRect.bottom}, theme.accentSoft)
			}
			pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
			return 0

		case wmTimer:
			total := p.Total.Load()
			done := p.Done.Load()
			percent := 0.0
			if total > 0 {
				percent = clamp01f(float64(done)/float64(total)) * 100
			}

			now := time.Now()
			switch {
			case lastSample.IsZero():
				lastSample, lastDone = now, done
			case now.Sub(lastSample) >= 400*time.Millisecond:
				if inst := float64(done-lastDone) / now.Sub(lastSample).Seconds(); inst > 0 {
					if rate == 0 {
						rate = int64(inst)
					} else {
						rate = int64(float64(rate)*0.7 + inst*0.3)
					}
				}
				lastSample, lastDone = now, done
			}

			setText(nameLabel, name)
			status := p.Status()
			if status == "" {
				status = "Preparing extraction…"
			}
			setText(statusLabel, status)
			if total > 0 {
				setText(percentLabel, fmt.Sprintf("%.0f%%", percent))
				stats := fmt.Sprintf("%s of %s", humanBytes(done), humanBytes(total))
				if rate > 0 && done < total {
					stats += fmt.Sprintf(" · %s/s · %s left", humanBytes(rate), formatDuration(float64(total-done)/float64(rate)))
				}
				if destructive && p.Freed.Load() > 0 {
					stats += fmt.Sprintf(" · %s freed", humanBytes(p.Freed.Load()))
				}
				setText(statsLabel, stats)
			} else {
				setText(percentLabel, "")
				setText(statsLabel, "")
			}
			if destructive {
				setText(safetyLabel, "The original's space is freed while extracting, if the format and disk allow it.")
			} else {
				setText(safetyLabel, "")
			}
			pInvalidateRect.Call(h, uintptr(unsafe.Pointer(&barRect)), 0)
			return 0

		case wmCommand:
			if wp&0xFFFF == idCancel {
				p.Cancel.Store(true)
				setText(statusLabel, "Cancelling…")
				setText(statsLabel, "It will stop at the next safe point.")
				setText(safetyLabel, "")
			}
			return 0

		case wmClose:
			p.Cancel.Store(true)
			setText(statusLabel, "Cancelling…")
			setText(statsLabel, "It will stop at the next safe point.")
			setText(safetyLabel, "")
			return 0

		case wmCtlColorStatic:
			pSetBkMode.Call(wp, 1)
			switch lp {
			case nameLabel:
				pSetTextColor.Call(wp, theme.text)
			case percentLabel:
				pSetTextColor.Call(wp, theme.accent)
			case statusLabel:
				pSetTextColor.Call(wp, theme.soft)
			case safetyLabel:
				pSetTextColor.Call(wp, theme.warning)
			default:
				pSetTextColor.Call(wp, theme.muted)
			}
			return bg

		case wmEraseBkgnd:
			return 1

		case wmApp:
			pDestroyWindow.Call(h)
			return 0

		case wmDestroy:
			pPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
		return r
	})

	cls := u16("ExtractLightProgressWindow")
	wc := wndClassEx{
		lpfnWndProc:   proc,
		hInstance:     inst,
		hIcon:         icon,
		hIconSm:       smallIcon,
		hCursor:       cur,
		hbrBackground: bg,
		lpszClassName: cls,
		style:         0x0002, // CS_HREDRAW
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	const clientW, clientH = 560, 236
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsClipChildren)
	w, h := outerSize(clientW, clientH, style)
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	hwnd, _, _ = pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(title))),
		style, uintptr((int(sw)-w)/2), uintptr((int(sh)-h)/2), uintptr(w), uintptr(h), 0, 0, inst, 0)
	if hwnd == 0 {
		return work(p)
	}
	applyWindowTheme(hwnd, theme)
	pSendMessageW.Call(hwnd, wmSetIcon, 0, smallIcon)
	pSendMessageW.Call(hwnd, wmSetIcon, 1, icon)

	nameLabel = child("STATIC", "", ssLeft|wsChild|wsVisible, 24, 70, 200, 24, hwnd, 0, inst, titleFont)
	statusLabel = child("STATIC", "Preparing extraction…", ssLeft|wsChild|wsVisible, 24, 98, 200, 20, hwnd, 0, inst, bodyFont)
	percentLabel = child("STATIC", "", ssRight|wsChild|wsVisible, 400, 96, 70, 22, hwnd, 0, inst, numberFont)
	statsLabel = child("STATIC", "", ssLeft|wsChild|wsVisible, 24, 142, 200, 18, hwnd, 0, inst, smallFont)
	safetyLabel = child("STATIC", "", ssLeft|wsChild|wsVisible, 24, 168, 200, 18, hwnd, 0, inst, smallFont)
	cancelButton = child("BUTTON", "Cancel", wsChild|wsTabStop|wsVisible|bsPushButton,
		400, 180, 104, 30, hwnd, idCancel, inst, buttonFont)
	styleControls(theme, cancelButton)

	layout()
	pShowWindow.Call(hwnd, 1)
	pSetTimer.Call(hwnd, 1, 200, 0)

	go func() {
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			err = work(p)
		}()
		fin <- err
		time.Sleep(220 * time.Millisecond) // so that 100% can be seen
		pPostMessageW.Call(hwnd, wmApp, 0, 0)
	}()

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pKillTimer.Call(hwnd, 1)
	pDeleteObject.Call(brandFont)
	pDeleteObject.Call(titleFont)
	pDeleteObject.Call(bodyFont)
	pDeleteObject.Call(smallFont)
	pDeleteObject.Call(numberFont)
	pDeleteObject.Call(buttonFont)
	pDeleteObject.Call(bg)
	return <-fin
}

func clamp01f(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ---- Branded dialogs -----------------------------------------------------

type brandButton struct {
	id    int
	label string
}

type brandDialogSpec struct {
	title   string
	heading string
	body    string
	hint    string
	buttons []brandButton
	width   int
	height  int
	onClick func(int) bool // true closes the window
}

// showBrandDialog is the shared dialog for information and the main screen.
func showBrandDialog(spec brandDialogSpec) {
	ensureUI()
	theme := currentTheme()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	icon := appIcon(inst)
	smallIcon := appIconSmall(inst)
	bg, _, _ := pCreateSolidBrush.Call(theme.canvas)
	titleFont := makeFont(px(20), 600)
	bodyFont := makeFont(px(13), 400)
	hintFont := makeFont(px(12), 400)
	buttonFont := makeFont(px(13), 600)

	var headingHwnd uintptr
	proc := syscall.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				var client winRect
				pGetClientRect.Call(h, uintptr(unsafe.Pointer(&client)))
				fill(hdc, client, theme.canvas)
				pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
			}
			return 0
		case wmCommand:
			id := int(wp & 0xFFFF)
			if id == idCancel {
				pDestroyWindow.Call(h)
				return 0
			}
			if spec.onClick != nil {
				if spec.onClick(id) {
					pDestroyWindow.Call(h)
				}
				return 0
			}
			for _, b := range spec.buttons {
				if b.id == id {
					pDestroyWindow.Call(h)
					return 0
				}
			}
			return 0
		case wmClose:
			pDestroyWindow.Call(h)
			return 0
		case wmCtlColorStatic:
			pSetBkMode.Call(wp, 1)
			if lp == headingHwnd {
				pSetTextColor.Call(wp, theme.text)
			} else {
				pSetTextColor.Call(wp, theme.soft)
			}
			return bg
		case wmDestroy:
			pPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
		return r
	})

	w, h := spec.width, spec.height
	if w == 0 {
		w = 560
	}
	if h == 0 {
		h = 260
	}
	className := fmt.Sprintf("ExtractLightDialog%v", brandClassCounter.Add(1))
	cls := u16(className)
	wc := wndClassEx{lpfnWndProc: proc, hInstance: inst, hIcon: icon, hIconSm: smallIcon, hCursor: cur, hbrBackground: bg, lpszClassName: cls}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu)
	ow, oh := outerSize(w, h, style)
	hwnd, _, _ := pCreateWindowExW.Call(wsExControlParent, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(spec.title))),
		style, uintptr((int(sw)-ow)/2), uintptr((int(sh)-oh)/2), uintptr(ow), uintptr(oh), 0, 0, inst, 0)
	if hwnd == 0 {
		pDeleteObject.Call(titleFont)
		pDeleteObject.Call(bodyFont)
		pDeleteObject.Call(hintFont)
		pDeleteObject.Call(buttonFont)
		pDeleteObject.Call(bg)
		return
	}
	applyWindowTheme(hwnd, theme)
	pSendMessageW.Call(hwnd, wmSetIcon, 0, smallIcon)
	pSendMessageW.Call(hwnd, wmSetIcon, 1, icon)

	headingHwnd = child("STATIC", spec.heading, ssLeft|wsChild|wsVisible, 28, 28, w-56, 30, hwnd, 0, inst, titleFont)
	child("STATIC", spec.body, ssLeft|wsChild|wsVisible, 30, 66, w-60, 56, hwnd, 0, inst, bodyFont)
	if spec.hint != "" {
		child("STATIC", spec.hint, ssLeft|wsChild|wsVisible, 30, 122, w-60, 20, hwnd, 0, inst, hintFont)
	}

	buttons := spec.buttons
	if len(buttons) == 0 {
		buttons = []brandButton{{id: 1, label: "Close"}}
	}
	buttonW, buttonH, gap := 112, 32, 8
	total := len(buttons)*buttonW + (len(buttons)-1)*gap
	x := w - 28 - total
	y := h - 24 - buttonH
	var handles []uintptr
	for i, b := range buttons {
		style := uintptr(wsChild | wsVisible | wsTabStop | bsPushButton)
		if i == len(buttons)-1 {
			style = uintptr(wsChild | wsVisible | wsTabStop | bsDefaultButton)
		}
		handles = append(handles, child("BUTTON", b.label, style, x+i*(buttonW+gap), y, buttonW, buttonH, hwnd, uintptr(b.id), inst, buttonFont))
	}
	styleControls(theme, handles...)
	pSetFocus.Call(handles[len(handles)-1])
	pShowWindow.Call(hwnd, 1)

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDeleteObject.Call(titleFont)
	pDeleteObject.Call(bodyFont)
	pDeleteObject.Call(hintFont)
	pDeleteObject.Call(buttonFont)
	pDeleteObject.Call(bg)
}

var brandClassCounter atomic.Uint64

// ---- Setup wizard --------------------------------------------------------

// installStep describes a row of the step list.
type installStep struct {
	glyph, label uintptr
	state        int
}

type installerProgress struct {
	mu     sync.Mutex
	states [installStepCount]int
	last   string
	err    string
	done   bool
}

const installStepCount = 4

func (p *installerProgress) report(step, state int, detail string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if step >= 0 && step < installStepCount {
		p.states[step] = state
	}
	if detail != "" {
		p.last = detail
	}
}

func (p *installerProgress) finish(err error) {
	p.mu.Lock()
	if err != nil {
		p.err = err.Error()
		for i := 0; i < installStepCount; i++ {
			if p.states[i] == stepActive {
				p.states[i] = stepFailed
			}
		}
	}
	p.done = true
	p.mu.Unlock()
}

func (p *installerProgress) snapshot() (states [installStepCount]int, detail, errText string, done bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.states, p.last, p.err, p.done
}

// reportInstall maps the installer's real percentage to the step list.
func (p *installerProgress) reportInstall(pct int, wantDesktop bool, detail string) {
	set := func(step, state int) { p.report(step, state, "") }
	switch {
	case pct >= 100:
		for i := 0; i < installStepCount; i++ {
			set(i, stepDone)
		}
		if !wantDesktop {
			set(1, stepSkipped)
		}
	case pct >= 95:
		for i := 0; i < 3; i++ {
			set(i, stepDone)
		}
		set(3, stepActive)
	case pct >= 88:
		set(0, stepDone)
		if wantDesktop {
			set(1, stepDone)
		} else {
			set(1, stepSkipped)
		}
		set(2, stepActive)
	case pct >= 82:
		set(0, stepDone)
		set(1, stepActive)
	default:
		set(0, stepActive)
	}
	p.report(-1, 0, detail)
}

// showInstallerWizard is the wizard shown when the installer is run.
// The steps reflect what has really been done, with no made-up bars.
func showInstallerWizard() {
	ensureUI()
	theme := currentTheme()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	icon := appIcon(inst)
	smallIcon := appIconSmall(inst)
	bg, _, _ := pCreateSolidBrush.Call(theme.canvas)
	titleFont := makeFont(px(20), 600)
	bodyFont := makeFont(px(13), 400)
	labelFont := makeFont(px(13), 400)
	smallFont := makeFont(px(12), 400)
	buttonFont := makeFont(px(13), 600)

	const (
		idInstall = 1
		idFinish  = 4
		idDesktop = 5
		idSupport = 6
		w, h      = 560, 380
	)

	var (
		heading, body, detail, checkbox           uintptr
		installButton, cancelButton, finishButton uintptr
		supportButton                             uintptr
		steps                                     [installStepCount]installStep
		state                                     int // 0 start, 1 installing, 2 done, 3 error
		wantDesktop                               bool
	)
	progress := &installerProgress{}

	stepLabels := [installStepCount]string{
		"Copy the application",
		"Create the shortcut",
		"Add to the context menu",
		"Register in Installed apps",
	}

	proc := syscall.NewCallback(func(hd, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				var client winRect
				pGetClientRect.Call(hd, uintptr(unsafe.Pointer(&client)))
				fill(hdc, client, theme.canvas)
				pEndPaint.Call(hd, uintptr(unsafe.Pointer(&ps)))
			}
			return 0

		case wmTimer:
			if state != 1 {
				return 0
			}
			states, text, errText, done := progress.snapshot()
			for i := range steps {
				switch states[i] {
				case stepActive:
					setText(steps[i].glyph, "•")
				case stepDone:
					setText(steps[i].glyph, "✓")
				case stepSkipped:
					setText(steps[i].glyph, "–")
				case stepFailed:
					setText(steps[i].glyph, "✗")
				default:
					setText(steps[i].glyph, "○")
				}
				steps[i].state = states[i]
				pInvalidateRect.Call(steps[i].glyph, 0, 1)
			}
			setText(detail, text)
			if done {
				pKillTimer.Call(hd, 1)
				pShowWindow.Call(checkbox, swHide)
				pShowWindow.Call(installButton, swHide)
				pShowWindow.Call(cancelButton, swHide)
				if errText != "" {
					state = 3
					setText(heading, "The installation did not complete")
					setText(body, errText)
					setText(detail, "Fix the problem and run the installer again.")
					setText(finishButton, "Close")
				} else {
					state = 2
					setText(heading, "Installation complete")
					setText(body, "ExtractLight is now in the context menu of your archives. It is free: your support helps me test and maintain it.")
					pShowWindow.Call(supportButton, swShow)
					setText(detail, "On Windows 11 it is under “Show more options”.")
					setText(finishButton, "Done")
				}
				pShowWindow.Call(finishButton, swShow)
				pSetFocus.Call(finishButton)
			}
			return 0

		case wmCommand:
			id := int(wp & 0xFFFF)
			switch {
			case id == idInstall && state == 0:
				state = 1
				checked, _, _ := pSendMessageW.Call(checkbox, 0x00F0, 0, 0) // BM_GETCHECK
				wantDesktop = checked == 1
				setText(heading, "Installing ExtractLight")
				setText(body, "Copying files and setting up Explorer. Do not close this window.")
				pShowWindow.Call(checkbox, swHide)
				pShowWindow.Call(installButton, swHide)
				pShowWindow.Call(cancelButton, swHide)
				pSetTimer.Call(hd, 1, 120, 0)
				go func() {
					err := installWithProgress(wantDesktop, func(pct int, d string) {
						progress.reportInstall(pct, wantDesktop, d)
					})
					progress.finish(err)
				}()
				return 0
			case id == idFinish && (state == 2 || state == 3):
				pDestroyWindow.Call(hd)
				return 0
			case id == idSupport && state == 2:
				openSupportPage()
				return 0
			case id == idCancel && state == 0:
				pDestroyWindow.Call(hd)
				return 0
			}
			return 0

		case wmClose:
			if state == 1 {
				setText(detail, "Installation in progress. Wait for it to finish.")
				return 0
			}
			pDestroyWindow.Call(hd)
			return 0

		case wmCtlColorStatic:
			pSetBkMode.Call(wp, 1)
			pSetTextColor.Call(wp, theme.soft)
			if lp == heading {
				pSetTextColor.Call(wp, theme.text)
			}
			if lp == body {
				pSetTextColor.Call(wp, theme.soft)
			}
			for i := range steps {
				if lp == steps[i].glyph {
					switch steps[i].state {
					case stepDone, stepActive:
						pSetTextColor.Call(wp, theme.accent)
					case stepFailed:
						pSetTextColor.Call(wp, theme.warning)
					default:
						pSetTextColor.Call(wp, theme.muted)
					}
				}
			}
			return bg

		case wmEraseBkgnd:
			return 1

		case wmDestroy:
			pPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(hd, msg, wp, lp)
		return r
	})

	className := fmt.Sprintf("ExtractLightInstaller%v", brandClassCounter.Add(1))
	cls := u16(className)
	wc := wndClassEx{lpfnWndProc: proc, hInstance: inst, hIcon: icon, hIconSm: smallIcon, hCursor: cur, hbrBackground: bg, lpszClassName: cls}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu)
	ow, oh := outerSize(w, h, style)
	hwnd, _, _ := pCreateWindowExW.Call(wsExControlParent, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("ExtractLight Setup"))),
		style, uintptr((int(sw)-ow)/2), uintptr((int(sh)-oh)/2), uintptr(ow), uintptr(oh), 0, 0, inst, 0)
	if hwnd == 0 {
		showError(appName, "Could not open the setup wizard.")
		return
	}
	applyWindowTheme(hwnd, theme)
	pSendMessageW.Call(hwnd, wmSetIcon, 0, smallIcon)
	pSendMessageW.Call(hwnd, wmSetIcon, 1, icon)

	heading = child("STATIC", "Install ExtractLight", ssLeft|wsChild|wsVisible, 24, 24, w-48, 30, hwnd, 0, inst, titleFont)
	body = child("STATIC", "Adds six actions to the context menu of archives. No administrator rights needed.", ssLeft|wsChild|wsVisible, 24, 60, w-48, 56, hwnd, 0, inst, bodyFont)
	for i := 0; i < installStepCount; i++ {
		y := 130 + i*26
		steps[i].glyph = child("STATIC", "○", ssLeft|wsChild|wsVisible, 24, y, 18, 20, hwnd, 0, inst, labelFont)
		steps[i].label = child("STATIC", stepLabels[i], ssLeft|wsChild|wsVisible, 46, y, w-70, 20, hwnd, 0, inst, labelFont)
		steps[i].state = stepPending
	}
	detail = child("STATIC", "It will be installed in "+installDir(), ssLeft|wsChild|wsVisible|ssEndEllipsis, 24, 246, w-48, 18, hwnd, 0, inst, smallFont)
	checkbox = child("BUTTON", "Create a desktop shortcut", wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 274, 360, 22, hwnd, idDesktop, inst, labelFont)
	installButton = child("BUTTON", "Install", wsChild|wsVisible|wsTabStop|bsDefaultButton, w-24-104-8-104, h-24-32, 104, 32, hwnd, idInstall, inst, buttonFont)
	cancelButton = child("BUTTON", "Cancel", wsChild|wsVisible|wsTabStop|bsPushButton, w-24-104, h-24-32, 104, 32, hwnd, idCancel, inst, buttonFont)
	finishButton = child("BUTTON", "Done", wsChild|wsTabStop|bsPushButton, w-24-104, h-24-32, 104, 32, hwnd, idFinish, inst, buttonFont)
	supportButton = child("BUTTON", "Support on Ko-fi", wsChild|wsTabStop|bsPushButton, 24, h-24-32, 136, 32, hwnd, idSupport, inst, buttonFont)
	styleControls(theme, checkbox, installButton, cancelButton, finishButton, supportButton)
	pSetFocus.Call(installButton)
	pShowWindow.Call(hwnd, 1)

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDeleteObject.Call(titleFont)
	pDeleteObject.Call(bodyFont)
	pDeleteObject.Call(labelFont)
	pDeleteObject.Call(smallFont)
	pDeleteObject.Call(buttonFont)
	pDeleteObject.Call(bg)
}

// ---- Password ------------------------------------------------------------

// askPassword asks for the password of an encrypted archive.
func askPassword(title, msg string) (string, bool) {
	ensureUI()
	theme := currentTheme()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	icon := appIcon(inst)
	smallIcon := appIconSmall(inst)
	bg, _, _ := pCreateSolidBrush.Call(theme.canvas)
	bodyFont := makeFont(px(13), 400)
	labelFont := makeFont(px(12), 400)
	buttonFont := makeFont(px(13), 600)
	editFont := makeFont(px(14), 400)

	const w, h = 480, 240
	var edit uintptr
	result := ""
	ok := false

	proc := syscall.NewCallback(func(hd, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(hd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				var client winRect
				pGetClientRect.Call(hd, uintptr(unsafe.Pointer(&client)))
				fill(hdc, client, theme.canvas)
				pEndPaint.Call(hd, uintptr(unsafe.Pointer(&ps)))
			}
			return 0
		case wmCommand:
			switch wp & 0xFFFF {
			case 1:
				buf := make([]uint16, 512)
				pGetWindowTextW.Call(edit, uintptr(unsafe.Pointer(&buf[0])), 512)
				result = syscall.UTF16ToString(buf)
				ok = true
				pDestroyWindow.Call(hd)
			case idCancel:
				pDestroyWindow.Call(hd)
			}
			return 0
		case wmCtlColorStatic:
			pSetBkMode.Call(wp, 1)
			pSetTextColor.Call(wp, theme.soft)
			return bg
		case wmCtlColorEdit:
			pSetBkMode.Call(wp, 1)
			pSetTextColor.Call(wp, theme.text)
			pSetBkColor.Call(wp, theme.canvas)
			return bg
		case wmClose:
			pDestroyWindow.Call(hd)
			return 0
		case wmEraseBkgnd:
			return 1
		case wmDestroy:
			pPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(hd, msg, wp, lp)
		return r
	})

	cls := u16(fmt.Sprintf("ExtractLightPassword%v", brandClassCounter.Add(1)))
	wc := wndClassEx{lpfnWndProc: proc, hInstance: inst, hIcon: icon, hIconSm: smallIcon, hCursor: cur, hbrBackground: bg, lpszClassName: cls}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	style := uintptr(wsOverlapped | wsCaption | wsSysMenu)
	ow, oh := outerSize(w, h, style)
	hwnd, _, _ := pCreateWindowExW.Call(wsExControlParent|wsExTopmost, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(title))),
		style, uintptr((int(sw)-ow)/2), uintptr((int(sh)-oh)/2), uintptr(ow), uintptr(oh), 0, 0, inst, 0)
	if hwnd == 0 {
		pDeleteObject.Call(bodyFont)
		pDeleteObject.Call(labelFont)
		pDeleteObject.Call(buttonFont)
		pDeleteObject.Call(editFont)
		pDeleteObject.Call(bg)
		return "", false
	}
	applyWindowTheme(hwnd, theme)
	pSendMessageW.Call(hwnd, wmSetIcon, 0, smallIcon)
	pSendMessageW.Call(hwnd, wmSetIcon, 1, icon)

	child("STATIC", msg, ssLeft|wsChild|wsVisible, 28, 24, w-56, 46, hwnd, 0, inst, bodyFont)
	child("STATIC", "Password", ssLeft|wsChild|wsVisible, 30, 80, 120, 18, hwnd, 0, inst, labelFont)
	edit = child("EDIT", "", wsChild|wsVisible|wsTabStop|0x0020|0x0080|0x0200, 30, 100, w-60, 30, hwnd, 3, inst, editFont)
	accept := child("BUTTON", "OK", wsChild|wsVisible|wsTabStop|bsDefaultButton, w-28-112-8-112, h-24-32, 112, 32, hwnd, 1, inst, buttonFont)
	cancel := child("BUTTON", "Cancel", wsChild|wsVisible|wsTabStop|bsPushButton, w-28-112, h-24-32, 112, 32, hwnd, idCancel, inst, buttonFont)
	styleControls(theme, edit, accept, cancel)
	pSetFocus.Call(edit)
	pShowWindow.Call(hwnd, 1)

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDeleteObject.Call(bodyFont)
	pDeleteObject.Call(labelFont)
	pDeleteObject.Call(buttonFont)
	pDeleteObject.Call(editFont)
	pDeleteObject.Call(bg)
	return result, ok
}

// ---- Messages ------------------------------------------------------------

func messageBox(title, msg string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(msg))), uintptr(unsafe.Pointer(u16(title))), flags)
	return int(r)
}

func showInfo(title, msg string)  { messageBox(title, msg, 0x40) }
func showError(title, msg string) { messageBox(title, msg, 0x10) }
func askYesNo(title, msg string) bool {
	return messageBox(title, msg, 0x24) == 6 // MB_YESNO | MB_ICONQUESTION
}
func confirmDestructive() bool {
	return messageBox(appName, "Destructive extraction frees the archive's space bit by bit while extracting, and it cannot be undone.\n\nIf you cancel it or something fails (password, full disk, damaged file, power cut), the original may become unusable. If all goes well, whatever is left of it is deleted.\n\nSome formats and disks do not allow freeing it in parts.\n\nDo you want to continue?", 0x34|0x100) == 6 // MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2
}

// pickFolder opens the Windows folder picker.
func pickFolder(title string) (string, bool) {
	pOleInitialize.Call(0)
	display := make([]uint16, 260)
	bi := struct {
		owner   uintptr
		root    uintptr
		display *uint16
		title   *uint16
		flags   uint32
		fn      uintptr
		lparam  uintptr
		image   int32
	}{display: &display[0], title: u16(title), flags: 0x1 | 0x10 | 0x40} // folders only, text box, new style
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 1024)
	r, _, _ := pSHGetPathFromIDW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// ---- Supporting the project -----------------------------------------------

// openSupportPage opens Ko-fi in the browser. Only called when the button is clicked.
func openSupportPage() {
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(supportURL))), 0, 0, swShow)
}

// ---- Installation screens -----------------------------------------------

func showInstallSuccess() {
	showBrandDialog(brandDialogSpec{
		title:   "ExtractLight Setup",
		heading: "ExtractLight has been installed",
		body:    "The context menu now has the six extraction actions and the app is registered in Installed apps.",
		hint:    "Right-click an archive → Show more options → ExtractLight",
		buttons: []brandButton{{id: 20, label: "Support on Ko-fi"}, {id: 1, label: "Close"}},
		width:   560,
		height:  264,
		onClick: func(id int) bool {
			if id == 20 {
				openSupportPage()
				return false
			}
			return true
		},
	})
}

func showUninstallSuccess() {
	showBrandDialog(brandDialogSpec{
		title:   "Uninstall ExtractLight",
		heading: "ExtractLight has been uninstalled",
		body:    "The context menu, the Installed apps entry and the application files have been removed.",
		buttons: []brandButton{{id: 1, label: "Close"}},
		width:   540,
		height:  224,
	})
}

func showInstalledHome() {
	showBrandDialog(brandDialogSpec{
		title:   appName,
		heading: "ExtractLight is already installed",
		body:    "The context menu is active. From here you can repair the integration or remove the app.",
		hint:    "Right-click an archive → Show more options → ExtractLight",
		buttons: []brandButton{
			{id: 20, label: "Support on Ko-fi"},
			{id: 10, label: "Repair"},
			{id: 11, label: "Uninstall"},
			{id: 12, label: "Close"},
		},
		width:  580,
		height: 252,
		onClick: func(id int) bool {
			switch id {
			case 20:
				openSupportPage()
				return false
			case 10:
				if err := install(); err != nil {
					showError(appName, "Could not repair the integration:\n"+err.Error())
				} else {
					showInstallSuccess()
				}
				return true
			case 11:
				if askYesNo(appName, "Do you want to uninstall ExtractLight and remove it from the context menu?") {
					if err := uninstall(); err != nil {
						showError(appName, "Could not uninstall:\n"+err.Error())
					} else {
						showUninstallSuccess()
					}
					return true
				}
				return false
			case 12:
				return true
			}
			return false
		},
	})
}

// ---- Installer step states -----------------------------------------------

const (
	stepPending = iota
	stepActive
	stepDone
	stepFailed
	stepSkipped
)
