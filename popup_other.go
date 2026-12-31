//go:build !darwin && !linux && !windows

package main

// The popup is not implemented here.
const popupSupported = false

func displayPopup(string, []popupStep) {}
