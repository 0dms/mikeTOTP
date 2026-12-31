package main

import (
	"testing"
	"time"
)

func TestSoundsExist(t *testing.T) {
	names := []string{soundCopied, soundExpiring, soundFailed}
	missing := 0
	for _, s := range names {
		if !soundSupported || !soundExists(s) {
			missing++
		}
	}
	if missing == len(names) {
		t.Skip("no system sounds here")
	}
	if missing != 0 {
		t.Errorf("%d of %q missing", missing, names)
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
