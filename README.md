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

Early skeleton. Working today:

- `panel`: `/health`, `POST /api/v1/nodes` (register a node, returns a token),
  `GET /api/v1/nodes`, `POST /api/v1/nodes/:id/heartbeat`.
- `agent`: connects to panel and sends periodic heartbeats using a registered
  node id + token.

Not built yet: auth/RBAC on the panel API, actual game server process
supervision on the agent, console/log streaming, file manager, UI.

## Running locally

```sh
make run-panel
# in another shell:
curl -s -X POST localhost:8080/api/v1/nodes \
  -H 'content-type: application/json' \
  -d '{"name":"node-1","address":"127.0.0.1"}'
# copy the returned id + token into:
AGENT_NODE_ID=<id> AGENT_NODE_TOKEN=<token> make run-agent
```

## Roadmap

1. Auth (panel users, API tokens) + RBAC.
2. Agent: process supervision via systemd (start/stop/restart, resource limits).
3. Console streaming + log tail over WebSocket.
4. File manager (agent-side, exposed through panel).
5. Multi-node scheduling, then clustering/autoscale.
6. Plugin system against a stabilized REST contract.
7. Web UI.
