# Architecture

One Go binary, `gapura`, plays every part:

| Command | Part |
|---|---|
| `gapura serve` | Panel **and** a built-in local node. The default; one process, zero configuration. |
| `gapura serve --no-local-node` | Panel only. |
| `gapura node --panel URL --token T` | A remote node. Dials **out** to the panel; needs no open port, domain or certificate, so it works behind NAT/CGNAT. |
| `gapura relay` | A machine with a public address that passes players on to nodes at home. Knows no panel. See [relay.md](relay.md). |
| `gapura report` | Describes a problem for an issue, from the files alone. Takes no lock, opens no database, writes nothing. |
| `gapura shim` | Internal. Parent process of one game server. |

```
browser ──HTTP/SSE/WS──▶ panel ──HTTP over tunnel──▶ node ──unix socket──▶ shim ──pipes/pty──▶ game
sftp client ──SSH──────▶ panel ──────┘ (local node: in-memory pipe)
```

## Principles

1. **Games outlive us.** Restarting or upgrading panel or node never stops a game. The shim owns
   stdin/stdout, keeps recent console lines and performs graceful stop; nodes re-attach to it.
2. **The node is self-sufficient.** It persists each `nodeapi.ServerSpec`; autostart and crash
   restart work while the panel is away.
3. **Docker is not required.** Isolation comes from the kernel through systemd and bubblewrap.
   What a machine can really offer is reported as `isolation` and shown to the admin, never assumed.
4. **Everything in the UI is in the API**, with the same permissions.
5. **Small.** stdlib `net/http`, no ORM, no web framework, no Redis, no queue worker. A new
   dependency needs a reason in the pull request.

## Packages and dependency direction

```
cmd/gapura            wiring and CLI only
internal/api          public JSON types                       (imports template)
internal/nodeapi      panel ⇄ node types                      (imports api, template)
internal/template     template format, catalog, egg importer  (imports platform)
internal/platform     what differs between Linux, macOS and Windows (imports nothing internal)
internal/tunnel       yamux over WebSocket                    (imports nothing internal)
internal/relay        both sides of a relay, `gapura relay`   (imports tunnel)
internal/report       the text for an issue, and the words for errors (imports api, nodeapi, template, platform)
internal/netguard     refuses connections to private addresses (imports nothing internal)
internal/panel/core   interfaces between panel packages       (imports api)
internal/panel/httpx  handler helpers      internal/panel/store   SQLite
internal/panel/auth        users, sessions, API keys, TOTP, middleware
internal/panel/nodes       node registry, tunnel hub, node client, events intake
internal/panel/servers     servers, members, files/backup proxying, realtime
internal/panel/activity    audit log       internal/panel/webhooks   delivery
internal/panel/addons      plugins and mods from Modrinth and Hangar
internal/panel/schedules   cron            internal/panel/templates  template API
internal/panel/databases   MySQL and MariaDB databases for servers
internal/panel/imports     users, servers and files from Pterodactyl or Pelican
internal/panel/worlds      a new server with a world that somebody already has
internal/panel/sftpgw      SSH/SFTP gateway
internal/panel/sshkeys     SSH keys of accounts, for the gateway
internal/panel/status      public status pages and badges
internal/panel             New(): wires all of the above into one http.Handler
internal/node              manager, HTTP API, stats, install, query, runtimes
internal/node/driver       systemd-system, systemd-user, process
internal/node/shim         shim process and its client
internal/node/sleep        answers on the port of a sleeping server
internal/node/portmap      asks the home router to open ports
internal/node/files        file API         internal/node/backup   backups
internal/node/sftpd        SFTP subsystem on a byte stream
templates/                 catalog YAML, embedded
web/                       Svelte UI, web/dist embedded
```
`internal/panel/**` and `internal/node/**` never import each other.

## Data directory

`--data` / `GAPURA_DATA`; default `/var/lib/gapura` as root, else `~/.local/share/gapura`; `%LocalAppData%\Gapura` on Windows.

