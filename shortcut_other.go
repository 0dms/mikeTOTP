//go:build !darwin

package main

// checkSystemShortcut is only implemented on macOS.
func checkSystemShortcut(string) error { return nil }
