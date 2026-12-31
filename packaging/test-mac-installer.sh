#!/bin/bash
# Installs, checks and removes the app for the current user. It quits a running
# mikeTOTP and deletes ~/Applications/mikeTOTP.app, so run it only on a
# disposable Mac: packaging/test-mac-installer.sh INSTALLER.dmg
set -euxo pipefail
[ "${CI:-}" = true ] || { echo "Refusing to run outside CI" >&2; exit 1; }
version="$(tr -d '[:space:]' < "$(dirname "$0")/../VERSION")"
app="$HOME/Applications/mikeTOTP.app"
exe="$app/Contents/MacOS/mikeTOTP"
test ! -e "$app"
volume="$(mktemp -d)"
hdiutil attach "$1" -nobrowse -readonly -mountpoint "$volume"
trap 'hdiutil detach "$volume"' EXIT
test -s "$volume/1. Read me first - Lisez-moi.html"
pkg="$volume/2. mikeTOTP Installer.pkg"
# Another copy must be left alone.
other="$(mktemp -d)/mikeTOTP.app"
installer -pkg "$pkg" -target CurrentUserHomeDirectory # no sudo
"$exe" version | grep -F "v$version"
codesign --verify --strict "$app"
[ "$(lipo -archs "$exe" | tr ' ' '\n' | sort | xargs)" = "arm64 x86_64" ]
[ "$(stat -f %Su "$app")" = "$(id -un)" ] # the app can replace itself
test ! -e /Applications/mikeTOTP.app
mv "$app" "$other"
installer -pkg "$pkg" -target CurrentUserHomeDirectory
test -x "$exe"
# A running app is asked to quit.
"$exe" tray &
pid=$!
sleep 3
kill -0 "$pid"
installer -pkg "$pkg" -target CurrentUserHomeDirectory
wait "$pid"
"$exe" version | grep -F "v$version"
rm -rf "$app" "$other"
echo "macOS installer test passed"
