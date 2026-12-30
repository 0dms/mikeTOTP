//go:build !darwin

package main

// Sounds are only implemented on macOS.
const (
	soundSupported = false
	soundCopied    = ""
	soundFailed    = ""
)

func playSound(string) {}
