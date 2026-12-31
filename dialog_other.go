//go:build !darwin && !linux && !windows

package main

// Dialogs are not implemented here.
const (
	dialogSupported = false
	vaultName       = ""
	shortcutHelp    = ""
)

func askAccount(dialogSpec, accountForm, string) (accountForm, bool) { return accountForm{}, false }
func captureShortcut(string) bool                                    { return false }
func confirmDelete(string, string) bool                              { return false }
func confirmUpdate(string, string) bool                              { return false }
func closeDialog()                                                   {}
func showAbout()                                                     {}
