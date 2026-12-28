# Changelog

Notable changes for people who run Gapura. Versions follow [Semantic Versioning](https://semver.org); before 1.0 anything may
change between minor versions. A release needs a section here named like its tag, without the `v`.

## Unreleased

Everything is new. This is a complete rewrite of the first prototype, and data of the prototype cannot be carried over.

- Panel, web interface and node in one static binary; remote nodes that dial out to the panel.
- Games run in systemd units of their own, confined by systemd (root, not tested on a real machine yet) or by bubblewrap (user),
  with memory and CPU limits. They keep running while the panel or node restarts.
- Console, files, SFTP with password, API key or SSH key, backups on the node, schedules, members with single permissions, quotas,
  two-factor sign-in, one-time links to choose a password, API keys, activity log, Prometheus metrics.
- Webhooks, signed JSON or messages to Discord and Telegram.
- Databases for servers on MySQL or MariaDB hosts that an admin adds, tried with MariaDB 11.8 and MySQL 8.0.
- A public status page and an SVG badge for servers whose owner turns them on.
- Templates in YAML for more than twenty games, and an importer for Pterodactyl and Pelican eggs.
- English and Indonesian, light and dark.

Not included yet: remote backups, moving servers between nodes.
