# game-panel

Lightweight, feature-rich game server management panel. Same problem space as
Pterodactyl/Pelican, aiming to beat them on footprint and ops simplicity.

See [`docs/adr/0001-stack-and-differentiators.md`](docs/adr/0001-stack-and-differentiators.md)
for the full reasoning. TL;DR:

- Go panel + Go agent, both single static binaries.
- SQLite by default (Postgres for HA), no forced external DB.
- Node execution via systemd/cgroup v2 by default — Docker is optional, not required.
- REST+WebSocket JSON for now; gRPC/protobuf planned once the contract stabilizes.

## Layout

```
panel/   control-plane API (REST/WS), owns the DB, serves the web UI later
agent/   node daemon — registers with panel, heartbeats, supervises game servers
docs/    ADRs and design docs
```

## Status

Working today:

- `panel`: `/health`; auth (`POST /api/v1/auth/register` — bootstrap-only, refuses
  once one admin exists; `POST /api/v1/auth/login`; `POST /api/v1/auth/logout`);
  everything under `/api/v1/nodes/*` requires `Authorization: Bearer <session token>`
  **except** `POST /api/v1/nodes/:id/heartbeat`, which agents authenticate to
  with their own node token instead. Node management (`POST/GET /api/v1/nodes`)
  and a servers API (`POST/GET /api/v1/nodes/:id/servers`,
  `GET/POST .../servers/:serverId[/start|stop|restart]`) that proxies to the
  node's agent and keeps a catalog record in SQLite.
- RBAC: three roles (`admin` > `operator` > `viewer`). The bootstrap user is
  always `admin`. `POST /api/v1/auth/users` (admin-only) invites additional
  users with any role. All GET routes under `/api/v1/nodes/*` work for any
  authenticated role; every mutation (register node, create/start/stop/restart
  server, write/delete/mkdir files) requires `operator` or higher.
- `agent`: heartbeats to panel, and runs an HTTP API (`AGENT_LISTEN_ADDR`,
  default `:8081`) that supervises real OS processes as transient
  `systemd --user` services (no root, no Docker required) — start, stop,
  restart, status, with an optional per-server memory limit
  (`MemoryMax` cgroup property). Server specs persist to a local JSON file
  (`AGENT_STATE_FILE`) so restart survives an agent restart. A WebSocket
  endpoint (`GET /servers/:id/console`) tails `journalctl --user -u gp-<id> -f`
  for live console/log output.
- Console streaming end-to-end: `GET /api/v1/nodes/:id/servers/:serverId/console`
  on the panel (session token via `?token=` query param, since browsers can't
  set custom headers on a WS handshake) dials the agent's console WS with the
  node token and relays messages straight through to the browser.
- File manager: each server gets a working directory (defaults to
  `AGENT_DATA_DIR/<server-id>` on the agent if not set explicitly). Panel
  proxies `GET .../files?path=` (list), `GET/PUT .../files/content?path=`
  (read/write), `DELETE .../files?path=` (delete), `POST .../files/mkdir?path=`
  — all scoped to that server's directory via a path-traversal guard
  (`agent/internal/files.SafeJoin`) that clamps any `../` escape attempt back
  inside the root instead of erroring loudly, so a crafted path resolves to a
  harmless location under the workdir rather than real system files.
- Scheduling: `POST /api/v1/servers` (operator+) creates a server without
  naming a node — the panel picks the healthiest node with the most free
  capacity. A node is "healthy" if it heartbeated within the last 60s;
  "capacity" is `nodes.capacity_mb` (0 = unlimited, always outranks a
  capacity-bounded node) minus the sum of `memory_mb` reserved by every
  server already provisioned there. 503s with `no healthy node with
  available capacity` if nothing qualifies. Response carries an
  `X-Scheduled-Node-Id` header naming the chosen node.
