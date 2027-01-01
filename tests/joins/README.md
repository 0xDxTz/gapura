# Joins

Tests that come into real game servers the way a player does. A line in a log that says "ready" is not proof: a server once said so without
having opened its port. They are a Go module of their own, so nothing they need is part of Gapura.

```sh
make joins TEST=Bedrock     # Java, JavaSleep, JavaRelay, Worlds, Velocity, Bedrock, BedrockRelay, PaperAfterBedrock, Terraria, TShock, Mumble, Luanti
```

It downloads the games, accepts [Minecraft's EULA](https://aka.ms/MinecraftEULA) for you, uses the ports 22590 to 22899 and a temporary directory, and
stops everything it started. On GitHub the workflow *Verify templates* runs the same (`everyday`), and `join` after each installation of a template.

| | |
|---|---|
| `players/` | The clients. *Joined* means: in the world and in the list of players, and heard by somebody else. For games that let nobody in without an account, the first packet of a connection. |
| `everyday_test.go` | Two friends play; the panel is updated under them; stop and start at once; another port; a second server on a port that was just used. |
| `java_test.go` | Also a sleeping server, `gapura relay`, and Velocity. |
| `worlds_test.go` | A world from before Minecraft 26.1 and one from after, from Vanilla and from Paper, becomes a new server of both: blocks in three dimensions, seed, spawn, things, version. |
| `bedrock_test.go` | Also a home router, the same Wi-Fi, and that it cannot be published through a relay. Those that need a second network (`BedrockRouter`, `BedrockHome`) only run as root on GitHub's machines. |
| `movein_test.go` | Three servers that were played on move here from a real Pterodactyl or Pelican with its real Wings. It needs root, Docker and a machine to throw away, so it runs in the workflow *Verify import*: `sudo .github/scripts/old-panel.sh pterodactyl old.json` installs the old panel, and `OLD_PANEL=old.json` names it to the test. |
| `join/` | `join -template valheim -port game=2456 -port query=2457` tries a server that runs already. |

A step that fails because of a bug that is known is shown as skipped, with `EXPECTED FAILURE`. Any other failure in it still counts.

Bedrock also wants UDP 7551, for its list of worlds in the network. Outside of CI the tests turn that off, because the port may belong to games of your own. The server
then does not tell how many are on, so that is not compared.

## Where the clients come from

- **Minecraft: Bedrock Edition**: [gophertunnel](https://github.com/Sandertv/gophertunnel) and [go-nethernet](https://github.com/df-mc/go-nethernet), MIT. They speak the
  way in that 1.26 brought: HTTP over TCP, then WebRTC over UDP. Without an Xbox account, so `online-mode` is off.
- **Minecraft: Java Edition**: our own. Mojang's server, downloaded from Mojang, writes down the numbers of its packets, so new versions mostly work on the day they come out.
  `online-mode` is off here too.
- **Terraria, Luanti, Mumble**, and the first packets of the others: our own, from public descriptions that the code names.

What these need in turn, all pinned in `go.sum`: MIT (`pion/*`, `df-mc/*`, `sandertv/*`), BSD-3-Clause (`golang.org/x/*`, `google/uuid`, `klauspost/compress`,
`go-gl/mathgl`, `wlynxg/anet`), Apache-2.0 (`coreos/go-oidc`, `go-jose/go-jose`), ISC (`coder/websocket`). No Node.js.
