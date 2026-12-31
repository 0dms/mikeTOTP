#!/bin/bash
# Builds one Linux installer for both processors:
#   packaging/make-linux-installer.sh AMD64_BINARY ARM64_BINARY OUTPUT.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
version="$(tr -d '[:space:]' < "$here/../VERSION")"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/amd64" "$tmp/arm64"
cp "$1" "$tmp/amd64/mikeTOTP"
cp "$2" "$tmp/arm64/mikeTOTP"
chmod 755 "$tmp"/*/mikeTOTP
cp "$here/miketotp.desktop" "$here/miketotp.svg" "$tmp/"
{
  sed "s/@VERSION@/$version/g" "$here/linux-installer.sh"
  COPYFILE_DISABLE=1 tar -C "$tmp" -czf - amd64 arm64 miketotp.desktop miketotp.svg
} > "$3"
chmod 755 "$3"