```
panel/gapura.db   panel/instance.key   panel/ssh_host_ed25519
panel/worlds/<user id>/{world.zip,world.json}   an uploaded world, a day at most
node/servers/<id>/{spec.json,state.json}     never visible to games
node/volumes/<id>/                           the server directory (what users see)
node/run/<id>/{shim.sock,shim.lock,shim.json,exit.json,console.log}   private to node and shim
node/backups/<server id>/<backup id>.tar.zst
node/runtimes/{java-21,steamcmd,shell-…,tools}/   read-only to games
node/settings.json   node/router.json        what the panel allows; what is open on the router
```

## macOS and Windows

The same program, without the isolation. What a system does in its own way is in files that end in `_linux.go`, `_darwin.go` or
`_windows.go`, and the rest does not know about it.

| | Linux | macOS | Windows |
|---|---|---|---|
| A game belongs to | a cgroup, or its shim | a process group | a job object, which ends with its shim |
| Stop without a command | the signal of the template | the same | Ctrl+C on a hidden console |
| Memory limit | cgroup | none | job object, on reserved memory |
| Node ⇄ shim | unix socket | the same, path of 103 characters at most | the same, 107 characters |
| Scripts of templates | `/bin/bash`, `/bin/sh` | the same, with GNU-like checksum programs in front | bash and coreutils of MSYS2, pinned by checksum |
| Restore with wipe | exchanges two directories at once | the same | in two steps; an interrupted one is taken back at the next start |

Nodes say what they are (`NodeInfo.system`), templates what they run on (`systems`), and the panel only brings together what fits. A server
cannot move to a node with another system: what is installed is made for one.

On Windows a name can mean more than a file: `volume.CheckName` refuses drives, streams, devices and endings that Windows drops, before
`os.Root` keeps everything else inside, junctions included.

## Panel HTTP API

Auth: cookie `gapura_session` (HttpOnly, SameSite=Lax, Secure on https) or `Authorization: Bearer gpk_…`.
An API key acts as its user, except that it cannot manage credentials: only GET /api/account works under
/api/account and /api/auth, and it cannot create or change admin accounts.
Cookie-authenticated requests other than GET/HEAD, and WebSocket upgrades, must have a same-origin
`Origin`/`Sec-Fetch-Site`. Errors are `api.Error`. "Page" = `?cursor=&limit=` returning `api.Page`.
In brackets: required server permission. Lists return bare JSON arrays unless marked Page.

