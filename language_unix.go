//go:build !darwin && !windows

package main

import (
	"os"
	"strings"
)

func systemLanguage() string { return localeLanguage(os.Getenv) }

// localeLanguage follows the variables that GNU programs use.
func localeLanguage(env func(string) string) string {
	locale := ""
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = env(name); locale != "" {
			break
		}
	}
	if locale == "" || locale == "C" || locale == "POSIX" || strings.HasPrefix(locale, "C.") {
		return "" // LANGUAGE does not count then
	}
	return chooseLanguage(append(strings.Split(env("LANGUAGE"), ":"), locale))
}
