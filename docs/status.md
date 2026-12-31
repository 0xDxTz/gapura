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
| Games | real installations; the panel marks each template that passed | Counter-Strike 2, 7 Days to Die, TeamSpeak 3 |
| Opening ports on the router | one real router (MikroTik, UPnP), and a simulated one with UPnP and NAT-PMP | other routers |
| Relay | a game at home, and test connections from a rented server in another network, over a real line | a real game client, many players |
| Sleeping servers | Minecraft: Java Edition | behind a proxy such as Velocity |
| Backups in S3 storage | MinIO | AWS, Cloudflare R2, Backblaze |
| Databases | MariaDB 10.11 and 11.8, MySQL 8.0 and 8.4 | |
| Moving a server | between two nodes on one machine, interrupted at every step; between a laptop and a rented server, x86-64 and arm64 | servers of many gigabytes over a slow line |
| Import | Pterodactyl 1.15.3 and 2.0.0, Pelican 1.0.1, with a stand-in for their node software | a complete installation that has been in use |
| Telegram messages | an imitation of its interface | the real service |

## Not there

- extensions for the panel
- sign-in with passkeys or OAuth
- a network of its own for each game: games share the network of the machine
- isolation of games on Windows and macOS
- billing, which is [not planned](roadmap.md#not-planned)
