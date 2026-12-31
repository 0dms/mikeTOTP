#!/bin/bash
# Regenerate the macOS and Windows icons from miketotp.svg. Run on a Mac with
# rsvg-convert and ImageMagick (brew install librsvg imagemagick).
# The results are committed, so normal builds do not need these tools.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# macOS: the lock on a white rounded tile with the usual margin.
{
  echo '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">'
  echo '<rect x="100" y="100" width="824" height="824" rx="185" fill="#fff"/>'
  echo '<g transform="translate(240 236) scale(8.5)">'
  sed -e '/<svg/d' -e '/<\/svg>/d' packaging/miketotp.svg
  echo '</g></svg>'
} > "$tmp/mac.svg"
mkdir "$tmp/mikeTOTP.iconset"
for size in 16 32 128 256 512; do
  rsvg-convert -w "$size" -h "$size" "$tmp/mac.svg" -o "$tmp/mikeTOTP.iconset/icon_${size}x${size}.png"
  rsvg-convert -w "$((size * 2))" -h "$((size * 2))" "$tmp/mac.svg" -o "$tmp/mikeTOTP.iconset/icon_${size}x${size}@2x.png"
done
iconutil -c icns "$tmp/mikeTOTP.iconset" -o packaging/mikeTOTP.icns

# Windows: the plain lock and the manifest. Go links the .syso files into the .exe by itself.
pngs=()
for size in 16 24 32 48 64 128 256; do
  rsvg-convert -w "$size" -h "$size" packaging/miketotp.svg -o "$tmp/$size.png"
  pngs+=("$tmp/$size.png")
done
magick "${pngs[@]}" "$tmp/mikeTOTP.ico"
for arch in amd64 arm64; do
  go run github.com/akavel/rsrc@v0.10.2 -arch "$arch" -ico "$tmp/mikeTOTP.ico" -manifest packaging/windows.manifest -o "icon_windows_$arch.syso"
done
