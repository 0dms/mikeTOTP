package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.design/x/hotkey"
	"golang.org/x/sys/windows"
)

const (
	dialogSupported = true
	vaultName       = "Windows Credential Manager"
	shortcutHelp    = "Press the keys you want, such as Ctrl+Alt+2 or F5. Leave it empty for no shortcut."
)

const (
	idOK       = 1
	idCancel   = 2
	idName     = 101
	idSecret   = 102
	idShortcut = 103

	wmCapture = wmApp + 1 // record captured and set captureTaken
)

// formWindow is the open dialog. Only its own thread uses it.
type formWindow struct {
	hwnd, shortcut uintptr
	done, ok       bool
}

var (
	form     *formWindow
	formProc = windows.NewCallback(formMessage)

	// openForm lets other threads reach the open dialog.
	openForm struct {
		sync.Mutex
		hwnd   uintptr
		closed bool // the app is quitting
	}

	captureMu    sync.Mutex
	captured     atomic.Pointer[string]
	captureTaken atomic.Bool
)

func formMessage(hwnd, message, wParam, lParam uintptr) uintptr {
	f := form
	if f == nil {
		return 0
	}
	finish := func(ok bool) {
		if !f.done {
			f.done, f.ok = true, ok
		}
		postMessage.Call(hwnd, wmNull, 0, 0) // wake the message loop
	}
	switch uint32(message) {
	case wmInitDialog:
		return 1
	case wmCommand:
		switch wParam { // the high word is 0 for a click
		case idOK:
			finish(true)
			return 1
		case idCancel:
			finish(false)
			return 1
		}
	case wmClose:
		finish(false)
		return 1
	case wmSysCommand:
		// Releasing Alt after a shortcut must not open the window menu.
		if wParam&0xFFF0 == scKeyMenu && lParam == 0 {
			return 1
		}
	case wmCapture:
		if s := captured.Load(); s != nil {
			captureTaken.Store(f.record(*s))
		}
		return 1
	}
	return 0
}

// record fills the shortcut field if it has the focus.
func (f *formWindow) record(shortcut string) bool {
	focus, _, _ := getFocus.Call()
	if f.shortcut == 0 || focus != f.shortcut {
		return false
	}
	setText(f.shortcut, shortcut)
	sendMessage.Call(f.shortcut, 0x00B1, 0, ^uintptr(0)) // EM_SETSEL: all
	return true
}

// runForm shows d with the given values and waits. Without fields it is a
// question whose default answer is cancel.
func runForm(d dialogSpec, cancel string, in accountForm, problem string) (out accountForm, ok bool) {
	<-onUIThread(func() {
		info := d.info
		if problem != "" {
			info = problem
		}
		const width, margin = 270, 9
		static := func(x, y, w, h int, style uint32, s string) control {
			return control{class: classStatic, id: 0xFFFF, x: x, y: y, w: w, h: h, style: style | ssNoPrefix, text: s}
		}
		y := margin
		infoHeight := 9 * (len([]rune(info))/50 + 1)
		items := []control{static(margin, y, width-2*margin, infoHeight, 0, info)}
		y += infoHeight + 7
		row := func(field int, id uint16, label string, style uint32) {
			if d.fields&field == 0 {
				return
			}
			items = append(items, static(margin, y+3, 40, 9, ssRight, label), control{
				class: classEdit, id: id, x: margin + 46, y: y, w: width - 2*margin - 46, h: 14,
				style: wsTabStop | esScroll | style, exStyle: exClient,
			})
			y += 20
		}
		row(fieldName, idName, tr("Name"), 0)
		row(fieldSecret, idSecret, tr("Secret"), esPassword)
		row(fieldShortcut, idShortcut, tr("Shortcut"), 0)
		var okStyle, cancelStyle uint32 = bsDefault, 0
		if d.fields == 0 {
			okStyle, cancelStyle = 0, bsDefault
		}
		items = append(items,
			control{class: classButton, id: idOK, x: width - margin - 116, y: y, w: 56, h: 15, style: wsTabStop | okStyle, text: d.button},
			control{class: classButton, id: idCancel, x: width - margin - 56, y: y, w: 56, h: 15, style: wsTabStop | cancelStyle, text: cancel})

		f := &formWindow{}
		form = f
		defer func() { form = nil }()
		hwnd, e := openDialogWindow(dialogTemplate(wsPopup|wsCaption|wsSysMenu|dsModal|dsCenter, exTopmost, width, y+15+margin, d.title, items), formProc)
		if e != nil {
			fmt.Fprintln(os.Stderr, "Could not open the window:", e)
			return
		}
		f.hwnd, f.shortcut = hwnd, dialogItem(hwnd, idShortcut)
		openForm.Lock()
		openForm.hwnd = hwnd
		f.done = openForm.closed
		openForm.Unlock()
		defer func() {
			openForm.Lock()
			openForm.hwnd = 0
			openForm.Unlock()
			destroyWindow.Call(hwnd)
		}()

		var first uintptr
		for _, x := range []struct {
			id          uint16
			value, hint string
		}{
			{idName, in.name, "github"},
			{idSecret, in.secret, tr("Secret key or otpauth:// link")},
			{idShortcut, in.shortcut, tr("Click, then press the keys")},
		} {
			h := dialogItem(hwnd, x.id)
			if h == 0 {
				continue
			}
			if first == 0 {
				first = h
			}
			setText(h, x.value)
			if hint, e := windows.UTF16PtrFromString(x.hint); e == nil {
				sendMessage.Call(h, 0x1501, 1, uintptr(unsafe.Pointer(hint))) // EM_SETCUEBANNER
			}
		}
		if first == 0 {
			first = dialogItem(hwnd, idCancel)
		}
		showWindow.Call(hwnd, windows.SW_SHOW)
		setForeground.Call(hwnd)
		setFocus.Call(first)

		var m winMsg
		for !f.done && nextMessage(&m) {
			if (m.message == wmKeyDown || m.message == wmSysKeyDown) && f.shortcut != 0 && m.hwnd == f.shortcut {
				if s := shortcutName(m.wParam, pressedModifiers()); s != "" && f.record(s) {
					continue
				}
			}
			dispatch(hwnd, &m)
		}
		ok = f.ok
		if ok {
			out = accountForm{getText(dialogItem(hwnd, idName)), getText(dialogItem(hwnd, idSecret)), getText(f.shortcut)}
		}
		if h := dialogItem(hwnd, idSecret); h != 0 {
			setText(h, "")
		}
	})
	return out, ok
}

