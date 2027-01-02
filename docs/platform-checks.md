# Platform checks

This page records the manual tests, and the tests that have not been done yet.
A preview for a platform requires the tests of that platform, because a
successful build or a test with simulated replies does not prove that Desktop
works there. The [release steps](release.md#what-a-release-needs) use these results.

| Status | Meaning |
| --- | --- |
| Pass | The test passed on that platform with a real host. |
| Stand-in | The test passed with the real application, the Scuro commands and the daemon, but with a replacement for the Scuro helper, so no VM ran. |
| Part | Only a part of the test was done. The notes describe what is missing. |
| Tests | Only the automated tests cover this. No manual test was done. |
| Not Run | The test has not been done yet. |

## Cases

The cases ran on 2026-12-23 with the development versions of Desktop and Scuro
of that day, and N14 on 2026-12-24. N15 ran on 2026-12-25 with the ZIP file of a
candidate for v0.1.0-alpha.1. After a fix, the affected cases and every Linux
distribution ran again. N16 to N19 are new in v0.1.0-alpha.2 and ran on
2026-12-27 with development versions of it: N16 to N18 with Desktop 1ea05eb, and
N19 with 8ca19d4. The ZIP file of the release, which has a small later change to
N19, then ran the main steps of these four cases on Windows 11 on the same day.
The other cases were not repeated for v0.1.0-alpha.2. N20 to N23 are new in
v0.1.0-alpha.3. N24 to N26 are new in v0.1.0-alpha.4 and ran on 2026-12-31 on
Windows 11, with the ZIP file of the release and the `.deb` of Scuro
v0.1.0-alpha.4 in Ubuntu in WSL2. The files of a release exist only after its tag,
so the results with them are added on `main` after the release. N27 is new in
v0.1.0-alpha.5 and ran on 2026-12-31 on Windows 11 with development versions.

| Case | Linux | Windows 11 |
| --- | --- | --- |
| N1. Missing Scuro, stopped service, old report, empty host, failed host check | Stand-in | Part |
| N2. Two distributions with the same VM name, a name with spaces, another WSL default | Does not apply | Tests |
| N3. Removed distribution, changed account, failed selection, **Use WSL Default** | Does not apply | Part |
| N4. Create, wait for SSH, save a file, stop, start and read it again | Pass | Pass |
| N5. Capacity shortfall, delayed SSH, failed start, pending close, lost reply | Stand-in | Tests |
| N6. Policy that changed after its review, live change with a failed save | Stand-in | Part |
| N7. Remove a machine, then its vault and an imported disk | Part | Part |
| N8. Policy file from a path with spaces, cancel, then create | Stand-in | Not Run |
| N9. Failed project rule, restricted account, blocked route, return by keyboard | Stand-in | Part |
| N10. Window sizes, themes, scaling and long names | Part | Part |
| N11. Drag, Snap, resize, minimize, maximize and close at 100%, 125% and 150% | Does not apply | Part |
| N12. Debian, Fedora and Arch | Part | Does not apply |
| N13. Paired hosts: list, check, lost connection, removed trust, a connection between two machines | Part | Part |
| N14. Delete an image after its review, and an image that was built again after the review | Pass | Not Run |
| N15. **Upgrades** beside `scuro upgrade -check`, then **Open Upgrade**, a stopped machine with a vault and a restart | Not Run | Pass |
| N16. **Measured boot** of a machine: the list of parts, and with a Scuro v0.1.0-alpha.1 that sends no list | Tests | Pass |
| N17. **Open Logs** of a running machine: new text appears, the machine stops, the window closes early | Tests | Pass |
| N18. **Any Website, Full Access**: a new machine sends data to a site, the review names the risk, the local network stays blocked | Tests | Pass |
| N19. WSL stops a distribution without a program: machines keep running while Desktop is open, then **Keep Running**, **Stop and Close** and **Cancel** | Does not apply | Pass |
| N20. **Network Activity** of a machine, on the Network screen and on Home: a site is blocked, **Allow Read-Only**, the site opens, **Block** | Tests | Tests |
| N21. Block the network of all machines and pause them all, then reverse both, also while a block or pause by root is active | Tests | Tests |
| N22. **Clone Machine**: the review, the copy is stopped with empty storage, and it starts | Tests | Tests |
| N23. A limit for all machines is set with `scuro limits set`: Home and Machines show its use, and a start that would exceed it is refused | Tests | Tests |
| N24. **Build Image**: a recipe and a `spec.json` file, a signing key that is not trusted yet, the build in a terminal, then **New Machine** with the image | Tests | Part |
| N25. Back up a vault with its image build, cancel a backup, verify the file, and a wrong recovery key | Tests | Pass |
| N26. **Home Panels**: change the order, hide a panel, choose a preset, collapse a section, restart Desktop | Tests | Pass |
| N27. Build `workbench`, create a machine and **Open Workbench Shell**: `nano`, another window size, `exit`. An image from alpha 4 gets **Review Rebuild**. A `debian` machine keeps **Open Terminal** | Tests | Part |
| N28. **Live View** of a running machine: a blocked site appears, **Allow Read-Only**, the log follows, the machine stops and starts, Desktop closes and no `scuro` command stays | Tests | Tests |
| N29. **Block Network** of one machine: a download stops, **Open Terminal** still works, **Restore Network** | Tests | Tests |
| N30. **Review Rebuild** of `workbench` from **Upgrades**: the review beside `scuro upgrade -check -image workbench`, the build in the terminal, **Refresh Images**, the restart of its machine. A change after the review builds nothing | Tests | Tests |
| N31. A remote host: **Add Host** with the right and with a wrong fingerprint, machines, **Live View**, a terminal, a copy in both directions, **Save Policy**, a lost connection, a changed host key, a switch to another host, **Remove** | Part | Tests |
| N32. A terminal in **Live View**, as a shell and with SSH: `nano` and `less`, a selection and its copy, a paste of two lines, Ctrl+], another window size, a keyboard with AltGr, an input method, a screen reader, then close the details and Desktop. No program of it stays in the machine | Part | Tests |
| N33. **Build Image** of `workbench` with **Programs for 64-bit ARM (experimental)**: the review, the build in the terminal, **New Machine**, `uname -m` in its shell, **Programs** in the details of the image and of the machine | Tests | Tests |

