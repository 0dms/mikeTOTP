package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	v := strings.TrimSpace(versionFile)
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) {
		t.Fatalf("VERSION must be MAJOR.MINOR.PATCH, got %q", v)
	}
	if !strings.HasPrefix(versionString(), "v"+v) {
		t.Fatalf("unexpected version %q", versionString())
	}
	plist, e := os.ReadFile("packaging/Info.plist")
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"CFBundleShortVersionString", "CFBundleVersion"} {
		if !strings.Contains(string(plist), "<key>"+key+"</key><string>"+v+"</string>") {
			t.Errorf("packaging/Info.plist: %s does not match VERSION %s", key, v)
		}
	}
}
