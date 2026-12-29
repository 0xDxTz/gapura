# Gapura, Pterodactyl, Pelican and Calagopus

Checked on 29 December 2026 against the documentation of Pterodactyl 2.0.0 and Pelican 1.0.1, both of which had their
stable release that month, and of Calagopus 1.2.11, the newest stable version. The documentation of Calagopus already describes
1.3.0, which is not released, so we looked up the features named here in the source code of 1.2.11 too. Something wrong or out of date? Please open an issue.

**In short.** Pterodactyl and Pelican are proven, have large communities and can do more. Calagopus is younger, can do more too, and is
built for many users at once. Gapura is an alpha that needs far less around it: one program, no containers, no root. If you
host for paying customers, use one of the others today.

| | Gapura | Pterodactyl | Pelican | Calagopus |
|---|---|---|---|---|
| Maturity | first alpha | [public since 2015](https://github.com/pterodactyl/panel), 2.0 stable | [based on Pterodactyl](https://pelican.dev/docs/guides/migrating-from-pterodactyl), [1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0) | [1.2 stable, 1.0 in March 2026](https://github.com/calagopus/panel/releases); inspired by Pterodactyl, [written from scratch](https://calagopus.com/docs/about/what-is-calagopus) in Rust |
| Licence | MIT | MIT | AGPL-3.0 (panel), MIT (Wings) | MIT; Wings also contains the [UnRAR library](https://calagopus.com/docs/about/licenses), which is not free software |
| The panel needs | nothing else; SQLite is built in | [PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements); its Docker image contains all but the database and Redis | [Docker, with SQLite in the small profile](https://pelican.dev/docs/panel/install), or PHP, a web server, a queue worker and cron; [Podman](https://pelican.dev/docs/panel/advanced/podman) is described too | [PostgreSQL, and Valkey or Redis](https://calagopus.com/docs/about/architecture); no Docker, PHP or web server when [installed from packages](https://calagopus.com/docs/panel/installation/pkgmanager) |
| Installation | one command | [step by step](https://docs.pterodactyl.io/v2/panel/getting-started), or Docker | [one command](https://pelican.dev/docs/panel/install), HTTPS included | [Docker Compose](https://calagopus.com/docs/panel/installation/docker), with panel and Wings in one image for a single machine, or [packages](https://calagopus.com/docs/panel/installation/pkgmanager) |
| A node needs | systemd; bubblewrap when not root | [Docker](https://docs.pterodactyl.io/v2/wings/installing) | [Docker](https://pelican.dev/docs/wings/install), or [Podman](https://pelican.dev/docs/wings/optional-config) | [Docker](https://calagopus.com/docs/wings/overview), or [Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman) |
| Runs without root | yes | the documented setup is a root service | [Wings runs as root](https://pelican.dev/docs/wings/install) | [Wings usually runs as root](https://calagopus.com/docs/about/security); possible with [rootless Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman) |
| Connection to nodes | the node dials out; no open port or certificate | [panel and browsers connect to each node](https://docs.pterodactyl.io/v2/project/how-it-works), which needs a domain, and a certificate if the panel uses HTTPS | [the same](https://pelican.dev/docs/panel/first-server) | [panel and browsers connect to each node](https://calagopus.com/docs/wings/next-steps/configure-node); the panel can relay the browsers, except for SFTP, and does so in the setup for a single machine |
| Isolation of games | systemd sandbox and one uid per server (root), or bubblewrap (user) | Docker container | Docker container | Docker container |
| Network of a game | shared with the machine | container network with published ports | container network with published ports | container network with published ports |
| Software a game needs | from the machine; Java and SteamCMD are fetched | [any Docker image](https://docs.pterodactyl.io/v2/guides/egg-creation/egg-docker-images) | any Docker image | any Docker image |
| Ready-made games | 24 templates for 13 games and two voice servers, most of them verified; imports eggs, with limits | [hundreds of eggs](https://eggs.pterodactyl.io/) | [hundreds of eggs](https://pelican.dev/eggs/) | reads [the eggs of both](https://calagopus.com/compare/calagopus-vs-pelican), also from [Git repositories](https://calagopus.com/docs/panel/features/admin/egg-repositories) |
| Databases per server | yes, on a MySQL or MariaDB server you provide | [yes](https://docs.pterodactyl.io/v2/guides/tutorials/mysql-setup) | [yes](https://pelican.dev/docs/guides/database-hosts) | [yes](https://calagopus.com/docs/additional/database-hosts/), also PostgreSQL and MongoDB |
| Backups off the node | S3, tried with MinIO only | [S3](https://docs.pterodactyl.io/v2/panel/additional-configuration) | [S3](https://github.com/pelican/panel/releases/tag/v1.0.0) | [S3, Restic, Kopia and Proxmox Backup Server](https://calagopus.com/docs/wings/advanced/backup-configurations) |
| SSH keys for SFTP | yes | [yes](https://docs.pterodactyl.io/v2/panel/requirements) | [yes](https://pelican.dev/docs/wings/optional-config) | [yes](https://calagopus.com/docs/panel/features/dashboard/ssh-keys) |
| Moving servers between nodes | yes, while the server is stopped | [yes](https://docs.pterodactyl.io/v2/wings/configuration) | [yes](https://pelican.dev/docs/wings/optional-config) | [yes](https://calagopus.com/docs/panel/features/admin/servers) |
| Plugins and mods for Minecraft | built in, from Modrinth and Hangar | not built in; there are extensions by others | [with a plugin](https://github.com/pelican/plugins), from Modrinth | not built in |
| Extensions for the panel | no | [versioned SDK](https://docs.pterodactyl.io/v2/extensions/building) and a [marketplace](https://pterodactyl.io/marketplace) | [plugins](https://pelican.dev/docs/panel/advanced/plugins) | [yes](https://calagopus.com/docs/panel/extensions/), only with the larger "heavy" Docker image; no built-in catalogue |
| Sign-in | password, two-factor | password, two-factor | also passkeys and OAuth | also [passkeys](https://calagopus.com/docs/panel/features/dashboard/security-keys) and [OAuth or OpenID Connect](https://calagopus.com/docs/panel/features/admin/oauth-providers) |
| Languages of the interface | English, Indonesian | [English](https://github.com/pterodactyl/panel/tree/2.0-develop/resources/lang) is shipped | [more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0) | [20](https://calagopus.com/docs/about/features), some only in part |

## Where they are ahead

- **Experience.** Years of use by hosting companies have found problems that Gapura has yet to meet.
- **Isolation by containers.** A container has its own network and file system image, and Docker is widely understood. Games in
  Gapura share the network of the machine: a malicious one can reach services that listen on `127.0.0.1`.
- **Any software.** An egg can choose an image with exactly the libraries it wants. Here the machine has to have them.
- **Many users at once.** Calagopus is written for that, in Rust, and publishes [measurements under load](https://calagopus.com/docs/about/benchmarks). We
  did not check them, and we did not measure Gapura or anyone else under load.
- **Extensions.** Pterodactyl has a marketplace, and [Pelican's collection](https://github.com/pelican/plugins) offers themes, support tickets,
  subdomains and more. Extensions for Calagopus are compiled into the panel and can replace parts of its interface. Gapura cannot be extended.
- **Sign-in and languages.** Pelican has passkeys, OAuth and more than thirty languages, Calagopus passkeys, OAuth with OpenID Connect and twenty languages. Gapura has passwords with two-factor, and two languages.
- **Files, schedules and backups.** Calagopus keeps a [history of edited files](https://calagopus.com/docs/panel/features/server/files), starts [schedules](https://calagopus.com/docs/panel/features/server/schedules) on
  events such as a crash or a line in the console, and has [eight kinds of backups](https://calagopus.com/docs/wings/advanced/backup-configurations). Gapura starts schedules by time, and stores backups on the node or in S3.
- **Proof.** Gapura has most of the same features on paper now, but its remote backups, transfers and databases are new.
  [Status](../README.md#status) says how far each was tried.
- **People.** If you get stuck with Pterodactyl or Pelican, somebody has had your problem before.

## Where Gapura differs

- **Less to run and to update.** With nobody using it and no game running, Gapura used 30 MB of memory in one process,
  Pterodactyl 282 MB and Pelican 342 MB in ten processes each, Calagopus 295 MB in 23, without counting Docker. On disk it was 22 MB against
  1045, 755 and 900 MB. That is one kind of machine at rest, not under load. Without containers for the panel, all three take less disk
  space, and Pelican less memory.
  [How we measured](benchmarks.md), with the scripts and every run. Gapura adds about 3.5 MB for the helper process of each server
  (one laptop, December 2026); we have not measured what a server adds in the others.
- **No root, no containers.** It also fits where Docker does not run or you are not allowed to install it.
- **Nodes at home.** Management needs no port forwarding. Players still need a way to the game's own port.
- **Servers that sleep.** A Minecraft: Java Edition server can stop when nobody plays and start when somebody joins. That first player is asked to come back
  in a moment. Asleep, it needs no memory
  of its own; the node spends about 21 KB on it.
- **A page for the players.** Each server can have a public status page and a badge for other websites.
- **Light pages.** The first visit loads about 78 kB of scripts and styles (compressed, without fonts), the status page about 27 kB.
- **Templates are short.** One YAML file, without building an image.

## Moving here

Gapura imports users, servers, eggs and files from a running Pterodactyl or Pelican panel, not from Calagopus. Passwords, members, schedules, old backups and the contents of databases do
not come along. It was tried with real panels, but with a stand-in for Wings. See
[Coming from Pterodactyl or Pelican](install.md#coming-from-pterodactyl-or-pelican).

Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with any of the three projects.
