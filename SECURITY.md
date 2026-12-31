# Security

## Reporting a problem

Please do not open an issue. Use **[Report a vulnerability](https://github.com/0xDxTz/gapura/security/advisories/new)**
on GitHub, which only the maintainers can read. Tell us the version (`gapura version`), how the panel or node runs (root or not,
the isolation shown under Nodes), and the steps.

This is a small project without an on-call team, but reports come before everything else. We will tell you what we found, publish
an advisory with the fix, and name you in it if you like.

Only the newest release gets fixes. There is no bounty.

## What counts

The [security model](docs/architecture.md#security-model) says what Gapura promises. Breaking it is a vulnerability, for example:

- a game or a template reaches files of other servers, the data directory or your home on a node with `sandbox` or `strong` isolation;
- a member does something without the permission for it, or a user acts as an administrator;
- a file of a game server runs as a page of the panel;
- somebody signs in, joins as a node or finishes the setup without the secret for it;
- somebody reaches more through a [relay](docs/relay.md#threat-model) than the published port of a game.

Known limits, no need to report them:

- Whoever may edit files of a server can run any program inside its sandbox. That is what a game server is.
- Plugins and mods run with everything the game may do. The panel checks that a file is the one Modrinth or Hangar published, not that it is harmless.
- Games share the network of the machine and can reach what listens on `127.0.0.1`.
- With the isolation `none` there is no protection. The node warns about it.
- An administrator of the panel can run programs on every node.
