# Project status

Gapura is in alpha, and nobody outside the project has audited its code. This page says how far each part has been tested. The
[security model](architecture.md#security-model) says what we aim for, the [roadmap](roadmap.md) what comes next.

Reports about anything in the right column help most: [open an issue](https://github.com/0xDxTz/gapura/issues), also when it simply worked.

## Systems

| | Tested with | Not yet |
|---|---|---|
| Linux, as root | automatically on Ubuntu 24.04 and 26.04: isolation, limits, upgrade while a game runs | other distributions, months of use |
| Linux, normal user | by hand on Ubuntu 24.04 with its [profile for bubblewrap](install.md#normal-user-or-root) | other distributions |
| Linux on arm64 | installation, automatically; a node on a rented server with Minecraft (Paper) and Luanti | isolation of games there |
| Windows | automatically on Windows Server 2025: installation, all Minecraft templates, upgrade while a game runs, memory limit | Windows 10 and 11 at home, their firewall and SmartScreen prompts, Windows on ARM |
| macOS | automatically on macOS 15 with Apple silicon: installation, Minecraft: Java Edition, upgrade while a game runs | Intel Macs beyond the installation |
| Windows with WSL2 | nothing so far | the [instructions](install.md#windows-with-wsl2) |
| Docker image | x86-64 on Ubuntu 24.04, with Luanti and Minecraft (Paper) | arm64, NAS systems, a Mac, games from Steam |

## Features

| | Tested with | Not yet |
|---|---|---|
| Games | see [below](#games) | Counter-Strike 2, 7 Days to Die, TeamSpeak 3 |
| Opening ports on the router | one real router (MikroTik, UPnP), and a simulated one with UPnP and NAT-PMP | other routers |
| Relay | Minecraft: Java Edition with a client that joins and wakes a sleeping server, all on one machine; test connections from a rented server in another network, over a real line | many players. **Minecraft: Bedrock Edition does not work through it**, see [relay](relay.md#what-does-not-work) |
| Tunnels of other companies | the address in settings and invitation; no tunnel was ever opened | [playit.gg, ngrok](tunnels.md) and every other one |
| Sleeping servers | Minecraft: Java Edition: a client wakes it, comes back and gets in | behind a proxy such as Velocity |
| Backups in S3 storage | MinIO | AWS, Cloudflare R2, Backblaze |
| Databases | MariaDB 10.11 and 11.8, MySQL 8.0 and 8.4 | |
| Moving a server | between two nodes on one machine, interrupted at every step; between a laptop and a rented server, x86-64 and arm64 | servers of many gigabytes over a slow line |
| [Bringing a world](bring-a-world.md) | Minecraft 1.21.11 and 26.3, each from Vanilla and from Paper into both, with blocks in all three dimensions, seed, spawn and the things of a player; broken, hostile and interrupted uploads, full disks | worlds of a real single player or of Aternos, worlds of many gigabytes, other versions |
| [Import](#import) | Pterodactyl 1.15.3 and 2.0.0, Pelican 1.0.1, each with its real Wings and three Minecraft servers that test clients had played on | an installation that has been in use for long, other games than Minecraft with Paper |
| Telegram messages | an imitation of its interface | the real service |

### Import

The workflow [*Verify import*](../.github/workflows/verify-import.yml) installs Pterodactyl 1.15.3 and 2.0.0 (Wings 1.13.6) and Pelican 1.0.1 (Wings 1.0.0), each on a fresh Ubuntu 24.04 on x86-64, and moves
three servers from each. The old panel makes them over its own API and Wings installs them in Docker: Paper 26.3; Paper 1.21.11 with Java 21, whose version is set to *latest* by then; and Paper 26.3
with a start command of its own. Two test clients play there first. Then Gapura, on the same machine, imports them, [as the instructions say](install.md#coming-from-pterodactyl-or-pelican).

What it checks:

- Every file has the same content as before (SHA-256, about 200 files and 240 to 290 MB for each server) and the same time to the second, and links lead to the same place. Nothing changed on the old side.
- Two accounts, owners, memory, disk and processor limits, main ports, Java and the settings in `server.properties` are the same; the first start may only change `server-ip` and `query.port` there. One owner gets in with a password link and sees her servers.
- The plan says how many schedules and other people a server has, and names the additional port; they do not come along.
- All three servers start, and both clients get in and talk. Blocks in three dimensions, the things a player carried, the seed and the whitelist are there.
- The one that was set to *latest* is set to 1.21.11 now, as its `server.jar` says. Installed again with its files kept, it is still on 1.21.11, and the clients find the same world.
- For one of them, a backup is made here, the world is damaged and partly deleted, and the backup restored: all files are as they were when it was made, and the clients get in again.

What it does not show: servers of many gigabytes, hundreds of servers or users, a node on another machine, HTTPS and proxies in front of the old panel, a server that runs while it is copied, files that an egg keeps
out of archives, plugins with databases, other games and eggs, Java accounts checked by Mojang, and older versions of these panels. Suspended servers, and slow or
broken downloads were tried with an imitation of the panels only. Nobody has told us yet how the move of their own panel went.

## Games

A server that says "ready" has not proved that anybody can play on it. So there are levels, and each template names its own in the field
[`evidence`](templates.md#field-reference), which the website shows too:

- **Started** (`starts`): installed, started and stopped.
- **Answered** (`answers`): the game itself answered a question over the network. Nobody was in it.
- **Joined** (`joined`): two test clients were in it at the same time, and one heard the other.
- **Played** (`played`): people outside the project played on it. No game is there yet; [tell us](https://github.com/0xDxTz/gapura/issues) when yours is.

Our clients are programs without a paid account, so account checks were off, and nobody has looked at the picture. The workflow *Verify templates* repeats this every week on x86-64 Linux, each time
also right after a restart; [how it works](../tests/joins/README.md).

| Game | What came in | Not proved |
|---|---|---|
| Minecraft: Java Edition with Paper, Purpur, Fabric, Forge, NeoForge and without mods (Vanilla) | **Joined.** Two clients log in, are in the list of players and read each other's chat | with a real account; mods that players need too |
| Velocity | **Joined**: two clients on a Paper server behind it | several servers, other kinds of forwarding |
| Minecraft: Bedrock Edition 1.26.71 | **Joined.** The same, over HTTP and WebRTC as phones do it. Through a (simulated) home router only with *Public IP address* in its settings, which locks out nobody on the same network | a real phone or console, an Xbox account, a friend on another network |
| Terraria, TShock | **Joined.** Two clients in the world, with password and chat | |
| Luanti | **Joined.** Two clients in the world, with chat | mods |
| Mumble | **Joined.** Two clients with password, messages, and an answer over UDP | voice |
| Factorio | Answered: the question of the game before it connects, on the port of the players | joining: it needs the paid game |
| Satisfactory | Answered: its documented question over UDP, on the port of the players; a game was begun over its API | joining |
| Valheim | Answered: the first packet of a connection, and the list of servers | joining: it needs a Steam account |
| Rust | Answered: the first packet of a connection, and the list of servers | joining, for the same reason |
| Palworld | Answered: the first packet of a connection, but it asks for a version of it that our client does not have | joining |
| Garry's Mod, Project Zomboid | Answered: the list of servers, on the port of the players | joining |
| ARK: Survival Evolved | Answered: the list of servers, on a port of its own | that anything answers on the port of the players |
| Counter-Strike 2, 7 Days to Die, TeamSpeak 3 | Nothing: too large or in need of a token; refused by its login service; a license that a person has to accept | everything |
| Your own program (Custom command) | Started: a small program of ours, automatically | your program |

Tested with clients in the game, for Minecraft (Java and Bedrock), Terraria, TShock, Luanti and Mumble: the panel is updated and nobody is thrown out; the server is stopped
while somebody plays and started at once; it moves to another port; a second server takes over a port that was just used. On Windows and macOS servers were only
installed, started and stopped so far.

## Not there

- extensions for the panel
- sign-in with passkeys or OAuth
- a network of its own for each game: games share the network of the machine
- isolation of games on Windows and macOS
- billing, which is [not planned](roadmap.md#not-planned)
