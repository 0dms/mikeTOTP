package main

import (
	"context"
	"fmt"
	"os"
	"sync"

	"fyne.io/systray"
)

// statusLine is the disabled first menu item. Its text survives menu rebuilds.
type statusLine struct {
	mu   sync.Mutex
	item *systray.MenuItem
	text string
}

func (l *statusLine) SetTitle(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text = text
	if l.item != nil {
		l.item.SetTitle(text)
	}
}

const menuHint = "Click an account to copy its code"

// replaceHint shows the hint only if there are accounts to click.
func (l *statusLine) replaceHint(accounts bool) {
	l.mu.Lock()
	text := l.text
	l.mu.Unlock()
	switch {
	case !accounts && text == tr(menuHint):
		l.SetTitle("mikeTOTP")
	case accounts && text == "mikeTOTP":
		l.SetTitle(tr(menuHint))
	}
}

func (l *statusLine) attach(item *systray.MenuItem) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.item = item
	item.SetTitle(l.text)
	item.Disable()
}

// shortcutSet keeps the registered shortcuts in step with the accounts. The
// account is looked up when a shortcut fires, so one that only moves to another
// account stays registered.
type shortcutSet struct {
	register func(context.Context, string, func()) error
	fire     func(name string)
	capture  func(shortcut string) bool // optional: takes the press instead

	mu      sync.Mutex
	names   map[string]string
	cancels map[string]context.CancelFunc // used only by update
}

func newShortcutSet(register func(context.Context, string, func()) error, fire func(string)) *shortcutSet {
	return &shortcutSet{register: register, fire: fire, names: map[string]string{}, cancels: map[string]context.CancelFunc{}}
}

// update returns the names of accounts whose shortcut could not be registered.
func (s *shortcutSet) update(ctx context.Context, accounts []Account) map[string]bool {
	names := map[string]string{}
	for _, a := range accounts {
		if k, e := normalizeHotkey(a.Hotkey); e == nil && k != "" {
			names[k] = a.Name
		}
	}
	s.mu.Lock()
	s.names = names
	s.mu.Unlock()
	for k, cancel := range s.cancels {
		if _, keep := names[k]; !keep {
			cancel()
			delete(s.cancels, k)
		}
	}
	failed := map[string]bool{}
	for k, name := range names {
		if s.cancels[k] != nil {
			continue
		}
		keyCtx, cancel := context.WithCancel(ctx)
		if e := s.register(keyCtx, k, func() { s.pressed(k) }); e != nil {
			cancel()
			failed[name] = true
			fmt.Fprintln(os.Stderr, "Shortcut unavailable for", name, ":", e)
			continue
		}
		s.cancels[k] = cancel
	}
	return failed
}

func (s *shortcutSet) pressed(shortcut string) {
	if s.capture != nil && s.capture(shortcut) {
		return
	}
	s.mu.Lock()
	name, ok := s.names[shortcut]
	s.mu.Unlock()
	if ok {
		s.fire(name)
	}
}
