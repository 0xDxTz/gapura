# Relay

Some homes cannot be reached from the internet, whatever the router is told: the provider shares one public address among many customers. A relay
is a machine with a public address that players connect to. It passes them on through a connection that the machine at home opened itself.

```
player ──▶ relay (public address) ══ TLS, opened from home ══▶ node ──▶ game on 127.0.0.1
```

If your router can open a port, do that instead: it costs nothing and adds no delay. *Invite friends* on the page of a server says which way fits. Do you not want to rent a
machine? The [tunnel](tunnels.md) of a company does something similar, and everything passes through that company.

**Not for Minecraft: Bedrock Edition.** Its server sends players on to addresses of its own, which a relay cannot pass on, so Gapura does not offer it there. What remains is
an open port on the router, a public address from the provider, or a server on a rented machine.

## Set it up

**The panel runs on a rented machine, the node at home.** The panel is the relay.

1. As an admin, open *Settings*, *Relay*: turn it on, enter the address for players, and choose ports. A host name has to lead to this machine directly,
   not through a proxy for websites such as Cloudflare's.
2. Let those ports through the firewall, TCP and UDP, also in the web console of the provider if it has one: `sudo ufw allow 30000:30099/tcp` and the same with `/udp`.
3. On the page of the server: *Invite friends*, *Publish through the relay*.

The link has the encryption of the panel's address, so use `https`.

