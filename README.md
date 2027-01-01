# mikeTOTP

A small, offline, multi-account desktop TOTP clipboard utility written in Go.
Press a configured **global shortcut** or choose an account in the system tray;
mikeTOTP generates a fresh code and copies it to your clipboard. It does not
auto-type into other applications or store account secrets in its configuration
file. It goes online only to check for updates, when you ask or if you turn that on.

> Development release. Core logic and builds are tested as listed in
> [TESTING.md](TESTING.md). Real desktop/vault integration still needs verification
> on the target machines. Keep your existing authenticator and recovery codes.

## Quick start

1. Build or obtain the appropriate binary from GitHub Actions (see below).
2. Run these commands from a terminal in your graphical desktop session:

   ```sh
   mikeTOTP add university --hotkey CTRL+ALT+1
   mikeTOTP add github --hotkey CTRL+ALT+2
   mikeTOTP list
   mikeTOTP tray
   ```

   On Windows use `mikeTOTP.exe` in Command Prompt, or `.\mikeTOTP.exe` in
   PowerShell. On macOS/Linux, if the binary is not in PATH, use `./mikeTOTP`.

3. Paste a Base32 TOTP secret **or** a complete `otpauth://totp/...` URI at the
   hidden prompt for each account. Only use your own account secrets.
4. Leave mikeTOTP running. Press Ctrl+Alt+1 and paste the code wherever needed.
   The code itself is never printed by the app; tray status indicates a copy.
5. Quit using the tray menu, or press Ctrl+C if it was launched from a terminal.

A desktop utility must be run in your logged-in user's **graphical** session,
not a root shell, SSH session, cron job or system service.

## Build locally

Requirements: Go 1.25 or compatible newer version. Dependencies are pinned in
`go.mod` and checksummed in `go.sum`. A module download requires internet access
on the first build; normal use is offline, except for updates you request. Do not run as administrator/root.

```sh
go mod download
go mod verify
go test ./...
go vet ./...
```

### Linux (AlmaLinux 9/10, Debian, Ubuntu, etc.)

The easiest way on any distribution is `mikeTOTP-v…-linux-installer.sh` from the
release page, for both x86-64 and ARM64. Run it as your normal user, without `sudo`:

```sh
sh mikeTOTP-v*-linux-installer.sh
```

It installs in `~/.local`, adds mikeTOTP to the applications menu, asks whether to
start it when you log in and opens it. It names anything useful that is missing,
such as `zenity`, but does not install it. If mikeTOTP is running, it quits it
first. To update, use the tray menu or run a newer installer. Run it with
`--uninstall` to remove the app; your accounts and their secrets are kept.

