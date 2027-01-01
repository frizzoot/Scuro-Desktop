# Changelog

## v0.1.0-alpha.5 (in development)

- **Open Workbench Shell** opens a shell in a machine without an SSH server, in a terminal
  window of its own. For other machines whose policy allows commands from the host, the
  action is **Open Shell**. If the image is too old, Desktop offers **Review Rebuild**, and
  **Restart** when the image has a new build that the machine does not run yet. This needs
  Scuro v0.1.0-alpha.5.
- **Guest Health** changes from **Starting** by itself when the machine answers. Before, it
  stayed until the next refresh.
- **New Machine** changes to the policy of the image that you select, and says so. It keeps
  a policy that you selected, and says if it is for another image.
- Desktop offers SSH only for an image that can have an SSH server. Before, it waited 15
  minutes for a `workbench` machine. For an image that does not declare a server, it waits two
  minutes and says that Scuro cannot confirm the server. Copies to a `workbench` machine use the
  commands from the host, also if its policy opens port 22.
- The review of **Build Image** shows the policy of the machines from the image: the sites,
  the connections and the commands from the host. The access of the builder VM has a
  section of its own. Desktop asks Scuro for the plan with the same options that the build
  uses, and asks again before the build starts. If the plan changed, you review it again.
- If Scuro cannot verify that a machine can open a shell, Desktop says so and does not ask
  for a rebuild.
- **Build Image** no longer lists `base`, because its machine only checks the host and powers off.
  **New Machine** says this if you select an installed `base` image.

## v0.1.0-alpha.4

- Added a review-first **Build Image** dialog in **Assets › Images** (gated on
  `image.build.json` and `image.build.builder`): discover built-in recipes or
  pick a local `spec.json` file, review packages, Debian archives, kernel,
  compression, policy, host limits and signing-key readiness, open signing-key
  setup or the build in a host terminal without sudo prompts in the WebView, and
  launch **New Machine** directly with the newly built image.

- **Assets › Vaults** can save and verify sealed vault backups with a
  compatible Scuro CLI. Both operations can be cancelled. Backups can also
  include a separate copy of the matching image build.

- **Settings › Home Panels** changes the order of the panels on Home, hides them or
  applies a layout preset. The sections of Home and other screens can be collapsed.

- The window opens and refreshes faster, because the desktop reads Scuro in parallel and
  prepares the first view early.

## v0.1.0-alpha.3

- The details of a running machine have the tab **Network Activity**: the sites that its
  programs tried to reach, with the exact result, a count and the last time. The
  list is read when you open it, come back to the window or select **Refresh**. This
  needs Scuro v0.1.0-alpha.3. With an older one, the recently blocked sites are there.
- The Network screen lists the same for all your running machines, with a filter for one
  machine, and Home shows the last sites that were blocked or failed.
- **Allow Read-Only** or **Allow Full Access** in the list of a machine gives access to one
  blocked site. **Block** ends the access to an allowed one. A review shows what changes now
  and at the next start. After a new rule, the list says if a new connection was seen.
- Home and Machines can block the networking of all your machines, or pause them all, and
  undo it. It shows what you asked for, what the administrator of the host holds, and
  why something stays blocked. This also needs Scuro v0.1.0-alpha.3.
- **Clone Machine** saves a stopped copy of a machine with its saved policy and image, and
  new storage. A review shows the access of the copy and the SSH keys that it accepts
  too. This also needs Scuro v0.1.0-alpha.3.
- When the administrator limits the vCPUs or the memory of all machines together, Home
  and Machines show how much of each limit is in use.

## v0.1.0-alpha.2

- The check of the measured boot lists its parts: the record of the virtual TPM, the
  image, and the kernel, policy and key exchange in use. This needs Scuro
  v0.1.0-alpha.2.
- **Open Logs** goes on with new text until the machine stops. This also needs Scuro
  v0.1.0-alpha.2.
- **New Machine** and **Edit Policy** can give a machine full access to any website. The
  review says that the machine can send data to any site. It is never the default, and
  it does not open the local network. Rules of the policy for the host and other machines
  stay as they are. This also needs Scuro v0.1.0-alpha.2.
- On Windows, the selected WSL distribution and its machines keep running while the
  desktop is open. Before, Windows stopped them soon after the last terminal closed.
  If machines run when you close the desktop, it can keep them running or stop them.

## v0.1.0-alpha.1

This is the first preview. Use it with Scuro v0.1.0-alpha.1.

- Create a machine from the default settings, a listed policy or a policy file.
  Review the image, resources and access first, then start it and open a terminal
  when SSH responds.
- Start, stop, restart, pause and resume a machine, change its label, copy files
  to or from it, and remove it. A change is refused if the machine was replaced
  after you opened it.
- Check that a port of a machine responds and that its measured boot is correct.
  Open its logs, or the console of an imported machine, in a terminal.
- Add and stop forwards from the host to a port in a machine.
- Review a policy, compare it with a machine, edit its common rules and apply
  exactly the changes on screen.
- Create projects, add and connect machines, and see why a check fails.
- Save the policy of a machine to a file, and start another machine from it.
- See routes, host access, forwards, images, kernels, vaults, disks, GPUs and
  the checks of the host. Delete a vault, a disk or an image after a review, or
  all images that cannot start.
- See which kernels, images and machines are older than the installed Scuro, and
  open the upgrade in a terminal.
- See the hosts that this one is paired with, check that one responds, and allow a
  connection to or from a machine there. Peers are experimental in Scuro.
- Find machines, projects, routes, screens and actions with Ctrl+K.
- Choose the WSL2 distribution on Windows. Every command uses that distribution
  and account.
- Packages for Debian, Ubuntu, Fedora and Arch, an archive for other Linux
  distributions and a ZIP file for Windows.

Known limits:

- Windows is experimental, and no program has a signature.
- A machine cannot be cloned here. Use `scuro clone` in a terminal.
- Without a systemd user session on Linux, a read is partial and the reason for
  the forwards is only `exit status 1`.
- Only NVIDIA GPUs of the Turing generation (GTX 16, RTX 20) or newer can go to a
  machine, and only on a Linux host. Machines without a GPU run on any host.
- The [platform checks](docs/platform-checks.md) list what is not tested yet.
