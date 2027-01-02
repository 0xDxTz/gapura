# Changelog

Notable changes for people who run Gapura. Versions follow [Semantic Versioning](https://semver.org); before 1.0 anything may
change between minor versions. A release needs a section here named like its tag, without the `v`.

## 0.3.1 – 2 January 2027

Update by running the installer again; games keep running. With the Docker image an update stops them: they save their worlds first and start again afterwards. **Make a backup first** with `gapura backup-db FILE`: once updated, 0.3.0 cannot open the database any more.

If you come from Pterodactyl or Pelican, use this version for the import, not 0.3.0.

**Coming from Pterodactyl or Pelican**

The first three entries are about new imports. A Minecraft server that you imported with 0.3.0 and that is set to *latest*: write the version it really has into its settings before you reinstall it.

- Fixed: a Minecraft server whose version was set to *latest*, but which still ran an older one, could not be imported: Gapura tried to install the newest version first, which can need a newer Java.
  It now comes with the version that is among its files, and its settings name that one instead of *latest*, so reinstalling it does not change the version.
- If nobody can tell which version the files of an imported Minecraft server are of, a reinstall that keeps them asks first: enter the version, or accept another one. Through the API it is refused with
  `version_unknown` until `version` or `accept_update` is given. Nothing changes for servers whose version is known.
- Fixed: a server could count as imported although its program had not come along, for example because it was a link to another folder. It now stays suspended, with the reason.
- Fixed: servers made from the Paper egg of Pterodactyl did not show their number of players.
- The import is now tested with real installations of both panels and their Wings. [What was tested, and what not](https://github.com/0xDxTz/gapura/blob/main/docs/status.md#import)

**Reinstalling**

- For a server that is set to *latest*, the dialog says that the newest version is fetched, that a world is converted for good when a newer version opens it, and to make a backup first.
- When the panel does not know the version of a server, the add-on page asks for it in the settings. It used to advise a reinstall, which could have fetched a newer version.

**Measured again**

- Memory and processor time of v0.3.0, at rest and with a game running, next to Pterodactyl, Pelican and Calagopus. Gapura needs 34 MB at rest, 3 MB more than v0.1.0 on the same machines.
  [The numbers](https://github.com/0xDxTz/gapura/blob/main/docs/benchmarks.md)

## 0.3.0 – 1 January 2027

Update by running the installer again; games keep running. With the Docker image an update stops them: they save their worlds first and start again afterwards. **Make a backup first** with `gapura backup-db FILE`: once updated, 0.2.1 cannot open the database any more.

**Bring your world**

- A new Paper or Vanilla server can start with a Minecraft: Java Edition world you already have, from single player, another host or an old server folder. Upload it as a zip, and see its
  version, dimensions, players and data packs, and what stays behind, before anything is created. The server gets the same version of Minecraft as the world, because a newer one would
  convert it for good. [How it works, and what to expect of inventories](https://github.com/0xDxTz/gapura/blob/main/docs/bring-a-world.md)
- Not possible yet: worlds that need mods, Bedrock Edition, snapshots, and versions before 1.9. Use a copy of your world: worlds downloaded from Aternos and from a real single-player game have
  not been tried so far.

**Friends elsewhere**

- Each server can have a public address of its own, with a port, for a tunnel or a proxy in front of it. Invitations then use it. There is a
  [guide to tunnels](https://github.com/0xDxTz/gapura/blob/main/docs/tunnels.md) for connections behind carrier-grade NAT, for Minecraft: Java Edition.
- For Minecraft, *Invite friends* shows before you copy the message whether the server was last set to let in everybody or only invited players. With access to the console, you can
  add players to the list right there while the server runs.
- The message says that a sleeping server may need a second try.

**When something does not work**

- *Report a problem*, above the console of a server and on the page of a node, writes a short text for an issue: versions, system, isolation, state, how the last run ended and
  why, and what is known about reaching the server. It holds no names, addresses, paths, values of settings, console lines or error messages. You see all of it before you copy it,
  and Gapura sends nothing by itself. People who are not admins get the part about their server only.
- `gapura report` writes the same when the panel does not start. It only reads: no file in the data directory changes.
- A guide for the most common question, [friends who cannot join](https://github.com/0xDxTz/gapura/blob/main/docs/friends-cannot-join.md), also
  [in Indonesian](https://github.com/0xDxTz/gapura/blob/main/docs/friends-cannot-join.id.md).

**Templates**

- Each template says how far it was tested, in the new field `evidence`: it starts, it answers, test players joined, or people played. [Project status](https://github.com/0xDxTz/gapura/blob/main/docs/status.md#games)
  and the website show it. `verified` goes on working.

**Fixed**

- *Invite friends* no longer offers a message to send while a server is being installed or is suspended, and says why instead.

The [website](https://gapura.dxtz.dev) is new, too.

## 0.2.1 – 31 December 2026

Update by running the installer again; games keep running. **Recommended for everybody with a Bedrock server.**

**Easier for a first server**

- A new server gets the usual port of its game when that is free, for example 19132 for Minecraft: Bedrock Edition, which phones and consoles suggest. That holds as long as the
  node has its default range of ports, 25565 to 28564. **If you opened exactly that range in a firewall**, also allow the port of the new server, or set the range once more a
  little narrower: a range of your own is never left. Servers you have keep their ports.
- *Invite friends* also tells how to join: address and port for people on the same Wi-Fi and for friends elsewhere, each to copy, and what to press in Minecraft, Valheim,
  Terraria and other games. An address that only works at home is no longer offered to friends elsewhere. Below it is a list to go through when somebody cannot join.
- The page of a server says when it is ready, when Minecraft runs but does not answer on its port, and in plain words when it ended because the port is taken, the memory or
  disk is full, or the version of Java is wrong.
- Creating a server asks for less. Versions, limits and ports are folded away with values that fit, and the choice between Bedrock and Java Edition is explained.
- In Indonesian the descriptions of all games and the settings of the Minecraft servers are translated, too.

**Minecraft: Bedrock Edition for friends elsewhere**

- Behind a router, a Bedrock server has to be told its public address, or friends reach it and still do not get in. *Invite friends* now says so before you send anything, shows the
  address to enter and leads to the setting, and notices when the address at home has changed. It no longer says "Friends can connect" only because the port is open.
- Bedrock cannot be played through a relay, so that is not offered any more. For a server that uses one, the page says what helps instead.

**Fixed**

- Minecraft: Bedrock servers that said "Running" while nobody could join. This happened after a quick restart, because the game does not get its port back
  while the system still remembers earlier connections, and it does not say so. The panel itself caused such connections by asking for the number of
  players; it no longer leaves any. A start now waits until the port is free, up to a minute after somebody played, and the console says why. Servers you already have are
  fixed too, with their next start.
- The same for every other game that is given a port on which a Bedrock server was a moment ago: it failed with "Address already in use" and now waits too. Ordinary restarts
  are as quick as before. When another program has the port, the console says so at once.
- When a game says it is ready but does not listen on its port, the console and the panel say that nobody can join, instead of a green "Running". The public status page
  shows such a server as offline. Known for most games of the catalog; your own templates can say it with [`listens`](https://github.com/0xDxTz/gapura/blob/main/docs/templates.md#ports).
- The version of a Bedrock server is shown in *Invite friends* also when it is set to "latest".
- TShock installs also when GitHub has been asked too often from your address.

**Tested differently from now on.** A template used to count as working when its server said it was ready. Now programs that behave like players join Minecraft (Java and
Bedrock), Terraria, Luanti and Mumble, also after a quick restart, on another port and while the panel is updated.
[How far each game is tested](https://github.com/0xDxTz/gapura/blob/main/docs/status.md)

## 0.2.0 – 31 December 2026

Update by running the installer again; games keep running, and everything new that opens something is off until you turn it on. To go back to 0.1.1 later
you need a copy of the database from before, so make one first: `gapura backup-db FILE`.

**Windows and macOS**

- Gapura runs on **Windows** and **macOS**, to host a game for friends on the computer you have. Installers that need no administrator set it up.
  Minecraft works; games whose makers only offer a Linux server are listed as such. It is new there: tested automatically on Windows Server 2025
  and macOS 15, not yet at anybody's home. Games are not isolated there, and the panel says so. [Windows](https://github.com/0xDxTz/gapura/blob/main/docs/install.md#windows), [macOS](https://github.com/0xDxTz/gapura/blob/main/docs/install.md#macos).
- Templates name the systems they run on with `systems`. Without it that is Linux, so your own templates stay as they are.

**Friends from the internet**

- *Invite friends* on a server: a message to copy with address, game and version, in English or Indonesian, and what is known about reaching it. It only says that friends can
  connect after something from the internet got through.
- Nodes can open ports on the home router (UPnP or NAT-PMP) while a server runs, if an admin allows it, and recognise when the provider shares one address among customers.
- A [relay](https://github.com/0xDxTz/gapura/blob/main/docs/relay.md) for homes that cannot be reached: the panel on a rented machine, or `gapura relay` on one of its own. For TCP and UDP, off until you turn it on.
  Sleeping servers still wake. Tried with one real router and over one real connection; tell us how it goes with yours.

**Also new**

- An optional [Docker image](https://github.com/0xDxTz/gapura/blob/main/docs/install.md#docker-nas-unraid-casaos-and-mac) for machines without systemd.
- The panel speaks to people as *kamu* in Indonesian, like the page.

**Fixed**

- A sleeping server that woke in the same moment in which another one started could find its own port taken, and fail to start.

## 0.1.1 – 29 December 2026

Update by running the installer again; games keep running.

**Security**

- The installer says so when bubblewrap is installed but cannot work, as on a fresh Ubuntu 24.04. Until now only the panel did, and
  games ran without being isolated from your files. If you installed 0.1.0 without root, look at the page of your node: it says whether games
  are isolated. [How to fix it](https://github.com/0xDxTz/gapura/blob/main/docs/install.md#normal-user-or-root).

**Fixed**, most of it found by running a node on an arm64 server far away

- A restore that a restart of the node interrupts is reported as failed, and what it had unpacked is removed. Nobody was told before.
- A game that was moved between x86-64 and arm64 says that it needs to be reinstalled, instead of failing four times with "Exec format error".
- A node is given up after 60 seconds of silence instead of 30, so a move over a bad line is less likely to fail.
- The page of a node names the processor on arm64 too.
- A node that is started again at once no longer finds its own data directory in use.
- Emblems are no longer cropped on phones, long consoles open at the end, and the settings of some games no longer start as unsaved.

The repository is now called `gapura`; old links lead to it.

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
[Status](https://github.com/0xDxTz/gapura/blob/v0.1.0/README.md#status). There are no extensions, no sign-in with passkeys or OAuth, and
games share the network of their machine.
