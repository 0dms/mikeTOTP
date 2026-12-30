package main

import "golang.design/x/hotkey"

func nativeMod(s string) hotkey.Modifier {
	switch s {
	case "CTRL":
		return hotkey.ModCtrl
	case "ALT":
		return hotkey.ModOption
	case "FN":
		return hotkey.ModFn
	case "SHIFT":
		return hotkey.ModShift
	default:
		return hotkey.ModCmd
	}
}
