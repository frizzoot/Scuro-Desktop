# Scuro Desktop

Scuro Desktop is the graphical application for [Scuro](https://github.com/frizzoot/Scuro), which
runs programs in small virtual machines (VMs) with their own access rules. Desktop creates and
manages these machines in a window, without the command line.

![The Home screen with seven machines, three projects and the counts of the host](docs/images/home.webp)

**This is a preview.** It runs on Linux and on Windows 11 with WSL2. The Windows version is
experimental, and its programs are not code-signed yet. The [platform
checks](docs/platform-checks.md) list what was tested and what has not been tested yet.

## What it does

- **Machine creation.** A new Debian machine needs only a label. A review lists what Scuro will
  create. Desktop then starts the machine and opens a terminal as soon as SSH responds.
- **Access rules.** Desktop lists the sites, routes and ports that each machine can use, and the
  reason for each blocked connection. Every change to the rules is reviewed before it is applied.
- **Projects.** A project groups machines and connects them to each other. Desktop checks that the
  policies of the machines still allow what the project needs.
- **File copies** to and from a running machine.
- **Storage management.** Vaults, disks and images can be inspected and deleted, and sealed vaults
  can be backed up.
- **Image builds.** A review lists the packages, the Debian archives and the kernel of an image.
  The build then runs in a terminal window.
- **Upgrades.** After an upgrade of Scuro, Desktop lists the kernels, images and machines that
  still use old versions, and opens the upgrade in a terminal.
- **Remote hosts.** Desktop can manage other Linux computers that run Scuro, over SSH.
- **Search** for machines, projects, routes, screens and actions with Ctrl+K.

Desktop uses only the public `scuro` commands and does not run a service. It connects to the
network only to manage remote hosts, with the SSH client of the operating system. Scuro and its
terminal dashboard do not depend on Desktop.

## Install

Scuro must already be installed for the same user account, because Desktop does not install Scuro
or WSL. A GPU is not required. On a Linux host, a machine can use an NVIDIA GPU of the Turing
generation (GTX 16, RTX 20) or newer. Other GPUs are not supported.

| System | Download |
| --- | --- |
| Windows 11 x64 with WSL2 | ZIP file |
| Debian 12 or later, Ubuntu 22.04 or later | `.deb` |
| Fedora | `.rpm` |
| Arch | `.pkg.tar.zst` |
| Other distributions with glibc 2.34, GTK 3 and WebKitGTK 4.1 | `.tar.gz` |

Download the file from the [releases](https://github.com/frizzoot/Scuro-Desktop/releases) and
follow the [install guide](docs/install.md). It also describes the checksums, updates, the removal
and the settings. Desktop can also be [built from source](#build-from-source).

## Documentation

- [Install, update and remove](docs/install.md)
- [User guide](docs/guide.md)
- [Changes](CHANGELOG.md)
- [Platform checks and known problems](docs/platform-checks.md)
- [Architecture and the Scuro commands that Desktop uses](docs/architecture.md)
- [Roadmap, and functions that are not planned](docs/roadmap.md)
- [Security policy](SECURITY.md)
- [Contributing](CONTRIBUTING.md)

## Build from source

The build requires Linux with Go 1.27.5, Node.js 24, npm, Make, a C compiler and pkg-config. On
Debian or Ubuntu, this command installs the other build dependencies:

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

Run these commands in the root directory of the repository:

```sh
make setup
make build
./bin/scuro-desktop
```

`make windows` builds `bin/scuro-desktop.exe` on the same system. Copy it to Windows to start it
there. Building and testing Desktop does not require Scuro, KVM or a running machine.

## License

Scuro Desktop is available under the [Apache License 2.0](LICENSE). Each release contains the
licenses of third-party code and fonts in `THIRD-PARTY-NOTICES.txt`.
