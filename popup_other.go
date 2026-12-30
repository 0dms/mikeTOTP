//go:build !darwin

package main

// The popup is only implemented on macOS.
const popupSupported = false

func showPopup(string, ...string) {}
