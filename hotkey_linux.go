package main

import (
	"context"
	"errors"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"os"
	"slices"
	"strings"
	"time"
)

func isWayland() bool {
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
}
func registerShortcut(ctx context.Context, shortcut string, fire func()) error {
	if isWayland() {
		return errors.New("Wayland: configure a GNOME custom shortcut (see README)")
	}
	if os.Getenv("DISPLAY") == "" {
		return errors.New("no X11 display")
	}
	s, e := normalizeHotkey(shortcut)
	if e != nil {
		return e
	}
	parts := strings.Split(s, "+")
	var mask uint16
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "CTRL":
			mask |= xproto.ModMaskControl
		case "ALT":
			mask |= xproto.ModMask1
		case "SHIFT":
			mask |= xproto.ModMaskShift
		case "SUPER":
			mask |= xproto.ModMask4
		}
	}
	conn, e := xgb.NewConn()
	if e != nil {
		return e
	}
	success := false
	defer func() {
		if !success {
			conn.Close()
		}
	}()
	setup := xproto.Setup(conn)
	root := setup.DefaultScreen(conn).Root
	n := int(setup.MaxKeycode) - int(setup.MinKeycode) + 1
	mapping, e := xproto.GetKeyboardMapping(conn, setup.MinKeycode, byte(n)).Reply()
	if e != nil {
		return e
	}
	name := parts[len(parts)-1]
	target := xproto.Keysym(strings.ToLower(name)[0])
	if i := slices.Index(functionKeys, name); i >= 0 {
		target = 0xffbe + xproto.Keysym(i) // XK_F1
	}
	var key xproto.Keycode
	numKeys := map[xproto.Keycode]bool{}
	per := int(mapping.KeysymsPerKeycode)
	for i, sym := range mapping.Keysyms {
		k := xproto.Keycode(int(setup.MinKeycode) + i/per)
		if sym == target && key == 0 {
			key = k
		}
		if sym == 0xff7f {
			numKeys[k] = true
		}
	}
	if key == 0 {
		return errors.New("key not found in X11 keyboard map")
	}
	mm, e := xproto.GetModifierMapping(conn).Reply()
	if e != nil {
		return e
	}
	var numMask uint16
	for i, k := range mm.Keycodes {
		if numKeys[k] {
			numMask |= 1 << uint(i/int(mm.KeycodesPerModifier))
		}
	}
	ignore := uint16(xproto.ModMaskLock) | numMask
	masks := map[uint16]bool{mask: true, mask | xproto.ModMaskLock: true, mask | numMask: true, mask | ignore: true}
	for m := range masks {
		if e = xproto.GrabKeyChecked(conn, false, root, m, key, xproto.GrabModeAsync, xproto.GrabModeAsync).Check(); e != nil {
			return errors.New("X11 shortcut unavailable (possibly already registered)")
		}
	}
	success = true
	go func() { <-ctx.Done(); conn.Close() }()
	go func() {
		var last time.Time
		for {
			ev, err := conn.WaitForEvent()
			if err != nil || ev == nil {
				return
			}
			if k, ok := ev.(xproto.KeyPressEvent); ok && k.Detail == key && k.State&^ignore == mask && time.Since(last) > 500*time.Millisecond {
				last = time.Now()
				fire()
			}
		}
	}()
	return nil
}
