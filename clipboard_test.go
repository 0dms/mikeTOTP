package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type fakeClip struct {
	code, token string
	err         error
	cleared     bool
	published   int
}

func (f *fakeClip) publish(context.Context, string, string) (<-chan struct{}, error) {
	f.published++
	return nil, nil
}
func (f *fakeClip) read(context.Context) (string, string, error) { return f.code, f.token, f.err }
func (f *fakeClip) clear(context.Context) error                  { f.cleared = true; return nil }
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

func TestCopyAccount(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	c, e := s.read()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.storeNew(c, Account{Name: "test", Algorithm: "SHA1", Digits: 6, Period: 30}, "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"); e != nil {
		t.Fatal(e)
	}
	b := &fakeClip{code: "something else"}
	l, e := copyAccount(context.Background(), s, b, "test")
	if e != nil || b.published != 1 {
		t.Fatalf("normal copy failed: %v", e)
	}
	if left := time.Until(l.end); left > 30*time.Second {
		t.Fatalf("next code copied early: valid for %v", left)
	}
}
