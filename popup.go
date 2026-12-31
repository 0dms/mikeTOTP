package main

import (
	"fmt"
	"time"
)

const popupSeconds = 3

// popupStep is what a popup shows for one second.
type popupStep struct {
	text     string
	seconds  int     // number in the countdown circle, or -1 for no circle
	fraction float64 // filled part of the circle
}

// showPopup displays title with each detail line in turn, one second each.
func showPopup(title string, lines ...string) {
	steps := make([]popupStep, len(lines))
	for i, line := range lines {
		steps[i] = popupStep{text: line, seconds: -1}
	}
	displayPopup(title, steps)
}

// countdownSteps shows the validity of a copied code: half a circle is half of
// its period. The text tells how long it can be pasted, as the clipboard may be
// cleared before the code expires.
func countdownSteps(now time.Time, l Lease) []popupStep {
	steps := make([]popupStep, popupSeconds)
	for i := range steps {
		at := now.Add(time.Duration(i) * time.Second)
		// The next code, copied early, lasts longer than its period. Showing 32
		// of 30 seconds would confuse.
		valid := min(max(0, l.end.Sub(at)), l.period)
		steps[i].seconds = roundSeconds(valid)
		if l.period > 0 {
			steps[i].fraction = float64(valid) / float64(l.period)
		}
		if paste := roundSeconds(min(l.until.Sub(at), l.period)); paste > 0 {
			steps[i].text = fmt.Sprintf("Paste within %d s", paste)
		} else {
			steps[i].text = "No longer on the clipboard"
		}
	}
	return steps
}

func roundSeconds(d time.Duration) int { return int((d + time.Second/2) / time.Second) }
