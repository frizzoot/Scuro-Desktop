#!/bin/sh
# Put bin/scuro-desktop into an application for a Mac: bin/Scuro Desktop.app.
# Without SIGN_IDENTITY, the signature names nobody. macOS then opens the
# application only on the Mac that builds it, or after a change in its settings.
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
# Apple notarizes only an application with the hardened runtime and a timestamp.
# Desktop needs no exception from that runtime.
case ${SIGN_IDENTITY:--} in
  -) codesign --force --options runtime --sign - "$app" ;;
  *) codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$app" ;;
esac
codesign --verify --strict "$app"
