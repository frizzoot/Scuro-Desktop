# User guide

Install Desktop first, as described in the [install guide](install.md). Desktop shows and changes
only what your account can manage in Scuro.

- [Create a machine and return to it](#create-a-machine-and-return-to-it)
- [Copy files to or from a machine](#copy-files-to-or-from-a-machine)
- [Check a machine and read its logs](#check-a-machine-and-read-its-logs)
- [Review and change access, edit a label, and remove a machine](#review-and-change-access-edit-a-label-and-remove-a-machine)
- [Manage a project](#manage-a-project)
- [Delete a vault or a disk](#delete-a-vault-or-a-disk)
- [Delete an image](#delete-an-image)
- [Forward a port](#forward-a-port)
- [Host selection](#host-selection)
- [Screens](#screens)
- [Upgrade Scuro](#upgrade-scuro)
- [Paired hosts](#paired-hosts)
- [Messages and results](#messages-and-results)

## Create a machine and return to it

1. Select **New Machine** and enter a label. Change other settings if necessary.
2. Select **Review** to check the hostname, image, resources and access that Scuro proposes.
   Nothing has been created yet.
3. Select **Create and Start**, or **Save Stopped** to start the machine later.
4. Wait until **SSH responded** appears, then select **Open Terminal**. The first start can take
   several minutes. **Cancel** stops only the waiting. The machine keeps running.
5. To use the machine again later, select it on Home or Machines. Select **Start** if it is
   stopped.

The form is already filled in with the default settings of Scuro. You can change the project, the
image, the CPUs and memory, the vault and scratch disk, the Internet access and the SSH access
from the host. If the host has a supported GPU, you can also assign it. The hostname is made from
the label unless you enter one.

For Internet access, **Any Website, Read-Only** allows only downloads. `git clone`, uploads and
many APIs need **Any Website, Full Access**, or a rule for the site under **Named Sites**. With
full access, a program in the machine can send all data that it can read, including passwords and
keys, to any public site on ports 22, 80 and 443. Full access does not include the local network.
The selected option replaces the Internet rules of the policy. The rules for services on the host
and for other machines are not changed, and the review lists them under **Routes**.

GPU passthrough requires a Linux host and an NVIDIA GPU of the Turing generation (GTX 16, RTX 20)
or newer. The form does not list other GPUs, and Scuro in WSL2 cannot use a GPU. Machines without
a GPU run on any supported host. The Scuro guide lists the [supported
GPUs](https://github.com/frizzoot/Scuro/blob/main/docs/gpu.md#supported-gpus).

To start with other settings, select a policy under **Start From**. You can also select **Use
Policy File** and choose a file, such as `debian-tools.json` from the recipes on Scuro.io. The
form then shows the settings of that policy. If the policy does not name an image, select an
installed one. Settings of the policy that the form does not show are kept.

If you select another image, the form also selects the policy with the same name as the image and
reports this change. It does not replace a policy that you selected under **Start From**. If that
policy is made for another image, the form displays a note and offers the policy of the selected
image.

Access over SSH requires an SSH server in the image. The `debian` image has one, but the
`workbench` image does not. To work in a machine without an SSH server, [open a
shell](#open-a-shell-without-ssh). Scuro cannot determine whether an imported or custom image has
an SSH server. In this case, the form displays a note, and Desktop waits two minutes for SSH
instead of 15.

A policy file does not install any software. If you use a recipe from the website, copy its
command for the machine and run it in the terminal of the new machine. After the installation,
**Edit Policy** can remove access that is no longer necessary.

**Stop** and **Restart** ask for confirmation, because all programs in the machine are stopped and
the contents of its scratch disk are deleted. The vault is kept. **Pause** stops the machine
without clearing its memory. Desktop runs only one change at a time.

If Scuro does not confirm the result of a change, Desktop reports this and never repeats the
change automatically. Check the state of the machine before you try again.

![The details of a running machine, with its resources, access, project and connections](images/machine.webp)

## Copy files to or from a machine

Open the details of a running machine and select **Copy Files**. Under **To the Machine**, choose
files or one folder on this PC, and enter the destination directory in the machine. Existing files
with the same name are replaced. Under **From the Machine**, enter one file or directory, and
choose where to save it on this PC. Desktop saves each copy from a machine in a new folder, named
after the hostname and the time, so that no files on this PC are replaced. **Open Folder** opens
this folder.

The policy of the machine must allow SSH from the host or commands from the host. If it allows
both, Desktop uses SSH. The copied files then belong to your account in the machine, and `~` is
the home directory of that account. With commands from the host, the files belong to the account
that runs the programs of the machine, which is root in a Debian machine. If the policy allows
neither, the button displays the reason.

Only one copy can run at a time. While it runs, you can close the details and make other changes.
**Cancel Copy** stops the copy. Closing the Desktop window also stops it. Files that were already
copied are kept. Desktop refuses links and special files before the copy starts. Files can only be
selected in the dialog of the operating system. Desktop does not accept files that are dropped on
the window.

## Check a machine and read its logs

The details of a machine list all actions at the side, in the same order as the menu of its row.
An action that is currently not possible is dimmed. Point to it to display the reason.

Confirmations, results and error messages appear at the bottom of the window. Select the cross
next to a message to close it.

For a running machine, the available checks are at the top of its details. Select **Check** next
to one of them. A check does not change the machine.

- **SSH** waits until the SSH server of the machine responds.
- **Port** opens one connection to a port that the policy allows from this host, and reports
  whether a program in the machine accepts it. This check is not available for a route between two
  machines.
- **Measured boot** verifies that the machine booted the correct image. Scuro reads what the
  virtual TPM recorded during the boot and compares it with the signed image. The list then shows
  a result for each part. If a part fails, do not trust the machine. Stop it and read the reason.

### Check which sites a machine uses

Open the details of a running or paused machine and select the tab **Network Activity**. It lists
the sites that programs in the machine tried to reach. **Blocked** sites come first, followed by
**Failed** and **Allowed** ones. Each row shows the site, the number of attempts, the time of the
last attempt and, if available, the reason. The buttons above the list show only one of these
groups. Desktop reads the list again when its window gets the focus. **Refresh** reads it at any
other time. With the keyboard, the arrow keys move between the tabs, and Enter opens a tab.

The tab **Network Activity** on the Network screen combines the lists of all your running
machines, with the newest entries first. You can filter it by machine and by result. Select a row
to open the same entry in the list of that machine. Home shows the last three connections that
were blocked or failed. Each row combines all attempts of one machine to reach one site with the
same result, and the totals count these rows. If Desktop cannot read the list of a machine, Home
reports this and Network shows the reason. Both lists are updated when the screen is refreshed
with F5, and with **Refresh** on Network.

- **Blocked**: Scuro stopped the connection because the policy does not allow it.
- **Failed**: the policy allows the site, but the connection could not be made.
- **Allowed**: a connection was made. This does not mean that a download or a login was
  successful.
- **No rule for this destination**: the policy has no rule for this site.
- Some results have a note that explains the cause.
- **Request blocked**: Scuro stopped a single request on an open connection. The same site can
  also be listed under **Allowed**.

The list contains names, addresses and ports, but no web addresses and no transferred data. Scuro
keeps it in memory only, and it is empty after each start of the machine. Desktop does not save
it. Connections to other machines and to this host are not included.

Versions of Scuro before v0.1.0-alpha.3 do not have this list. The tab then shows only the sites
that were blocked recently, and the Network screen reports that the list is not available.

A blocked site has the actions **Allow Read-Only** or **Allow Full Access**, and an allowed site
has the action **Block**. Each action first opens a review of the changes that take effect
immediately and the changes that take effect at the next start. Nothing changes until you apply
it.

**Allow Read-Only** and **Allow Full Access** add a rule that applies only to this name and port:

- Read-only access is offered for sites where it can be enough, for example for downloads.
  Programs can still send small amounts of data in web addresses and headers.
- Full access is necessary for Git over SSH, for requests that read-only access blocked, for ports
  other than 443 and for public IP addresses.
- Scuro does not verify who operates a site. Before you allow it, check that the name is correct.
- With read-only access, other changes to the policy that wait for the next start are kept.
- If Scuro cannot save the rule for the next start, the review reports this. The rule then applies
  only until the machine stops.

After you apply the rule, try the connection again in the machine and select **Refresh**. **New
connection observed** means that the machine has connected to the site since the review. **Result
unknown** means that the list does not cover that time. In this case, check the program in the
machine.

**Block** removes the site from the policy and closes its open connections. If the site is allowed
by a rule for several sites, such as `*.example.com`, the review names this rule. A policy cannot
contain exceptions, so the change then blocks the port for all sites of this rule, and the button
is named **Block Port for Listed Rules**.

**Block** and **Allow Full Access** change the rules that are currently in effect. If a different
policy is saved for the next start, the review warns that the change replaces it.

Some entries have no action. A site that failed is already allowed. A blocked site can require
more than one rule, for example if a stored secret is used for it. Use **Edit Policy** in these
cases.

### Live View

**Live View** displays the status of one running or paused machine and updates automatically. Open
it with the tab **Live View** in the details of the machine, or with **Open Live View** in the
menu of its row. Live View does not start any program in the machine, and the machine keeps
running when you close it.

- The line at the top shows whether the values are current. **Live** means that they are current.
  **Not Connected** means that the values are old and that Desktop is trying to connect again.
  **Ended** means that the machine has stopped. Its last values remain visible.
- The meters show the use of the CPU, the memory, the scratch disk, the vault and the [data
  budget](#data-budget-in-live-view). If the machine does not report a value, the meter shows
  **Not known** instead of zero.
- **Console Log** displays the last lines of the console and adds new lines as they are written.
  If you scroll up, the list stops following new lines until you select **Latest**. If Desktop
  cannot read the log, the text that it read before stays. **Old output** and the reason then
  appear beside the title until Desktop can read the log again.
- **Blocked Requests** lists the sites that Scuro blocked, and **Recent Activity** lists the
  connections that were made or failed.

The rows of a list do not move while you point to the list or use it with the keyboard. New rows
are then counted on a button, such as **2 New**. Select the button to display them.

**Allow Read-Only** is available for a blocked site where read-only access can be enough. It opens
the same review as in **Network Activity**, and nothing changes until you apply it. Afterwards,
try the request again in the machine. **New connection observed** means that the machine has
connected to the site since the review. To give full access or to block a site, use **Network
Activity**.

The three buttons at the top right change the layout: **Balanced**, **Network Only** and **Console
Log Only**. While a [terminal](#terminal-in-live-view) is open, the third button is
**Terminal Only**. To change the width of the two sides, drag the line between them, or select the
line and use the arrow keys. A double-click restores the default width.

After a restart of the machine in Desktop, Live View switches to the new start automatically. If
the machine was restarted outside Desktop, for example with `scuro restart`, the old values can
remain until you select **Watch New Start**. Until then, the actions for the machine are not
available, so that no action applies to a start of the machine that is not on the screen.

#### Data budget in Live View

A policy can limit how much data a machine may send and receive in a period. Live View shows how
much of each limit is used and when the next period begins. **None used yet** means that no data has
counted toward a limit. When a limit is reached, Scuro blocks the connections that it applies to
until the next period. After a restart of its daemon, Scuro no longer knows how much was used. Live
View then shows **Not known** instead of an unused budget, and these connections stay blocked until
the next period.

Live View requires Scuro v0.1.0-alpha.5. With an older version, the tab is not available.

#### Terminal in Live View

If you select **Open Shell** or **Open Terminal** while Live View is open, the terminal replaces
the console log, next to the blocked requests. You can then start a program and check immediately
which sites it tries to reach. In the other tabs, both actions still open a separate terminal
window.

The title shows the type of the terminal. **Shell** is a shell that the guest agent starts, and
**SSH** is an SSH login. Desktop never replaces one with the other. Live View can have only one
terminal at a time.

While the terminal shows **Active**, all keys are sent to the machine, except these:

| Keys | Effect |
| --- | --- |
| Ctrl+] or Ctrl+5 | Leave the terminal, so that Tab moves through the window again. Press the keys twice to send them to the machine |
| Ctrl+Shift+C | Copy the selected text. On Windows, Ctrl+C also copies if text is selected. On a Mac, use Command+C |
| Ctrl+Shift+V, Shift+Insert | Paste. On Windows, Ctrl+V also pastes. On a Mac, use Command+V |
| Shift+Page Up, Shift+Page Down | Scroll to earlier or later lines. The mouse wheel has the same effect |

- To use the terminal again, click in it or select **Use Terminal**.
- If the text on the clipboard contains a line break, Desktop displays it and asks for
  confirmation before it pastes, because each line could run as a command.
- The terminal stays open while you use other tabs or a review. When you close the details of the
  machine or Desktop, the programs in the terminal are stopped. Desktop asks for confirmation
  first.
- Desktop does not save the contents of the terminal, and does not add them to **Activity**.
- If the connection is lost, the last contents remain visible together with the reason. Desktop
  never runs a command again automatically.

The terminal in Live View displays text, colors and the cursor, but no images, and it does not
send mouse clicks to programs. Use a separate terminal window for programs that need them. The
terminal requires Scuro v0.1.0-alpha.5 on the host. With an older version, both actions open a
separate window.

### Open a shell without SSH

**Open Shell** opens a shell in a running machine in a separate terminal window, or [in Live
View](#terminal-in-live-view) if Live View is open. It uses `scuro exec -tty` and does not
require an SSH server in the image. For a machine with the `workbench` image, the action is named
**Open Workbench Shell**. Full-screen programs such as `nano` and `less` work in this shell and
adapt to the size of the window.

The policy of the machine must allow commands from this host. The `workbench` policy allows them.
For other machines, select **Edit Policy** and allow host commands. The shell runs under the same
account as the programs of the machine, which can be root in a Debian machine.

To end the shell, enter `exit` or close the window. This also stops the programs that were started
in the shell. The machine keeps running. If a program does not respond, press Enter and then type
`~~.` to close the shell.

The shell requires Scuro v0.1.0-alpha.5 and an image that was built with this version or later.
For an older image, Desktop offers **Review Rebuild**, which opens the [review of a new
build](#image-rebuild). After the build, the machine continues to use the old image until
it is restarted. Select **Restart** in the same window. If you open the shell before the restart,
Desktop offers the restart again.

A machine with an encrypted vault continues to use the old image even after a restart, because its
vault opens only with that image. To use the new image, stop the machine and [upgrade
it](#upgrade-scuro).

### Logs and the console

Two other actions open a terminal window:

- **Open Logs** displays the last 200 lines of the console log and adds new lines until the
  machine stops. Closing the window does not stop the machine.
- **Open Console** connects to the console of a machine that was created from an imported disk.
  Press Ctrl-] and then q to disconnect. The machine keeps running.

## Block or pause all machines

Home and Machines have controls that block the network of all your machines, or pause them. They
appear if at least one machine is running or paused, and always apply to all of them, even if a
search or a filter is active. Each control lists the affected machines and asks for confirmation.
While a block or a pause is active, the controls are at the top of the screen and show the reason.

- **Block Networking** closes all open connections of the machines and refuses new ones. The
  machines keep running. **Restore Networking** ends the block.
- **Pause All** pauses the machines and blocks their network. No machine can start until you
  select **Resume All**. The machines keep their memory, disks and GPUs, so their memory remains
  in use on the host. A pause is not a backup or a snapshot.

A machine that was already paused remains paused after **Resume All**. Root can also block or
pause all machines on the host with `sudo scuro control`. Desktop then displays this, and only
root can end it. If a machine cannot resume, its network stays blocked and Desktop shows the
reason. Select **Resume All** to try again.

The command `scuro limits set` limits the total number of vCPUs and the total amount of memory
that all machines on the host can use. If a limit is set, Home and Machines show how much of it is
in use, for example `6 / 12 vCPUs`. The numbers include the running and paused machines of other
users. A machine that would exceed a limit cannot start, and its review reports this. Desktop
cannot change the limits.

### Network block for one machine

Select **Block Network** in the details of a running machine or in the menu of its row, and
confirm. The machine then loses its connections to the Internet, to services on the host and to
other machines, and its port forwards stop. Logins, commands and file copies from this host still
work, so you can examine the machine while it cannot send data anywhere.

The block ends when you select **Restore Network** or when the machine stops. Until then, the
details of the machine and Live View show that its network is blocked. **Restore Network** ends
only the block of this machine. A block for all your machines, or a block that root set for the
host, remains active.

This action requires Scuro v0.1.0-alpha.5.

## Review and change access, edit a label, and remove a machine

Open **Access**, then **Policies**, and select a policy to check its rules, resources and
problems. Select **Check Policy File** to check a file that is not in the list. This does not save
anything.

To compare a policy with a machine, select the machine and then **Compare**. The result lists the
changes that would take effect immediately separately from the changes that would take effect at
the next start. Select **Apply Now** or **Save for Next Start** to use the policy. Scuro applies
exactly the changes in the review. If the machine, its policy or the file changed after the
review, nothing is applied, and Desktop displays a new review.

To change the rules of one machine, open its details and select **Edit Policy**. You can add and
remove Internet access, routes and accepted ports, and allow host commands. To change the CPUs or
the memory, stop the machine first. Select **Review Changes** to check the result before you apply
it. All other settings of the policy are kept, including settings that Desktop does not know.

New rules take effect immediately on a running machine, and open connections that are no longer
allowed are closed. If Scuro cannot save the new rules, Desktop reports this. The rules then apply
only until the machine stops, and the next start uses the previous policy.

To change the displayed name of a machine, open its details and select **Edit Label**. The
hostname, the policy and the storage do not change, and the machine is not restarted.

To copy a machine, open its details and select **Clone Machine**. Enter a label and select
**Review**. The review shows the hostname, the resources and the access of the copy, and the
number of public SSH keys that it accepts. The copy gets the saved policy of the original machine,
even if that machine currently runs with other rules. Its storage is new and empty, because the
memory, the vault and the disk are not copied. **Save Stopped Copy** saves the copy without
starting it or adding it to a project. The message then contains a link to the copy. If the
machine or its policy changed after the review, or if the hostname is no longer available, nothing
is saved. If Desktop cannot confirm the result, it asks you to check the machine with that
hostname before you start it.

To remove a stopped machine, open its details and select **Remove Machine**. The review lists the
projects that the machine belongs to, and the vault, the disk and the rules that are kept. The
saved policy is deleted with the machine. To use the vault or the disk again later, select **Save
Policy** first.

**Save Policy** saves the policy of a machine to a new file. For a running machine, this is the
policy that is currently in effect. The file does not contain the image or the values of
credentials. To create a machine from it, select **Use Policy File** in **New Machine**.

## Manage a project

A project groups machines that work together, and lists the connections that they need. Select
**New Project** on Home to create a project, then select **Add Machine** at the side of its
details. Each action first opens a review of the project and of each policy that it changes:

- **Add Machine** adds a machine, and the routes to the other members that its policy already
  allows. The policy does not change.
- **Connect Machines** allows one member to connect to a port of another member. This changes the
  policies of both machines.
- **Disconnect** next to a rule removes the route from the project and from the policies of both
  machines.
- **Accept Current Access** updates the project to match the access that the policies currently
  allow. Use it if a check fails although the access is correct.
- **Remove** next to a member removes it from the project. The review shows the access that its
  policy still allows.
- **Delete Project** deletes the project, but keeps its machines, their policies and all other
  files in its directory.

For each policy, the review shows whether the change takes effect immediately or at the next start
of the machine. If a project or a policy changed after the review, Desktop changes nothing and
displays a new review.

## Back up and verify a sealed vault

1. Stop the machine. Then open **Assets › Vaults** and select its sealed vault.
2. Select **Back Up Vault**. Choose a new file for the backup, and the public recovery key. This
   key is the file `recipient.pub` that `scuro vault keygen -dir <new-directory>` creates.
3. To save the image build that the vault needs as well, select the option for it. Desktop saves
   it in a separate `.image` file. Then choose **Save Backup**. If Desktop can save the vault but
   not the image, it reports both results, and the vault backup can still be used. Save the policy
   of the machine separately.
4. To check a backup, select **Verify Backup** on the Vaults screen. Choose the backup and the
   matching private recovery key (`identity.key`). Only the owner of this file may have access to
   it. On Windows, choose a key in the file system of the selected WSL2 distribution, under
   `\\wsl.localhost\<distribution>\home`, and set its permissions in Linux with
   `chmod 600 /path/to/identity.key`.

Both operations can be cancelled. Keep the private key in a different place than the backup. The
verification checks the backup file and the recovery key, but it does not open the vault. To test
this, restore the vault with `scuro vault restore` in a terminal and start its machine. A sealed
vault still requires its original image build, kernel and policy, and the `min-release`
requirements for the image and the kernel still apply.

## Delete a vault or a disk

Open **Assets**, then **Vaults** or **Disks**, and select a row to display its details. **Delete
Vault** deletes the vault and its key. **Delete Disk** deletes the disk of a machine that was
created from an imported image. The review names the machine with the same hostname. A deletion
cannot be undone, and without a backup the data cannot be recovered.

Stop the machine first. Desktop does not delete storage for which Scuro reports a problem, because
it can still contain data. If Scuro reports no ID for the storage, the details show the command
that deletes it in a terminal.

## Build an image

Open **Assets**, then **Images**, and select **Build Image**. Choose a recipe that is supplied
with Scuro, such as `workbench`, or a custom `spec.json` file, for example from the recipes on
Scuro.io. Desktop reads the file only once, so changes to the file after the review do not affect
the build.

Scuro v0.1.0-alpha.4 contains these recipes only if it was installed from a package (`.deb`,
`.rpm` or `.pkg.tar.zst`). Later versions always contain them.

The `workbench` image has no SSH server. Select [**Open Workbench
Shell**](#open-a-shell-without-ssh) to work in a machine with this image.

The `base` recipe is not in the list, because its machine only tests the host: it sends one web
request and powers off. To build it, run `scuro build base` in a terminal. If you select an
installed `base` image in **New Machine**, the form displays this information.

Select **Review Build** to check the plan of the build. It lists the name of the image, the Debian
release and the date of its packages, the guest kernel, the compression, the account that runs the
programs, the resources and the network access of the builder VM, the policy of the new machines,
the limits of the host, and the status of the local signing key.

- To build an image from a custom file again later, select **Save this recipe for future
  rebuilds** before the review. Scuro then saves the recipe with the image: the Debian release,
  the date of the packages, the list of packages, the program to run and the kernel. The recipe
  contains no credentials and no files from the host. The review shows whether the build saves a
  recipe. For the images that are supplied with Scuro, the recipe is always saved. This option
  requires Scuro v0.1.0-alpha.5.
- To test software for an ARM computer, such as a Raspberry Pi, select **Programs for 64-bit ARM
  (experimental)** before the review. The image then contains the Debian packages for arm64, and
  its name ends in `-arm64`. Its machine translates the programs while they run, so they are
  slower than on an ARM computer. The details of the image and of its machine show the type of the
  programs under **Programs**. This option is available only on an x86-64 host with Scuro
  v0.1.0-alpha.5. The Scuro guide describes [the
  limits](https://github.com/frizzoot/Scuro/blob/main/docs/images.md#programs-for-arm-on-an-x86-64-computer).
- If the host does not trust your signing key for the name of the image, the build cannot start.
  Select **Open Key Setup in Terminal** to trust the key, then select **Re-check**. Desktop also
  displays the command.
- If the build is blocked by a limit of the host or by a missing CPU guest kernel, solve this
  problem and then select **Re-check**. The dialog can stay open.
- Select **Build in Terminal** to start the build. The terminal shows the progress and asks for
  your password for the installation. Ctrl-C cancels the build. Afterwards, select **Refresh
  Images** to check the result and to create a machine from the image.

### Image rebuild

A new version of Scuro contains a newer guest kernel and guest agent, but an installed image keeps
the old ones until it is built again. For an image that was built in the isolated builder, such as
`workbench`, select **Review Rebuild** in **Host**, **Upgrades** or in the details of the image.
This action requires Scuro v0.1.0-alpha.5.

The review compares the installed image with the new build: the recipe, the kernel, the guest
agent, the date of the Debian packages and the list of packages. It also shows the host, the
resources and the network access of the builder VM, the signing key, and the machines that use the
image. To close the review without a build, select **Cancel**.

- The new build normally uses the same packages. If Scuro supports a newer set of packages, select
  **Use the newer packages** to include it. This is also possible if nothing else would change.
- An image from a version before v0.1.0-alpha.5 has no saved recipe. Scuro then proposes its own
  recipe with the same name. The new build replaces the image, so compare the packages before you
  select **I compared the recipe and the packages**.
- If the image cannot be built again, the review shows the reason. If the signing key is the
  reason, the review also opens its setup. Select **Re-check** after you have solved the problem.
  If the image has no recipe, build it again from its original spec file, and select the option
  that saves the recipe.
- A machine with an encrypted vault must be stopped before its image can be replaced.

**Rebuild in Terminal** starts the build in a terminal, which asks for your password. Scuro first
compares the image, the recipe, the kernel and the key with the review, and does not build
anything if one of them has changed. When the build is complete, select **Refresh Images**.
Desktop then lists the machines that still use the old image, and the step that each of them
needs.

## Delete an image

Open **Assets**, then **Images**. The list shows the disk space that each image uses on the host.
Select an image to display its details and the machines that use it, then select **Delete Image**.
The review lists the vaults and disks that need the image. A sealed vault opens only with the
image build that it was last started with.

Remove the machines that use the image first. An image can be deleted only by the user who signed
it or by root. Images that cannot start can also be deleted. A deletion cannot be undone. To use
the image again, build or install it again, or import the original disk again.

If the image was built again after you opened the review, Desktop does not delete it.

**Delete Unusable Images** appears if the list contains images that no machine can start from,
such as an image without a valid signature. The review shows the reason, the size and the storage
that needs each image. Scuro then deletes the images one after the other and reports a result for
each. If you close the review during this process, the remaining images are kept.

## Forward a port

A port forward gives programs on the host access to a service in a machine. Open **Network**, then
**Forwards**, and select **Add Forward**. Choose a running machine, the port in the machine and
the port on the host. The policy of the machine must allow access to the port from this host. A
port forward is not necessary for SSH. Use **Open Terminal** instead.

The forward supports only HTTP and is available only on `127.0.0.1`. Scuro creates a new key for
it and saves the key in a file. Each request must contain the header `Authorization: Bearer KEY`
with this key, which a browser cannot send. The result shows the path of the file.
`scuro forward ls` displays it again later.

A forward remains active after you close Desktop. It ends when you log out of the host, or when
you select it and then **Stop Forward**. Programs that use the forward then lose their connection.

## Host selection

On Linux, Desktop starts with Scuro on this computer. On Windows, it starts with the default WSL
distribution and its default Linux user. Select the host in the header to change to another one.
All commands and terminals then use that host and account. Desktop displays one host at a time.

Desktop saves the selected host. If this host or its account is no longer available, Desktop asks
you to select a host and does not use another one automatically. To return to the default, select
**This Computer** or **Use WSL Default**.

### Remote hosts

Desktop can manage Scuro on another Linux computer over SSH. It uses the OpenSSH client of this
computer, which is included in Windows 11 and most Linux distributions. The other computer
requires:

- An installation of Scuro that your account on that computer can use.
- An SSH server that this computer can connect to.
- Your public SSH key for the login. Desktop never asks for a password. If your key has a
  passphrase, add the key to the SSH agent of this computer first.

To add the computer:

1. Select the host in the header, then **Add Host**.
2. Enter a name for the host, its address and port, and your Linux account on it. Select **Choose
   Key File** if your key is not in the SSH agent and does not have a default name.
3. Select **Check Host**. Desktop reads the host key of the other computer, but does not log in
   yet.
4. Compare the fingerprint with the one on the other computer. To display it there, run
   `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`, or ask the person who manages the host. If
   the host key has another type, use the file for that type.
5. If both fingerprints are identical, confirm this and select **Add Host**. Desktop logs in and
   displays that host.

Machines, policies, **Live View**, terminals and file copies then work in the same way as on this
computer, with these differences:

- Desktop uses one shared connection, which closes when you select another host or close Desktop.
  The terminal in **Live View** also uses this connection, but a separate terminal window opens
  its own. If a connection is lost, its terminal closes, but the machine keeps running.
- If the connection is lost during a change, Scuro completes the change on the host, but Desktop
  cannot confirm the result and shows it as **Unconfirmed**. Desktop never repeats the change.
- A file copy temporarily needs free disk space on the host, because the files are first saved in
  a private directory there. Desktop deletes this directory after the copy.
- `127.0.0.1` is the address of the remote host, not of this computer. For example, a port forward
  is available only on the remote host.
- Vault backups cannot be created or verified in Desktop. Use Scuro in a terminal on that host.
- If the version of Scuro on the host is older than v0.1.0-alpha.5, Desktop opens a new connection
  for each command. This is slower, and file copies and changes to policies are not available.

If the host responds with a different host key later, Desktop does not connect. This is expected
after a new installation of the operating system. In this case, remove the host from the list and
add it again. Otherwise, ask the person who manages the host for the reason first. **Remove**
deletes only the entry in this list. Nothing changes on the host, and its machines keep running.

### Windows and WSL

Opening Desktop can start the selected distribution.

Windows shuts down a WSL distribution shortly after its last program ends. The machines in it then
stop without a clean shutdown, as after a power failure. To prevent this, Desktop keeps the
selected distribution running while it is open. If machines are running when you close Desktop, it
offers these options:

- **Keep Running** closes Desktop. The machines continue to run in the background until you stop
  them or Windows shuts down.
- **Stop and Close** shuts down the machines and then closes Desktop. If a machine does not shut
  down, Desktop stays open and shows the reason.
- **Cancel** keeps Desktop open.

To keep machines running that were started in a terminal, change [one setting of
WSL](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md#windows-with-wsl2).

## Screens

The sidebar has the same sections as the terminal dashboard of Scuro. Press a number to open a
screen if the cursor is not in an input field. Press `/` to move to the search field. Select
**Collapse** at the bottom of the sidebar, or press Ctrl+B, to show only the icons.

The panel on the right shows the number of routes, images, vaults, disks and other resources on
every screen. Below them are the errors and warnings of the host checks, and the number of
outdated components. Select a number to open its list. Select **Collapse** or press Ctrl+I to show
only the icons and numbers. In a window with a width of 960 pixels or less, the panel is always
collapsed.

Right-click a machine in a list, or select the three dots in its row, to open a menu with its
actions, such as **Start**, **Stop**, **Open Terminal**, **Open Logs**, **Copy Files** and **Edit
Policy**. The menu contains only the actions that are possible for that machine.

Press Ctrl+K to search for a machine, a project, a route, a screen or an action by name. For
example, enter `stop web` and press Enter. The search uses the data from the last refresh. If
something is missing, refresh first.

Press Ctrl+N to create a machine. Press Ctrl+R or F5, or select the refresh icon at the bottom
right, to refresh the data of the host. On a Mac, use Command instead of Ctrl. Settings lists all
shortcuts. To refresh the data each time the window gets the focus, set **Refresh on Return** to
**On** in Settings. It is off by default. While a dialog is open, this refresh waits until the
dialog is closed. It is skipped if the last refresh was less than 10 seconds ago.

The icon next to a hostname, an SSH command or an address copies it. The SSH command works in a
terminal on the host. The address of a route, such as `web.scuro:8080`, works only inside the
machine at the start of the route. The address of a port forward works on the host.

When you start Desktop, the window opens with its previous size on the last screen that was used.
On Windows, it also keeps its position. If the monitor at this position is no longer connected,
the window opens on another one.

| Key | Screen | Contents |
| --- | --- | --- |
| 1 | Home | The number of machines in each state, and a search by name or image. Select a project to display its checks and to change it. |
| 2 | Machines | All machines, with a search by name or image and a filter by state. Select a column to sort the list. **Group by Project** shows each project with its machines. A machine that belongs to two projects appears in both. Select a machine to manage it and to display its resources, access and reports. Press Esc to close the details. |
| 3 | Network | Routes, access to services on the host, and [port forwards](#forward-a-port). The routes can also be displayed as a diagram. For a blocked route, Scuro suggests a change to the policies. An allowed route does not mean that the service responds. **Peers** lists the [paired hosts](#paired-hosts). **Network Activity** lists the [sites that your machines use](#check-which-sites-a-machine-uses). |
| 4 | Assets | Images, guest kernels, vaults and disks. Select an image, a vault or a disk to display its details or to delete it. |
| 5 | Access | The number of rules for each machine under **Machine Rules**. Select a machine to display its rules. Select a policy file to review it, to compare it with a machine and to apply it. |
| 6 | Host | The checks of the host and its GPUs. Machines cannot use a GPU that is marked as **Unsupported**. The checks can be filtered to show only warnings and errors. **Open Dashboard** opens the terminal dashboard of Scuro in read-only mode. **Upgrades** lists the [outdated components](#upgrade-scuro). |
| 7 | Settings | Theme, spacing, sidebar, right panel, background, animations, the number of machines on Home, the [Home panels](#arrange-home) and the automatic refresh. This screen also shows the host and the Linux account. |

Home shows five machines by default. This can be changed to three or ten in Settings. The search
covers all machines, and the list is sorted before it is shortened. The number of machines in each
state applies to the whole host. The CPU and memory totals include running and paused machines.
**CPU Use** and **Guest RAM** show the latest values that the machines reported. A dash means that
a value is not available.

### Arrange Home

Open **Settings**, then **Home Panels**. Use the arrows to change the order of **Machines**,
**Projects**, **Connections** and **Network Activity**. To hide a panel, clear its **Show**
option. The **Machines** panel cannot be hidden.

**Layout Preset** changes the order, the visible panels and the spacing of the tables together:

| Preset | Home shows |
| --- | --- |
| Overview | All panels. This is the default |
| Focus | Machines only |
| Compact | All panels with less spacing. Only Machines is expanded, and the other panels are collapsed |

The preset changes to **Custom** if one of these settings is changed separately.

Select the arrow in the heading of a panel to collapse or expand it. The sections in the details
of a machine can be collapsed in the same way. Desktop saves these settings. **Reset Display
Settings** restores the defaults.

### Find what you need

Select a connection on Home to display the details of its route. Blocked routes are listed first.
On Network, the status filter applies to both the table and the diagram. If a number is
**Unknown**, Scuro could not determine the total.

The details of different items link to each other. For example, the details of a project link to a
blocked route, and the route links to its machines. Select the arrow at the top left or press Esc
to go back one step. The arrow shows the name of the previous item. **Close** returns to the
screen with the same search, filters, order and scroll position. In a form or a review, Esc closes
the dialog. If a new machine or a change to a policy has not been saved, Esc returns from the
review to the form, and only **Cancel** or **Close** closes the form. If an item was removed or
replaced, or cannot be read, Desktop returns to the nearest item that is still available and shows
the reason.

The details of a machine list its **Projects** and **Connections**. Entries with a problem are
listed first. Select an entry to open it. A policy file with the same hostname as a machine is a
separate item. **Unavailable** and **Incomplete list** mean that Scuro could not return all
entries, not that there are none.

The top edge of the window or dialog is animated while Desktop reads data or runs an operation. It
is not animated if **Animations** is set to **Off**, or if the operating system is set to reduce
motion. Desktop saves the display settings on this computer. **Reset Display Settings** asks for
confirmation and then restores the defaults. It does not change the selected host.

**Theme** has a light theme and two dark themes. **Dark** uses strong colors on a black
background. **Soft Dark** uses muted colors on a dark gray background. The button in the title bar
switches between the light theme and the last dark theme that was used.

The [install guide](install.md#settings) lists where each setting is saved and how to reset it.

## Upgrade Scuro

A new release of Scuro updates its programs. The guest kernels, the images and the machines on the
host are not changed until you upgrade them separately. **Upgrades** on Host lists each component
with its installed and its available version. **Outdated** components are listed first, with the
reason and the next step. The details of a machine also show whether it uses outdated components.

1. Upgrade the Scuro programs with the package or the installer, then select **Refresh**.
2. Read the steps under **Upgrades**, and stop the machines that they name. The vaults of these
   machines open only with the installed image.
3. Select **Open Upgrade**. A terminal displays the plan and asks for confirmation before it
   changes anything. It can ask for your `sudo` password. After that, [build each image
   again](#image-rebuild) that has the action **Review Rebuild**.
4. In Desktop, select **Refresh** again. Restart the machines that are still listed as outdated.

The upgrade does not stop a running machine. The list in Desktop compares only what is installed
on the host. The terminal also checks kernel.org for newer Linux versions, so its plan can contain
more steps. An image that was built on this host from the source code must be upgraded from the
directory of this source code. Run `scuro upgrade` in that directory. **Not Compared** means that
Scuro cannot check the component, for example an imported disk with its own operating system.

An encrypted vault opens only with the kernel and the image that its machine currently uses. The
upgrade changes the vault so that it opens with the new kernel and image. The data in the vault
does not change. Before this step, the terminal asks whether to continue without a backup. To
create backups, answer no and run `scuro upgrade` with a directory for the backups. The [Scuro
guide](https://github.com/frizzoot/Scuro/blob/main/docs/upgrade.md) describes the backups and how
to recover from a failed upgrade.

## Paired hosts

Scuro can pair two hosts, so that a machine on one host can connect to a machine on the other.
This function of Scuro is experimental. Pairing is done in a terminal with `scuro peer`, as
described in the [Scuro guide](https://github.com/frizzoot/Scuro/blob/main/docs/peers.md). Desktop
lists the paired hosts under **Peers** on Network. To manage the machines of the other host, add
it as a [remote host](#remote-hosts).

Select a host to display its address, fingerprint and connections. An entry in the list means that
this host trusts the other one, not that the other host is reachable. **Check** connects to it
once and verifies its key, which can take 15 seconds. If the address is **None**, only the other
host can open a connection. This is usually the case for a host in WSL2, which can connect to
others but does not accept connections from them.

To allow a machine on this host to connect to a machine on a paired host, select **Edit Policy**
and add the hostname of the machine followed by the name of its host, such as `web.lab`, and a
port such as `8080`. To accept a connection from a paired host, enter the name of the host first,
such as `lab/web`. The policies on both hosts must allow the connection. Its status is **Remote**,
because Scuro can check only the policy on this host.

## Messages and results

The bottom bar shows the latest message on one line, for example the progress of a change or a
copy after its dialog was closed. Point to a shortened message to display all of it. A new message
replaces the previous one. Select **Dismiss** to remove a message. If a change or a copy is still
running, its progress is then displayed again. You can select another host when the operation is
complete.

Select the bell in the bottom bar to open **Activity**. It lists the last 20 changes that were
made in Desktop, with their time and result. Use it to find the result of a change whose message
is no longer visible.

| Result | Meaning and next step |
| --- | --- |
| Confirmed | Scuro confirmed that the change was made at that time. The state of the host may have changed since then. |
| Partly Completed | Only a part of the change was made. Check the machine before you continue. |
| Unconfirmed | Scuro did not confirm the result, and the change may still be running. Refresh and check the list before you try again. |
| Rejected | Scuro refused the change. Correct the cause or start a new review. |
| Not Completed | A copy stopped with an error. Files that were already copied are kept. Correct the cause and copy again. |
| Cancelled | You cancelled a copy. Files that were already copied are kept. |
| Review Changed | Something changed after the review, so nothing was sent to Scuro. Start a new review. |

**View Machines**, **View Forwards** and similar buttons open the list where the result can be
checked. Activity never repeats a change. **Clear History** removes the results, but not a change
that is still running. The list is also cleared when you close Desktop, or when the host or its
account changes.

The right end of the bottom bar shows the result of the last refresh.

| State | Meaning |
| --- | --- |
| Last Read | Scuro returned all data. An empty list means that there are no entries. |
| Partial Read | Some sections are missing or incomplete. The other sections are current. |
| Read Failed | No current data is available. Desktop does not display the old lists. |

Select **Partial Read** or **Read Failed** to display the reason, the affected sections and the
time of the last successful refresh. **Retry** reads the data of the host again. A failed host
check, a blocked route or an invalid policy is a result, not a read error, so it does not cause a
partial read.

Refresh after you have made changes with the command line or the terminal dashboard. Closing the
window does not stop the machines. Desktop gets the complete inventory from `scuro report -json`,
which must return schema version 2. If this report is not available, Desktop can still show the
machines and the host checks.

Desktop reads the data of the host when it starts, when you refresh, and after each change. After
the start of a machine, it also checks every few seconds whether the machine responds, and then
updates **Guest Health**. Scuro itself manages the machines, policies and storage, and Desktop
does not run a service of its own. If you close the window while a change or a copy is running,
Desktop asks for confirmation. A change continues without the window, but a copy stops.

On Windows, drag the header to move the window. Double-click it to maximize the window or to
restore its size. Drag an edge or a corner to resize it. On Linux, use the standard window
controls.