### Notes for Linux

- **N1.** Desktop named the cause each time, and **Refresh** recovered without a
  restart. An account without permission to use Scuro gets the command that root
  must run.
- **N4.** The `.deb` ran in Ubuntu in WSL2, and its window opened on Windows 11. It
  created and started a real VM, and opened its terminal. A file in the VM was still
  there after a stop and a start. The same case in a Linux desktop session is open.
- **N5.** The Scuro command was stopped while the service still started the
  machine. The result was **Unconfirmed**, the machine was started once, and
  **Activity** still showed the result after a later change. Closing the window
  during a start asked first. Delayed SSH and a capacity shortfall are only in
  the automated tests.
- **N6.** A change in the terminal after the review made Desktop refuse the
  apply. The policy of the terminal stayed. The failed save is only in the
  automated tests.
- **N7.** The real VM was removed and its vault deleted. The rest ran with a
  stand-in: an imported disk was deleted after its review, and Desktop refused a
  disk without an ID and the vault of a running machine. Replaced storage is only
  in the automated tests.
- **N8.** The path had spaces and a letter outside ASCII. Cancel created nothing.
  The saved policy had the rules of the file.
- **N9.** An account saw the machine of another account in the list. Desktop
  showed no rule of it, and Scuro refused to stop or pause it.
- **N10.** 36 views had no cut control and no side scroll at 740 × 520,
  1120 × 760 and 1390 × 860, in both themes. Two sizes were repeated at 200%.
  High contrast is open.
