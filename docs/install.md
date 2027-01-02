# Install, update and remove

Desktop is installed separately from Scuro. Installing, updating or removing Desktop does not
change Scuro, its machines, vaults, disks, policies or projects.

## Requirements

| | Linux | Windows |
| --- | --- | --- |
| System | x86-64 with glibc 2.34 or later, GTK 3 and WebKitGTK 4.1 | Windows 11 x64 with the WebView2 Runtime, which Windows 11 includes |
| Scuro | Installed on this computer | Installed in a WSL2 distribution |
| GPU | Not required. A machine with GPU passthrough needs an NVIDIA GPU of the Turing generation (GTX 16, RTX 20) or newer | Not required. Scuro cannot use a GPU in WSL2 |
| Account | A regular user account that can run `scuro doctor` without sudo | The default Linux user of the distribution, who can run `scuro doctor` without sudo |

Desktop is not available for ARM computers. The terminal dashboard of Scuro can be used there
instead.

Install Scuro first. Its [getting started
guide](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md) describes the
installation, also for [Windows with
WSL2](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md#windows-with-wsl2). The
[changelog](../CHANGELOG.md) names the version of Scuro that each version of Desktop needs.

## Check the download

Download the file for your system and the file `SHA256SUMS` from the same
[release](https://github.com/frizzoot/Scuro-Desktop/releases) into one folder.

On Linux, run this command in that directory:

```sh
sha256sum -c --ignore-missing SHA256SUMS
```

On Windows, open PowerShell in that folder and run this command:

```powershell
Get-FileHash .\scuro-desktop-*.zip
```

The result must match the line for that file in `SHA256SUMS`. If it does not match, the download
is damaged or is not the released file. Do not use it.

The checksums prove only that the file matches the one in the release. If the release contains
`SHA256SUMS.sshsig`, the list of checksums is also signed with the SSH key that signs the release
tags. To verify this signature, save the public key from [scuro.io](https://scuro.io/#guides-key)
as `scuro-tag-signing.pub`, compare its fingerprint with the one on that page, and run these
commands:

```sh
printf 'frizzoot %s\n' "$(cat scuro-tag-signing.pub)" > allowed-signers
ssh-keygen -Y verify -f allowed-signers -I frizzoot -n scuro-desktop-release \
  -s SHA256SUMS.sshsig < SHA256SUMS
```

## Windows

The program is not code-signed yet, so Windows may display **Windows protected your PC** at the
first start. If the checksum was correct, select **More info** and **Run anyway**.

1. Right-click the ZIP file, select **Extract All** and choose a folder of your account, such as
   Documents. Do not start the program from inside the ZIP file.
2. Open `scuro-desktop.exe`. Do not run it as administrator.
3. If the header shows the wrong distribution, select it and choose another one.

If the WebView2 Runtime is missing, the program offers to download it from
Microsoft.

**Update.** Close Desktop, extract the new ZIP file and delete the old folder. The settings are
kept. To return to the previous version, use the old folder again.

**Remove.** Close Desktop and delete the folder. To delete the settings as well, follow the steps
under [Settings](#settings).

## Linux

Replace `VERSION` with the version in the file name.

| System | Install or update | Remove |
| --- | --- | --- |
| Debian, Ubuntu | `sudo apt install ./scuro-desktop-VERSION-linux-x86_64.deb` | `sudo apt remove scuro-desktop` |
| Fedora | `sudo dnf install ./scuro-desktop-VERSION-linux-x86_64.rpm` | `sudo dnf remove scuro-desktop` |
| Arch | `sudo pacman -U ./scuro-desktop-VERSION-linux-x86_64.pkg.tar.zst` | `sudo pacman -R scuro-desktop` |

The package manager also installs GTK and WebKitGTK if they are missing. **Scuro Desktop** is then
available in the application menu. Close Desktop before an update. To return to an earlier
version, add `--allow-downgrades` to the `apt` command, or use `dnf downgrade` with the earlier
file.

For another distribution, extract the `.tar.gz` file and start `./scuro-desktop` in the extracted
directory. To remove Desktop, delete this directory.

## Settings

Desktop does not save a copy of the machines, policies or activity. The following settings are
kept after an update and after a removal:

| Setting | Linux | Windows | How to reset it |
| --- | --- | --- | --- |
| Theme, layout and other display settings | `~/.local/share/scuro-desktop` | `%AppData%\scuro-desktop.exe` | **Settings**, then **Reset Display Settings** |
| Selected host and account | `~/.config/scuro-desktop/host.json` | `%AppData%\scuro-desktop\host.json` | Select the host in the header, then **This Computer** or **Use WSL Default** |
| Remote hosts, with their public keys | `~/.config/scuro-desktop/hosts.json` and the directory `ssh` next to it | `%AppData%\scuro-desktop\hosts.json` and the folder `ssh` next to it | Select the host in the header, then **Remove** |
| Size and position of the window | `~/.config/scuro-desktop/window.json` | `%AppData%\scuro-desktop\window.json` | Close Desktop and delete the file |

If one of these files is damaged, Desktop ignores it and uses the default settings. The other
settings are not affected. On Linux, Desktop also has a cache in `~/.cache/scuro-desktop`. On
Windows, Desktop saves a policy temporarily in `%LocalAppData%\scuro-desktop` when it is edited,
so that Scuro can read it.

To delete all settings, remove Desktop and then delete these files and directories.

## Troubleshooting

| Problem | Solution |
| --- | --- |
| **Scuro is unavailable** | Run `scuro version` in a terminal. On Linux, a program that is started from the application menu can have a different `PATH` than a terminal. Start `scuro-desktop` in a terminal to check this. |
| The account cannot use Scuro | Run `sudo scuro user add NAME` on the host. This requires root access. |
| An empty window on Linux with the NVIDIA driver | Start Desktop with `WEBKIT_DISABLE_DMABUF_RENDERER=1 scuro-desktop`. The background then has no blur. |
| **Open Terminal** shows a command instead of a terminal | Desktop found no supported terminal. Install one, or run the command in your own terminal. |
| A message states that Scuro must be updated | This action requires a later version of Scuro. All other actions still work. |

**Settings** shows the version and the revision under **About**. In a terminal,
`scuro-desktop -version` prints both. Include them when you [report a
problem](https://github.com/frizzoot/Scuro-Desktop/issues).
