<script lang="ts">
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import DatabaseIcon from '@lucide/svelte/icons/database'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type CreateDatabaseRequest, type Database, type DatabaseList } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import CreateDialog from './databases/CreateDialog.svelte'
  import Details from './databases/Details.svelte'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('databases.write'))
  const mine = $derived(live.info.owner_id === session.user?.id)

  let list = $state.raw<DatabaseList | null>(null)
  let error = $state('')
  let creating = $state(false)
  /** The one whose details are shown. */
  let open = $state<string | null>(null)

  async function load() {
    try {
      const first = !list
      list = await api.databases.list(id)
      error = ''
      if (first && list.items.length === 1) open = list.items[0]!.id
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  $effect(() => {
    void load()
    return events.onResync(load)
  })

  /** Why there is no create button, if there is a reason worth telling. */
  const obstacle = $derived.by(() => {
    if (!list || !write) return ''
    if (!list.hosts.length) return t(session.admin ? 'databases.no_host.admin' : 'databases.no_host')
    if (list.remaining === 0) return t(mine ? (list.items.length ? 'databases.full' : 'databases.none_allowed') : 'databases.full.owner')
    return ''
  })
  const may = $derived(write && !obstacle)

  async function create(r: CreateDatabaseRequest) {
    const made = await api.databases.create(id, r)
    open = made.id
    toasts.ok(t('databases.created', { name: made.name }))
    await load()
  }

  async function renew(database: Database) {
    const yes = await confirm({
      title: t('databases.renew.title', { name: database.name }),
      body: t('databases.renew.body'),
      action: t('databases.renew'),
      run: async () => {
        const changed = await api.databases.renewPassword(id, database.id)
        if (list) list = { ...list, items: list.items.map((d) => (d.id === changed.id ? changed : d)) }
      },
    })
    if (!yes) return
    open = database.id
    toasts.ok(t('databases.renewed'))
  }

  async function remove(database: Database) {
    const yes = await confirm({
      title: t('databases.delete.title', { name: database.name }),
      body: t('databases.delete.body'),
      action: t('databases.delete'),
      danger: true,
      type: database.name,
      run: () => api.databases.remove(id, database.id),
    })
    if (!yes) return
    toasts.ok(t('databases.deleted'))
    void load()
  }
</script>

{#if error && !list}
  <ErrorState message={error} retry={load} />
{:else if !list}
  <Skeleton height={64} count={3} gap={1} />
{:else if !list.items.length}
  <EmptyState icon={DatabaseIcon} text={obstacle || t(write ? 'databases.empty' : 'databases.empty.read')}>
    {#if may}<Button variant="primary" icon={Plus} onclick={() => (creating = true)}>{t('databases.create')}</Button>
    {:else if write && session.admin && !list.hosts.length}<Button href={href('admin.settings.databases')}>{t('databases.connect')}</Button>{/if}
  </EmptyState>
{:else}
  <header>
    <p>{obstacle || (list.remaining > 0 ? t('databases.left', { n: list.remaining }) : t('databases.intro'))}</p>
    {#if write}<Button variant="primary" icon={Plus} disabled={!may} onclick={() => (creating = true)}>{t('databases.create')}</Button>{/if}
  </header>
  <ul aria-label={t('tab.databases')}>
    {#each list.items as database (database.id)}
      {const shown = $derived(open === database.id)}
      <li>
        <div class="row">
          <button type="button" class="open" aria-expanded={shown} onclick={() => (open = shown ? null : database.id)}>
            <ChevronDown size={16} />
            <span class="name"><b class="mono">{database.name}</b><small>{t('databases.on', { host: database.host_name, date: fmt.date(database.created_at) })}</small></span>
          </button>
          {#if write}
            <Menu
              items={[
                { label: t('databases.renew'), icon: KeyRound, run: () => void renew(database) },
                'line',
                { label: t('databases.delete'), icon: Trash, danger: true, run: () => void remove(database) },
              ]}
            >
              {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('databases.menu', { name: database.name })} />{/snippet}
            </Menu>
          {/if}
        </div>
        {#if shown}<Details {database} />{/if}
      </li>
    {/each}
  </ul>
{/if}

{#if creating && list}<CreateDialog hosts={list.hosts} {create} onclose={() => (creating = false)} />{/if}

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: var(--control);
    margin-bottom: 16px;
  }
  header p {
    max-width: 66ch;
    color: var(--ink-2);
  }
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .row {
    display: flex;
    align-items: center;
    padding-right: 10px;
  }
  .open {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 18px;
    min-width: 0;
    min-height: 66px;
    padding: 10px 8px 10px 18px;
    text-align: left;
    border-radius: 9px;
  }
  .open:focus-visible {
    outline-offset: -2px;
  }
  .open > :global(svg) {
    color: var(--ink-3);
    rotate: -90deg;
    transition: rotate var(--calm) var(--ease);
  }
  [aria-expanded='true'] > :global(svg) {
    rotate: 0deg;
  }
  .open:hover > :global(svg) {
    color: var(--ink);
  }
  .name {
    display: grid;
    min-width: 0;
  }
  b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  @media (max-width: 719px) {
    header {
      flex-direction: column;
      align-items: stretch;
      gap: 12px;
    }
    .open {
      gap: 12px;
      padding-left: 14px;
    }
    .row {
      padding-right: 4px;
    }
  }
</style>
