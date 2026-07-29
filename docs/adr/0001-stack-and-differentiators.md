# ADR-0001: Stack Choice & Differentiators vs Pterodactyl

Status: Accepted
Date: 2026-07-29

## Context

Building a game server management panel (control node + agent architecture),
same problem space as Pterodactyl, Pelican, CrafterController, Multicraft.
Goal: lighter footprint, richer feature set, easier ops than the incumbents.

## Pain points in existing tools

- Pterodactyl Wings hard-requires Docker — dead weight on small VPS / bare metal
  where the operator just wants a process supervised, not a container runtime.
- Panel is PHP/Laravel — needs a queue worker (Redis/DB-backed), webserver,
  PHP-FPM, cron — several moving parts for what is conceptually a CRUD+websocket app.
- No first-class multi-node autoscaling story; scaling is manual node-add.
- Plugin system is framework-coupled (Laravel service providers) — raises the
  bar for third-party extension authors.

## Decision

- **Language: Go** for both panel and node-agent. Compiles to a single static
  binary, low idle memory, no runtime to install on the node (no PHP-FPM,
  no Node.js on the agent side).
- **Panel HTTP**: Fiber (fasthttp-based) — low overhead, familiar Express-like API.
- **DB**: SQLite (modernc.org/sqlite, pure Go, no cgo) for single-node/small
  deployments; Postgres supported behind the same interface for multi-node/HA.
  No forced external DB dependency for the common case.
- **Panel <-> Agent transport (MVP)**: plain REST + WebSocket, JSON payloads.
  Reasoning: protoc/gRPC toolchain isn't installed in the dev environment right
  now and JSON is enough to get a working skeleton end-to-end today.
  **Phase 2**: migrate to gRPC + protobuf once the contract stabilizes, for
  typed schemas and streaming console/log without hand-rolled framing.
- **Node execution backend**: agent controls processes via systemd unit
  (transient scopes / cgroup v2 limits) by default — Docker becomes an
  *optional* backend behind the same interface, not a hard requirement.
- **Frontend**: vanilla HTML/CSS/JS, no framework, no build step. Embedded into
  the panel binary via `go:embed` (`panel/internal/web`) and served at `/`,
  so the panel stays a single deployable artifact — no separate frontend
  build pipeline, no `node_modules` to ship or keep in sync with the backend.
  Client-side hash routing avoids needing server-side path handling for deep
  links. This was a deliberate call against React/Svelte: those need a
  build step (npm install + bundler) that Pterodactyl's panel also carries,
  which is exactly the operational weight this project is trying to avoid.

## Differentiators (the actual bet)

1. No mandatory container runtime — systemd+cgroup native supervision, Docker optional.
2. Single static-binary agent — copy binary + systemd unit, no runtime install.
3. Plugin system designed against a stable REST contract instead of
   framework internals — language-agnostic extension authors. Implemented as
   signed webhook delivery (`panel/internal/events`): a plugin is any HTTP
   endpoint, in any language, that can verify an HMAC-SHA256 signature —
   not an in-process Go plugin ABI.
4. Single-binary web UI — no separate frontend build/deploy artifact.
   Pterodactyl's panel is a PHP/Laravel app with its own npm build step for
   the React frontend; game-panel's UI is embedded Go assets served by the
   same binary that runs the API.

## Consequences

- Go plugin/extension ecosystem is smaller than Node/PHP — accepted tradeoff
  for footprint + startup time + single-binary deploy story.
- REST+JSON now means an API-breaking migration to gRPC later — mitigated by
  keeping the panel<->agent contract in one place (`internal/http` handlers +
  a documented OpenAPI-ish contract) so the swap is localized.
- MVP scope is intentionally small: auth, one node agent, start/stop/console,
  file manager, resource limits. Clustering, marketplace, billing are
  explicitly out of scope until the skeleton works end-to-end.
