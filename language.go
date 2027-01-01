package main

import (
	"errors"
	"fmt"
	"strings"
)

// language is "fr" for French menus and windows. The tray sets it once, before
// anything is shown; commands stay in English.
var language string

// chooseLanguage returns the first preferred language that is available.
func chooseLanguage(preferred []string) string {
	for _, p := range preferred {
		p, _, _ = strings.Cut(strings.ToLower(p), "-")
		p, _, _ = strings.Cut(p, "_")
		p, _, _ = strings.Cut(p, ".")
		switch p {
		case "fr":
			return "fr"
		case "en", "c", "posix":
			return ""
		}
	}
	return ""
}

// tr returns text, which may be a format for args, in the chosen language.
func tr(text string, args ...any) string {
	if language == "fr" {
		if t, ok := french[text]; ok {
			text = t
		}
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// userError is an error with values, which trError can translate.
type userError struct {
	format string
	args   []any
}

func userErrorf(format string, args ...any) error { return &userError{format, args} }

func (e *userError) Error() string { return fmt.Errorf(e.format, e.args...).Error() }

func (e *userError) Unwrap() error {
	for _, a := range e.args {
		if inner, ok := a.(error); ok {
			return inner
		}
	}
	return nil
}

// trError is the text of an error in the chosen language, if it is known.
func trError(e error) string {
	var u *userError
	if language != "fr" || !errors.As(e, &u) || u.Error() != e.Error() {
		return tr(e.Error())
	}
	args := make([]any, len(u.args))
	for i, a := range u.args {
		if inner, ok := a.(error); ok {
			a = trError(inner)
		}
		args[i] = a
	}
	return fmt.Sprintf(strings.ReplaceAll(tr(u.format), "%w", "%v"), args...)
}
