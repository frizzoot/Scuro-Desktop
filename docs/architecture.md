# Architecture

Desktop is an optional client for Scuro. It uses only the commands of the installed
Scuro CLI. It does not import internal packages of Scuro, connect to its daemon
directly or change its storage.

## One refresh

1. The Svelte interface calls `window.go.main.Desktop.Overview()`. Calls that
   arrive during a read share its result.
2. The Go adapter verifies the host, then checks the installed CLI. It reads the
   inventory, the paired hosts, the projects, the host checks, the upgrades and the controls at the same time. Each command has its own
   deadline. An error in one of them does not hide the others.
3. The adapter returns the fields the interface needs. The frontend replaces
   its snapshot. It searches and filters the snapshot locally. The time in
   the footer identifies the last read. Host notices and operation results
   stay in the footer as the user scrolls. The footer shows only the newest one,
   on one line. A finished one that was replaced does not come back, but Activity
   keeps it. A dialog shows its own operation while it is open.
4. A change of host or a closed window cancels the read. A late reply from the
   previous host is discarded. No desktop process needs to stay active.

| Command | Accepted result | Failure behavior |
| --- | --- | --- |
| `scuro version -json` | Exit 0 and a nonempty version. Development builds can report `unknown`. `capabilities` names the optional features of this Scuro. Without a name in it, the desktop does what works with Scuro v0.1.0-alpha.1. | Stop the refresh and explain the installation or response problem. |
| `scuro report -json` | Exit 0, schema 2, a complete Machines summary and a machine array. | Retain partial resource warnings. If the report cannot supply the machine list, use the fallback below. |
| `scuro ps -a -json` (fallback) | Exit 0, schema 1 and an array named `vms`. | Show an unavailable list. Only an empty array means there are no VMs. |
| `scuro doctor -json` | Schema 1 with findings. Exit 0 accompanies `ok: true` and exit 1 accompanies `ok: false`. | Show failed checks with their hints. Treat inconsistent status or malformed JSON as unavailable. |
| `scuro project ls -json` | Schema 1 with `projects` and `issues`. Exit 0 accompanies no issues and exit 1 accompanies at least one. | Show the projects as unavailable. With issues, show the list as incomplete. |
| `scuro upgrade -check -json -offline` | Schema 1 with `items` and a matching `outdated` count. Exit 0 accompanies `up_to_date: true` and exit 3 accompanies `up_to_date: false`. | Show the upgrades as unavailable. Exit 2 is a Scuro without this command, so ask for an update. |
| `scuro control status -json`, only with the feature `control.json` | Exit 0, schema 1 and the scope of this account. | Show no controls and name the gap in the read details. |
| `scuro peer ls -json` | Exit 0, schema 1 and an array named `peers`, each with a valid name and a full fingerprint. | Show the paired hosts as unavailable. |

The report supplies the machines and related resources in one read. Each
resource list uses its summary for scope and completeness. A partial count
is unknown even if the list is empty. Keep the rows that Scuro could read
and show the problem. Never derive a policy permission from a missing row.
`listed` in `desktop.ts` returns a list only if its summary confirms it, and
all counts use it. The details of a machine use the same snapshot. Only the policy section reads
more, with `scuro info`.

`project ls` returns the members and the checks of every project in one read.
Do not call `project show` for each one. The path of a project file stays in
Go. **Pass** needs a member, a readable policy for each one and a pass for each
rule. If the reply says **Pass** without these, or has a status that the desktop
does not know, the project shows as **Unknown**. Keep the reason of a partly
readable project. A member links to a machine only when it is a VM and the
snapshot lists its exact hostname.

Each route in the report has a status and a note. A blocked route also has
`fix` and `fix_vm`: the smallest change in words, and the machine whose policy
needs it. Do not parse `fix` or fill in a form from it. The desktop shows the
text and opens **Edit Policy** for that machine, where the user makes the
change and reviews it. If `unavailable` names an end, say no more than Scuro
does. The table, the diagram and the details show the same rows. `project ls`
has other words for a blocked route, so a project shows the note of the report
when both reads found the route blocked.

`upgrade -check` changes nothing, and `-offline` keeps a refresh off the network.
The list leaves out the machines that are current. `reason`, `note` and `command`
are the words of Scuro. Desktop adds one sentence for the next step, made from
`action`, `waits_for` and `needs_restart`, and none for an action that it does not
know. An image or a machine links to its details only by an exact name in the
same snapshot. The upgrade itself needs `sudo`, a question and often many
minutes, so it runs in a terminal and Desktop does not follow it.

