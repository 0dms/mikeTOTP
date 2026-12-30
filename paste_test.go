package main

import (
	"context"
	"testing"
	"time"
)

func TestPasteOverride(t *testing.T) {
	for _, tc := range []struct {
		global   bool
		override string
		want     bool
	}{
		{false, pasteDefault, false}, {true, pasteDefault, true},
		{false, pasteOn, true}, {true, pasteOff, false},
	} {
		c := Config{Paste: tc.global}
		a := Account{Hotkey: "F5", Paste: tc.override}
		c.Accounts = []Account{a}
		if c.pastes(a) != tc.want || c.anyPastes() != tc.want {
			t.Errorf("%+v: got %v", tc, c.pastes(a))
		}
	}
}

func TestPasteCommand(t *testing.T) {
	s := Store{t.TempDir()}
	a := Account{Name: "github", ID: "0123456789abcdef0123456789abcdef", Algorithm: "SHA1", Digits: 6, Period: 30}
	if e := s.update(func(c *Config) { c.Accounts = []Account{a} }); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		args     []string
		ok       bool
		global   bool
		override string
	}{
		{[]string{"off"}, true, false, ""},
		{[]string{"github", "off"}, true, false, "off"},
		{[]string{"github", "maybe"}, false, false, "off"},
		{[]string{"other", "off"}, false, false, "off"},
		{[]string{"default"}, false, false, "off"},
		{[]string{}, false, false, "off"},
		{[]string{"GitHub", "default"}, true, false, ""},
	} {
		e := setPaste(s, tc.args)
		c, re := s.read()
		if (e == nil) != tc.ok || re != nil || c.Paste != tc.global || c.Accounts[0].Paste != tc.override {
			t.Errorf("%v: %v %+v %v", tc.args, e, c, re)
		}
	}
	if e := s.update(func(c *Config) { c.Accounts[0].Paste = "maybe" }); e == nil {
		t.Error("invalid override accepted")
	}
}

type fakePaster struct {
	held   int // polls until the keys are released
	pasted int
}

func (f *fakePaster) keysHeld() (bool, error) { f.held--; return f.held >= 0, nil }
func (f *fakePaster) paste() error            { f.pasted++; return nil }
func (f *fakePaster) close()                  {}

func TestPasteCode(t *testing.T) {
	gone := make(chan struct{})
	close(gone)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	later := time.Now().Add(time.Minute)
	for _, tc := range []struct {
		name string
		ctx  context.Context
		l    Lease
		held int
		want int
	}{
		{"released", context.Background(), Lease{until: later}, 0, 1},
		{"released later", context.Background(), Lease{until: later}, 3, 1},
		{"never released", context.Background(), Lease{until: later}, 1 << 30, 0},
		{"clipboard replaced", context.Background(), Lease{until: later, replaced: gone}, 0, 0},
		{"expired", context.Background(), Lease{until: time.Now()}, 0, 0},
		{"quitting", cancelled, Lease{until: later}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &fakePaster{held: tc.held}
			if e := pasteCode(tc.ctx, p, tc.l); p.pasted != tc.want || (e == nil) != (tc.want == 1) {
				t.Fatalf("pasted=%d error=%v", p.pasted, e)
			}
		})
	}
}
