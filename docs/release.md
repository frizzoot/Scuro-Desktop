# Release steps

This page describes the release process for the maintainer. Each release has one
version, one revision and one set of files. If a file must change after the
release, a new version is necessary.

## What a release needs

| Gate | Evidence |
| --- | --- |
| Every change | `make check`, the interface test and `make packages` pass in the CI, and so do the tests on Windows. |
| Linux | The packages install, start, update and remove on the distributions in the [platform checks](platform-checks.md). The create, connect and return workflow passes with a real machine. |
| Windows | The same workflow passes on Windows 11 with WSL2 from the released ZIP file. The release notes say that Windows is experimental until the WSL2 host of Scuro qualifies. |
| Any preview | With the Scuro of the release, Desktop reads a working host without **Partial Read**. The known problems are in the changelog, and private vulnerability reporting is on. |

## Prepare

1. Set the version in `VERSION`, run `make resources` and commit both files. A
   test compares them.
2. Finish the section of that version in `CHANGELOG.md`. Its heading must be
   the version, without "(in development)", because the draft takes its text from
   there. A test compares it with `VERSION`.
3. After the merge, wait for the checks on `main`.

## Build the files

Push a tag that is the same as `VERSION`. Sign it with the key that signs the
tags of Scuro.

```sh
git checkout main
git pull
git tag -s "$(cat VERSION)" -m "Scuro Desktop $(cat VERSION)"
git push origin "$(cat VERSION)"
```

The **Draft release** workflow builds the files and attaches them to a draft that
only maintainers see. Its first job runs all checks and builds the files. Only
the second one, which runs none of that code, can write to the repository.

To build the same files on your own computer, run `make packages` in a clean
checkout. They are in `bin/release`. The same tools give the same files, so
`SHA256SUMS` can be compared. `BUILD.txt` lists the tools. `tools/go.mod` has the
version of the program that makes the packages, and `tools/go.sum` its checksum.

| File | Content |
| --- | --- |
| `scuro-desktop-VERSION-windows-x64.zip` | The program, `START-HERE.txt`, the license and the notices of others |
| `scuro-desktop-VERSION-linux-x86_64.tar.gz` | The same for Linux, with the menu entry and the icon |
| `.deb`, `.rpm`, `.pkg.tar.zst` | Packages with the program, the menu entry, the icon and the licenses |
| `SHA256SUMS`, `BUILD.txt` | The checksums, and the source and tools of the build |

## Check and publish

1. Download the files of the draft and check them with `SHA256SUMS`.
2. Run the platform cases with these files. Record the revision and the result in
   the [platform checks](platform-checks.md).
3. Sign the list and add the signature to the draft:

   ```sh
   ssh-keygen -Y sign -f ~/.ssh/YOUR-TAG-KEY -n scuro-desktop-release SHA256SUMS
   mv SHA256SUMS.sig SHA256SUMS.sshsig
   ```

4. Read the notes, then publish the draft as a pre-release.
5. On `main`, set the next version with `-dev` in `VERSION`, such as
   `v0.1.0-alpha.3-dev`, run `make resources` and add its heading with
   "(in development)" to `CHANGELOG.md`.

If a problem is found after the publication, release a new version. Do not replace
files of a published release.

## A Mac

No release has an application for a Mac yet. On a Mac with Apple silicon and the command line
tools of Xcode, this builds one and checks its ZIP file:

```sh
make setup mac-package
```

The CI runs it for every change. The result is `bin/release/scuro-desktop-VERSION-macos-arm64.zip`
with **Scuro Desktop**, for macOS 14 or later. It has the hardened runtime of Apple and asks for no
exception from it.

A release needs these steps too:

1. Join the Apple Developer Program and make a certificate of the type **Developer ID
   Application**. Keep its key on one Mac. Without this signature, macOS refuses a downloaded copy
   until its user allows it in **System Settings**, **Privacy & Security**.
2. Save a password for the notary service of Apple on that Mac with
   `xcrun notarytool store-credentials PROFILE`.
3. Build the files from the tag, with the name of the certificate. Apple checks the ZIP file, and
   its answer goes into the application, so the ZIP file is made again after that.

   ```sh
   SIGN_IDENTITY="Developer ID Application: NAME (TEAM)" make mac-package
   xcrun notarytool submit bin/release/scuro-desktop-*-macos-arm64.zip --keychain-profile PROFILE --wait
   xcrun stapler staple "bin/Scuro Desktop.app"
   sh packaging/mac/package.sh bin/release
   spctl --assess --type execute --verbose "bin/Scuro Desktop.app"
   ```

4. Add the file and its line in `SHA256SUMS` to the draft before you sign the list.
5. Run the cases for a Mac in the [platform checks](platform-checks.md#mac) with a real host.
6. Describe a Mac in [Install, update and remove](install.md). To install or update, the user puts
   the application into **Applications**. To remove it, the user puts it into the Trash. Its settings
   stay in `~/Library` then: `Application Support/scuro-desktop`, `WebKit/io.scuro.desktop`,
   `Caches/io.scuro.desktop` and `Preferences/io.scuro.desktop.plist`.

The draft workflow cannot do this, because it has no certificate. Do not give one to a workflow
that runs for pull requests.

## Licenses

`packaging/notices.go` collects the license of every Go module and frontend
package in the programs. It stops if a module has none. Do not add a picture or
a font of others without a license that lets everyone share it.
