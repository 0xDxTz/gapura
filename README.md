# Gapura

**A game server panel in one file.** Run Minecraft, Terraria, Factorio and other servers on your own
Linux machines, and manage them from a browser: console, files, backups, schedules, and access for friends.
No Docker, no PHP, no database server, and root only if you want it.

![The server list of Gapura in the dark theme](docs/images/home-dark.png)

> **This is a first alpha.** Use it for servers you can afford to lose, and keep your own backups. What is
> missing or untested is listed under [Status](#status).

[Bahasa Indonesia](README.id.md) · [Install](docs/install.md) · [Compare with Pterodactyl, Pelican and Calagopus](docs/comparison.md) · [Roadmap](docs/roadmap.md)

## Try it

You need Linux, [Go](https://go.dev/dl/) 1.26.12 or newer, [Node.js](https://nodejs.org) 22 or newer, and the package
`bubblewrap`, which keeps games away from your files.

```sh
git clone https://github.com/0xDxTz/game-panel gapura && cd gapura
make build
./bin/gapura serve
```

Open the address it prints, type in the setup code, choose a game. `Ctrl+C` ends the panel but not the games, so stop
those in the panel first. Everything is stored in `~/.local/share/gapura`.

Only want to look around? `cd web && npm ci && npm run dev:mock` runs the interface against a made-up panel in your
browser, without any server.

Once there is a [release](https://github.com/0xDxTz/game-panel/releases), this is all it takes, with `sudo sh` instead of `sh` for
a system service:

```sh
curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sh
```

## Why it exists

A few friends want a Minecraft server. That should not begin with setting up a web server, a database and a
container engine, or with giving a daemon root on your machine. Linux already has what a game server needs:
systemd starts it and limits its memory, namespaces lock it in. Gapura puts a panel on top of that.

- **One program.** Panel, web interface, database and node are a single static binary. Updating means replacing one file.
- **Works as a normal user.** Root is an option that gives stronger isolation, not a requirement.
- **Nodes behind a home router.** A node dials out to the panel. It needs no domain, certificate or open port for that.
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

`gapura serve` is the panel with a node built in. `gapura node` turns another machine into a node. Every game runs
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

Not there: extensions for the panel, sign-in with passkeys or OAuth, a network of its own for each game, and nodes on Windows or macOS.
Nodes need Linux on x86-64 or arm64.

All of it is new, and has been tried only this far:

| | Tried with | Not yet |
|---|---|---|
| Root mode | an automatic test on Ubuntu 24.04 and 26.04: isolation, limits, upgrade while a game runs | other distributions, months of use |
| Without root | by hand on Ubuntu 24.04, with the profile for bubblewrap that [Ubuntu needs](docs/install.md) | other distributions |
| Games | real installations; the panel marks each template that passed, by now most of them | the unmarked ones, which follow the vendor's instructions and may need a fix |
| Backups in S3 | MinIO | AWS, Cloudflare R2, Backblaze |
| Databases | MariaDB 10.11 and 11.8, MySQL 8.0 and 8.4 | |
| Moving a server | two nodes on one machine, interrupted at every step | slow or unreliable lines between nodes |
| Import | Pterodactyl 1.15.3 and 2.0.0, Pelican 1.0.1, with a stand-in for their node software | a complete installation that has been in use |
| Sleeping servers | Minecraft: Java Edition | behind a proxy such as Velocity |
| Telegram | an imitation of its interface | the real service |

**Nobody has audited the code.** The [security model](docs/architecture.md#security-model) says what we aim for.

If you need something proven, [Pterodactyl](https://pterodactyl.io) and [Pelican](https://pelican.dev) are mature and
good. [Calagopus](https://calagopus.com) is younger, written in Rust and built for many users at once. The [comparison](docs/comparison.md)
says where they are ahead, and [what each costs your machine at rest](docs/benchmarks.md) is measured.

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

## Licence

[MIT](LICENSE). The binary also contains the work of others, among it the fonts Plus Jakarta Sans and JetBrains Mono (SIL Open
Font License) and the Lucide icons (ISC). Every release carries their licences in `THIRD_PARTY_NOTICES.txt`;
`sh packaging/notices.sh` prints them from source.

The gapura is the gate at the entrance of a Javanese or Balinese compound.
