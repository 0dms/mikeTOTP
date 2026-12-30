package main

import (
	"context"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"golang.design/x/clipboard"
	"os"
	"testing"
	"time"
)

// Run only against a disposable private X server, never your real clipboard.
func TestX11Integration(t *testing.T) {
	if os.Getenv("MIKETOTP_TEST_X11") != "1" {
		t.Skip("requires a disposable X11 display")
	}
	if isWayland() {
		t.Fatal("requires X11")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e := clipboard.Init(); e != nil {
		t.Fatal(e)
	}
	b := systemClip{}
	changed, e := b.publish(ctx, "123456", "test-owner")
	if e != nil {
		t.Fatal(e)
	}
	code, token, e := b.read(ctx)
	if e != nil || code != "123456" || token != "test-owner" {
		t.Fatalf("clipboard roundtrip failed: %v", e)
	}
	if sensitive, e := clipboard.Sensitive(ctx); e != nil || !sensitive {
		t.Fatalf("sensitive marker failed: %v", e)
	}
	if e = clearOwned(ctx, b, Lease{code: "123456", token: "test-owner", replaced: changed}); e != nil {
		t.Fatal(e)
	}
	if got, _ := clipboard.Read(ctx, clipboard.FmtText); string(got) == "123456" {
		t.Fatal("code not cleared")
	}
	changed, e = b.publish(ctx, "789012", "another-owner")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = clipboard.Write(ctx, clipboard.FmtText, []byte("keep me")); e != nil {
		t.Fatal(e)
	}
	if e = clearOwned(ctx, b, Lease{code: "789012", token: "another-owner", replaced: changed}); e != nil {
		t.Fatal(e)
	}
	if got, e := clipboard.Read(ctx, clipboard.FmtText); e != nil || string(got) != "keep me" {
		t.Fatal("replacement erased")
	}
	// Exercise native X11 passive grabs using XTEST only on this disposable display.
	fired := make(chan struct{}, 1)
	if e = registerShortcut(ctx, "CTRL+ALT+9", func() {
		select {
		case fired <- struct{}{}:
		default:
		}
	}); e != nil {
		t.Fatal(e)
	}
	conn, e := xgb.NewConn()
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	if e = xtest.Init(conn); e != nil {
		t.Fatal(e)
	}
	setup := xproto.Setup(conn)
	mapping, e := xproto.GetKeyboardMapping(conn, setup.MinKeycode, byte(int(setup.MaxKeycode)-int(setup.MinKeycode)+1)).Reply()
	if e != nil {
		t.Fatal(e)
	}
	keys := map[xproto.Keysym]byte{}
	for i, sym := range mapping.Keysyms {
		if keys[sym] == 0 {
			keys[sym] = byte(int(setup.MinKeycode) + i/int(mapping.KeysymsPerKeycode))
		}
	}
	seq := []byte{keys[0xffe3], keys[0xffe9], keys['9']}
	for _, k := range seq {
		if k == 0 {
			t.Fatal("expected standard Xvfb keyboard mapping")
		}
		if e = xtest.FakeInputChecked(conn, 2, k, 0, setup.DefaultScreen(conn).Root, 0, 0, 0).Check(); e != nil {
			t.Fatal(e)
		}
	}
	for i := len(seq) - 1; i >= 0; i-- {
		if e = xtest.FakeInputChecked(conn, 3, seq[i], 0, setup.DefaultScreen(conn).Root, 0, 0, 0).Check(); e != nil {
			t.Fatal(e)
		}
	}
	select {
	case <-fired:
	case <-ctx.Done():
		t.Fatal("registered hotkey did not fire")
	}
	// Pasting must press Ctrl+V; observe it with another grab.
	pasted := make(chan struct{}, 1)
	if e = registerShortcut(ctx, "CTRL+V", func() {
		select {
		case pasted <- struct{}{}:
		default:
		}
	}); e != nil {
		t.Fatal(e)
	}
	if e = pasteLease(ctx, Lease{until: time.Now().Add(time.Minute)}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-pasted:
	case <-ctx.Done():
		t.Fatal("Ctrl+V not sent")
	}
}
