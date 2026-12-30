package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gofrs/flock"
	"github.com/zalando/go-keyring"
)

const service = "mikeTOTP"

var nameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
var idRE = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Config struct {
	Version      int       `json:"version"`
	ClearSeconds int       `json:"clear_seconds"`
	MinRemaining int       `json:"min_remaining_seconds"`
	Sound        bool      `json:"sound,omitempty"`
	Popup        bool      `json:"popup,omitempty"`
	Paste        bool      `json:"paste,omitempty"` // shortcuts also paste
	Accounts     []Account `json:"accounts"`
}
type Store struct{ dir string }

func store() (Store, error) {
	root, e := os.UserConfigDir()
	if e != nil {
		return Store{}, e
	}
	s := Store{filepath.Join(root, "mikeTOTP")}
	if e = os.MkdirAll(s.dir, 0700); e != nil {
		return Store{}, e
	}
	return s, nil
}
func (s Store) path() string { return filepath.Join(s.dir, "config.json") }
func (s Store) lock(name string) (func(), error) {
	l := flock.New(filepath.Join(s.dir, name+".lock"))
	ok, e := l.TryLock()
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, errors.New("another mikeTOTP operation is running; try again")
	}
	return func() { _ = l.Close() }, nil
}
func (s Store) read() (Config, error) {
	c := Config{Version: 1, ClearSeconds: 20, MinRemaining: 2, Accounts: []Account{}}
	data, e := os.ReadFile(s.path())
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	if e = json.Unmarshal(data, &c); e != nil {
		return c, errors.New("invalid config JSON")
	}
	if e = c.validate(); e != nil {
		return c, e
	}
	return c, nil
}
func (c Config) validate() error {
	if c.Version != 1 || c.ClearSeconds < 1 || c.ClearSeconds > 300 || c.MinRemaining < 0 || c.MinRemaining > 9 {
		return errors.New("invalid config version or timing settings")
	}
	names := map[string]bool{}
	ids := map[string]bool{}
	keys := map[string]bool{}
	for _, a := range c.Accounts {
		n := strings.ToLower(a.Name)
		if !nameRE.MatchString(a.Name) || !idRE.MatchString(a.ID) || names[n] || ids[a.ID] {
			return errors.New("invalid or duplicate account name/ID")
		}
		names[n] = true
		ids[a.ID] = true
		if e := validateOTP(a); e != nil {
			return e
		}
		if a.Paste != pasteDefault && a.Paste != pasteOn && a.Paste != pasteOff {
			return errors.New("invalid account paste setting")
		}
		if a.Hotkey != "" {
			k, e := normalizeHotkey(a.Hotkey)
			if e != nil {
				return e
			}
			if keys[k] {
				return fmt.Errorf("duplicate shortcut: %s", k)
			}
			keys[k] = true
		}
	}
	return nil
}
func (s Store) write(c Config) error {
	if e := c.validate(); e != nil {
		return e
	}
	data, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(s.dir, ".config-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(append(data, '\n')); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), s.path())
}
func (s Store) update(f func(*Config)) error {
	unlock, e := s.lock("config")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return e
	}
	f(&c)
	return s.write(c)
}
func (c Config) find(name string) (int, error) {
	if name == "" && len(c.Accounts) == 1 {
		return 0, nil
	}
	for i, a := range c.Accounts {
		if strings.EqualFold(a.Name, name) {
			return i, nil
		}
	}
	return -1, errors.New("account not found; run mikeTOTP list")
}
func randomID() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}
func saveSecret(id string, b []byte) error {
	if e := keyring.Set(service, id, hex.EncodeToString(b)); e != nil {
		return errors.New("system credential vault refused the write")
	}
	return nil
}
func readSecret(id string) ([]byte, error) {
	s, e := keyring.Get(service, id)
	if e != nil {
		return nil, errors.New("cannot read secret from system credential vault (missing or locked)")
	}
	b, e := hex.DecodeString(s)
	if e != nil || len(b) < 10 {
		return nil, errors.New("invalid stored secret")
	}
	return b, nil
}
func removeSecret(id string) error {
	e := keyring.Delete(service, id)
	if e != nil && !errors.Is(e, keyring.ErrNotFound) {
		return errors.New("cannot delete secret from system credential vault")
	}
	return nil
}
