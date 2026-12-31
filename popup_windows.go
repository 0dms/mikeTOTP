package main

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const popupSupported = true

const idPopupLine = 101

var (
	popupProc = windows.NewCallback(func(hwnd, message, wParam, lParam uintptr) uintptr { return 0 })

	openPopup struct {
		sync.Mutex
		hwnd uintptr
	}
)

// showPopup displays title with each detail line in turn, one second each. It
// never takes the focus, so that the code can be pasted right away.
func showPopup(title string, lines ...string) {
	if len(lines) == 0 {
		return
	}
	onUIThread(func() {
		const width, height, margin = 190, 40, 8
		style := uint32(ssCenter | ssNoPrefix)
		items := []control{
			{class: classStatic, id: 0xFFFF, x: margin, y: margin, w: width - 2*margin, h: 10, style: style, text: title},
			{class: classStatic, id: idPopupLine, x: margin, y: margin + 13, w: width - 2*margin, h: 10, style: style, text: lines[0]},
		}
		hwnd, e := openDialogWindow(dialogTemplate(wsPopup|wsBorder, exTopmost|exTool|exNoFocus, width, height, "mikeTOTP", items), popupProc)
		if e != nil {
			fmt.Fprintln(os.Stderr, "Could not show the popup:", e)
			return
		}
		openPopup.Lock()
		if openPopup.hwnd != 0 {
			postMessage.Call(openPopup.hwnd, wmClose, 0, 0) // replaced by this one
		}
		openPopup.hwnd = hwnd
		openPopup.Unlock()
		defer func() {
			openPopup.Lock()
			if openPopup.hwnd == hwnd {
				openPopup.hwnd = 0
			}
			openPopup.Unlock()
			destroyWindow.Call(hwnd)
		}()

		// Centered above the taskbar.
		var area, size windows.Rect
		systemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0) // SPI_GETWORKAREA
		getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&size)))
		w, h := size.Right-size.Left, size.Bottom-size.Top
		x := area.Left + (area.Right-area.Left-w)/2
		y := area.Bottom - 2*h
		const noSizeNoActivateShow = 0x0001 | 0x0010 | 0x0040
		setWindowPos.Call(hwnd, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, noSizeNoActivateShow) // topmost

		setTimer.Call(hwnd, 1, 1000, 0)
		line := dialogItem(hwnd, idPopupLine)
		var m winMsg
		for i := 1; nextMessage(&m); {
			switch {
			case m.hwnd == hwnd && m.message == wmClose:
				return
			case m.hwnd == hwnd && m.message == wmTimer:
				if i == len(lines) {
					return
				}
				setText(line, lines[i])
				i++
			default:
				dispatch(hwnd, &m)
			}
		}
	})
}
