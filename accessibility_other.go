//go:build !darwin

package main

// requestShortcutPermission is only needed on macOS.
func requestShortcutPermission() bool { return true }

func needsShortcutPermission(string) bool { return false }
