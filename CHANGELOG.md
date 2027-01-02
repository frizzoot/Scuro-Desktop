# Changelog

## v0.1.0-alpha.5 (in development)

- **Open Workbench Shell** opens a shell in a machine without an SSH server, such as a machine
  with the `workbench` image. Previously, Desktop could only log in over SSH, so these machines
  had no terminal. The shell opens in a separate terminal window. For other machines whose policy
  allows commands from the host, the action is named **Open Shell**. If the image is too old for
  this function, Desktop offers **Review Rebuild**. If the image already has a new build that the
  machine does not use yet, Desktop offers **Restart**. Requires Scuro v0.1.0-alpha.5.
- **Live View** is a new tab in the details of a running machine, which updates automatically. It
  displays the use of the CPU, the memory, the disks and the data budget, the blocked requests,
  the recent network activity and the console log. **Allow Read-Only** opens the review of a rule
  for a blocked site. Three layouts and a movable divider change the space for each part. Requires
  Scuro v0.1.0-alpha.5.
- **Terminal in Live View.** If Live View is open, **Open Shell** and **Open Terminal** display
  the terminal there instead of the console log, next to the blocked requests. The effect of a
  program on the network is then visible while the program runs. Ctrl+] returns the keyboard to
  Desktop, and Desktop asks for confirmation before it pastes more than one line. Scuro processes
  the output of the machine on the host and sends the window only text and colors. The other tabs
  still open a separate terminal window. Requires Scuro v0.1.0-alpha.5.
- **Block Network** blocks the network of a single running machine, and **Restore Network** ends
  the block. Previously, a block always applied to all machines of the user. Logins, commands and
  file copies from the host still work, so the machine can be examined while it cannot send data
  anywhere. Requires Scuro v0.1.0-alpha.5.
- **Review Rebuild** builds an installed image again, for example with a newer guest kernel. The
  action is in **Host**, **Upgrades** and in the details of an image. The review lists the changes
  to the kernel, the guest agent and the packages, the resources of the builder, the signing key,
  and the machines that use the image. The build then runs in a terminal, and starts only if
  nothing has changed since the review. **Use the newer packages** also updates the Debian
  packages. This is available for images from the isolated builder, such as `workbench`. Requires
  Scuro v0.1.0-alpha.5.
- **Build Image** can save the recipe of a custom spec file with the image. **Review Rebuild** can
  then build the image again without the file. The review shows whether the recipe is saved.
- **Build Image** has a new option, **Programs for 64-bit ARM (experimental)**. It builds an image
  with the Debian packages for ARM. A machine with this image runs on an x86-64 host and
  translates the programs while they run. The details of the image and of the machine show the
  type of the programs under **Programs**. Requires Scuro v0.1.0-alpha.5.
- **Remote hosts.** Desktop can now manage Scuro on another Linux computer over SSH. **Add Host**
  in the host menu of the header adds the computer after its host key was compared once. Machines,
  policies, **Live View**, terminals and file copies then work in the same way as on the local
  computer. Desktop uses the SSH client of the operating system and an SSH key, never a password.
  **Change Host** is now also available on Linux. Requires Scuro v0.1.0-alpha.5 on the remote
  computer. With an older version, file copies and changes to policies are not available there.
- **Guest Health** now changes from **Starting** automatically as soon as the machine responds.
  Previously, it did not change until the next refresh.
- **New Machine** now selects the policy that belongs to the selected image, and reports this
  change. Previously, it kept the policy of another image, which could be unsuitable for the new
  machine. A policy that the user selected is not replaced, but the form displays a note if it is
  made for another image.
- Desktop now offers SSH only for images that can have an SSH server. Previously, it waited 15
  minutes for SSH in a `workbench` machine, which has no SSH server. If Scuro cannot determine
  whether an image has an SSH server, Desktop waits two minutes and reports this. File copies to a
  `workbench` machine no longer use SSH, even if its policy opens port 22.
- The review of **Build Image** now shows the policy of the machines that are created from the
  image: the sites, the connections to other machines and the commands from the host. The access
  of the temporary builder VM is in a separate section. Desktop checks the plan again before the
  build starts. If it has changed, a new review is necessary.
- If Scuro cannot verify whether a machine can open a shell, Desktop now reports this. It no
  longer recommends a new build of the image in this case.
- **Build Image** no longer lists the `base` recipe, because its machine only tests the host and
  then powers off. **New Machine** displays this information for an installed `base` image.

## v0.1.0-alpha.4

- **Image builds.** **Assets › Images › Build Image** builds VM images from the recipes that are
  supplied with Scuro or from a custom `spec.json` file. Previously, an image build required a
  terminal and the source code of Scuro. Before the build, a review lists the packages, the Debian
  archives, the kernel, the compression, the policy and the limits of the host, and reports
  whether the host trusts the signing key. The build runs in a terminal window, so that `sudo` can
  ask for a password there. Afterwards, **New Machine** opens with the new image. Requires Scuro
  v0.1.0-alpha.4.

- **Vault backups.** **Assets › Vaults** can now create and verify backups of sealed vaults. A
  backup can include the image build that the vault needs, because a sealed vault opens only with
  that build. Both operations can be cancelled. Requires Scuro v0.1.0-alpha.4.

