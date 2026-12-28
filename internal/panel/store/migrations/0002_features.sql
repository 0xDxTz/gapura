-- Off-node backups, transfers, databases, SSH keys, add-ons, public status,
-- sleeping servers, password links, Telegram and imports from Pterodactyl.
-- From here on real installations exist: 0001 stays as it is.
ALTER TABLE users ADD COLUMN quota_databases INTEGER NOT NULL DEFAULT 0;

CREATE TABLE settings (                     -- instance-wide, one JSON value per key; secrets inside are sealed
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

ALTER TABLE backups ADD COLUMN location TEXT NOT NULL DEFAULT 'node'; -- node|s3
ALTER TABLE backups ADD COLUMN object_key TEXT NOT NULL DEFAULT '';   -- in the bucket

ALTER TABLE servers ADD COLUMN status_slug TEXT;                      -- NULL = no public page
ALTER TABLE servers ADD COLUMN status_players INTEGER NOT NULL DEFAULT 0; -- show names
ALTER TABLE servers ADD COLUMN sleep_minutes INTEGER NOT NULL DEFAULT 0;  -- 0 = never sleeps
CREATE UNIQUE INDEX servers_status_slug ON servers(status_slug) WHERE status_slug IS NOT NULL;

CREATE TABLE transfers (                    -- a server on its way to another node; the row goes when it ends well
  server_id TEXT PRIMARY KEY REFERENCES servers(id) ON DELETE CASCADE,
  to_node_id TEXT NOT NULL REFERENCES nodes(id),
  state TEXT NOT NULL,                      -- packing|copying|unpacking|failed
  error TEXT NOT NULL DEFAULT '',
  ports TEXT NOT NULL DEFAULT '{}',         -- reserved on the target, JSON name -> port
  started_at INTEGER NOT NULL
);

CREATE TABLE ssh_keys (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  public_key TEXT NOT NULL,                 -- authorized_keys form without comment
  fingerprint TEXT NOT NULL,                -- SHA256:...
  created_at INTEGER NOT NULL, last_used_at INTEGER,
  UNIQUE (user_id, fingerprint)
);
CREATE INDEX ssh_keys_fingerprint ON ssh_keys(fingerprint);

CREATE TABLE password_links (               -- one-time links to choose a password
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);

CREATE TABLE database_hosts (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  host TEXT NOT NULL, port INTEGER NOT NULL,
  username TEXT NOT NULL, password TEXT NOT NULL, -- sealed
  public_host TEXT NOT NULL DEFAULT '',     -- what games connect to; '' = host
  max_databases INTEGER NOT NULL DEFAULT 0, -- 0 = no limit
  created_at INTEGER NOT NULL
);
CREATE TABLE databases (
  id TEXT PRIMARY KEY,
  server_id TEXT NOT NULL REFERENCES servers(id),
  host_id TEXT NOT NULL REFERENCES database_hosts(id),
  name TEXT NOT NULL,                       -- on the host
  username TEXT NOT NULL, password TEXT NOT NULL, -- sealed
  created_at INTEGER NOT NULL,
  UNIQUE (host_id, name)
);
CREATE INDEX databases_server ON databases(server_id);

CREATE TABLE addons (
  id TEXT PRIMARY KEY,
  server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  source TEXT NOT NULL,                     -- modrinth|hangar
  project_id TEXT NOT NULL, slug TEXT NOT NULL,
  name TEXT NOT NULL, icon_url TEXT NOT NULL DEFAULT '',
  version_id TEXT NOT NULL, version TEXT NOT NULL,
  file TEXT NOT NULL,                       -- path from the server root while enabled
  sha512 TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1,
  dependency INTEGER NOT NULL DEFAULT 0,    -- came along with another one
  installed_at INTEGER NOT NULL,
  UNIQUE (server_id, source, project_id)
);

CREATE TABLE imports (                      -- from another panel
  id TEXT PRIMARY KEY,
  state TEXT NOT NULL,                      -- planned|running|done|failed|cancelled
  url TEXT NOT NULL,
  credentials TEXT NOT NULL,                -- sealed JSON; emptied when it ends
  plan TEXT NOT NULL,                       -- JSON api.Import
  created_at INTEGER NOT NULL
);

-- SQLite cannot change a CHECK, so the table is copied.
CREATE TABLE webhooks_new (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL, url TEXT NOT NULL,
  format TEXT NOT NULL CHECK (format IN ('json','discord','telegram')),
  chat_id TEXT NOT NULL DEFAULT '',         -- telegram
  events TEXT NOT NULL, enabled INTEGER NOT NULL,
  secret TEXT NOT NULL,                     -- sealed; the bot token for telegram
  last_status TEXT NOT NULL DEFAULT '', last_sent_at INTEGER,
  created_at INTEGER NOT NULL
);
INSERT INTO webhooks_new (id, name, url, format, events, enabled, secret, last_status, last_sent_at, created_at)
  SELECT id, name, url, format, events, enabled, secret, last_status, last_sent_at, created_at FROM webhooks;
DROP TABLE webhooks;
ALTER TABLE webhooks_new RENAME TO webhooks;
