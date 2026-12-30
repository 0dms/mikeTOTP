package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	sendInput        = user32.NewProc("SendInput")
)

const (
	vkShift, vkControl, vkMenu, vkLwin, vkRwin, vkV = 0x10, 0x11, 0x12, 0x5B, 0x5C, 0x56

	inputKeyboard  = 1
	keyeventfKeyUp = 2
)

// keyInput is a 64-bit INPUT structure holding a KEYBDINPUT. The padding makes
// up for the larger MOUSEINPUT in the union.
type keyInput struct {
	kind      uint32
	_         uint32
	vk, scan  uint16
	flags     uint32
	time      uint32
	extraInfo uintptr
	_         [8]byte
}

func pasteSupported() bool { return true }

type windowsPaster struct{}

func openPaster() (paster, error) { return windowsPaster{}, nil }
func (windowsPaster) keysHeld() (bool, error) {
	for _, k := range []uintptr{vkShift, vkControl, vkMenu, vkLwin, vkRwin} {
		if state, _, _ := getAsyncKeyState.Call(k); state&0x8000 != 0 {
			return true, nil
		}
	}
	return false, nil
}
func (windowsPaster) paste() error {
	in := []keyInput{
		{kind: inputKeyboard, vk: vkControl},
		{kind: inputKeyboard, vk: vkV},
		{kind: inputKeyboard, vk: vkV, flags: keyeventfKeyUp},
		{kind: inputKeyboard, vk: vkControl, flags: keyeventfKeyUp},
	}
	n, _, _ := sendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return errors.New("Windows refused the paste keys")
	}
	return nil
}
func (windowsPaster) close() {}
