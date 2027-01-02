# Security policy

Scuro Desktop is a preview. Security fixes are made on `main` and included in the next release.
Earlier previews do not receive fixes.

## Report a vulnerability

Use [private vulnerability
reporting](https://github.com/frizzoot/Scuro-Desktop/security/advisories/new). If the form is not
available, ask @frizzoot for a private channel before you send details. Do not include sensitive
information in public issues. If the same problem exists with the `scuro` command in a terminal,
[report it to Scuro](https://github.com/frizzoot/Scuro/security/advisories/new) instead.

Include the version and the revision from **Settings**, the version of Scuro, the operating
system, the expected result and the actual result. Remove hostnames, paths, keys, policy contents
and data of the VMs from all examples.

## Security properties and limits

Run Desktop as a regular user, with an installation of Scuro that you trust. Desktop runs the
`scuro` command that it finds in the `PATH` of the desktop session on Linux, or of the selected
WSL distribution and Linux account on Windows. It can read and change everything that this account
can manage in Scuro, with the commands that are listed in the
[architecture](docs/architecture.md).

Desktop reads the inventory from `scuro report`. Before the data reaches the window, Desktop
removes the list of secrets, the paths and hashes of policies, and the build fingerprints. A
preview or a review of a policy shows which sites a VM can send credentials to, but not the names
of the credentials. A review also shows the path of the opened policy file. A comparison displays
the text of Scuro, which includes the name of a secret if the policy adds or removes it. While
Scuro reads an edited policy, the policy is saved in a file in the cache directory of the account.
Messages of the host checks and of the policy validation can still contain paths. A file copy
reads only the files that were selected in the file dialog, and saves files from a machine in a
new folder. These files are untrusted.

The programs of this preview are not code-signed. [Check the
download](docs/install.md#check-the-download) before the first start.

Desktop does not accept connections over the network. To manage a [remote
host](docs/guide.md#remote-hosts), it runs the SSH client of the operating
system. It connects only to a host whose key was compared and confirmed by the user, and logs in
only with an SSH key. It never reads the private key and never asks for a password. Anyone who can
use the local account and this key can also manage the remote host. A remote host can send false
data, like an installation of Scuro on the local computer, but it cannot choose where a file is
saved. The list of hosts contains addresses and account names, but no secrets. Desktop loads only
the files that are included in the program, displays diagnostics as plain text and keeps results
in memory. **Activity** keeps the action, hostname, times and status of the last 20 changes until
the window closes. It does not include messages from Scuro, policy text, paths or tokens. Desktop
saves the selected host with its Linux user and UID. Check the visible machine names and host
details before you share a screenshot.
