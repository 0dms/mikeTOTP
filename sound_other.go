//go:build !darwin

package main

// Sounds are only implemented on macOS.
const (
	soundSupported = false
	soundCopied    = ""
	soundExpiring  = ""
	soundFailed    = ""
)

func playSound(string) {}
