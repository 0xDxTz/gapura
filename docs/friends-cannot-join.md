# My friends cannot join

[Bahasa Indonesia](friends-cannot-join.id.md)

Go from top to bottom and stop at the first thing that is wrong. *Invite friends* on the page of your server checks part of this for you, and shows
the address, what to press in the game, and what is in the way.

## 1. Does it work on the same Wi-Fi?

Let somebody in your home join first, with the address under *Same Wi-Fi*. Their device has to be on the same network: no mobile data, no guest Wi-Fi, no VPN.

- **Nobody gets in at home either:** the trouble is in steps 2 to 5, or the firewall (step 6). Leave the router alone.
- **It works at home, but not for a friend elsewhere:** the server is fine, and that is all you know. Your friend may still have the wrong address, another edition or version, or no permission. Go through
  steps 3, 4 and 5 with them, and only then to the firewall and the router (steps 6 to 8).

Do not test the address for friends elsewhere from your own Wi-Fi. Some routers refuse that, although it works from outside. Use a phone on mobile data
for a game that runs on phones, or ask one friend.

## 2. Is the server up?

Its page should say *Running*. That means the game said it is ready, not that somebody can reach it. If it stops again, the console says why. A computer that sleeps takes the
server along.

## 3. Address and port

- Friends elsewhere need the address under *Somewhere else*. One that begins with `192.168.`, `10.` or `172.16.` to `172.31.` only works in your home.
- The number after the colon is the port. Minecraft on a phone has a field of its own for it, and the number already in there may be the wrong one.
- Most home connections get a new address from time to time. If it worked last week, look whether it has changed.

## 4. Edition and version

- **Java Edition and Bedrock Edition do not play together** by themselves. Java runs on computers. Bedrock runs on phones, tablets, consoles and as “Minecraft for Windows”. Each needs
  its own kind of server.
- **Xbox, PlayStation and Switch** have no field for an address. Join from a phone, a tablet or Windows.
- **The version has to match.** After an update of the game, reinstall the server under *Settings* to update it too; its world stays. Make a backup first.
- With mods, players often need the same mods.

## 5. Are they allowed in?

An invitation tells how to join. It does not give permission.

- **Minecraft:** when *Only invited players* is on, add each of them in the console: `whitelist add NAME` for Java, `allowlist add NAME` for Bedrock. When it is off, which is how new servers
  begin, everybody who has the address gets in. Turn it on before you open a server to the internet.
- **Account:** with *Check Minecraft accounts* or *Check Xbox accounts* on, they have to be signed in with their own account.
- **Other games** may ask for the password in the settings of the server.
- Perhaps all places are taken, or the player was banned.

**What does the game say to your friend?** When it names the version, the list of invited players, the account or a password, they have reached the server: the answer is in step 4 or 5, and
firewall and router are fine. When it only says that the server does not answer, and steps 3 to 5 are right, go on.

## 6. Firewall

The computer with the server has to let the game through, and Gapura never changes its firewall.

- **Windows** asks when a game starts for the first time. If it did not, or the answer was no, allow the program in the Windows Defender Firewall; for Minecraft: Java Edition it is `java.exe`.
  Look also whether Windows treats your Wi-Fi as a public network.
- **Linux:** [which ports, and how with `ufw`](install.md#ports-and-firewall).
- **A rented machine** often has a second firewall on the website of the provider. It has no home router: enter its public address under *Nodes*, and you are done here.

Minecraft: Bedrock Edition needs TCP **and** UDP on its port.

## 7. Router

At home the router keeps everybody out until it is told otherwise. Under *Invite friends*, let Gapura open the ports, which needs UPnP or NAT-PMP in the router. Or forward them by hand, to
the computer with the server. [More about both](install.md#friends-from-the-internet)

**Bedrock Edition needs one thing more:** the public address of your router as *Public IP address* in the settings of the server, then a restart. Otherwise friends reach the
server and still do not get in.

## 8. When the router has no public address either

Many providers, and nearly all mobile ones, share one public address among many customers. This is called carrier-grade NAT (CGNAT). Opening ports does not help then. *Invite friends* says so when
the router reports it. You can also compare: if the router shows another internet address (“WAN IP”) than a website that tells you yours, you are behind it, or behind a second router.

What is left, simplest first:

| | Java Edition | Bedrock Edition |
|---|---|---|
| **Ask the provider for a public IPv4 address.** Free with some, a fee with others | yes | yes |
| **[A tunnel](tunnels.md)**, a service of somebody else that passes players on | yes | no |
| **[A relay of your own](relay.md)**, on a rented machine with a public address, which may cost money | yes | no |
| **The server itself on a rented machine**, [connected as a node](install.md#adding-a-node) | yes | yes |

Bedrock sends players on to addresses of its own, and a relay cannot pass that on. [Why](relay.md#what-does-not-work). For other games see
[what we have tested](status.md#games).

## Still stuck?

Open an [issue](https://github.com/0xDxTz/gapura/issues) with the game, its version, the system of the computer, the step where it ends, and what the game says to your friend. Leave out addresses and names.
