package main

import (
	"runtime"
	"slices"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")

	bitBlt                 = gdi32.NewProc("BitBlt")
	createBitmap           = gdi32.NewProc("CreateBitmap")
	createCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	getDIBits              = gdi32.NewProc("GetDIBits")
	createCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	deleteDC               = gdi32.NewProc("DeleteDC")
	deleteObject           = gdi32.NewProc("DeleteObject")
	selectObject           = gdi32.NewProc("SelectObject")
	setBkMode              = gdi32.NewProc("SetBkMode")
	drawText               = user32.NewProc("DrawTextW")
	getSysColor            = user32.NewProc("GetSysColor")
	invalidateRect         = user32.NewProc("InvalidateRect")
	createDialog           = user32.NewProc("CreateDialogIndirectParamW")
	destroyWindow          = user32.NewProc("DestroyWindow")
	dispatchMessage        = user32.NewProc("DispatchMessageW")
	getDlgItem             = user32.NewProc("GetDlgItem")
	getDC                  = user32.NewProc("GetDC")
	releaseDC              = user32.NewProc("ReleaseDC")
	getSystemMetrics       = user32.NewProc("GetSystemMetrics")
	getFocus               = user32.NewProc("GetFocus")
	getKeyState            = user32.NewProc("GetKeyState")
	getMessage             = user32.NewProc("GetMessageW")
	getWindowRect          = user32.NewProc("GetWindowRect")
	getWindowText          = user32.NewProc("GetWindowTextW")
	getWindowTextLen       = user32.NewProc("GetWindowTextLengthW")
	isDialogMessage        = user32.NewProc("IsDialogMessageW")
	postMessage            = user32.NewProc("PostMessageW")
	sendMessage            = user32.NewProc("SendMessageW")
	setFocus               = user32.NewProc("SetFocus")
	setForeground          = user32.NewProc("SetForegroundWindow")
	setThreadDPI           = user32.NewProc("SetThreadDpiAwarenessContext")
	setTimer               = user32.NewProc("SetTimer")
	setWindowPos           = user32.NewProc("SetWindowPos")
	setWindowText          = user32.NewProc("SetWindowTextW")
	showWindow             = user32.NewProc("ShowWindow")
	systemParameters       = user32.NewProc("SystemParametersInfoW")
	translateMessage       = user32.NewProc("TranslateMessage")
	initCommonControls     = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmNull       = 0x0000
	wmClose      = 0x0010
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104
	wmInitDialog = 0x0110
	wmCommand    = 0x0111
	wmSysCommand = 0x0112
	wmTimer      = 0x0113
	wmDrawItem   = 0x002B
	wmGetFont    = 0x0031
	wmApp        = 0x8000
	scKeyMenu    = 0xF100

	wsPopup    = 0x80000000
	wsChild    = 0x40000000
	wsVisible  = 0x10000000
	wsCaption  = 0x00C00000
	wsBorder   = 0x00800000
	wsSysMenu  = 0x00080000
	wsTabStop  = 0x00010000
	dsSetFont  = 0x40
	dsModal    = 0x80
	dsCenter   = 0x800
	exTopmost  = 0x00000008
	exTool     = 0x00000080
	exClient   = 0x00000200
	exNoFocus  = 0x08000000
	esPassword = 0x20
	esScroll   = 0x80
	bsDefault  = 0x01
	ssNoPrefix = 0x80
	ssCenter   = 0x01
	ssRight    = 0x02
	ssOwner    = 0x0D // drawn by the dialog

	classButton = 0x80
	classEdit   = 0x81
	classStatic = 0x82
)

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
}

// control is one item of a dialog, measured in dialog units, which follow the
// font and so the display scaling.
type control struct {
	class, id  uint16
	x, y, w, h int
	style      uint32
	exStyle    uint32
	text       string
}

// dialogTemplate encodes a DLGTEMPLATE and its items.
func dialogTemplate(style, exStyle uint32, w, h int, title string, items []control) []uint32 {
	var b []uint16
	long := func(v uint32) { b = append(b, uint16(v), uint16(v>>16)) }
	text := func(s string) {
		s16 := slices.DeleteFunc(utf16.Encode([]rune(s)), func(c uint16) bool { return c == 0 })
		b = append(append(b, s16...), 0)
	}
	long(style | dsSetFont)
	long(exStyle)
	b = append(b, uint16(len(items)), 0, 0, uint16(w), uint16(h), 0, 0) // no menu, default class
	text(title)
	b = append(b, 9)
	text("Segoe UI")
	for _, c := range items {
		if len(b)%2 != 0 {
			b = append(b, 0)
		}
		long(c.style | wsChild | wsVisible)
		long(c.exStyle)
		b = append(b, uint16(c.x), uint16(c.y), uint16(c.w), uint16(c.h), c.id, 0xFFFF, c.class)
		text(c.text)
		b = append(b, 0) // no creation data
	}
	out := make([]uint32, (len(b)+1)/2)
	for i, v := range b {
		out[i/2] |= uint32(v) << (16 * (i % 2))
	}
	return out
}

// onUIThread runs f on its own thread, as windows belong to the thread that
// creates them. The thread ends with f.
func onUIThread(f func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // never unlocked, so the thread is discarded
		if setThreadDPI.Find() == nil {
			setThreadDPI.Call(^uintptr(1)) // -2: sharp at the system's scaling
		}
		icc := [2]uint32{8, 0x4000} // size, standard classes
		initCommonControls.Call(uintptr(unsafe.Pointer(&icc)))
		f()
	}()
	return done
}

func openDialogWindow(template []uint32, proc uintptr) (uintptr, error) {
	hwnd, _, e := createDialog.Call(0, uintptr(unsafe.Pointer(&template[0])), 0, proc, 0)
	runtime.KeepAlive(template)
	if hwnd == 0 {
		return 0, e
	}
	return hwnd, nil
}

// nextMessage waits for a message. It returns false if there are no more.
func nextMessage(m *winMsg) bool {
	r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(m)), 0, 0, 0)
	return int32(r) > 0
}

func dispatch(hwnd uintptr, m *winMsg) {
	if r, _, _ := isDialogMessage.Call(hwnd, uintptr(unsafe.Pointer(m))); r != 0 {
		return
	}
	translateMessage.Call(uintptr(unsafe.Pointer(m)))
	dispatchMessage.Call(uintptr(unsafe.Pointer(m)))
}

func dialogItem(hwnd uintptr, id uint16) uintptr {
	h, _, _ := getDlgItem.Call(hwnd, uintptr(id))
	return h
}

func setText(hwnd uintptr, s string) {
	p, e := windows.UTF16PtrFromString(s)
	if e != nil {
		return // contains NUL
	}
	setWindowText.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func getText(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	n, _, _ := getWindowTextLen.Call(hwnd)
	b := make([]uint16, n+1)
	defer clear(b) // may be a secret
	getWindowText.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b)
}
