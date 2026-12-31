package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Sounds of the freedesktop sound theme, which most desktops install.
const (
	soundCopied   = "message.oga"
	soundExpiring = "dialog-warning.oga"
	soundFailed   = "dialog-error.oga"
)

const soundDir = "/usr/share/sounds/freedesktop/stereo"

var soundPlayer = findSoundPlayer()

// soundSupported is false without the theme or a program that can play it.
var soundSupported = soundPlayer != "" && soundExists(soundCopied) && soundExists(soundExpiring) && soundExists(soundFailed)

func findSoundPlayer() string {
	for _, name := range []string{"pw-play", "paplay"} { // PipeWire, PulseAudio
		if p, e := exec.LookPath(name); e == nil {
			return p
		}
	}
	return ""
}

func soundExists(name string) bool {
	_, e := os.Stat(filepath.Join(soundDir, name))
	return e == nil
}

func playSound(name string) {
	cmd := exec.Command(soundPlayer, filepath.Join(soundDir, name))
	if e := cmd.Start(); e != nil {
		fmt.Fprintln(os.Stderr, "Could not play sound:", e)
		return
	}
	go cmd.Wait()
}