```
public
GET    /healthz
GET    /api/bootstrap                         → Bootstrap
POST   /api/setup            SetupRequest     → User (signs in)
POST   /api/auth/login       LoginRequest     → User; 401 code totp_required
GET    /api/node/tunnel                       WebSocket, Authorization: Bearer <node token>
GET    /api/node/relay                        the same, a second connection for players; 403 while the relay is off
GET    /metrics                               Prometheus, Authorization: Bearer <--metrics-token>; 404 without that flag

account
POST   /api/auth/logout                       → 204
GET    /api/account                           → User
PATCH  /api/account          UpdateUserRequest (username, email only) → User
POST   /api/account/password ChangePasswordRequest → 204, ends other sessions
POST   /api/account/totp     → TOTPSetup      POST /api/account/totp/enable TOTPEnableRequest → RecoveryCodes
POST   /api/account/totp/disable TOTPDisableRequest → 204
GET    /api/account/sessions → []Session      DELETE /api/account/sessions/{sid} → 204
GET    /api/account/keys     → []APIKey       POST … CreateAPIKeyRequest → CreatedAPIKey   DELETE …/{kid}
GET    /api/overview         → Overview (only servers the caller can see)
GET    /api/events           SSE of Frame (only servers the caller can see; node frames: admin)

admin
GET/POST /api/users          []User / CreateUserRequest → User     GET/PATCH/DELETE /api/users/{uid}
GET/POST /api/nodes          []Node / CreateNodeRequest → NodeJoin
GET/PATCH/DELETE /api/nodes/{nid}             DELETE refuses while servers exist
POST   /api/nodes/{nid}/token → NodeJoin      rotates the token
GET/PUT /api/relay           Relay            the panel as a relay
GET    /api/report?node=     → Report         text for an issue about the panel and one node, by default the built-in one
GET    /api/activity         Page[Activity]
GET/POST /api/webhooks       []Webhook / SaveWebhookRequest → CreatedWebhook
PATCH/DELETE /api/webhooks/{wid}  (PATCH takes SaveWebhookRequest)   POST /api/webhooks/{wid}/test → Webhook
POST   /api/templates/import ImportTemplateRequest → ImportTemplateResult    DELETE /api/templates/{tid}

any signed-in user
GET    /api/templates        → []TemplateSummary     GET /api/templates/{tid} → template.Template
GET    /api/placements       → []Node (id, name, public_host, online, memory only) nodes the caller may create on
GET    /api/servers          → []Server ("?all=1": admin sees everyone's)
POST   /api/servers          CreateServerRequest → ServerDetail    admin, or quota.servers > 0
GET    /api/world            → World             what the caller uploaded to start a server with, and how far that is
PUT    /api/world            a zip, streamed, with Content-Length → World with a preview; 400 says why it cannot be used, 409 that there is no room. Replaces the last one
POST   /api/world/server     BringWorldRequest → World, 202; progress with GET; 409 for another revision    as for creating a server
DELETE /api/world?revision=  → 204               cancels an upload or a run, otherwise deletes the zip; 409 when it is another revision by now

one server
GET    /api/servers/{id}                      → ServerDetail       [any]
PATCH  /api/servers/{id}     UpdateServerRequest → ServerDetail    [settings.write]
          public_address: where players elsewhere connect, for a tunnel or a proxy; shown, never connected to
DELETE /api/servers/{id}                      → 204                owner or admin
          node offline → 204 too; the panel notes the id and has the node delete it on the next connection
POST   /api/servers/{id}/power     PowerRequest     → 202          [power]
POST   /api/servers/{id}/command   CommandRequest   → 202          [console.write]
POST   /api/servers/{id}/reinstall ReinstallRequest → 202          [settings.write]
          409 version_unknown while ServerDetail has an unknown_version and the files stay, unless it says the version or accepts an update
GET    /api/servers/{id}/ws        WebSocket of Frame              [console.read; console.write to send]
GET    /api/servers/{id}/activity  Page[Activity]                  [activity.read]
GET    /api/servers/{id}/invite    → Invite: the address for friends, and what is known about reaching it   [any]
POST   /api/servers/{id}/invite/check → Invite; the panel tries the address itself, at most every 10 s. 409 unless `checkable`   [any]
GET    /api/servers/{id}/report    → Report: text for an issue; without admin rights only about this server   [console.read]
GET/POST /api/servers/{id}/members []Member / SaveMemberRequest    [members.manage]
PATCH/DELETE /api/servers/{id}/members/{uid}
   (nobody can grant a permission they do not hold)
   ServerDetail: start and variables are empty without settings.read or settings.write; secret values without settings.write
GET    /api/servers/{id}/files?path=           → FileList          [files.read]
GET    /api/servers/{id}/files/content?path=   raw bytes; &download=1 for attachment (dir → .tar.gz) [files.read]
PUT    /api/servers/{id}/files/content?path=   raw body, streamed, creates parents → FileEntry  [files.write]
          If-Unmodified-Since-Ms: <modified ms> → 409 conflict when the file changed meanwhile
POST   /api/servers/{id}/files/ops FileOp      → 204               [files.write]
GET/POST /api/servers/{id}/backups []Backup / CreateBackupRequest → Backup   [backups.read / write]
PATCH/DELETE /api/servers/{id}/backups/{bid}  UpdateBackupRequest            [backups.write]
GET    /api/servers/{id}/backups/{bid}/download  streamed .tar.zst           [backups.read]
POST   /api/servers/{id}/backups/{bid}/restore RestoreBackupRequest → 202, server must be offline [backups.write]
GET/POST /api/servers/{id}/schedules []Schedule / SaveScheduleRequest → Schedule [schedules.read / write]
PUT/DELETE /api/servers/{id}/schedules/{sid}   POST …/{sid}/run → 202
   (a schedule step needs the permission of its action from whoever saves it; the schedule belongs to the server and
   keeps running after that person loses access)
```
more, public
GET    /api/public/status/{slug}              → PublicStatus; …/badge.svg is a small picture of it; cached 10 s, rate limited
GET    /api/auth/password-link?token=         → PasswordLinkInfo
POST   /api/auth/password-link UsePasswordLinkRequest → 204, ends all sessions of the account

