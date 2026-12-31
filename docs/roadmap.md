# Roadmap

What we want to do next, in rough order and without dates. Want to take something on? Open an issue first, so that nobody
does it twice.

## First: prove what is there

The last features came quickly. Before new ones, they have to survive real use. Reports about these help most:

- Root mode on Debian, Fedora, Arch and others. Tested automatically so far: Ubuntu 24.04 and 26.04.
- The import, with a Pterodactyl or Pelican installation that has been in use for a while.
- Backups to AWS, Cloudflare R2, Backblaze and others than MinIO.
- Moving large servers between nodes over an ordinary internet connection.
- Sleeping Minecraft servers behind a proxy such as Velocity.
- The templates that nobody has installed yet. Counter-Strike 2, for one, needs more disk space than our test machines have.
- A security review by somebody who did not write the code.

## In progress

- **Windows and macOS.** So that the computer you already have is enough, whatever it runs. How well games can be isolated there is
  not settled. Until it works, nodes need Linux.

## After that

- **More of an import**: schedules and members, which people set up again by hand today.
- **More games**, and sleep for others than Minecraft: Java Edition where the game allows it.
- **More languages.** The interface is prepared for it: one file per language, checked by the compiler.
- **Translated catalog.** Names and descriptions in templates, the warnings about a node and the rarer messages of the
  panel are still English in every language.
- **Packages** for distributions.

## Ideas

We like these but have not decided. Tell us if you need one:

- Sign-in with passkeys, or through another service.
- A network of its own for each game, so that it cannot reach `127.0.0.1` of the machine.
- Extensions. Today the [API](architecture.md) and [webhooks](events.md) are the way to build something around the panel.

## Not planned

- **A Docker requirement.** There is an [optional image](install.md#docker-nas-unraid-casaos-and-mac). Docker could also become one more way to
  isolate games, if somebody needs it and maintains it.
- **Features for hosting companies**, such as billing. Gapura is for people who host for friends and small communities. A billing system can live
  outside: an API key can create users and servers, only not admins.
