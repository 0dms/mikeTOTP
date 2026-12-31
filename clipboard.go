package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"golang.design/x/clipboard"
)

var ownershipFormat = clipboard.Register("application/x-miketotp-ownership")
var sensitiveFormat = clipboard.Register(sensitiveName())

func sensitiveName() string {
	switch runtime.GOOS {
	case "windows":
		return "ExcludeClipboardContentFromMonitorProcessing"
	case "darwin":
		return "org.nspasteboard.ConcealedType"
	default:
		return "x-kde-passwordManagerHint"
	}
}

type clipBackend interface {
	publish(context.Context, string, string) (<-chan struct{}, error)
	read(context.Context) (string, string, error)
	clear(context.Context) error
}
type systemClip struct{}

func (systemClip) publish(ctx context.Context, code, token string) (<-chan struct{}, error) {
	return clipboard.WriteAll(ctx, clipboard.Item{Format: clipboard.FmtText, Bytes: []byte(code)}, clipboard.Item{Format: ownershipFormat, Bytes: []byte(token)}, clipboard.Item{Format: sensitiveFormat, Bytes: []byte("secret")})
}
func (systemClip) read(ctx context.Context) (string, string, error) {
	token, e := clipboard.Read(ctx, ownershipFormat)
	if e != nil {
		return "", "", e
	}
	b, e := clipboard.Read(ctx, clipboard.FmtText)
	if e != nil {
		return "", "", e
	}
	again, e := clipboard.Read(ctx, ownershipFormat)
	if e != nil || !bytes.Equal(token, again) {
		return "", "", errors.New("clipboard changed while reading")
	}
	return string(b), string(token), nil
}
func (systemClip) clear(ctx context.Context) error {
	_, e := clipboard.Write(ctx, clipboard.FmtText, []byte(""))
	return e
}

type Lease struct {
	code, token string
	until       time.Time     // clipboard is cleared
	end         time.Time     // code expires
	period      time.Duration // full validity of a code
	replaced    <-chan struct{}
	refresh     bool // copy a new code at until instead of clearing
}

var errNotOwned = errors.New("clipboard no longer holds the copied code")

func (l Lease) lost() bool {
	select {
	case <-l.replaced:
		return true
	default:
		return false
	}
}

// owned reports whether the clipboard still holds l. It fails closed: any
// failed check counts as not owned.
func owned(ctx context.Context, b clipBackend, l Lease) bool {
	if l.lost() {
		return false
	}
	code, token, e := b.read(ctx)
	return e == nil && token == l.token && code == l.code && !l.lost()
}

// clearOwned never erases a clipboard that is not known to hold l.
func clearOwned(ctx context.Context, b clipBackend, l Lease) error {
	if !owned(ctx, b, l) {
		return nil
	}
	return b.clear(ctx)
}

// copyAccount copies a code for the named account. If old is not nil, it only
// replaces that lease and returns errNotOwned if the clipboard has changed.
func copyAccount(ctx context.Context, s Store, b clipBackend, name string, old *Lease) (Lease, error) {
	// Read the latest configuration on every activation.
	c, e := s.read()
	if e != nil {
		return Lease{}, e
	}
	idx, e := c.find(name)
	if e != nil {
		return Lease{}, e
	}
	a := c.Accounts[idx]
	secret, e := readSecret(a.ID)
	if e != nil {
		return Lease{}, e
	}
	defer clear(secret)
	token, e := randomID()
	if e != nil {
		return Lease{}, e
	}
	unlock, e := s.lock("clipboard")
	if e != nil {
		return Lease{}, e
	}
	defer unlock()
	if e := ctx.Err(); e != nil {
		return Lease{}, e
	}
	writeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if old != nil && !owned(writeCtx, b, *old) {
		return Lease{}, errNotOwned
	}
	// Computed last, so that it is not outdated when it is copied.
	at := time.Now()
	if old != nil && at.Before(old.end) {
		at = old.end // the timer was slightly early; never repeat the old code
	}
	code, end, e := pickCode(a, secret, at, c.NextEarly)
	if e != nil {
		return Lease{}, e
	}
	changed, e := b.publish(writeCtx, code, token)
	if e != nil {
		return Lease{}, errors.New("clipboard write failed")
	}
	now := time.Now()
	until := now.Add(time.Duration(c.ClearSeconds) * time.Second)
	if end.Before(until) {
		until = end
	}
	l := Lease{code: code, token: token, until: until, end: end, replaced: changed}
	l.period = time.Duration(a.Period) * time.Second
	l.refresh = c.Refresh && shouldRefresh(now, l)
	return l, nil
}

// shouldRefresh reports whether a code copied at now expires too soon to be
// useful. A shorter clipboard timeout still wins: then the code is just cleared.
func shouldRefresh(now time.Time, l Lease) bool {
	return l.end.Sub(now) < expiringSoon && !l.until.Before(l.end)
}

// expiringSoon is the validity below which a copied code gets a warning sound
// and, if enabled, is replaced by a new code when it expires.
const expiringSoon = 4 * time.Second

// copiedSound returns the sound for a code copied at now. It depends on when the
// code itself expires, not on when the clipboard is cleared.
func copiedSound(now time.Time, l Lease) string {
	if l.end.Sub(now) < expiringSoon {
		return soundExpiring
	}
	return soundCopied
}

func finishLease(s Store, b clipBackend, l Lease) error {
	unlock, e := s.lock("clipboard")
	if e != nil {
		return e
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return clearOwned(ctx, b, l)
}
func copyCLI(ctx context.Context, s Store, name string) error {
	if e := clipboard.Init(); e != nil {
		return fmt.Errorf("clipboard unavailable in this session: %w", e)
	}
	b := systemClip{}
	l, e := copyAccount(ctx, s, b, name, nil)
	if e != nil {
		return e
	}
	fmt.Println("TOTP copied to clipboard.")
	for {
		t := time.NewTimer(time.Until(l.until))
		select {
		case <-l.replaced:
			t.Stop()
			return nil
		case <-ctx.Done():
			t.Stop()
			return finishLease(s, b, l)
		case <-t.C:
		}
		if !l.refresh {
			return finishLease(s, b, l)
		}
		next, e := copyAccount(ctx, s, b, name, &l)
		if errors.Is(e, errNotOwned) {
			return nil
		}
		if e != nil {
			return errors.Join(e, finishLease(s, b, l))
		}
		l = next
		fmt.Println("That code expired; a new one was copied.")
	}
}
