package main

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const popupSupported = true

const (
	idPopupLine = 101
	idPopupRing = 102
)

var (
	popupProc  = windows.NewCallback(popupMessage)
	popupSteps sync.Map // window to its current popupStep, for drawing

	openPopup struct {
		sync.Mutex
		hwnd uintptr
	}
)

type drawItem struct {
	ctlType, ctlID, itemID, action, state uint32
	hwnd, hdc                             uintptr
	rect                                  windows.Rect
	data                                  uintptr
}

func popupMessage(hwnd, message, wParam, lParam uintptr) uintptr {
	if message != wmDrawItem || wParam != idPopupRing {
		return 0
	}
	if s, ok := popupSteps.Load(hwnd); ok {
		drawRing(*(**drawItem)(unsafe.Pointer(&lParam)), s.(popupStep))
	}
	return 1
}

// ringPixels is the circle on a background color (0xBBGGRR), as 0x00RRGGBB.
func ringPixels(size int, s popupStep, background uint32) []uint32 {
	im := ringImage(size, s.fraction, 0.12, s.seconds < 4)
	out := make([]uint32, size*size)
	for i := range out {
		p := im.Pix[4*i : 4*i+4]
		a := uint32(p[3])
		mix := func(c uint8, shift uint) uint32 { return (uint32(c)*a + (background>>shift&0xFF)*(255-a)) / 255 }
		out[i] = mix(p[0], 0)<<16 | mix(p[1], 8)<<8 | mix(p[2], 16)
	}
	return out
}

func drawRing(d *drawItem, s popupStep) {
	r := d.rect
	size := min(r.Right-r.Left, r.Bottom-r.Top)
	if size <= 0 {
		return
	}
	background, _, _ := getSysColor.Call(15) // COLOR_3DFACE, as the dialog
	pixels := ringPixels(int(size), s, uint32(background))
	bitmap, _, _ := createBitmap.Call(uintptr(size), uintptr(size), 1, 32, uintptr(unsafe.Pointer(&pixels[0])))
	dc, _, _ := createCompatibleDC.Call(d.hdc)
	old, _, _ := selectObject.Call(dc, bitmap)
	x, y := r.Left+(r.Right-r.Left-size)/2, r.Top+(r.Bottom-r.Top-size)/2
	bitBlt.Call(d.hdc, uintptr(x), uintptr(y), uintptr(size), uintptr(size), dc, 0, 0, 0x00CC0020) // SRCCOPY
	selectObject.Call(dc, old)
	deleteDC.Call(dc)
	deleteObject.Call(bitmap)

	font, _, _ := sendMessage.Call(d.hwnd, wmGetFont, 0, 0)
	oldFont, _, _ := selectObject.Call(d.hdc, font)
	setBkMode.Call(d.hdc, 1) // transparent
	text, _ := windows.UTF16FromString(strconv.Itoa(s.seconds))
	const centered = 0x1 | 0x4 | 0x20 // horizontally, vertically, single line
	drawText.Call(d.hdc, uintptr(unsafe.Pointer(&text[0])), ^uintptr(0), uintptr(unsafe.Pointer(&r)), centered)
	selectObject.Call(d.hdc, oldFont)
}

// displayPopup shows title with each step in turn, one second each. It
// never takes the focus, so that the code can be pasted right away.
func displayPopup(title string, steps []popupStep) {
	if len(steps) == 0 {
		return
	}
	onUIThread(func() {
		const width, height, margin = 190, 40, 8
		style, textX := uint32(ssCenter|ssNoPrefix), margin
		ring := steps[0].seconds >= 0
		if ring {
			style, textX = ssNoPrefix, 44
		}
		items := []control{
			{class: classStatic, id: 0xFFFF, x: textX, y: margin, w: width - margin - textX, h: 10, style: style, text: title},
			{class: classStatic, id: idPopupLine, x: textX, y: margin + 13, w: width - margin - textX, h: 10, style: style, text: steps[0].text},
		}
		if ring {
			items = append(items, control{class: classStatic, id: idPopupRing, x: margin, y: 7, w: 28, h: 26, style: ssOwner})
		}
		hwnd, e := openDialogWindow(dialogTemplate(wsPopup|wsBorder, exTopmost|exTool|exNoFocus, width, height, "mikeTOTP", items), popupProc)
		if e != nil {
			fmt.Fprintln(os.Stderr, "Could not show the popup:", e)
			return
		}
		popupSteps.Store(hwnd, steps[0])
		defer popupSteps.Delete(hwnd)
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
				if i == len(steps) {
					return
				}
				popupSteps.Store(hwnd, steps[i])
				setText(line, steps[i].text)
				if ring {
					invalidateRect.Call(dialogItem(hwnd, idPopupRing), 0, 0)
				}
				i++
			default:
				dispatch(hwnd, &m)
			}
		}
	})
}
