package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

const help = `mikeTOTP — local TOTP clipboard utility

Usage:
  mikeTOTP                       Start tray and registered shortcuts
  mikeTOTP tray                  Same as above
  mikeTOTP add NAME [--hotkey CTRL+ALT+1] [--stdin]
                   [--algorithm SHA1|SHA256|SHA512] [--digits 6|8] [--period 30]
                                 Prompt for Base32 secret or otpauth URI (hidden)
  mikeTOTP list                  List names and shortcuts, never secrets
  mikeTOTP copy [NAME]           Copy a code; remain alive until changed/cleared
  mikeTOTP --copy [NAME]         Alias, useful for desktop shortcuts
  mikeTOTP hotkey NAME SHORTCUT  Set shortcut, or 'none' to disable
  mikeTOTP paste on|off          Also paste the code when a shortcut is pressed
  mikeTOTP paste NAME on|off|default
                                 Override that for one account
  mikeTOTP remove NAME           Delete the account and its stored secret
  mikeTOTP settings CLEAR EARLY  Set clipboard lifetime; copy next code if at most EARLY
                                 (0-2) seconds remain
  mikeTOTP config                Show config path
  mikeTOTP version               Show build version

Shortcuts: one or more modifiers plus one key, joined with + (any letter case)
  Modifiers  CTRL   (or CONTROL)
             ALT    (or OPTION)
             SUPER  (or CMD, COMMAND, WIN, META)
             SHIFT  only together with another modifier
             FN     (or GLOBE) macOS only; needs Accessibility permission
  Keys       A-Z or 0-9; F1-F12 also work without a modifier
             (on a Mac, hold Fn if they control brightness, volume etc.)
  Combinations (put + and a key after any of these; order does not matter)
             CTRL             ALT              CMD
             CTRL+ALT         CTRL+SHIFT       CTRL+CMD
             ALT+SHIFT        ALT+CMD          SHIFT+CMD
             CTRL+ALT+SHIFT   CTRL+ALT+CMD     CTRL+SHIFT+CMD
             ALT+SHIFT+CMD    CTRL+ALT+SHIFT+CMD
             On macOS, FN alone or added to any of these, or FN+SHIFT
  Examples   CTRL+ALT+1   CTRL+SHIFT+T   CMD+ALT+4   CTRL+ALT+SHIFT+9   F5   FN+4
  Remove     none
  Refused: shortcuts of another account and, on macOS, ones the system uses.
  Shortcuts of other apps cannot be detected.

A running tray picks up account and shortcut changes within a second or two.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e := run(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "mikeTOTP:", e)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	cmd := "tray"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		fmt.Print(help)
		return nil
	}
	if cmd == "version" || cmd == "--version" {
		fmt.Println("mikeTOTP", versionString())
		return nil
	}
	s, e := store()
	if e != nil {
		return e
	}
	switch cmd {
	case "tray", "--daemon":
		if len(args) != 0 {
			return errors.New("tray accepts no arguments")
		}
		return runTray(ctx, s)
	case "config":
		if len(args) != 0 {
			return errors.New("config accepts no arguments")
		}
		fmt.Println(s.path())
		return nil
	case "list", "--list":
		if len(args) != 0 {
			return errors.New("list accepts no arguments")
		}
		c, e := s.read()
		if e != nil {
			return e
		}
		if len(c.Accounts) == 0 {
			fmt.Println("No accounts. Run mikeTOTP add NAME.")
			return nil
		}
		for _, a := range c.Accounts {
			paste := ""
			if a.Paste != pasteDefault {
				paste = "  paste " + a.Paste
			}
			fmt.Printf("%-20s %-18s %s/%d/%ds%s\n", a.Name, a.Hotkey, a.Algorithm, a.Digits, a.Period, paste)
		}
		return nil
	case "copy", "--copy":
		if len(args) > 1 {
			return errors.New("usage: mikeTOTP copy [NAME]")
		}
		name := ""
		if len(args) == 1 {
			name = args[0]
		}
		return copyCLI(ctx, s, name)
	case "add", "--add":
		return addAccount(s, args)
	case "hotkey":
		if len(args) != 2 {
			return errors.New("usage: mikeTOTP hotkey NAME SHORTCUT")
		}
		k, e := normalizeHotkey(args[1])
		if e != nil {
			return e
		}
		if e = checkSystemShortcut(k); e != nil {
			return e
		}
		return edit(s, func(c *Config) error {
			i, e := c.find(args[0])
			if e != nil {
				return e
			}
			c.Accounts[i].Hotkey = k
			return nil
		})
	case "paste":
		return setPaste(s, args)
	case "remove":
		if len(args) != 1 {
			return errors.New("usage: mikeTOTP remove NAME")
		}
		return edit(s, func(c *Config) error {
			i, e := c.find(args[0])
			if e != nil {
				return e
			}
			if e = removeSecret(c.Accounts[i].ID); e != nil {
				return e
			}
			c.Accounts = append(c.Accounts[:i], c.Accounts[i+1:]...)
			return nil
		})
	case "settings":
		if len(args) != 2 {
			return errors.New("usage: mikeTOTP settings CLEAR_SECONDS EARLY_SECONDS")
		}
		t, e := strconv.Atoi(args[0])
		if e != nil {
			return errors.New("invalid clear seconds")
		}
		m, e := strconv.Atoi(args[1])
		if e != nil || m < 0 || m > int(maxEarly/time.Second) {
			return errors.New("early seconds must be 0, 1 or 2")
		}
		return edit(s, func(c *Config) error { c.ClearSeconds = t; c.MinRemaining = m; return nil })
	default:
		return errors.New("unknown command; run mikeTOTP help")
	}
}

// setPaste changes the global paste setting or one account's override.
func setPaste(s Store, args []string) error {
	if len(args) != 1 && len(args) != 2 {
		return errors.New("usage: mikeTOTP paste on|off, or mikeTOTP paste NAME on|off|default")
	}
	v, e := parsePaste(args[len(args)-1])
	if e != nil {
		return e
	}
	if len(args) == 1 && v == pasteDefault {
		return errors.New("default needs an account name")
	}
	if v == pasteOn && !pasteSupported() {
		return errors.New("pasting is not available in this session")
	}
	return edit(s, func(c *Config) error {
		if len(args) == 1 {
			c.Paste = v == pasteOn
			return nil
		}
		i, e := c.find(args[0])
		if e != nil {
			return e
		}
		c.Accounts[i].Paste = v
		return nil
	})
}
func edit(s Store, f func(*Config) error) error {
	unlock, e := s.lock("config")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return e
	}
	if e = f(&c); e != nil {
		return e
	}
	if e = s.write(c); e != nil {
		return fmt.Errorf("could not save account metadata: %w", e)
	}
	fmt.Println("Configuration saved. A running tray updates by itself.")
	return nil
}
func addAccount(s Store, args []string) error {
	if len(args) == 0 || !nameRE.MatchString(args[0]) {
		return errors.New("provide an account name (letters, digits, dot, dash, underscore)")
	}
	a := Account{Name: args[0], Algorithm: "SHA1", Digits: 6, Period: 30}
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	hk := fs.String("hotkey", "", "")
	stdin := fs.Bool("stdin", false, "")
	fs.StringVar(&a.Algorithm, "algorithm", "SHA1", "")
	fs.IntVar(&a.Digits, "digits", 6, "")
	fs.IntVar(&a.Period, "period", 30, "")
	if e := fs.Parse(args[1:]); e != nil || fs.NArg() != 0 {
		return errors.New("invalid add arguments; see help")
	}
	a.Algorithm = strings.ToUpper(a.Algorithm)
	var e error
	if a.Hotkey, e = normalizeHotkey(*hk); e != nil {
		return e
	}
	if e = checkSystemShortcut(a.Hotkey); e != nil {
		return e
	}
	unlock, e := s.lock("config")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return e
	}
	// Check before asking for the secret.
	if e = c.checkNew(a); e != nil {
		return e
	}
	var raw []byte
	if *stdin {
		if term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("--stdin requires a pipe or redirected input; omit it for hidden terminal entry")
		}
		raw, e = io.ReadAll(io.LimitReader(bufio.NewReader(os.Stdin), 8193))
	} else {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("interactive terminal required; use --stdin for a trusted pipe")
		}
		fmt.Fprint(os.Stderr, "Base32 secret or otpauth URI (hidden): ")
		raw, e = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	}
	if e != nil || len(raw) > 8192 {
		return errors.New("could not read secret")
	}
	defer clear(raw)
	if _, e = s.storeNew(c, a, string(raw)); e != nil {
		return e
	}
	fmt.Println("Account added. A running tray updates by itself.")
	return nil
}

// storeNew parses the secret and saves it and the account. The caller holds the
// config lock and has read c.
func (s Store) storeNew(c Config, a Account, raw string) (Account, error) {
	a, secret, e := parseInput(raw, a)
	if e != nil {
		return a, e
	}
	defer clear(secret)
	if a.ID, e = randomID(); e != nil {
		return a, e
	}
	c.Accounts = append(c.Accounts, a)
	if e = c.validate(); e != nil {
		return a, e
	}
	if e = saveSecret(a.ID, secret); e != nil {
		return a, e
	}
	if e = s.write(c); e != nil {
		if re := removeSecret(a.ID); re != nil {
			return a, fmt.Errorf("metadata save and credential rollback failed; vault account ID %s", a.ID)
		}
		return a, e
	}
	return a, nil
}
