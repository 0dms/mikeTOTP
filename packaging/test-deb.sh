#!/bin/bash
# Installs, checks and removes the .deb. Run only in a disposable Debian or
# Ubuntu container, with the package in /dist and the expected version in VERSION.
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
grep PRETTY_NAME /etc/os-release
apt-get update -q
apt-get install -q -y /dist/miketotp_*.deb desktop-file-utils
dpkg -V miketotp
dpkg -s gnome-keyring | grep -qx 'Status: install ok installed' # recommended, so installed by default
[ "$(dpkg-query -W -f '${Version}' miketotp)" = "$VERSION-1" ]
[ "$(command -v mikeTOTP)" = /usr/bin/mikeTOTP ]
mikeTOTP version | tee /tmp/version
grep -qF "$VERSION" /tmp/version
mikeTOTP list
desktop-file-validate /usr/share/applications/miketotp.desktop
test -s /usr/share/icons/hicolor/scalable/apps/miketotp.svg
apt-get purge -q -y miketotp
test ! -e /usr/bin/mikeTOTP
test ! -e /usr/share/applications/miketotp.desktop
echo "deb test passed"
