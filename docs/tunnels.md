# Tunnels

When your provider shares one public address among many customers (carrier-grade NAT), nobody can connect to your home, whatever the router is told. First ask the
provider for a public address. If there is none, two things help: a [relay](relay.md) of your own on a small rented machine, or the tunnel of a company, which needs
no rented machine. This page is about the second, for Minecraft: Java Edition and other games over TCP or UDP. **Not for Bedrock Edition**, see [below](#minecraft-bedrock-edition).

```
friend ──▶ company (public address) ══ opened from home ══▶ its program on your computer ──▶ game on 127.0.0.1
```

Gapura has no part in it. You install the program of the company, and enter in Gapura the address it gives you.

> [!NOTE]
> We have not tried these services ourselves. The steps are from their own pages, read on 1 January 2027. Tell us if something is different now.

## What it costs

- **Trust.** All traffic passes through the company. It sees who plays from where and when, and can cut the connection. Java Edition encrypts what players send as long as
  *Check Minecraft accounts* is on; many other games do not. Its program runs on your computer, outside of the sandbox of the games, and may do what its user may.
- **Delay.** Every packet takes the way through one of its data centres. If that is on another continent, everybody notices. Look at the ping in the server list.
- **Addresses.** To the game every player comes from `127.0.0.1`. So never ban by address: that locks everybody out. Ban by name. Plugins that look up countries or block VPNs
  see nothing useful. The PROXY protocol that some services offer is not supported: with it on, the game refuses everybody who comes without it, at home too, and Gapura
  cannot count players any more.
- **Openness.** Anybody who knows the address can try to connect, as with an open port. Turn on *Only invited players*. Make a tunnel for the port of the game only, never for rcon, a
  web admin or the panel.

## playit.gg

The [free plan](https://playit.gg/pricing) has no time limit and asks for no card. It has 4 TCP and 4 UDP ports, and the address stays the same between sessions. The data centre is
chosen for you; choosing one costs money.

1. Install the program on the computer the server runs on, which is the node if the panel is elsewhere. For [Windows](https://playit.gg/download/windows) and
   [macOS](https://playit.gg/download/macos) there is a download. For [Linux](https://playit.gg/download/linux) the page names this command:

   ```sh
   curl -fsSL https://packages.playit.gg/install.sh | bash
   ```

   It runs a script of that company, so read it first if you like. The page lists packages and plain programs too.
2. Run `playit`, or open *Playit.gg* on Windows, and follow the link it shows to connect the computer to your account.
3. Under *Tunnels* on their site, choose the computer and *Minecraft Java*. **Check the port:** it has to be the one of your server in Gapura, which is not always 25565. Then *Create tunnel*, and
   *Copy address*.
4. The program has to run whenever friends play, also after a restart of the computer. On Linux, [their guide](https://playit.gg/support/host-247-with-playit/) uses
   `sudo systemctl enable playit`.

## ngrok

[Their page for Minecraft](https://ngrok.com/docs/using-ngrok-with/minecraft): `ngrok tcp 25565`, with the port of your server, prints an address such as `1.tcp.ngrok.io:12345`. The
free plan wants a credit or debit card on file, which is not charged, has a limited amount of traffic each month, and gives a **new address after every restart** of the program. You
then have to enter it again and send it to everybody. Only TCP.

## Enter the address in Gapura

Open *Invite friends* on the page of the server. Behind carrier-grade NAT, *Or use a tunnel* is among the steps and has a field for the address. It is always in the settings of the server too,
under *Ports*, as *Address for friends elsewhere*. Whoever may change the settings of the server may change it.

- Write it as the service shows it: `name.example.com:41234`, or `203.0.113.5:41234`, without `https://`.
- Without a port, Gapura adds the one of the server. If a Java tunnel gave you a name without a port and your server does not use 25565, write `:25565` after the name: Java Edition then finds the
  right port by itself, if the service has an entry for it in the DNS.
- Invitations, the list of servers and the public page of the server show this address from then on, also when a relay is turned on. The relay then still publishes the server; *Invite friends* says so, and an admin can stop it there.
- The address for people on the same Wi-Fi stays as it was.
- When the server moves to another node, the address stays. Move the program of the tunnel too.

The same field is for a proxy of your own, or a domain name for one server.

## Does it work?

Gapura cannot tell. Players from a tunnel look like the computer itself, so *Invite friends* never says that they can connect, only that it cannot check. And the panel does not
try an address that somebody typed, because that would let people make it connect to anything.

Ask one friend who is not on your Wi-Fi to join, or use a phone's mobile data for a computer. When nobody gets in:

1. Join from the same Wi-Fi first, with the address shown there. If that fails, it is not the tunnel.
2. Is the program of the tunnel running, and does the site of the company say that it is connected?
3. Does the tunnel lead to `127.0.0.1` and the port that Gapura shows for the server?
4. Does the address in the invitation match that of the company, port included?
5. "You are not white-listed" is good news: the tunnel works, and the name is missing on the list.

A [sleeping server](architecture.md#node-http-api-over-the-tunnel) wakes through a tunnel too, when somebody joins; the invitation says that the first try may fail. Because all visitors seem to be one
computer, it may ask somebody to join a second time before it starts.

## Minecraft: Bedrock Edition

An ordinary tunnel probably does not work. Since 1.26 the server [sends players on to addresses and a port of its own](relay.md#what-does-not-work), which a tunnel knows nothing about. Gapura
says so when you enter an address there. playit.gg describes [a way with a second program](https://playit.gg/support/minecraft-bedrock-nethernet/), WaterdogPE, in front of the server and calls
that kind of tunnel experimental. Gapura does not set that up. What works is a public address from the provider, or a server on a rented machine.
