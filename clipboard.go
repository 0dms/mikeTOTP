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
	until       time.Time // clipboard is cleared
	end         time.Time // code expires
	replaced    <-chan struct{}
}

func (l Lease) lost() bool {
	select {
	case <-l.replaced:
		return true
	default:
		return false
	}
}

// clearOwned intentionally fails closed: never erase if any check fails.
func clearOwned(ctx context.Context, b clipBackend, l Lease) error {
	if l.lost() {
		return nil
	}
	code, token, e := b.read(ctx)
	if e != nil {
		return nil
	}
	if !bytes.Equal([]byte(token), []byte(l.token)) || code != l.code || l.lost() {
		return nil
	}
	return b.clear(ctx)
}
func copyAccount(ctx context.Context, s Store, b clipBackend, name string) (Lease, error) {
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
	code, end, e := pickCode(a, secret, time.Now(), time.Duration(c.MinRemaining)*time.Second)
	if e != nil {
		return Lease{}, e
	}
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
	if time.Now().After(end) {
		return Lease{}, errors.New("code expired before copy; retry")
	}
	writeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	changed, e := b.publish(writeCtx, code, token)
	if e != nil {
		return Lease{}, errors.New("clipboard write failed")
	}
	until := time.Now().Add(time.Duration(c.ClearSeconds) * time.Second)
	if end.Before(until) {
		until = end
	}
	return Lease{code: code, token: token, until: until, end: end, replaced: changed}, nil
}

// expiringSoon is the validity below which a copied code gets a warning sound.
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
	l, e := copyAccount(ctx, s, b, name)
	if e != nil {
		return e
	}
	fmt.Println("TOTP copied to clipboard.")
	t := time.NewTimer(time.Until(l.until))
	defer t.Stop()
	select {
	case <-l.replaced:
		return nil
	case <-ctx.Done():
	case <-t.C:
	}
	return finishLease(s, b, l)
}
