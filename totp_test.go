package main

import (
	"encoding/base32"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRFC6238(t *testing.T) {
	times := []int64{59, 1111111109, 1111111111, 1234567890, 2000000000, 20000000000}
	vectors := []struct {
		alg, secret string
		codes       []string
	}{
		{"SHA1", "12345678901234567890", []string{"94287082", "07081804", "14050471", "89005924", "69279037", "65353130"}},
		{"SHA256", "12345678901234567890123456789012", []string{"46119246", "68084774", "67062674", "91819424", "90698825", "77737706"}},
		{"SHA512", "1234567890123456789012345678901234567890123456789012345678901234", []string{"90693936", "25091201", "99943326", "93441116", "38618901", "47863826"}},
	}
	for _, v := range vectors {
		for i, ts := range times {
			got, end, e := codeAt(Account{Algorithm: v.alg, Digits: 8, Period: 30}, []byte(v.secret), time.Unix(ts, 0))
			if e != nil || got != v.codes[i] || end.Unix() != (ts/30+1)*30 {
				t.Fatalf("%s at %d: %s %v %v", v.alg, ts, got, end, e)
			}
		}
	}
}
func TestSixDigits(t *testing.T) {
	got, _, e := codeAt(Account{Algorithm: "SHA1", Digits: 6, Period: 30}, []byte("12345678901234567890"), time.Unix(59, 0))
	if e != nil || got != "287082" {
		t.Fatalf("%q %v", got, e)
	}
}
func TestParse(t *testing.T) {
	defaults := Account{Algorithm: "SHA1", Digits: 6, Period: 30}
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	a, b, e := parseInput("otpauth://totp/Example?secret="+secret+"&algorithm=SHA256&digits=8&period=60", defaults)
	if e != nil || string(b) != "12345678901234567890" || a.Algorithm != "SHA256" || a.Digits != 8 || a.Period != 60 {
		t.Fatal("valid URI rejected")
	}
	for _, s := range []string{"bad!", "otpauth://hotp/test?secret=" + secret, "otpauth://totp/test?secret=" + secret + "&digits=4", "otpauth://totp/test?secret=" + secret + "&secret=" + secret, "otpauth://totp/test?secret=" + secret + "&algorithm=MD5"} {
		if _, _, e := parseInput(s, defaults); e == nil {
			t.Fatal("invalid secret/URI accepted")
		}
	}
}
func TestHotkeys(t *testing.T) {
	for input, want := range map[string]string{"option+CTRL+1": "CTRL+ALT+1", "win+shift+t": "SHIFT+SUPER+T", "none": "", "ctrl+alt+T": "CTRL+ALT+T", "f1": "F1", "Shift+F12": "SHIFT+F12", "cmd+f5": "SUPER+F5"} {
		got, e := normalizeHotkey(input)
		if e != nil || got != want {
			t.Fatalf("%s: %s %v", input, got, e)
		}
	}
	for _, s := range []string{"T", "SHIFT+T", "CTRL+CTRL+T", "CTRL+F13", "F0", "4", "+F1", "Fish+T"} {
		if _, e := normalizeHotkey(s); e == nil {
			t.Fatal("invalid shortcut accepted")
		}
	}
}

func TestHelpShortcutExamples(t *testing.T) {
	_, rest, ok := strings.Cut(help, "  Examples ")
	if !ok {
		t.Fatal("help has no shortcut examples")
	}
	line, _, _ := strings.Cut(rest, "\n")
	for _, s := range strings.Fields(line) {
		if strings.HasPrefix(s, "FN+") && runtime.GOOS != "darwin" {
			continue
		}
		if _, e := normalizeHotkey(s); e != nil {
			t.Errorf("%s: %v", s, e)
		}
	}
}
func TestHelpCombinations(t *testing.T) {
	_, rest, _ := strings.Cut(help, "order does not matter)\n")
	list, _, ok := strings.Cut(rest, "             On macOS")
	if !ok {
		t.Fatal("help has no combinations")
	}
	seen := map[string]bool{}
	for _, m := range strings.Fields(list) {
		k, e := normalizeHotkey(m + "+4")
		if e != nil || seen[k] {
			t.Errorf("%s: invalid or repeated: %v", m, e)
		}
		seen[k] = true
	}
	// Every subset of four modifiers except none and SHIFT alone.
	if len(seen) != 14 {
		t.Errorf("listed %d of 14 combinations", len(seen))
	}
}
func TestFnHotkeys(t *testing.T) {
	for input, want := range map[string]string{"fn+4": "FN+4", "Globe+4": "FN+4", "ctrl+fn+4": "FN+CTRL+4", "shift+fn+t": "FN+SHIFT+T", "fn+f5": "F5", "fn+ctrl+f5": "CTRL+F5"} {
		got, e := normalizeHotkey(input)
		if runtime.GOOS != "darwin" {
			if e == nil {
				t.Fatalf("%s: Fn accepted outside macOS", input)
			}
			continue
		}
		if e != nil || got != want {
			t.Fatalf("%s: %s %v", input, got, e)
		}
	}
	if _, e := normalizeHotkey("FN+GLOBE+4"); e == nil {
		t.Fatal("duplicate Fn accepted")
	}
}

func TestPickCode(t *testing.T) {
	a := Account{Algorithm: "SHA1", Digits: 6, Period: 30}
	secret := []byte("12345678901234567890")
	current, end, _ := codeAt(a, secret, time.Unix(30, 0))
	next, nextEnd, _ := codeAt(a, secret, time.Unix(60, 0))
	for _, c := range []struct {
		left, min time.Duration
		code      string
		end       time.Time
	}{
		{10 * time.Second, 2 * time.Second, current, end},
		{2001 * time.Millisecond, 2 * time.Second, current, end},
		{2 * time.Second, 2 * time.Second, next, nextEnd},
		{time.Second, 2 * time.Second, next, nextEnd},
		{4 * time.Second, 5 * time.Second, current, end}, // older configs: capped
		{time.Second, 5 * time.Second, next, nextEnd},
		{time.Second, 0, current, end}, // early switching disabled
	} {
		code, e, err := pickCode(a, secret, end.Add(-c.left), c.min)
		if err != nil || code != c.code || !e.Equal(c.end) {
			t.Errorf("%v left, min %v: %q %v %v", c.left, c.min, code, e, err)
		}
	}
}
