package main

import (
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.design/x/hotkey"
)

func TestRecordedShortcuts(t *testing.T) {
	// Every recorded key must register the key that was pressed.
	keys := append(strings.Split("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", ""), functionKeys...)
	for _, k := range keys {
		_, code := nativeShortcut("CTRL+ALT+" + k)
		if got := shortcutName(uintptr(code), pressedCtrl|pressedAlt); got != "CTRL+ALT+"+k {
			t.Errorf("%s recorded as %q", k, got)
		}
	}
	for _, c := range []struct {
		key  hotkey.Key
		mods int
		want string
	}{
		{hotkey.KeyF5, 0, "F5"},
		{hotkey.KeyF5, pressedShift, "SHIFT+F5"},
		{hotkey.KeyF4, pressedAlt, ""},
		{hotkey.Key4, pressedCtrl | pressedAlt | pressedShift | pressedWin, "CTRL+ALT+SHIFT+WIN+4"},
		{hotkey.KeyA, 0, ""},
		{hotkey.KeyA, pressedShift, ""},
		{hotkey.KeyV, pressedCtrl, ""},
		{hotkey.KeyV, pressedCtrl | pressedAlt, "CTRL+ALT+V"},
		{hotkey.KeyReturn, pressedCtrl, ""},
		{hotkey.KeyLeft, pressedAlt, ""},
	} {
		got := shortcutName(uintptr(c.key), c.mods)
		if got != c.want {
			t.Errorf("key %x mods %x: %q, want %q", c.key, c.mods, got, c.want)
		}
		if _, e := normalizeHotkey(got); e != nil {
			t.Errorf("%q rejected: %v", got, e)
		}
	}
}

func TestMessageLayout(t *testing.T) {
	if n := unsafe.Sizeof(winMsg{}); n != 48 {
		t.Fatalf("MSG has %d bytes, want 48", n)
	}
}

// drive opens a real window with show and runs f once it is on screen.
func drive(t *testing.T, show func(), f func(hwnd uintptr)) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); show() }()
	var hwnd uintptr
	for i := 0; i < 500 && hwnd == 0; i++ {
		time.Sleep(10 * time.Millisecond)
		openForm.Lock()
		hwnd = openForm.hwnd
		openForm.Unlock()
	}
	if hwnd == 0 {
		t.Fatal("no window opened")
	}
	time.Sleep(200 * time.Millisecond) // values are filled in
	f(hwnd)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("window did not close")
	}
}

func click(hwnd uintptr, id uint16) {
	// What a click sends; BM_CLICK needs an active window.
	sendMessage.Call(hwnd, wmCommand, uintptr(id), dialogItem(hwnd, id))
}

func TestAccountWindow(t *testing.T) {
	d := dialogSpec{"Add account", "Info", "Add", fieldName | fieldSecret | fieldShortcut}
	in := accountForm{"github", "old secret", "CTRL+ALT+1"}
	var out accountForm
	var ok bool
	show := func() { out, ok = askAccount(d, in, "A problem") }

	drive(t, show, func(hwnd uintptr) {
		for id, want := range map[uint16]string{idName: in.name, idShortcut: in.shortcut} {
			if got := getText(dialogItem(hwnd, id)); got != want {
				t.Errorf("field %d holds %q, want %q", id, got, want)
			}
		}
		if captureShortcut("F9") {
			t.Error("shortcut taken without the focus")
		}
		// WM_NEXTDLGCTL moves the focus from this thread.
		sendMessage.Call(hwnd, 0x0028, dialogItem(hwnd, idShortcut), 1)
		if captureShortcut("CTRL+ALT+7") {
			if got := getText(dialogItem(hwnd, idShortcut)); got != "CTRL+ALT+7" {
				t.Errorf("captured shortcut shown as %q", got)
			}
		} else {
			t.Log("the window cannot get the focus here; capture not checked")
		}
		for id, s := range map[uint16]string{idName: "gitlab", idSecret: "néw secret", idShortcut: "F6"} {
			setText(dialogItem(hwnd, id), s)
		}
		click(hwnd, idOK)
	})
	if want := (accountForm{"gitlab", "néw secret", "F6"}); !ok || out != want {
		t.Fatalf("got %+v %v, want %+v", out, ok, want)
	}

	drive(t, show, func(hwnd uintptr) { click(hwnd, idCancel) })
	if ok || out != (accountForm{}) {
		t.Fatal("cancelled window returned values")
	}
	drive(t, show, func(hwnd uintptr) { postMessage.Call(hwnd, wmClose, 0, 0) })
	if ok {
		t.Fatal("closed window accepted")
	}
	if captureShortcut("F9") {
		t.Fatal("shortcut taken without a window")
	}
}

