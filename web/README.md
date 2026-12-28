# Web interface

Svelte 5 (runes) and TypeScript, built by Vite into `dist/`, embedded in the Go binary. No SvelteKit,
no UI kit, no CSS framework. The look is described in [docs/design.md](../docs/design.md), the API in
[docs/architecture.md](../docs/architecture.md).

```sh
npm run dev          # against a real panel on :8420 (`make dev` starts both)
npm run dev:mock     # no panel needed: a complete fake one runs in the browser
npm run check        # types and Svelte warnings; must be clean
npm test             # vitest
npm run build        # production, into dist/
npm run build:demo   # static demo with the mock, into dist-demo/ (DEMO_BASE sets its path)
```

`/_kit` shows every component in its states (development and demo builds only). Look there first.

## Where things are

| Path | What |
|---|---|
| `src/routes.ts` | every page: address, file, frame |
| `src/pages/` | one file per page; parts of a page in a folder of the same name |
| `src/frame/` | what surrounds pages: rail, server header, palette, the gate |
| `src/lib/ui/` | components (`$ui/Button.svelte`), each with its props documented |
| `src/lib/api/` | `api.servers.power(…)`: one typed function per route. `*.gen.ts` come from Go: `make types` |
| `src/lib/live/` | shared live state: `session`, `servers`, `events`, `useServer()` |
| `src/lib/i18n/` | `en.ts` is the source, `id.ts` must have the same keys |
| `src/styles/tokens.css` | colours (light and dark on one line), sizes, motion |
| `src/mock/` | the fake panel: `data.ts` world, `engine.ts` behaviour, `routes.ts` API |

## Pages still to build

Each exists as a stub with its route, title and permission check in place.

| Route name | File in `src/pages/` | Needs |
|---|---|---|
| `server.create` | `CreateServer.svelte` | `api.templates`, `api.placements`, `api.servers.create` |
| `server.files` | `server/Files.svelte` | `api.files` |
| `server.backups` | `server/Backups.svelte` | `api.backups`, `useServer().onBackup` |
| `server.schedules` | `server/Schedules.svelte` | `api.schedules` |
| `server.members` | `server/Members.svelte` | `api.members` |
| `server.settings` | `server/Settings.svelte` | `api.servers.update`, `reinstall`, `remove` |
| `server.activity` | `server/Activity.svelte` | `api.servers.activity` |
| `account`, `account.security`, `account.keys` | `account/{Account,Security,Keys}.svelte` | `api.account` |
| `admin.nodes`, `admin.node` | `admin/{Nodes,Node}.svelte` | `api.nodes`, `node` frames of `events` |
| `admin.users`, `admin.user` | `admin/{Users,User}.svelte` | `api.users` |
| `admin.templates`, `admin.template` | `admin/{Templates,Template}.svelte` | `api.templates` |
| `admin.activity`, `admin.webhooks` | `admin/{Activity,Webhooks}.svelte` | `api.activity`, `api.webhooks` |

## Conventions

**A page** gets its address parameters as props and starts with `<PageHeader>`; server tabs have no
header and call `useServer()`:

```svelte
<script lang="ts">
  import { useServer } from '$lib/live/server.svelte'
  const server = useServer()          // server.live: state, stats, can('files.write'); server.detail: settings
</script>
```
Add it to `routes.ts`, link with `href('server.files', { id }, { path })` in a plain `<a>`, move with
`router.go(href(…))`. Filters live in the address: `router.query`, `router.setQuery({ q })`.
Unsaved changes: `$effect(() => (dirty ? router.guard(askToLeave) : undefined))`.

**Loading**: `<Skeleton>` while there is nothing, `<ErrorState message retry>` when it failed,
`<EmptyState text>` with the fixing action when there is nothing to show. Never blank out data that is
already on screen. After `events.onResync(load)` a page also catches up when the connection returns.

**Forms**: one `Form` per submission. It maps `api.Error` fields to inputs and guards double clicks.
```svelte
const form = new Form()
<form onsubmit={form.submit(async () => { await api.members.add(id, r); toasts.ok(t('members.added')) })}>
  <Field label={t('…')} error={form.fields.login}><TextInput bind:value={login} /></Field>
  <FormError message={form.message} />
  <Button type="submit" variant="primary" busy={form.busy}>{t('…')}</Button>
```
Fields can be nested: a problem in a schedule step arrives as `steps.0.payload`.

**Destructive actions**: `await confirm({ title, body, action, danger: true, type: name, run })`. With
`run` the dialog stays open, busy, and shows the error if it fails.

**Text**: `t('key', { n })`, never a literal. Add the key to both languages; the compiler checks keys
and variables. Dates, sizes and numbers through `fmt`; relative times with `<Time at>`.

**Style**: scoped CSS on tokens only. One primary (gold) button per view. State is a shape and a word
(`<StateBadge>`), never only a colour. Icons: `import X from '@lucide/svelte/icons/x'`. Check both
themes, 390px wide, and the keyboard.

**Weight**: first load must stay under 90 kB gzip. Load anything heavy (editor, QR code) with `import()`.

## Good to know about the API

- Lists of files stop at 10,000 entries and then say `truncated: true`: tell the user.
- Pass an entry's `modified` as `unmodifiedSince` to `api.files.write`; 409 means someone else saved.
- Creating a schedule or webhook answers 201. Running a schedule that is still running answers 409.
  `last_run_at` and `last_result` change when a run ends, not when it starts.
- Members see no `ip` in other people's activity entries; admins do.
- Imported templates always have `verified: false`.
- `POST …/power`, `…/reinstall`, `…/restore` answer 202: the result shows as a state change, the
  finished backup as a `backup` frame.

## The mock

Everything works and stays changed until you reload. `?mock=` picks a scene and is remembered for the tab:
`setup`, `signin`, `user` (not an admin), `empty`, `many` (300 servers), `admin` (back to normal). Any password
is right except `wrong`; `sekar` has two-step sign-in, code `123456`. In the browser console:
`gapuraMock.disconnect()`, `.reconnect()`, `.node('n-sgp', false)`, `.flood('survival', 5000)`.

A new route goes into `src/mock/routes.ts` as `'POST /api/…/:id': (r) => result`; throw a `Problem` for
errors. Production builds contain neither the mock nor the kit.
