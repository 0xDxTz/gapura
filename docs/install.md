# Install and operate

1. [One machine](#one-machine)
2. [Windows](#windows)
3. [macOS](#macos)
4. [Windows with WSL2](#windows-with-wsl2)
5. [Normal user or root?](#normal-user-or-root)
6. [Docker: NAS, Unraid, CasaOS and Mac](#docker-nas-unraid-casaos-and-mac)
7. [Settings](#settings)
8. [Adding a node](#adding-a-node)
9. [Friends from the internet](#friends-from-the-internet)
10. [HTTPS and reverse proxies](#https-and-reverse-proxies)
11. [Ports and firewall](#ports-and-firewall)
12. [Upgrade](#upgrade)
13. [Backup and restore](#backup-and-restore)
14. [Databases for servers](#databases-for-servers)
15. [Lost password, lost phone](#lost-password-lost-phone)
16. [Uninstall](#uninstall)
17. [Coming from Pterodactyl or Pelican](#coming-from-pterodactyl-or-pelican)
18. [Bringing a Minecraft world](bring-a-world.md)
19. [When something is wrong](#when-something-is-wrong)

> Gapura is an alpha. Everything here was tried as a normal user on Ubuntu 24.04. Installing, upgrading and removing it as root is tested
> automatically on Ubuntu 24.04 and 26.04; other distributions follow from their documentation only. Windows and macOS are tested automatically on
> Windows Server 2025 and on macOS 15 with Apple silicon, Minecraft included; nobody has used them at home for long yet. Please report what does not match.

## One machine

This is about Linux, where Gapura can do most: a VPS, a dedicated machine, a home server or a PC. For the others, see [Windows](#windows) and
[macOS](#macos).

You need Linux on x86-64 or arm64 with systemd, `curl`, and for an installation without root the package `bubblewrap`.

**With the installer**:

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh        # for your user
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sudo sh   # for the whole system
```

It downloads the program, checks its SHA-256, sets up a service and prints the address and the setup code. The script is short; read it
first if you like, and add `-s -- --dry-run` after `sh` to see what it would do. `-s -- --help` lists the options.

**From source**, with Go 1.26.12 or newer and Node.js 22 or newer:

```sh
git clone https://github.com/0xDxTz/gapura && cd gapura
make build
./bin/gapura serve
```

To make a service of it, run `make release-local`, serve the directory `dist/`, and point the installer at it:

```sh
python3 -m http.server --bind 127.0.0.1 --directory dist 8000 &
GAPURA_DOWNLOAD_URL=http://127.0.0.1:8000 sh packaging/install.sh
```

Then open the address and create the first account with the setup code. The code is new at every start until an account exists, and
always in the log: `journalctl --user -u gapura`, or `sudo journalctl -u gapura` for a system service.

**In a cloud, set the public address.** Most cloud machines only know their private address, so players would be shown the wrong one. Add
`-s -- --public-host play.example.com` (a name or an IP address) to the installer, or change it later in the panel under *Nodes*.

**Is the download genuine?** The checksum finds broken downloads. Releases also carry a signed statement that they were built from this
repository. With the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify gapura_linux_amd64.tar.gz --repo 0xDxTz/gapura
```

## Windows

For Windows 10 (1809 or newer) and Windows 11. Open PowerShell, not as administrator, and paste:

```powershell
irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1 | iex
```

It downloads the program for your user, checks its SHA-256, starts it and opens the panel in your browser with the setup code filled in. Choose a
name and a password, pick Minecraft, done. Afterwards *Gapura* is in the start menu.

To let it start whenever you sign in to Windows, and for the other options (`-PublicHost`, `-Version`, `-NoAutostart`, `-Uninstall`):

```powershell
& ([scriptblock]::Create((irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1))) -Autostart
```

**Without the installer**: download `gapura_windows_amd64.zip` from the [releases](https://github.com/0xDxTz/gapura/releases), unpack it and
double-click `gapura.exe`. The panel then runs as long as its window is open. The program is not signed, so Windows may warn about it; the page
says "More info", then "Run anyway".

What is different from Linux:

- **Games are not isolated.** They run as you and can read and change everything you can. Only run what you trust, add plugins from known
  sources, and give access to the panel only to people you trust: whoever can change a server's files can run programs on your computer.
- **Not every game.** Minecraft works, Java and Bedrock Edition. Most other templates install the Linux server of a game; the panel lists them
  under *Not for your machines*.
- **Games end when you sign out**, shut down or restart Windows. They are asked to save, but Windows gives them only a few seconds, so stop large
  worlds yourself first. Closing the window of the panel, or upgrading it, leaves games running. A computer that goes to sleep takes its games along.
- **The panel only answers on this computer.** To open it on your phone or for others in your network, set `GAPURA_LISTEN=:8420` in
  `%LocalAppData%\Gapura\gapura.env`, then run `gapura stop` and start it again.
- The memory limit is enforced, but counts what a game has reserved and not only what it uses, so it is a quarter (at least 256 MB) higher than you set.
- Templates are written for bash. On the first installation the panel downloads it with a few other tools from the
  [MSYS2](https://www.msys2.org) project, about 45 MB, into its own directory. Java comes the same way as on Linux.

| | |
|---|---|
| Program | `%LocalAppData%\Programs\Gapura` |
| Data, settings and log | `%LocalAppData%\Gapura`, `gapura.env` and `gapura.log` in it |
| Start and stop | `gapura start`, `gapura stop`, with the path of the program in front |

**Friends cannot join?** [Go through it step by step](friends-cannot-join.md). Look at the firewall early: when a game starts for the first time, Windows asks whether Java may use the network. Say yes for the kind of network you
are in. If the question never came or was answered with no, an administrator can allow `java.exe` in the Windows Defender Firewall. From the internet,
your router also has to pass the port of the game on to your computer; see [Ports and firewall](#ports-and-firewall).

## macOS

For Macs with Apple silicon or an Intel processor. In the Terminal:

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh
```

It sets up an agent that starts when you log in, prints the setup code and opens the panel. Use this instead of downloading the program with the
browser, because macOS blocks programs from there that are not signed.

What the [section about Windows](#windows) says about isolation and about friends who cannot join holds here too: games run as you, and the panel only answers on
this Mac unless you set `GAPURA_LISTEN=:8420`. Besides:

- Minecraft: Java Edition works. Most other games have no server for macOS, and the panel says so before you create one.
- macOS cannot limit memory and processor of a game. The memory you set is what the game is told to take.
- Java 8 and 11 are not made for Apple silicon in every version. If the panel says so: `softwareupdate --install-rosetta`.
- A Mac that sleeps takes its games along. `caffeinate -s` in a terminal keeps it awake while it is plugged in.

| | |
|---|---|
| Program | `~/.local/bin/gapura` |
| Data | `~/.local/share/gapura` |
| Settings | `~/.config/gapura/gapura.env` |
| Log | `~/Library/Logs/gapura.log` |
| Restart | `launchctl kickstart -k gui/$(id -u)/dev.dxtz.gapura` |

## Windows with WSL2

WSL2 is a real Linux inside of Windows. Take it if you want games isolated from your files, or a game that only has a Linux server. It needs
more setting up, and we have not tested it ourselves; tell us what does not match.

1. In PowerShell as administrator: `wsl --install -d Ubuntu`, restart, and open *Ubuntu* from the start menu.
2. Gapura needs systemd, which new installations have. If `systemctl --user status` fails, put these two lines into `/etc/wsl.conf` and run
   `wsl --shutdown` in PowerShell:

   ```ini
   [boot]
   systemd=true
   ```
3. Follow [One machine](#one-machine) inside of Ubuntu, including the package `bubblewrap`. Open the panel in Windows at `http://localhost:8420`.
4. Friends reach only Windows, not the Linux in it. On Windows 11 (22H2 or newer) both can share the network: put this into
   `%UserProfile%\.wslconfig`, run `wsl --shutdown`, and allow the port of the game in the Windows firewall.

   ```ini
   [wsl2]
   networkingMode=mirrored
   ```

Windows ends WSL2 a while after its last window is closed, and games with it. Keep a window of Ubuntu open. Leave the servers in the file system of
Linux: `/mnt/c` is slow and knows no Linux permissions.

## Normal user or root?

| | Normal user | Root |
|---|---|---|
| Program | `~/.local/bin/gapura` | `/usr/local/bin/gapura` |
| Data | `~/.local/share/gapura` | `/var/lib/gapura` |
| Settings | `~/.config/gapura/gapura.env` | `/etc/gapura/gapura.env` |
| Service | `systemctl --user … gapura` | `systemctl … gapura` |
| Isolation | `sandbox`: bubblewrap | `strong`: systemd sandbox |
| A game sees | its own directory, the programs of the system read-only | the same |
| A game runs as | you, inside the sandbox | a user id of its own for each server |
| If the sandbox had a hole | everything your user can read | only this one server |
| Memory and CPU limits | yes, if systemd passes them on to users; the panel says when not | yes |
| Ports below 1024 | no | for the panel |

In both cases the panel and a node are one process, and every game runs in its own unit named `gapura-<server id>.service`. Games never get
root. They share the network of the machine, so a game can reach whatever listens on `127.0.0.1`: put a password on such services. The disk
limit is checked before a start and while files are uploaded; a running game can exceed it, but then does not start again.

Look at your node under *Nodes*: it shows the isolation it really has. If it says `none`, games can read your files. The page says why.
Usual reasons:

- `bubblewrap` is not installed: `sudo apt install bubblewrap`, `sudo dnf install bubblewrap`, `sudo pacman -S bubblewrap`.
- Ubuntu 23.10 and newer restrict what bubblewrap needs. A profile that allows it is in a package:

  ```sh
  sudo apt install apparmor-profiles
  sudo ln -s /usr/share/apparmor/extra-profiles/bwrap-userns-restrict /etc/apparmor.d/
  sudo systemctl reload apparmor
  ```

Restart Gapura afterwards. For a normal user, also make sure that your services survive a logout, or games stop with your session; the
installer does this: `loginctl enable-linger`.

Do not switch an existing installation between the two by copying the data. Files then belong to the wrong user.

## Docker: NAS, Unraid, CasaOS and Mac

On Linux, take the installer above: it isolates games better and updates without stopping them. The image is for machines where that does not work, such as
a NAS, or where everything runs in Docker anyway.

> Tried so far: x86-64 on Ubuntu 24.04, with Luanti and Minecraft (Paper). Not yet: arm64, a NAS, Unraid, CasaOS, Docker Desktop on a Mac, and games
> from Steam.

**What you give up.** All games run in one container, as one user, next to the panel itself:

- **Games are not isolated from each other or from the panel.** A malicious plugin, or anybody who may change the files of one server, can read
  all other servers and the panel's database with its key, and so take over the panel. Only let people in whom you would trust with all of it. The container does keep
  them away from the rest of the machine: it is not privileged, runs as user id 1000, and does not get the Docker socket.
- **The memory and processor limits of a server are not enforced.** Set `mem_limit` for the whole container instead.
- **An update stops the games**, because it replaces the container. They save their worlds first and start again afterwards.
- **Every port has to be published.** New servers can only use the range you chose.

The page of the node says the first two as well. Its advice to install bubblewrap does not help in a container.

**The image** is at `ghcr.io/0xdxtz/gapura`, for x86-64 and ARM64. `compose.yaml` fetches it by itself. To build your own, you need Docker, Go and Node.js:

```sh
make release-local
docker build -t gapura -f packaging/docker/Dockerfile .
echo GAPURA_IMAGE=gapura >>packaging/docker/.env
```

**Start it** with [compose.yaml](../packaging/docker/compose.yaml) and the address players use for this machine:

```sh
cd packaging/docker
echo GAPURA_PUBLIC_HOST=192.168.1.20 >>.env
docker compose up -d
docker compose logs          # shows the setup code
```

Open `http://192.168.1.20:8420`, not the address in the log: the container only knows its own. Then open *Nodes* and set the range of ports to
25565–25584, the one that is published. For more servers, widen both.

**Data** is in the volume `gapura`, at `/data`. To use a directory instead, write `- /mnt/user/appdata/gapura:/data`, and give the directory to the user the container
runs as. That is `1000:1000`; with a line such as `user: "99:100"` it is another one. If the log says `permission denied`, the two do not fit.

**Settings** are environment variables, as [below](#settings). **Commands** run inside: `docker compose exec gapura gapura admin reset-password NAME`.

**Stopping** gives every game up to two minutes to save its world (`stop_grace_period`). `docker stop` without the compose file waits only ten seconds, so
add `--time 120`. **To update**, run `docker compose pull && docker compose up -d`.

**Only a node:** `docker run -d gapura node --panel https://panel.example.com --token TOKEN`, with a volume for `/data` and the ports of the games.

## Settings

Every flag of `gapura serve --help` can be set in the settings file. `--public-url` becomes `GAPURA_PUBLIC_URL`:

```sh
GAPURA_PUBLIC_URL=https://panel.example.com
GAPURA_SFTP_LISTEN=:2222
```

Apply with `systemctl --user restart gapura`, or `sudo systemctl restart gapura`. Games keep running.

The installer replaces the unit file when you upgrade. Put your own changes into a drop-in: `systemctl --user edit gapura`. The system service
may write only to `/var/lib/gapura`; if you move the data with `GAPURA_DATA`, add `ReadWritePaths=/your/directory` there.

## Adding a node

A node is another machine that runs games for your panel. It connects to the panel, not the other way round, so for this it needs no
domain, no certificate and no open port. That works behind a home router, and behind carrier-grade NAT.

1. In the panel, open *Nodes*, choose *Add node*, and enter the address players use for that machine. The panel shows a token once.
2. On the machine:

   ```sh
   curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sudo sh -s -- --node --panel https://panel.example.com --token TOKEN
   ```

   Leave out `sudo` to run it as a normal user. From source: `./bin/gapura node --panel https://panel.example.com --token TOKEN`.
3. The node appears as online. Its settings are in `node.env`, next to where `gapura.env` would be.

**Players still have to reach the game.** Only the management goes through the connection to the panel. How they do is the
[next chapter](#friends-from-the-internet).

The panel address should be `https`, because the token travels over it. Plain `http` is accepted only for private addresses (also Tailscale's), unless you
add `--insecure`. If a token leaks, create a new one on the page of the node; the old one stops working at once.

While the panel cannot be reached, a node keeps its games running, restarts crashed ones and starts them after a reboot.

A machine runs either the panel or a node; a [relay](relay.md) can run beside them if their ports differ. Do you want a panel that runs no games itself? Set `GAPURA_NO_LOCAL_NODE=true`.

## Friends from the internet

> Somebody cannot get in? [My friends cannot join](friends-cannot-join.md) goes through everything in order, also in [Indonesian](friends-cannot-join.id.md).

*Invite friends*, next to the address of a server, shows how to join: the address for people on the same Wi-Fi and the one for everybody else, what to press in the
game, a message to send, and a list to go through when somebody cannot get in. It says what is known about reaching the server. "Friends can connect" only
appears after somebody or something got through from the internet. Otherwise it says that nobody has tried, or what is in the way and what helps.

**Minecraft: Bedrock Edition behind a router** needs one thing more: enter the public address of the router as *Public IP address* in the settings of the server, and restart
it. Otherwise friends reach the server but do not get in. *Invite friends* shows the address, and says when it has changed.

**On a rented machine** with a public address, enter that address under *Nodes* and allow the ports in the firewall. That is all.

**At home**, the router keeps strangers out, and friends too. Two ways lead through it:

- **Let Gapura ask the router.** Turn on *Open ports on the router automatically* on the page of the node. It uses UPnP or NAT-PMP, which the router has
  to offer; many do, some have it turned off. Off until you allow it, Gapura then opens the ports that players need, and never those for rcon, telnet or a web
  admin. They are renewed while the server runs or sleeps and closed when it stops. If the machine loses power, the router closes them within the
  hour. (Routers without time limits keep them until the node runs again.)
- **Forward the ports by hand** in the settings of the router, then enter your public address or a dynamic DNS name under *Nodes*.

Opening a port means that anybody on the internet can try to connect. Use a whitelist or a password. For Minecraft, *Invite friends* says what the server was last set to: to let in
anybody with the address, or only invited players, whose names you add first.

**When the provider shares addresses** (carrier-grade NAT, common on mobile connections and with many providers), neither helps, because the router has no
public address itself. Gapura sees that in the address the router reports and tells you, without asking anybody else. Many providers give you a public IPv4
address when you ask. If not, a [relay](relay.md) helps: a small rented machine that passes players on. If your panel runs on such a machine already, it can be
the relay. Without a rented machine there is the [tunnel](tunnels.md) of a company, for all but Minecraft: Bedrock Edition; enter its address in the settings of the
server as *Address for friends elsewhere*.

Only IPv4 is handled. A home address changes from time to time; the panel then shows the new one if it may ask the router.

## HTTPS and reverse proxies

Use HTTPS as soon as the panel is reachable from the internet. There are two ways.

**With a certificate you already have:**

```sh
GAPURA_LISTEN=:443
GAPURA_TLS_CERT=/etc/gapura/fullchain.pem
GAPURA_TLS_KEY=/etc/gapura/privkey.pem
GAPURA_PUBLIC_URL=https://panel.example.com
```

The panel reads them at the start, so restart it after a renewal. The system service cannot see `/home` and `/root`; keep them elsewhere.

**Behind Caddy or nginx**, let the panel listen on a unix socket:

```sh
GAPURA_LISTEN=unix:/run/gapura/panel.sock
GAPURA_PUBLIC_URL=https://panel.example.com
```

Why not `127.0.0.1`? The panel needs to know who is calling, for limits on sign-in attempts and the activity log. The proxy tells it in
`X-Forwarded-For`, and the panel must only believe the proxy. But games reach `127.0.0.1` too and could claim to be anyone. A sandboxed game
cannot open the socket. Over the socket the panel believes the proxy without further settings.

The proxy needs permission to open the socket, which only the user and group of the panel have. For the system service, give the panel the group
of the proxy (`www-data` for nginx on Debian and Ubuntu, `caddy` for Caddy) with `sudo systemctl edit gapura`:

```ini
[Service]
Group=www-data
```

For a panel that runs as a normal user, create a directory that hands the group down:

```sh
echo 'd /run/gapura 2750 YOUR_USER www-data' | sudo tee /etc/tmpfiles.d/gapura.conf
sudo systemd-tmpfiles --create /etc/tmpfiles.d/gapura.conf
```

**Caddy** gets the certificate by itself. WebSockets, live updates and large uploads need no settings:

```
panel.example.com {
	reverse_proxy unix//run/gapura/panel.sock
}
```

**nginx:**

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      '';
}

server {
    listen 443 ssl;
    server_name panel.example.com;
    ssl_certificate     /etc/letsencrypt/live/panel.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/panel.example.com/privkey.pem;

    client_max_body_size 0;                 # the panel checks the limits of each server

    location / {
        proxy_pass http://unix:/run/gapura/panel.sock;
        proxy_http_version 1.1;
        proxy_set_header Host              $http_host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade           $http_upgrade;       # console and nodes use WebSockets
        proxy_set_header Connection        $connection_upgrade;
        proxy_request_buffering off;        # uploads go straight through
        proxy_buffering off;                # so do live updates and downloads
        proxy_read_timeout 1h;
    }
}
```

**A proxy on another machine** connects over the network. Name its address, and nothing broader: `GAPURA_TRUSTED_PROXY=10.0.0.5`. If you must use
`127.0.0.1` on the same machine, `GAPURA_TRUSTED_PROXY=127.0.0.1` works too, but then a game can fake the address of a visitor.
Without this setting everyone behind the proxy counts as one visitor, and the log says so once.

SFTP does not go through the web proxy. It has its own port and its own encryption.

## Ports and firewall

| Port | Where | For |
|---|---|---|
| 8420 TCP | panel | web interface, API and nodes; with a proxy, 443 instead and this one closed |
| 2022 TCP | panel | SFTP to the files of all servers, also those on nodes |
| 25565–28564 TCP and UDP | every machine with games | default range for new servers; each node can have another one |
| the game's usual port | every machine with games | such as 19132 for Minecraft: Bedrock Edition, 2456–2458 for Valheim, 7777 for Terraria |
| 30000–30099 TCP and UDP | panel, if it is a [relay](relay.md) | players of nodes that cannot be reached; you choose the range |
| 8421 TCP, 25565–25664 TCP and UDP | `gapura relay` | nodes at home, and their players |

A node needs nothing else open. With `ufw`, on a machine with panel and games:

```sh
sudo ufw allow 443/tcp
sudo ufw allow 2022/tcp
sudo ufw allow 25565:28564/tcp
sudo ufw allow 25565:28564/udp
sudo ufw allow 19132             # for Minecraft: Bedrock Edition; TCP and UDP
```

As long as a node has the default range, a new server gets the usual port of its game when that is free, also outside of the range, because that is
where players and their programs look for it. Set a range of your own under *Nodes*, and new servers stay inside it.

You can also open only the ports of the servers you have. Gapura never changes the firewall. It can
[ask a home router](#friends-from-the-internet) to open ports when you allow it.

## Upgrade

Read the [changelog](../CHANGELOG.md), make a [copy of the database](#backup-and-restore), then run the installer again the same way, on the panel
first and then on the nodes. It keeps settings and data, and games keep running. The panel shows when a node runs another version.

From source, move the new program into place. Copying over a running one fails with "Text file busy":

```sh
git pull && make build
mv bin/gapura ~/.local/bin/gapura && systemctl --user restart gapura
```

A new version may change the database, and an older one then refuses to open it. To go back, restore the copy and install the old version with
`--version`.

## Backup and restore

The backups you make in the panel hold the files of one server. They stay on its node, where a broken disk takes them along,
unless you [set up a bucket](#backups-in-a-bucket).
The rest is in the data directory:

| Path | What | If it is lost |
|---|---|---|
| `panel/gapura.db` | accounts, servers, schedules, settings | everything about the panel |
| `panel/instance.key` | unlocks the secrets in the database: two-factor codes, webhook secrets, Telegram bot tokens, passwords of database hosts and databases, keys of the backup storage and of imports, relay codes | enter all of them again |
| `panel/ssh_host_ed25519` | identity of the SFTP server | SFTP programs warn once |
| `node/servers`, `node/volumes` | what each server is, and its files | the games |
| `node/backups` | the backups made in the panel | |
| `node/runtimes`, `node/run` | downloads and temporary files | nothing |

The database can be copied while the panel runs. Do not copy `gapura.db` with `cp` instead; changes may still be in the files next to it.

```sh
gapura backup-db ~/gapura-$(date +%F).db
cp ~/.local/share/gapura/panel/instance.key ~/gapura-instance.key
```

For the system service, run it as root: `sudo gapura backup-db /root/gapura.db`. Keep the key as safe as the database.

**Restore the panel**, also on a new machine, before its first start or while it is stopped:

```sh
systemctl --user stop gapura
mkdir -p -m 700 ~/.local/share/gapura/panel
rm -f ~/.local/share/gapura/panel/gapura.db-wal ~/.local/share/gapura/panel/gapura.db-shm
cp ~/gapura-2026-12-29.db ~/.local/share/gapura/panel/gapura.db
cp ~/gapura-instance.key  ~/.local/share/gapura/panel/instance.key
systemctl --user start gapura
```

**Move everything** to another machine: stop all servers in the panel, stop Gapura, copy the whole data directory, start it there. With root, use
`sudo rsync -a --numeric-ids`, because each server has a user id of its own. Then correct the public host under *Nodes*.

### Backups in a bucket

Any storage that speaks the S3 protocol works. As an admin, enter it under the backup storage of the admin area; the test writes,
reads and deletes a small object. New backups then go there if you make it the default, also those of schedules. Backups you already have stay on
their nodes.

| | Endpoint | Region | Path style |
|---|---|---|---|
| AWS S3 | `https://s3.eu-central-1.amazonaws.com` | `eu-central-1` | off |
| Cloudflare R2 | `https://ACCOUNT_ID.r2.cloudflarestorage.com` | `auto` | on or off |
| MinIO | `https://minio.example.com` | `us-east-1`, unless you set another | on |
| Backblaze B2 | `https://s3.REGION.backblazeb2.com`, as shown with the bucket | the `REGION` in it | on or off |

Make a private bucket and a key only for Gapura. It needs to read, write and delete objects in this bucket, and nothing else:

- **AWS**: a user with this policy.

  ```json
  {
    "Version": "2012-10-17",
    "Statement": [
      { "Effect": "Allow", "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject", "s3:AbortMultipartUpload"],
        "Resource": "arn:aws:s3:::BUCKET/*" },
      { "Effect": "Allow", "Action": ["s3:ListBucket", "s3:ListBucketMultipartUploads"], "Resource": "arn:aws:s3:::BUCKET" }
    ]
  }
  ```
- **R2**: an API token with *Object Read & Write*, limited to the bucket.
- **MinIO**: an access key with the policy above; it understands the same format.

The key stays in the panel, encrypted. Nodes send the data directly to the bucket, and browsers download from it, so all of them must reach the
endpoint under the same name. A bucket in your own network is fine as long as that is true.

**Unfinished uploads** take up space that most storages do not show. Gapura removes its own, but not when it is gone for good in the middle
of one. On AWS and Backblaze, add a lifecycle rule that aborts incomplete multipart uploads after 7 days. Not less: a large server on a slow line takes
its time. R2 has this rule from the start, and MinIO cleans up by itself (`stale_uploads_expiry` in its `api` settings).

If the bucket keeps **old versions** (Backblaze does by default), deleted backups go on taking up space. Choose *Keep only the last version* there,
or keep them on purpose as a protection against mistakes.

## Databases for servers

Some plugins want a MySQL database. Gapura does not run a database server, but makes databases on one that you have. Tested are
MySQL 8.0 and 8.4, and MariaDB 10.11 and 11.8. Add it as an admin under *Settings*, *Databases*. The form shows the two lines of SQL that create the account for the panel; run them there:

```sql
CREATE USER 'gapura'@'%' IDENTIFIED BY 'a long password';
GRANT ALL PRIVILEGES ON *.* TO 'gapura'@'%' WITH GRANT OPTION;
```

The account may do everything on that database server, so better give Gapura one of its own. The panel stores the password encrypted. The panel and all nodes must
reach the server: many installations listen only on `127.0.0.1` until you change `bind-address`. Then let the firewall admit only your panel and nodes.
Afterwards, people create databases on the page of their server, as many as their quota allows.

**"Access denied" although the password is right?** An older or self-made MariaDB may have *anonymous users*, accounts with an empty name. For a login
from the same machine they win over `'gapura'@'%'`, because their host is more exact. The same happens to the databases of games on that machine.
Look for them and remove them:

```sql
SELECT User, Host FROM mysql.user WHERE User = '';
DROP USER ''@'localhost';          -- one line for each host that the first command showed
```

`mariadb-secure-installation` offers the same as its question about anonymous users.

## Lost password, lost phone

```sh
gapura admin reset-password NAME      # prints a new password, ends all sessions
gapura admin disable-2fa NAME
gapura admin create --username NAME --email you@example.com
```

Run them as the user the panel runs as, so with `sudo` for the system service. The panel may keep running. With another data directory, add
`--data DIRECTORY` before the name.

## Uninstall

```sh
sh install.sh --uninstall             # with sudo if you installed with it; --dry-run shows what it does
```

This stops the games properly, then removes the program and the service. Data and settings stay, and it prints where they are.

On Windows run the installer with `-Uninstall`, see [Windows](#windows).

By hand on Linux: `systemctl --user disable --now gapura`, `systemctl --user stop gapura.slice` (this stops all games), delete the unit file
`~/.config/systemd/user/gapura.service` and the program. For the system service the same without `--user`, in `/etc/systemd/system`.

## Coming from Pterodactyl or Pelican

Gapura can bring users, servers, eggs and files over from a running panel: Pterodactyl 1.x and 2.0, and Pelican 1.0. The old panel is only read,
with one exception: for each server a temporary archive of its files is made there, downloaded and deleted again. So you can try it with one
server, and go on using the old panel until you are sure.

> Tested automatically with fresh installations of Pterodactyl 1.15.3 and 2.0.0 and of Pelican 1.0.1, each with its real node, Wings, on the same machine as Gapura: three
> Minecraft servers with Paper moved with every file unchanged, and test clients found their world again. [How far that goes](status.md#import). No installation that
> was in use for months, and no other game, was tried yet. Keep the old panel until each server has run here, and please report what does not work.

**1. Make two keys in the old panel**, as an administrator:

- an *application* key, in the admin area under *Application API*, with read permission for everything;
- a *client* key, in your own account under *API Credentials*. It is needed for the files.

**2. Make a plan.** As an admin here, start an import, then enter the address of the old panel and both keys. The panel looks at everything and shows
what it found. Nothing is changed yet, on either side. For each server it proposes a template: one from the catalog when the egg is clearly the same
software, otherwise the server's own egg, converted. You can choose another one, and the node it goes to. Read the warnings; they name what does
not come along.

**3. Stop the servers you want to move**, on the old panel. A running one can be copied too, but its files may change while they are packed.

**4. Run it.** Two servers are brought over at a time. One that fails does not stop the others: solve what it says and run it again. The old server needs
free disk space for its archive, so raise its limit there if it is almost full. The keys are stored encrypted and forgotten when everything has worked,
when you cancel, or after a week. Delete them on the old panel as well when you are done.

**5. Hand it over.** New accounts have no usable password. Make a password link for each person under *Users*. Then start the servers and give your
players the new address.

What comes along: accounts (name and email address, without extra rights and without permission to create servers), server names, limits, settings, start
commands, all files, and the original ports where they are free. Someone whose email address is already known here keeps their account. A server that was
suspended stays suspended. (Pterodactyl hands out no files of a suspended server, so lift the suspension there while you copy.) An accepted Minecraft EULA only comes along when the old server shows that it was accepted; otherwise the owner
has to accept it here.

Three things are different afterwards. Empty folders do not come along from Pterodactyl, because its Wings does not pack them. Of the permissions of a file only
stays whether it is a program. And a Minecraft server is set to the version that it really has, even if the old panel says *latest*: a world is converted for good when a newer version
opens it, so reinstalling gets the same version again until you choose another one.

That version is read from the server's own jar, which says it for Paper, Purpur and most of their relatives, and for Vanilla since 1.14. When it cannot be read, the import says so, and the first
reinstall that keeps the files asks you: enter the version it has, or accept the one in the settings. If the jar did not come along at all, the server stays suspended with the reason, and no other version
is fetched in its place.

What you have to do again:

| | |
|---|---|
| Databases | The panel can create them, but not copy what is in them. Add a MariaDB or MySQL host under the database hosts of the admin area, create a database for the server, and copy the contents by hand: `mysqldump` on the old side, `mysql` on the new one. Then put the new address, name and password into the plugin's settings. |
| Members | Invite the people who had access to a server again, under *Members*. |
| Schedules | Set them up again. The plan says how many each server had. |
| Old backups | They stay on the old panel. Download those you want to keep. |
| API keys, SSH keys, two-factor codes | Everybody sets up their own again. |

**Without a client key**, or when the old panel is gone, copy the files yourself. Create the server here with the same version and settings and stop it,
stop the old one too, and then on the old node:

```sh
cd /var/lib/pterodactyl/volumes/SERVER_UUID
sftp -P 2022 NAME.SERVER_ID@panel.example.com
sftp> put -r * .
```

The user name is under *Files*, *SFTP* of the new server. You can sign in with an SSH key that you added to your account, with the password of
your account, or with an API key. With two-factor sign-in the first and the last are the practical ones. For a large world, one archive is faster: upload it in
the file manager and extract it there. An egg alone can be imported under *Templates*: [importing eggs](templates.md#importing-pterodactyl-and-pelican-eggs).

Both panels can run on the same machine if their ports differ. SFTP uses 2022 in both, so set `GAPURA_SFTP_LISTEN` to another one. A game port that the old
server still uses cannot be used here at the same time, so stop the old server before you start the new one.

## When something is wrong

| You see | Try |
|---|---|
| The service does not start | `journalctl --user -u gapura -n 50`, or `sudo journalctl -u gapura -n 50` |
| "belongs to user id …" | You ran an `admin` command as a different user than the panel |
| Players cannot join, the panel says running | *Invite friends* on the page of the server says what is in the way; [step by step](friends-cannot-join.md) |
| Sign-in fails behind a proxy | The proxy must pass on `Host` and `X-Forwarded-Proto` as above |
| "SteamCMD is a 32-bit program" in the console | Run the command it shows, as an administrator |
| A node says "the panel does not know this token" | Create a new token on the page of the node and put it into `node.env` |
| The database server says "Access denied" | Compare the password, then look for [anonymous users](#databases-for-servers) |
| A server is killed when it gets busy | Its memory limit is too low; the console says so |

**Still stuck? Report it.** *Report a problem* writes a text for an [issue](https://github.com/0xDxTz/gapura/issues/new?template=bug.yml): in the panel it is the button with the
lifebuoy above the console of a server, and in the menu on the page of a node. When the panel does not start, run

```sh
gapura report                  # as the user who runs Gapura; sudo gapura report for a system service
gapura report --server NAME    # about this server, instead of the one that failed last
```

On Windows that is `& "$env:LOCALAPPDATA\Programs\Gapura\gapura.exe" report` in PowerShell, and with Docker `docker compose exec gapura gapura report`. Add `--data DIRECTORY` if your data is not in
the usual place. The command works without the panel and changes nothing.

The text says which version and system you have, how games are isolated, what state the server is in, how it ended and why, and what is known about reaching it. It holds no names, no
addresses, no paths, no values of settings, no lines of the console and no error messages; what an error was about is one word from a fixed list, or `other`. Read it before you paste it.
If lines of the console explain the problem, add them yourself, without names, addresses and passwords.

It worked, or you gave up? [Tell how it went](https://github.com/0xDxTz/gapura/issues/new?template=install.yml), both help.
