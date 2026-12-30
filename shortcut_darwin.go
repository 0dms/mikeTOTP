package main

/*
#cgo LDFLAGS: -framework Carbon
#include <Carbon/Carbon.h>

// systemShortcuts fills out with (key code, Carbon modifiers) pairs for every
// enabled macOS keyboard shortcut and returns the pair count, or -1 on failure.
static int systemShortcuts(int *out, int max) {
	CFArrayRef list = NULL;
	if (CopySymbolicHotKeys(&list) != noErr || list == NULL) return -1;
	int n = 0;
	for (CFIndex i = 0; i < CFArrayGetCount(list) && n < max; i++) {
		CFDictionaryRef d = CFArrayGetValueAtIndex(list, i);
		CFBooleanRef on = CFDictionaryGetValue(d, kHISymbolicHotKeyEnabled);
		CFNumberRef code = CFDictionaryGetValue(d, kHISymbolicHotKeyCode);
		CFNumberRef mods = CFDictionaryGetValue(d, kHISymbolicHotKeyModifiers);
		if (!on || !CFBooleanGetValue(on) || !code || !mods) continue;
		CFNumberGetValue(code, kCFNumberIntType, &out[2*n]);
		CFNumberGetValue(mods, kCFNumberIntType, &out[2*n+1]);
		n++;
	}
	CFRelease(list);
	return n;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.design/x/hotkey"
)

type systemShortcut struct {
	key  hotkey.Key
	mods hotkey.Modifier
}

func systemShortcuts() ([]systemShortcut, error) {
	const max = 1024
	var raw [2 * max]C.int
	n := int(C.systemShortcuts(&raw[0], max))
	if n < 0 {
		return nil, errors.New("could not read the macOS keyboard shortcuts to check for conflicts")
	}
	out := make([]systemShortcut, n)
	for i := range out {
		out[i] = systemShortcut{hotkey.Key(raw[2*i]), hotkey.Modifier(raw[2*i+1])}
	}
	return out, nil
}

// checkSystemShortcut rejects a normalized shortcut that macOS already uses.
// macOS offers no list of shortcuts claimed by other applications.
func checkSystemShortcut(shortcut string) error {
	if shortcut == "" {
		return nil
	}
	used, e := systemShortcuts()
	if e != nil {
		return e
	}
	return findSystemConflict(shortcut, used)
}

func findSystemConflict(shortcut string, used []systemShortcut) error {
	known := hotkey.ModCtrl | hotkey.ModShift | hotkey.ModOption | hotkey.ModCmd | hotkey.ModFn
	ms, key := nativeShortcut(shortcut)
	var mods hotkey.Modifier
	for _, m := range ms {
		mods |= m
	}
	if parts := strings.Split(shortcut, "+"); slices.Contains(functionKeys, parts[len(parts)-1]) {
		known &^= hotkey.ModFn // macOS may list function keys with Fn
	}
	for _, u := range used {
		if u.key == key && u.mods&known == mods {
			return fmt.Errorf("%s is already used by macOS; choose another, or change it in System Settings > Keyboard > Keyboard Shortcuts", shortcut)
		}
	}
	return nil
}