- **N13.** Two Scuro services on one computer were paired over SSH. The adapter
  listed the other host on both sides, and the check confirmed its key. It named
  the cause when SSH was stopped, when the other host had removed the trust and
  when only the other host could connect. The other end of the test on Windows 11
  was a VM on a Linux host.
- **N14.** Desktop refused to delete an image that was built again after the
  review, and deleted it after a new one.
- **N31.** The adapter and the page ran in a browser, with OpenSSH 9.6 and two emulated
  Ubuntu hosts, one of them with a running machine. The list, **Live View**, copies of 20 MB in
  both directions and **Save Policy** worked. While one host was frozen during a read, the other
  host could be used immediately, and no data of the frozen host appeared later. The next read
  after a lost connection worked. A changed host key was refused. The application window, a terminal
  window and a real network are not tested yet.
- **N32.** The adapter and the page ran in a browser, with an emulated Ubuntu host and a real machine
  on it. `nano`, `less` and `top` worked as a shell and with SSH, and followed the size of the window.
  The connection was cut while a program ran. The page reported this immediately, and the
  program in the machine ended. The application window, a keyboard with AltGr, an input method and a
  screen reader are not tested yet.

### Notes for Windows 11

- **N1.** A distribution without Scuro shows that Scuro is missing.
- **N3.** The selection returned from a distribution without Scuro. The rest is in
  the automated tests.
- **N4.** A file of 2 GB was copied to a real VM and was still there after a stop and
  a start. A copy that was cancelled before that did not harm the next one.
- **N6 and N7.** Comparing, applying and editing a policy passed, and so did
  removing a machine and deleting its vault. A change in the terminal after the
  review made Desktop refuse the apply. An imported disk is open.
- **N9.** The project and connection workflow passed. A restricted account is open.
- **N10 and N11.** The window passed on one monitor at several scales. The CI places
  real windows on Windows Server 2025. Two monitors and Snap Layouts are open.
- **N13.** WSL2 was paired with a second computer over SSH. Desktop listed that
  host, and the check confirmed its key. A VM read a page from a VM on the other
  computer after **Edit Policy** allowed the route. When the other host had removed
  the pairing, the connection failed.
- **N15.** The page showed the same components as `scuro upgrade -check -offline`.
  After the image was built again, the stopped machine was **Outdated**. **Open
  Upgrade** changed its vault in the terminal. The machine then started on the new
  image, and its file was still there.
- **N16.** A Scuro that sends no list is only in the automated tests.
- **N18.** In the machine, a public site answered. An address of the local network
  was refused.
- **N19.** With all terminals closed, the distribution stayed on while Desktop was
  open. After **Keep Running**, it stayed on without Desktop. After **Stop and
  Close**, WSL stopped it. With `instanceIdleTimeout=-1` in `.wslconfig`, Desktop
  closed without a question and the distribution stayed on.
- **N24.** The `base` and `workbench` recipes were built in the terminal and
  started. `base` fetches one page and powers off, and `workbench` ran a command
  from the host. With Scuro installed from source, the dialog found no recipes. A
  `spec.json` file is only in the automated tests.
- **N27.** A `workbench` image from alpha 4 got **Review Rebuild**. After the build, the
  machine restarted from Desktop and its shell opened. The programs in the shell and a
  `debian` machine are open.

### Mac

No release has an application for a Mac yet. On 2027-01-01, the application from `make mac` ran on
a computer of GitHub with Apple silicon and macOS 26. The host was a stand-in on the same computer,
which Desktop reached over a real SSH connection.

| Case | Result |
| --- | --- |
| A saved remote host: the login, Home and the details of a machine | Stand-in |
| **Live View** and a terminal in it: typed text, an accent with the Option key, a paste, colors, an editor, Ctrl+C, `exit` | Stand-in |
| **Open Terminal** opens the login in Terminal | Stand-in |
| **Save Policy** opens the dialog of macOS with the name of the file | Stand-in |
| The Command key for the shortcuts, Tab to a button, both themes, **Quit** | Stand-in |
| N31 and N32 with a real host and a real machine, also a copy and **Add Host** | Not Run |
| A copy from a release that the user downloaded, its update and its removal | Not Run |

