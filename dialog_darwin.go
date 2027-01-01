package main

/*
#include <stdlib.h>
#include <string.h>
int askAccount(const char *title, const char *info, const char *button, int fields, char **name, char **secret, char **shortcut, const char *error);
int confirmAction(const char *title, const char *info, const char *button, const char *cancel, int destructive);
void setLabels(char **labels);
void closeDialog(void);
void showAbout(const char *version, const char *build, const char *info, const char *link);
int captureShortcut(const char *shortcut);
char *shortcutName(int code, unsigned long flags);
static void wipe(char *s) { memset_s(s, strlen(s), 0, strlen(s)); free(s); }
*/
import "C"
import (
	"strings"
	"sync"
	"unsafe"
)

const (
	dialogSupported = true
	vaultName       = "your Keychain"
	shortcutHelp    = "Press the keys you want, such as Control-Option-2 or F5. Leave it empty for no shortcut."
)

// setLabels gives the windows their fixed texts, which they keep.
var setLabels = sync.OnceFunc(func() {
	labels := [...]*C.char{
		C.CString(tr("Cancel")), C.CString(tr("Name")), C.CString(tr("Secret")), C.CString(tr("Shortcut")),
		C.CString(tr("Secret key or otpauth:// link")), C.CString(tr("Click, then press the keys")),
		C.CString(tr("View on GitHub")),
	}
	C.setLabels(&labels[0])
})

// askAccount shows d filled with f and an optional problem to correct.
// It returns false if the user cancelled.
func askAccount(d dialogSpec, f accountForm, problem string) (accountForm, bool) {
	setLabels()
	in := [3]*C.char{C.CString(f.name), C.CString(f.secret), C.CString(f.shortcut)}
	text := [4]*C.char{C.CString(d.title), C.CString(d.info), C.CString(d.button), C.CString(problem)}
	defer func() {
		for _, s := range text {
			C.free(unsafe.Pointer(s))
		}
	}()
	name, secret, shortcut := in[0], in[1], in[2]
	ok := C.askAccount(text[0], text[1], text[2], C.int(d.fields), &name, &secret, &shortcut, text[3]) != 0
	for _, s := range in {
		C.wipe(s)
	}
	if !ok {
		return accountForm{}, false
	}
	out := accountForm{C.GoString(name), C.GoString(secret), C.GoString(shortcut)}
	for _, s := range []*C.char{name, secret, shortcut} {
		C.wipe(s)
	}
	return out, true
}

func confirmDelete(title, info string) bool {
	return confirmAction(title, info, tr("Delete"), tr("Cancel"), 1)
}

// askChoice asks a question; cancel is the default.
func askChoice(title, info, button, cancel string) bool {
	return confirmAction(title, info, button, cancel, 0)
}

func confirmAction(title, info, button, cancel string, destructive C.int) bool {
	text := [4]*C.char{C.CString(title), C.CString(info), C.CString(button), C.CString(cancel)}
	defer func() {
		for _, s := range text {
			C.free(unsafe.Pointer(s))
		}
	}()
	return C.confirmAction(text[0], text[1], text[2], text[3], destructive) != 0
}

func closeDialog() { C.closeDialog() }

func showAbout() {
	setLabels()
	text := [4]*C.char{C.CString(strings.TrimSpace(versionFile)), C.CString(revision), C.CString(tr(aboutText)), C.CString(projectURL)}
	C.showAbout(text[0], text[1], text[2], text[3])
	for _, s := range text {
		C.free(unsafe.Pointer(s))
	}
}

// captureShortcut gives a pressed shortcut to the dialog's shortcut field. It
// returns false if that field is not in use.
func captureShortcut(shortcut string) bool {
	s := C.CString(shortcut)
	defer C.free(unsafe.Pointer(s))
	return C.captureShortcut(s) != 0
}

// shortcutName is the text recorded for a key press, or empty for typing.
func shortcutName(code int, flags uint) string {
	s := C.shortcutName(C.int(code), C.ulong(flags))
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}
