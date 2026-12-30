package main

import (
	"testing"

	"github.com/zalando/go-keyring"
)

func TestAddFromForm(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	const secret = "GEZD GNBV GY3T QOJQ GEZD GNBV GY3T QOJQ"
	a, e := s.addFromForm(accountForm{" github ", secret, "ctrl+alt+shift+8"})
	if e != nil {
		t.Fatal(e)
	}
	if b, e := readSecret(a.ID); e != nil || string(b) != "12345678901234567890" {
		t.Fatal("secret not stored", e)
	}
	for _, f := range []accountForm{
		{"", secret, ""},
		{"two words", secret, ""},
		{"GitHub", secret, ""},
		{"new", "", ""},
		{"new", "not base32!", ""},
		{"new", secret, "T"},
		{"new", secret, "SHIFT+CTRL+ALT+8"},
	} {
		if _, e := s.addFromForm(f); e == nil {
			t.Errorf("accepted name %q shortcut %q", f.name, f.shortcut)
		}
	}
	uri := "otpauth://totp/Example?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&digits=8"
	if a, e = s.addFromForm(accountForm{"uri", uri, ""}); e != nil || a.Digits != 8 {
		t.Fatal("URI not accepted", e)
	}
	if c, e := s.read(); e != nil || len(c.Accounts) != 2 || c.Accounts[0].Hotkey != "CTRL+ALT+SHIFT+8" {
		t.Fatalf("%+v %v", c.Accounts, e)
	}
}

func TestManageAccounts(t *testing.T) {
	keyring.MockInit()
	s := Store{t.TempDir()}
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	one, e := s.addFromForm(accountForm{"one", secret, "CTRL+ALT+SHIFT+7"})
	if e != nil {
		t.Fatal(e)
	}
	two, e := s.addFromForm(accountForm{"two", "otpauth://totp/x?secret=" + secret + "&digits=8", ""})
	if e != nil {
		t.Fatal(e)
	}
	get := func(name string) Account {
		c, e := s.read()
		if e != nil {
			t.Fatal(e)
		}
		i, e := c.find(name)
		if e != nil {
			t.Fatal(e)
		}
		return c.Accounts[i]
	}
	// Shortcut
	if _, e = s.setShortcut(two.ID, "shift+alt+ctrl+7"); e == nil {
		t.Fatal("duplicate shortcut accepted")
	}
	if _, e = s.setShortcut(one.ID, "CTRL+ALT+SHIFT+7"); e != nil {
		t.Fatal("own shortcut rejected", e)
	}
	if _, e = s.setShortcut(one.ID, ""); e != nil || get("one").Hotkey != "" {
		t.Fatal("shortcut not removed", e)
	}
	if _, e = s.setShortcut(two.ID, "ctrl+alt+shift+7"); e != nil || get("two").Hotkey != "CTRL+ALT+SHIFT+7" {
		t.Fatal("shortcut not changed", e)
	}
	// Secret
	if s.replaceSecret(two.ID, "bad!") == nil || get("two").ID != two.ID {
		t.Fatal("bad secret accepted")
	}
	if e = s.replaceSecret(two.ID, "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"); e != nil {
		t.Fatal(e)
	}
	now := get("two")
	if b, e := readSecret(now.ID); e != nil || string(b) != "abcdefghijklmnopqrst" || now.Digits != 8 || now.Hotkey == "" {
		t.Fatalf("secret not replaced: %+v %v", now, e)
	}
	if _, e = readSecret(two.ID); e == nil {
		t.Fatal("old secret kept")
	}
	if e = s.replaceSecret(now.ID, "otpauth://totp/x?secret="+secret); e != nil || get("two").Digits != 6 {
		t.Fatal("link parameters not applied", e)
	}
	// Delete
	if e = s.deleteAccount(one.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = readSecret(one.ID); e == nil || s.deleteAccount(one.ID) == nil {
		t.Fatal("account not deleted")
	}
	if c, _ := s.read(); len(c.Accounts) != 1 {
		t.Fatal("wrong accounts left")
	}
}
