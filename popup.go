package main

import (
	"fmt"
	"time"
)

const popupSeconds = 3

// validityLines returns the popup countdown, one line per second. It mentions
// the clipboard only if that is cleared before the code expires.
func validityLines(now time.Time, l Lease) []string {
	left := func(t time.Time) int {
		return max(0, int((t.Sub(now)+time.Second/2)/time.Second))
	}
	lines := make([]string, popupSeconds)
	for i := range lines {
		lines[i] = fmt.Sprintf("Valid for %d s", max(0, left(l.end)-i))
		if left(l.until) < left(l.end) {
			lines[i] += fmt.Sprintf(" · on clipboard for %d s", max(0, left(l.until)-i))
		}
	}
	return lines
}
