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
| `server.settings` | | `changed`: field names; `variables`: keys |
| `server.suspend`, `server.unsuspend` | | |
| `server.reinstall` | | `wipe` |
| `server.delete` | | `node_id`, `files` when they are deleted later because the node was offline |
| `server.power` | someone asked for it | `action`: `start`, `stop`, `restart`, `kill` |
| `server.command` | a console command was sent | `command` |
| `server.install_done` | actor is `system` | |
| `server.install_failed` | actor is `system` | `error` |
| `server.crash` | the game failed: non-zero exit, killed by a signal, or ended before it was ready; actor is `system` | |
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
| `backup.delete` | by a person or by rotation | `backup_id`, `name` |
| `member.add`, `member.update` | | `user_id`, `username`, `permissions` |
| `member.remove` | | `user_id`, `username` |
| `schedule.create`, `schedule.update`, `schedule.delete` | | `schedule_id`, `name` |
| `schedule.run` | a schedule ran, on time or by hand | `schedule_id`, `name`, `result` |
| `webhook.create`, `webhook.update`, `webhook.delete` | | `webhook_id`, `name` |
| `template.import`, `template.delete` | | `template_id`, `name` |
| `backup.restored` | a restore finished; actor is `system` | `backup_id` |
| `backup.restore_failed` | actor is `system` | `backup_id`, `error` |

## Verifying webhooks

Every delivery in the `json` format carries

    X-Gapura-Signature: t=<unix seconds>,v1=<hex>

where `v1` is the HMAC-SHA256 of `<t>.<raw request body>`, keyed with the webhook's whole secret
(including its `whsec_` prefix). Compute it over the bytes as received, compare in constant time,
and refuse a `t` that is more than a few minutes old so that a recorded request cannot be replayed.
