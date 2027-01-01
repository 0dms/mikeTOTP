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
		text += "\n\n" + tr("Current shortcut: %s", f.shortcut)
	}
	if f.name != "" && problem == "" {
		text += "\n\n" + tr("Suggested name: %s. Leave the name empty to use it.", f.name)
	}
	if problem != "" {
		text = problem
		if f != (accountForm{}) {
			text += "\n\n" + tr("Fields left empty keep what you entered before.")
			if d.fields&fieldShortcut != 0 {
				text += " " + tr("Enter none for no shortcut.")
			}
		}
	}
	args := []string{"--forms", "--title=" + plainText(d.title), "--text=" + plainText(text), "--ok-label=" + d.button, "--cancel-label=" + tr("Cancel"), "--separator=|"}
	if d.fields&fieldName != 0 {
		args = append(args, "--add-entry="+tr("Name"))
	}
	if d.fields&fieldSecret != 0 {
		args = append(args, "--add-password="+tr("Secret key or otpauth:// link"))
	}
	if d.fields&fieldShortcut != 0 {
		args = append(args, "--add-entry="+tr("Shortcut"))
	}
	out, ok := runZenity(args...)
	if !ok {
		return accountForm{}, false
	}
	got := splitForm(out, d.fields)
	if got.name == "" {
		got.name = f.name
	}
	if problem != "" {
		keep := func(now *string, before string) {
			if *now == "" {
				*now = before
			}
		}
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
	return askChoice(title, info, tr("Delete"), tr("Cancel"))
}

// pickImage returns the image file the user chooses, if any.
func pickImage() (string, bool) {
	return runZenity("--file-selection", "--title="+tr("Choose an image of the QR code"), "--file-filter=*.png *.PNG *.jpg *.JPG *.jpeg *.JPEG *.gif *.GIF")
}

// askChoice asks a question; cancel is the default.
func askChoice(title, info, button, cancel string) bool {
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
		runZenity("--info", "--no-markup", "--title="+tr("About MikeTOTP"), "--text=MikeTOTP "+versionString()+"\n"+tr(aboutText)+"\n\n"+projectURL)
	}()
}