more, account
GET/POST /api/account/ssh-keys                []SSHKey / CreateSSHKeyRequest → SSHKey     DELETE …/{kid}   (for SFTP)

more, admin
POST   /api/users/{uid}/password-link         → PasswordLink (24 h, once)
GET/PUT/DELETE /api/backup-storage            BackupStorage / SaveBackupStorageRequest → BackupStorage; DELETE refuses while backups are there
POST   /api/backup-storage/test SaveBackupStorageRequest → 204   writes, reads and deletes a small object
GET/POST /api/database-hosts                  []DatabaseHost / SaveDatabaseHostRequest → DatabaseHost
PATCH/DELETE /api/database-hosts/{hid}        (PATCH takes SaveDatabaseHostRequest; both create and drop a test database; DELETE refuses while in use)
POST   /api/servers/{id}/transfer TransferRequest → 202, server must be offline    DELETE cancels or dismisses a failed one
GET/POST /api/imports                         []Import / CreateImportRequest → Import (planned; nothing is changed yet)
GET/DELETE /api/imports/{iid}                 DELETE cancels and forgets the credentials    POST …/{iid}/run RunImportRequest → 202
          DELETE stops one that runs (→ cancelled) and removes any other from the list; both forget the keys. "failed" keeps them for
          another run, a week at most; "done" and "cancelled" are final

more, one server
GET/POST /api/servers/{id}/databases          DatabaseList / CreateDatabaseRequest → Database   [databases.read / write]
DELETE /api/servers/{id}/databases/{did}      POST …/{did}/password → Database (new password)   [databases.write]
GET    /api/servers/{id}/addons               → AddonList; ?updates=1 also looks for newer versions   [files.read]
GET    /api/servers/{id}/addons/search?q=&source=&sort=&cursor=  → Page[AddonProject]            [files.read]
GET    /api/servers/{id}/addons/projects/{source}/{pid} → AddonProjectDetail                    [files.read]
POST   /api/servers/{id}/addons InstallAddonRequest → AddonChange (with required dependencies)  [files.write]
PATCH/DELETE /api/servers/{id}/addons/{aid}   UpdateAddonRequest → AddonChange / 204            [files.write]
GET    /api/addon-icons/{key}                 pictures of projects, fetched and cached by the panel, any signed-in user

`{sid}` = session or schedule id. Anything else under `/api/` is a JSON 404; every other path serves
the UI (`index.html` fallback, hashed assets immutable-cached).

## Node HTTP API (over the tunnel)

The tunnel authenticates, so there is no auth header here. Errors are `api.Error`.

