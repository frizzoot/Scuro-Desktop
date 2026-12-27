# Install, update and remove

Desktop is a separate program beside Scuro. Installing, updating or removing it
does not change Scuro, your machines, vaults, disks, policies or projects.

## What you need

| | Linux | Windows |
| --- | --- | --- |
| System | x86-64 with glibc 2.34 or later, GTK 3 and WebKitGTK 4.1 | Windows 11 x64 with the WebView2 Runtime, which Windows 11 includes |
| Scuro | Installed on this computer | Installed in a WSL2 distribution |
| GPU | Not necessary. For a machine with a GPU, an NVIDIA GPU of the Turing generation (GTX 16, RTX 20) or newer | Not necessary. Scuro cannot use a GPU in WSL2 |
| Account | A regular account that can run `scuro doctor` without sudo | The default Linux user of the distribution can run `scuro doctor` without sudo |

There is no Desktop for ARM computers. Use the terminal dashboard of Scuro there.

Install Scuro first. Its [getting started
guide](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md) has
the steps, also for [Windows with
WSL2](https://github.com/frizzoot/Scuro/blob/main/docs/getting-started.md#windows-with-wsl2).
Desktop needs the version of Scuro that the [changelog](../CHANGELOG.md) names.

## Check the download

Download the file for your system and `SHA256SUMS` from the same
[release](https://github.com/frizzoot/Scuro-Desktop/releases) into one folder.

On Linux, run

```sh
sha256sum -c --ignore-missing SHA256SUMS
```

On Windows, open PowerShell in that folder and run

```powershell
Get-FileHash .\scuro-desktop-*.zip
```

The result must be the same as the line for that file in `SHA256SUMS`. A different
result means that the download is damaged or is not the released file. Do not use
it.

The checksums show that the file is the one in the release. If the release has
`SHA256SUMS.sshsig`, the maintainer also signed the list with the SSH key that
signs the tags. Save the public key from
[scuro.io](https://scuro.io/#guides-key) as `scuro-tag-signing.pub`, compare its
fingerprint with the one on that page and run

```sh
printf 'frizzoot %s\n' "$(cat scuro-tag-signing.pub)" > allowed-signers
ssh-keygen -Y verify -f allowed-signers -I frizzoot -n scuro-desktop-release \
  -s SHA256SUMS.sshsig < SHA256SUMS
```

## Windows

The program itself is not signed yet. Windows can show **Windows protected your
PC** at the first start. If the checksum was correct, select **More info** and
**Run anyway**.

1. Right-click the ZIP file, select **Extract All** and choose a folder of your
   account, such as Documents. Do not start the program from inside the ZIP file.
2. Open `scuro-desktop.exe`. Do not run it as administrator.
3. If the header names the wrong distribution, select it and choose another one.

If the WebView2 Runtime is missing, the program offers to download it from
Microsoft.

**Update.** Close Desktop, extract the new ZIP file and delete the old folder. The
settings stay. To go back, use the old folder again.

**Remove.** Close Desktop and delete the folder. To remove the settings too, see
[Settings](#settings).

## Linux

Replace `VERSION` with the version in the name of the file.

| System | Install or update | Remove |
| --- | --- | --- |
| Debian, Ubuntu | `sudo apt install ./scuro-desktop-VERSION-linux-x86_64.deb` | `sudo apt remove scuro-desktop` |
| Fedora | `sudo dnf install ./scuro-desktop-VERSION-linux-x86_64.rpm` | `sudo dnf remove scuro-desktop` |
| Arch | `sudo pacman -U ./scuro-desktop-VERSION-linux-x86_64.pkg.tar.zst` | `sudo pacman -R scuro-desktop` |

The package manager installs GTK and WebKitGTK if they are missing. **Scuro
Desktop** is then in the application menu. Close Desktop before an update. To go
back to an earlier version, add `--allow-downgrades` for `apt`, or use
`dnf downgrade` with the earlier file.

For another distribution, extract the `.tar.gz` file and start
`./scuro-desktop` in its folder. Delete the folder to remove it.

## Settings

Desktop keeps no copy of your machines, policies or activity. These settings
stay after an update and after a removal:

| Setting | Linux | Windows | How to reset it |
| --- | --- | --- | --- |
| Theme, layout and other display settings | `~/.local/share/scuro-desktop` | `%AppData%\scuro-desktop.exe` | **Settings**, then **Reset Display Settings** |
| Chosen WSL distribution and account | None | `%AppData%\scuro-desktop\host.json` | Select the host in the header, then **Use WSL Default** |
| Size and position of the window | `~/.config/scuro-desktop/window.json` | `%AppData%\scuro-desktop\window.json` | Close Desktop and delete the file |

Each one is independent of the others. A file that is damaged has no effect, and
Desktop uses its defaults. On Linux, there is also a cache in
`~/.cache/scuro-desktop`. On Windows, a policy that you edit is in
`%LocalAppData%\scuro-desktop` while Scuro reads it.

To remove all settings, remove Desktop and then delete these folders.

## If something does not work

| What you see | What to do |
| --- | --- |
| **Scuro is unavailable** | Run `scuro version` in a terminal. On Linux, an application from the menu can have another `PATH` than your terminal. Start `scuro-desktop` in a terminal to compare. |
| The account cannot use Scuro | An administrator runs `sudo scuro user add NAME`. |
| An empty window on Linux with the NVIDIA driver | Start Desktop with `WEBKIT_DISABLE_DMABUF_RENDERER=1 scuro-desktop`. The background then has no blur. |
| **Open Terminal** shows a command instead of a terminal | No known terminal is installed. Install one, or run the command yourself. |
| A message says that Scuro must be updated | That action needs a later Scuro. The other actions work. |

**Settings** shows the version and the revision under **About**. In a terminal,
`scuro-desktop -version` prints both. Give them when you [report a
problem](https://github.com/frizzoot/Scuro-Desktop/issues).
