#!/bin/bash
# Installs, checks and removes the RPM. Run only in a disposable AlmaLinux
# container, with the RPM in /dist and the expected version in VERSION.
set -euo pipefail
cat /etc/almalinux-release
dnf install -y /dist/miketotp-*.rpm desktop-file-utils
rpm -q miketotp
rpm -V miketotp
rpm -q gnome-keyring # recommended, so installed by default
[ "$(rpm -q --qf '%{VERSION}' miketotp)" = "$VERSION" ]
[ "$(command -v mikeTOTP)" = /usr/bin/mikeTOTP ]
mikeTOTP version | tee /tmp/version
grep -qF "$VERSION" /tmp/version
mikeTOTP list
desktop-file-validate /usr/share/applications/miketotp.desktop
test -s /usr/share/icons/hicolor/scalable/apps/miketotp.svg
dnf remove -y miketotp
test ! -e /usr/bin/mikeTOTP
test ! -e /usr/share/applications/miketotp.desktop
echo "RPM test passed"
