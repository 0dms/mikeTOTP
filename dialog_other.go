//go:build !darwin

package main

// Dialogs are only implemented on macOS.
const dialogSupported = false

func askAccount(dialogSpec, accountForm, string) (accountForm, bool) { return accountForm{}, false }
func captureShortcut(string) bool                                    { return false }
func confirmDelete(string, string) bool                              { return false }
func closeDialog()                                                   {}
func showAbout()                                                     {}
