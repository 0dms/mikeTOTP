package main

import (
	"testing"
	"time"
)

func TestCountdownSteps(t *testing.T) {
	now := time.Unix(1000, 0)
	l := Lease{until: now.Add(15 * time.Second), end: now.Add(28 * time.Second), full: 20 * time.Second}
	got := countdownSteps(now, l)
	if len(got) != popupSeconds || got[0] != (popupStep{"Ready to paste", 15, 0.75}) || got[2].seconds != 13 {
		t.Errorf("%+v", got)
	}
	l.until = now.Add(time.Second)
	if got = countdownSteps(now, l); got[0].seconds != 1 || got[1] != (popupStep{"No longer on the clipboard", 0, 0}) {
		t.Errorf("%+v", got)
	}
	l.until = now.Add(time.Hour)
	if got = countdownSteps(now, l); got[0].fraction != 1 {
		t.Errorf("%+v", got)
	}
}
