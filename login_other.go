//go:build !darwin

package main

// Starting at login from the menu is only implemented on macOS.
func loginSupported() bool { return false }
func loginEnabled() bool   { return false }
func setLogin(bool) error  { return nil }
