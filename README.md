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
- `agent`: heartbeats to panel, and runs an HTTP API (`AGENT_LISTEN_ADDR`,
  default `:8081`) that supervises real OS processes as transient
  `systemd --user` services (no root, no Docker required) — start, stop,
  restart, status, with an optional per-server memory limit
  (`MemoryMax` cgroup property). Server specs persist to a local JSON file
  (`AGENT_STATE_FILE`) so restart survives an agent restart.

Verified end-to-end: admin register/login/logout with session expiry and
route-gating (401 without/after-logout, 200 with a valid session, heartbeat
unaffected); panel creates a server on a node, the agent spawns a real
process under `systemd --user`, panel can query its live PID, stop it
(process actually exits), and restart it (new PID) — all through the panel API.

Not built yet: RBAC (single admin user only, no roles), console/log
streaming, file manager, UI, multi-node scheduling.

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
```

## Roadmap

1. RBAC (multiple users, roles/scopes beyond the single bootstrap admin).
2. Console streaming + log tail over WebSocket (journald has the logs already).
3. File manager (agent-side, exposed through panel).
4. Multi-node scheduling, then clustering/autoscale.
5. Plugin system against a stabilized REST contract.
6. Web UI.
