//go:build !darwin && !linux && !windows

package main

// Sounds are not implemented here.
const (
	soundSupported = false
	soundCopied    = ""
	soundExpiring  = ""
	soundFailed    = ""
)

func playSound(string)        {}
func soundExists(string) bool { return false }
