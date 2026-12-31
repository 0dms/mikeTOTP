package main

import (
	"github.com/zalando/go-keyring"
	"os"
	"strings"
	"testing"
)

func TestConfigAndMockVault(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	c, e := s.read()
	if e != nil {
		t.Fatal(e)
	}
	a := Account{Name: "university", ID: "0123456789abcdef0123456789abcdef", Algorithm: "SHA1", Digits: 6, Period: 30, Hotkey: "CTRL+ALT+1"}
	c.Accounts = append(c.Accounts, a)
	secret := []byte("EXAMPLE-SECRET-ONLY")
	if e = saveSecret(a.ID, secret); e != nil {
		t.Fatal(e)
	}
	if e = s.write(c); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(s.path())
	if e != nil || strings.Contains(string(data), string(secret)) {
		t.Fatal("config leaked secret")
	}
	got, e := s.read()
	if e != nil || len(got.Accounts) != 1 || got.Accounts[0] != a {
		t.Fatal("config roundtrip failed", e)
	}
	b, e := readSecret(a.ID)
	if e != nil || string(b) != string(secret) {
		t.Fatal("mock vault roundtrip failed", e)
	}
	if e = removeSecret(a.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = readSecret(a.ID); e == nil {
		t.Fatal("mock vault deletion failed")
	}
	c.Accounts = append(c.Accounts, Account{Name: "github", ID: "abcdef0123456789abcdef0123456789", Algorithm: "SHA1", Digits: 6, Period: 30, Hotkey: "alt+ctrl+1"})
	if c.validate() == nil {
		t.Fatal("duplicate hotkey accepted")
	}
}
func TestUpdateToggles(t *testing.T) {
	s := Store{t.TempDir()}
	for _, on := range []bool{true, false} {
		if e := s.update(func(c *Config) {
			c.Sound, c.Popup, c.Refresh, c.NextEarly, c.CheckUpdates, c.Announced = on, on, on, on, on, "v9.0.0"
		}); e != nil {
			t.Fatal(e)
		}
		if c, e := s.read(); e != nil || c.Sound != on || c.Popup != on || c.Refresh != on || c.NextEarly != on || c.CheckUpdates != on || c.Announced != "v9.0.0" || c.ClearSeconds != 20 {
			t.Fatalf("toggles %v not saved: %+v %v", on, c, e)
		}
	}
}
func TestReadsOlderConfig(t *testing.T) {
	s := Store{t.TempDir()}
	old := `{"version":1,"clear_seconds":15,"min_remaining_seconds":2,"accounts":[]}`
	if e := os.WriteFile(s.path(), []byte(old), 0600); e != nil {
		t.Fatal(e)
	}
	if c, e := s.read(); e != nil || c.ClearSeconds != 15 || c.NextEarly || c.CheckUpdates {
		t.Fatalf("%+v %v", c, e)
	}
}
func TestLock(t *testing.T) {
	s := Store{t.TempDir()}
	done, e := s.lock("config")
	if e != nil {
		t.Fatal(e)
	}
	if done2, e := s.lock("config"); e == nil {
		done2()
		t.Fatal("second lock unexpectedly succeeded")
	}
	done()
	done, e = s.lock("config")
	if e != nil {
		t.Fatal(e)
	}
	done()
}
