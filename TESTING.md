# Verification report

This project was developed on Debian 13 Linux x86-64 using Go 1.25.5. No real
user account secrets, desktop credentials, or clipboard contents were used.

## Verified in the development workspace

- Native Linux x86-64 build with `CGO_ENABLED=0`.
- CLI smoke check (`version`, `help`, config/list with an isolated config path).
- Go test suite: RFC 6238 reference vectors (18 vectors across SHA1, SHA256,
  SHA512), six-digit output, Base32 and otpauth parsing and validation,
  shortcut canonicalization and rejection, config persistence, credential
  CRUD using the library's **mock** vault, config lock, expiring-code replacement and
  mocked conditional clipboard clearing (changed owner, changed text,
  same code/different marker, unreadable clipboard).
- `go vet ./...` and module checksum verification.
- Fn modifier matching in the patched shortcut library (macOS only):
  `go test -run TestFnMatching golang.design/x/hotkey`
- Cross-compiled Linux ARM64, Windows x64 console and Windows x64 GUI
  binaries. File formats/architectures were inspected; binaries were not
  executed on those target systems.

- RPM and `.deb` built with nFPM; contents and metadata inspected. Installing them
  is tested only by the workflow, in AlmaLinux 9/10, Debian 13 and Ubuntu 24.04
  containers without a desktop session.

## Not verified here

| Platform | Build status | Desktop runtime status |
| --- | --- | --- |
| Linux x86-64 | Built and CLI/unit tests executed | Real clipboard, global X11 shortcut, tray and OS keyring not exercised |
| Linux ARM64 | Cross-compiled | Not run |
| GNOME Wayland | Linux binary built | Native/bridged clipboard and GNOME custom shortcut not exercised |
| Windows ARM64 | Console + GUI cross-compiled | Not run |
| Windows x64 | Console + GUI cross-compiled | Not run; real Credential Manager, clipboard, tray and global shortcut not exercised |
| macOS Intel | Workflow configured; no local native build | Not run |
| macOS ARM64 | Workflow configured; no local native build | Not run |

The workspace cannot run a private X11 virtual display (X server startup
attempt failed). The opt-in integration test was compiled and skipped.
The supplied GitHub Actions workflow has **not** been run. Native macOS
builds require its SDK and native runners.

The workflow opens the Windows account window and popup on Windows runners and
installs and removes the Windows, macOS and Linux installers. The Linux account window is
tested with a stand-in for zenity. How these look, the sounds and the Linux
notification need a manual check.

## Repeat automated checks

```sh
go mod verify
go test -count=1 -v ./...
go vet ./...
```

On Linux with Xvfb and xauth installed, run this test in an **isolated X11**
display; never run it against your own real clipboard:

```sh
MIKETOTP_TEST_X11=1 XDG_SESSION_TYPE=x11 xvfb-run -a go test -run TestX11Integration -count=1 -v .
```

This checks clipboard round-trip, sensitive hint, expiration-clearing logic,
preservation of replacement text, and a synthetic XTEST shortcut in that
private X server. It does not check real desktop tray or keyring integration.

## Manual acceptance test (each target desktop)

1. Install/run the binary as a normal logged-in user, never root.
2. Add a disposable test account/secret from a test authenticator; use
   `list` and verify metadata has no secret.
3. Start the tray. Trigger a configured global hotkey while a text editor
   has focus. On Wayland, add a GNOME custom shortcut as documented.
4. Paste into a local disposable text editor and compare against the test
   authenticator. Verify no code is printed or logged.
5. Copy a fresh code, wait for expiry, paste again: old code should be gone.
   Repeat by immediately copying unrelated text and waiting: that text should
   survive. Repeat by separately copying exactly the same digits: the
   ownership marker should prevent clearing it.
6. Trigger about one second before expiration; the app should copy the current
   code and, with **Replace expiring code** on, the next one when it expires. Trigger another account while a prior code is
   present; the new code should not be cleared by the old timer.
7. Test tray quit and Ctrl+C, shortcut conflict, locked vault, and missing
   graphical session. Inspect errors without exposing secrets.
8. Remove the test account; verify it disappears and the credential is gone.
   Test autostart separately if configured.

Do not migrate your real accounts until manual acceptance succeeds. Clipboard
clearing is best effort with a non-atomic compare/write window, not a security
guarantee; see README for platform limitations.
