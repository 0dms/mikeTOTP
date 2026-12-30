package main

import "testing"

func TestSoundsExist(t *testing.T) {
	for _, s := range []string{soundCopied, soundFailed} {
		if !soundExists(s) {
			t.Errorf("missing macOS sound %q", s)
		}
	}
}
