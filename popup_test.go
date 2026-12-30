package main

import (
	"slices"
	"testing"
	"time"
)

func TestValidityLines(t *testing.T) {
	now := time.Unix(1000, 0)
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	for _, c := range []struct {
		until, end int
		want       []string
	}{
		{12, 12, []string{"Valid for 12 s", "Valid for 11 s", "Valid for 10 s"}},
		{20, 28, []string{"Valid for 28 s · on clipboard for 20 s", "Valid for 27 s · on clipboard for 19 s", "Valid for 26 s · on clipboard for 18 s"}},
		{1, 1, []string{"Valid for 1 s", "Valid for 0 s", "Valid for 0 s"}},
	} {
		if got := validityLines(now, Lease{until: at(c.until), end: at(c.end)}); !slices.Equal(got, c.want) {
			t.Errorf("%d/%d: %q", c.until, c.end, got)
		}
	}
}
