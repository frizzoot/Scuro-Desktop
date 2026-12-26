# Contributing to Scuro Desktop

Read the [architecture](docs/architecture.md), [what is planned and left
out](docs/roadmap.md) and the contributor agreement below. For a larger change,
open an issue first. Keep each change small enough to test on its own.

## Build and check

Follow the [setup instructions](README.md#build-from-source). Run `make check`
after a change. It builds the interface, checks Svelte and TypeScript, checks Go
formatting, runs vet and the Go tests, and checks the adapter with the race detector.
The frontend build must run before a Go command that embeds the interface.

Run `npm --prefix frontend test` after the build to check the interface. The
test uses the installed Chromium browser at `/usr/bin/chromium`. To select a
different executable, set `CHROMIUM` to its absolute path. The test uses a
local fixture in place of the Wails binding. Keep test data out of the app.

Build both targets with `make build` and `make windows`. `make packages` builds
the [release files](docs/release.md) from a clean checkout.

After a change of `VERSION`, `icon/icon.ico` or `icon/winres.json`, run `make
resources` and commit `rsrc_windows_amd64.syso`. Windows reads the icon, the
version and the manifest of the program from it.

For a change to how the
desktop calls Scuro, check the result on a test host. Compare **Machines** with
`scuro ps -a -json`, the inventory with `scuro report -json`, **Host Checks** with `scuro doctor -json` and **Upgrades**
with `scuro upgrade -check -json -offline` as the same user. Make a change in the CLI, select **Refresh**, then close the window and
confirm that the VM state did not change.

For a change to a machine operation, use a test VM. Create it, open a terminal
and save a file in the home directory. Stop the VM, start it and read the file
again. Restart it from the CLI while its details are open, and confirm that the
desktop refuses an action on the old boot. Close the window during a start and
confirm that the start continues.

Repeat in WSL2 for Windows changes, with a distribution that is not the
default. Record the versions and any checks you could not run.

For Windows title bar changes, check dragging, resizing, minimizing, maximizing,
restoring and closing the app on Windows. Check the buttons before the host
read finishes. The browser tests check the commands sent to Wails. Only a
native test can confirm how Windows moves and resizes the window.

## Code and writing

- Put Go tests next to the code they check. Use synthetic data. Keep host paths,
  account details, build output and credentials out of the repository.
- Use one documented Scuro operation per action. Add a contract test for each
  reply and each relevant exit status.
- Use ASD-STE100 Issue 9 and the [Scuro glossary](https://github.com/frizzoot/Scuro/blob/main/docs/glossary.md).
  Use Title Case for controls and sentence case for instructions. Spell commands
  and options exactly. State the effect of each action and how to recover from a failure.
- Use a sentence-case commit subject that says what changes. In the body, explain why.
  Use your GitHub handle and GitHub noreply address. Keep personal details out of commits.

## Contributor License Agreement (CLA)

By submitting a pull request, patch, or other contribution to this repository, you agree to the following terms:

1. **Original Work \& Authority.** You represent that your contribution is your original creation and that you have the legal right to submit it under these terms.
2. **Open-Source License.** You license your contribution under the same open-source license that governs this repository (Apache License, Version 2.0).
3. **Commercial \& Relicensing Grant.** You grant **@frizzoot** (and any future legal entity managing the Scuro Project) a perpetual, worldwide, non-exclusive, irrevocable, royalty-free license to use, reproduce, modify, distribute, sublicense, and incorporate your contribution into both open-source releases and separate commercial editions or hosted services.
4. **No Trademark Rights.** Submitting a contribution does not grant you any rights to use the **Scuro™** name, logo, or trademarks.

If you do not agree to these terms, please do not submit a pull request.
