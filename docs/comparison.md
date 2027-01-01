# Gapura and the others

Gapura is made for people who host for friends and small communities, on a machine they already have. For them the closest alternatives are
[MCSManager, Crafty Controller and PufferPanel](#for-a-few-friends). [Pterodactyl, Pelican and Calagopus](#for-many-servers) do more and keep
every game in a container.

**In short.** Gapura is an alpha. On Windows and macOS it is new, and runs Minecraft and little else; MCSManager and Crafty Controller have years there. If you need something that
has been in use for years, take one of those three or Pterodactyl. If you host for paying customers, take Pterodactyl, Pelican or Calagopus.

Neither "no Docker" nor "written in Go" is special to Gapura: MCSManager, Crafty and PufferPanel do without Docker as well, and PufferPanel is a single Go
program with SQLite too. What does differ is listed [below](#where-gapura-differs).

Something wrong or out of date? Please open an issue.

## For a few friends

Checked on 31 December 2026 against MCSManager 10.22.3, Crafty Controller 4.11.2 and PufferPanel 3.0.9, the newest stable versions: their documentation, and
where it is silent the source code of these versions. "Not found" means that we looked in both. We did not install these three and did not
measure them, so they are not in [the benchmark](benchmarks.md).

| | Gapura | MCSManager | Crafty Controller | PufferPanel |
|---|---|---|---|---|
| Maturity | first alpha | [releases since 2017](https://github.com/MCSManager/MCSManager/releases), 10.22 stable | [version 4 since 2022](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/CHANGELOG.md), 4.11 stable | [public since 2013](https://github.com/PufferPanel/PufferPanel), [3.0 stable since January 2026](https://github.com/PufferPanel/PufferPanel/releases/tag/v3.0.0) |
| Licence | MIT | [Apache-2.0](https://github.com/MCSManager/MCSManager/blob/v10.22.3/LICENSE) | [GPL-3.0](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/LICENSE) | [Apache-2.0](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/LICENSE) |
| Runs on | Linux; new on Windows and macOS | [Windows and Linux; steps for macOS](https://github.com/MCSManager/MCSManager/blob/v10.22.3/README.md#installation) | [Windows 11, macOS, many Linux distributions, Unraid](https://docs.craftycontrol.com/pages/getting-started/compatibility/), [CasaOS](https://docs.craftycontrol.com/pages/getting-started/installation/casaos/) | [Linux](https://docs.pufferpanel.com/en/latest/installing.html); [Windows was dropped with 3.0](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html) |
| Installation | one command | [ZIP for Windows, one command for Linux](https://github.com/MCSManager/MCSManager/blob/v10.22.3/README.md#installation), or Docker | [ZIP with a program for Windows](https://docs.craftycontrol.com/pages/getting-started/installation/windows/), [script for Linux](https://docs.craftycontrol.com/pages/getting-started/installation/linux/), or Docker | [packages for Debian, Ubuntu and Red Hat](https://docs.pufferpanel.com/en/latest/installing.html), or Docker |
| It needs | systemd; bubblewrap when not root | [Node.js, no database](https://github.com/MCSManager/MCSManager/blob/v10.22.3/README.md#runtime-environment); two programs, panel and daemon | [Python](https://docs.craftycontrol.com/pages/getting-started/installation/linux/), except for the Windows ZIP; [SQLite](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/main.py) is built in | [nothing else, it is one program](https://docs.pufferpanel.com/en/latest/about/about.html); [SQLite](https://docs.pufferpanel.com/en/latest/guides/database.html) is built in |
| Docker for the games | not used | [optional, on Linux](https://docs.mcsmanager.com/advanced/docker.html) | [not used](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/app/classes/shared/server.py) | [optional, and strongly recommended](https://docs.pufferpanel.com/en/latest/installing.html#securing-servers) |
| Runs without root | yes, installation too | [installed as root](https://docs.mcsmanager.com/); it runs as root by default, or as [a user of its own](https://github.com/MCSManager/Script/blob/master/setup.sh) | [yes, it refuses to run as root](https://docs.craftycontrol.com/pages/user-guide/faq/); the script needs `sudo` | [yes, as a user of its own](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/systemd/servicefiles/pufferpanel.service); installed as root |
| Isolation of games | systemd sandbox and one uid per server (root), or bubblewrap (user); none between games in the Docker image | none without Docker, except that a game can run as [another user](https://github.com/MCSManager/MCSManager/blob/v10.22.3/daemon/src/tools/system_user.ts); Docker container | none found: [a process of the same user](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/app/classes/shared/server.py) | [`unshare`, "not perfect" in its own words](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html); Docker container |
| More than one machine | yes; the node dials out to the panel | [yes](https://docs.mcsmanager.com/advanced/distributed.html); [panel and browsers connect to each one](https://docs.mcsmanager.com/ops/mcsm_network.html), or [only the panel](https://github.com/MCSManager/MCSManager/blob/v10.22.3/openspec/specs/data-plane-gateway/spec.md) | not found | [yes](https://docs.pufferpanel.com/en/latest/guides/create-node.html); [the panel connects to each one](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/services/node.go) |
| Ready-made games | 24 templates for 13 games and two voice servers; test clients were in [3 of the games](status.md#games), 8 more only answered; imports eggs, with limits | [about 100 packages](https://script.mcsmanager.com/market.json) on that day, three quarters of them Minecraft; also [any program](https://docs.mcsmanager.com/setup_any_software.html) and Docker images | [Minecraft: Java and Bedrock](https://docs.craftycontrol.com/pages/user-guide/server-creation/minecraft/), [Hytale; Steam games as an experiment](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/CHANGELOG.md) | [about 35 templates](https://github.com/PufferPanel/templates), more Steam games than Gapura |
| Plugins and mods for Minecraft | built in, from Modrinth and Hangar | [built in, from Modrinth, CurseForge and SpigotMC](https://github.com/MCSManager/MCSManager/blob/v10.22.3/panel/src/app/service/mod_manager_service.ts) | not found | [modpacks from CurseForge](https://github.com/PufferPanel/templates/tree/v3/minecraft-curseforge); single plugins not found |
| Backups | on the node or in S3, tried with MinIO only | not found | [in a directory you choose, by schedule](https://docs.craftycontrol.com/pages/user-guide/backup-manager/) | [in a directory you choose](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html) |
| SFTP | yes, with password or SSH key | not found; files are managed in the browser | [no](https://docs.craftycontrol.com/pages/user-guide/faq/); files are managed in the browser | [yes](https://docs.pufferpanel.com/en/latest/installing.html), [with password](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/sftp/server.go) |
| Databases per server | yes, on a MySQL or MariaDB server you provide | not checked | not checked | [no](https://docs.pufferpanel.com/en/latest/about/about.html) |
| Public status page | yes, one per server | not checked | [yes, one for all servers](https://docs.craftycontrol.com/pages/getting-started/public-status-page/) | not checked |
| Sign-in | password, two-factor | password, [two-factor](https://github.com/MCSManager/MCSManager/blob/v10.22.3/panel/src/app/service/passport_service.ts), [single sign-on](https://docs.mcsmanager.com/ops/sso.html) | password, [two-factor](https://docs.craftycontrol.com/pages/user-guide/user-authentication/totp-configuration/), [passkeys](https://docs.craftycontrol.com/pages/user-guide/user-authentication/passkey-configuration/) | password, [two-factor](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/web/auth/login.go), [passkeys](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/models/webauthncredential.go) |
| Languages of the interface | English, Indonesian | [12](https://github.com/MCSManager/MCSManager/tree/v10.22.3/languages) | [more than 20](https://gitlab.com/crafty-controller/crafty-4/-/tree/v4.11.2/app/translations), some only in part | [more than 30](https://github.com/PufferPanel/PufferPanel/tree/v3.0.9/client/frontend/src/lang), some only in part |

## For many servers

Checked on 29 December 2026 against the documentation of Pterodactyl 2.0.0 and Pelican 1.0.1, both of which had their
stable release that month, and of Calagopus 1.2.11, the newest stable version. The documentation of Calagopus already describes
1.3.0, which is not released, so we looked up the features named here in the source code of 1.2.11 too. The row about operating systems was checked on 31 December 2026.

| | Gapura | Pterodactyl | Pelican | Calagopus |
|---|---|---|---|---|
| Maturity | first alpha | [public since 2015](https://github.com/pterodactyl/panel), 2.0 stable | [based on Pterodactyl](https://pelican.dev/docs/guides/migrating-from-pterodactyl), [1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0) | [1.2 stable, 1.0 in March 2026](https://github.com/calagopus/panel/releases); inspired by Pterodactyl, [written from scratch](https://calagopus.com/docs/about/what-is-calagopus) in Rust |
| Licence | MIT | MIT | AGPL-3.0 (panel), MIT (Wings) | MIT; Wings also contains the [UnRAR library](https://calagopus.com/docs/about/licenses), which is not free software |
| The panel needs | nothing else; SQLite is built in | [PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements); its Docker image contains all but the database and Redis | [Docker, with SQLite in the small profile](https://pelican.dev/docs/panel/install), or PHP, a web server, a queue worker and cron; [Podman](https://pelican.dev/docs/panel/advanced/podman) is described too | [PostgreSQL, and Valkey or Redis](https://calagopus.com/docs/about/architecture); no Docker, PHP or web server when [installed from packages](https://calagopus.com/docs/panel/installation/pkgmanager) |
| Games run on | Linux; Minecraft also on Windows and macOS | [Linux, not Windows](https://docs.pterodactyl.io/v2/wings/installing) | [Linux, not Windows](https://pelican.dev/docs/wings/install) | [Linux only](https://calagopus.com/docs/wings/overview) |
| Installation | one command | [step by step](https://docs.pterodactyl.io/v2/panel/getting-started), or Docker | [one command](https://pelican.dev/docs/panel/install), HTTPS included | [Docker Compose](https://calagopus.com/docs/panel/installation/docker), with panel and Wings in one image for a single machine, or [packages](https://calagopus.com/docs/panel/installation/pkgmanager) |
| A node needs | systemd; bubblewrap when not root | [Docker](https://docs.pterodactyl.io/v2/wings/installing) | [Docker](https://pelican.dev/docs/wings/install), or [Podman](https://pelican.dev/docs/wings/optional-config) | [Docker](https://calagopus.com/docs/wings/overview), or [Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman) |
| Runs without root | yes | the documented setup is a root service | [Wings runs as root](https://pelican.dev/docs/wings/install) | [Wings usually runs as root](https://calagopus.com/docs/about/security); possible with [rootless Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman) |
| Connection to nodes | the node dials out; no open port or certificate | [panel and browsers connect to each node](https://docs.pterodactyl.io/v2/project/how-it-works), which needs a domain, and a certificate if the panel uses HTTPS | [the same](https://pelican.dev/docs/panel/first-server) | [panel and browsers connect to each node](https://calagopus.com/docs/wings/next-steps/configure-node); the panel can relay the browsers, except for SFTP, and does so in the setup for a single machine |
| Isolation of games | systemd sandbox and one uid per server (root), or bubblewrap (user); none between games in the Docker image | Docker container | Docker container | Docker container |
| Network of a game | shared with the machine | container network with published ports | container network with published ports | container network with published ports |
| Software a game needs | from the machine; Java and SteamCMD are fetched | [any Docker image](https://docs.pterodactyl.io/v2/guides/egg-creation/egg-docker-images) | any Docker image | any Docker image |
| Ready-made games | 24 templates for 13 games and two voice servers; test clients were in [3 of the games](status.md#games), 8 more only answered; imports eggs, with limits | [hundreds of eggs](https://eggs.pterodactyl.io/) | [hundreds of eggs](https://pelican.dev/eggs/) | reads [the eggs of both](https://calagopus.com/compare/calagopus-vs-pelican), also from [Git repositories](https://calagopus.com/docs/panel/features/admin/egg-repositories) |
| Databases per server | yes, on a MySQL or MariaDB server you provide | [yes](https://docs.pterodactyl.io/v2/guides/tutorials/mysql-setup) | [yes](https://pelican.dev/docs/guides/database-hosts) | [yes](https://calagopus.com/docs/additional/database-hosts/), also PostgreSQL and MongoDB |
| Backups off the node | S3, tried with MinIO only | [S3](https://docs.pterodactyl.io/v2/panel/additional-configuration) | [S3](https://github.com/pelican/panel/releases/tag/v1.0.0) | [S3, Restic, Kopia and Proxmox Backup Server](https://calagopus.com/docs/wings/advanced/backup-configurations) |
| SSH keys for SFTP | yes | [yes](https://docs.pterodactyl.io/v2/panel/requirements) | [yes](https://pelican.dev/docs/wings/optional-config) | [yes](https://calagopus.com/docs/panel/features/dashboard/ssh-keys) |
| Moving servers between nodes | yes, while the server is stopped | [yes](https://docs.pterodactyl.io/v2/wings/configuration) | [yes](https://pelican.dev/docs/wings/optional-config) | [yes](https://calagopus.com/docs/panel/features/admin/servers) |
| Plugins and mods for Minecraft | built in, from Modrinth and Hangar | not built in; there are extensions by others | [with a plugin](https://github.com/pelican/plugins), from Modrinth | not built in |
| Extensions for the panel | no | [versioned SDK](https://docs.pterodactyl.io/v2/extensions/building) and a [marketplace](https://pterodactyl.io/marketplace) | [plugins](https://pelican.dev/docs/panel/advanced/plugins) | [yes](https://calagopus.com/docs/panel/extensions/), only with the larger "heavy" Docker image; no built-in catalogue |
| Sign-in | password, two-factor | password, two-factor | also passkeys and OAuth | also [passkeys](https://calagopus.com/docs/panel/features/dashboard/security-keys) and [OAuth or OpenID Connect](https://calagopus.com/docs/panel/features/admin/oauth-providers) |
| Languages of the interface | English, Indonesian | [English](https://github.com/pterodactyl/panel/tree/2.0-develop/resources/lang) is shipped | [more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0) | [20](https://calagopus.com/docs/about/features), some only in part |

## Where they are ahead

- **Experience.** Years of use have found problems that Gapura has yet to meet, most of all in Pterodactyl, MCSManager, Crafty and PufferPanel.
- **Windows and macOS.** MCSManager and Crafty run on Windows, Crafty on macOS too, and MCSManager describes how. Gapura is new on both, without isolation there, and with Minecraft only.
- **More games ready to choose**, in MCSManager, PufferPanel, and the eggs of the other three. CurseForge, which MCSManager and PufferPanel can use, is missing here.
- **Isolation by containers.** A container has its own network and file system image, and Docker is widely understood. Games in
  Gapura share the network of the machine: a malicious one can reach services that listen on `127.0.0.1`.
- **Any software.** Where games run in containers, an image brings exactly the libraries it wants. Here the machine has to have them.
- **Many users at once.** Calagopus is written for that, in Rust, and publishes [measurements under load](https://calagopus.com/docs/about/benchmarks). We
  did not check them, and we did not measure Gapura or anyone else under load.
- **Extensions.** Pterodactyl has a marketplace, and [Pelican's collection](https://github.com/pelican/plugins) offers themes, support tickets,
  subdomains and more. Extensions for Calagopus are compiled into the panel and can replace parts of its interface. Gapura cannot be extended.
- **Sign-in and languages.** Passkeys: Crafty, PufferPanel, Pelican and Calagopus. OAuth or single sign-on: MCSManager, Pelican and Calagopus. All six but Pterodactyl come in
  many languages. Gapura has passwords with two-factor, and two languages.
- **Files, schedules and backups.** Calagopus keeps a [history of edited files](https://calagopus.com/docs/panel/features/server/files), starts [schedules](https://calagopus.com/docs/panel/features/server/schedules) on
  events such as a crash or a line in the console, and has [eight kinds of backups](https://calagopus.com/docs/wings/advanced/backup-configurations). Gapura starts schedules by time, and stores backups on the node or in S3.
- **Proof.** Gapura has most of the same features on paper now, but its remote backups, transfers and databases are new.
  [Status](status.md) says how far each was tried.
- **People.** If you get stuck with one that many use, somebody has had your problem before.

## Where Gapura differs

- **Games are locked in without Docker.** Each runs in a sandbox, also when Gapura runs as a normal user, as long as the machine allows it; the panel says when
  not. PufferPanel does something similar with `unshare` and recommends Docker for strong isolation, MCSManager needs Docker for it, and in Crafty we found none.
- **Less to run and to update than the three for many servers.** With nobody using it and no game running, Gapura used 30 MB of memory in one process,
  Pterodactyl 282 MB and Pelican 342 MB in ten processes each, Calagopus 295 MB in 23, without counting Docker. On disk it was 22 MB against
  1045, 755 and 900 MB. That is one kind of machine at rest, not under load. Without containers for the panel, all three take less disk
  space, and Pelican less memory.
  [How we measured](benchmarks.md), with the scripts and every run. Gapura adds about 3.5 MB for the helper process of each server
  (one laptop, December 2026); we have not measured what a server adds in the others.
- **No root, not even to install it**, once bubblewrap is there. It also fits where you are not allowed to install Docker.
- **Nodes at home.** A node dials out to the panel, so management needs no port forwarding. Players reach the game through a port that Gapura asks the router to open, or through a [relay](relay.md) you run.
- **Servers that sleep.** A Minecraft: Java Edition server can stop when nobody plays and start when somebody joins. That first player is asked to come back
  in a moment. Asleep, it needs no memory
  of its own; the node spends about 21 KB on it.
- **A page for the players.** Each server can have a public status page of its own and a badge for other websites. Crafty has one page for all servers.
- **Light pages.** The first visit loads about 78 kB of scripts and styles (compressed, without fonts), the status page about 27 kB.
- **Templates are short.** One YAML file, without building an image.

## Moving here

Gapura imports users, servers, eggs and files from a running Pterodactyl or Pelican panel, not from Calagopus. Passwords, members, schedules, old backups and the contents of databases do
not come along. It was tried with real panels, but with a stand-in for Wings. See
[Coming from Pterodactyl or Pelican](install.md#coming-from-pterodactyl-or-pelican).

Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with any of the six projects.
