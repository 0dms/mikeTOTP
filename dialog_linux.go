package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
)

const (
	vaultName    = "the desktop keyring"
	shortcutHelp = "Type a shortcut such as CTRL+ALT+2 or F5. Leave it empty for no shortcut."
)

// The dialogs are shown by zenity. Without it, accounts are managed with the
// command line.
var (
	zenity, _       = exec.LookPath("zenity")
	dialogSupported = zenity != ""

	dialogCtx, closeDialog = context.WithCancel(context.Background())
)

// runZenity returns what was entered and whether the user accepted. Nothing
// secret may be in args, which other programs can see.
func runZenity(args ...string) (string, bool) {
	cmd := exec.CommandContext(dialogCtx, zenity, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	defer func() { clear(out.Bytes()) }()
	e := cmd.Run()
	var exit *exec.ExitError
	if e != nil && dialogCtx.Err() == nil && !(errors.As(e, &exit) && exit.ExitCode() == 1) {
		fmt.Fprintln(os.Stderr, "Could not show the window:", e)
	}
	return strings.TrimSuffix(out.String(), "\n"), e == nil
}

// plainText avoids characters that some zenity versions treat as markup.
func plainText(s string) string {
	return strings.NewReplacer("&", "and", "<", "", ">", "", `\`, "").Replace(s)
}

// askAccount cannot fill in earlier values, as zenity has no such option. After
// a problem, empty fields keep them instead.
func askAccount(d dialogSpec, f accountForm, problem string) (accountForm, bool) {
	text := d.info
	if f.shortcut != "" {
		text += "\n\nCurrent shortcut: " + f.shortcut
	}
	if problem != "" {
		text = problem
		if f != (accountForm{}) {
			text += "\n\nFields left empty keep what you entered before."
			if d.fields&fieldShortcut != 0 {
				text += " Enter none for no shortcut."
			}
		}
	}
	args := []string{"--forms", "--title=" + plainText(d.title), "--text=" + plainText(text), "--ok-label=" + d.button, "--cancel-label=Cancel", "--separator=|"}
	if d.fields&fieldName != 0 {
		args = append(args, "--add-entry=Name")
	}
	if d.fields&fieldSecret != 0 {
		args = append(args, "--add-password=Secret key or otpauth:// link")
	}
	if d.fields&fieldShortcut != 0 {
		args = append(args, "--add-entry=Shortcut")
	}
	out, ok := runZenity(args...)
	if !ok {
		return accountForm{}, false
	}
	got := splitForm(out, d.fields)
	if problem != "" {
		keep := func(now *string, before string) {
			if *now == "" {
				*now = before
			}
		}
		keep(&got.name, f.name)
		keep(&got.secret, f.secret)
		keep(&got.shortcut, f.shortcut)
	}
	return got, true
}

// splitForm reads the entered fields. Only the secret, in the middle, can
// contain the separator.
func splitForm(out string, fields int) (f accountForm) {
	if fields&fieldName != 0 {
		f.name, out, _ = strings.Cut(out, "|")
	}
	if fields&fieldShortcut != 0 {
		i := strings.LastIndex(out, "|")
		f.shortcut = out[i+1:]
		out = out[:max(i, 0)]
	}
	if fields&fieldSecret != 0 {
		f.secret = out
	}
	return f
}

func confirmDelete(title, info string) bool {
	return confirmAction(title, info, "Delete", "Cancel")
}

func confirmUpdate(title, info string) bool {
	return confirmAction(title, info, "Install", "Later")
}

func confirmAction(title, info, button, cancel string) bool {
	_, ok := runZenity("--question", "--no-markup", "--default-cancel", "--title="+title, "--text="+title+"\n\n"+info, "--ok-label="+button, "--cancel-label="+cancel)
	return ok
}

// captureShortcut does nothing, as zenity cannot record shortcuts.
func captureShortcut(string) bool { return false }

var aboutOpen atomic.Bool

func showAbout() {
	if !aboutOpen.CompareAndSwap(false, true) {
		return
	}
	go func() { // must not hold up quitting
		defer aboutOpen.Store(false)
		runZenity("--info", "--no-markup", "--title=About MikeTOTP", "--text=MikeTOTP "+versionString()+"\n"+aboutText+"\n\n"+projectURL)
	}()
}
