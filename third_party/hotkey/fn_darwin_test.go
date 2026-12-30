//go:build darwin && cgo

package hotkey

import "testing"

func TestFnMatching(t *testing.T) {
	const capsLock = 0x10000
	for _, c := range []struct {
		name      string
		key       Key
		want, got uint64
		match     bool
	}{
		{"fn+4", Key4, cgFlagFn, cgFlagFn, true},
		{"fn+4 with caps lock", Key4, cgFlagFn, cgFlagFn | capsLock, true},
		{"plain 4 is not fn+4", Key4, cgFlagFn, 0, false},
		{"fn+ctrl+4 is not fn+4", Key4, cgFlagFn, cgFlagFn | cgFlagControl, false},
		{"fn+ctrl+4", Key4, cgFlagFn | cgFlagControl, cgFlagFn | cgFlagControl, true},
		{"ctrl+4", Key4, cgFlagControl, cgFlagControl, true},
		{"fn+ctrl+4 is not ctrl+4", Key4, cgFlagControl, cgFlagFn | cgFlagControl, false},
		{"ctrl+left has implicit fn", KeyLeft, cgFlagControl, cgFlagFn | cgFlagControl, true},
		{"ctrl+F17 has implicit fn", KeyF17, cgFlagControl, cgFlagFn | cgFlagControl, true},
	} {
		if got := flagsMatch(c.key, c.want, c.got); got != c.match {
			t.Errorf("%s: got %v, want %v", c.name, got, c.match)
		}
	}
}
