package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeZenity prints answer, records its arguments and exits with status.
func fakeZenity(t *testing.T, answer, status string) (args func() string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + dir + "/args'\nprintf '%s\\n' '" + answer + "'\nexit " + status + "\n"
	path := filepath.Join(dir, "zenity")
	if e := os.WriteFile(path, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	old := zenity
	zenity = path
	t.Cleanup(func() { zenity = old })
	return func() string { b, _ := os.ReadFile(dir + "/args"); return string(b) }
}

func TestAccountWindow(t *testing.T) {
	all := dialogSpec{"Add account", "Info", "Add", fieldName | fieldSecret | fieldShortcut}
	secretOnly := dialogSpec{"Replace", "Info", "Replace", fieldSecret}
	before := accountForm{"github", "TOPSECRET", "ctrl+x"}
	for _, c := range []struct {
		d       dialogSpec
		in      accountForm
		problem string
		answer  string
		want    accountForm
	}{
		{all, accountForm{}, "", "a|b|c", accountForm{"a", "b", "c"}},
		{all, accountForm{}, "", "a|otpauth://totp/x|y?secret=b|", accountForm{"a", "otpauth://totp/x|y?secret=b", ""}},
		{all, accountForm{}, "", "||", accountForm{}},
		{all, before, "Wrong shortcut", "||F5", accountForm{"github", "TOPSECRET", "F5"}},
		{dialogSpec{"Add", "Info", "Add", fieldName | fieldShortcut}, accountForm{name: "github"}, "", "|F5", accountForm{name: "github", shortcut: "F5"}},
		{secretOnly, accountForm{}, "", "x|y", accountForm{secret: "x|y"}},
		{dialogSpec{"Change", "Info", "Save", fieldShortcut}, accountForm{shortcut: "F5"}, "", "", accountForm{}},
	} {
		args := fakeZenity(t, c.answer, "0")
		got, ok := askAccount(c.d, c.in, c.problem)
		if !ok || got != c.want {
			t.Errorf("%q: got %+v %v, want %+v", c.answer, got, ok, c.want)
		}
		if a := args(); a == "" || (c.in.secret != "" && strings.Contains(a, c.in.secret)) {
			t.Errorf("bad arguments (or they reveal the secret): %q", a)
		}
	}
	fakeZenity(t, "a|b|c", "1")
	if got, ok := askAccount(all, before, ""); ok || got != (accountForm{}) {
		t.Error("cancelled window returned values")
	}
	if confirmDelete("Delete?", "Info") {
		t.Error("cancel confirmed")
	}
	if askChoice("New version", "Info", "Install", "Later") {
		t.Error("later installs")
	}
	args := fakeZenity(t, "", "0")
	if !confirmDelete("Delete?", "Info") || !strings.Contains(args(), "--ok-label=Delete\n--cancel-label=Cancel\n") {
		t.Errorf("not confirmed: %q", args())
	}
	if !askChoice("New version", "Info", "Install", "Later") || !strings.Contains(args(), "--ok-label=Install\n--cancel-label=Later\n") {
		t.Errorf("not installed: %q", args())
	}
}
