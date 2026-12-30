package main

import (
	"context"
	"errors"
	"testing"
)

type fakeClip struct {
	code, token string
	err         error
	cleared     bool
}

func (f *fakeClip) publish(context.Context, string, string) (<-chan struct{}, error) { return nil, nil }
func (f *fakeClip) read(context.Context) (string, string, error)                     { return f.code, f.token, f.err }
func (f *fakeClip) clear(context.Context) error                                      { f.cleared = true; return nil }
func TestClearOwned(t *testing.T) {
	for _, tc := range []struct {
		name, code, token       string
		changed, readErr, clear bool
	}{
		{"owned", "123456", "abc", false, false, true},
		{"different text", "other", "abc", false, false, false},
		{"same text but different owner", "123456", "def", false, false, false},
		{"owner already replaced", "123456", "abc", true, false, false},
		{"read failed", "123456", "abc", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClip{code: tc.code, token: tc.token}
			if tc.readErr {
				c.err = errors.New("unavailable")
			}
			ch := make(chan struct{})
			if tc.changed {
				close(ch)
			}
			if e := clearOwned(context.Background(), c, Lease{code: "123456", token: "abc", replaced: ch}); e != nil || c.cleared != tc.clear {
				t.Fatalf("cleared=%v error=%v", c.cleared, e)
			}
		})
	}
}
