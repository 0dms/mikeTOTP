package main

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const soundSupported = true

// Sound files that come with Windows.
const (
	soundCopied   = "ding.wav"
	soundExpiring = "chimes.wav"
	soundFailed   = "chord.wav"
)

var playSoundW = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

func soundPath(name string) string {
	dir, e := windows.GetSystemWindowsDirectory()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "Media", name)
}

func soundExists(name string) bool {
	_, e := os.Stat(soundPath(name))
	return e == nil
}

func playSound(name string) {
	p, e := windows.UTF16PtrFromString(soundPath(name))
	if e != nil || playSoundW.Find() != nil {
		return
	}
	const async, noDefault, file = 0x1, 0x2, 0x20000
	playSoundW.Call(uintptr(unsafe.Pointer(p)), 0, async|noDefault|file)
}