- **Customizable Home screen.** **Settings › Home Panels** changes the order of the panels on
  Home, hides individual panels or applies a preset layout. The sections of Home and of other
  screens can also be collapsed.

- The window opens and refreshes faster, because Desktop now loads the machines, images and
  network information at the same time. Previously, it loaded them one after the other.

## v0.1.0-alpha.3

- **Network activity.** The details of a running machine have a new tab, **Network Activity**. It
  lists the sites that programs in the machine tried to reach, with the result, the number of
  attempts and the time of the last attempt. The list updates when the tab is opened, when the
  window gets the focus, and with **Refresh**. Requires Scuro v0.1.0-alpha.3. With an older
  version, the tab shows only the sites that were blocked recently.
- The Network screen combines these lists for all running machines of the user and can filter them
  by machine. Home shows the most recent connections that were blocked or failed.
- **Access to a single site.** In the list of a machine, **Allow Read-Only** and **Allow Full
  Access** allow a blocked site, and **Block** blocks an allowed site. Previously, this required a
  change to the policy. A review lists the changes that take effect immediately and the changes
  that take effect at the next start. After a site is allowed, the list reports whether the
  machine has connected to it.
- **Network block and pause for all machines.** Home and Machines have new controls that block the
  network of all machines of the user, or pause these machines, and that reverse either action.
  Root can also block or pause all machines on the host with `sudo scuro control`. When such a
  block remains active, Desktop shows the reason. Requires Scuro v0.1.0-alpha.3.
- **Clone Machine** creates a stopped copy of a machine with the same policy and image, and with
  new, empty storage. Previously, this required a terminal. A review lists the access of the copy
  and the SSH keys that it accepts. Requires Scuro v0.1.0-alpha.3.
- **Host limits.** The command `scuro limits set` limits the total CPU and memory that all
  machines on a host can use. If a limit is set, Home and Machines now show how much of it is in
  use.

## v0.1.0-alpha.2

- **Detailed boot verification.** Desktop can verify that a machine booted the correct image. It
  now reports separate results for the virtual TPM, the image, the kernel, the policy and the key
  exchange. Previously, it reported a single result, so a failed check did not show which part was
  wrong. Requires Scuro v0.1.0-alpha.2.
- **Open Logs** now displays new lines until the machine stops. Previously, it displayed only the
  lines that existed when the log was opened. Requires Scuro v0.1.0-alpha.2.
- **Full Internet access.** **New Machine** and **Edit Policy** have a new option that allows a
  machine to connect to any public site. Previously, a policy had to list each site. The option is
  off by default. The review displays a warning, because programs in the machine can then send
  data to any public site. The option does not include the local network, and the rules for the
  host and for other machines do not change. Requires Scuro v0.1.0-alpha.2.
- On Windows, machines now continue to run while Desktop is open. Previously, Windows shut down
  the WSL distribution and all machines in it shortly after the last terminal was closed. When
  Desktop is closed while machines are running, it now asks whether to keep them running or stop
  them.

## v0.1.0-alpha.1

This is the first preview. It requires Scuro v0.1.0-alpha.1.

- A machine can be created from the default settings, a saved policy or a policy file. A review
  lists the image, the resources and the access rules before the machine is created. Desktop then
  starts the machine and opens a terminal as soon as SSH responds.
- Machines can be started, stopped, restarted, paused, resumed and removed, and their labels can
  be changed. Files can be copied to and from a machine. Desktop refuses an action if the machine
  was replaced by another one with the same name.
- Desktop checks whether a port of a machine responds, and verifies that the machine booted the
  correct image. It also opens the log of a machine, and the console of an imported machine, in a
  terminal.
- Ports of a machine can be forwarded to the host.
- Policies can be reviewed, compared with a machine and edited. Desktop applies exactly the
  changes that were reviewed.
- Machines can be grouped in projects and connected to each other. Desktop shows the reason if a
  check of a project fails.
- The policy of a machine can be saved to a file and used to create another machine.
- Desktop lists the routes, access to the host, port forwards, images, kernels, vaults, disks,
  GPUs and host checks. Vaults, disks and images can be deleted after a review. One action deletes
  all images that can no longer start.
- Desktop lists the kernels, images and machines that are older than the installed version of
  Scuro, and opens the upgrade in a terminal.
- Desktop lists the hosts that are paired with this host, tests the connection to them, and can
  allow connections between machines on different hosts. Pairing hosts is an experimental function
  of Scuro.
- Ctrl+K searches for machines, projects, routes, screens and actions.
- On Windows, the WSL2 distribution that contains Scuro can be selected. All commands then run in
  that distribution.
- Packages are available for Debian, Ubuntu, Fedora and Arch Linux, with an archive for other
  Linux distributions and a ZIP file for Windows.

Known limits:

- The Windows version is experimental, and its programs are not code-signed.
- Desktop cannot clone a machine. The command `scuro clone` does this in a terminal.
- On a Linux system without a systemd user session, Desktop cannot list the port forwards. It
  shows the error `exit status 1` without the actual cause.
- GPU passthrough requires a Linux host and an NVIDIA GPU of the Turing generation (GTX 16, RTX
  20) or newer. Machines without a GPU run on any supported host.
- The [platform checks](docs/platform-checks.md) list what has not been tested yet.
