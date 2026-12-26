#!/bin/sh
# Build the release packages for Windows and Linux from a clean checkout.
#
#   sh packaging/build.sh OUTDIR
#
# OUTDIR must not exist. It gets a ZIP file for Windows, an archive and a
# package for each Linux family, SHA256SUMS and BUILD.txt, which records the
# source and the tools. The same source and tools give the same files.
set -eu
umask 022
export LC_ALL=C TZ=UTC

nfpm=github.com/goreleaser/nfpm/v2 # tools/go.mod has the version
glibc=2.34 # the oldest version that packaging/nfpm.yaml accepts

stop() { echo "$1" >&2; exit 1; }

[ "$#" -eq 1 ] || { echo "Usage: sh packaging/build.sh OUTDIR" >&2; exit 2; }
out=$(realpath -m -- "$1")
[ ! -e "$out" ] || stop "The output directory exists: $out. Choose a new one."
[ -z "${TMPDIR-}" ] || TMPDIR=$(realpath -- "$TMPDIR") # the tools run in several folders
cd "$(dirname "$0")/.."
for tool in go npm git zip unzip tar gzip objdump cc sha256sum; do
  command -v "$tool" > /dev/null || stop "$tool is missing."
done
[ -z "$(git status --porcelain)" ] || stop "The checkout has changes. Commit or remove them first."

GOTOOLCHAIN=$(sed -n 's/^toolchain //p' go.mod) # not a newer one that is installed
export GOTOOLCHAIN
tag=$(cat VERSION)
case $tag in
  *[!a-z0-9.-]*) stop "VERSION is not a version: $tag." ;;
  v[0-9]*) ;;
  *) stop "VERSION is not a version: $tag." ;;
esac
revision=$(git rev-parse HEAD)
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
export SOURCE_DATE_EPOCH

make setup
make build windows
[ "$(bin/scuro-desktop -version)" = "Scuro Desktop $tag ($(git rev-parse --short=12 HEAD))" ] ||
  stop "The Linux program reports another version."
needs=$(objdump -T bin/scuro-desktop | grep -o 'GLIBC_[0-9][0-9.]*' | sort -Vu | tail -n 1)
[ -n "$needs" ] || stop "The Linux program does not say which glibc it needs."
[ "$(printf '%s\n' "${needs#GLIBC_}" "$glibc" | sort -V | tail -n 1)" = "$glibc" ] ||
  stop "The Linux program needs $needs. Build it on an older distribution."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
trap 'exit 1' HUP INT TERM
case $work in *[!A-Za-z0-9/._-]*) stop "TMPDIR has a special character: $work." ;; esac
files="$work/files"
mkdir "$files"
go run packaging/notices.go > "$work/THIRD-PARTY-NOTICES.txt"

# folder NAME PROGRAM SYSTEM: a folder with one program and its texts.
folder() {
  mkdir "$work/$1"
  install -m 0755 "$2" "$work/$1/"
  sed "s/@VERSION@/$tag/" "packaging/$3/START-HERE.txt" > "$work/$1/START-HERE.txt"
  install -m 0644 LICENSE "$work/$1/LICENSE.txt"
  install -m 0644 "$work/THIRD-PARTY-NOTICES.txt" "$work/$1/"
}
windows=scuro-desktop-$tag-windows-x64
linux=scuro-desktop-$tag-linux-x86_64
folder "$windows" bin/scuro-desktop.exe windows
folder "$linux" bin/scuro-desktop linux
install -m 0644 packaging/linux/scuro-desktop.desktop icon/icon.png icon/icon.svg "$work/$linux/"
find "$work" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +

(cd "$work" && find "$windows" -type f | sort | zip -X -q "$files/$windows.zip" -@)
tar -C "$work" --sort=name --owner=0 --group=0 --numeric-owner -cf - "$linux" | gzip -9n > "$files/$linux.tar.gz"
# nfpm does not expand variables in the paths of the contents.
sed "s|\${STAGE}|$work/$linux|g" packaging/nfpm.yaml > "$work/nfpm.yaml"
go build -C tools -o "$work/nfpm" "$nfpm/cmd/nfpm"
# GitHub changes a name with "~", so the packages do not get their usual names.
for format in deb rpm archlinux; do
  # An alpha must sort before its release, and alpha.2-dev before alpha.2, so
  # every "-" changes. Arch has its own rule for this.
  case $format in
    archlinux) suffix=pkg.tar.zst before= ;;
    *) suffix=$format before='~' ;;
  esac
  PACKAGE_VERSION=$(printf '%s' "${tag#v}" | sed "s/-/$before/g")
  export PACKAGE_VERSION
  "$work/nfpm" package -f "$work/nfpm.yaml" -p "$format" -t "$files/$linux.$suffix" > /dev/null
done

# The archives must contain the programs that were built.
unzip -p "$files/$windows.zip" "$windows/scuro-desktop.exe" | cmp - bin/scuro-desktop.exe
tar -xzOf "$files/$linux.tar.gz" "$linux/scuro-desktop" | cmp - bin/scuro-desktop

cat > "$files/BUILD.txt" <<EOF
Scuro Desktop $tag

Revision      $revision
Committed     $(date -u -d "@$SOURCE_DATE_EPOCH" '+%Y-%m-%d %H:%M:%S UTC')
Signed        No program in this release has a signature.
Build system  $(. /etc/os-release && echo "$PRETTY_NAME"), $(uname -m)
Go            $(go env GOVERSION)
Node.js       $(node --version), npm $(npm --version)
C compiler    $(cc --version | head -n 1)
WebKitGTK     $(pkg-config --modversion webkit2gtk-4.1), GTK $(pkg-config --modversion gtk+-3.0)
Packages      $(go list -C tools -m "$nfpm")
Linux needs   $(printf '%s' "$needs" | tr '_' ' '), GTK 3, WebKitGTK 4.1

$(sha256sum bin/scuro-desktop bin/scuro-desktop.exe)

The build flags are in the Makefile. To repeat the build, run
sh packaging/build.sh OUTDIR in a checkout of the revision with the same tools.
EOF
(cd "$files" && sha256sum -- * > "$work/SHA256SUMS" && mv "$work/SHA256SUMS" .)
mkdir -p "$(dirname "$out")"
cp -R "$files" "$out"
cat "$out/SHA256SUMS"
