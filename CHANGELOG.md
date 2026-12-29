# Changelog

Notable changes for people who run Gapura. Versions follow [Semantic Versioning](https://semver.org); before 1.0 anything may
change between minor versions. A release needs a section here named like its tag, without the `v`.

## Unreleased

- The installer says so when bubblewrap is installed but cannot work, as on a fresh Ubuntu 24.04. Until now only the panel did, and
  games ran without being isolated from your files.
- Interface: emblems are no longer cropped on phones, long consoles open at the end, and settings of some games no longer start as unsaved.

## 0.1.0 – first alpha

29 December 2026. Everything is new. This is a complete rewrite of the first prototype, and data of the prototype cannot be carried over.

**Running games**

- Panel, web interface and node in one static binary; remote nodes that dial out to the panel.
- Games run in systemd units of their own, confined by systemd (root) or by bubblewrap (user), with memory and CPU limits. They keep
  running while the panel or node restarts.
- 24 templates in YAML for 13 games and two voice servers, most of them really installed and started, and an importer for Pterodactyl and Pelican eggs.
- Plugins and mods from Modrinth and Hangar: search, install with what they need, update, remove.
- Minecraft: Java Edition servers can sleep while nobody plays, and wake up when somebody joins (who then has to join again).

**Files and data**

- File manager with editor, SFTP with password, API key or SSH key.
- Backups on the node or in S3-compatible storage, by hand or by schedule.
- Moving a stopped server to another node, with its files, settings and the backups that are on the node.
- Databases for servers on MySQL or MariaDB hosts that an admin adds.
- Import of users, servers and files from a running Pterodactyl or Pelican panel.

**People**

- Members with single permissions, quotas, two-factor sign-in, API keys, one-time links to choose a password, activity log.
- Public status page and SVG badge for servers whose owner turns them on.
- Webhooks: signed JSON, or messages to Discord and Telegram. Prometheus metrics.
- English and Indonesian, light and dark.

**Know before you rely on it.** This is an alpha. How far each part was tried is listed under
[Status](https://github.com/0xDxTz/game-panel/blob/v0.1.0/README.md#status). There are no extensions, no sign-in with passkeys or OAuth, and
games share the network of their machine.
