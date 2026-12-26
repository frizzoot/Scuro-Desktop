# Security policy

Scuro Desktop is a preview. Security fixes go to `main` and into the next
release. Earlier previews get no fixes.

## Report a vulnerability

Use [private vulnerability reporting](https://github.com/frizzoot/Scuro-Desktop/security/advisories/new).
If the form is unavailable, ask @frizzoot for a private channel before you send
details. Keep sensitive information out of public issues. If the `scuro` command
has the same problem in a terminal, [report it to
Scuro](https://github.com/frizzoot/Scuro/security/advisories/new).

Include the version and revision from **Settings**, the Scuro version, platform, expected result and
observed result. Remove hostnames, paths, keys, policy contents and workload
data from any example.

## Operating limits

Run the application as a regular user. Use a trusted Scuro installation. On
Linux, check the PATH of the desktop session. On Windows, check the selected WSL
distribution, Linux account and PATH. The application can read and change what
that account can manage, through the commands listed in the
[architecture](docs/architecture.md).

The full inventory includes metadata from `scuro report`. The Go adapter
omits the secret list, policy paths, policy hashes and build fingerprints from
its reply. A preview or a policy review shows where a VM can send credentials,
not their names. A policy review shows the path of the open file.
A comparison uses the words of Scuro. If a policy adds or removes a secret,
they include its name. An edited policy is in a file in the cache folder of the
account while a Scuro command reads it.
Host diagnostics and policy validation messages can still contain paths.
A copy reads only what you choose in the system dialog, and saves files from a
machine in a new folder. Treat those files as untrusted.

The programs of a preview have no signature. [Check the
download](docs/install.md#check-the-download) before you start one.

The app has no remote management endpoint. It loads bundled assets, renders
diagnostics as text and keeps the results in memory. **Activity** keeps the
action, hostname, times and status of the last 20 changes until the window
closes. It leaves out messages from Scuro, policy text, paths and tokens. On Windows, it saves the
selected distribution, Linux user and UID. Review the visible machine
names and host details before you share a screenshot.
