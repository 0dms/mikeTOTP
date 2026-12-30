package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Account struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period"`
	Hotkey    string `json:"hotkey,omitempty"`
	Paste     string `json:"paste,omitempty"` // override of Config.Paste
}

func decodeSecret(s string) ([]byte, error) {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	s = strings.TrimRight(s, "=")
	if len(s) > 512 {
		return nil, errors.New("secret is too long")
	}
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
	if err != nil || len(b) < 10 {
		return nil, errors.New("expected a Base32 secret of at least 10 bytes")
	}
	return b, nil
}

func validateOTP(a Account) error {
	if a.Algorithm != "SHA1" && a.Algorithm != "SHA256" && a.Algorithm != "SHA512" {
		return errors.New("algorithm must be SHA1, SHA256 or SHA512")
	}
	if a.Digits != 6 && a.Digits != 8 {
		return errors.New("digits must be 6 or 8")
	}
	if a.Period < 10 || a.Period > 300 {
		return errors.New("period must be between 10 and 300 seconds")
	}
	return nil
}
func parseInput(s string, a Account) (Account, []byte, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "otpauth://") {
		u, e := url.Parse(s)
		if e != nil || u.Host != "totp" || u.User != nil || u.Fragment != "" {
			return a, nil, errors.New("expected an otpauth://totp/ URI")
		}
		q, e := url.ParseQuery(u.RawQuery)
		if e != nil {
			return a, nil, errors.New("invalid otpauth query")
		}
		for _, k := range []string{"secret", "algorithm", "digits", "period"} {
			if len(q[k]) > 1 {
				return a, nil, errors.New("duplicate otpauth parameter")
			}
		}
		s = q.Get("secret")
		if v := q.Get("algorithm"); v != "" {
			a.Algorithm = strings.ToUpper(v)
		}
		if v := q.Get("digits"); v != "" {
			a.Digits, e = strconv.Atoi(v)
			if e != nil {
				return a, nil, errors.New("invalid digits")
			}
		}
		if v := q.Get("period"); v != "" {
			a.Period, e = strconv.Atoi(v)
			if e != nil {
				return a, nil, errors.New("invalid period")
			}
		}
	}
	if e := validateOTP(a); e != nil {
		return a, nil, e
	}
	b, e := decodeSecret(s)
	return a, b, e
}
func codeAt(a Account, secret []byte, now time.Time) (string, time.Time, error) {
	if err := validateOTP(a); err != nil {
		return "", time.Time{}, err
	}
	if now.Unix() < 0 {
		return "", time.Time{}, errors.New("invalid clock")
	}
	p := int64(a.Period)
	counter := now.Unix() / p
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	var f func() hash.Hash
	switch a.Algorithm {
	case "SHA1":
		f = sha1.New
	case "SHA256":
		f = sha256.New
	case "SHA512":
		f = sha512.New
	}
	mac := hmac.New(f, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := int(sum[len(sum)-1] & 15)
	number := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1000000)
	if a.Digits == 8 {
		mod = 100000000
	}
	return fmt.Sprintf("%0*d", a.Digits, number%mod), time.Unix((counter+1)*p, 0), nil
}

// maxEarly is the longest time before a window starts that its code may be
// copied. Servers commonly tolerate at least this much clock difference.
const maxEarly = 2 * time.Second

// pickCode returns the code to copy at now and its expiry: the current code, or
// the next one if no more than minRemaining (capped at maxEarly) is left. It
// never waits. Zero always selects the current code.
func pickCode(a Account, secret []byte, now time.Time, minRemaining time.Duration) (string, time.Time, error) {
	code, end, err := codeAt(a, secret, now)
	if err != nil || end.Sub(now) > min(minRemaining, maxEarly) {
		return code, end, err
	}
	return codeAt(a, secret, end)
}