func TestConfirmDelete(t *testing.T) {
	var ok bool
	show := func() { ok = confirmDelete("Delete x?", "Info") }
	drive(t, show, func(hwnd uintptr) {
		// DM_GETDEFID: Enter must not delete.
		if r, _, _ := sendMessage.Call(hwnd, 0x0400, 0, 0); r&0xFFFF != idCancel {
			t.Errorf("default button is %d", r&0xFFFF)
		}
		click(hwnd, idCancel)
	})
	if ok {
		t.Fatal("cancel deleted")
	}
	drive(t, show, func(hwnd uintptr) { click(hwnd, idOK) })
	if !ok {
		t.Fatal("not confirmed")
	}
}

func TestCloseDialogWhenQuitting(t *testing.T) {
	defer func() { openForm.closed = false }()
	ok := true
	drive(t, func() { ok = confirmDelete("Delete x?", "Info") }, func(uintptr) { closeDialog() })
	if ok || confirmDelete("Delete x?", "Info") { // must not wait either
		t.Fatal("quitting confirmed the question")
	}
}

func TestPopupWindow(t *testing.T) {
	current := func() uintptr {
		openPopup.Lock()
		defer openPopup.Unlock()
		return openPopup.hwnd
	}
	wait := func(what string, f func() bool) {
		t.Helper()
		for i := 0; i < 500; i++ {
			if f() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(what)
	}
	showPopup("First", "1", "2", "3")
	wait("no popup", func() bool { return current() != 0 })
	first := current()
	showPopup("Second", "only line")
	wait("popup not replaced", func() bool { h := current(); return h != 0 && h != first })
	wait("popup stays open", func() bool { return current() == 0 })
}

func TestCountdownPopup(t *testing.T) {
	if n := unsafe.Sizeof(drawItem{}); n != 64 {
		t.Fatalf("DRAWITEMSTRUCT has %d bytes, want 64", n)
	}
	displayPopup("UdeM code copied", []popupStep{{"Ready to paste", 12, 0.5}, {"Ready to paste", 3, 0.1}})
	var hwnd uintptr
	for i := 0; i < 500 && hwnd == 0; i++ {
		time.Sleep(10 * time.Millisecond)
		openPopup.Lock()
		hwnd = openPopup.hwnd
		openPopup.Unlock()
	}
	ring := dialogItem(hwnd, idPopupRing)
	if ring == 0 {
		t.Fatal("no circle")
	}
	user32.NewProc("UpdateWindow").Call(ring) // draws it now
	// White background: the right side is filled, the left is not.
	p := ringPixels(40, popupStep{fraction: 0.5, seconds: 12}, 0xFFFFFF)
	if right, left, center := p[20*40+38], p[20*40+1], p[20*40+20]; right != 0x188B96 || left == right || center != 0xFFFFFF {
		t.Errorf("right %06x left %06x center %06x", right, left, center)
	}
}

func TestCaptureScreens(t *testing.T) {
	if n := unsafe.Sizeof(openFileName{}); n != 152 {
		t.Fatalf("OPENFILENAMEW has %d bytes, want 152", n)
	}
	images, e := captureScreens(t.Context())
	if e != nil {
		t.Skip("no screen here:", e)
	}
	if r := images[0].Rect; r.Dx() < 100 || r.Dy() < 100 {
		t.Fatalf("picture of %v", r)
	}
}
