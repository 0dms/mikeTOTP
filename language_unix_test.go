//go:build !darwin && !windows

package main

import "testing"

func TestLocaleLanguage(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{}, ""},
		{map[string]string{"LANG": "fr_CA.UTF-8"}, "fr"},
		{map[string]string{"LANG": "fr_CA.UTF-8", "LC_ALL": "en_CA.UTF-8"}, ""},
		{map[string]string{"LANG": "fr_CA.UTF-8", "LC_ALL": "C.UTF-8"}, ""},
		{map[string]string{"LANG": "en_CA.UTF-8", "LANGUAGE": "fr_CA:en"}, "fr"},
		{map[string]string{"LANG": "C", "LANGUAGE": "fr"}, ""},
	} {
		if got := localeLanguage(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
}
