package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"golang.design/x/clipboard"
)

func trayIcon() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 32, 32))
	// Simple original lock silhouette with a teal body and open keyhole.
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			teal := color.RGBA{24, 139, 150, 255}
			if (x >= 7 && x <= 24 && y >= 14 && y <= 28) || ((x >= 11 && x <= 20 && y >= 5 && y < 14) && (x <= 13 || x >= 18 || y <= 7)) {
				if !(x >= 15 && x <= 16 && y >= 19 && y <= 24) {
					im.Set(x, y, teal)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, im)
	p := buf.Bytes()
	if runtime.GOOS != "windows" {
		return p
	}
	// Vista+ supports PNG-encoded ICO entries.
	out := make([]byte, 22)
	binary.LittleEndian.PutUint16(out[2:], 1)
	binary.LittleEndian.PutUint16(out[4:], 1)
	out[6] = 32
	out[7] = 32
	binary.LittleEndian.PutUint16(out[10:], 1)
	binary.LittleEndian.PutUint16(out[12:], 32)
	binary.LittleEndian.PutUint32(out[14:], uint32(len(p)))
	binary.LittleEndian.PutUint32(out[18:], 22)
	return append(out, p...)
}

const pastePermission = "Pasting needs Accessibility access"

func runTray(parent context.Context, s Store) error {
	unlock, e := s.lock("tray")
	if e != nil {
		return e
	}
	defer unlock()
	c, e := s.read()
	if e != nil {
		return e
	}
	if e = clipboard.Init(); e != nil {
		return fmt.Errorf("clipboard initialization failed: %w", e)
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	type copyRequest struct {
		name     string
		shortcut bool // may paste; the menu only copies
	}
	request := make(chan copyRequest, 1)
	var wg sync.WaitGroup
	workerDone := make(chan struct{})
	var sound, popup, paste atomic.Bool
	paste.Store(c.Paste)
	popup.Store(c.Popup && popupSupported)
	sound.Store(c.Sound && soundSupported)
	notify := func(name string) {
		if sound.Load() {
			playSound(name)
		}
	}
	ready := make(chan struct{})
	enqueue := func(r copyRequest) {
		select {
		case request <- r:
		default:
		}
	}
	reloadDone := make(chan struct{})
	status := &statusLine{text: "Ready"}
	quit := make(chan struct{}, 1)
	shortcuts := newShortcutSet(registerShortcut, func(name string) { enqueue(copyRequest{name, true}) })
	var dialogBusy atomic.Bool
	shortcuts.capture = func(k string) bool { return dialogBusy.Load() && captureShortcut(k) }

	// openDialog runs show in the background, one dialog at a time.
	var dialogs sync.WaitGroup
	openDialog := func(show func()) {
		if ctx.Err() != nil || !dialogBusy.CompareAndSwap(false, true) {
			return
		}
		dialogs.Add(1)
		go func() {
			defer dialogs.Done()
			defer dialogBusy.Store(false)
			defer context.AfterFunc(ctx, closeDialog)()
			show()
		}()
	}
	confirm := func(title, detail string) {
		showPopup(title, slices.Repeat([]string{detail}, popupSeconds)...)
	}
	// ask repeats a form until apply succeeds or it is cancelled.
	ask := func(d dialogSpec, form accountForm, apply func(accountForm) error) {
		problem := ""
		for {
			var ok bool
			if form, ok = askAccount(d, form, problem); !ok || ctx.Err() != nil {
				return
			}
			e := apply(form)
			if e == nil {
				return
			}
			problem = e.Error()
		}
	}
	shortcutDetail := func(k string) string {
		if k == "" {
			return "No shortcut; use the menu"
		}
		return "Shortcut: " + k
	}
	addAccount := func() {
		ask(dialogSpec{"Add account", "Paste the secret key or the otpauth:// link from the website. It is stored in your Keychain. For a shortcut, click its field and press the keys.", "Add", fieldName | fieldSecret | fieldShortcut},
			accountForm{}, func(f accountForm) error {
				a, e := s.addFromForm(f)
				if e == nil {
					confirm(a.Name+" added", shortcutDetail(a.Hotkey))
				}
				return e
			})
	}
	changeShortcut := func(a Account) {
		ask(dialogSpec{"Change shortcut for " + a.Name, "Press the keys you want, such as Control-Option-2 or F5. Leave it empty for no shortcut.", "Save", fieldShortcut},
			accountForm{shortcut: a.Hotkey}, func(f accountForm) error {
				k, e := s.setShortcut(a.ID, f.shortcut)
				if e == nil {
					confirm(a.Name+" updated", shortcutDetail(k))
				}
				return e
			})
	}
	replaceSecret := func(a Account) {
		ask(dialogSpec{"Replace secret key for " + a.Name, "Codes from the current key stop being available here. The old key is removed from your Keychain and cannot be recovered.", "Replace", fieldSecret},
			accountForm{}, func(f accountForm) error {
				e := s.replaceSecret(a.ID, f.secret)
				if e == nil {
					confirm(a.Name+" updated", "New secret key saved")
				}
				return e
			})
	}
	deleteAccount := func(a Account) {
		if !confirmDelete("Delete "+a.Name+"?", "Its secret key is removed from your Keychain. This cannot be undone. Make sure you can still sign in to that account another way.") || ctx.Err() != nil {
			return
		}
		if e := s.deleteAccount(a.ID); e != nil {
			fmt.Fprintln(os.Stderr, "Could not delete account:", e)
			confirm("Could not delete "+a.Name, e.Error())
			return
		}
		confirm(a.Name+" deleted", "Its secret key was removed")
	}

	// buildMenu creates the whole menu; its goroutines end with menuCtx.
	buildMenu := func(menuCtx context.Context, c Config) {
		fn := slices.ContainsFunc(c.Accounts, func(a Account) bool { return needsShortcutPermission(a.Hotkey) })
		if (fn || c.anyPastes()) && !requestShortcutPermission() {
			if fn {
				status.SetTitle("Fn shortcuts need Accessibility access — then restart")
			} else {
				status.SetTitle(pastePermission)
			}
		}
		failed := shortcuts.update(ctx, c.Accounts)
		status.attach(systray.AddMenuItem("", "Clipboard status"))
		systray.AddSeparator()
		if len(c.Accounts) == 0 {
			m := systray.AddMenuItem("No accounts yet", "")
			m.Disable()
		}
		for _, a := range c.Accounts {
			name := a.Name
			title := "Copy " + name
			if failed[name] {
				title += " (shortcut unavailable)"
			} else if a.Hotkey != "" {
				title += "  [" + a.Hotkey + "]"
			}
			m := systray.AddMenuItem(title, "Copy the current authentication code")
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-menuCtx.Done():
						return
					case <-m.ClickedCh:
						enqueue(copyRequest{name, false})
					}
				}
			}()
		}
		systray.AddSeparator()
		onClick := func(m *systray.MenuItem, f func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-menuCtx.Done():
						return
					case <-m.ClickedCh:
						f()
					}
				}
			}()
		}
		if dialogSupported {
			onClick(systray.AddMenuItem("Add account…", "Add an account and its shortcut"), func() { openDialog(addAccount) })
			if len(c.Accounts) > 0 {
				manage := systray.AddMenuItem("Manage accounts", "Change or delete accounts")
				for _, a := range c.Accounts {
					m := manage.AddSubMenuItem(a.Name, "")
					onClick(m.AddSubMenuItem("Change shortcut…", ""), func() { openDialog(func() { changeShortcut(a) }) })
					if pasteSupported() {
						sub := m.AddSubMenuItem("Paste with shortcut", "")
						for _, o := range []struct{ title, value string }{
							{"Use global setting", pasteDefault}, {"Always", pasteOn}, {"Never", pasteOff},
						} {
							// The menu is rebuilt once the change is saved.
							onClick(sub.AddSubMenuItemCheckbox(o.title, "", a.Paste == o.value), func() {
								if e := s.change(a.ID, func(c *Config, i int) error { c.Accounts[i].Paste = o.value; return nil }); e != nil {
									status.SetTitle("Could not change setting — see terminal")
									fmt.Fprintln(os.Stderr, "Could not change setting:", e)
								}
							})
						}
					}
					onClick(m.AddSubMenuItem("Replace secret key…", ""), func() { openDialog(func() { replaceSecret(a) }) })
					onClick(m.AddSubMenuItem("Delete…", ""), func() { openDialog(func() { deleteAccount(a) }) })
				}
			}
			systray.AddSeparator()
		}
		addToggle := func(title, tooltip string, enabled func() bool, set func(bool) error) {
			m := systray.AddMenuItemCheckbox(title, tooltip, enabled())
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-menuCtx.Done():
						return
					case <-m.ClickedCh:
					}
					if e := set(!enabled()); e != nil {
						if errors.Is(e, errLoginApproval) {
							status.SetTitle("Allow mikeTOTP in Login Items settings")
						} else {
							status.SetTitle("Could not change setting — see terminal")
						}
						fmt.Fprintln(os.Stderr, "Could not change setting:", e)
					}
					if enabled() {
						m.Check()
					} else {
						m.Uncheck()
					}
				}
			}()
		}
		// saved stores a toggle in the configuration and previews it when on.
		saved := func(state *atomic.Bool, field func(*Config) *bool, preview func()) func(bool) error {
			return func(on bool) error {
				if e := s.update(func(c *Config) { *field(c) = on }); e != nil {
					return e
				}
				state.Store(on)
				if on {
					preview()
				}
				return nil
			}
		}
		if pasteSupported() {
			addToggle("Paste when shortcut is pressed", "Also pastes the code into the active input field", paste.Load,
				saved(&paste, func(c *Config) *bool { return &c.Paste }, func() {
					if !requestShortcutPermission() {
						status.SetTitle(pastePermission)
					}
				}))
		}
		if soundSupported {
			addToggle("Play sound when copied", "Also plays a different sound if copying fails", sound.Load,
				saved(&sound, func(c *Config) *bool { return &c.Sound }, func() { playSound(soundCopied) }))
		}
		if popupSupported {
			addToggle("Show popup when copied", "Shows the account and how long the code is valid", popup.Load,
				saved(&popup, func(c *Config) *bool { return &c.Popup },
					func() {
						showPopup("Popup turned on", slices.Repeat([]string{"Appears when a code is copied"}, popupSeconds)...)
					}))
		}
		if loginSupported() {
			addToggle("Start at login", "Opens mikeTOTP when you log in", loginEnabled, setLogin)
		}
		q := systray.AddMenuItem("Quit", "Exit mikeTOTP")
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-q.ClickedCh:
				quit <- struct{}{}
			case <-menuCtx.Done():
			}
		}()
	}

	systray.Run(func() {
		defer close(ready)
		systray.SetTemplateIcon(templateIcon(), trayIcon()) // template: macOS only
		systray.SetTooltip("mikeTOTP")
		menuCtx, closeMenu := context.WithCancel(ctx)
		buildMenu(menuCtx, c)
		// Rebuild the menu when the CLI changes the accounts.
		go func() {
			defer close(reloadDone)
			defer func() { closeMenu() }()
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			last, _ := os.Stat(s.path())
			accounts := c.Accounts
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
				}
				now, e := os.Stat(s.path())
				if e != nil || (last != nil && os.SameFile(last, now) && now.ModTime().Equal(last.ModTime())) {
					continue
				}
				last = now
				next, e := s.read()
				if e != nil {
					fmt.Fprintln(os.Stderr, "Configuration not reloaded:", e)
					continue
				}
				if slices.Equal(accounts, next.Accounts) && next.Paste == paste.Load() {
					continue // for example, a menu option was toggled
				}
				accounts = next.Accounts
				paste.Store(next.Paste)
				closeMenu()
				systray.ResetMenu()
				menuCtx, closeMenu = context.WithCancel(ctx)
				buildMenu(menuCtx, next)
			}
		}()
		go func() {
			select {
			case <-quit:
				cancel()
			case <-ctx.Done():
			}
			<-workerDone
			<-reloadDone
			dialogs.Wait()
			systray.Quit()
		}()
		go func() {
			defer close(workerDone)
			b := systemClip{}
			var current *Lease
			var timer *time.Timer
			var deadline <-chan time.Time
			var replaced <-chan struct{}
			stopTimer := func() {
				if timer != nil {
					timer.Stop()
					timer = nil
				}
				deadline = nil
				replaced = nil
			}
			finish := func() bool {
				ok := true
				stopTimer()
				if current != nil {
					if e := finishLease(s, b, *current); e != nil {
						status.SetTitle("Clipboard clearing not confirmed")
						ok = false
					}
					current = nil
				}
				return ok
			}
			type copyResult struct {
				name     string
				lease    Lease
				err      error
				pasteErr error
			}
			results := make(chan copyResult, 1)
			pending := false
			for {
				select {
				case <-ctx.Done():
					finish()
					if pending {
						r := <-results
						if r.err == nil {
							_ = finishLease(s, b, r.lease)
						}
					}
					return
				case req := <-request:
					if pending {
						continue
					}
					pending = true
					status.SetTitle("Preparing code…")
					go func() {
						r := copyResult{name: req.name}
						r.lease, r.err = copyAccount(ctx, s, b, req.name)
						r.lease.paste = r.lease.paste && req.shortcut
						if r.err == nil && r.lease.paste {
							r.pasteErr = pasteLease(ctx, r.lease)
						}
						results <- r
					}()
				case r := <-results:
					pending = false
					if r.err != nil {
						status.SetTitle("Copy failed — see terminal")
						fmt.Fprintln(os.Stderr, "Copy failed:", r.err)
						if ctx.Err() == nil {
							notify(soundFailed)
							if popup.Load() {
								showPopup("Could not copy "+r.name+" code", slices.Repeat([]string{"Nothing new was copied"}, popupSeconds)...)
							}
						}
						continue
					}
					l := r.lease
					stopTimer()
					current = &l
					timer = time.NewTimer(time.Until(l.until))
					deadline = timer.C
					replaced = l.replaced
					if r.pasteErr != nil {
						status.SetTitle("Code copied, not pasted: " + r.pasteErr.Error())
						fmt.Fprintln(os.Stderr, "Paste failed:", r.pasteErr)
						if ctx.Err() == nil {
							notify(soundFailed)
							if popup.Load() {
								showPopup(r.name+" code copied, not pasted", slices.Repeat([]string{r.pasteErr.Error()}, popupSeconds)...)
							}
						}
						continue
					}
					done := "copied"
					if l.paste {
						done = "pasted"
					}
					status.SetTitle("Code " + done)
					notify(soundCopied)
					if popup.Load() {
						showPopup(r.name+" code "+done, validityLines(time.Now(), l)...)
					}
				case <-deadline:
					if finish() {
						status.SetTitle("Clipboard expiry reached")
					}
				case <-replaced:
					stopTimer()
					current = nil
					status.SetTitle("Clipboard changed")
				}
			}
		}()
	}, func() { cancel() })
	<-ready
	cancel()
	<-workerDone
	wg.Wait()
	return nil
}
