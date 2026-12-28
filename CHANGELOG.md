# Changelog

Notable changes for people who run Gapura. Versions follow [Semantic Versioning](https://semver.org); before 1.0 anything may
change between minor versions. A release needs a section here named like its tag, without the `v`.

## Unreleased

Everything is new. This is a complete rewrite of the first prototype, and data of the prototype cannot be carried over.

- Panel, web interface and node in one static binary; remote nodes that dial out to the panel.
- Games run in systemd units of their own, confined by systemd (root, not tested on a real machine yet) or by bubblewrap (user),
  with memory and CPU limits. They keep running while the panel or node restarts.
- Console, files, SFTP, backups on the node, schedules, members with single permissions, quotas, two-factor sign-in, API keys,
  activity log, webhooks, Prometheus metrics.
- Templates in YAML for more than twenty games, and an importer for Pterodactyl and Pelican eggs.
- English and Indonesian, light and dark.

Not included yet: databases per server, remote backups, SSH keys for SFTP, moving servers between nodes.
