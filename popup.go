package main

import "time"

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

// countdownSteps shows how long a copied code can be pasted.
func countdownSteps(now time.Time, l Lease) []popupStep {
	steps := make([]popupStep, popupSeconds)
	for i := range steps {
		left := max(0, l.until.Sub(now)-time.Duration(i)*time.Second)
		steps[i] = popupStep{"Ready to paste", int((left + time.Second/2) / time.Second), 0}
		if l.full > 0 {
			steps[i].fraction = min(1, float64(left)/float64(l.full))
		}
		if steps[i].seconds == 0 {
			steps[i].text = "No longer on the clipboard"
		}
	}
	return steps
}
