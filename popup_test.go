package main

import (
	"testing"
	"time"
)

func TestCountdownSteps(t *testing.T) {
	now := time.Unix(1000, 0)
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	for _, c := range []struct {
		until, end  int
		first, last popupStep
	}{
		{15, 15, popupStep{"Paste within 15 s", 15, 0.5}, popupStep{"Paste within 13 s", 13, 13.0 / 30}},
		{20, 30, popupStep{"Paste within 20 s", 30, 1}, popupStep{"Paste within 18 s", 28, 28.0 / 30}},
		{20, 32, popupStep{"Paste within 20 s", 30, 1}, popupStep{"Paste within 18 s", 30, 1}},
		{32, 32, popupStep{"Paste within 30 s", 30, 1}, popupStep{"Paste within 30 s", 30, 1}},
		{1, 15, popupStep{"Paste within 1 s", 15, 0.5}, popupStep{"No longer on the clipboard", 13, 13.0 / 30}},
		{1, 1, popupStep{"Paste within 1 s", 1, 1.0 / 30}, popupStep{"No longer on the clipboard", 0, 0}},
	} {
		got := countdownSteps(now, Lease{until: at(c.until), end: at(c.end), period: 30 * time.Second})
		if len(got) != popupSeconds || got[0] != c.first || got[popupSeconds-1] != c.last {
			t.Errorf("%d/%d: %+v", c.until, c.end, got)
		}
	}
}
