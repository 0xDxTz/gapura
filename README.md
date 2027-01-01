<div align="center">

<img src="docs/images/logo.svg" width="72" alt="">

# Gapura

**Game servers for your friends, on the computer you already have.**

[![Release](https://img.shields.io/github/v/release/0xDxTz/gapura?color=dcb25a)](https://github.com/0xDxTz/gapura/releases)
[![CI](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml)
![Linux, Windows, macOS](https://img.shields.io/badge/runs%20on-Linux%20%7C%20Windows%20%7C%20macOS-2f6f4f)
[![MIT licence](https://img.shields.io/badge/licence-MIT-2f6f4f)](LICENSE)

[Website](https://gapura.dxtz.dev) · [Live demo](https://gapura.dxtz.dev/demo/) · [Documentation](#documentation) · [Bahasa Indonesia](README.id.md)

</div>

Gapura is a panel for game servers. Install one from your browser, and see when it is up. *Invite friends* shows how to join from the same Wi-Fi or from
somewhere else, and what may still need checking. Friends can also help to run the server, with exactly the permissions you give them.

![The server list of Gapura](docs/images/home-dark.png)

> [!NOTE]
> Gapura is in alpha. Use it for servers you can afford to lose, and keep your own backups.
> [Project status](docs/status.md) lists what has been tested and what has not.

## Features

- **Light.** One program with panel, web interface and database in it. No Docker, no database server. Panel and node of v0.1.0 took [30 MB of memory](docs/benchmarks.md) while idle, with no game running; games need their own on top.
- **Runs as a normal user.** On Linux the installer locks each game into its own sandbox, more strongly when installed as root. The [Docker image](docs/install.md#docker-nas-unraid-casaos-and-mac) does not isolate games from each other.
- **Invite friends.** Gapura writes the invitation and can ask your router to open the port. It tells how to join, but gives no permission by itself: a new Minecraft server lets in everybody who
  has the address, unless *Only invited players* is on.
- **A relay of your own**, for homes that cannot be reached from the internet. You run [`gapura relay`](docs/relay.md) yourself on a rented machine with a public address, which may cost money. Not for
  Minecraft: Bedrock Edition.
- **Daily tools.** Live console, file manager with editor, SFTP, schedules, backups on disk or in S3 storage, MySQL and MariaDB databases.
- **Plugins and mods** for Minecraft, found, installed and updated from Modrinth and Hangar.
- **Sleeping servers.** If sleeping is turned on, a Minecraft: Java Edition server stops when nobody plays. The first player wakes it, and may have to try again.
- **Several machines.** Connect computers as nodes. They call the panel, so they need no domain and no open port.
- **Updates without interruption.** Games keep running while the panel restarts or updates. With the Docker image they stop and start again.
- **Made for sharing.** Members with single permissions, quotas, two-factor sign-in, API keys, activity log, public status pages, webhooks.

Moving from Pterodactyl or Pelican? [Import](docs/install.md#coming-from-pterodactyl-or-pelican) users, servers, files and most eggs.

## Installation

Each command downloads the [latest release](https://github.com/0xDxTz/gapura/releases/latest), verifies its checksum and starts the panel.

### Windows 10 and 11

Open **PowerShell**, not as administrator, and run:

```powershell
irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1 | iex
```

The panel opens in your browser. Later you find *Gapura* in the start menu. [Details and options](docs/install.md#windows)

### macOS

Open **Terminal** and run, without `sudo`:

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh
```

[Details and options](docs/install.md#macos)

### Linux

```sh
# for your user; needs the package bubblewrap
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh

# or for the whole system, with stronger isolation
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sudo sh
```

For x86-64 and arm64, with systemd. On Ubuntu 23.10 and newer, bubblewrap also needs [a profile](docs/install.md#normal-user-or-root).
[Details and options](docs/install.md#one-machine)

### Docker

An optional image for NAS systems and machines without systemd. [How to use it, and what it costs in isolation](docs/install.md#docker-nas-unraid-casaos-and-mac)

### After installing

1. Open the address the installer shows, `http://localhost:8420` on your own computer, and enter the setup code.
2. Create your account.
3. Choose *Create server*, pick a game, and send your friends the text under *Invite friends*.

Somebody does not get in? [My friends cannot join](docs/friends-cannot-join.md) goes through it step by step.

## What runs where

Linux on x86-64 has the widest choice. On ARM64 it differs per game. Windows runs Minecraft, Java and Bedrock Edition; macOS only Java Edition.

| | Linux | Windows | macOS |
|---|---|---|---|
| Minecraft: Java Edition, with Paper, Fabric, Forge and others | yes | yes | yes |
| Minecraft: Bedrock Edition | x86-64 | yes | no |
| Valheim, Terraria, Palworld, Factorio, Rust and [more](templates) | yes, most on x86-64 only | no | no |
| Your own program, with the template *Custom command* | yes | yes | yes |
| Each game in a sandbox of its own | yes, except in Docker | **no** | **no** |
| Memory limit for each server | yes | yes | no |

Not every game is tested equally far. In Minecraft, Terraria and Luanti our test clients were in the world; most others only answered, and some nobody has tried.
[How far each one got](docs/status.md#games)

On Windows and macOS, games run with your own rights. Install plugins only from sources you trust, and give access only to people you trust.

## How it works

```mermaid
flowchart LR
  A["Browser or SFTP client"] --> P["Panel"]
  P --- L["Built-in node"] --> G["Games on this computer"]
  P <-- "the node calls the panel" --> N["Node elsewhere"] --> H["Games on that computer"]
```

Players connect to the games directly. `gapura serve` runs the panel with a node built in, which is all you need on one computer. With `gapura serve --no-local-node` and
`gapura node` the two run on different machines. [Architecture](docs/architecture.md)

## Alternatives

If you need years of proven use, look at [MCSManager](https://mcsmanager.com), [Crafty Controller](https://craftycontrol.com) or
[PufferPanel](https://pufferpanel.com). For a hosting business with many customers, [Pterodactyl](https://pterodactyl.io),
[Pelican](https://pelican.dev) and [Calagopus](https://calagopus.com) are the better fit. The [comparison](docs/comparison.md) shows where each of them is ahead.

## Documentation

| | |
|---|---|
| [Install and operate](docs/install.md) | every system, nodes, HTTPS, upgrades, backups, troubleshooting |
| [My friends cannot join](docs/friends-cannot-join.md) | what to check, in order |
| [Relay](docs/relay.md) | let friends in when your connection cannot be reached, over a machine you rent |
| [Game templates](docs/templates.md) | add a game with one YAML file |
| [Architecture](docs/architecture.md) | how the parts fit, security model, HTTP API |
| [Events](docs/events.md) | webhooks and activity log |
| [Status](docs/status.md) · [Roadmap](docs/roadmap.md) · [Changelog](CHANGELOG.md) | what is tested, planned and new |

Something does not work? *Report a problem* in the panel, or `gapura report`, writes a text without private data for [an issue](https://github.com/0xDxTz/gapura/issues/new/choose).

## Contributing

Contributions of every size are welcome, many of them without writing code: try a game template, translate the interface, or report how the
installation went on your system. Start with the [good first issues](https://github.com/0xDxTz/gapura/labels/good%20first%20issue) and
[CONTRIBUTING.md](CONTRIBUTING.md).

<details>
<summary>Build from source</summary>

You need [Go](https://go.dev/dl/) 1.26.12 and [Node.js](https://nodejs.org) 22, or newer.

```sh
git clone https://github.com/0xDxTz/gapura && cd gapura
make build
./bin/gapura serve
```

`make dev` starts a panel that reloads while you edit. `Ctrl+C` ends the panel but not the games; stop those in the panel first.

</details>

Report security problems [privately](SECURITY.md), please, not in an issue.

Most of the code was written with AI agents, under the direction of one person. The tests, the benchmark and the list of what is untested are
public so that anybody can check the result.

## Licence

[MIT](LICENSE). Every release lists the licences of included software in `THIRD_PARTY_NOTICES.txt`.

A *gapura* is the gate at the entrance of a Javanese or Balinese compound.