## Linux distributions

One build ran on each distribution as a regular account, with the packages of that
distribution and a stand-in helper. It read the host, started a saved machine,
changed a label and created a machine. The build needs glibc 2.34, GTK 3 and
WebKitGTK 4.1.

| Distribution | WebKitGTK | Result |
| --- | --- | --- |
| Debian 12 | 2.50.6 | Stand-in |
| Debian 13 | 2.52.6 | Stand-in |
| Ubuntu 22.04 | 2.50.4 | Stand-in |
| Ubuntu 24.04 | 2.52.6 | Stand-in |
| Ubuntu 26.04 | 2.52.0 | Stand-in |
| Fedora 45 | 2.54.1 | Stand-in |
| Arch, 2026-12-23 | 2.54.5 | Stand-in |

These runs used X11, the Openbox window manager and software rendering in a
container. Wayland, GNOME, KDE Plasma and a graphics card are open. **Open
Dashboard** opened in xterm. Without a terminal, Desktop showed the command to
run. The other launchers are open.

WebKitGTK can show an empty window with the NVIDIA driver. If this happens, start
Desktop with `WEBKIT_DISABLE_DMABUF_RENDERER=1`. The background then has no blur.
This is not checked on an NVIDIA host.

## Packages

Each package was installed with the package manager of the distribution, which
also installed GTK and WebKitGTK. Desktop then started as a regular account, and
the package was updated, set back to the earlier version, removed and installed
again. Each time, the settings of the account and the files of Scuro stayed the
same, and nothing of the package was left after a removal.

| Package | Distributions | Result |
| --- | --- | --- |
| `.deb` | Debian 13, Ubuntu 22.04, Ubuntu 26.04 | Pass, without a Scuro. In Ubuntu in WSL2, it ran with Scuro and a real VM. |
| `.rpm` | Fedora 45 | Pass, without a Scuro |
| `.pkg.tar.zst` | Arch, 2026-12-23 | Pass, without a Scuro |
| `.zip` | Windows 11 | Part. The program from the ZIP file ran the cases of 2026-12-23. In Wine, it starts from a path with spaces and asks for WebView2. |

Two builds of one revision in different folders gave the same files. The ZIP file
that GitHub made for a candidate was the same as one from another computer. The
Linux programs differed only in the version text of the C compiler and the build
IDs, because one computer had an older update of the compiler. The menu
entry is not checked in a desktop environment.

## Defects found

| Defect | State |
| --- | --- |
| A reason with a detail line read as one sentence. | Fixed |
| On Windows, a renamed program started with new display settings. | Fixed, open on Windows 11 |
| Guest kernels were always missing, and the bottom bar said **Partial Read**, because Scuro had changed the name of that list. | Fixed |
| Buttons moved when a check returned, a question opened or a message appeared in a window. | Fixed |
| Without a font for symbols, as on a minimal Fedora, the arrows of the sections in the details show as boxes. | Fixed |
| The bottom bar cuts a long system name, such as the one of Fedora. | Fixed. A window of 960 pixels or less still cuts it and shows all of it under the pointer. |
| Without a systemd user session, the read is partial and the reason for the forwards is only `exit status 1`. | Open in Scuro |

## Repeat a check

Use a test account and disposable machines. Do not interrupt a change on a
machine that you need. Stop the Scuro command of a test machine instead. Keep
reports, hostnames and paths of a real host out of this page.

Record the following for each run. Run a case again after a change of the
adapter, a runtime package or the build.

```text
Case and status:
Desktop revision and SHA-256 of the program:
Scuro revision:
System, desktop session or WSL2 version:
WebKitGTK or WebView2 version, terminal and scale:
Expected and observed:
```