```
GET  /v1/info → nodeapi.Info          GET /v1/events → NDJSON of nodeapi.Event
GET  /v1/report?server={id} → nodeapi.Report: how the last run ended, for problem reports; older nodes answer 404
POST /v1/sync SyncRequest → SyncResponse
PUT  /v1/settings NodeSettings → 204, also part of a sync; kept by the node
PUT  /v1/servers/{id} ServerSpec → ServerStatus      DELETE /v1/servers/{id}  kills, deletes files + backups
POST /v1/servers/{id}/install InstallRequest → 202
POST /v1/servers/{id}/power   api.PowerRequest → 202 (409 when it makes no sense in this state;
     "kill" also cancels an installation)
POST /v1/servers/{id}/command api.CommandRequest → 202
GET  /v1/servers/{id}/console WebSocket of api.Frame (hello, line, install, state)
GET  /v1/servers/{id}/files · GET|PUT …/files/content · POST …/files/ops      as in the panel API
POST /v1/servers/{id}/backups BackupRequest → 202 (result arrives as an event)
GET|DELETE /v1/servers/{id}/backups/{bid}    POST …/{bid}/restore RestoreRequest → 202 (a "restore" event ends it)
     HEAD tells how a backup whose event was missed ended: 200 with ETag "<sha256>" and Content-Length,
     409 while it is being made, 404 when it failed; one that was uploaded sends its event again and is 409 until
     the panel confirms with DELETE
PUT  /v1/servers/{id}/backups/{bid}?sha256=  body = a finished backup that moves along with a server → 204
POST /v1/servers/{id}/files/fetch FetchRequest → api.FileEntry; https only, checked against its hash, never to private addresses,
     only from the file servers of Modrinth and Hangar; nothing is overwritten unless `replace` names it
POST /v1/servers/{id}/files/hash HashRequest → HashResponse; to recognise add-ons that were uploaded by hand
POST /v1/servers/{id}/files/unpack body tar.gz → UnpackResult; extracted as it arrives, over what is there (imports)
POST /v1/servers/{id}/world?import= body tar.gz of plain files → {}; unpacked beside its place, then renamed: all of it or nothing. 409 when one of
     its folders is there already. Only nodes with `worlds` in their info
GET  /v1/servers/{id}/world → WorldState, to ask after an interruption
POST /v1/servers/{id}/restore RestoreFromURLRequest → 202 (ends with a restore event); with the archive of a moving
     server as body (Content-Type application/zstd, ?sha256=, ?world= the WorldState of the old node) → 204 when it is unpacked and verified
GET  /v1/servers/{id}/allow-list → AllowList: whether a Minecraft server was last set to let in only listed players
GET  /v1/servers/{id}/sftp?read_only=1  WebSocket, binary messages = SFTP byte stream
```

A server's status also says what a person has to know while it does not run, and all of it survives a restart of
the panel: `busy` (`"restore"` while a backup is put back; it cannot start then), `restart_at` (the next try after a
crash; without it there is none) and, in `stats`, how much is on disk as last measured. `busy` travels with every
state, in `api.Server` and in the `state` and `hello` frames. A backup that rotation or a person deleted is told to
open pages as `backup_deleted`.

Names of servers, nodes, schedules, backups, webhooks and API keys are one line of at most 64 characters in any script,
without the invisible characters that reorder text (`httpx.CleanName`).

How a run ends decides what follows. Stopped through the API, or by itself with exit code 0: `offline`,
and it stays that way. By itself with another code or a signal, or with any code before it was ready:
`crashed`, and restarted a few times with growing delays when `crash_restart` is set.

Running does not mean that anybody can join. Before every launch the node opens the ports of the server itself for a moment (`internal/node/ports.go`), the way the game
will: with `SO_REUSEADDR`, or without it when the template says `Port.must_be_free`. On Linux, connections that have just ended (`TIME_WAIT`) block a port unless both the
listener they belonged to and the new one set that option. So a restart of Java waits for nothing, but Java on a port that Bedrock had a moment ago does. The state is
`starting` meanwhile. After three minutes, or at once when a running program has the port, the start fails instead of going on, because some games would run without a
listener and look healthy; `crash_restart` tries again. That is only so for what players need; other ports are mentioned on the console.

`Port.listens` makes the node check, once the game says it is ready, that something listens there: in the tables of the kernel on Linux, by connecting on macOS and Windows, where UDP
cannot be checked. If nothing does for 30 seconds, the status carries `closed_port` until it does, and it travels like `busy`. Servers keep the template
they were created with, except for these two: the panel takes them from its catalog.

With `sleep_minutes` set, a Minecraft: Java Edition server on which nobody was for that long is stopped and
becomes `sleeping`. "Nobody" is only a fresh answer of zero; when the server does not tell, it stays up, and
console commands count as activity. The node then answers server lists on the game's port, and starts the
server when a player logs in; pings, also those of proxies, never wake it. When the server has a whitelist, only
names on it and operators wake it. Those names are not verified while it sleeps: anybody can claim one and
cause a start, but not get in, because the server itself checks them after it started. The panel hears the
name as `woken_by`, for the activity. For files and
backups a sleeping server is a stopped one. It stays asleep over a node restart and a reboot. Stop makes it
`offline`, turning sleep off starts it. Before a restore or a transfer it must be stopped, or a player could
wake it halfway.

