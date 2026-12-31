#!/bin/sh
# mikeTOTP @VERSION@ installer for Linux (x86-64 and ARM64). It installs for the
# current user only, in ~/.local, and downloads nothing.
#
#   sh mikeTOTP-v@VERSION@-linux-installer.sh [--autostart] [--no-start]
#   sh mikeTOTP-v@VERSION@-linux-installer.sh --uninstall
#
# The programs follow the last line of this script as a tar.gz archive.
set -eu

fail() { echo "mikeTOTP: $*" >&2; exit 1; }

bin="$HOME/.local/bin"
data="${XDG_DATA_HOME:-$HOME/.local/share}"
menu="$data/applications/miketotp.desktop"
icon="$data/icons/hicolor/scalable/apps/miketotp.svg"
login="${XDG_CONFIG_HOME:-$HOME/.config}/autostart/miketotp.desktop"
autostart='' start=yes uninstall=''
for arg in "$@"; do
  case "$arg" in
    --autostart) autostart=yes ;;
    --no-start) start='' ;;
    --uninstall) uninstall=yes ;;
    -h | --help) sed -n '2,/^set -eu/{/^#/s/^# \{0,1\}//p;}' "$0"; exit 0 ;;
    *) fail "unknown option $arg; see --help" ;;
  esac
done

[ "$(uname -s)" = Linux ] || fail "this installer is for Linux"
[ "$(id -u)" != 0 ] || fail "run this as your normal user, without sudo"

# Asks a running copy to quit, as only one can run.
quit_running() {
  command -v pkill > /dev/null || return 0
  pkill -TERM -U "$(id -u)" -x mikeTOTP || return 0
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    pgrep -U "$(id -u)" -x mikeTOTP > /dev/null || return 0
    sleep 1
  done
  fail "mikeTOTP is still running; quit it from its menu, then try again"
}

if [ -n "$uninstall" ]; then
  quit_running
  rm -f "$bin/mikeTOTP" "$menu" "$icon" "$login"
  echo "mikeTOTP was removed. Your accounts and their secrets were kept."
  exit 0
fi

[ ! -e /usr/bin/mikeTOTP ] || fail "already installed from a package; remove the miketotp package first"
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "no version for the processor $(uname -m)" ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
sed '1,/^__ARCHIVE__$/d' "$0" | tar -xzf - -C "$tmp" || fail "this file is damaged; download it again"
chmod 755 "$tmp/$arch/mikeTOTP"
"$tmp/$arch/mikeTOTP" version > /dev/null || fail "the program does not start on this computer"

quit_running
mkdir -p "$bin" "$(dirname "$menu")" "$(dirname "$icon")"
cp "$tmp/$arch/mikeTOTP" "$bin/.mikeTOTP.new"
mv -f "$bin/.mikeTOTP.new" "$bin/mikeTOTP"
cp "$tmp/miketotp.svg" "$icon"
# Quoted, as the home folder may contain spaces.
awk -v exe="$bin/mikeTOTP" '/^Exec=/ { print "Exec=\"" exe "\" tray"; next } { print }' "$tmp/miketotp.desktop" > "$menu"
if [ -z "$autostart" ] && [ ! -e "$login" ] && [ -t 0 ]; then
  printf 'Start mikeTOTP when you log in? [y/N] '
  read -r answer || answer=''
  case "$answer" in [Yy]*) autostart=yes ;; esac
fi
if [ -n "$autostart" ] || [ -e "$login" ]; then
  mkdir -p "$(dirname "$login")"
  cp "$menu" "$login"
fi
if command -v update-desktop-database > /dev/null; then
  update-desktop-database "$(dirname "$menu")" 2> /dev/null || true
fi

echo "Installed $("$bin/mikeTOTP" version) in $bin."
missing=''
command -v zenity > /dev/null || missing="$missing zenity"
if ! command -v gnome-keyring-daemon > /dev/null && ! command -v kwalletd5 > /dev/null && ! command -v kwalletd6 > /dev/null; then
  missing="$missing gnome-keyring"
fi
if [ -n "$missing" ]; then
  echo "To add accounts from the menu and store their secrets, also install:$missing"
  if command -v apt > /dev/null; then echo "  sudo apt install$missing"
  elif command -v dnf > /dev/null; then echo "  sudo dnf install$missing"; fi
fi
case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "To type mikeTOTP in a terminal, add $bin to your PATH." ;;
esac
if [ -n "$start" ] && [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
  nohup "$bin/mikeTOTP" tray > /dev/null 2>&1 &
  echo "mikeTOTP is starting. Look for the lock icon in the system tray."
else
  echo "Open mikeTOTP from your applications menu."
fi
exit 0
__ARCHIVE__
