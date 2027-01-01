# Events

Everything that changes something is recorded once as an `api.Activity`: shown under Activity, and
sent to webhooks that subscribe to its name, to its group (`server.*`) or to everything (`*`).

Common fields: `event`, `actor_id` and `actor_name` (a username, `schedule: <name>` or `system`),
`server_id` and `server_name` when it is about a server, `ip` when a person did it, `at`, and `data`
with the fields below. Passwords, tokens, secret variables and file contents never appear in `data`.

| Event | When | `data` |
|---|---|---|
| `auth.setup` | the first admin was created | |
| `auth.login` | someone signed in | `method`: `password`, `totp`, `recovery` |
| `auth.login_failed` | wrong password or code; actor is `system` | `login`: what was typed |
| `auth.logout` | | |
| `account.update` | someone changed their own name or email | `changed`: field names |
| `account.password` | someone changed their password | |
| `account.totp_enable`, `account.totp_disable` | | |
| `account.session_revoke` | someone ended one of their sessions | `session_id` |
| `account.key_create`, `account.key_delete` | API keys | `key_id`, `name` |
| `account.ssh_key_create`, `account.ssh_key_delete` | SSH keys for SFTP | `key_id`, `name`, `fingerprint` |
| `user.create` | an admin created an account | `user_id`, `username`, `role` |
| `user.update` | an admin changed an account | `user_id`, `username`, `changed` |
| `user.delete` | | `user_id`, `username` |
| `node.create`, `node.delete` | | `node_id`, `name` |
| `node.update` | | `node_id`, `name`, `changed` |
| `node.token` | the join token was replaced | `node_id`, `name` |
| `node.online`, `node.offline` | actor is `system` | `node_id`, `name` |
| `server.create` | | `template_id`, `node_id`, `owner_id` |
| `server.world` | a new server got a world that somebody already had | `world`: its name, as the archive has it; `version` |
| `server.settings` | | `changed`: field names; `variables`: keys |
| `server.suspend`, `server.unsuspend` | | |
| `server.reinstall` | | `wipe` |
| `server.delete` | | `node_id`, `files` when they are deleted later because the node was offline |
| `server.power` | someone asked for it | `action`: `start`, `stop`, `restart`, `kill` |
| `server.command` | a console command was sent | `command` |
| `server.install_done` | actor is `system` | |
| `server.install_failed` | actor is `system` | `error` |
| `server.crash` | the game failed: non-zero exit, killed by a signal, or ended before it was ready; actor is `system` | |
| `server.sleep` | it was stopped because nobody was on for `minutes`; actor is `system` | `minutes` |
| `server.wake` | a player joined and the server starts for them; actor is `system`. When a person of the panel wakes it, that is `server.power` | `player`: the name they gave, which nobody has checked |
| `file.write` | uploaded or saved | `path` |
| `file.mkdir`, `file.rename`, `file.copy`, `file.delete`, `file.compress`, `file.extract`, `file.chmod` | | `path`, `paths`, `to`, `mode` as in `api.FileOp` |
| `file.download` | a file or directory was downloaded | `path` |
| `sftp.login` | an SFTP session opened | `read_only`; `method`: `password`, `key` |
| `backup.create` | started | `backup_id`, `name` |
| `backup.done` | actor is `system` | `backup_id`, `name`, `size_bytes` |
| `backup.failed` | actor is `system` | `backup_id`, `name`, `error` |
| `backup.update` | renamed, locked or unlocked | `backup_id`, `name`, `locked` |
| `backup.download` | | `backup_id`, `name` |
| `backup.restore` | started | `backup_id`, `name`, `wipe` |
| `backup.delete` | by a person or by rotation; also ends one that is still being made | `backup_id`, `name` |
| `member.add`, `member.update` | | `user_id`, `username`, `permissions` |
| `member.remove` | | `user_id`, `username` |
| `schedule.create`, `schedule.update`, `schedule.delete` | | `schedule_id`, `name` |
| `schedule.run` | a schedule ran, on time or by hand | `schedule_id`, `name`, `result` |
| `webhook.create`, `webhook.update`, `webhook.delete` | | `webhook_id`, `name` |
| `template.import`, `template.delete` | | `template_id`, `name` |
| `backup.restored` | a restore finished; actor is `system` | `backup_id` |
| `backup.restore_failed` | actor is `system` | `backup_id`, `error` |