### How players get in

`Invite` is one verdict from many facts (`judge` in `internal/panel/servers/invite.go`, a pure function). Its rule: never call a server reachable
without proof. There are two kinds, and both last a day, because home connections change their address:

- **joined**: the node saw an established TCP connection from a public address on the port of the game. It reads that from the tables of the
  kernel, on Linux only; UDP leaves no such trace.
- **checked**: the panel connected to the address itself. That only counts when the panel stands outside, so it needs a node that calls from a
  public address, a panel with another one, and private addresses of the two that do not look like the same network.

An admin can let a node open ports on the router (`Node.open_ports`, off by default). The node keeps that setting, so it works without the panel.
`portmap` prefers NAT-PMP, then UPnP IGD. It opens the ports for which `Template.PlayerProtocol` says yes while a server runs, is about to restart after a
crash, or sleeps. Leases last an hour and are renewed every 15 minutes, which also brings them back after a restart of the router. A node that stops leaves
them open, because its games go on; what it opened is in `node/router.json`, so that the next start can close what is no longer needed. A port
that leads to another device is left alone and reported.

The router is not trusted: it is only ever the default gateway, answers of others are dropped, addresses in its answers must be its own, redirects are
not followed, sizes and times are limited, and its texts are never shown. The external address it reports tells CGNAT (`100.64.0.0/10`) and double NAT
(other private ranges) apart from a public one without asking a third party.

With `ServerSpec.relay` players come through a relay instead: the one in `NodeSettings.relay_code`, else the panel's. [relay.md](relay.md) has its costs and
threat model. The node (`internal/node/relays.go`) opens a connection of its own for it, answers three routes on it (`internal/relay/relay.go`) and nothing of its API, and
connects to the public port once by itself, as a player would: when that arrives from a public address, the way is proven, and when it does not, the firewall of the relay
is the likely reason. For a sleeping server the connection is handed to the listener directly, with the real address of the player.

A server can have an address of its own (`public_address`, way `custom`), for a [tunnel](tunnels.md) or a reverse proxy. It wins over router and relay. Whoever may write the
settings may set it: they decide what runs on the server and on its public page anyway, and it costs nobody anything, unlike a relay. It can therefore come from
people who are no admins, so the panel neither connects to it nor looks it up, and accepts only `host`, `host:port` and `[IPv6]:port`, because it ends up in a message that people paste.
It is never proven: a tunnel brings players in from `127.0.0.1`, which is no proof, and who came straight from the internet proves another way. The only exception is an address that is
exactly the one the panel found by itself. A relay that is on stays on next to it: `beside_relay` says so, and the dialog lets an admin stop it.

Whether there is a list of invited players is asked of the node, not read from the variable: `whitelist on` in the game changes `server.properties`, and the setting stays as it was. While the
game runs its file counts, before a start also what that start would write. The answer, "on" or "off", is what the server was last set to and no promise about who gets in: in Bedrock Edition `allowlist on` and
`allowlist off` in the console leave no trace in the file, so there it may be out of date either way.

### Backups in object storage

An admin sets up one S3-compatible bucket (`internal/panel/storage`, a small Signature V4 client). The panel starts the
multipart upload and sends the node presigned addresses for its parts, valid for seven days. The node packs straight into
the parts, holding two of them in memory (16 MiB each; larger only for servers of more than about 75 GB) and nothing on
disk, and reports their ETags. The panel completes the upload. The node keeps that report until the panel confirms it, so
a panel that restarts at the wrong moment completes the backup later. Restoring streams from a presigned address, resumes
broken connections, and swaps files only after the checksum matched; downloads are redirected to an address that is valid
for five minutes. Nobody but the panel ever has the keys.

Whatever must leave the bucket is first written to the table `object_trash`: by a trigger when a backup's row goes, also
together with its server, and when an upload fails. The panel works through it at once and tries again every ten minutes.

