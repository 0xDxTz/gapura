# Install and operate

1. [One machine](#one-machine)
2. [Normal user or root?](#normal-user-or-root)
3. [Settings](#settings)
4. [Adding a node](#adding-a-node)
5. [HTTPS and reverse proxies](#https-and-reverse-proxies)
6. [Ports and firewall](#ports-and-firewall)
7. [Upgrade](#upgrade)
8. [Backup and restore](#backup-and-restore)
9. [Databases for servers](#databases-for-servers)
10. [Lost password, lost phone](#lost-password-lost-phone)
11. [Uninstall](#uninstall)
12. [Coming from Pterodactyl or Pelican](#coming-from-pterodactyl-or-pelican)
13. [When something is wrong](#when-something-is-wrong)

> Gapura is an alpha. Everything here was tried as a normal user on Ubuntu 24.04. Installing, upgrading and removing it as root is tested
> automatically on Ubuntu 24.04 and 26.04; other distributions follow from their documentation only. Please report what does not match.

## One machine

You need Linux on x86-64 or arm64 with systemd, `curl`, and for an installation without root the package `bubblewrap`.

**With the installer**, once there is a release:

```sh
curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sh        # for your user
curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sudo sh   # for the whole system
```

It downloads the program, checks its SHA-256, sets up a service and prints the address and the setup code. The script is short; read it
first if you like, and add `-s -- --dry-run` after `sh` to see what it would do. `-s -- --help` lists the options.

**From source**, with Go 1.26.12 or newer and Node.js 22 or newer:

```sh
git clone https://github.com/0xDxTz/game-panel gapura && cd gapura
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
gh attestation verify gapura_linux_amd64.tar.gz --repo 0xDxTz/game-panel
```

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
   curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sudo sh -s -- --node --panel https://panel.example.com --token TOKEN
   ```

   Leave out `sudo` to run it as a normal user. From source: `./bin/gapura node --panel https://panel.example.com --token TOKEN`.
3. The node appears as online. Its settings are in `node.env`, next to where `gapura.env` would be.

**Players still have to reach the game.** Only the management goes through the connection to the panel. On a home network, forward the port
of the server in the router, or use a VPN or tunnel service for games. The *public host* of the node is what the panel shows to players.

The panel address should be `https`, because the token travels over it. Plain `http` is accepted only for private addresses (also Tailscale's), unless you
add `--insecure`. If a token leaks, create a new one on the page of the node; the old one stops working at once.

While the panel cannot be reached, a node keeps its games running, restarts crashed ones and starts them after a reboot.

A machine runs either the panel or a node. Do you want a panel that runs no games itself? Set `GAPURA_NO_LOCAL_NODE=true`.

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

A node needs nothing else open. With `ufw`, on a machine with panel and games:

```sh
sudo ufw allow 443/tcp
sudo ufw allow 2022/tcp
sudo ufw allow 25565:28564/tcp
sudo ufw allow 25565:28564/udp
```

You can also open only the ports of the servers you have. Gapura never changes the firewall.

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
| `panel/instance.key` | unlocks the secrets in the database: two-factor codes, webhook secrets, Telegram bot tokens, passwords of database hosts and databases, keys of the backup storage and of imports | enter all of them again |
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

By hand: `systemctl --user disable --now gapura`, `systemctl --user stop gapura.slice` (this stops all games), delete the unit file
`~/.config/systemd/user/gapura.service` and the program. For the system service the same without `--user`, in `/etc/systemd/system`.

## Coming from Pterodactyl or Pelican

Gapura can bring users, servers, eggs and files over from a running panel: Pterodactyl 1.x and 2.0, and Pelican 1.0. The old panel is only read,
with one exception: for each server a temporary archive of its files is made there, downloaded and deleted again. So you can try it with one
server, and go on using the old panel until you are sure.

> The import was tried against the panels themselves, Pterodactyl 1.15.3 and 2.0.0 and Pelican 1.0.1, but with a stand-in for their node, Wings, and
> on small installations. Keep the old panel until each server has run here, and please report what does not work.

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
| Players cannot join, the panel says running | Firewall, port forwarding, and the public host under *Nodes* |
| Sign-in fails behind a proxy | The proxy must pass on `Host` and `X-Forwarded-Proto` as above |
| "SteamCMD is a 32-bit program" in the console | Run the command it shows, as an administrator |
| A node says "the panel does not know this token" | Create a new token on the page of the node and put it into `node.env` |
| The database server says "Access denied" | Compare the password, then look for [anonymous users](#databases-for-servers) |
| A server is killed when it gets busy | Its memory limit is too low; the console says so |

Still stuck? Open an [issue](https://github.com/0xDxTz/game-panel/issues) with the version, the log and what the node shows about its isolation.