The contract follows the [CLI reference of Scuro](https://github.com/frizzoot/Scuro/blob/main/docs/cli.md).
Accept additional fields within schema 1. Reject unknown schema versions.
An unfamiliar state displays as unknown. A missing resource limit displays as a
dash. A running VM can still be waiting for SSH.

Desktop can be newer than the installed Scuro. A command that does not know an
option refuses it with exit 2 and changes nothing. The desktop then asks the user
to update Scuro. Never send the request again without the option.

The report has no paired hosts, so Go adds the reply of `peer ls` to its lists as
**Peers**. A paired host has a reference made from its name and key, and
`CheckPeer` accepts only a reference of the last read. A route to a paired host
names its machine `VM.PEER`, and a caller from there is `PEER/VM`. **Edit Policy**
puts them in `network.remote` and `listen.from`.

### The state of a read

`readStatus.ts` classifies the latest accepted snapshot and reads nothing
itself.

| State | When |
| --- | --- |
| Complete | The report, the projects, the host checks and the upgrades returned, each displayed resource is confirmed and no project was left out. |
| Partial | Some of this is missing. The machines can come from the fallback. |
| Failed | The binding did not reply, the host is not verified, Scuro did not return its version, or no section has data. |

Sections with the same reason share one explanation. Findings, such as a failed
check, do not change the state. The footer keeps two times: the latest attempt
and the latest read with data. A new epoch clears both. A discarded read changes
neither. A failed read closes the details on screen, and a later read does not
open them again.

### The trail of details

`navigation.ts` keeps the details that the user opened, one after the other,
in memory only. The last one is on screen. The page below stays mounted, so its
search, filters, order and scroll positions need no copy.

A step holds a kind, a key, the link that the user followed and the scroll
position. It holds no object from a reply and nothing of a form, a review, an
SSH check or a suggested change. A trail has at most eight steps, and an item
that is in it already is a return to that step. A new epoch ends the trail.

Each return looks up the key in the latest snapshot. A machine needs the same
reference, so a replacement with the same hostname needs a new selection. An
item that is not there is passed over, and the nearest earlier one shows the
reason. A missing or incomplete list never says that something is gone. A
return reads nothing from the host, except the policy of a machine.

A start or a stop from Desktop gives a machine a new reference. The next read
then updates the earlier step of that machine. A change from outside does not.

The focus goes to the link with the same key. If that link is gone or is not
the only one, its section heading takes the focus.

### Places in a window

A window changes while the user reads it: a check returns, a change ends, or a
question opens. These rules keep the controls where they are.

- The top edge of a window depends only on the kind of the window and on the
  height of the program, not on its content. A window grows at the bottom.
- `.news`, or the bar with the buttons of a form, holds every message, question
  and reason. It stays at the bottom, above the details that scroll.
- `slots` in `finder.ts` gives each action of a machine one place. An action that
  is not possible is disabled, not left out.
- A live machine has the tabs **Details**, **Live View** and **Network Activity**. The window
  scrolls the details. The other two have the height of the window, and only their lists scroll.
  `.news` is below all of them. Each tab keeps its place, also behind a review. `Inspector.svelte`
  holds the selected tab, so it stays when the machine starts again.
- An answer of a check has a line of its own. Columns and buttons with a value
  that changes have a minimum width.

`steady.test.mjs` compares the place of each control before and after such a
change.

### Related items

`relations.ts` joins the machines, projects and routes of one snapshot. It runs
once for each accepted read, and its work grows with the number of rows. The
dialogs share the result, so an expanded list asks the host nothing.

- Only the hostname of a machine with a reference joins the lists. A label, a
  policy file and the name `host` do not.
- An unavailable end of a route has no link and is not joined to a machine,
  also when another list has that name.
- A rule leads to a route only if both reads found the same block between the
  same ends on the same port, and only one route matches.
- A missing list, an incomplete list, a project that Scuro cannot read and an
  empty list stay different.

### Row menus and Find

`finder.ts` holds the menu of a machine, the entries of Find, the search and the
groups by project. It has no state and reads only the latest snapshot, so
neither the menu nor Find asks the host for anything.

- A menu lists what Go returned in `actions` for that machine, and nothing else.
  Go checks the reference again when the user selects an item.
- An item that needs another change to finish stays in the menu and cannot be
  selected. Opening a terminal and copying files do not wait.
- **Stop**, **Restart** and **Block Network** ask first, in a small dialog with **Cancel** selected.
  Edits and removals open the details at the same form or review as before.
- The rows of the machine list have the hostname as their key, so the focus stays
  on its machine when a read or a sort moves the row.
- A machine in several projects appears in each group. **No Project** needs a
  complete list of projects. Otherwise, the group is **No Known Project**.

## Display settings

The webview stores theme, the last dark theme, spacing, sidebar labels, the host panel, glass,
motion, the Home row limit, the grouping of machines, the refresh on return and
the last screen with its tab under `scuro.display.v1` in local storage. The UI
validates each field on load and uses session defaults if storage is
unavailable. Resetting these settings leaves the host selection alone. Machine
data, searches, notices and host details stay out of this record.

The record is in the folder of the webview. On Windows, Go names it
`%AppData%\scuro-desktop.exe`, also for a program file with another name. On
Linux, WebKitGTK names `~/.local/share/scuro-desktop` after the program file, so
a renamed program starts with new settings there.

**Refresh on Return** reacts to the focus event of the window. There is no
timer and no polling. It starts no read within 10 seconds of the last one or
while one runs, and an open dialog delays it until the dialog closes.

The page copies text with the clipboard call of Wails. It never reads the
clipboard.

## The window

`internal/window` returns the window to its last size and place. Go saves them
in `scuro-desktop/window.json` when the window closes, and the page has no part
in it. The file is an untrusted input. A missing or invalid one gives the
default window.

- Windows reports the place with `GetWindowPlacement`, which also knows it for
  a maximized or minimized window. The Wails calls do not fit here, because they
  read a position on the desktop and set one on the current monitor.
- The numbers are pixels, so the file also has the DPI. A new scale changes the
  size with it. The manifest of the program asks for the scale of each monitor,
  so the scale can also change while the window goes back to its monitor.
- The window goes back before it is on screen. It is moved into the free area of
  the nearest monitor, and gets smaller only if it does not fit there.
- On Linux only the size is kept. The desktop environment chooses the position.

## The selected host

A session has one target. Its `kind` is `linux` for the current account on this computer,
`wsl` for a WSL distribution with a Linux user and a UID, or `ssh` for a remote host. Every
command in WSL starts with `wsl.exe --distribution D --user U --exec`, so a change to the WSL
default cannot redirect it.

All access to that host goes through a `route` in `route.go`. It starts a program and
waits for it, streams its output, opens it in a terminal, finds or writes a file
where the host can read it, and supplies the sentences that name the host.
`here.go` is the route to this computer, `wsl.go` is the route to a distribution, and
`remote.go` is the route to a remote host. The other files name programs, arguments and
paths as the host sees them, and never check which kind of host it is. A test enforces
this. A new kind of host needs its own route. Do not detect a kind of host by an empty
field.

A request uses the same route until it ends. Each selection of a host creates a new
route, even for the same host, so no stored information of the previous route is used.

WSL stops a distribution without a running command after 15 seconds, also when
a service of it runs. Its machines then lose their power. After the first read,
the desktop therefore keeps `cat` running in the selected distribution. It ends
when its standard input closes: when another host is selected, and when the
desktop ends for any reason. If the user stops WSL, the desktop does not start it
again by itself. The next read does.

When the window closes, `OnBeforeClose` keeps it open if a change or a copy
runs, or if a WSL distribution is kept running. The page then calls `Closing`,
shows what ends with the window, and closes it with `Leave`. If the page does not
react for five seconds, the next request closes the window and the machines keep
running.

**Keep Running** starts a hidden command that is independent of the desktop. It
reads `scuro ps -json` every 30 seconds and ends when no machine runs. The desktop
starts the same command when the user selects another host. The question about
machines does not appear if `.wslconfig` has a negative `instanceIdleTimeout`,
because WSL then does not stop a distribution.

`internal/preferences` stores an explicit choice in `scuro-desktop/host.json`
below the configuration directory of the user. The file is an untrusted input.
Before use, the distribution must be in the WSL list and the account must have
the saved UID. For a remote host, the file has only its name in the list. A choice that
fails asks for a new one. It never falls back to another host.

A dialog covers the header, so `RemoteTag.svelte` names a remote host in the title of each
dialog that can change something. It shows nothing for this computer and for WSL.

If a read returns another account, all references, reviews and drafts of the
previous one end. A request that started before that sends nothing. If two reads
run, the older one never replaces the newer one.

### Remote hosts

The file `hosts.json`, next to `host.json`, contains the list of remote hosts: the name, the
address, the port, the account and its UID, the host key, and the path of the key file if the user
selected one. It contains no secrets. The file is not trusted, so Desktop checks each field before
it uses the field in a command line or a configuration.

Desktop contains no SSH code. It runs the OpenSSH client of the operating system, with a separate
configuration for each login in the directory `ssh` next to the list. The client does not read the
SSH configuration of the user, so a `ProxyCommand`, a port forward or a shared connection in that
file has no effect. Each configuration contains one host key. It allows only a login with an SSH
key, and the client asks no questions.

`CheckHost` reads the host key of a new host without a login, and the page displays its
fingerprint. `AddHost` requires the token and the fingerprint of this check. Only then does Desktop
log in, and it saves the host if the login succeeds. If the host later has a different key, Desktop
closes the connection and explains the reason. The page has no option to ignore this.

An SSH server refuses too many logins at the same time, and each login takes time. The route
therefore keeps one connection open, which runs `scuro session -json`. `link.go` is the client of
this session. It sends the arguments of each command with a number, and receives the output and the
exit status. A command that changes something is marked with `keep`, so that it can finish after
the connection is lost. Desktop never sends a request again after a lost connection. The next read
opens a new connection. After a failure, Desktop reports the same failure for two seconds without
another attempt, because one refresh runs several commands.

Only one goroutine writes to the connection, and requests wait for it in a short queue. A host that
stops reading therefore cannot delay a command longer than its time limit. If the connection ends,
Desktop knows that a request in the queue was never sent, and reports that it did not start. For a
request that was already sent, it reports that the result is not known. If the host does not
confirm the end of a command within 20 seconds, Desktop closes the connection.

The host cannot read a file on the local computer. Desktop therefore sends a policy or a spec file
that the user selected to the session, which stores it as a private file. A build runs in a terminal
with a separate login and can start after the session has ended. Its spec file is therefore marked
with `keep`, and `scuro build` deletes it at the end. If the build does not start, Desktop deletes
the file.

For a file copy, the session creates a private directory on the host. A second connection transfers
a tar archive with `scuro session -unpack` or `-pack`, so that a large copy does not delay other
commands. Desktop checks the names in an archive from the host before it creates a file, and never
replaces an existing file. If a copy from the host fails, Desktop deletes the incomplete file. The
session deletes its files on the host when it ends.

If Scuro on the host is too old for sessions, each command opens its own connection, and at most
four commands run at the same time.

## Machine references

A hostname can belong to a different machine later. The interface therefore
passes an opaque reference that covers the hostname, the boot and the saved
definition. Go resolves it against the latest snapshot and reads the machine
list again before a change. If the VM restarted or was replaced, the request
is refused. Labels are for display only.

Scuro also checks the boot with `-instance`, and the saved definition with
`-definition`.

## Changes

| Binding | Command | Confirmed when |
| --- | --- | --- |
| `ReadRecipe` | `scuro policy show -json debian`, or `scuro policy show -json FILE` for a listed policy | The reply is a complete policy. The session keeps the text. |
| `CreateMachine` | The same command with `-hostname NAME` and without `-dry-run` | Exit 0 and the reply names the new boot. |
| `SaveMachine` | As for `CreateMachine`, without `-start` | Exit 0 for that hostname. A VM that is saved but not in its project is a partial result. |
| `OpenRecipe` | `scuro policy check -json FILE`, then `scuro policy show -json FILE` | As for `CheckPolicyFile`. The session keeps the text. |
| `PreviewMachine` | `scuro create -json [-from FILE] [-image IMAGE] [-project FILE] [-hostname NAME] -start -dry-run -- LABEL` | The reply is a complete plan. Exit 1 with a plan reports a capacity shortfall. |
| `StartMachine` | `scuro start -dry-run -json`, then `scuro start -json`, both with `-instance`, or with `-definition` before the first start | Exit 0 and a new boot of the same definition. |
| `RestartMachine` | `scuro restart -json -instance ID @NAME` | Exit 0 and a new boot of the same definition. |
| `StopMachine` | `scuro stop -json -instance ID @NAME` | Exit 0 for that hostname. |
| `PauseMachine`, `ResumeMachine` | `scuro pause -json -instance ID @NAME`, `scuro resume -json -instance ID @NAME` | Exit 0 for that hostname. |
| `CheckSSH` | `scuro ssh -check -instance ID @NAME` | Exit 0. This is a response from the server and not a login. |
| `CheckPeer` | `scuro peer ping NAME` | Exit 0. Scuro connected to the paired host and its key is the trusted one. Nothing changes. |
| `OpenTerminal` | `scuro ssh -instance ID @NAME` in a terminal | The terminal opened. Its result stays in the terminal. |
| `OpenShell` | `scuro exec -check -tty -wait 30 -json -instance ID @NAME`, then `scuro exec -tty -instance ID @NAME` in a terminal. Only with the feature `exec.pty`, and if the list says that the policy allows commands | The check exits with 0 for the same hostname with `ready`. The terminal then opened, and its result stays there. Exit 1 gives a `reason`. With `unsupported`, the image needs a new build. |
| `CheckPort` | `scuro forward check -json @NAME PORT`, then `scuro ps -a -json` | Exit 0 with the code `ok` for the same hostname and port, and the same boot is listed. Exit 1 with another code gives the reason. Nothing changes. |
| `NetworkActivity` | `scuro net activity -json -instance ID @NAME`, only with the feature `net.activity` | Exit 0 for the same hostname and boot. Exit 1 with `supported: false` is an older running service. Only this, or a Scuro without the feature, shows the refusals of `scuro info` in its place. Every other failure shows its reason. Nothing changes. |
| `ControlMachines` | `scuro control network block`, `network restore`, `vms pause` or `vms resume`, each with `-y -json`, only with the feature `control.json` | Exit 0 with `complete` and the same action. Exit 1 with a reply that is not complete is a partial result. Everything else is not confirmed and never sent again. |
| `Live`, `EndLive` | `scuro watch -json -stdin-cancel -instance ID @NAME` and `scuro logs -f -stdin-cancel -n 300 -instance ID @NAME`, only with the feature `watch.json` | Each record names the same hostname and boot. An `end` record ends the view. Everything else is a lost connection, and the command runs again. Nothing changes. |
| `StartTerminal`, `Terminal`, `TypeInTerminal`, `EndTerminal` | For a shell, the check of `OpenShell`. Then `scuro terminal -json -instance ID -cols N -rows N [-ssh] @NAME`, only with the feature `terminal.screen` | Each record is a complete screen or a change that fits on the last one. An `end` record ends it, with the exit status of the program. Everything else is a failure. The command never runs again by itself. |
| `BlockNetwork` | `scuro control network block` or `network restore`, with `-y -json -instance ID @NAME`, only with the feature `control.vm.network` | Exit 0 with `complete`, the same action and the same machine. Exit 1 without a reply changed nothing. Everything else is not confirmed and never sent again. |
| `ReviewRule` | `scuro policy apply -dry-run -json -instance ID -allow-read HOST:PORT @NAME`, only for a row with `can_allow_read` and with the feature `policy.allow.read`. For full access and for **Block**, `scuro policy show -json @NAME` and then the dry run of an edited policy, as in `ReviewEdit` | Exit 0 for that hostname. Nothing changes. |
| `CheckBoot` | `scuro attest -json @NAME`, then `scuro ps -a -json` | Exit 0 with a verified record of this boot and an image that matched, and the same boot is listed. Without the feature `attest.json` the command has no `-json`, and only its exit status counts. Nothing changes. |
| `OpenLogs` | `scuro logs -n 200 -f @NAME` in a terminal that waits for Enter after it, without `-f` if Scuro does not have the feature `logs.follow` | The terminal opened. |
| `OpenConsole` | `scuro console @NAME` in a terminal, only if the list says that the machine has a console | The terminal opened. |
| `AddForward` | `scuro ps -a -json`, `scuro forward ls -json`, then `scuro forward -d -listen 127.0.0.1:LOCAL @NAME PORT` | Exit 0, and `scuro forward ls -json` lists it with that address and a key file. |
| `StopForward` | `scuro forward ls -json`, then `scuro forward stop NAME PORT` | Exit 0. The same forward was listed just before. |
| `OpenDashboard` | `scuro dashboard -read-only` in a terminal | The terminal opened. |
| `OpenUpgrade` | `scuro upgrade` in a terminal that waits for Enter | The terminal opened. Scuro shows its plan there and asks before it changes anything. |
| `ReviewPolicy`, `CheckPolicyFile` | `scuro policy check -json FILE`, then `scuro policy show -json FILE` | The reply names the same file. Exit 1 with a reply reports an invalid file. |
| `ComparePolicy` | `scuro policy apply -dry-run -json @NAME FILE` | Exit 0 for that hostname. Nothing changes. |
| `OpenApply` | `scuro policy apply @NAME FILE` in a terminal | The terminal opened. A new comparison shows the result. |
| `EditPolicy` | `scuro policy show -json @NAME` | The reply names the same machine and says if it runs. Nothing changes. |
| `ReviewEdit` | `scuro policy show -json @NAME`, `scuro policy check -json FILE`, then `scuro policy apply -dry-run -json @NAME FILE` | The policy is still the one that was opened. Nothing changes. |
| `ApplyPolicy` | `scuro policy apply -dry-run -json @NAME FILE`, then `scuro policy apply -y -json -base BASE @NAME FILE`. After `ReviewRule`, both have `-instance ID -allow-read HOST:PORT` in place of the file | Exit 0 for that hostname without `save_failed`. Exit 1 with `save_failed` is a partial result: the rules are active, but not saved. |
| `SavePolicy` | `scuro ps -a -json`, then `scuro policy save -json @NAME FILE` | Exit 0 and the reply names the same machine and file. The user chooses the file in the system dialog, and it must not exist. |
| `SetLabel` | `scuro rename -json -definition ID -- @NAME LABEL` | Exit 0 for that hostname with the same label. Another label in the reply is a partial result. |
| `PreviewClone` | `scuro clone -dry-run -json -definition ID -- @NAME LABEL`, only with the feature `clone.review` | Exit 0 and the reply names the same definition and label, with a `base`. Nothing changes. |
| `CloneMachine` | `scuro clone -json -definition ID -base BASE -hostname HOSTNAME -- @NAME LABEL` | Exit 0 for that hostname. A machine with that hostname in the list is no proof, because another request can have made it. The result is then unknown. |
| `CreateProject` | `scuro project create -json NAME` | Exit 0 and the reply names the project. |
| `RenameProject` | `scuro project rename -json FILE NAME` | Exit 0 and the reply has the new name. |
| `PreviewProject` | `scuro project ACTION -json -dry-run FILE [@NAME...] [PORT]` | Exit 0 and the reply names the same action, file and member, with a `base`. Nothing changes. |
| `ApplyProject` | `PreviewProject`, then `scuro project ACTION -json -base BASE FILE [@NAME...] [PORT]` | Exit 0 with the same names. `outcome` in the reply gives a partial or unknown result. |
| `PreviewRemove` | `scuro rm -dry-run -json -definition ID @NAME` | Exit 0, an eligible verdict and the same definition. |
| `RemoveMachine` | `scuro rm -y -json -definition ID @NAME` | Exit 0 for that hostname. |
| `CopyFiles` | `scuro ps -a -json`, `scuro info -json @NAME` if the ports do not decide the way, then `scuro cp -json -stdin-cancel -transport WAY -instance ID [-r] FILE... NAME:DIRECTORY/`, or `-r NAME:PATH FOLDER/` from a machine | Exit 0 and the reply names the same machine. |
| `PreviewDelete` | `scuro vault ls -json` or `scuro disk ls -json`, then `scuro ps -a -json`. For an image, `scuro image ls -json`, `scuro ps -a -json` and both storage lists | The same ID is listed. No machine with that hostname runs, or no machine uses the image. Nothing changes. |
| `DeleteStorage` | `scuro vault rm -y -id ID NAME`, `scuro disk rm -y -id ID NAME` or `scuro image rm -y -manifest DIGEST NAME` | Exit 0. The reply is only text. |
| `BuildRecipes` | `scuro build -list -json` | Exit 0 and valid image names. Requires `image.build.json`. The list on screen leaves out `base`, which only checks a host. |
| `OpenSpecFile` | Reads caller-picked `spec.json` once in Go (up to 64 KiB) | File bytes stay pinned in Go memory for the session generation. |
| `PreviewBuild` | `scuro build -dry-run -json -y` with the options of the build, `-remember` if the user wants to save the recipe (`image.recipe`), plus fresh `scuro limits show -json` (`host.limits`) and `scuro image key-status -json` (`image.trust.local`) when needed | Exit 0, valid schema, and a single-use review token with a unique ID. Nothing changes. |
| `OpenKeySetup` | Opens `scuro image keygen` or `scuro image trust-local -scope NAME` in a host terminal | Never prompts for `sudo` in the webview. |
| `OpenBuild` | Reserves and consumes the single-use review token under lock, pins `-backend` for `builder`/`mkosi`, asks for the plan again, and opens `scuro build -y ...` with the same options in a host terminal | The plan is byte for byte the reviewed one. Exactly one terminal per accepted review; failed launches require a fresh preview. |
| `PreviewRebuild` | `scuro upgrade -check -json -offline -image NAME`, with `-update-packages` for the newer archive, plus `scuro limits show -json` and, for a blocked rebuild, `scuro image key-status -json`. Only with the feature `upgrade.portable` | The reply of an upgrade check with this image, and a `rebuild` with a known state. If it is not blocked, it has `changes` and the digest `review`. Nothing changes. |
| `OpenRebuild` | Consumes the review token like `OpenBuild`, and opens `scuro upgrade -image NAME [-update-packages] -review DIGEST -y` in a terminal that waits for Enter | The terminal opened. Scuro compares the digest again and builds nothing else. Only another build of the image in a later inventory of the same host is a success. |
| `PrepareVaultJob` / `PickVaultFile` | Validates the selected sealed vault (`Assets › Vaults`) or verification mode and records system-dialog paths in Go | Paths never come from the webview; private keys on Windows must live on the selected WSL2 Linux filesystem. |
| `RunVaultJob` / `CancelVaultJob` | `scuro vault backup -json ...` or `scuro vault verify ...` | Cancelable long-running job; distinguishes complete, partial (vault saved without image), cancelled, and rejected outcomes. |

### Interface contracts

- **Tabs:** Content panels that switch views inside one detail dialog (`Machine.svelte`) use ARIA `tablist`/`tab`/`tabpanel` with arrow-key navigation. Section switchers on list screens (`Resources.svelte`, `Checks.svelte`) use `aria-pressed` buttons.
- **Disabled controls:** Form and dialog buttons use native `disabled` while busy. `aria-disabled` is reserved for controls that must remain keyboard-focusable or keep explanatory tooltips (row-open links while refreshing, menu/listbox items, and actions with disabled explanations).
- **Failure states:** Read and host failures render as `.notice` callouts rather than `.empty` list placeholders, with **Retry** for failed reads and **Refresh** for normal re-reads (**Re-check** inside review dialogs).

`MachineDetails` reads `scuro info -json @NAME` and then the machine list, to
confirm that the reply belongs to the same boot. `Targets` and `SelectTarget`
list and select WSL distributions.

A guest chooses the names in its network activity. They stay in the open window:
never put them in a message, the history, a setting or a log. The page reads
them when the user first opens the tab, selects **Refresh** or comes back to the
window while the list is open. There is no timer. A result that Desktop does not
know shows as its kind, without a note.

### Live View

`live.go` manages one view for one boot of a machine. While the view is open, it runs two
commands, and keeps the latest values and the last lines of the log. To end a command, it closes
its standard input, because this also works through `wsl.exe`.

- The page requests the values with `Live(ref, cursor)`. Go replies when something has changed since
  the cursor, or after 20 seconds. Parts that have not changed are null. The reply always contains
  the latest values instead of a queue of events, so a slow page delays nothing and never
  displays an outdated state.
- Only one request runs at a time. The view ends with `EndLive`, when the user opens another
  machine or selects another host, or after 30 seconds without a request.
- If a command ends without an `end` record, Desktop starts it again after 1, 2, 4, 8 and then
  every 15 seconds. Until then, the old values remain visible and the state is `lost`.
- `watch.svelte.ts` stores the values for the page. It belongs to `Machine.svelte`, so the values
  are still there after the user closes a review. It sends requests only while the tab is open and
  the window is visible.
- If the boot has ended and the lists still show the machine as running, `Machine.svelte` disables
  its actions and closes an open question. The user first has to open the new start. Go also
  compares the boot before each change, so Desktop refuses such an action in any case.
- A problem with the log stays visible until the log has new text, or until a new log command has
  run for five seconds. The second condition is necessary because a log can be empty.
- `live.ts` contains the texts and the calculations, so they can be tested without the page. A value
  that Scuro does not know is never displayed as zero.
- `LiveRows.svelte` does not move its rows while the pointer or the focus is in the list, so that a
  button cannot move while the user selects it.
- If a request fails or Go refuses it, the badge, the color and the time show that the values are
  old. No row can start a review until **Try Again** returns new values. Actions that do not depend
  on the rows, such as **Block Network**, remain available.
- A rule starts from the references of `ReviewRule`, as in the tab **Network Activity**. Live View
  offers only read-only access.

### Terminal in Live View

The output of a machine is not trusted, and the page can send commands that change the host. The page
therefore never receives the control sequences of a terminal. `scuro terminal` interprets them on
the host and sends lines of text with colors and styles, which the page displays as text. The page
contains no terminal emulator, so a machine cannot change the window title, write to the clipboard
or open a link.

- `terminal.go` checks the size and the styles of each record, and removes control and
  format characters from the text. It stores only the latest screen. The page requests
  it with `Terminal(id, cursor)`, as in Live View, and receives the lines that changed. A program
  with a lot of output therefore cannot fill a queue or delay the page.
- Only one terminal can be open. It closes when the user closes the details of the machine or the
  window, opens another terminal or selects another host. Scuro then sends `SIGHUP` to the programs
  in the terminal, as if a terminal window had closed.
- The input is a list of actions: text, a key, a paste, a scroll or a new size. Scuro converts them
  to the bytes that the program expects. The page sends one request at a time, so the input stays
  in the correct order.
- `keyOf` in `terminal.ts` decides for each key whether it is for the machine, the page or the
  operating system. Only the keyboard and the mouse of the user can start an action of the page. The
  output of the machine cannot.
- If pasted text contains a line break, the page always displays its first five lines and asks for
  confirmation.
- `leaving.svelte.ts` asks for confirmation before the details close while programs can still run.
  The question before the window closes also mentions the terminal.
- Desktop never writes the contents of a terminal to the preferences, to **Activity** or to a log.
- A shell and an SSH login are separate actions. If one of them fails, the page displays the reason
  and does not try the other one.
- Desktop includes the fonts of the terminal. `fonts/README.md` describes how the font for lines and
  symbols was created. A character that is missing in both fonts is displayed in a separate cell, so
  that the columns stay aligned.

`AllNetworkActivity` reads the same record for each running machine of the
account, at most four at a time. The page calls it after a read of the host,
only on Home and Network, and nothing waits for it. `App.svelte` alone owns this read, and it
keeps only the answer to the latest read of the host. Until that is there, the old rows are
marked and open nothing. A row carries the reference of its machine, which is checked again
when it is selected. It has no references for `ReviewRule`, so a rule always starts from the
list of one machine. Find knows the screen and never a site.

The page sends the reference of a row to `ReviewRule`, never a name. Go keeps the
sites of the latest list, with the actions that each row offers. Only Scuro decides if
read-only access is possible. For full access and for **Block**, Desktop compares the row
with the active policy, in the same way as the router of Scuro, and Scuro checks the
edited policy. No access changes with one click: each action opens a review, and the
review of full access warns that programs can send any data. A rule that is closed for
one site and allows others is named in the review.
When a rule is active, the page reads the list once and keeps `epoch` and `seq`. A
row for this site with the kind `opened` and a higher `last_seq` in the same epoch is a
new connection. Another epoch, or a list that lost rows without such a row, is an unknown
result. A later policy edit ends this check, and an open list is read again.
A connection is not proof that a program got what it needs.

`attest`, `logs`, `console` and `forward` take a hostname and no ID of a boot.
The desktop reads the machine list again and refuses the action, or drops the
answer, if another boot has the name. A forward has a reference made from its
machine, port and address. The report says only if a forward needs a key, and not
where the key is. Scuro allows one background forward to a
port of a machine, so the desktop reads the list first and explains the refusal.
It offers no forward without a key.

A preview returns a token. **Create** repeats the preview and compares the
image, policy and kernel with the reviewed ones. If they differ, it returns
the new plan and sends nothing. The reviewed hostname is part of the request,
so Scuro refuses a repeat instead of making a second VM.

The form for a new machine starts from a policy: the default of Scuro, one of
the list, or a file that the user picks, such as a recipe from Scuro.io. The
desktop reads a picked file once, up to the 64 KiB that Scuro accepts. A file
that changes or disappears later has no effect. If the policy names no image,
the user selects one that the report lists as usable.

Go puts the settings of the form into the text of that policy, and changes only
the fields that differ. All other fields stay, also the ones that the desktop
does not know. The preview and `CreateMachine` or `SaveMachine` get the text in
a short-lived private file, with `-from`. Without a change to the default
policy, there is no such file and Scuro reads its own. Scuro checks every
value. If it refuses the policy, `scuro policy check -json` supplies the
reasons. The page sends references for a policy and a project, never a path.

Scuro reports which images declare an SSH server (`needs_login`). Of the others,
Desktop knows only the built-in images `base` and `workbench`, which have none. It
offers no SSH for them, and removes the action from their machines. All other images
can have a server, so SSH stays available and the page says that it is not confirmed.

The preview does not cover some needs of an image, so the desktop adds a warning
for them: the sites that the image installs its system from, SSH from the host, and
commands from the host if the image has no SSH server. The preview also does not say if a credential is set. A recipe does not
contain its APT command, so the desktop tells the user to copy it from the
website. It never runs a command in the machine.

A removal works the same way. **Remove Machine** repeats the review and
compares the projects, storage and rules with the reviewed ones. Scuro refuses
the request if the saved definition was replaced.

The action of a project is `add`, `remove`, `connect`, `disconnect`, `accept` or
`delete`. The page sends a reference for the project and for a machine to add.
It sends the other ends of a route by name, and Go accepts only names that the
latest read lists in that project. `base` covers the project file, the policies
and the change. **ApplyProject** reviews again and compares it, and Scuro
compares it once more. `-y` is added only for `remove` and `delete`, where Scuro
asks a question that the review on screen replaces.

Never send a project change without `-base`. `create` and `rename` need no review: Scuro refuses a name that is in use, and no policy changes.

A vault or a disk has the hostname of its machine and an ID of its own. The ID
stays in Go. The desktop refuses to delete storage without a usable ID, because
`scuro vault rm -id ""` checks nothing. It also refuses storage that is
attached, busy or reported with a problem. Deletion is never offered as a
repair. A stopped machine does not stop a deletion in Scuro, so the review
names the machine and what its next start does. After any result other than exit
0, the desktop reads the list again. The same ID without a new problem means
that nothing was deleted. A missing row is reported as not confirmed. Scuro
gives one answer for storage that is absent, foreign or unreadable. Do not guess
which one it is.

An image follows the same steps. Its ID is the digest of its manifest, so a new
build with the same name is another image. Without a digest, the desktop does not
delete it. An image with a problem can be
deleted, because it holds no data of a machine. Scuro refuses an image that a
saved machine of any user has. It does not check vaults and disks, so the review
names them. If Scuro cannot read one, the review says that it can need the image.

**Delete Unusable Images** uses these two bindings for each image and adds no
other. `scuro image prune` also deletes an image that was not on screen. Go keeps
one review at a time, so the page reviews an image again and deletes it only if
the token is still the one on screen. Every deletion is a change of its own.

Each change ends in one of these states:

| Status | Meaning |
| --- | --- |
| `done` | Scuro confirmed the request. |
| `partial` | Some steps completed. The message names what remains. |
| `rejected` | Nothing changed. |
| `changed` | Nothing was sent. The preview or the review is out of date. |
| `unknown` | The result is not confirmed. The desktop read the list again and shows what it found. |

One change runs at a time. The desktop waits five minutes for the result. It
does not stop the command after that or when the window closes, because this
could leave the change half done. It ends a command that runs for an hour. It
never repeats a change.

## Copies

`PickCopyFiles`, `PickCopyFolder` and `PickCopyPlace` open the system dialog from
Go. The page gets the names, the number of files, their size and a reference.
The paths that a copy uses stay in Go. For the same reason, the window takes no
dropped files: Wails gives their paths to the page first, so the page could then
name any file on this PC.

Go measures the selection when the user picks it and again before the copy. If
it changed, nothing is sent and the page gets the new count. A link, a special
file, an empty folder and a complete drive are refused. On Windows, the count
includes the files that OneDrive has only online.

`WAY` is `ssh` if the machine accepts host connections on port 22 or 2222. If
not, it is `agent` if the policy allows host commands. If not, it is `ssh` if
there is one other port. `copyWay` decides this in Go, and the details of a
machine show the result. Over SSH, a path can start with `~/`, which becomes
`./`. A path with a quotation mark, a backslash, a control character, a
wildcard or one of `; | & < >` is refused, because `scp` or the shell of the
machine gives these a meaning of their own.

A copy to a machine always goes into a directory. A copy from a machine always goes
into a new folder on this PC, which is removed if it stays empty.

A copy can take hours, so it does not use the place of a change. One copy runs at
a time, next to one change. The host cannot be changed until it ends. The
command holds an open standard input. **Cancel Copy** closes it, and Scuro then
ends the copy and removes the file that it was writing over host commands. Over
SSH, that file can stay incomplete. If the command does not end within
15 seconds, the desktop stops it. When the desktop ends for any reason, the
input closes too, so no copy continues unseen.

A copy has the states of a change and two more: `failed`, when Scuro reports an
error, and `cancelled`. In both, some files can already be there. A copy is
never repeated.

## Activity

`App.svelte` sends every change through one function. It gives the request an
ID and the epoch of the selected host, shows it as the current operation and
waits for one result. A missing reply or an unknown status counts as
`unknown`. The result goes into the history before a dialog closes or a
refresh starts, so a closed form or a failed read cannot lose it.

`activity.ts` holds the history: the last 20 results, in the order of
submission. An entry has the action, the name of a machine or a project, two
times and the status. Its words come from the action and the status only. Never
add the message of an outcome, a plan, a path or a token to it. A name in an
entry is for display. Do not use it to select a machine or as an argument.

A new epoch starts when the user selects a host, when a read returns a
different distribution, user or UID, and when Desktop must ask for a host
again. It clears the history, the current operation and the open dialogs. A
result from an earlier epoch is discarded. A refresh, and a read that fails for
another reason, keep the history. Go still refuses a second change while a
command runs, also when the interface has stopped waiting for it.

## Policy files

The page never supplies a path. A policy in the list has a reference that Go
resolves against the latest report. **Check Policy File** opens the system
dialog from Go. Scuro then opens the file itself. On Windows, `wslpath` in the
selected distribution translates the path first. Do not pipe a file to
`/dev/stdin` there: WSL creates the pipe as root, so Scuro cannot open it from a
regular account. A path with a quotation mark, a backslash or a control
character is refused, because it can change on the way through `wsl.exe`.

The review shows the document that Scuro returns. A field that the desktop does
not know appears by name under **Not Explained**. Secret names stay in Go, also when a comparison lists
them. A change then names the hosts of the secret.

A comparison returns a `base` from Scuro. It covers the boot, the active
policy, the saved policy and the exact text of the new one. **Apply** compares
again, and then sends that base. Scuro refuses the request if any of them
changed. `-y` answers the question about added access, which the review on
screen replaces. Never send `-y` without `-base`: it would approve whatever is
true at that moment. If the reply has no `base`, the
desktop offers only **Apply in Terminal**, which has its own bound review.

After a reply that does not confirm the change, the desktop compares once more.
The same base proves that nothing changed. Any other result is reported as not
confirmed.

### Edits

An edit changes the JSON document that Scuro returned for the machine. The
desktop decodes it without a type, so fields and numbers that it does not know
stay as they are. The page gets the text of each rule and sends back row
numbers and new rows. It never gets the document. If the
version is not 1, or a list does not match the rows on screen, the policy is
read-only. Scuro checks all values.

Before a review, the desktop reads the policy again. If it changed since the
edit was opened, the edit ends, because it would undo the newer policy.

Scuro reads the edited policy from a file. The desktop writes it to
`scuro-desktop` in the cache folder of the account and removes it when the
command has exited. Only the account can open that folder, and a link in its
place is refused. On Windows, that is a Windows folder, and `wslpath`
translates the path. If the window closes during a change, the file can stay
behind. The next edit removes files that are older than two hours.

## Boundaries

- `main.go` embeds the compiled assets and registers the Wails bindings. Each
  binding is one fixed operation. `about.go` gives the version in `VERSION` and
  the revision that Go adds to the build.
- `internal/scuro` owns command arguments, process lifetime, response limits
  and JSON decoding. Linux uses `scuro` on the PATH. Windows uses the system
  copy of `wsl.exe` with `--exec scuro`. No shell interprets the arguments. SSH gives
  its command to the shell of the account, so `shellCommand` quotes each argument. It uses only
  rules that `sh`, `zsh`, `fish` and `tcsh` share, and a test runs the shells that are installed.
  The files for Linux and a Mac end in `_unix.go`. On a Mac, Desktop reaches only other
  Linux hosts over SSH. No release has an application for a Mac yet, but the CI builds and
  checks [one](release.md#a-mac).
- A read has 12 seconds. WSL startup and a preview have 40 seconds. Each command
  has 4 MiB of stdout and 16 KiB of stderr. Discard oversized replies. Use exit status and JSON for decisions. Show diagnostic
  text only as text. Keep raw responses out of logs and preferences.
- `frontend/src` holds the Svelte views and TypeScript contract. Each screen
  uses a Scuro.io accent pair and its own background. The background is not a
  picture: `Backdrop.svelte` has the soft lights and dark areas of each screen,
  and CSS gradients draw them. The light theme inverts their lightness and keeps
  their hue. Keep status colors independent of the screen. Text on the background
  needs a contrast of 4.5:1 on every screen. The build bundles
  Archivo, JetBrains Mono and all licenses in `licenses.md`. It fetches no remote
  assets at runtime.
- On Windows, Wails provides the frameless window, drag regions and edge
  resizing. The header buttons use the Wails window API. They work independently
  of the CLI. Linux uses the window manager's title bar and controls. The page
  draws the window frame. At a fractional display scale the webview rounds the
  page up to whole CSS pixels, so its right and bottom edges can be cut off by
  up to one pixel. The frame is two pixels wide for this reason.
- Interactive commands run in a terminal outside the webview. Only a shell and a login in a
  machine can also run in Live View, because Scuro reads their output first. Linux uses a
  fixed list of terminals and passes separate arguments. Windows starts
  `wsl.exe` in a new console. Keep the existing MCP permissions independent of
  desktop operations.

## Adding a command

Document the command, support range, success, partial success and failure
shapes. Add fixtures before a new binding. Give each binding a specific
operation and validate all operands in Go. Never expose a general process
runner. When no public structured result exists, keep the workflow in the
terminal until the desktop can represent the result accurately.
