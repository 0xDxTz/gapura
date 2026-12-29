# Gapura, Pterodactyl and Pelican

Checked on 29 December 2026 against the documentation of Pterodactyl 2.0.0 and Pelican 1.0.1, both of which had their
stable release that month. Something wrong or out of date? Please open an issue.

**In short.** Pterodactyl and Pelican are proven, have large communities and can do more. Gapura is an alpha that needs far
less around it: one program, no containers, no root. If you host for paying customers, use one of the other two today.

| | Gapura | Pterodactyl | Pelican |
|---|---|---|---|
| Maturity | first alpha | [public since 2015](https://github.com/pterodactyl/panel), 2.0 stable | [based on Pterodactyl](https://pelican.dev/docs/guides/migrating-from-pterodactyl), [1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0) |
| Licence | MIT | MIT | AGPL-3.0 (panel), MIT (Wings) |
| The panel needs | nothing else; SQLite is built in | [PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements); its Docker image contains all but the database and Redis | [Docker, with SQLite in the small profile](https://pelican.dev/docs/panel/install), or PHP, a web server, a queue worker and cron; [Podman](https://pelican.dev/docs/panel/advanced/podman) is described too |
| Installation | one command | [step by step](https://docs.pterodactyl.io/v2/panel/getting-started), or Docker | [one command](https://pelican.dev/docs/panel/install), HTTPS included |
| A node needs | systemd; bubblewrap when not root | [Docker](https://docs.pterodactyl.io/v2/wings/installing) | [Docker](https://pelican.dev/docs/wings/install), or [Podman](https://pelican.dev/docs/wings/optional-config) |
| Runs without root | yes | the documented setup is a root service | [Wings runs as root](https://pelican.dev/docs/wings/install) |
| Connection to nodes | the node dials out; no open port or certificate | [panel and browsers connect to each node](https://docs.pterodactyl.io/v2/project/how-it-works), which needs a domain, and a certificate if the panel uses HTTPS | [the same](https://pelican.dev/docs/panel/first-server) |
| Isolation of games | systemd sandbox and one uid per server (root), or bubblewrap (user) | Docker container | Docker container |
| Network of a game | shared with the machine | container network with published ports | container network with published ports |
| Software a game needs | from the machine; Java and SteamCMD are fetched | [any Docker image](https://docs.pterodactyl.io/v2/guides/egg-creation/egg-docker-images) | any Docker image |
| Ready-made games | 24 templates for 13 games and two voice servers, most of them verified; imports eggs, with limits | [hundreds of eggs](https://eggs.pterodactyl.io/) | [hundreds of eggs](https://pelican.dev/eggs/) |
| Databases per server | yes, on a MySQL or MariaDB server you provide | [yes](https://docs.pterodactyl.io/v2/guides/tutorials/mysql-setup) | [yes](https://pelican.dev/docs/guides/database-hosts) |
| Backups off the node | S3, tried with MinIO only | [S3](https://docs.pterodactyl.io/v2/panel/additional-configuration) | [S3](https://github.com/pelican/panel/releases/tag/v1.0.0) |
| SSH keys for SFTP | yes | [yes](https://docs.pterodactyl.io/v2/panel/requirements) | [yes](https://pelican.dev/docs/wings/optional-config) |
| Moving servers between nodes | yes, while the server is stopped | [yes](https://docs.pterodactyl.io/v2/wings/configuration) | [yes](https://pelican.dev/docs/wings/optional-config) |
| Plugins and mods for Minecraft | built in, from Modrinth and Hangar | not built in; there are extensions by others | [with a plugin](https://github.com/pelican/plugins), from Modrinth |
| Extensions for the panel | no | [versioned SDK](https://docs.pterodactyl.io/v2/extensions/building) and a [marketplace](https://pterodactyl.io/marketplace) | [plugins](https://pelican.dev/docs/panel/advanced/plugins) |
| Sign-in | password, two-factor | password, two-factor | also passkeys and OAuth |
| Languages of the interface | English, Indonesian | [English](https://github.com/pterodactyl/panel/tree/2.0-develop/resources/lang) is shipped | [more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0) |

## Where they are ahead

- **Experience.** Years of use by hosting companies have found problems that Gapura has yet to meet.
- **Isolation by containers.** A container has its own network and file system image, and Docker is widely understood. Games in
  Gapura share the network of the machine: a malicious one can reach services that listen on `127.0.0.1`.
- **Any software.** An egg can choose an image with exactly the libraries it wants. Here the machine has to have them.
- **Extensions.** Pterodactyl has a marketplace, and [Pelican's collection](https://github.com/pelican/plugins) offers themes, support tickets,
  subdomains and more. Gapura cannot be extended.
- **Sign-in and languages.** Pelican has passkeys, OAuth and more than thirty languages. Gapura has passwords with two-factor, and two languages.
- **Proof.** Gapura has most of the same features on paper now, but its remote backups, transfers and databases are new.
  [Status](../README.md#status) says how far each was tried.
- **People.** If you get stuck, somebody has had your problem before.

## Where Gapura differs

- **Less to run and to update.** With nobody using it and no game running, Gapura used 30 MB of memory in one process,
  Pterodactyl 282 MB and Pelican 342 MB in ten processes each, without counting Docker. On disk it was 22 MB against 1045 MB and 755 MB. That
  is one kind of machine at rest, not under load. Without containers for the panel, both take less disk space, and Pelican less memory.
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

Gapura imports users, servers, eggs and files from a running panel. Passwords, members, schedules, old backups and the contents of databases do
not come along. It was tried with real panels, but with a stand-in for Wings. See
[Coming from Pterodactyl or Pelican](install.md#coming-from-pterodactyl-or-pelican).

Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with either project.