func askAccount(d dialogSpec, f accountForm, problem string) (accountForm, bool) {
	return runForm(d, tr("Cancel"), f, problem)
}

func confirmDelete(title, info string) bool {
	_, ok := runForm(dialogSpec{title: title, info: info, button: tr("Delete")}, tr("Cancel"), accountForm{}, "")
	return ok
}

// askChoice asks a question; cancel is the default.
func askChoice(title, info, button, cancel string) bool {
	_, ok := runForm(dialogSpec{title: title, info: info, button: button}, cancel, accountForm{}, "")
	return ok
}

// closeDialog cancels an open dialog when the app quits.
func closeDialog() {
	openForm.Lock()
	defer openForm.Unlock()
	openForm.closed = true
	if openForm.hwnd != 0 {
		postMessage.Call(openForm.hwnd, wmClose, 0, 0)
	}
}

// captureShortcut offers an already registered shortcut, which never arrives as
// a key press, to the shortcut field.
func captureShortcut(shortcut string) bool {
	captureMu.Lock()
	defer captureMu.Unlock()
	openForm.Lock()
	hwnd := openForm.hwnd
	openForm.Unlock()
	if hwnd == 0 {
		return false
	}
	captured.Store(&shortcut)
	captureTaken.Store(false)
	sendMessage.Call(hwnd, wmCapture, 0, 0)
	return captureTaken.Load()
}

var aboutOpen atomic.Bool

func showAbout() {
	if !aboutOpen.CompareAndSwap(false, true) {
		return
	}
	// Not waited for: the message box may stay open while the app quits.
	onUIThread(func() {
		defer aboutOpen.Store(false)
		text, _ := windows.UTF16PtrFromString("MikeTOTP " + versionString() + "\n" + tr(aboutText) + "\n\n" + strings.TrimPrefix(projectURL, "https://"))
		title, _ := windows.UTF16PtrFromString(tr("About MikeTOTP"))
		_, _ = windows.MessageBox(0, text, title, windows.MB_ICONINFORMATION|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
	})
}

const (
	pressedCtrl = 1 << iota
	pressedAlt
	pressedShift
	pressedWin
)

func pressedModifiers() (mods int) {
	for _, k := range []struct {
		code uintptr
		mod  int
	}{{0x11, pressedCtrl}, {0x12, pressedAlt}, {0x10, pressedShift}, {0x5B, pressedWin}, {0x5C, pressedWin}} {
		if r, _, _ := getKeyState.Call(k.code); r&0x8000 != 0 {
			mods |= k.mod
		}
	}
	return mods
}

// shortcutName is the text recorded for a key press, or empty for typing and
// editing. Key codes match those that get registered.
func shortcutName(code uintptr, mods int) string {
	key := ""
	k := hotkey.Key(code)
	switch {
	case k >= hotkey.KeyF1 && k <= hotkey.KeyF12:
		key = functionKeys[k-hotkey.KeyF1]
	case k >= hotkey.Key0 && k <= hotkey.Key9 || k >= hotkey.KeyA && k <= hotkey.KeyZ:
		if mods&^pressedShift == 0 || mods == pressedCtrl && strings.ContainsRune("ACVXZ", rune(code)) {
			return ""
		}
		key = string(rune(code))
	default:
		return ""
	}
	if key == "F4" && mods == pressedAlt {
		return "" // closes the window
	}
	s := ""
	for _, m := range []struct {
		mod  int
		name string
	}{{pressedCtrl, "CTRL+"}, {pressedAlt, "ALT+"}, {pressedShift, "SHIFT+"}, {pressedWin, "WIN+"}} {
		if mods&m.mod != 0 {
			s += m.name
		}
	}
	return s + key
}
