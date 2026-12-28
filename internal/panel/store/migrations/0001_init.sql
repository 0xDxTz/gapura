-- Timestamps are INTEGER unix milliseconds. JSON columns are TEXT.
CREATE TABLE users (
  id TEXT PRIMARY KEY,
  username TEXT NOT NULL COLLATE NOCASE UNIQUE,
  email TEXT NOT NULL COLLATE NOCASE UNIQUE,
  password_hash TEXT NOT NULL,              -- argon2id, PHC string
  role TEXT NOT NULL CHECK (role IN ('admin','user')),
  suspended INTEGER NOT NULL DEFAULT 0,
  totp_secret TEXT NOT NULL DEFAULT '',     -- sealed with the instance key; '' = none
  totp_enabled INTEGER NOT NULL DEFAULT 0,
  totp_last_step INTEGER NOT NULL DEFAULT 0, -- replay protection
  quota_servers INTEGER NOT NULL DEFAULT 0,
  quota_memory_mb INTEGER NOT NULL DEFAULT 0,
  quota_cpu_percent INTEGER NOT NULL DEFAULT 0,
  quota_disk_mb INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  last_login_at INTEGER
);
CREATE TABLE recovery_codes (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash TEXT NOT NULL,
  PRIMARY KEY (user_id, code_hash)
);
CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  token_hash TEXT NOT NULL UNIQUE,          -- sha256 of the cookie value
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ip TEXT NOT NULL, user_agent TEXT NOT NULL,
  created_at INTEGER NOT NULL, last_seen_at INTEGER NOT NULL, expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);
CREATE TABLE api_keys (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL, prefix TEXT NOT NULL,
  key_hash TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL, last_used_at INTEGER, expires_at INTEGER
);
CREATE TABLE nodes (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  local INTEGER NOT NULL DEFAULT 0,
  token_hash TEXT NOT NULL,
  public_host TEXT NOT NULL,
  port_start INTEGER NOT NULL, port_end INTEGER NOT NULL,
  memory_mb INTEGER NOT NULL DEFAULT 0, disk_mb INTEGER NOT NULL DEFAULT 0,
  info TEXT,                                -- last api.NodeInfo
  last_seen_at INTEGER, created_at INTEGER NOT NULL
);
CREATE TABLE templates (                    -- imported ones; builtins live in the binary
  id TEXT PRIMARY KEY,
  body TEXT NOT NULL,                       -- YAML
  created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
);
CREATE TABLE servers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
  emblem TEXT NOT NULL,                     -- seed of the generated picture
  owner_id TEXT NOT NULL REFERENCES users(id),
  node_id TEXT NOT NULL REFERENCES nodes(id),
  template_id TEXT NOT NULL,
  template TEXT NOT NULL,                   -- JSON snapshot taken at creation
  start TEXT NOT NULL DEFAULT '',           -- '' = template default
  variables TEXT NOT NULL DEFAULT '{}',
  memory_mb INTEGER NOT NULL, cpu_percent INTEGER NOT NULL, disk_mb INTEGER NOT NULL,
  auto_start INTEGER NOT NULL DEFAULT 1, crash_restart INTEGER NOT NULL DEFAULT 1,
  suspended INTEGER NOT NULL DEFAULT 0,
  install_error TEXT NOT NULL DEFAULT '',   -- why the node never received the install; '' = it did
  created_at INTEGER NOT NULL
);
CREATE INDEX servers_owner ON servers(owner_id);
CREATE INDEX servers_node ON servers(node_id);
CREATE TABLE deletions (                    -- servers whose node was away; it removes the files when it is back
  server_id TEXT PRIMARY KEY,
  node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL
);
CREATE INDEX deletions_node ON deletions(node_id);
CREATE TABLE server_ports (
  server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  node_id TEXT NOT NULL REFERENCES nodes(id),
  name TEXT NOT NULL, protocol TEXT NOT NULL,
  port INTEGER NOT NULL, position INTEGER NOT NULL, -- position 0 is primary
  PRIMARY KEY (server_id, name),
  UNIQUE (node_id, port)                    -- one port, one server, both protocols
);
CREATE TABLE members (
  server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  permissions TEXT NOT NULL,                -- JSON array
  created_at INTEGER NOT NULL,
  PRIMARY KEY (server_id, user_id)
);
CREATE TABLE backups (
  id TEXT PRIMARY KEY,
  server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('running','ready','failed')),
  error TEXT NOT NULL DEFAULT '',
  size_bytes INTEGER NOT NULL DEFAULT 0, sha256 TEXT NOT NULL DEFAULT '',
  locked INTEGER NOT NULL DEFAULT 0,
  created_by TEXT NOT NULL,
  schedule_id TEXT,                         -- set when rotation may delete it
  keep INTEGER NOT NULL DEFAULT 0,          -- how many of this schedule to keep, 0 = all
  created_at INTEGER NOT NULL, completed_at INTEGER
);
CREATE INDEX backups_server ON backups(server_id, created_at);
CREATE TABLE schedules (
  id TEXT PRIMARY KEY,
  server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  name TEXT NOT NULL, cron TEXT NOT NULL, timezone TEXT NOT NULL,
  enabled INTEGER NOT NULL, only_online INTEGER NOT NULL,
  steps TEXT NOT NULL,                      -- JSON
  last_run_at INTEGER, last_result TEXT NOT NULL DEFAULT ''
);
CREATE INDEX schedules_server ON schedules(server_id);
CREATE TABLE activity (
  id INTEGER PRIMARY KEY AUTOINCREMENT,     -- also the paging cursor
  event TEXT NOT NULL,
  actor_id TEXT NOT NULL DEFAULT '', actor_name TEXT NOT NULL,
  server_id TEXT NOT NULL DEFAULT '', server_name TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '', data TEXT NOT NULL DEFAULT '{}',
  at INTEGER NOT NULL
);
CREATE INDEX activity_server ON activity(server_id, id);
CREATE TABLE webhooks (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL, url TEXT NOT NULL,
  format TEXT NOT NULL CHECK (format IN ('json','discord')),
  events TEXT NOT NULL, enabled INTEGER NOT NULL,
  secret TEXT NOT NULL,                     -- sealed with the instance key
  last_status TEXT NOT NULL DEFAULT '', last_sent_at INTEGER,
  created_at INTEGER NOT NULL
);
