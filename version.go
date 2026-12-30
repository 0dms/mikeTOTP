package main

import (
	_ "embed"
	"strings"
)

// VERSION holds the release number; packaging/Info.plist must match it.
//
//go:embed VERSION
var versionFile string

// revision is the commit of a CI build, set with -ldflags "-X main.revision=...".
var revision string

const (
	projectURL = "https://github.com/0dms/mikeTOTP"
	aboutText  = "Copies one-time codes to the clipboard"
)

func versionString() string {
	v := "v" + strings.TrimSpace(versionFile)
	if revision != "" {
		v += " (" + revision + ")"
	}
	return v
}