There are also [RPM and deb packages](#rpm-and-deb-packages-x86-64-and-arm64).
To build it yourself:

The Linux build uses pure Go, so no X11/GTK development headers are required.
Install Go using your distribution's packages if the version is new enough,
or an official distribution from https://go.dev/dl/. On AlmaLinux 10, for
example, ensure the user session has GNOME Keyring:

```sh
sudo dnf install gnome-keyring
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o mikeTOTP .
mkdir -p "$HOME/.local/bin"
install -m 755 mikeTOTP "$HOME/.local/bin/mikeTOTP"
```

GNOME Keyring must be running/unlocked in the user's session; KDE can use a
compatible Secret Service implementation. Fedora/AlmaLinux or Debian GNOME
may require an AppIndicator/StatusNotifierItem extension to display the tray.
GNOME's default shell has no traditional tray; the CLI and desktop shortcuts
still work without one. Install a compatible AppIndicator extension using the
desktop's extension manager or distribution packages.

For X11, direct global shortcuts are registered with the X server; if an
existing app has grabbed that shortcut, the menu marks it unavailable.
Ctrl, Alt, Shift and Super are supported; Alt and Super use the usual Mod1 and
Mod4 assignments. A nonstandard XKB layout or modifier map may require a
desktop-managed shortcut instead. Restart the app if the keyboard map changes.

#### RPM and deb packages (x86-64 and ARM64)

Releases include an RPM for AlmaLinux 9/10 and a `.deb` for Debian/Ubuntu.
Download the one for your processor (on ARM64, `aarch64` for RPM or `arm64` for
`.deb`) and install it, using the actual file name:

```sh
sudo dnf install ./miketotp-VERSION-1.x86_64.rpm   # AlmaLinux
sudo apt install ./miketotp_VERSION-1_amd64.deb    # Debian, Ubuntu
```

They install `/usr/bin/mikeTOTP` and an application menu entry, and normally add
GNOME Keyring if it is missing. The packages are unsigned and do not update
themselves: install a newer file to upgrade. To start the tray at login:

```sh
mkdir -p ~/.config/autostart
cp /usr/share/applications/miketotp.desktop ~/.config/autostart/
```

Remove with `sudo dnf remove miketotp` or `sudo apt remove miketotp`. This keeps
your accounts and their secrets.

### GNOME Wayland (including AlmaLinux GNOME)

Wayland intentionally restricts applications from globally intercepting keys.
mikeTOTP does not try to bypass this restriction. It skips native hotkey grabs
when it detects a Wayland session.

Use the GNOME compositor to register each shortcut:

1. Open **Settings → Keyboard → View and Customize Shortcuts → Custom Shortcuts**
   (exact labels vary with GNOME version).
2. Add an entry named **mikeTOTP university**.
3. For the command, use your actual absolute path, for example:

   ```
   /home/YOUR_USER/.local/bin/mikeTOTP copy university
   ```

4. Assign Ctrl+Alt+1 (or your preferred key combination).
5. Repeat for other accounts.

The CLI process stays alive until the clipboard changes or the clearing
deadline is reached. The tray daemon is **not required** for this fallback.
The clipboard backend prefers native Wayland when the compositor offers
data-control; on older GNOME versions it can use XWayland's clipboard bridge.
If neither is available, `copy` reports an initialization failure. GNOME
shortcut configuration is manual, not automatically edited by the program.

To confirm the session type:

```sh
echo "$XDG_SESSION_TYPE"
echo "$WAYLAND_DISPLAY"
echo "$DISPLAY"
```

For an optional tray autostart, create
`~/.config/autostart/miketotp.desktop` (replace the absolute path):

```ini
[Desktop Entry]
Type=Application
Name=mikeTOTP
Exec=/home/YOUR_USER/.local/bin/mikeTOTP tray
Terminal=false
X-GNOME-Autostart-enabled=true
```

### macOS (Intel and Apple Silicon)

The easiest way is `mikeTOTP-v…-macos-installer.dmg` from the release page, for
both Intel and Apple silicon. It installs to the Applications folder in your
home folder, without an administrator password, and opens the app. If mikeTOTP
is running, the installer quits it first. If you already have the app in the
main Applications folder, delete that copy afterwards.

The installer is not notarized by Apple, so macOS blocks it the first time. The
disk image includes a page in English and French that shows what to do: open the installer once, then choose **Open Anyway** under **System Settings → Privacy & Security**.
To uninstall, turn off **Start at login**, quit the app and move it to the Trash.
Your accounts and their secrets are kept, so delete accounts first if you do not
want that.

To build it yourself, use a native Mac with Xcode Command Line Tools installed:

```sh
xcode-select --install
CGO_ENABLED=1 go build -trimpath -buildvcs=false -o mikeTOTP .
./mikeTOTP add university --hotkey CTRL+ALT+1
./mikeTOTP tray
```

For an app bundle (optional):

```sh
mkdir -p mikeTOTP.app/Contents/MacOS mikeTOTP.app/Contents/Resources
cp packaging/Info.plist mikeTOTP.app/Contents/
cp packaging/mikeTOTP.icns mikeTOTP.app/Contents/Resources/
cp mikeTOTP mikeTOTP.app/Contents/MacOS/
codesign --force --sign - mikeTOTP.app
open mikeTOTP.app
```

The menu bar uses a lock icon. Ordinary shortcuts need no macOS permission.
Shortcuts with Fn do: allow mikeTOTP under **System Settings → Privacy &
Security → Accessibility** (it asks at startup), then restart it. Grant access
only to the trusted copy you built. To start it on
login, move the app bundle to Applications, open it from there and turn on
**Start at login** in its menu. For CLI administration use the standalone terminal binary, and move
the app bundle to a stable location before granting permissions.

The provided bundle is ad-hoc signed in CI, not Developer ID signed or
notarized. macOS Gatekeeper may require approval of a locally trusted build.
Do not disable Gatekeeper. Build locally if necessary.

### Windows (x64 and ARM64)

The easiest way is `mikeTOTP-v…-windows-setup.exe` from the release page. It
installs for your user only, without administrator rights, adds mikeTOTP to the
Start menu and can start it when you sign in. Windows may warn that the publisher
is unknown, because the installer is not signed. To update, use the tray menu or
run a newer installer after quitting mikeTOTP. Uninstall it in Windows Settings;
your accounts and their secrets are kept, so delete accounts first if you do not
want that.

To build it yourself, in PowerShell after installing Go:

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -buildvcs=false -o mikeTOTP.exe .
go build -trimpath -buildvcs=false -ldflags="-H=windowsgui" -o mikeTOTP-tray.exe .
.\mikeTOTP.exe add university --hotkey CTRL+ALT+1
.\mikeTOTP.exe list
.\mikeTOTP-tray.exe
```

Use the console binary for CLI commands and secret entry. The GUI executable
runs the tray with no console window; it uses the same account store. To
autostart, create a shortcut to the GUI executable in the per-user Startup
folder (Win+R, `shell:startup`). The binaries are not Authenticode signed.

## Copying from the menu

Click an account to copy its code. The circle next to each account shows how long
its current code stays valid; it turns red below four seconds. After copying, the
account shows how many seconds the code remains on the clipboard.

## Language

The menu, windows and popups are in French if that is your computer's language,
and in English otherwise. Commands are in English. To choose the language of
mikeTOTP only, on macOS, use **System Settings → General → Language & Region →
Applications**.

## Managing accounts from the menu

Choose **Add account…** in the menu, then enter a name, the Base32 secret or
`otpauth://` link, and optionally a shortcut. The secret is hidden and goes to
the system credential store. Use `mikeTOTP add` for a non-default algorithm, digits or period
when you do not have a link.

**Scan QR code…** finds the code that a website shows, on any of your screens, and
only asks for a name and shortcut. Show the whole code first. If it is not found,
you can open a saved image (PNG, JPEG or GIF). The picture of the screen is read on
your computer and never sent or kept.

- macOS asks for Screen Recording permission the first time; then reopen
  mikeTOTP. It may ask again after an update, as the app is only ad-hoc signed.
- On Wayland, the desktop may ask you to confirm. It hands over a file, which
  mikeTOTP deletes right away.
- An enrollment QR code contains the secret key: delete saved images of it.

**Manage accounts** lets you change an account's shortcut, replace its secret
key, or delete it. In a shortcut field, press the keys you want or type them;
combinations that the system uses itself may act instead of being recorded.
Replacing or deleting removes the old secret from the credential store permanently.

On Linux these windows need `zenity`, which the RPM and `.deb` recommend. Without
it the menu items are missing; use the command line instead. Shortcuts are typed
there, not recorded.

## Updates

**About MikeTOTP** in the tray menu shows the installed version.

Choose **Check for updates…** in the tray menu. If there is a newer release, the
item changes to **Install … and restart**. `mikeTOTP update` does the same from a
terminal, but you restart a running tray yourself.

Turn on **Check for updates at start** (off by default) to check each time mikeTOTP
opens. A window announces each newer release once, with **Install** and **Later**;
after that, only the menu offers it.
Nothing is ever installed unless you ask, and no account data is sent.

The matching ZIP is downloaded from this project's GitHub releases, compared
with `SHA256SUMS.txt`, and test-started before it replaces the old version.
The checksum detects a damaged download; since releases are not signed, it does
not protect against a compromised GitHub account.

- RPM and deb installations are not changed: install the newer package instead.
- The program's folder must be writable. On macOS, first move the app to
  Applications.
- On macOS, Fn shortcuts may need Accessibility permission again after an update,
  because the app is only ad-hoc signed.

## Command reference

| Command | Function |
| --- | --- |
| `mikeTOTP` or `mikeTOTP tray` | Run system tray and shortcuts |
| `mikeTOTP add university --hotkey CTRL+ALT+1` | Add account with hidden secret prompt |
| `mikeTOTP add legacy --algorithm SHA256 --digits 8 --period 60` | Set non-default TOTP parameters |
| `mikeTOTP list` | Display account names, shortcuts, parameters |
| `mikeTOTP copy university` | Copy fresh code with expiration handling |
| `mikeTOTP --copy university` | Alias for desktop shortcut |
| `mikeTOTP hotkey university CTRL+SHIFT+1` | Change shortcut |
| `mikeTOTP hotkey university none` | Remove shortcut |
| `mikeTOTP settings 20` | Clear the clipboard after at most 20s |
| `mikeTOTP remove university` | Delete credential and metadata; irreversible |
| `mikeTOTP config` | Show config file path |
| `mikeTOTP update` | Install the latest release from GitHub |
| `mikeTOTP version` | Build version |

If exactly one account exists, `copy` may omit its name. Account names are
case-insensitive and support letters, digits, dash, dot and underscore.
Shortcuts accept Ctrl, Alt (Option on Mac), Shift and Super (Command/Windows)
with a single A–Z or 0–9 key, including at least Ctrl, Alt or Super. F1–F12 work
with or without modifiers; on a Mac, hold Fn if they control brightness, volume
and so on. On macOS, Fn (Globe) also works with letters and digits, alone or
combined: `FN+4`, `FN+CTRL+4`. macOS reserves some Fn+letter combinations, so
digits are the safer choice.

Duplicate shortcuts are rejected, as are ones macOS itself uses. Shortcuts of
other applications cannot be detected. A running tray picks up account and
shortcut changes within a second or two. Current metadata is re-read on every
copy.

Default TOTP parameters: SHA1, six digits, 30 seconds. Supported variants:
SHA1/SHA256/SHA512; six/eight digits; 10–300 second period. A URI's explicit
parameters override command flags. HOTP (counter-based) is not supported.
The URI label/issuer is not used as the name: you supply it explicitly.

To migrate from a Python script, prefer typing/pasting the secret into the
hidden prompt. For an existing trusted script that already supplies the
secret via stdout, pipe it directly to `mikeTOTP add university --stdin`.
Avoid placing secrets in shell command arguments, history, environment
variables or temporary files. `--stdin` requires redirected or piped input.

## Storage and security

- macOS: login Keychain via the system security utility (secret sent via stdin).
- Linux: freedesktop Secret Service over the user's D-Bus session.
- Windows: Windows Credential Manager.
- Metadata only (account names, random credential IDs, algorithm, digits,
  period, shortcuts and lifetime) is stored at:
  - Linux: `$XDG_CONFIG_HOME/mikeTOTP/config.json` (normally
    `~/.config/mikeTOTP/config.json`)
  - macOS: `~/Library/Application Support/mikeTOTP/config.json`
  - Windows: `%APPDATA%\mikeTOTP\config.json`
- The application never falls back to plaintext secrets if the vault fails.
  Adding an account writes the credential first, then commits metadata;
  failure to save metadata attempts a credential rollback.
- On removal, the vault item is deleted before metadata is saved; if the
  metadata write fails, rerun remove to delete its now-stale entry.
- Changing config is serialized with a file lock; metadata writes use
  temporary files and rename. Only one tray instance runs per config directory.
- Secrets are read only when needed for a code. Best-effort byte-slice zeroing
  is used; Go strings/runtime and credential APIs may still leave copies in
  process memory. This is not protection against malware running as you.
- Backing up metadata **does not back up secrets**. Keep original enrollment
  details and service recovery codes securely elsewhere. No export command
  is provided.

### Clipboard expiry and limitations

By default a code remains until the earliest of 20 seconds, TOTP expiry, or
replacement. mikeTOTP copies the current code, even if it is about to expire,
unless you turn on one of the two options below. `settings` accepts a 1–300 second
clearing timeout.

The menu item **Play sound when copied** (off by default) plays a soft
sound once a code is on the clipboard, a different one if that code expires in
less than four seconds, and another if copying fails.
**Show popup when copied** (also off by default) briefly shows the account and
a circle with the seconds the code stays valid, never the code itself. A half circle
means half of its period is left. On Linux, sounds need the
freedesktop sound theme and `pw-play` or `paplay`; the popup is a desktop
notification.

The menu item **Replace expiring code** (off by default) helps when a copied code
has less than four seconds left: once it expires, mikeTOTP copies a new code for
the same account. It does so only if the old code is still on the clipboard, and
not if the clearing timeout ends first. `mikeTOTP copy` follows the same setting
(`refresh_expiring` in `config.json`).

The menu item **Use next code in last 2 seconds** (off by default) copies the next
code right away if two seconds or less are left. Most servers accept a slightly
early code; if one rejects it, paste again a moment later. `mikeTOTP copy` follows
this setting too (`next_code_early` in `config.json`). The former
`min_remaining_seconds` setting is ignored.

A fresh random ownership marker is copied alongside the code. The app clears
only if the clipboard change signal has not fired **and** both the marker and
code still match. A new copy from mikeTOTP has a new marker, even if the code
is identical. An interprocess lock serializes mikeTOTP's writes/clears.
Sensitive clipboard hints are included to request exclusion from history or
sync where supported.

This is **best-effort clearing**, not an atomic OS compare-and-clear. Another
application can change the clipboard in the tiny interval between a check
and clear. A clipboard manager may retain codes or replace/strip the marker;
mikeTOTP then conservatively skips clearing. Histories, cloud sync, clipboard
readers, forced process termination, crashes, sleep and clock changes can
leave data behind. Disable clipboard history/cloud sync, keep system time
synchronized, and manually clear the clipboard if in doubt. Do not rely on
clipboard clearance as a security boundary.

## GitHub Actions / releases

Upload the project contents (including the hidden `.github` directory) to
your own Git repository, not the credential/config directories. The supplied
workflow builds:

| Runner | Output |
| --- | --- |
| ubuntu-24.04 | Linux x86-64 |
| ubuntu-24.04-arm | Linux ARM64 |
| macos-15-intel | macOS Intel |
| macos-15 | macOS Apple Silicon |
| windows-2025 | Windows x64 (console + GUI) |
| windows-11-arm | Windows ARM64 (console + GUI) |

Push a version tag, open a pull request, or run the workflow manually. A push to
`main` without a tag does not start it. Each job
runs unit tests and vet before building. Linux additionally runs an X11
integration smoke test inside Xvfb, and installs the RPM and `.deb` in AlmaLinux,
Debian and Ubuntu containers. Download per-platform artifacts from
Actions. The workflow has not been executed here.

The version is in the `VERSION` file. It is built into the binaries (shown by
`mikeTOTP version`) and used in the ZIP names, such as
`mikeTOTP-v0.1.0-linux-amd64.zip`. To change it, edit `VERSION` and both version
entries in `packaging/Info.plist`; a test checks that they match.

For a GitHub Release, push a tag equal to `v` plus that version; the build
fails if they differ:

```sh
git add .
git commit -m "Initial mikeTOTP project"
git branch -M main
git push -u origin main
git tag v0.1.0
git push origin v0.1.0
```

Successful tagged builds create a release with ZIPs, the RPM, the `.deb` and SHA256SUMS.txt. Repo
settings must permit the workflow's release job to write contents; runner
availability and usage costs depend on your GitHub plan. CI does not exercise
real macOS/Windows desktop permissions or credential stores. The app bundle
is ad-hoc signed, and Windows binaries are unsigned.

## Source layout

- `totp.go`: RFC 6238 HMAC implementation and URI parsing
- `config.go`: atomic metadata persistence and native credential vault
- `hotkeys.go`, `hotkey_*.go`, `shortcut_*.go`, `modifiers_*.go`: portable shortcut parsing and OS backends
- `clipboard.go`: sensitive clipboard data and ownership-aware expiry
- `tray.go`: platform tray and account menu, generated lock icon
- `qr.go`, `capture_*.go`: QR codes on the screen or in images
- `language*.go`: French translations and the system's language
- `main.go`: CLI, secret input and configuration commands
- `VERSION`, `version.go`: release number, built into the binaries
- `*_test.go`: unit tests and optional Linux X11 integration test
- `update.go`: requested updates from GitHub releases
- `packaging/Info.plist`: menu-bar macOS app bundle
- `packaging/miketotp.svg`: app icon; after changing it, run `packaging/make-icons.sh`
  on a Mac to update `packaging/mikeTOTP.icns` and `icon_windows_*.syso`
- `packaging/windows-installer.nsi`, `packaging/test-installer.ps1`: Windows installer and its test
- `packaging/make-mac-installer.sh`, `packaging/mac-installer/`, `packaging/mac-readme.html`, `packaging/test-mac-installer.sh`:
  macOS installer and its test
- `packaging/linux-installer.sh`, `packaging/make-linux-installer.sh`, `packaging/test-linux-installer.sh`:
  Linux installer and its test
- `packaging/nfpm.yaml`, `packaging/test-*.sh`: Linux packages and their install tests
- `.github/workflows/build.yml`: cross-platform CI and tagged release

Dependencies: fyne.io/systray, golang.design/x/clipboard, golang.design/x/hotkey
(macOS/Windows), github.com/jezek/xgb (Linux X11), github.com/zalando/go-keyring,
github.com/gofrs/flock, github.com/makiuchi-d/gozxing (QR codes) and golang.org/x/term. See their upstream licenses.
`third_party/systray` is a patched copy of fyne.io/systray v1.12.2 (Apache-2.0);
see its `PATCHES.md`.
`third_party/hotkey` is a patched copy of golang.design/x/hotkey v0.6.1 (MIT)
that adds Fn on macOS; see its `PATCHES.md`.

## Troubleshooting

- Wrong code: check system time/NTP, secret, algorithm, digits, and period.
- Vault error: unlock the user's Keychain, GNOME Keyring or Windows credential
  store; do not run in a different user/session.
- No tray icon on GNOME: install a StatusNotifierItem/AppIndicator extension
  or use GNOME custom shortcuts.
- Hotkey conflict: choose another combination or disable the conflicting
  shortcut. On macOS, Fn shortcuts need Accessibility access. On Wayland use
  the desktop-managed shortcut described above.
- Clipboard initialization error: run from a real graphical session; on
  older Wayland desktops ensure the XWayland clipboard bridge is available.
- Code was never pasted: wait for the tray status to indicate copy, especially
  near a TOTP boundary. Then press Ctrl+V (Cmd+V on macOS).
- Clipboard clearing failed: manually replace or clear clipboard contents,
  and check clipboard history. Never depend on best-effort clearing alone.
