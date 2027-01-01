# User guide

Install Desktop first. The [install guide](install.md) has the steps. The
desktop shows and changes only what your account can manage in Scuro.

- [Create a machine and return to it](#create-a-machine-and-return-to-it)
- [Copy files to or from a machine](#copy-files-to-or-from-a-machine)
- [Check a machine and see its logs](#check-a-machine-and-see-its-logs)
- [Review and change access, edit a label, and remove a machine](#review-and-change-access-edit-a-label-and-remove-a-machine)
- [Manage a project](#manage-a-project)
- [Delete a vault or a disk](#delete-a-vault-or-a-disk)
- [Delete an image](#delete-an-image)
- [Forward a port](#forward-a-port)
- [Choose the host on Windows](#choose-the-host-on-windows)
- [Screens](#screens)
- [Upgrade Scuro](#upgrade-scuro)
- [Paired hosts](#paired-hosts)
- [Messages and results](#messages-and-results)

## Create a machine and return to it

1. Select **New Machine** and enter a label. Change any other setting that you
   need.
2. Select **Review** to see the hostname, image, resources and access that Scuro
   proposes. Nothing is created yet.
3. Select **Create and Start**. Select **Save Stopped** to start it later.
4. Wait for **SSH responded**, then select **Open Terminal**. The first start
   can take several minutes. **Cancel** ends the check, and the machine keeps
   running.
5. To return later, select the machine on Home or Machines. Select **Start**
   if it is stopped.

The form starts with the defaults of Scuro. You can choose the project, the
image, the CPUs and memory, the vault and scratch disk, the Internet access,
SSH from the host and, if one is available, a GPU. The hostname comes from your
label unless you enter one.

For Internet access, **Any Website, Read-Only** allows downloads. `git clone`, many
APIs and uploads need **Any Website, Full Access** or the site under **Named
Sites**. With full access, a program in the machine can send everything that it can
read there, also passwords and keys, to any public site on ports 22, 80 and 443.
This setting does not open the local network. It replaces the Internet rules of the
policy. Rules for services of the host and for other machines stay as they are, and
the review lists them under **Routes**.

A GPU must be an NVIDIA GPU of the Turing generation (GTX 16, RTX 20) or newer on
a Linux host. The form does not list other GPUs, and Scuro in WSL2 cannot use a
GPU. A machine without a GPU runs on any host. See the [supported
GPUs](https://github.com/frizzoot/Scuro/blob/main/docs/gpu.md#supported-gpus) in
the Scuro guide.

To begin with other settings, select a policy under **Start From**, or select
**Use Policy File** and pick a policy, such as `debian-tools.json` from the
recipes on Scuro.io. The form then shows the settings of that policy. If the
policy names no image, select an installed one. Settings that the form does not
show stay as they are in the policy.

If you select another image, the form also changes to the policy with the name of
that image, and says so. It does not replace a policy that you selected under **Start
From**. If that policy is for another image, the form names both and offers the
policy of the image.

SSH needs an SSH server in the image. The `debian` image has one, and the `workbench`
image has none. To work in such a machine, [open its shell](#open-a-shell-without-ssh).
Scuro cannot tell if an imported image or an image of your own has an SSH server. The
form then says so, and Desktop waits two minutes for SSH, not 15.

A policy file installs nothing. For a recipe, copy the command for the machine
from the website and run it in the terminal of the new machine. When the tools
are installed, **Edit Policy** can remove access that you no longer need.

**Stop** and **Restart** ask for confirmation, because programs in the machine
end and its scratch disk is discarded. The vault stays. **Pause** keeps the
memory of the machine. One change runs at a time.

If a result is not confirmed, the desktop says so. Check the machine before
you try again. The desktop never repeats a change automatically.

![The details of a running machine, with its resources, access, project and connections](images/machine.webp)

## Copy files to or from a machine

Open the details of a running machine and select **Copy Files**. Under **To the
Machine**, choose files or one folder on this PC, and enter the folder in the
machine. A file with the same name in that folder is replaced. Under **From the
Machine**, enter one file or folder, and choose where to save it on this PC.
Each copy from a machine goes into a new folder with the hostname and the time,
so nothing on this PC is replaced. **Open Folder** shows it.

The policy of the machine must allow SSH from the host or host commands. If it
allows both, the desktop uses SSH, and the files belong to your account in the
machine. Then `~` is the home folder of that account. With host commands, the
files belong to the account that runs the programs of the machine. In a Debian
machine, that is root. Without either one, the button gives the reason.

One copy runs at a time. You can close the details and make other changes while
it runs. **Cancel Copy** stops it, and so does closing the window. Files that
were already copied stay. Links and special files are refused before the copy
starts. You choose files in the system dialog. The desktop does not accept files
that you drop on the window.

## Check a machine and see its logs

The details of a machine have its actions at the side, in the same order as in
the menu of its row. Each action keeps its place, also while you scroll. An
action that is not possible now is dim, and its reason shows under the pointer.

Questions, results and reasons appear at the bottom of the window, so they do not
move what you read. Select the cross beside a message to dismiss it.

For a running machine, the checks are at the top. Select **Check** next to one of
them. A check does not change the machine.

- **SSH** waits until the SSH server responds.
- **Port** opens one connection to a port that the policy opens to this
  host. It shows if a program in the machine accepts it. A route between two
  machines cannot be checked this way.
- **Measured boot** asks the virtual TPM of the machine what it recorded
  at the start. Scuro verifies the answer and compares it with the signed
  image. A list then shows the result of each part. If one of them fails, do not
  trust the machine. Stop it and read the reason.

### See which sites a machine uses

Open the details of a running or paused machine and select the tab **Network Activity**.
With the keyboard, the arrow keys move between the tabs and Enter opens one. **Blocked**
sites are first, then **Failed** and **Allowed** ones. Each row has a site, a count and the
last time, and the reason if there is one. The buttons above the list show one group.
The list scrolls by itself. While it is open, Desktop reads it again when you come back to its
window. Select **Refresh** to read it at any other time.

The tab **Network Activity** on the Network screen has the sites of all your running
machines, newest first. You can filter it by machine and by result. Select a row to open that
machine at the same row of its own list. Home shows the last three that were blocked or
failed. The totals count rows. Each row
groups the attempts with the same result for one machine and site. If a machine could not
be read, Home says so and Network gives the reason. Both are read again
with each refresh of the screen (F5) and with **Refresh** on Network.

- **Blocked** means that Scuro stopped the connection.
- **Failed** means that the policy allows the site, but no connection was made.
- **Allowed** means that a connection was made. It does not mean that a download or
  a login worked.
- **No rule for this destination** means that the policy does not have this site.
- A note under a result says what it means where the words are not enough.
- **Request blocked** means that Scuro stopped a request on an open connection. The
  same site can also be under **Allowed**.

The list has names, addresses and ports, and never web addresses or content. Scuro
keeps it in memory only, and it starts again with the machine. Desktop does not store it.
Connections to other machines and to this host are not in it.

An older Scuro does not have this list. The tab then shows the sites that were blocked recently,
and the Network screen says that it has no list.

A blocked site has **Allow Read-Only** or **Allow Full Access**, and an allowed site has
**Block**. Each opens a review of what changes now and at the next start. Nothing changes until
you apply it.

**Allow Read-Only** and **Allow Full Access** add a rule for this name and port only.

- The list offers read-only access where that can be enough. Programs can still send data in web
  addresses and headers.
- Git over SSH, requests that read-only access refused, connections to a port other
  than 443, and public addresses need full access.
- Scuro does not look up the name. Check that it is the site that you want.
- With read-only access, other changes that wait for the next start stay as they are.
- If Scuro cannot save the rule for the next start, the review says so. The rule then
  ends when the machine stops.

Then try again in the machine and select **Refresh**. **New connection observed**
means that Scuro saw one after the review. **Result unknown** means that the list
does not cover that time, so check the program itself.

**Block** takes the site out of the policy and closes its open connections. If a rule
allows more sites, such as `*.example.com`, the review names it. The change then closes
the same port for all of them, because a policy has no exceptions, and the button is **Block
Port for Listed Rules**.

**Block** and full access start from the rules in force. If the policy for the next start
is different, the review says that the change replaces it.

Some sites have no button. A site that failed is allowed already, and a blocked one can
need more than one rule, for example when a stored secret is for it. Use **Edit Policy**
for those.

### Open a shell without SSH

**Open Shell** opens a shell in a running machine, in a terminal window of its own. It
uses `scuro exec -tty` and needs no SSH server in the image. For a machine with the
`workbench` image, the action is **Open Workbench Shell**. Programs that fill the
screen, such as `nano` and `less`, work in it and follow the size of the window.

The policy must allow commands from this host. The `workbench` policy does. For
another machine, select **Edit Policy** and turn on host commands. The shell has the
account of the workload. In a Debian machine, this can be root.

To end the shell, enter `exit` or close the window. The programs that you started in it
then end too. The machine keeps running. If a program does not respond, press Enter, and
then type `~~.` to leave.

The shell needs Scuro v0.1.0-alpha.5 and an image that was built with it or a later
version. For an older image, Desktop says so and offers **Review Rebuild**. It opens the
[review of a new build](#build-an-image) of the same recipe. A machine keeps its old build
until it restarts. So after the build, select **Restart** in the same window. If you open the
shell before that, Desktop offers the restart and no second build.

A machine with an encrypted vault also keeps the old build after a restart, because its
vault opens only with that build. Stop the machine, and then
[upgrade it](#upgrade-scuro).

### Logs and the console

Two more actions open a terminal.

- **Open Logs** shows the last 200 lines of the console in a terminal, and then
  new text until the machine stops. Close the window when you are done. The
  machine keeps running.
- **Open Console** connects a terminal to a machine from an imported disk. Press
  Ctrl-] and then q to disconnect. The machine keeps running.

## Block or pause all machines

Home and Machines have two controls for all your machines. They appear when one of them runs or
is paused. A search or a filter does not change what they are for. Each asks before it changes
anything, and names the machines of the last read. While something is held or blocked, the
controls are at the top of the screen with the reasons.

- **Block Networking** closes all connections and refuses new ones. The machines keep
  running. **Restore Networking** ends the block.
- **Pause All** stops the processors of your machines and blocks their networking. No
  machine can start until **Resume All**. The machines keep their memory, disks and
  graphics cards. The memory stays in use, and this is not a backup or a snapshot.

A machine that you paused before stays paused after **Resume All**. The administrator of
the host can hold all machines too. Desktop then says so, and only the administrator
can end that hold. If a machine does not resume, networking stays blocked and its reason
is on screen. Select **Resume All** to try again.

When the administrator of the host limits the vCPUs or the memory of all machines together,
Home and Machines show what the running and paused machines have and the limit, for example
`6 / 12 vCPUs`. The numbers include the machines of other users. A machine that would go over
a limit does not start, and its review says so. Desktop cannot change the limits.

## Review and change access, edit a label, and remove a machine

Open **Access**, then **Policies**, and select a policy to see its rules,
resources and problems. Select **Check Policy File** to check a file that is
not in the list. Nothing is saved.

To see what a policy would change, select a machine and then **Compare**. The
result separates the changes now from the changes at the next start. Select
**Apply Now** or **Save for Next Start** to use the policy. Scuro applies
exactly the changes on screen. If the machine, its policy or the file changed
in the meantime, nothing is applied and you review the changes again.

To change the rules of one machine, open its details and select **Edit
Policy**. You can add and remove Internet access, routes and accepted ports,
and allow host commands. Stop the machine first to change its CPUs or memory.
Select **Review Changes** to see the result before you apply it. All other
settings stay as they are, also the ones that the desktop does not know.

New rules take effect at once on a running machine, and open connections that
they deny are closed. If Scuro cannot save the rules, the desktop says so. They
then stay in force until the machine stops, and the next start uses the policy
that was saved before.

To change the name that you see, open the details of a machine and select **Edit
Label**. The hostname, the policy and the storage stay, and the machine does not
restart.

To make a copy of a machine, open its details and select **Clone Machine**. Enter a label and
select **Review**. The review shows the hostname, the resources and the access of the copy, and
how many public SSH keys it accepts too. The copy gets the saved policy, also when
the machine runs with other rules, and new, empty storage. Memory, vault and disk are not
copied. **Save Stopped Copy** saves it. It joins no project and does not start. The message then has a
link that opens the copy, if the host lists it as reviewed. If the
machine or its policy changed since the review, or another machine took the hostname, nothing
is saved. If Desktop asks you to check a machine with that hostname, look at it before you start it.

To remove a stopped machine, open its details and select **Remove Machine**.
The review shows the projects that it leaves and the vault, disk and rules
that stay. The saved policy is removed with the machine. If you want to use the
storage again, select **Save Policy** first.

**Save Policy** writes the policy of a machine to a new file that you choose. The
policy of a running machine is the one in force. The file does not contain the
image, or the values of credentials. **New Machine** can start from it with **Use
Policy File**.

## Manage a project

A project groups the machines that work together, and lists the access that they
need. Select **New Project** on Home to create one, then select **Add Machine**
at the side of its details. Each of these changes first shows a review of the project and of
each policy that it changes:

- **Add Machine** adds one machine, and the routes that its policy already
  gives to the members. The policy does not change.
- **Connect Machines** lets one member open connections to a port of another.
  This changes the policies of both machines.
- **Disconnect** at a rule removes that route from the project and from the
  policies of its members.
- **Accept Current Access** changes the project so that it lists what the
  policies allow now. Use it when a check fails, but the access is correct.
- **Remove** at a member takes it out of the project. The review shows the
  access that its policy still gives.
- **Delete Project** deletes the project. Its machines, their policies and all
  other files in its folder stay.

The review says for each policy if the change takes effect now or at the next
start of the machine. If a project or a policy changed after the review, nothing
is sent and you see the new review.

## Back up and verify a sealed vault

1. Stop the machine, then open **Assets › Vaults** and select its sealed vault.
2. Select **Back Up Vault**. Choose a new destination and the public recovery
   key (`recipient.pub` from `scuro vault keygen -dir <new-directory>`).
3. Optionally save the matching image build alongside the backup as a separate
   `.image` file. Choose **Save Backup**. If the image export fails after the
   vault is saved, Desktop reports both outcomes. Keep the vault archive. Save
   a copy of the original machine policy separately.
4. To check an archive, select **Verify Backup** on the Vaults screen. Choose
   the archive and the matching private recovery key (`identity.key`).
   The key must have no group or other permissions. On Windows, browse through
   `\\wsl.localhost\<distribution>\home` to a key on the selected WSL2
   distribution's Linux filesystem. Set its permissions in Linux with
   `chmod 600 /path/to/identity.key`.

You can cancel either operation while it runs. Keep the private key separate
from the backup. Verification checks the archive and recovery key. To test
unlocking, restore with `scuro vault restore` in a terminal and start the vault.
A sealed vault still needs the original image build, kernel and policy. Image
and kernel `min-release` requirements still apply.

## Delete a vault or a disk

Open **Assets**, then **Vaults** or **Disks**, and select a row to see its
details. **Delete Vault** removes the vault and its key. **Delete Disk** removes
the disk of a machine from an imported image. The review names the machine that
has the same hostname. You cannot undo a deletion. Without a backup, the data
cannot be recovered.

Stop the machine first. The desktop does not delete storage that Scuro reports
with a problem, because it can still hold data. If Scuro reports no ID, the
details show the terminal command that deletes the vault or disk.

## Build an image

Open **Assets**, then **Images**, and select **Build Image**. You can build a
built-in recipe (such as `workbench`) or choose a portable `spec.json`
file, such as one downloaded from Scuro.io Recipes. Desktop reads the selected
file once so later changes on disk cannot alter the reviewed build.

Scuro v0.1.0-alpha.4 has the built-in recipes only if you installed it from a package
(`.deb`, `.rpm` or `.pkg.tar.zst`). Later versions have them with every type of
installation.

The `workbench` image has no SSH server. Use [**Open Workbench
Shell**](#open-a-shell-without-ssh) to work in its machine.

The list does not have the `base` recipe. It only checks a host: its machine makes one
web request and powers off. To build it, run `scuro build base` in a terminal. If you
select an installed `base` image, **New Machine** says what it does.

Select **Review Build** to see the full image plan from `scuro build -dry-run`:
image name, Debian release and snapshot, package list, guest kernel, EROFS
compression, workload user, isolated builder VM resources and egress, the Debian
archives, policy action, host resource limits, and local signing-key status.

- If your local signing key is not yet trusted for the image name, Desktop
  blocks the launch and provides **Open Key Setup in Terminal** along with the
  exact CLI command. After trusting the key in your terminal, click **Re-check**.
- If host limits or a missing CPU guest kernel block the build, resolve the
  issue and click **Re-check** without closing the dialog.
- When ready, select **Build in Terminal** to run the reviewed build in a host
  terminal where you can watch progress, cancel with Ctrl-C, and enter your
  password when installing. Afterwards, select **Refresh Images** to check the
  result and create a machine with the new or updated image.

## Delete an image

Open **Assets**, then **Images**. The list shows the space that each image uses
on the host. Select an image to see its details and the machines that use it,
then select **Delete Image**. The review names the vaults and disks that need the
image. A sealed vault opens only with the build that it last started with.

Remove the machines that use the image first. Only the user who signed an image
or root can delete it. An image that cannot start can be deleted too. You cannot
undo a deletion. To use the image again, build or install it, or import the
original disk.

If the image was built again after you opened the review, nothing is deleted.

**Delete Unusable Images** shows if the list has images that no machine can start
from, such as an image without a valid signature. The review gives the reason,
the size and the storage that needs each one. Scuro then deletes them one after
the other, and you see a result for each. If you close the review during this,
the rest of the images stay.

## Forward a port

A forward lets the programs on the host reach a service in a machine. Open
**Network**, then **Forwards**, and select **Add Forward**. Choose a running
machine, its port and the port on the host. The policy of the machine must open
the port to this host. For SSH, use **Open Terminal**.

The forward is for HTTP and listens only on `127.0.0.1`. Scuro makes a new key
for it and writes the key to a file. Each request needs the header
`Authorization: Bearer KEY` with this key. A browser cannot send it. The result
names the key file, and `scuro forward ls` shows it again later.

A forward continues after you close the desktop. It ends when you sign out of
the host, or when you select it and then **Stop Forward**. Programs that use it
lose the connection.

## Choose the host on Windows

The desktop starts with the default WSL distribution and its default Linux user.
Select the host in the header to choose another distribution. Every command
and terminal then uses that distribution and account. Opening the desktop can
start the distribution.

Windows stops a WSL distribution soon after its last program ends, and the
machines in it stop like computers that lose their power. While the desktop is
open, it keeps the selected distribution running. If machines run when you close
the desktop, it asks what to do:

- **Keep Running** closes the desktop. The machines continue in the background
  until you stop them or Windows shuts down.
- **Stop and Close** shuts the machines down, then closes the desktop. If a
  machine does not shut down, the desktop stays open and gives the reason.
- **Cancel** keeps the desktop open.

To keep machines running that you start in a terminal, change
[one setting of WSL](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md#windows-with-wsl2).

An explicit choice is saved. If that distribution or its account changes, the
desktop asks you to choose again. It does not use another one. To forget the
choice, select **Use WSL Default**.

## Screens

The sidebar follows the terminal dashboard. Press a number to open a screen
when you are outside a form field. Press `/` to focus a search field.
Select **Collapse** at the bottom of the sidebar, or press Ctrl+B, to show only
the icons.

The panel on the right counts your routes, images, storage and other resources
on every screen. Below them are the errors and warnings of the host checks, and
the number of outdated components.
Select a count to open its list. Select **Collapse** or press Ctrl+I to show
only the icons and counts. A window of 960 pixels or less always shows them this
way.

Right-click a machine in a list, or select the three dots in its row, to act on
it from there. The menu shows only what Scuro allows for that machine, such as
**Start**, **Stop**, **Open Terminal**, **Open Logs**, **Copy Files** and **Edit Policy**.

Press Ctrl+K to find a machine, a project, a route, a screen or an action by
name. For example, enter `stop web` and press Enter. The search uses the last
read, so refresh first if something is missing.

Press Ctrl+N to create a machine. Press Ctrl+R or F5, or select the refresh icon
at the bottom right, to read the host again. Settings lists all shortcuts.
To read the host each time you come back to the window, set **Refresh on Return**
to **On** in Settings. It is off by default. An open dialog delays the refresh
until you close it, and a read of the last 10 seconds is not repeated.

The icon beside a hostname, an SSH command or an address copies it. Run the SSH
command in a terminal of the host. The address of a route, such as
`web.scuro:8080`, works only inside the machine that the route starts from. The
address of a forward works on the host.

The window opens again on the last screen, with the size that it had when you
closed it. On Windows it also keeps its position. If that monitor is gone, the
window moves to one that is there.

| Key | Screen | What you can inspect |
| --- | --- | --- |
| 1 | Home | Read the machine counts by state and search by name or image. Select a project to see its checks and to change it. |
| 2 | Machines | Search by name or image, filter by state and select a column to sort. Select **Group by Project** to see each project with its machines. A machine in two projects appears in both. Select a machine to manage it and to see its resources, access and guest reports. Press Esc to leave the details. |
| 3 | Network | Review routes, host firewall access and forwards. Add or stop a [forward](#forward-a-port). Show the routes as a diagram. A blocked route shows the change that Scuro suggests. An allowed route does not confirm that the service responds. **Peers** lists the [paired hosts](#paired-hosts). **Network Activity** lists the [sites that your machines use](#see-which-sites-a-machine-uses). |
| 4 | Assets | Inspect images, guest kernels, vaults and disks. Select an image, a vault or a disk to see its details or delete it. |
| 5 | Access | Compare the rule counts under **Machine Rules** and select a machine to see its rules. Select a policy file to review it, compare it with a machine and apply it. |
| 6 | Host | Inspect host checks and GPUs. Machines cannot use a GPU that is **Unsupported**. Filter checks to show only warnings and errors. Select **Open Dashboard** for the read-only terminal dashboard. **Upgrades** lists the [outdated components](#upgrade-scuro) of Scuro. |
| 7 | Settings | Adjust theme, spacing, sidebar and host panel, background, animations, the Home row limit, the [Home panels](#arrange-home) and the refresh on return. Check the host and Linux account. |

Home shows five machines by default. Choose three, five or ten in Settings.
Search covers all machines, and sorting applies before the row limit.
State counts cover the whole host. The CPU and memory totals include
running and paused machines. **CPU Use** and **Guest RAM** show the latest
guest readings. A dash means a value is unavailable.

### Arrange Home

Open **Settings**, then **Home Panels**. Use the arrows to change the order of
**Machines**, **Projects**, **Connections** and **Network Activity**. Clear
**Show** to hide a panel. Machines always stays on Home.

**Layout Preset** sets the order, the panels and the table spacing together:

| Preset | Home shows |
| --- | --- |
| Overview | All panels. This is the default |
| Focus | Machines only |
| Compact | All panels with compact tables. Only Machines is open, the others are collapsed |

The preset shows **Custom** after you change one of these yourself.

Select the arrow in the heading of a panel to collapse or expand it. The
sections in the details of a machine have the same arrow. Desktop keeps these
choices. **Reset Display Settings** restores the defaults.

### Find what you need

Select a connection on Home to see the route details. Blocked routes
appear first. Use the status filter on Network to narrow both the table
and the diagram. An **Unknown** count means Scuro could not confirm the total.

Details link to each other. A project leads to a blocked route, and the route
leads to its machines. Select the arrow at the top left or press Esc to return
one step to the link that you selected. The arrow has the name of that step.
**Close** goes back to the screen, with the same search, filters, order and
scroll position. In a form or a review, Esc closes the dialog. A new machine or a
policy edit with changes stays open until you select **Cancel** or **Close**, and
Esc in its review goes back to the form. If an item is no longer listed, was
replaced or cannot be read, you return to the nearest one that is left and see
the reason.

The details of a machine list its **Projects** and **Connections**. Those that
need attention come first. Select one to open it. A policy file with the same
hostname does not count as the machine. **Unavailable** and **Incomplete list**
mean that Scuro did not return everything, not that there is nothing.

The top edge of the window or dialog lights up during a read or operation.
It stays still with reduced motion or **Animations** set to **Off**.
Display choices are saved locally when webview storage is available.
**Reset Display Settings**, below these choices, asks first. Then it restores the
defaults and keeps your host selection.

**Theme** has two dark themes. **Dark** has strong colors on black. **Soft Dark**
has less contrast, with muted colors on dark gray.
The button in the title bar changes between the light theme and the dark theme
that you used last.

The [install guide](install.md#settings) lists where each setting is and how to
reset it.

## Upgrade Scuro

A new release of Scuro brings new programs. The guest kernels, the images and the
machines on the host stay as they are until you upgrade them. **Upgrades** on Host
lists each component with the installed and the available version. **Outdated**
components come first, with the reason and the next step. The details of a machine
also say when it uses old versions.

1. Upgrade the Scuro programs with their package or installer, then select
   **Refresh**.
2. Read the steps under **Upgrades**. Stop the machines that a step names. Their
   vaults open only with the installed image.
3. Select **Open Upgrade**. A terminal shows the plan and asks before it changes
   anything. It can ask for your `sudo` password.
4. Return to Desktop and select **Refresh**. Restart the machines that are still
   outdated.

The upgrade does not stop a running machine. The list compares only what is on the
host. The terminal also asks kernel.org for newer Linux versions, so its plan can
be longer. An image that was built on this host needs its Scuro folder. Run
`scuro upgrade` in that folder. **Not Compared** means that Scuro cannot compare
the component, such as an imported disk with its own system.

An encrypted vault opens only with the kernel and the image that its machine uses
now. The upgrade changes the vault to open with the new ones, and its data stays the
same. Before that, the terminal asks if it can continue without a backup. To save backups, answer no and run `scuro upgrade` with a backup folder. The [guide of Scuro](https://github.com/frizzoot/Scuro/blob/main/docs/upgrade.md)
describes the backups and what to do after a failure.

## Paired hosts

Scuro can pair two hosts, so that a machine on one can connect to a machine on
the other. In Scuro this is experimental. Set up and pair the hosts in a terminal
with `scuro peer`, as the [guide of Scuro](https://github.com/frizzoot/Scuro/blob/main/docs/peers.md)
describes. Desktop shows the result under **Peers** on Network. It cannot manage
the machines of the other host.

Select a host to see its address, fingerprint and connections. The list says that
this host trusts the other one, not that it responds. **Check** connects to it
once and confirms its key. This can take 15 seconds. If the address is
**None**, only the other host can connect. WSL2 on Windows usually connects to
others and does not accept a connection from them.

To let a machine here connect to one on a paired host, select **Edit Policy** and
add the hostname and the name of that host, such as `web.lab` with port `8080`. To
accept a connection from there, add the name of that host first, such as
`lab/web`. Both hosts must allow the connection. Its status is **Remote** because
Scuro checks only the policy on this host.

## Messages and results

The bottom bar shows the most recent message on one line: a host notice, or the
state of a change or a copy when you leave its dialog. Point to a message that is
cut off to read all of it. A new message replaces the one before it. Select
**Dismiss** to clear it. A change or a copy that still runs then shows again. You
can change hosts after the operation returns.

Select the bell in the bottom bar to open **Activity**. It lists the last 20
changes that you submitted, with the time and the result. Use it to find a
result after its message was dismissed or replaced.

| Result | What to do next |
| --- | --- |
| Confirmed | Scuro confirmed the change at that time. The host can have changed since then. |
| Partly Completed | Check the machine before you continue. |
| Unconfirmed | The request can still be running. Refresh and check the list before you try again. |
| Rejected | Correct the cause or start a new review. |
| Not Completed | A copy stopped with an error. Files that were already copied stay. Correct the cause and copy again. |
| Cancelled | You cancelled a copy. Files that were already copied stay. |
| Review Changed | Nothing was sent. Start a new review. |

**View Machines**, **View Forwards** and the similar buttons open the list to
check.
Activity never repeats a change. **Clear History** removes the results and
keeps a change in progress. The list also clears when you close the desktop,
or when the host or its account changes.

The end of the bottom bar shows the state of the latest read.

| State | Meaning |
| --- | --- |
| Last Read | Scuro returned every section. An empty list means that there are no entries. |
| Partial Read | Some sections are missing or incomplete. The rest is current. |
| Read Failed | There is no current data. The desktop does not show the old lists. |

Select **Partial Read** or **Read Failed** to see the reason, the affected
sections and the time of the last read that returned data. **Retry** reads the
host again. A failed host check, a blocked route or an invalid policy is a
finding. It does not make a read partial.

Refresh after a change in the CLI or the terminal dashboard.
Closing the window leaves the machines running. For the full inventory, check that
`scuro report -json` returns schema version 2. If that report is unavailable,
the desktop can still show machines and host checks.

The desktop reads the host at startup, on refresh and after a change. After the start of a
machine, it also asks Scuro every few seconds if the machine answers, and then updates
**Guest Health**. Scuro manages the machines, policies and storage. If you close the window
during a change or a copy, the desktop asks first. The change continues without the window,
but the copy stops. The desktop does not install Scuro or run a separate management service.

On Windows, drag the header to move the window. Double-click the header
to maximize the window or restore its size. Drag an edge or a corner to
resize the window. On Linux, use the standard window controls.
