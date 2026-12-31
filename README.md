# Scuro Desktop

Scuro Desktop is the desktop application for
[Scuro](https://github.com/frizzoot/Scuro), which runs work in small virtual
machines with their own access rules. Create a machine, open its terminal and
see what it can reach, without a list of commands to remember.

![The Home screen with seven machines, three projects and the counts of the host](docs/images/home.webp)

**This is a preview.** It runs on Linux and on Windows 11 with WSL2. Windows is
experimental. The programs are not signed yet. The
[platform checks](docs/platform-checks.md) list what was tested and what is open.

## What it does

- **Create and return.** A label is enough for a new Debian machine. Review what
  Scuro will create, start it, and open a terminal when SSH responds.
- **Show access.** See the sites, routes and ports of each machine, and why a
  connection is blocked. Every change shows its result before you apply it.
- **Group machines into projects.** Connect two members, and check that their
  policies still allow what the project needs.
- **Copy files** to and from a running machine.
- **Manage storage.** Inspect vaults, disks and images, back up a sealed vault,
  and delete storage after a review.
- **Build images.** Review the packages, archives and kernel of an image, then
  build it in a terminal.
- **Show what is outdated.** After an upgrade of Scuro, see which kernels, images
  and machines still use old versions, and open the upgrade in a terminal.
- **Find anything** with Ctrl+K.

Desktop uses only the public `scuro` commands. It has no service and makes no
network connections of its own. Scuro and its terminal dashboard work the same
with or without it.

## Install

You need an installed Scuro that your account can use. Desktop does not install
Scuro or WSL. You do not need a GPU. On a Linux host, Scuro can give a machine an
NVIDIA GPU of the Turing generation (GTX 16, RTX 20) or newer. It does not
support other GPUs.

| System | Download |
| --- | --- |
| Windows 11 x64 with WSL2 | ZIP file |
| Debian 12 or later, Ubuntu 22.04 or later | `.deb` |
| Fedora | `.rpm` |
| Arch | `.pkg.tar.zst` |
| Another Linux with glibc 2.34, GTK 3 and WebKitGTK 4.1 | `.tar.gz` |

Take the file from the [releases](https://github.com/frizzoot/Scuro-Desktop/releases)
and follow the [install guide](docs/install.md). It also covers the checksums,
updates, removal and settings. You can also [build it from
source](#build-from-source).

## Documentation

- [Install, update and remove](docs/install.md)
- [User guide](docs/guide.md)
- [Changes](CHANGELOG.md)
- [Platform checks and known problems](docs/platform-checks.md)
- [Architecture and command contracts](docs/architecture.md)
- [What comes next, and what is left out](docs/roadmap.md)
- [Security policy](SECURITY.md)
- [Contributing](CONTRIBUTING.md)

## Build from source

Use Linux with Go 1.27.5, Node.js 24, npm, Make, a C compiler and pkg-config. On
Debian or Ubuntu, install the build dependencies with

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

From the repository root, run

```sh
make setup
make build
./bin/scuro-desktop
```

`make windows` builds `bin/scuro-desktop.exe` on the same system. Copy it to
Windows and start it there. You can build and test without Scuro, KVM or a
running machine.

## License

Scuro Desktop has the [Apache License 2.0](LICENSE). Each release has the
licenses of the code and fonts of others in `THIRD-PARTY-NOTICES.txt`.
