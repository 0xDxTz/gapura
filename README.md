# Gapura

[![CI](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/0xDxTz/gapura)](https://github.com/0xDxTz/gapura/releases)
[![MIT](https://img.shields.io/badge/licence-MIT-dcb25a)](LICENSE)

**Game servers for your friends, on the computer you already have.** Choose Minecraft, Terraria, Valheim or another game, and
Gapura installs the server and keeps it running. You look after it on a web page, with console, files, backups and schedules, and
your friends can help.

It is one file and takes 30 MB of memory [at rest](docs/benchmarks.md). It needs no Docker and no root, and a Minecraft server can sleep while
nobody plays.

**Runs on** Linux with every game. New: Minecraft on [Windows](docs/install.md#windows) and [macOS](docs/install.md#macos), without isolation there.

![The server list of Gapura in the dark theme](docs/images/home-dark.png)

> **This is a first alpha.** Use it for servers you can afford to lose, and keep your own backups. What is
> missing or untested is listed under [Status](#status).

[Website](https://gapura.dxtz.dev) · [Bahasa Indonesia](README.id.md) · [Install](docs/install.md) · [Compare with others](docs/comparison.md) · [Roadmap](docs/roadmap.md)

## Try it

**In your browser, without installing anything:** the [live demo](https://gapura.dxtz.dev/demo/) is the real interface with made-up servers.

**On your own machine:** Linux with systemd, on x86-64 or arm64, and the package `bubblewrap`, which keeps games away from your files.
On Ubuntu 24.04 it also needs [a profile](docs/install.md#normal-user-or-root).

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh
```

With `sudo sh` instead of `sh` it becomes a system service, which isolates games more strongly. Open the address it prints, type in the
setup code, choose a game. `sh -s -- --dry-run` shows first what it would do.

**On a NAS, or in Docker:** there is an [optional image](docs/install.md#docker-nas-unraid-casaos-and-mac). It isolates games less, so take the installer where you can.

<details>
<summary>From source</summary>

You need [Go](https://go.dev/dl/) 1.26.12 and [Node.js](https://nodejs.org) 22, or newer.

```sh
git clone https://github.com/0xDxTz/gapura && cd gapura
make build
./bin/gapura serve
```

`Ctrl+C` ends the panel but not the games, so stop those in the panel first. Everything is stored in `~/.local/share/gapura`.

</details>

## Why it exists

A few friends want a Minecraft server. That should not begin with setting up a web server, a database and a
container engine, or with giving a daemon root on your machine. Linux already has what a game server needs:
systemd starts it and limits its memory, namespaces lock it in. Gapura puts a panel on top of that.

- **One program.** Panel, web interface, database and node are a single static binary. Updating means replacing one file.
- **Works as a normal user.** Root is an option that gives stronger isolation, not a requirement.
- **Nodes behind a home router.** A node dials out to the panel. It needs no domain, certificate or open port for that.
- **A way in for friends.** *Invite friends* writes the message to send, and can ask your router to open the port of the game. Behind carrier-grade NAT, a small [relay](docs/relay.md) you run passes players on. New: tried with one real router (MikroTik, UPnP) and a simulated one.
- **Restarts do not reach the players.** Games keep running while the panel or a node restarts or updates.
- **Honest about safety.** Each node reports how well it can isolate games, and what is missing if it cannot.
- **Your eggs still work, mostly.** Pterodactyl and Pelican eggs can be imported; the panel lists what it could not convert.

![Console of a running server](docs/images/console-dark.png)

| Plugins from Modrinth and Hangar | The public page of a server |
|---|---|
| ![Installed plugins with updates and switches](docs/images/plugins-dark.png) | ![Status page with emblem, players and address](docs/images/status-dark.png) |

## How it works

```
 browser ──────────▶ ┌─────────┐ ◀── dials out ── node at home ──▶ game, game
                     │  panel  │
 SFTP client ──────▶ └────┬────┘ ◀── dials out ── node in a datacenter ──▶ game
                          │
                     built-in node ──▶ game, game
```

`gapura serve` is the panel with a node built in, all on one machine. The two can also run apart: `gapura serve --no-local-node` is only the panel, and
`gapura node` turns another machine into a node. Every game runs
in its own systemd unit and sandbox, next to a small helper process that holds its console, so nothing above it has
to stay alive. Players connect to the games directly. More in [docs/architecture.md](docs/architecture.md).

## Status

What works today:

- **Servers.** Install and run them, live console, file manager with editor, SFTP with password or SSH key, schedules, and moving a
  server to another node. Minecraft: Java Edition servers can sleep while nobody plays and wake up when somebody joins; that first
  player is asked to come back in a moment.
- **Plugins and mods** for Minecraft: find, install and update them from Modrinth and Hangar.
- **Backups** on the node or in S3-compatible storage.
- **Databases** for servers, on a MySQL or MariaDB server that you provide.
- **People.** Members with single permissions, quotas so users can create their own servers, two-factor sign-in, API keys, activity log.
- **Telling others.** A public status page and a badge per server, webhooks, messages to Discord and Telegram.
- **Moving in.** Import users, servers and files from a running Pterodactyl or Pelican panel.

The interface comes in English and Indonesian, light and dark.

Not there: extensions for the panel, sign-in with passkeys or OAuth, and a network of its own for each game.
Gapura needs Linux on x86-64 or arm64 for now.

All of it is new, and has been tried only this far:

| | Tried with | Not yet |
|---|---|---|
| Root mode | an automatic test on Ubuntu 24.04 and 26.04: isolation, limits, upgrade while a game runs | other distributions, months of use |
| Without root | by hand on Ubuntu 24.04, with the profile for bubblewrap that [Ubuntu needs](docs/install.md) | other distributions |
| Docker image | x86-64 on Ubuntu 24.04, with Luanti and Minecraft (Paper) | arm64, NAS systems, a Mac, games from Steam |
| arm64 | a node on a rented Ubuntu 24.04 server, without root, with Minecraft (Paper) and Luanti | isolation of games and root mode there |
| Games | real installations; the panel marks each template that passed, by now most of them | the unmarked ones, which follow the vendor's instructions and may need a fix |
| Backups in S3 | MinIO | AWS, Cloudflare R2, Backblaze |
| Databases | MariaDB 10.11 and 11.8, MySQL 8.0 and 8.4 | |
| Moving a server | two nodes on one machine, interrupted at every step; a laptop and a rented server, x86-64 and arm64, over an unreliable line. An interrupted move starts again from the beginning | servers of many gigabytes over such a line |
| Import | Pterodactyl 1.15.3 and 2.0.0, Pelican 1.0.1, with a stand-in for their node software | a complete installation that has been in use |
| Sleeping servers | Minecraft: Java Edition | behind a proxy such as Velocity |
| Telegram | an imitation of its interface | the real service |

**Nobody has audited the code.** The [security model](docs/architecture.md#security-model) says what we aim for.

If you need something proven, or your computer runs Windows, look at [MCSManager](https://mcsmanager.com) and
[Crafty Controller](https://craftycontrol.com). [PufferPanel](https://pufferpanel.com) is a single program for Linux, as Gapura is, and much older.
[Pterodactyl](https://pterodactyl.io), [Pelican](https://pelican.dev) and [Calagopus](https://calagopus.com) are made for many servers, with every game in a container. The
[comparison](docs/comparison.md) says where they are ahead, and for the last three [what they cost your machine at rest](docs/benchmarks.md) is measured.

## Documentation

| | |
|---|---|
| [Install and operate](docs/install.md) | services, nodes, reverse proxy, upgrade, backup, moving from Pterodactyl |
| [Game templates](docs/templates.md) | add a game with one YAML file |
| [Architecture](docs/architecture.md) | how the parts fit, and the whole HTTP API |
| [Events](docs/events.md) | what webhooks and the activity log contain |
| [Changelog](CHANGELOG.md) | what changed |

## Contributing

`make dev` gives you a panel with hot reload; [CONTRIBUTING.md](CONTRIBUTING.md) is one page. A good first
contribution is testing a template that is not verified yet, which takes no code at all. Please report security problems
[privately](SECURITY.md).

Most of the code was written with AI agents, under the direction of one person. That is one more reason why the tests, the
[benchmark](docs/benchmarks.md) and the list of what is untested are public. A second pair of eyes is welcome.

## Licence

[MIT](LICENSE). The binary also contains the work of others, among it the fonts Plus Jakarta Sans and JetBrains Mono (SIL Open
Font License) and the Lucide icons (ISC). Every release carries their licences in `THIRD_PARTY_NOTICES.txt`;
`sh packaging/notices.sh` prints them from source.

The gapura is the gate at the entrance of a Javanese or Balinese compound.
