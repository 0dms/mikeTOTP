package main

import (
	"strings"
	"testing"

	"golang.design/x/hotkey"
)

// NSEvent modifier flags.
const (
	evShift = 1 << 17
	evCtrl  = 1 << 18
	evAlt   = 1 << 19
	evCmd   = 1 << 20
	evFn    = 1 << 23
)

func TestRecordedShortcuts(t *testing.T) {
	// Every recorded key must register the key that was pressed.
	keys := append(strings.Split("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", ""), functionKeys...)
	for _, k := range keys {
		_, code := nativeShortcut("CTRL+ALT+" + k)
		if got := shortcutName(int(code), evCtrl|evAlt); got != "CTRL+ALT+"+k {
			t.Errorf("%s recorded as %q", k, got)
		}
	}
	for _, c := range []struct {
		key   hotkey.Key
		flags uint
		want  string
	}{
		{hotkey.Key4, evFn, "FN+4"},
		{hotkey.KeyF5, evFn, "F5"},
		{hotkey.KeyF5, evFn | evShift, "SHIFT+F5"},
		{hotkey.Key4, evCtrl | evAlt | evShift | evCmd, "CTRL+ALT+SHIFT+CMD+4"},
		{hotkey.KeyA, 0, ""},
		{hotkey.KeyA, evShift, ""},
		{hotkey.KeyV, evCmd, ""},
		{hotkey.KeyV, evCmd | evAlt, "ALT+CMD+V"},
		{hotkey.KeyReturn, evCtrl, ""},
		{hotkey.KeyLeft, evFn, ""},
	} {
		got := shortcutName(int(c.key), c.flags)
		if got != c.want {
			t.Errorf("key %d flags %x: %q, want %q", c.key, c.flags, got, c.want)
		}
		if _, e := normalizeHotkey(got); e != nil {
			t.Errorf("%q rejected: %v", got, e)
		}
	}
}