## Databases

| Event | When | `data` |
|---|---|---|
| `database.create` | | `database_id`, `name` |
| `database.password` | a new password was made | `database_id`, `name` |
| `database.delete` | by a person; those of a deleted server go without an event | `database_id`, `name`, `dropped` when the host did not answer and it goes later |
| `database_host.create`, `database_host.update` | | `host_id`, `name` |
| `database_host.delete` | | `host_id`, `name`, `left_behind`: databases of deleted servers that could not be dropped |

## Password links

| Event | When | `data` |
|---|---|---|
| `user.password_link` | an admin made a link to choose a password | `user_id`, `username` |
| `account.password_link` | it was used; the actor is its user | |

### Add-ons

| Event | When | `data` |
|---|---|---|
| `addon.install` | a plugin or mod was installed | `name`, `version`, `source`: `modrinth` or `hangar`, `dependencies`: what came along |
| `addon.update` | another version was installed | `name`, `from`, `to`, `dependencies` |
| `addon.enable`, `addon.disable` | | `name` |
| `addon.remove` | | `name`, `version` |

## Telegram

The `telegram` format sends a short message through your own bot. Create one with
[@BotFather](https://t.me/BotFather) and give the panel its token and a chat id: your own number
(press Start in the bot first), the negative number of a group the bot is in, or the `@name` of a public
channel where it may post. The token is stored encrypted and never shown again.

### Backup storage and transfers

`backup.create` also says the `location`: `node` or `s3`. Secrets of the storage never appear.

| Event | When | `data` |
|---|---|---|
| `backup_storage.save` | set up or changed | `endpoint`, `bucket`, `default` |
| `backup_storage.delete` | | |
| `server.transfer` | an admin started to move a server | `from_node_id`, `from`, `to_node_id`, `to` |
| `server.transfer_done` | it is on the other node | as above, `ports`, `backups`: how many moved along, `backups_lost`: how many were missing or damaged on the old node |
| `server.transfer_failed` | it stayed where it was | `to_node_id`, `to`, `error` |
| `server.transfer_cancel` | | `to_node_id`, `to` |

### Relay

| Event | When | `data` |
|---|---|---|
| `relay.save` | the panel's own relay was set up, turned on or off | `enabled`, `host`, `port_start`, `port_end` |

That a server uses a relay is `server.settings` with `relay` in `changed`; a relay of its own for a node is `node.update`. The code never appears.

### Imports from another panel

An import also records `user.create`, `server.create` and `template.import` for what it makes.

| Event | When | `data` |
|---|---|---|
| `import.create` | a plan was made; nothing has changed yet | `import_id`, `url`, `users`, `servers`: how many were found |
| `import.run` | it was started, or run again | `import_id`, `url`, `users`, `servers`: how many were chosen |
| `import.done` | everything chosen is here | `import_id`, `url`, `servers`, `failed` |
| `import.failed` | it ended and something could not be brought over | `import_id`, `url`, `servers`: how many worked, `failed` |
| `import.cancel` | someone stopped it | `import_id`, `url` |
| `import.delete` | removed from the list | `import_id`, `url` |

## Verifying webhooks

Every delivery in the `json` format carries

    X-Gapura-Signature: t=<unix seconds>,v1=<hex>

where `v1` is the HMAC-SHA256 of `<t>.<raw request body>`, keyed with the webhook's whole secret
(including its `whsec_` prefix). Compute it over the bytes as received, compare in constant time,
and refuse a `t` that is more than a few minutes old so that a recorded request cannot be replayed.