**The panel is at home too.** Then a rented machine runs only the relay. It needs no domain, no certificate and hardly any memory:

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sudo sh -s -- --relay --public-host 203.0.113.5
sudo ufw allow 8421/tcp && sudo ufw allow 25565:25664/tcp && sudo ufw allow 25565:25664/udp
sudo gapura relay add living-room
```

The last command prints a code. Enter it in the panel on the page of the node, under *Relay*, then publish the server as above. `gapura relay list` shows who
may use the relay, `gapura relay revoke NAME` ends it within seconds. Settings are in `/etc/gapura/relay.env`; `gapura relay --help` lists them.

A node with a code uses that relay, all others the panel's. Only admins can publish a server, and only the ports that players need go out: never rcon, telnet or a
web admin.

## What it costs

- **Distance.** Every packet takes the way through the relay. Choose one near the players or near the home. The program itself adds about 0.1 ms.
- **Traffic.** Everything passes through the relay twice, in and out. Hosts measure [mostly less than 1 Mbit/s for each player of
  Minecraft](https://zap-hosting.com/en/advice/minecraft-server-at-home-or-rented), and more for a moment when a world loads. The limit is 100 Mbit/s for each node, unless you
  change it.
- **UDP waits.** The link is TCP. When a packet is lost on the way, all that comes after it waits until it was sent again, about one round trip, for all players of that link. Over
  a simulated line of 40 ms with 1% of its packets lost, 7 of 100 game packets came more than 25 ms late, mostly by that round trip, and none was lost. With a direct connection 1 of 100 is
  lost and nothing waits. On a good line there is no difference. When the line is too slow, the oldest packets are dropped instead of piling up. QUIC would not have the waiting; it would
  add a large dependency, and some networks block it.
- **Real addresses.** The game sees each player under a stand-in address of its own machine (`127.64.0.0` to `127.127.255.255`), always the same one for the same player.
  Bans by address and limits for each address therefore still mean one person. (Where the system does not have these addresses, as on macOS, everybody comes from `127.0.0.1`: then ban by
  name only.) Plugins that look up a country, or block VPNs, see nothing useful. The logs of node and relay say which address is whose. The PROXY protocol, which
  would hand the real address to the game, is not supported: with it switched on, games refuse every connection without it, among them those at home and the player count of the panel.

| Measured on one laptop, i5-11400H, limited to two cores; lines are simulated | |
|---|---|
| Added to a round trip, TCP / UDP | 0.08 ms / 0.09 ms in the middle, 0.17 ms at the 99th percentile |
| Throughput, both directions at the same time | 137 MB/s each way, with one or eight players |
| Over a line with 40 ms round trip | 3.3 MB/s each way for one connection, 25 MB/s for eight |
| While a backup leaves home over a 20 Mbit/s line | 72 ms round trip; 400 ms if both shared one connection |
| Memory of an idle relay | 5 MB |

`go test -run '^$' -bench . ./internal/relay` measures the first three again. The last but one is why the relay has a connection of its own, also when it is the panel's.

## What does not work

**Minecraft: Bedrock Edition.** Since 1.26 its server names the addresses and the port number for the game itself, and those are the ones at home, not the relay's. It also listens
for UDP on every address of the machine but `127.0.0.1`, which is where the node passes players on. Phones find the server in their list and then cannot join. Open the port on
the router instead, and enter the public address as *Public IP address* in the settings of the server.

## Names instead of numbers

`gapura relay --domain play.example.com` gives every home a name, with one DNS record for all of them: `*.play.example.com` pointing to the relay. Minecraft: Java Edition
servers then share port 25565, because the client says which name it was given: `survival.budi.play.example.com`, without a number. Other games do not say that. They get
`budi.play.example.com` and a port. SRV records would hide the port for Java too, but need a record for each server and access to the DNS.

## Threat model

What there is to protect: the home network behind the node, the machine of the relay, the players, and everybody else on the internet, who could be attacked *through* a relay.

| Who | wants | What stands in the way |
|---|---|---|
| **Stranger on the internet** | a link of their own, to receive players or offer something | A link needs a token of 256 random bits: that of a node, or one from `gapura relay add`. Without one the answer is 401. |
| | the relay as an open proxy | There is no message for it. Neither side can ask the other to connect to an address, and players reach nothing but published ports. |
| | the home network | A connection to a public port ends at one port of one game on `127.0.0.1` of the node. |
| | to fill up relay or home | For each address (a /64 for IPv6): 16 connections, 40 new ones at once and 5 a second after that. For each link: 200 players, 100 Mbit/s, small buffers. For all: 4096. Who has not shown a token: 512 connections, 16 from one address, 10 seconds to say something. |
| **Somebody on the way** | to read or change what passes, or to steal the token | `gapura relay`: TLS 1.3 with the key of the relay pinned in the code, so nobody else can answer in its place, with whatever certificate. The panel: the certificate of its address; plain `http` only to private addresses. What the player and the relay exchange is as safe as the game makes it, as with a direct connection. |
| **The relay's machine in the wrong hands** | the home network | The node decides alone. The relay names an offer (`<server>/<port name>`), never a host or port; the node looks up whether that server wants a relay, runs, and has that port for players. It answers nothing else on this connection: not the API of the node, not files. The node tries whether the public address that the relay reports works, but only if that is on the internet. |
| | the players | It sees their addresses and, if the game does not encrypt, what they do. It can cut or change connections and claim any address for a player. Use a relay you trust as much as your provider. |
| **Somebody with a token of `gapura relay`** | more than their share | 20 ports from the range, never below 1024, and the limits above. They can publish what they like on those ports, so give codes to people you know. The log names the token behind each port and connection. |
| **A node of the panel in the wrong hands** | public ports for something else | The panel compares each offer with its database: the server is on this node, an admin published it, the number is right, the port is for players. When that ends, the port closes, whatever the node says. |
| **Somebody who reads the disk** | a token | The relay stores SHA-256 of tokens, the panel keeps codes encrypted with `instance.key`. On the node the code is readable (mode 0600), as is its token for the panel. |
| **A game with a hole** | the relay | Nothing new: it is on the network of the node anyway, and the link accepts no connections. |

**What remains.**

- A published game is as open as with a forwarded port. Whitelists, passwords and updates matter just as much.
- Games believe that `127.0.0.1` is the machine itself, and some trust it more. A stand-in address is a loopback address too. Only ports for players are published for that reason; do not
  publish a game whose main port allows more to local connections.
- UDP has no proof of the sender. Somebody can ask a game server for its status in the name of a victim, who then gets the answer, as with every game server on the internet. The
  most a victim gets this way is the traffic limit of the link. Somebody who forges many senders can also take all 200 places of a home, for 90 seconds each; nobody new gets in meanwhile.
- A large attack fills the line of the relay before any limit counts. That needs protection by the provider. The home stays reachable for its owner, which is better than an attack
  on the home itself.
- Who holds a link can still use it for up to two seconds after its token was revoked on `gapura relay`; a token of the panel ends at once.
- A dead line is noticed after 60 seconds of silence. Until then players wait.

Where the code is: `internal/relay` (both sides), `internal/node/relays.go` (what the node offers and where it leads), `internal/panel/nodes/relay.go` (what the panel allows).
