package main

import (
	"testing"

	"golang.design/x/hotkey"
)

func TestSystemConflict(t *testing.T) {
	used := []systemShortcut{{hotkey.Key4, hotkey.ModCmd | hotkey.ModShift}, {hotkey.KeyF, hotkey.ModFn}, {hotkey.KeyF11, hotkey.ModFn}}
	for s, taken := range map[string]bool{"SHIFT+SUPER+4": true, "FN+F": true, "FN+4": false, "F11": true, "F5": false, "CTRL+F11": false, "SUPER+4": false, "FN+SHIFT+SUPER+4": false} {
		if e := findSystemConflict(s, used); (e != nil) != taken {
			t.Errorf("%s: %v", s, e)
		}
	}
}

func TestReadSystemShortcuts(t *testing.T) {
	if _, e := systemShortcuts(); e != nil {
		t.Fatal(e)
	}
}
