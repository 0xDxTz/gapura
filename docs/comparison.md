# Gapura, Pterodactyl and Pelican

Checked on 29 December 2026 against the documentation of Pterodactyl 2.0.0 and Pelican 1.0.1, both of which had their
stable release that month. Something wrong or out of date? Please open an issue.

**In short.** Pterodactyl and Pelican are proven, have large communities and can do more. Gapura is an alpha that needs far
less around it: one program, no containers, no root. If you host for paying customers, use one of the other two today.

| | Gapura | Pterodactyl | Pelican |
|---|---|---|---|
| Maturity | first alpha | [public since 2015](https://github.com/pterodactyl/panel), 2.0 stable | [based on Pterodactyl](https://pelican.dev/docs/guides/migrating-from-pterodactyl), [1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0) |
| Licence | MIT | MIT | AGPL-3.0 (panel), MIT (Wings) |
| The panel needs | nothing else; SQLite is built in | [PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements); its Docker image contains all but the database and Redis | [Docker, with SQLite in the small profile](https://pelican.dev/docs/panel/install), or PHP and a web server |
| Installation | one command, once there is a release | [step by step](https://docs.pterodactyl.io/v2/panel/getting-started), or Docker | [one command](https://pelican.dev/docs/panel/install), HTTPS included |
| A node needs | systemd; bubblewrap when not root | [Docker](https://docs.pterodactyl.io/v2/wings/installing) | [Docker](https://pelican.dev/docs/wings/install) |
| Runs without root | yes | the documented setup is a root service | [Wings runs as root](https://pelican.dev/docs/wings/optional-config) |
| Connection to nodes | the node dials out; no open port or certificate | [panel and browsers connect to each node](https://docs.pterodactyl.io/v2/project/how-it-works), which needs a domain, and a certificate if the panel uses HTTPS | [the same](https://pelican.dev/docs/panel/first-server) |
| Isolation of games | systemd sandbox and one uid per server (root, untested so far), or bubblewrap (user) | Docker container | Docker container |
| Network of a game | shared with the machine | container network with published ports | container network with published ports |
| Software a game needs | from the machine; Java and SteamCMD are fetched | [any Docker image](https://docs.pterodactyl.io/v2/guides/egg-creation/egg-docker-images) | any Docker image |
| Ready-made games | more than twenty, about half verified so far; imports eggs, with limits | [hundreds of eggs](https://eggs.pterodactyl.io/) | [hundreds of eggs](https://pelican.dev/eggs/) |
| Databases per server | yes, on a MySQL or MariaDB server you provide; new | [yes](https://docs.pterodactyl.io/v2/guides/tutorials/mysql-setup) | [yes](https://pelican.dev/docs/guides/database-hosts) |
| Backups off the node | no | [S3](https://docs.pterodactyl.io/v2/panel/additional-configuration) | [S3](https://github.com/pelican/panel/releases/tag/v1.0.0) |
| SSH keys for SFTP | yes | [yes](https://docs.pterodactyl.io/v2/panel/requirements) | [yes](https://pelican.dev/docs/wings/optional-config) |
| Moving servers between nodes | no | [yes](https://docs.pterodactyl.io/v2/wings/configuration) | [yes](https://pelican.dev/docs/wings/optional-config) |
| Extensions | no | [versioned SDK](https://docs.pterodactyl.io/v2/extensions) | [plugins](https://pelican.dev/docs/panel/advanced/plugins) |
| Sign-in | password, two-factor | password, two-factor | also passkeys and OAuth |
| Languages of the interface | English, Indonesian | [English](https://github.com/pterodactyl/panel/tree/2.0-develop/resources/lang) is shipped | [more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0) |

## Where they are ahead

- **Experience.** Years of use by hosting companies have found problems that Gapura has yet to meet.
- **Isolation by containers.** A container has its own network and file system image, and Docker is widely understood. Games in
  Gapura share the network of the machine: a malicious one can reach services that listen on `127.0.0.1`.
- **Any software.** An egg can choose an image with exactly the libraries it wants. Here the machine has to have them.
- **Features.** Remote backups, transfers, extensions, translations, billing integrations.
- **People.** If you get stuck, somebody has had your problem before.

## Where Gapura differs

- **Less to run and to update.** Panel, interface and node in one process used about 30 MB of memory when idle, plus about
  3.5 MB for the helper process of each server. (Resident and private memory from `/proc`, one idle server, x86-64, December 2026,
  one laptop. We have not measured the others, so this is not a comparison.)
- **No root, no containers.** It also fits where Docker does not run or you are not allowed to install it.
- **Nodes at home.** Management needs no port forwarding. Players still need a way to the game's own port.
- **Templates are short.** One YAML file, without building an image.

## Moving here

Eggs and files can come along, accounts and settings cannot. See
[Coming from Pterodactyl or Pelican](install.md#coming-from-pterodactyl-or-pelican).

Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with either project.
