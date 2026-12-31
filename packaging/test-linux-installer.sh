#!/bin/bash
# Installs, checks and removes mikeTOTP in a temporary home folder:
#   packaging/test-linux-installer.sh INSTALLER.sh
# It quits a running mikeTOTP, so run it only on a disposable computer.
set -euxo pipefail
[ "${CI:-}" = true ] || { echo "Refusing to run outside CI" >&2; exit 1; }
version="$(tr -d '[:space:]' < "$(dirname "$0")/../VERSION")"
tmp="$(mktemp -d)"
export HOME="$tmp/home folder" # with a space
unset DISPLAY WAYLAND_DISPLAY XDG_DATA_HOME XDG_CONFIG_HOME
mkdir "$HOME"
exe="$HOME/.local/bin/mikeTOTP"
menu="$HOME/.local/share/applications/miketotp.desktop"
login="$HOME/.config/autostart/miketotp.desktop"
sh "$1" < /dev/null
"$exe" version | grep -F "v$version"
grep -Fx "Exec=\"$exe\" tray" "$menu"
if command -v desktop-file-validate; then desktop-file-validate "$menu"; fi
test -s "$HOME/.local/share/icons/hicolor/scalable/apps/miketotp.svg"
test ! -e "$login"
sh "$1" --autostart < /dev/null # over itself
test -s "$login"
if sh "$1" --wrong < /dev/null; then exit 1; fi
# A damaged download changes nothing.
head -c 200000 "$1" > "$tmp/damaged.sh"
if sh "$tmp/damaged.sh" < /dev/null; then exit 1; fi
"$exe" version
mkdir -p "$HOME/.config/mikeTOTP"
echo keep > "$HOME/.config/mikeTOTP/config.json"
sh "$1" --uninstall < /dev/null
test ! -e "$exe" && test ! -e "$menu" && test ! -e "$login"
grep -x keep "$HOME/.config/mikeTOTP/config.json"
rm -rf "$tmp"
echo "Linux installer test passed"
