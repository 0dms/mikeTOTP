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

func TestShouldRefresh(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, tc := range []struct {
		end, until time.Duration
		want       bool
	}{
		{3 * time.Second, 3 * time.Second, true},
		{4 * time.Second, 4 * time.Second, false},
		{30 * time.Second, 20 * time.Second, false},
		{3 * time.Second, time.Second, false}, // cleared before it expires
	} {
		if got := shouldRefresh(now, Lease{end: now.Add(tc.end), until: now.Add(tc.until)}); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func TestCopyReplacesOnlyOwnedCode(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	c, e := s.read()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.storeNew(c, Account{Name: "test", Algorithm: "SHA1", Digits: 6, Period: 30}, "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"); e != nil {
		t.Fatal(e)
	}
	old := &Lease{code: "123456", token: "abc"}
	b := &fakeClip{code: "123456", token: "abc"}
	if _, e := copyAccount(context.Background(), s, b, "test", old); e != nil || b.published != 1 {
		t.Fatalf("owned code not replaced: %v", e)
	}
	// A timer that fires early must not copy the expiring code again.
	early := &Lease{code: "123456", token: "abc", end: time.Now().Truncate(30 * time.Second).Add(30 * time.Second)}
	b = &fakeClip{code: "123456", token: "abc"}
	if l, e := copyAccount(context.Background(), s, b, "test", early); e != nil || !l.end.After(early.end) {
		t.Fatalf("old code repeated until %v: %v", l.end, e)
	}
	b = &fakeClip{code: "something else"}
	if _, e := copyAccount(context.Background(), s, b, "test", old); !errors.Is(e, errNotOwned) || b.published != 0 {
		t.Fatalf("overwrote another clipboard: %v", e)
	}
	l, e := copyAccount(context.Background(), s, b, "test", nil)
	if e != nil || b.published != 1 {
		t.Fatalf("normal copy failed: %v", e)
	}
	if left := time.Until(l.end); left > 30*time.Second {
		t.Fatalf("next code copied early: valid for %v", left)
	}
}
