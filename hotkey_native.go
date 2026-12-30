//go:build windows || darwin

package main

import (
	"context"
	"golang.design/x/hotkey"
	"slices"
	"strings"
)

// nativeShortcut converts a normalized, non-empty shortcut.
func nativeShortcut(s string) ([]hotkey.Modifier, hotkey.Key) {
	parts := strings.Split(s, "+")
	ms := []hotkey.Modifier{}
	for _, p := range parts[:len(parts)-1] {
		ms = append(ms, nativeMod(p))
	}
	keys := []hotkey.Key{hotkey.KeyA, hotkey.KeyB, hotkey.KeyC, hotkey.KeyD, hotkey.KeyE, hotkey.KeyF, hotkey.KeyG, hotkey.KeyH, hotkey.KeyI, hotkey.KeyJ, hotkey.KeyK, hotkey.KeyL, hotkey.KeyM, hotkey.KeyN, hotkey.KeyO, hotkey.KeyP, hotkey.KeyQ, hotkey.KeyR, hotkey.KeyS, hotkey.KeyT, hotkey.KeyU, hotkey.KeyV, hotkey.KeyW, hotkey.KeyX, hotkey.KeyY, hotkey.KeyZ, hotkey.Key0, hotkey.Key1, hotkey.Key2, hotkey.Key3, hotkey.Key4, hotkey.Key5, hotkey.Key6, hotkey.Key7, hotkey.Key8, hotkey.Key9}
	name := parts[len(parts)-1]
	if i := slices.Index(functionKeys, name); i >= 0 {
		return ms, []hotkey.Key{hotkey.KeyF1, hotkey.KeyF2, hotkey.KeyF3, hotkey.KeyF4, hotkey.KeyF5, hotkey.KeyF6, hotkey.KeyF7, hotkey.KeyF8, hotkey.KeyF9, hotkey.KeyF10, hotkey.KeyF11, hotkey.KeyF12}[i]
	}
	return ms, keys[strings.Index("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", name)]
}

func registerShortcut(ctx context.Context, shortcut string, fire func()) error {
	s, e := normalizeHotkey(shortcut)
	if e != nil {
		return e
	}
	ms, k := nativeShortcut(s)
	h := hotkey.New(ms, k)
	if e = h.Register(); e != nil {
		return e
	}
	go func() {
		defer h.Unregister()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-h.Keydown():
				if !ok {
					return
				}
				fire()
			}
		}
	}()
	return nil
}