### Moving a server

`internal/panel/servers/transfer.go`. The server is marked as moving (`ServerSpec.moving`): on both nodes it cannot start
and nobody else can touch its files, open SFTP sessions included. The old node packs it, the panel streams the archive and
the backups that are on the node to the new one, which verifies every checksum, and one transaction switches node and
ports. Then the old copy is deleted. So backups on the node move along and stay usable; those in the bucket need not move.
A backup that was missing or damaged on the old node does not hold the server there: it is marked as failed, and the
activity counts it as `backups_lost`. The old node needs free disk space for the archive.

Any failure before the switch, a restart of the panel or a lost node included, leaves the server on its old node, ready to
start, with the transfer `failed` and the reason. What had arrived on the other node is deleted at once or when that node
connects. In the frame `transfer`, a cancelled transfer has the state `cancelled` once and is then gone.

### Problem reports

People paste them in public, so `internal/report` is an allow list and not a filter: every line is put in on purpose, and every value is a number, a word of a fixed set, or a name that
comes with Gapura, such as a template of the catalog and its settings. Errors of systems, games and scripts can hold anything, so they never get in. The package maps them to words like
`port-in-use`, and to `other` when it does not know them; a new error worth telling apart needs a line in `reasons.go`. The same holds for what a node says, which may be broken or in
the wrong hands. A test fills every field with a secret and looks for it in the text.

The node notes in `state.json` how each run ended (`ended`), with the word for what the console said, and what the ports were like around the last start (`started`), so no
console line has to travel for it. That a start waited for a port is a fact; the reason is not known and not claimed. The commit of a remote node is compared and never printed: a token could look just like it. `gapura report` reads the same files
without `node.New` or `store.Open`, which lock, migrate and write. It takes the version of the database from the bytes of its first page, newest copy in the write-ahead log first.

### Importing from another panel

A newer Minecraft converts a world for good when it opens it, so `internal/panel/imports` never lets a version in that nobody chose. When the program of a template is in the list
of the old panel, its install script does not run. After the files are unpacked the panel makes sure that the program arrived, and reads its version from the jar
(`imports.gameVersion`): `version.json`, or `patch.properties` of older Paper. It asks the node for a few parts of the file, at most 6 MB, and runs nothing. That version goes into the
settings and into the template's `version_file`. Otherwise `servers.unknown_version` keeps the name of the setting, from before the first file arrives until somebody gives it a fixed version or reinstalls.
When the program is not there and the old settings name no version, no server is made.

### Bringing a world

`internal/panel/worlds`, for Paper and Vanilla. The zip waits in the panel's directory, one per account, because the preview comes before there is a
server or a node for it. The panel only reads it: the index, `level.dat`, and once everything to compare checksums. What belongs to the world is
packed anew as a tar of plain files while it is sent, and the node unpacks that with the extractor it uses for backups and uploads, in a mode
without links and programs. So remote nodes need nothing else, and nothing is ever extracted on the panel.

The archive decides one thing, the version of Minecraft, and with it that of Java. Everything else goes through the checks of `POST /api/servers`. Each
upload has a revision, and creating a server or deleting the zip names the one whose preview was seen.

An upload says its size first and has it reserved (`worlds.room`): all of them share half of what is free beyond 2 GB, and a person gets no more than their quota for
disk leaves. Before a world is unpacked on the panel's own machine, its size is reserved there as well; unpacking and the final place are the same files. Worlds
are brought one after the other.

The server is suspended from the moment it exists until its world is in place, in the database and in the node's own copy of its settings, so
whatever breaks, it cannot start; people see it as installing. `servers.world_import` holds the id of the import that it waits for and is cleared in the
transaction that releases it. Permissions to change something are refused as long as it is set (`servers.access`), everywhere in the panel; anybody who may
delete the server still can. A try that fails or is cancelled ends with the server deleted, and the zip stays for
another try until it expires.

