package main

import (
	"errors"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// Wayland does not let applications send keys to others.
func pasteSupported() bool { return !isWayland() }

type x11Paster struct {
	conn       *xgb.Conn
	root       xproto.Window
	control, v xproto.Keycode
}

func openPaster() (paster, error) {
	if !pasteSupported() {
		return nil, errors.New("pasting is not available on Wayland")
	}
	conn, e := xgb.NewConn()
	if e != nil {
		return nil, e
	}
	p := &x11Paster{conn: conn}
	if e = p.init(); e != nil {
		conn.Close()
		return nil, e
	}
	return p, nil
}

func (p *x11Paster) init() error {
	if e := xtest.Init(p.conn); e != nil {
		return errors.New("the X server does not support XTEST")
	}
	setup := xproto.Setup(p.conn)
	p.root = setup.DefaultScreen(p.conn).Root
	n := int(setup.MaxKeycode) - int(setup.MinKeycode) + 1
	mapping, e := xproto.GetKeyboardMapping(p.conn, setup.MinKeycode, byte(n)).Reply()
	if e != nil {
		return e
	}
	for i, sym := range mapping.Keysyms {
		k := xproto.Keycode(int(setup.MinKeycode) + i/int(mapping.KeysymsPerKeycode))
		if sym == 0xffe3 && p.control == 0 { // XK_Control_L
			p.control = k
		}
		if sym == 'v' && p.v == 0 {
			p.v = k
		}
	}
	if p.control == 0 || p.v == 0 {
		return errors.New("Ctrl+V not found in X11 keyboard map")
	}
	return nil
}

// keysHeld covers every key: the shortcut's own grab lasts until its key is
// released and would swallow the paste.
func (p *x11Paster) keysHeld() (bool, error) {
	r, e := xproto.QueryKeymap(p.conn).Reply()
	if e != nil {
		return false, e
	}
	for _, b := range r.Keys {
		if b != 0 {
			return true, nil
		}
	}
	return false, nil
}

func (p *x11Paster) paste() error {
	var failed error
	for _, k := range []struct {
		event byte
		key   xproto.Keycode
	}{
		{xproto.KeyPress, p.control},
		{xproto.KeyPress, p.v},
		{xproto.KeyRelease, p.v},
		{xproto.KeyRelease, p.control},
	} {
		// Continue after an error so that no key stays pressed.
		if e := xtest.FakeInputChecked(p.conn, k.event, byte(k.key), 0, p.root, 0, 0, 0).Check(); e != nil {
			failed = e
		}
	}
	return failed
}

func (p *x11Paster) close() { p.conn.Close() }
