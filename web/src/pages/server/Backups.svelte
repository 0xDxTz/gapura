<script lang="ts">
  import Archive from '@lucide/svelte/icons/archive'
  import ArchiveRestore from '@lucide/svelte/icons/archive-restore'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Download from '@lucide/svelte/icons/download'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Lock from '@lucide/svelte/icons/lock'
  import LockOpen from '@lucide/svelte/icons/lock-open'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, ApiError, type Backup } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { href } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Notice from '$ui/Notice.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import Time from '$ui/Time.svelte'
  import NameDialog from './backups/NameDialog.svelte'
  import RestoreDialog from './backups/RestoreDialog.svelte'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('backups.write'))
  const away = $derived(live.state === 'unknown')

  let list = $state.raw<Backup[] | null>(null)
  let error = $state('')
  let dialog = $state.raw<{ kind: 'create' } | { kind: 'rename' | 'restore'; backup: Backup } | null>(null)

  async function load() {
    try {
      list = (await api.backups.list(id)).sort((a, b) => (a.created_at < b.created_at ? 1 : -1))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }

  /** A backup as the panel tells it, on creation and when it ends. */
  function put(backup: Backup) {
    const old = list?.find((b) => b.id === backup.id)
    if (old?.state === 'running' && backup.state === 'ready') toasts.ok(t('backups.done', { name: backup.name }))
    list = old ? list!.map((b) => (b.id === backup.id ? backup : b)) : [backup, ...(list ?? [])]
  }

  $effect(() => {
    void load()
    const off = [server.onBackup(put), events.onResync(load)]
    return () => off.forEach((stop) => stop())
  })

  const running = $derived(list?.some((b) => b.state === 'running') ?? false)
  let clock = $state(Date.now())
  $effect(() => {
    if (!running) return
    const tick = setInterval(() => (clock = Date.now()), 1000)
    // The result arrives over the console's socket; without access to that we have to ask.
    const poll = live.can('console.read') ? undefined : setInterval(load, 5000)
    return () => {
      clearInterval(tick)
      clearInterval(poll)
    }
  })

  const ready = $derived(list?.filter((b) => b.state === 'ready') ?? [])
  const size = $derived(ready.reduce((n, b) => n + b.size_bytes, 0))

  const by = ({ created_by }: Backup) =>
    created_by.startsWith('schedule: ')
      ? t('backups.by.schedule', { name: created_by.slice(10) })
      : t('backups.by', { name: created_by })

  const suggested = () => `Backup ${new Intl.DateTimeFormat('sv', { dateStyle: 'short', timeStyle: 'short' }).format(new Date())}`

  async function change(backup: Backup, change: { name?: string; locked?: boolean }) {
    put(await api.backups.update(id, backup.id, change))
  }

  async function lock(backup: Backup) {
    try {
      await change(backup, { locked: !backup.locked })
      toasts.ok(t(backup.locked ? 'backups.unlock.done' : 'backups.lock.done', { name: backup.name }))
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    }
  }

  async function remove(backup: Backup) {
    const yes = await confirm({
      title: t('backups.delete.title', { name: backup.name }),
      body: t('backups.delete.body', { date: fmt.dateTime(backup.created_at) }),
      action: t('backups.delete'),
      danger: true,
      run: () => api.backups.remove(id, backup.id),
    })
    if (!yes) return
    list = list?.filter((b) => b.id !== backup.id) ?? null
    toasts.ok(t('backups.deleted'))
  }

  // ---- restoring ----

  let restoring = $state<string | null>(null)
  let left = false
  $effect(() => () => void (left = true))

  const news = async () => (await api.servers.activity(id, { event: 'backup.restore', limit: 1 })).items[0]

  /** No event says that a restore ended, but the activity does. */
  async function restore(backup: Backup, wipe: boolean) {
    const follow = live.can('activity.read')
    const before = follow ? (await news())?.id : undefined
    await api.backups.restore(id, backup.id, wipe)
    if (!follow) return toasts.ok(t('backups.restore.started', { name: backup.name }))
    restoring = backup.id
    void watch(backup, before)
  }

  async function watch(backup: Backup, before: string | undefined) {
    while (!left) {
      await new Promise((resolve) => setTimeout(resolve, 1500))
      const last = await news().catch(() => undefined) // offline for a moment: ask again
      if (!last || last.id === before || last.event === 'backup.restore') continue
      restoring = null
      if (last.event === 'backup.restored') toasts.ok(t('backups.restore.done', { name: backup.name }))
      else toasts.error(t('backups.restore.bad', { error: String(last.data?.error ?? '') }))
      return
    }
  }
</script>

{#snippet row(backup: Backup)}
  {const busy = $derived(backup.state === 'running' || restoring === backup.id)}
  <article class={{ busy }}>
    <span class={['icon', backup.state]}>
      {#if busy}<Spinner size={17} />{:else if backup.state === 'failed'}<TriangleAlert size={18} strokeWidth={1.8} />{:else}<Archive size={18} strokeWidth={1.8} />{/if}
    </span>
    <div class="name">
      <h2>
        <span class="clip">{backup.name}</span>
        {#if backup.locked}<span class="lock" title={t('backups.locked.hint')}><Lock size={13} strokeWidth={2.2} /><span class="sr">{t('backups.locked')}</span></span>{/if}
      </h2>
      {#if backup.state === 'failed'}
        <p class="bad">{t('backups.state.failed')}: {backup.error}</p>
      {:else}
        <p>{#if backup.state === 'ready' && !busy}<span class="inline num">{fmt.bytes(backup.size_bytes)}{' · '}</span>{/if}<Time at={backup.created_at} /> {by(backup)}</p>
      {/if}
    </div>
    <span class={['size num', { busy }]}>
      {#if restoring === backup.id}{t('backups.restore.running')}
      {:else if backup.state === 'running'}{t('backups.running', { time: fmt.duration((clock - Date.parse(backup.created_at)) / 1000) })}
      {:else if backup.state === 'ready'}{fmt.bytes(backup.size_bytes)}{/if}
    </span>
    <div class="actions">
      {#if backup.state === 'ready' && write}
        <span class="restore"><Button size="small" icon={ArchiveRestore} disabled={busy || away} onclick={() => (dialog = { kind: 'restore', backup })}>{t('backups.restore')}</Button></span>
      {/if}
      {#if backup.state !== 'running' && (write || backup.state === 'ready')}
        <Menu
          items={[
            backup.state === 'ready' && write && { label: t('backups.restore'), icon: ArchiveRestore, disabled: busy || away, run: () => (dialog = { kind: 'restore', backup }) },
            backup.state === 'ready' && (away ? { label: t('backups.download'), icon: Download, disabled: true } : { label: t('backups.download'), icon: Download, href: api.backups.downloadUrl(id, backup.id) }),
            backup.state === 'ready' && write && { label: t(backup.locked ? 'backups.unlock' : 'backups.lock'), icon: backup.locked ? LockOpen : Lock, run: () => void lock(backup) },
            write && { label: t('backups.rename'), icon: Pencil, run: () => (dialog = { kind: 'rename', backup }) },
            write && 'line',
            write && { label: t('backups.delete'), icon: Trash, danger: true, disabled: backup.locked || busy || away, hint: backup.locked ? t('backups.locked') : undefined, run: () => void remove(backup) },
          ]}
        >
          {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('backups.menu', { name: backup.name })} />{/snippet}
        </Menu>
      {/if}
    </div>
    {#if busy}<i class="bar" aria-hidden="true"></i>{/if}
  </article>
{/snippet}

{#if away && list}
  <div class="away"><Notice icon={CloudOff} title={t('files.away', { node: live.info.node_name })}><p>{t('backups.away.body')}</p></Notice></div>
{/if}

{#if error && !list}
  <ErrorState message={error} retry={load} />
{:else if !list}
  <Skeleton height={68} count={4} gap={1} />
{:else if !list.length}
  <EmptyState icon={Archive} text={t(write ? 'backups.empty' : 'backups.empty.read')}>
    {#if write}
      <div class="start">
        <Button variant="primary" icon={Plus} disabled={away} onclick={() => (dialog = { kind: 'create' })}>{t('backups.create')}</Button>
        {#if live.can('schedules.write')}
          <Button href={href('server.schedules.edit', { id, schedule: 'new' }, { from: 'backup' })}>{t('backups.empty.schedule')}</Button>
        {/if}
      </div>
    {/if}
  </EmptyState>
{:else}
  <header>
    <p class="num">{t('backups.sum', { n: ready.length, size: fmt.bytes(size) })}</p>
    {#if write}
      <Button variant="primary" icon={Plus} disabled={away || running} onclick={() => (dialog = { kind: 'create' })}>{t('backups.create')}</Button>
    {/if}
  </header>
  <Rows label={t('backups.list')} rows={list} rowKey={(b) => b.id} {row} />
{/if}

{#if dialog?.kind === 'create'}
  <NameDialog
    title={t('backups.create')}
    action={t('backups.create')}
    text={t(live.up ? 'backups.create.live' : 'backups.create.offline')}
    hint={t('backups.create.hint')}
    placeholder={suggested()}
    save={async (name) => put(await api.backups.create(id, { name: name || suggested() }))}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'rename'}
  {const { backup } = $derived(dialog)}
  <NameDialog
    title={t('backups.rename')}
    action={t('backups.save')}
    name={backup.name}
    save={async (name) => {
      await change(backup, { name })
      toasts.ok(t('backups.rename.done'))
    }}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'restore'}
  {const { backup } = $derived(dialog)}
  <RestoreDialog {backup} server={live} restore={(wipe) => restore(backup, wipe)} onclose={() => (dialog = null)} />
{/if}

<style>
  .away {
    margin-bottom: 16px;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: var(--control);
    margin-bottom: 16px;
  }
  header p {
    color: var(--ink-2);
  }
  .start {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
  article {
    position: relative;
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 0 16px;
    min-height: 68px;
    padding: 10px 10px 10px 18px;
  }
  .icon {
    color: var(--ink-3);
  }
  .icon.failed {
    color: var(--bad);
  }
  .busy .icon {
    color: var(--warn);
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
  }
  .lock {
    color: var(--gold-ink);
  }
  article p {
    font-size: var(--t-13);
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  article .bad {
    color: var(--bad);
  }
  .size {
    color: var(--ink-2);
    white-space: nowrap;
  }
  .inline {
    display: none;
  }
  .size.busy {
    color: var(--warn);
    font-size: var(--t-13);
    font-weight: 600;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 142px;
    justify-content: flex-end;
  }
  /* How far a backup is nobody knows, only that it moves. */
  .bar {
    position: absolute;
    inset: auto 0 -1px;
    height: 2px;
    overflow: hidden;
  }
  .bar::after {
    content: '';
    position: absolute;
    inset: 0 auto 0 0;
    width: 24%;
    background: var(--warn);
    animation: slide 1.8s ease-in-out infinite alternate;
  }
  @keyframes slide {
    from {
      transform: translateX(-60%);
    }
    to {
      transform: translateX(380%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar::after {
      width: 100%;
      opacity: 0.4;
    }
  }
  @media (max-width: 719px) {
    article {
      grid-template-columns: 18px minmax(0, 1fr) auto;
      gap: 2px 12px;
      padding: 12px 6px 12px 14px;
    }
    .size {
      grid-column: 2;
      grid-row: 2;
      font-size: var(--t-13);
    }
    .size:not(.busy) {
      display: none;
    }
    .inline {
      display: inline;
    }
    .actions {
      grid-column: 3;
      grid-row: 1 / 3;
      min-width: 0;
    }
    .restore {
      display: none;
    }
  }
</style>
