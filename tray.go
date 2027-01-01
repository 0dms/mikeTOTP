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
	"strings"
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
	return platformIcon(buf.Bytes(), 32)
}

// platformIcon converts a square PNG to what the tray library needs.
func platformIcon(p []byte, size uint8) []byte {
	if runtime.GOOS != "windows" {
		return p
	}
	// Vista+ supports PNG-encoded ICO entries.
	out := make([]byte, 22)
	binary.LittleEndian.PutUint16(out[2:], 1)
	binary.LittleEndian.PutUint16(out[4:], 1)
	out[6] = size
	out[7] = size
	binary.LittleEndian.PutUint16(out[10:], 1)
	binary.LittleEndian.PutUint16(out[12:], 32)
	binary.LittleEndian.PutUint32(out[14:], uint32(len(p)))
	binary.LittleEndian.PutUint32(out[18:], 22)
	return append(out, p...)
}

// runTray waits up to lockWait for another tray to exit.
func runTray(parent context.Context, s Store, lockWait time.Duration) error {
	unlock, e := s.lockTray(parent, lockWait)
	if e != nil {
		return e
	}
	defer unlock()
	cleanUpdates(s)
	c, e := s.read()
	if e != nil {
		return e
	}
	if e = clipboard.Init(); e != nil {
		return fmt.Errorf("clipboard initialization failed: %w", e)
	}
	language = systemLanguage()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	request := make(chan string, 1)
	var wg sync.WaitGroup
	workerDone := make(chan struct{})
	var sound, popup, refresh, early, checkUpdates atomic.Bool
	popup.Store(c.Popup && popupSupported)
	sound.Store(c.Sound && soundSupported)
	refresh.Store(c.Refresh)
	early.Store(c.NextEarly)
	checkUpdates.Store(c.CheckUpdates)
	notify := func(name string) {
		if sound.Load() {
			playSound(name)
		}
	}
	ready := make(chan struct{})
	enqueue := func(name string) {
		select {
		case request <- name:
		default:
		}
	}
	reloadDone := make(chan struct{})
	status := &statusLine{text: tr(menuHint)}
	rows := &accountRows{always: runtime.GOOS == "windows"} // which does not report opening
	quit := make(chan struct{}, 1)
	shortcuts := newShortcutSet(registerShortcut, enqueue)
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
			problem = trError(e)
		}
	}
	shortcutDetail := func(k string) string {
		if k == "" {
			return tr("No shortcut; use the menu")
		}
		return tr("Shortcut: %s", k)
	}
	addAccount := func() {
		ask(dialogSpec{tr("Add account"), tr("Paste the secret key or the otpauth:// link from the website. It is stored in %s. %s", tr(vaultName), tr(shortcutHelp)), tr("Add"), fieldName | fieldSecret | fieldShortcut},
			accountForm{}, func(f accountForm) error {
				a, e := s.addFromForm(f)
				if e == nil {
					confirm(tr("%s added", a.Name), shortcutDetail(a.Hotkey))
				}
				return e
			})
	}
	// scanQR adds the account whose QR code is on the screen or in an image.
	scanQR := func() {
		time.Sleep(400 * time.Millisecond) // the menu may still cover the code
		images, e := captureScreens(ctx)
		link := ""
		if e == nil {
			link, e = findAccountLink(images)
		}
		for e != nil {
			if ctx.Err() != nil || !askChoice(tr("Scan QR code"), trError(e), tr("Open image…"), tr("Close")) {
				return
			}
			path, ok := pickImage()
			if !ok || ctx.Err() != nil {
				return
			}
			var im *image.Gray
			if im, e = readImage(path); e == nil {
				link, e = findAccountLink([]*image.Gray{im})
			}
		}
		issuer, account := linkLabel(link)
		label := strings.Trim(issuer+" · "+account, " ·")
		c, e := s.read()
		if e != nil {
			fmt.Fprintln(os.Stderr, "Could not read the accounts:", e)
		}
		ask(dialogSpec{tr("Add account"), tr("QR code found: %s. The secret key is stored in %s. %s", label, tr(vaultName), tr(shortcutHelp)), tr("Add"), fieldName | fieldShortcut},
			accountForm{name: suggestName(link, c.Accounts)}, func(f accountForm) error {
				f.secret = link
				a, e := s.addFromForm(f)
				if e == nil {
					confirm(tr("%s added", a.Name), shortcutDetail(a.Hotkey))
				}
				return e
			})
	}
	changeShortcut := func(a Account) {
		ask(dialogSpec{tr("Change shortcut for %s", a.Name), tr(shortcutHelp), tr("Save"), fieldShortcut},
			accountForm{shortcut: a.Hotkey}, func(f accountForm) error {
				k, e := s.setShortcut(a.ID, f.shortcut)
				if e == nil {
					confirm(tr("%s updated", a.Name), shortcutDetail(k))
				}
				return e
			})
	}
	replaceSecret := func(a Account) {
		ask(dialogSpec{tr("Replace secret key for %s", a.Name), tr("Codes from the current key stop being available here. The old key is removed from %s and cannot be recovered.", tr(vaultName)), tr("Replace"), fieldSecret},
			accountForm{}, func(f accountForm) error {
				e := s.replaceSecret(a.ID, f.secret)
				if e == nil {
					confirm(tr("%s updated", a.Name), tr("New secret key saved"))
				}
				return e
			})
	}
	deleteAccount := func(a Account) {
		if !confirmDelete(tr("Delete %s?", a.Name), tr("Its secret key is removed from %s. This cannot be undone. Make sure you can still sign in to that account another way.", tr(vaultName))) || ctx.Err() != nil {
			return
		}
		if e := s.deleteAccount(a.ID); e != nil {
			fmt.Fprintln(os.Stderr, "Could not delete account:", e)
			confirm(tr("Could not delete %s", a.Name), trError(e))
			return
		}
		confirm(tr("%s deleted", a.Name), tr("Its secret key was removed"))
	}

	// The update item checks first, then offers to install what it found.
	updateItem := &statusLine{text: tr("Check for updates…")}
	var updateBusy atomic.Bool
	var updates sync.WaitGroup
	var updated atomic.Pointer[installation] // set to restart after quitting
	found := ""                              // guarded by updateBusy
	showUpdateItem := func() {
		if found != "" {
			updateItem.SetTitle(tr("Install %s and restart", found))
		} else {
			updateItem.SetTitle(tr("Check for updates…"))
		}
	}
	updateStep := func() error {
		if found == "" {
			updateItem.SetTitle(tr("Checking for updates…"))
			v, e := latestVersion(ctx)
			if e != nil {
				return e
			}
			if !newerVersion(v, currentVersion()) {
				confirm(tr("mikeTOTP is up to date"), tr("Version %s", currentVersion()))
				status.SetTitle(tr("Up to date: %s", currentVersion()))
				return nil
			}
			found = v
			confirm(tr("mikeTOTP %s is available", v), tr("Install it from the menu"))
			return nil
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		i, e := findInstallation(exe)
		if e != nil {
			return e
		}
		updateItem.SetTitle(tr("Installing %s…", found))
		if e = installUpdate(ctx, s, i, found); e != nil {
			return e
		}
		updated.Store(&i)
		quit <- struct{}{}
		return nil
	}
	update := func() {
		if ctx.Err() != nil || !updateBusy.CompareAndSwap(false, true) {
			return
		}
		updates.Add(1)
		go func() {
			defer updates.Done()
			e := updateStep()
			if updated.Load() != nil {
				return // restarting
			}
			if e != nil && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "Update failed:", e)
				status.SetTitle(tr("Update failed: %s", trError(e)))
				confirm(tr("Update failed"), trError(e))
			}
			showUpdateItem()
			updateBusy.Store(false)
		}()
	}
	// announce tells about version v in a window, once: later starts only offer
	// it in the menu.
	announce := func(v string) {
		markShown := func() {
			if e := s.update(func(c *Config) { c.Announced = v }); e != nil {
				fmt.Fprintln(os.Stderr, "Could not save the announced version:", e)
			}
		}
		title := tr("mikeTOTP %s is available", v)
		exe, e := os.Executable()
		if e == nil {
			_, e = findInstallation(exe)
		}
		if e != nil || !dialogSupported {
			detail := tr("Install it from the menu")
			if e != nil {
				detail = trError(e) // such as an installed package
			}
			markShown()
			confirm(title, detail)
			return
		}
		openDialog(func() {
			markShown()
			if askChoice(title, tr("You have %s. Install %s now? mikeTOTP will restart. You can also install it later from the menu.", currentVersion(), v), tr("Install"), tr("Later")) {
				update()
			}
		})
	}
	// checkAtStart only speaks up if there is a newer version.
	checkAtStart := func(announced string) {
		defer updates.Done()
		newer := ""
		e := retry(ctx, startCheckWaits, func() error {
			// Skip if just turned off, or if the user is already checking.
			if !checkUpdates.Load() || !updateBusy.CompareAndSwap(false, true) {
				return nil
			}
			defer updateBusy.Store(false)
			if found != "" {
				return nil
			}
			updateItem.SetTitle(tr("Checking for updates…"))
			defer showUpdateItem()
			v, e := latestVersion(ctx)
			if e != nil {
				return e
			}
			if newerVersion(v, currentVersion()) {
				found, newer = v, v
			}
			return nil
		})
		if newer != "" && newer != announced {
			announce(newer)
		}
		if e != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Could not check for updates:", e)
		}
	}

	// buildMenu creates the whole menu; its goroutines end with menuCtx.
	buildMenu := func(menuCtx context.Context, c Config) {
		if slices.ContainsFunc(c.Accounts, func(a Account) bool { return needsShortcutPermission(a.Hotkey) }) && !requestShortcutPermission() {
			status.SetTitle(tr("Fn shortcuts need Accessibility access — then restart"))
		}
		failed := shortcuts.update(ctx, c.Accounts)
		status.attach(systray.AddMenuItem("", tr("Clipboard status")))
		systray.AddSeparator()
		status.replaceHint(len(c.Accounts) > 0)
		if len(c.Accounts) == 0 {
			m := systray.AddMenuItem(tr("No accounts yet"), "")
			m.Disable()
		}
		var items []*accountRow
		for _, a := range c.Accounts {
			name := a.Name
			note := shortcutLabel(a.Hotkey, runtime.GOOS)
			if failed[name] {
				note = tr("shortcut unavailable")
			}
			row := &accountRow{name: name, note: note, period: time.Duration(a.Period) * time.Second}
			m := systray.AddMenuItem(row.title(""), tr("Copy the current authentication code"))
			row.item = m
			items = append(items, row)
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-menuCtx.Done():
						return
					case <-m.ClickedCh:
						enqueue(name)
					}
				}
			}()
		}
		rows.set(items)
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
			onClick(systray.AddMenuItem(tr("Add account…"), tr("Add an account and its shortcut")), func() { openDialog(addAccount) })
			onClick(systray.AddMenuItem(tr("Scan QR code…"), tr("Adds the account whose QR code is on the screen")), func() { openDialog(scanQR) })
			if len(c.Accounts) > 0 {
				manage := systray.AddMenuItem(tr("Manage accounts"), tr("Change or delete accounts"))
				for _, a := range c.Accounts {
					m := manage.AddSubMenuItem(a.Name, "")
					onClick(m.AddSubMenuItem(tr("Change shortcut…"), ""), func() { openDialog(func() { changeShortcut(a) }) })
					onClick(m.AddSubMenuItem(tr("Replace secret key…"), ""), func() { openDialog(func() { replaceSecret(a) }) })
					onClick(m.AddSubMenuItem(tr("Delete…"), ""), func() { openDialog(func() { deleteAccount(a) }) })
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
							status.SetTitle(tr("Allow mikeTOTP in Login Items settings"))
						} else {
							status.SetTitle(tr("Could not change setting — see terminal"))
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
		if soundSupported {
			addToggle(tr("Play sound when copied"), tr("Plays different sounds if the code is about to expire or copying fails"), sound.Load,
				saved(&sound, func(c *Config) *bool { return &c.Sound }, func() { playSound(soundCopied) }))
		}
		if popupSupported {
			addToggle(tr("Show popup when copied"), tr("Shows the account and how long the code is valid"), popup.Load,
				saved(&popup, func(c *Config) *bool { return &c.Popup },
					func() {
						showPopup(tr("Popup turned on"), slices.Repeat([]string{tr("Appears when a code is copied")}, popupSeconds)...)
					}))
		}
		addToggle(tr("Replace expiring code"), tr("If a copied code has less than four seconds left, copies a new one when it expires"), refresh.Load,
			saved(&refresh, func(c *Config) *bool { return &c.Refresh }, func() {}))
		addToggle(tr("Use next code in last 2 seconds"), tr("If two seconds or less are left, copies the next code instead of the current one"), early.Load,
			saved(&early, func(c *Config) *bool { return &c.NextEarly }, func() {}))
		if loginSupported() {
			addToggle(tr("Start at login"), tr("Opens mikeTOTP when you log in"), loginEnabled, setLogin)
		}
		addToggle(tr("Check for updates at start"), tr("Looks for a new release on GitHub when mikeTOTP opens; asks before installing"), checkUpdates.Load,
			saved(&checkUpdates, func(c *Config) *bool { return &c.CheckUpdates }, func() {}))
		u := systray.AddMenuItem("", tr("Looks for a new release on GitHub"))
		updateItem.attach(u)
		u.Enable()
		onClick(u, update)
		about := systray.AddMenuItem(tr("About MikeTOTP"), tr("Version and project page"))
		if dialogSupported {
			onClick(about, showAbout)
		} else {
			for _, line := range []string{"MikeTOTP " + versionString(), tr(aboutText), strings.TrimPrefix(projectURL, "https://")} {
				about.AddSubMenuItem(line, "").Disable()
			}
		}
		q := systray.AddMenuItem(tr("Quit"), tr("Exit mikeTOTP"))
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
		if c.CheckUpdates {
			updates.Add(1)
			go checkAtStart(c.Announced)
		}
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
				if slices.Equal(accounts, next.Accounts) {
					continue // for example, a menu option was toggled
				}
				accounts = next.Accounts
				closeMenu()
				rows.set(nil) // their items are about to disappear
				systray.ResetMenu()
				menuCtx, closeMenu = context.WithCancel(ctx)
				buildMenu(menuCtx, next)
			}
		}()
		rowsDone := make(chan struct{})
		go func() {
			defer close(rowsDone)
			rows.run(ctx, systray.TrayOpenedCh)
		}()
		go func() {
			select {
			case <-quit:
				cancel()
			case <-ctx.Done():
			}
			<-workerDone
			<-reloadDone
			<-rowsDone
			dialogs.Wait()
			updates.Wait()
			if i := updated.Load(); i != nil {
				if e := i.startAgain(); e != nil {
					fmt.Fprintln(os.Stderr, "Updated, but could not restart:", e)
				}
			}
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
				rows.setCopied("", time.Time{})
				if current != nil {
					if e := finishLease(s, b, *current); e != nil {
						status.SetTitle(tr("Clipboard clearing not confirmed"))
						ok = false
					}
					current = nil
				}
				return ok
			}
			type copyResult struct {
				name    string
				lease   Lease
				err     error
				refresh bool // replaces the current lease
			}
			results := make(chan copyResult, 1)
			pending := false
			currentName := ""
			startCopy := func(name string, old *Lease) {
				pending = true
				status.SetTitle(tr("Preparing code…"))
				go func() {
					l, e := copyAccount(ctx, s, b, name, old)
					results <- copyResult{name, l, e, old != nil}
				}()
			}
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
				case name := <-request:
					if pending {
						continue
					}
					startCopy(name, nil)
				case r := <-results:
					pending = false
					if r.err != nil && r.refresh {
						finish() // the old code has expired
					}
					if errors.Is(r.err, errNotOwned) {
						status.SetTitle(tr(menuHint))
						continue
					}
					if r.err != nil {
						status.SetTitle(tr("Copy failed — see terminal"))
						fmt.Fprintln(os.Stderr, "Copy failed:", r.err)
						if ctx.Err() == nil {
							notify(soundFailed)
							if popup.Load() {
								showPopup(tr("Could not copy %s code", r.name), slices.Repeat([]string{tr("Nothing new was copied")}, popupSeconds)...)
							}
						}
						continue
					}
					l := r.lease
					stopTimer()
					current = &l
					currentName = r.name
					timer = time.NewTimer(time.Until(l.until))
					deadline = timer.C
					replaced = l.replaced
					status.SetTitle(tr(menuHint))
					rows.setCopied(r.name, l.until)
					notify(copiedSound(time.Now(), l))
					if popup.Load() {
						displayPopup(tr("%s code copied", r.name), countdownSteps(time.Now(), l))
					}
				case <-deadline:
					if current != nil && current.refresh && !pending {
						old := *current
						startCopy(currentName, &old)
						continue
					}
					if finish() {
						status.SetTitle(tr(menuHint))
					}
				case <-replaced:
					stopTimer()
					current = nil
					rows.setCopied("", time.Time{})
					status.SetTitle(tr(menuHint))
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
