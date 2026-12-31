package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeItem struct {
	title  string
	titles int
	icons  int
}

func (f *fakeItem) SetTitle(s string) { f.title = s; f.titles++ }
func (f *fakeItem) SetIcon(b []byte)  { f.icons++ }

func TestShortcutLabel(t *testing.T) {
	for _, c := range [][3]string{
		{"", "darwin", ""},
		{"F5", "darwin", "F5"},
		{"CTRL+ALT+SHIFT+SUPER+1", "darwin", "⌃⌥⇧⌘1"},
		{"FN+4", "darwin", "fn 4"},
		{"CTRL+ALT+1", "windows", "Ctrl+Alt+1"},
		{"SHIFT+SUPER+F5", "windows", "Shift+Win+F5"},
		{"SUPER+A", "linux", "Super+A"},
	} {
		if got := shortcutLabel(c[0], c[1]); got != c[2] {
			t.Errorf("%s on %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestRingAt(t *testing.T) {
	const period = 30 * time.Second
	start := time.Unix(3000, 0)
	for _, c := range []struct {
		after time.Duration
		want  ringKey
	}{
		{0, ringKey{ringSteps, false}},
		{15 * time.Second, ringKey{ringSteps / 2, false}},
		{26 * time.Second, ringKey{4, false}},
		{26*time.Second + time.Millisecond, ringKey{4, true}},
		{30*time.Second - time.Millisecond, ringKey{1, true}},
	} {
		if got := ringAt(start.Add(c.after), period); got != c.want {
			t.Errorf("after %v: %+v, want %+v", c.after, got, c.want)
		}
	}
}

func TestRingImage(t *testing.T) {
	im := ringImage(32, 0.25, 0.2, false)
	if im.NRGBAAt(26, 5) != ringColor {
		t.Errorf("first quarter not filled: %v", im.NRGBAAt(26, 5))
	}
	if im.NRGBAAt(5, 5) != ringTrack || im.NRGBAAt(16, 16).A != 0 {
		t.Errorf("wrong rest %v or center %v", im.NRGBAAt(5, 5), im.NRGBAAt(16, 16))
	}
	if ringImage(32, 1, 0.2, true).NRGBAAt(5, 5) != ringWarning {
		t.Error("no warning color")
	}
}

func TestAccountRows(t *testing.T) {
	one, two := &fakeItem{}, &fakeItem{}
	a := &accountRows{}
	a.set([]*accountRow{
		{item: one, name: "one", note: "F5", period: 30 * time.Second},
		{item: two, name: "two", period: 60 * time.Second},
	})
	if one.icons != 1 || two.icons != 1 || one.titles != 0 {
		t.Fatalf("%+v %+v", one, two)
	}
	a.setCopied("one", time.Now().Add(12*time.Second))
	if !strings.HasSuffix(one.title, "Copied · 12 s") || two.titles != 0 {
		t.Fatalf("%q %q", one.title, two.title)
	}
	a.refresh(time.Now().Add(5 * time.Second))
	if !strings.HasSuffix(one.title, "Copied · 7 s") {
		t.Fatalf("not counting down: %q", one.title)
	}
	a.refresh(time.Now().Add(13 * time.Second))
	if !strings.HasSuffix(one.title, "F5") {
		t.Fatalf("note not restored: %q", one.title)
	}
	// The next code, copied early
	a.setCopied("one", time.Now().Add(32*time.Second))
	if !strings.HasSuffix(one.title, "Copied · 30 s") {
		t.Fatalf("more than the period: %q", one.title)
	}
	a.set(nil)
	n := one.titles
	a.setCopied("one", time.Now().Add(time.Second))
	if one.titles != n {
		t.Fatal("removed item changed")
	}
}

func TestAccountRowsRefreshWhenOpened(t *testing.T) {
	item := &fakeItem{}
	row := &accountRow{item: item, name: "one", period: 30 * time.Second}
	a := &accountRows{rows: []*accountRow{row}}
	ctx, cancel := context.WithCancel(context.Background())
	opened, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); a.run(ctx, opened) }()
	time.Sleep(1200 * time.Millisecond)
	a.mu.Lock()
	closed := item.icons
	a.mu.Unlock()
	opened <- struct{}{}
	cancel()
	<-done
	if closed != 0 || item.icons == 0 {
		t.Fatalf("%d updates while closed, %d after opening", closed, item.icons)
	}
}
