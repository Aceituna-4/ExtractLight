//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pEmptyClipboard   = user32.NewProc("EmptyClipboard")
	pSetClipboardData = user32.NewProc("SetClipboardData")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pMessageBeep      = user32.NewProc("MessageBeep")
)

const idPause = 3

type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	clsidTaskbarList = guid{0x56FDF344, 0xFD6D, 0x11D0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	iidITaskbarList3 = guid{0xEA1AFB91, 0x9E28, 0x4B86, [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xAE, 0xFD}}
)

// Taskbar progress states (TBPFLAG).
const (
	tbpfNone          = 0
	tbpfIndeterminate = 1
	tbpfNormal        = 2
	tbpfPaused        = 8
)

// taskbarProgress shows the progress on the taskbar button (ITaskbarList3).
// Every method is a no-op when COM is not available.
type taskbarProgress struct {
	obj  unsafe.Pointer
	hwnd uintptr
}

func newTaskbarProgress(hwnd uintptr) *taskbarProgress {
	pOleInitialize.Call(0)
	var obj unsafe.Pointer
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidTaskbarList)), 0, 1,
		uintptr(unsafe.Pointer(&iidITaskbarList3)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 || obj == nil {
		return &taskbarProgress{}
	}
	t := &taskbarProgress{obj: obj, hwnd: hwnd}
	if hr := t.call(3); int32(hr) < 0 { // HrInit
		t.release()
		return &taskbarProgress{}
	}
	return t
}

func (t *taskbarProgress) call(index uintptr, args ...uintptr) uintptr {
	if t.obj == nil {
		return 0
	}
	vtbl := *(*unsafe.Pointer)(t.obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, index*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{uintptr(t.obj)}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func (t *taskbarProgress) set(state int, done, total int64) {
	if t.obj == nil {
		return
	}
	t.call(10, t.hwnd, uintptr(state)) // SetProgressState
	if state == tbpfNormal || state == tbpfPaused {
		t.call(9, t.hwnd, uintptr(done), uintptr(total)) // SetProgressValue
	}
}

func (t *taskbarProgress) release() {
	if t.obj != nil {
		t.call(2) // Release
		t.obj = nil
	}
}

func copyToClipboard(text string) bool {
	u := utf16.Encode([]rune(text + "\x00"))
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return false
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	mem, _, _ := pGlobalAlloc.Call(0x0002, uintptr(len(u)*2)) // GMEM_MOVEABLE
	if mem == 0 {
		return false
	}
	ptr, _, _ := pGlobalLock.Call(mem)
	if ptr == 0 {
		return false
	}
	dst := unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&ptr))), len(u))
	copy(dst, u)
	pGlobalUnlock.Call(mem)
	r, _, _ := pSetClipboardData.Call(13, mem) // CF_UNICODETEXT
	return r != 0
}

func openFolder(dir string) {
	if dir == "" {
		return
	}
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(dir))), 0, 0, swShow)
}

func beepDone() { pMessageBeep.Call(0) }

// showResult is the final screen: outcome text plus optional "Open folder" and
// "Copy details" buttons.
func showResult(title, heading, body, openDir, details string) {
	buttons := []brandButton{}
	if openDir != "" {
		buttons = append(buttons, brandButton{id: 30, label: tr("button.open_folder")})
	}
	if details != "" {
		buttons = append(buttons, brandButton{id: 31, label: tr("button.copy_details")})
	}
	buttons = append(buttons, brandButton{id: 1, label: tr("button.close")})
	showBrandDialog(brandDialogSpec{
		title:   title,
		heading: heading,
		body:    body,
		buttons: buttons,
		width:   600,
		height:  320,
		onClick: func(id int) bool {
			switch id {
			case 30:
				openFolder(openDir)
				return false
			case 31:
				copyToClipboard(details)
				return false
			}
			return true
		},
	})
}

// askConflict asks what to do with a file that already exists. It runs on the
// extraction goroutine, so it owns its own message loop on a locked thread.
func askConflict(path string) (ConflictAction, bool, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	action, all, answered := ConflictKeepBoth, false, false
	showBrandDialog(brandDialogSpec{
		title:   tr("conflict.title"),
		heading: tr("conflict.heading"),
		body:    path,
		buttons: []brandButton{
			{id: 40, label: tr("conflict.keep")},
			{id: 41, label: tr("conflict.skip")},
			{id: 42, label: tr("conflict.overwrite")},
			{id: 43, label: tr("conflict.keep_all")},
			{id: 44, label: tr("conflict.skip_all")},
			{id: 45, label: tr("conflict.overwrite_all")},
		},
		columns: 3,
		width:   640,
		height:  300,
		onClick: func(id int) bool {
			switch id {
			case 40, 43:
				action = ConflictKeepBoth
			case 41, 44:
				action = ConflictSkip
			case 42, 45:
				action = ConflictOverwrite
			default:
				return false
			}
			all = id >= 43
			answered = true
			return true
		},
	})
	return action, all, answered
}

func onOff(b bool) string {
	if b {
		return tr("options.on")
	}
	return tr("options.off")
}

func conflictLabel(c ConflictAction) string {
	switch c {
	case ConflictKeepBoth:
		return tr("options.c_keep")
	case ConflictSkip:
		return tr("options.c_skip")
	case ConflictOverwrite:
		return tr("options.c_overwrite")
	}
	return tr("options.c_ask")
}

func nextConflict(c ConflictAction) ConflictAction {
	switch c {
	case ConflictAsk:
		return ConflictKeepBoth
	case ConflictKeepBoth:
		return ConflictSkip
	case ConflictSkip:
		return ConflictOverwrite
	}
	return ConflictAsk
}

// showOptions lets the few settings be toggled; the dialog reopens with the new
// labels after every change.
func showOptions() {
	for {
		o := loadOptions()
		changed := false
		showBrandDialog(brandDialogSpec{
			title:   tr("options.title"),
			heading: tr("options.heading"),
			body:    tr("options.body"),
			buttons: []brandButton{
				{id: 50, label: tr("options.open_folder", onOff(o.OpenFolder))},
				{id: 51, label: tr("options.sound", onOff(o.Sound))},
				{id: 52, label: tr("options.conflict", conflictLabel(o.Conflict))},
				{id: 1, label: tr("button.close")},
			},
			columns: 2,
			width:   640,
			height:  300,
			onClick: func(id int) bool {
				switch id {
				case 50:
					o.OpenFolder = !o.OpenFolder
				case 51:
					o.Sound = !o.Sound
				case 52:
					o.Conflict = nextConflict(o.Conflict)
				default:
					return true
				}
				if err := saveOptions(o); err != nil {
					showError(appName, err.Error())
					return true
				}
				changed = true
				return true
			},
		})
		if !changed {
			return
		}
	}
}
