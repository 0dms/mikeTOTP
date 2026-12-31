#!/bin/bash
# Builds one macOS installer from the Intel and Apple silicon apps. It installs
# to ~/Applications, so it needs no administrator password and the app can
# update itself. The disk image adds instructions, because macOS blocks the
# installer the first time. Run on a Mac:
#   packaging/make-mac-installer.sh INTEL.app ARM.app OUTPUT.dmg
set -euo pipefail
intel="$1" arm="$2" out="$3"
here="$(cd "$(dirname "$0")" && pwd)"
version="$(tr -d '[:space:]' < "$here/../VERSION")"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir "$tmp/root"
app="$tmp/root/mikeTOTP.app"
ditto "$arm" "$app"
lipo -create "$intel/Contents/MacOS/mikeTOTP" "$arm/Contents/MacOS/mikeTOTP" -output "$app/Contents/MacOS/mikeTOTP"
codesign --force --sign - "$app"
codesign --verify --strict "$app"

# Without this, macOS would replace another copy of the app wherever it is.
pkgbuild --analyze --root "$tmp/root" "$tmp/components.plist"
plutil -replace 0.BundleIsRelocatable -bool NO "$tmp/components.plist"
plutil -replace 0.BundleIsVersionChecked -bool NO "$tmp/components.plist"
pkgbuild --root "$tmp/root" --component-plist "$tmp/components.plist" \
  --scripts "$here/mac-installer" --identifier ca.miketotp.desktop.pkg \
  --version "$version" --install-location /Applications "$tmp/app.pkg"

cat > "$tmp/distribution.xml" <<XML
<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
  <title>mikeTOTP $version</title>
  <options customize="never" require-scripts="false" hostArchitectures="arm64,x86_64"/>
  <domains enable_anywhere="false" enable_currentUserHome="true" enable_localSystem="false"/>
  <welcome file="welcome.html" mime-type="text/html"/>
  <conclusion file="conclusion.html" mime-type="text/html"/>
  <choices-outline><line choice="app"/></choices-outline>
  <choice id="app" title="mikeTOTP"><pkg-ref id="ca.miketotp.desktop.pkg"/></choice>
  <pkg-ref id="ca.miketotp.desktop.pkg" version="$version">app.pkg</pkg-ref>
</installer-gui-script>
XML
# Installer shows the language of the Mac.
mkdir -p "$tmp/resources/en.lproj" "$tmp/resources/fr.lproj"
page() { # FILE < BODY
  { echo '<html><head><meta charset="utf-8"></head><body style="font-family: -apple-system; font-size: 13px">'; cat; echo '</body></html>'; } > "$tmp/resources/$1"
}
page en.lproj/welcome.html <<HTML
<p><b>mikeTOTP $version</b> copies your one-time codes to the clipboard.</p>
<p>This installer:</p>
<ul>
<li>puts the app in the Applications folder of your home folder, only for you;</li>
<li>quits mikeTOTP first if it is running, and opens the new version at the end;</li>
<li>keeps the accounts you already have.</li>
</ul>
<p>If you also have mikeTOTP in the main Applications folder, delete that copy afterwards.</p>
HTML
page fr.lproj/welcome.html <<HTML
<p><b>mikeTOTP $version</b> copie vos codes à usage unique dans le presse-papiers.</p>
<p>Cet installateur :</p>
<ul>
<li>place l’app dans le dossier Applications de votre dossier personnel, pour vous seulement ;</li>
<li>quitte d’abord mikeTOTP s’il est ouvert, puis ouvre la nouvelle version à la fin ;</li>
<li>conserve les comptes que vous avez déjà.</li>
</ul>
<p>Si mikeTOTP se trouve aussi dans le dossier Applications principal, supprimez ensuite cette copie.</p>
HTML
page en.lproj/conclusion.html <<'HTML'
<p><b>mikeTOTP is installed and running.</b></p>
<p>Look for the lock icon in the menu bar, then choose <b>Add account…</b>.
The app is in the Applications folder of your home folder.</p>
HTML
page fr.lproj/conclusion.html <<'HTML'
<p><b>mikeTOTP est installé et ouvert.</b></p>
<p>Cliquez sur le cadenas dans la barre des menus, puis choisissez <b>Add account…</b> pour ajouter un compte.
L’app se trouve dans le dossier Applications de votre dossier personnel.</p>
HTML
productbuild --distribution "$tmp/distribution.xml" --resources "$tmp/resources" --package-path "$tmp" "$tmp/mikeTOTP.pkg"

mkdir "$tmp/image"
cp "$here/mac-readme.html" "$tmp/image/1. Read me first - Lisez-moi.html"
cp "$tmp/mikeTOTP.pkg" "$tmp/image/2. mikeTOTP Installer.pkg"
hdiutil create -volname "mikeTOTP Installer" -srcfolder "$tmp/image" -fs HFS+ -format UDZO -ov "$out"
