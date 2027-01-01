package main

import (
	"errors"
	"runtime"
	"slices"
	"strings"
)

var functionKeys = []string{"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12"}

func normalizeHotkey(s string) (string, error) {
	if strings.TrimSpace(s) == "" || strings.EqualFold(strings.TrimSpace(s), "none") || strings.EqualFold(strings.TrimSpace(s), "aucun") {
		return "", nil
	}
	parts := strings.Split(strings.ToUpper(s), "+")
	key := strings.TrimSpace(parts[len(parts)-1])
	isFunction := slices.Contains(functionKeys, key)
	if len(parts) < 2 && !isFunction {
		return "", errors.New("shortcut must include a modifier and a letter or digit, or be F1 to F12")
	}
	mods := map[string]bool{}
	for _, p := range parts[:len(parts)-1] {
		p = strings.TrimSpace(p)
		switch p {
		case "CONTROL":
			p = "CTRL"
		case "OPTION":
			p = "ALT"
		case "MAJ":
			p = "SHIFT"
		case "CMD", "COMMAND", "WIN", "META":
			p = "SUPER"
		case "GLOBE":
			p = "FN"
		}
		if p == "FN" && runtime.GOOS != "darwin" {
			return "", errors.New("Fn shortcuts are only supported on macOS")
		}
		if p != "CTRL" && p != "ALT" && p != "SHIFT" && p != "SUPER" && p != "FN" {
			return "", errors.New("unknown shortcut modifier")
		}
		if mods[p] {
			return "", errors.New("duplicate modifier")
		}
		mods[p] = true
	}
	// macOS reports Fn with every function key, so FN+F5 and F5 are the same.
	if isFunction {
		delete(mods, "FN")
	}
	if !isFunction && !mods["CTRL"] && !mods["ALT"] && !mods["SUPER"] && !mods["FN"] {
		return "", errors.New("use Ctrl, Alt, Super or (on macOS) Fn to avoid stealing ordinary typing")
	}
	if !isFunction && (len(key) != 1 || !strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", key)) {
		return "", errors.New("shortcut key must be A–Z, 0–9 or F1–F12")
	}
	out := []string{}
	for _, p := range []string{"FN", "CTRL", "ALT", "SHIFT", "SUPER"} {
		if mods[p] {
			out = append(out, p)
		}
	}
	return strings.Join(append(out, key), "+"), nil
}
