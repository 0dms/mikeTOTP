package main

import (
	"context"
	"errors"
	"time"
)

// Per-account overrides of Config.Paste.
const (
	pasteDefault = "" // follow the global setting
	pasteOn      = "on"
	pasteOff     = "off"
)

// pastes reports whether a's shortcut also pastes the code.
func (c Config) pastes(a Account) bool {
	if a.Paste == pasteDefault {
		return c.Paste
	}
	return a.Paste == pasteOn
}

// anyPastes reports whether at least one shortcut pastes.
func (c Config) anyPastes() bool {
	for _, a := range c.Accounts {
		if a.Hotkey != "" && c.pastes(a) {
			return true
		}
	}
	return false
}

// parsePaste converts a command-line value to an override.
func parsePaste(v string) (string, error) {
	switch v {
	case pasteOn, pasteOff:
		return v, nil
	case "default":
		return pasteDefault, nil
	}
	return "", errors.New("paste must be on, off or default")
}

// paster sends the platform's paste key combination to the focused application.
type paster interface {
	keysHeld() (bool, error) // shortcut keys are still down
	paste() error
	close()
}

const keyReleaseTimeout = 2 * time.Second

// pasteCode pastes the clipboard once the shortcut's keys are released, as they
// would otherwise combine with the paste keys. It does nothing if the code is
// no longer on the clipboard.
func pasteCode(ctx context.Context, p paster, l Lease) error {
	deadline := time.Now().Add(keyReleaseTimeout)
	for {
		held, e := p.keysHeld()
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		if l.lost() || !time.Now().Before(l.until) {
			return errors.New("the code is no longer on the clipboard")
		}
		if !held {
			return p.paste()
		}
		if time.Now().After(deadline) {
			return errors.New("release the shortcut keys sooner")
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func pasteLease(ctx context.Context, l Lease) error {
	p, e := openPaster()
	if e != nil {
		return e
	}
	defer p.close()
	return pasteCode(ctx, p, l)
}
