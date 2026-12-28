# Roadmap

What we want to do next, in rough order and without dates. Want to take something on? Open an issue first, so that nobody
does it twice.

## Before a first release

- Run the root driver (`systemd-system`) on real machines: the `root-node` job in CI, then a few different distributions.
- Verify the templates that nobody has installed yet, or say in them what is known to fail.

## After that

- **Backups away from the node**: S3 and compatible storage.
- **Databases per server**: MySQL and MariaDB on a host you name.
- **SSH keys for SFTP.**
- **Moving a server** to another node, with its files and backups.
- **More games**, and more ways to test a template automatically.
- **More languages.** The interface is prepared for it: one file per language, checked by the compiler.
- **Translated catalog.** Names and descriptions in templates, the warnings about a node and the rarer messages of the
  panel are still English in every language.
- **Packages** for distributions.

## Not planned

- **Windows and macOS nodes.** The isolation is built from Linux features. A panel without nodes might be possible.
- **A Docker requirement.** Docker could become one more driver if somebody needs it and maintains it.
- **Billing.** The API can do everything the interface does, so such a system can live outside.
