package main

import (
	"testing"
	"time"
)

func TestSoundsExist(t *testing.T) {
	for _, s := range []string{soundCopied, soundExpiring, soundFailed} {
		if !soundExists(s) {
			t.Errorf("missing macOS sound %q", s)
		}
	}
}

func TestCopiedSound(t *testing.T) {
	now := time.Unix(1000, 0)
	for left, want := range map[time.Duration]string{
		30 * time.Second:        soundCopied,
		4 * time.Second:         soundCopied,
		3999 * time.Millisecond: soundExpiring,
		time.Second:             soundExpiring,
	} {
		// An early clipboard clear must not count as the code expiring.
		l := Lease{end: now.Add(left), until: now.Add(time.Second)}
		if got := copiedSound(now, l); got != want {
			t.Errorf("%v left: got %q, want %q", left, got, want)
		}
	}
}