What an earlier run of the panel left is another matter: its note and the mark may come from a backup of the panel, on a server that people have played on
since. So only the node is believed (`servers.SettleWorld`). When the game was ever started, or the world of that import is completely in place, the
server is released. It is deleted only when the node had it before the panel came back, has no world of that import, never started it, and the note is
younger than a day. In every other case it stays locked, and an admin decides. Without a note nothing is ever deleted. A node does not stop a game for the
mark if it has run before.

What the preview says is taken from the plan of what will be copied. When a dimension is there twice, or only where nothing would read it, the archive is refused
(`world.sides`).

Before 26.1, Paper keeps the Nether and the End in folders of their own; since then, both use the folders of the game, but Paper keeps five files
with the Overworld. `world.plan` maps one to the other where the game does not do it by itself: Paper takes worlds of single player as they are.

## Security model

A person who can write files or install plugins on a server runs arbitrary code in it. So:
- Games run sandboxed: they see their own directory read-write and runtimes read-only; not the data
  directory, other servers, home directories, or the shim socket of other servers. No new privileges.
  `strong`: root node, one uid per server, systemd sandbox. `sandbox`: unprivileged node, bubblewrap.
  `none`: neither is available, as always on macOS and Windows; the node says so in `warnings`. Whoever can change a server's
  files then has all the rights of the node's user.
- What a game sees of the host is a list of what it needs, not of what is hidden: `/usr`, name service, time zone and
  certificates from `/etc`, and `/opt` with Wine. So `/etc/gapura`, `/var`, `/srv` and sockets in `/run` do not exist for it.
  Its `/tmp`, `/var/tmp` and `/dev/shm` are its own, live in memory and count towards its memory limit.
  Its environment holds its variables and nothing of the node's. System calls that no game needs and that work without
  privileges (kernel keyring, bpf, io_uring, user namespaces, ...) are refused.
- Node file code always works through `os.Root`; a symlink made by a game can never lead out.
- Tokens (session, API key, node) are 256-bit random and stored as SHA-256; passwords are argon2id.
  Session cookies end after 30 days without use and after 90 days in any case.
  Webhook and TOTP secrets are sealed with `instance.key` (AES-256-GCM).
- First-run setup needs a one-time code from the log, so a fresh panel on a public IP cannot be claimed
  by a stranger.
- SFTP takes the account password (with the six digits appended when two-factor is on; every connection
  needs a fresh code) or, more practical then, an API key. An open connection ends within half a minute when the
  account, its access, or the password or key it came in with is gone.
- Games share the machine's network, so any of them can reach the panel on 127.0.0.1. Loopback is therefore
  never trusted: no route has an exemption for it, and `X-Forwarded-For` and `-Proto` count only from
  `--trusted-proxy` networks (default: none) or over `--listen unix:/path`. The socket is the better choice
  for a reverse proxy on the same machine: sandboxed games cannot open it. It is readable by the panel's
  user and group.
- The UI runs under a CSP without inline scripts. Everything under `/api/` is sent with a `sandbox` CSP, so
  a file of a game server can never run as a page of the panel.
- A database for a server comes with a user of its own who has every right in that database and none elsewhere.
  The account on the host that creates them is sealed like other secrets and tested when it is saved. Databases of
  a deleted server are dropped as soon as their host answers; the admin sees how many still wait.
- Add-ons are downloaded by the node, over https, only from the file servers of Modrinth and Hangar, also after
  redirects, and a file appears in the server's folder only when its published checksum matches. That proves where it comes
  from, not that it is harmless: a plugin runs with everything the game may do. Their pictures go through the panel under
  signed addresses, so the route cannot be used to fetch anything else.
- A relay can name a port that a node offers, never an address, and the panel publishes only what an admin allowed for a server. Tokens of `gapura relay` are stored as SHA-256;
  codes in the panel are sealed. The whole [threat model](relay.md#threat-model).
- A world somebody uploads is hostile until proven otherwise: sizes, number of files, depth of its NBT and time are limited, links and paths that lead out
  refuse the whole archive, only folders that the game uses are taken, and names in it are shown as plain text. Data packs run commands in the game,
  so they are listed and need a tick.
- Webhooks refuse loopback, link-local and private targets unless `--webhook-allow-private`.
