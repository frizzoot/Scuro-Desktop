#!/bin/sh
# Put bin/Scuro Desktop.app into a ZIP file, and check the file.
#
#   sh packaging/mac/package.sh OUTDIR
set -eu
umask 022
[ "$#" -eq 1 ] || { echo "Usage: sh packaging/mac/package.sh OUTDIR" >&2; exit 2; }
cd "$(dirname "$0")/../.."
app="Scuro Desktop.app"
tag=$(cat VERSION)
mkdir -p "$1"
zip="$1/scuro-desktop-$tag-macos-arm64.zip"
rm -f -- "$zip"
ditto -c -k --norsrc --keepParent "bin/$app" "$zip"

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
unzip -q "$zip" -d "$work" # without the special handling that Finder and ditto have
codesign --verify --strict "$work/$app"
diff -r "bin/$app" "$work/$app"
"$work/$app/Contents/MacOS/scuro-desktop" -version | grep -qF "$tag"
shasum -a 256 "$zip"
