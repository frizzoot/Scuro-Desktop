# Contributing to Scuro Desktop

Read the [architecture](docs/architecture.md), the [roadmap](docs/roadmap.md) and the contributor
agreement below first. For a larger change, open an issue before you start. Keep each change small
enough to be tested separately.

## Build and check

Follow the [setup instructions](README.md#build-from-source), and run `make check` after each
change. It builds the interface, checks Svelte and TypeScript, checks the Go formatting, runs vet
and the Go tests, and tests the code that calls Scuro with the race detector. The interface must
be built before any Go command that embeds it.

After the build, `npm --prefix frontend test` tests the interface. The test uses the Chromium
browser at `/usr/bin/chromium`. To use another browser, set `CHROMIUM` to its absolute path. The
test replaces the Wails binding with local test data. Keep test data out of the application
itself.

Build Desktop for both systems with `make build` and `make windows`. `make packages` builds the
[release files](docs/release.md) from a clean checkout. On a Mac, `make mac` builds
`bin/Scuro Desktop.app`.

After a change of `VERSION`, `icon/icon.ico` or `icon/winres.json`, run `make resources` and
commit `rsrc_windows_amd64.syso`. Windows reads the icon, the version and the manifest of the
program from this file.

After a change to the code that calls Scuro, compare the screens with the output of Scuro on a
test host, as the same user: **Machines** with `scuro ps -a -json`, the inventory with
`scuro report -json`, **Host Checks** with `scuro doctor -json`, and **Upgrades** with
`scuro upgrade -check -json -offline`. Then make a change on the command line and select
**Refresh**. Finally, close the window and check that the state of the VM did not change.

For a change to an operation on machines, use a test VM. Create it, open a terminal and save a
file in the home directory. Stop and start the VM, and read the file again. Then restart it from
the command line while its details are open, and check that Desktop refuses an action on the
previous start. Close the window during a start, and check that the start continues.

For Windows changes, repeat these tests in WSL2 with a distribution that is not the default.
Record the versions, and each test that was not possible.

For changes to the Windows title bar, test dragging, resizing, minimizing, maximizing, restoring
and closing the window on Windows. Test the buttons also before the first refresh is complete. The
browser tests check only the commands that are sent to Wails. Only a test on Windows can show how
the window moves and changes its size.

## Code and writing

- Put Go tests next to the code that they test, and use synthetic data. Keep host paths, account
  details, build output and credentials out of the repository.
- Use one documented Scuro operation for each action. Add a test for each reply and each relevant
  exit status.
- Write documentation, the changelog and pull requests in plain English. For each change, state
  the previous behavior, the new behavior and why it matters to the user. Keep the texts in the
  window short, and use the same term for the same thing everywhere, as in the [Scuro
  glossary](https://github.com/frizzoot/Scuro/blob/main/docs/glossary.md). Use Title Case for
  controls and sentence case for instructions. Write commands and options exactly as they are.
  State the effect of each action and how to recover from an error.
- Use the same Linux terms as Scuro. Write **directory** for a path on a Linux host, in a WSL
  distribution or in a machine. Write **folder** only for a place that the user chooses on their own
  computer, because Windows and macOS use this word in their dialogs.
- Write a commit subject in sentence case that states what changes, and explain the reason in the
  body. Use your GitHub user name and GitHub noreply address. Keep personal details out of
  commits.

## Contributor License Agreement (CLA)

By submitting a pull request, patch, or other contribution to this repository, you agree to the following terms:

1. **Original Work \& Authority.** You represent that your contribution is your original creation and that you have the legal right to submit it under these terms.
2. **Open-Source License.** You license your contribution under the same open-source license that governs this repository (Apache License, Version 2.0).
3. **Commercial \& Relicensing Grant.** You grant **@frizzoot** (and any future legal entity managing the Scuro Project) a perpetual, worldwide, non-exclusive, irrevocable, royalty-free license to use, reproduce, modify, distribute, sublicense, and incorporate your contribution into both open-source releases and separate commercial editions or hosted services.
4. **No Trademark Rights.** Submitting a contribution does not grant you any rights to use the **Scuro™** name, logo, or trademarks.

If you do not agree to these terms, please do not submit a pull request.
