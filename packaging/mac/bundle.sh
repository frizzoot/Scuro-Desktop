#!/bin/sh
# Put bin/scuro-desktop into an application for a Mac: bin/Scuro Desktop.app.
# The signature has no identity, so it is only for the Mac that builds it.
set -eu
umask 022
cd "$(dirname "$0")/../.."
app="bin/Scuro Desktop.app"
number=$(sed 's/^v//; s/-.*//' VERSION) # Apple accepts only numbers
rm -rf -- "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
sed "s/@NUMBER@/$number/" packaging/mac/Info.plist > "$app/Contents/Info.plist"
plutil -lint -s "$app/Contents/Info.plist"
install -m 0755 bin/scuro-desktop "$app/Contents/MacOS/"
install -m 0644 icon/icon.icns LICENSE "$app/Contents/Resources/"
go run packaging/notices.go > "$app/Contents/Resources/THIRD-PARTY-NOTICES.txt"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
