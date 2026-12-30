package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type accountForm struct{ name, secret, shortcut string }

// Rows of an account dialog.
const (
	fieldName = 1 << iota
	fieldSecret
	fieldShortcut
)

type dialogSpec struct {
	title, info, button string
	fields              int
}

// addFromForm validates and stores an account entered in the dialog.
func (s Store) addFromForm(f accountForm) (Account, error) {
	a := Account{Name: strings.TrimSpace(f.name), Algorithm: "SHA1", Digits: 6, Period: 30}
	if !nameRE.MatchString(a.Name) {
		return a, errors.New("Enter a name using letters, digits, dot, dash or underscore, without spaces.")
	}
	if strings.TrimSpace(f.secret) == "" {
		return a, errors.New("Enter the secret key or otpauth:// link.")
	}
	var e error
	if a.Hotkey, e = normalizeHotkey(f.shortcut); e != nil {
		return a, e
	}
	if e = checkSystemShortcut(a.Hotkey); e != nil {
		return a, e
	}
	unlock, e := s.lock("config")
	if e != nil {
		return a, e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return a, e
	}
	if e = c.checkNew(a); e != nil {
		return a, e
	}
	return s.storeNew(c, a, f.secret)
}

// checkNew rejects an account whose name or shortcut is taken.
func (c Config) checkNew(a Account) error {
	for _, other := range c.Accounts {
		if strings.EqualFold(other.Name, a.Name) {
			return errors.New("account already exists")
		}
		if a.Hotkey != "" && other.Hotkey == a.Hotkey {
			return errors.New(a.Hotkey + " is already used by account " + other.Name)
		}
	}
	return nil
}

// change applies f to the account with this ID and saves the configuration.
func (s Store) change(id string, f func(c *Config, i int) error) error {
	unlock, e := s.lock("config")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return e
	}
	i := slices.IndexFunc(c.Accounts, func(a Account) bool { return a.ID == id })
	if i < 0 {
		return errors.New("this account no longer exists")
	}
	if e = f(&c, i); e != nil {
		return e
	}
	return s.write(c)
}

// setShortcut changes the shortcut; an empty one removes it.
func (s Store) setShortcut(id, shortcut string) (string, error) {
	k, e := normalizeHotkey(shortcut)
	if e != nil {
		return "", e
	}
	if e = checkSystemShortcut(k); e != nil {
		return "", e
	}
	return k, s.change(id, func(c *Config, i int) error {
		for j, other := range c.Accounts {
			if j != i && k != "" && other.Hotkey == k {
				return errors.New(k + " is already used by account " + other.Name)
			}
		}
		c.Accounts[i].Hotkey = k
		return nil
	})
}

// replaceSecret stores the new secret under a new ID, so the old one stays
// usable until the configuration has been saved.
func (s Store) replaceSecret(id, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("Enter the new secret key or otpauth:// link.")
	}
	newID, e := randomID()
	if e != nil {
		return e
	}
	saved := false
	e = s.change(id, func(c *Config, i int) error {
		a := c.Accounts[i]
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "otpauth://") {
			// A link describes all parameters; do not mix in the old ones.
			a.Algorithm, a.Digits, a.Period = "SHA1", 6, 30
		}
		a, secret, e := parseInput(raw, a)
		if e != nil {
			return e
		}
		defer clear(secret)
		a.ID = newID
		c.Accounts[i] = a
		if e = saveSecret(newID, secret); e != nil {
			return e
		}
		saved = true
		return nil
	})
	if e != nil {
		if saved {
			_ = removeSecret(newID)
		}
		return e
	}
	if e = removeSecret(id); e != nil {
		return fmt.Errorf("the new key works, but the old one is still in the credential vault: %w", e)
	}
	return nil
}

func (s Store) deleteAccount(id string) error {
	return s.change(id, func(c *Config, i int) error {
		if e := removeSecret(id); e != nil {
			return e
		}
		c.Accounts = slices.Delete(c.Accounts, i, i+1)
		return nil
	})
}
