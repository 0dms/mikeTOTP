package main

import "golang.org/x/sys/windows"

// systemLanguage follows the display language of Windows.
func systemLanguage() string {
	names, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return chooseLanguage(names)
}