- Plugin system: `POST/GET /api/v1/plugins`, `DELETE /api/v1/plugins/:id`
  (admin-only). A plugin is just an HTTP endpoint in any language — no
  in-process code, no Go plugin ABI. On `node.registered`, `server.created`,
  `server.started`, or `server.stopped`, the panel POSTs a JSON envelope
  (`{event, data, timestamp}`) to every enabled plugin subscribed to that
  event (or `"*"`), signed with `X-Signature-256: sha256=<hmac>` over the
  raw body using a per-plugin secret (returned once, at creation time only —
  list responses omit it). Delivery is fire-and-forget per plugin (a
  goroutine each) so a slow or dead webhook can't block the request that
  triggered it, and events only fire after the underlying action actually
  succeeded (checked via the agent's real response status, not assumed).

- Web UI: served by the panel itself at `/` — embedded into the binary via
  `go:embed` (`panel/internal/web`), so there's no separate build step, no
  npm/node_modules, and no extra asset directory to deploy. Vanilla HTML/CSS/JS,
  hash-based client routing (`#/dashboard`, `#/nodes`, `#/servers`,
  `#/servers/:nodeId/:serverId[/console|files]`, `#/plugins`, `#/users`),
  talking to the existing REST/WS API with a bearer token kept in
  `localStorage`. Covers auth (login/logout), dashboard, node registration
  (shows the node token once, for copy into `AGENT_NODE_TOKEN`), server
  create/start/stop/restart, live console streaming, a file manager
  (browse/read/write/delete/mkdir with an in-browser text editor), plugin
  CRUD, and admin user invites — all role-aware (viewers get read-only
  views, mutation controls hidden). Two small backend additions support it:
  `GET /api/v1/auth/me` (who am I, for role-gated nav) and
  `GET /api/v1/auth/users` (admin-only user list).

Verified end-to-end: admin register/login/logout with session expiry and
route-gating (401 without/after-logout, 200 with a valid session, heartbeat
unaffected); panel creates a server on a node, the agent spawns a real
process under `systemd --user`, panel can query its live PID, stop it
(process actually exits), and restart it (new PID); a WebSocket client
connecting through the panel with no token gets a 401 handshake failure,
and with a valid token receives live log lines from a running process in
real time; file manager mkdir/write/list/read round-tripped through the
panel proxy, and both a `../../../../etc/passwd` read and a
`../../../../tmp/...` write were confirmed clamped inside the server's
workdir (verified against the real filesystem, not just the API response);
RBAC verified with a real admin/operator/viewer trio — viewer 403s on both
mutation and invite, operator 403s on invite but succeeds on mutation, admin
succeeds on invite; scheduling verified across two real nodes with different
capacity — 503 with zero nodes, 503 with registered-but-not-yet-heartbeated
nodes, picks the higher-capacity node first, falls over to the other node
once the first fills up, and 503s again once both are full. Also caught and
fixed a real bug this round: two agents heartbeating close together hit
SQLite "database is locked" (default rollback-journal mode serializes
writers poorly); fixed by enabling WAL + a busy_timeout + capping the pool
to one connection in `store.Open`. Plugin webhooks verified with a real
local HTTP receiver: registered a plugin, triggered `server.created` /
`server.stopped` / `server.started` through real API calls, confirmed all
three deliveries arrived and independently recomputed the HMAC-SHA256 over
each raw body with the plugin's secret to confirm the signature matches
(not just that a request arrived); confirmed operator role gets 403 on
plugin creation (admin-only); confirmed deleting a plugin actually stops
further deliveries (triggered another event post-delete, webhook log
unchanged).

Not built yet: real clustering/autoscale (current scheduling is single-shot
placement, not live rebalancing).

## Running locally

```sh
make run-panel
# bootstrap the admin user (works once, refuses after):
curl -s -X POST localhost:8080/api/v1/auth/register \
  -H 'content-type: application/json' \
  -d '{"email":"admin@example.com","password":"correcthorse"}'
TOK=$(curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'content-type: application/json' \
  -d '{"email":"admin@example.com","password":"correcthorse"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')

# in another shell, register a node — address is host:agent-port:
curl -s -X POST localhost:8080/api/v1/nodes \
  -H "Authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d '{"name":"node-1","address":"127.0.0.1:8081"}'
# copy the returned id + token into:
AGENT_NODE_ID=<id> AGENT_NODE_TOKEN=<token> make run-agent

# in another shell, create + supervise a real process:
curl -s -X POST localhost:8080/api/v1/nodes/<id>/servers \
  -H "Authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d '{"id":"srv1","name":"test","command":["sleep","300"]}'
curl -s -X POST localhost:8080/api/v1/nodes/<id>/servers/srv1/stop -H "Authorization: Bearer $TOK"

# or let the panel pick a node (needs at least one healthy, capacity-having node):
curl -s -X POST localhost:8080/api/v1/servers \
  -H "Authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d '{"id":"srv2","name":"auto","command":["sleep","300"],"memory_mb":64}'

# register a plugin (admin-only) — webhook_url is any HTTP endpoint you control:
curl -s -X POST localhost:8080/api/v1/plugins \
  -H "Authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d '{"name":"my-plugin","webhook_url":"http://127.0.0.1:9099/hook","events":["server.created","server.stopped"]}'
# save the returned "secret" — you'll need it to verify X-Signature-256 on incoming deliveries
```

Or skip the curl walkthrough and just open `http://localhost:8080` in a browser
after `make run-panel` — the web UI covers the same flows (register, log in,
register a node, create/start/stop a server, live console, files, plugins).

## Roadmap

1. Real clustering/autoscale (live rebalancing, not just placement).
